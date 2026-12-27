/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package store

import (
	"context"
	"io"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"alarm-analytics/internal/health"
)

// maxReport limits the size of a residual report.
const maxReport = 64 << 20

// EstimatorSource is the source of the residuals of a CIM-EMS connection.
func EstimatorSource(connection int) string { return "cim|" + strconv.Itoa(connection) }

// Reports returns the last residual report of each CIM-EMS connection, by its
// source, of the estimates after a time.
func (m Mongo) Reports(ctx context.Context, after time.Time) (map[string]*health.Residuals, error) {
	docs, err := jsmongo.FindAll(ctx, m.DB.Collection("cimArtifacts.files"),
		bson.M{"kind": "se-residuals", "uploadDate": bson.M{"$gt": after}},
		options.Find().SetSort(bson.M{"uploadDate": 1}).SetProjection(bson.M{"connectionNumber": 1}))
	if err != nil {
		return nil, err
	}
	out := map[string]*health.Residuals{}
	for _, d := range docs {
		s, err := m.DB.GridFSBucket(options.GridFSBucket().SetName("cimArtifacts")).OpenDownloadStream(ctx, d["_id"])
		if err != nil {
			continue // replaced meanwhile by the next one
		}
		r, err := health.ReadResiduals(io.LimitReader(s, maxReport))
		s.Close()
		if err != nil {
			return nil, err
		}
		if r.At.After(after) { // not the replay of an old time
			out[EstimatorSource(jsmongo.GetInt(d, "connectionNumber", 0))] = r
		}
	}
	return out, nil
}

// Residual is an attribute of an equipment model that must stay near a
// constant, as the difference between two sensors of the same quantity.
type Residual struct {
	Model           EquipmentModel
	Attribute, Unit string
	// Bound are the attributes with a tag that it is computed from. The first
	// one gives the size of the quantity.
	Bound []string
}

// Source is the source of its values.
func (r Residual) Source() string {
	return "model|" + r.Model.Schema + "." + r.Model.Name + "." + r.Attribute
}

// Tags returns the tags of an asset that it is computed from.
func (r Residual) Tags(asset string) []string {
	var out []string
	for _, in := range r.Model.Instances {
		if in.AssetID != asset {
			continue
		}
		for _, a := range r.Bound {
			if t := in.Bindings[a]; t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

var word = regexp.MustCompile(`[a-z_][a-z0-9_]*`)

// Residuals lists the residual attributes of the equipment models.
func Residuals(models []EquipmentModel) []Residual {
	var out []Residual
	for _, m := range models {
		bound := map[string][]string{} // tags that each attribute needs
		for _, a := range m.Attributes {
			if a.Expression == nil {
				bound[a.Name] = []string{a.Name}
				continue
			}
			var from []string
			for _, w := range word.FindAllString(*a.Expression, -1) {
				for _, b := range bound[w] {
					if !slices.Contains(from, b) {
						from = append(from, b)
					}
				}
			}
			bound[a.Name] = from
			if a.Residual && len(from) > 0 {
				out = append(out, Residual{Model: m, Attribute: a.Name, Unit: a.Unit, Bound: from})
			}
		}
	}
	return out
}

// residualTimeout keeps a slow model from stopping the sensor health.
const residualTimeout = 4 * time.Second

// ModelSamples reads the residuals of the assets of a model in an hour.
func (p *PG) ModelSamples(ctx context.Context, r Residual, hour time.Time) ([]health.Sample, error) {
	ctx, cancel := context.WithTimeout(ctx, residualTimeout)
	defer cancel()
	value, level := pgx.Identifier{r.Attribute}.Sanitize(), pgx.Identifier{r.Bound[0]}.Sanitize()
	rows, err := p.pool.Query(ctx, `SELECT asset_id, percentile_cont(0.5) WITHIN GROUP (ORDER BY `+value+`::float8),
			coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY `+level+`::float8), 0)
		FROM `+pgx.Identifier{r.Model.Schema, r.Model.Name + "_history"}.Sanitize()+`
		WHERE "time" >= $1 AND "time" < $2 AND abs(`+value+`::float8) < 'Infinity'
		GROUP BY asset_id`, hour, hour.Add(time.Hour))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (s health.Sample, err error) {
		var level float64
		err = row.Scan(&s.Item, &s.Value, &level)
		s.Tolerance = health.ToleranceOf(level)
		return s, err
	})
}

// SaveSamples stores the differences of an hour.
func (p *PG) SaveSamples(ctx context.Context, source string, hour time.Time, samples []health.Sample) error {
	n := len(samples)
	if n == 0 {
		return nil
	}
	items, parts, quantities := make([]string, n), make([]string, n), make([]string, n)
	values, tolerances := make([]float64, n), make([]float64, n)
	for i, s := range samples {
		items[i], parts[i], quantities[i], values[i], tolerances[i] = s.Item, s.Part, s.Quantity, s.Value, s.Tolerance
	}
	_, err := p.own.Exec(ctx, `INSERT INTO analytics.reference_stats (source, item, hour, value, tolerance, part, quantity)
		SELECT $1, u.i, $2, u.v, u.t, u.p, u.q FROM unnest($3::text[], $4::float8[], $5::float8[], $6::text[], $7::text[]) AS u(i, v, t, p, q)
		ON CONFLICT (source, item, hour) DO UPDATE SET value = excluded.value, tolerance = excluded.tolerance,
			part = excluded.part, quantity = excluded.quantity`, source, hour, items, values, tolerances, parts, quantities)
	return err
}

// References reads the daily medians of the differences before a time, by
// source.
func (p *PG) References(ctx context.Context, to time.Time, minHours int) (map[string][]health.Reference, error) {
	rows, err := p.own.Query(ctx, `SELECT source, item, floor(extract(epoch FROM hour) / 86400)::int8,
			percentile_cont(0.5) WITHIN GROUP (ORDER BY value), max(tolerance), max(part), max(quantity)
		FROM analytics.reference_stats WHERE hour >= $1 AND hour < $2
		GROUP BY 1, 2, 3 HAVING count(*) >= $3 ORDER BY 1, 2, 3`, to.AddDate(0, 0, -StatsDays), to, minHours)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]health.Reference{}
	for rows.Next() {
		var source string
		var r health.Reference
		var day int64
		var value float64
		if err := rows.Scan(&source, &r.Item, &day, &value, &r.Tolerance, &r.Part, &r.Quantity); err != nil {
			return nil, err
		}
		refs := out[source]
		if n := len(refs); n == 0 || refs[n-1].Item != r.Item {
			refs = append(refs, health.Reference{Item: r.Item})
		}
		x := &refs[len(refs)-1]
		// the last day tells the rest
		x.Tolerance, x.Part, x.Quantity = r.Tolerance, r.Part, r.Quantity
		x.Days = append(x.Days, health.Day{At: time.Unix(day*86400, 0).UTC(), Value: value})
		out[source] = refs
	}
	return out, rows.Err()
}
