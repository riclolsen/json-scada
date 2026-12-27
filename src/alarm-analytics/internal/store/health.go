/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package store

import (
	"context"
	_ "embed" // analytics.sql
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"alarm-analytics/internal/health"
)

// FindingsCollection holds the sensors that got worse.
const FindingsCollection = "sensorFindings"

// StatsDays is how long the hourly statistics are kept.
const StatsDays = 60

// analyticsSQL makes the tables, in a schema that exists.
//
//go:embed analytics.sql
var analyticsSQL string

// EnsureStats creates the tables of the hourly statistics. The schema comes
// from sql/analytics.sql, because the user of the service may not create one.
func (p *PG) EnsureStats(ctx context.Context) error {
	var schema, table bool
	if err := p.own.QueryRow(ctx, `SELECT to_regnamespace('analytics') IS NOT NULL,
		to_regclass('analytics.reference_stats') IS NOT NULL`).Scan(&schema, &table); err != nil || table {
		return err
	}
	if !schema {
		if _, err := p.own.Exec(ctx, "CREATE SCHEMA analytics"); err != nil {
			return fmt.Errorf("the schema analytics is missing in PostgreSQL, run sql/analytics.sql as the user postgres: %w", err)
		}
	}
	_, err := p.own.Exec(ctx, analyticsSQL)
	return err
}

// AnalogPoint is a point of the sensor health.
type AnalogPoint struct {
	Key                 float64
	Tag, Description    string
	Group1, Group2      string
	Connection          int
	ConnectionAddresses string // connection and common address: the device
}

// AnalogPoints lists the supervised analog points, by tag.
func (p *PG) AnalogPoints(ctx context.Context) ([]AnalogPoint, error) {
	rows, err := p.own.Query(ctx, `SELECT coalesce((json_data->>'_id')::float8, 0), tag, coalesce(json_data->>'description', ''),
			coalesce(json_data->>'group1', ''), coalesce(json_data->>'group2', ''),
			coalesce((json_data->>'protocolSourceConnectionNumber')::float8, 0)::int,
			coalesce(json_data->>'protocolSourceCommonAddress', '')
		FROM realtime_data
		WHERE json_data->>'type' = 'analog' AND coalesce(json_data->>'origin', 'supervised') = 'supervised'
			AND coalesce(json_data->>'group1', '') <> '_System'
		ORDER BY tag`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (a AnalogPoint, err error) {
		err = r.Scan(&a.Key, &a.Tag, &a.Description, &a.Group1, &a.Group2, &a.Connection, &a.ConnectionAddresses)
		if a.Connection > 0 {
			a.ConnectionAddresses = fmt.Sprintf("%d|%s", a.Connection, a.ConnectionAddresses)
		} else {
			a.ConnectionAddresses = ""
		}
		return a, err
	})
}

// LastHour is the last hour with complete statistics, zero without any.
func (p *PG) LastHour(ctx context.Context) (time.Time, error) {
	var t *time.Time
	err := p.own.QueryRow(ctx, "SELECT max(hour) FROM analytics.signal_hours").Scan(&t)
	if err != nil || t == nil {
		return time.Time{}, err
	}
	return *t, nil
}

// Oldest is the time of the first row after a time, zero without one.
func (p *PG) Oldest(ctx context.Context, after time.Time) (time.Time, error) {
	var t *time.Time
	err := p.own.QueryRow(ctx, "SELECT min(time_tag) FROM hist WHERE time_tag > $1", after).Scan(&t)
	if err != nil || t == nil {
		return time.Time{}, err
	}
	return *t, nil
}

// SummarizeHour stores the statistics of some points in an hour.
func (p *PG) SummarizeHour(ctx context.Context, tags []string, hour time.Time) error {
	_, err := p.own.Exec(ctx, health.HourSQL, tags, hour, hour.Add(time.Hour))
	return err
}

// FinishHour marks an hour as complete, and removes the old ones.
func (p *PG) FinishHour(ctx context.Context, hour time.Time, points int) error {
	if _, err := p.own.Exec(ctx, `INSERT INTO analytics.signal_hours (hour, points) VALUES ($1, $2)
		ON CONFLICT (hour) DO UPDATE SET points = excluded.points`, hour, points); err != nil {
		return err
	}
	if hour.UTC().Hour() != 0 {
		return nil
	}
	old := hour.AddDate(0, 0, -StatsDays)
	if _, err := p.own.Exec(ctx, "DELETE FROM analytics.signal_hours WHERE hour < $1", old); err != nil {
		return err
	}
	for _, table := range []string{"signal_stats", "reference_stats"} {
		if _, err := p.own.Exec(ctx, "SELECT drop_chunks('analytics."+table+"', older_than => $1::timestamptz)", old); err != nil {
			return err
		}
	}
	return nil
}

// Hours reads the statistics of some points from a time, before another one.
func (p *PG) Hours(ctx context.Context, tags []string, from, to time.Time) (map[string][]health.Hour, error) {
	rows, err := p.own.Query(ctx, `SELECT tag, hour, samples, min, max, avg, noise, step, spikes, timed,
			coalesce(clock_offset, 0), coalesce(clock_spread, 0)
		FROM analytics.signal_stats WHERE tag = ANY($1) AND hour >= $2 AND hour < $3 ORDER BY tag, hour`, tags, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string][]health.Hour, len(tags))
	for rows.Next() {
		var tag string
		var h health.Hour
		if err := rows.Scan(&tag, &h.At, &h.Samples, &h.Min, &h.Max, &h.Avg, &h.Noise, &h.Step, &h.Spikes, &h.Timed, &h.Clock, &h.Spread); err != nil {
			return nil, err
		}
		out[tag] = append(out[tag], h)
	}
	return out, rows.Err()
}

// Status of a finding.
const (
	FindingOpen     = "open"
	FindingAccepted = "accepted" // a person knows it; ends like an open one
	FindingIgnored  = "ignored"  // not shown until ignoredUntil, or never when null
	FindingResolved = "resolved" // the fault is gone
)

// Finding is a document of sensorFindings. server_realtime_auth writes status,
// ignoredUntil, by, note and byTime.
type Finding struct {
	ID          string    `bson:"_id"` // kind and tag, or kind and device
	Kind        string    `bson:"kind"`
	PointKey    float64   `bson:"pointKey"` // the first one, of a device
	Tag         string    `bson:"tag"`
	Description string    `bson:"description"`
	Group1List  []string  `bson:"group1List"`
	Connection  float64   `bson:"protocolSourceConnectionNumber"`
	Points      float64   `bson:"points"` // points with the fault
	Value       float64   `bson:"value"`
	Usual       float64   `bson:"usual"`
	Since       time.Time `bson:"since"`
	LastSeen    time.Time `bson:"lastSeen"`
	// Reference is what a drift was found against.
	Reference *FindingReference `bson:"reference,omitempty"`
	// Strength is how many times the limit a drift is.
	Strength float64 `bson:"-"`

	Status       string     `bson:"status"`
	IgnoredUntil *time.Time `bson:"ignoredUntil"`
	ResolvedAt   *time.Time `bson:"resolvedAt"`
	By           string     `bson:"by"`
	Note         string     `bson:"note"`
	ByTime       *time.Time `bson:"byTime"`
}

// FindingReference is a series of analytics.reference_stats.
type FindingReference struct {
	Source string `bson:"source"`
	Item   string `bson:"item"`
	Name   string `bson:"name"` // for persons
	Unit   string `bson:"unit"`
}

func (m Mongo) findings() *mongo.Collection { return m.DB.Collection(FindingsCollection) }

// EnsureFindingIndexes creates the index that removes old findings.
func (m Mongo) EnsureFindingIndexes(ctx context.Context) error {
	_, err := m.findings().Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "resolvedAt", Value: 1}},
		Options: options.Index().SetName("sensorFindingsTTLIndex").SetExpireAfterSeconds(logDays * 86400)})
	return err
}

// Findings returns every finding by its id.
func (m Mongo) Findings(ctx context.Context) (map[string]Finding, error) {
	cur, err := m.findings().Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	var all []Finding
	if err := cur.All(ctx, &all); err != nil {
		return nil, err
	}
	out := make(map[string]Finding, len(all))
	for _, f := range all {
		out[f.ID] = f
	}
	return out, nil
}

// OpenFinding stores a finding as new, in place of a resolved one.
func (m Mongo) OpenFinding(ctx context.Context, f Finding) error {
	f.Status, f.IgnoredUntil, f.ResolvedAt, f.By, f.Note, f.ByTime = FindingOpen, nil, nil, "", "", nil
	_, err := m.findings().ReplaceOne(ctx, bson.M{"_id": f.ID}, f, options.Replace().SetUpsert(true))
	return err
}

// UpdateFinding stores what was seen now, and nothing that a person sets.
func (m Mongo) UpdateFinding(ctx context.Context, f Finding) error {
	set := bson.M{"value": f.Value, "usual": f.Usual,
		"lastSeen": f.LastSeen, "points": f.Points, "group1List": f.Group1List, "pointKey": f.PointKey, "tag": f.Tag,
		"description": f.Description}
	if f.Reference != nil {
		set["reference"] = f.Reference
	}
	_, err := m.findings().UpdateOne(ctx, bson.M{"_id": f.ID}, bson.M{"$set": set})
	return err
}

// ResolveFinding ends a finding, unless a person ignored it meanwhile.
func (m Mongo) ResolveFinding(ctx context.Context, id string, now time.Time) error {
	_, err := m.findings().UpdateOne(ctx, bson.M{"_id": id, "status": bson.M{"$in": bson.A{FindingOpen, FindingAccepted}}},
		bson.M{"$set": bson.M{"status": FindingResolved, "resolvedAt": now}})
	return err
}

// SuppressedIn returns the tags that were suppressed in an hour that ended
// not long ago: their statistics would only show the few values that passed.
func (m Mongo) SuppressedIn(ctx context.Context, hour time.Time) (map[string]bool, error) {
	end := hour.Add(time.Hour)
	out := map[string]bool{}
	for _, q := range []struct {
		c *mongo.Collection
		f bson.M
	}{
		{m.entries(), bson.M{"since": bson.M{"$lt": end}}},
		{m.DB.Collection(LogCollection), bson.M{"timeTag": bson.M{"$gte": hour, "$lt": end}, "observed": bson.M{"$ne": true}, "action": bson.M{"$ne": "report"}}},
	} {
		var tags []string
		if err := q.c.Distinct(ctx, "tag", q.f).Decode(&tags); err != nil {
			return nil, err
		}
		for _, t := range tags {
			out[t] = true
		}
	}
	return out, nil
}
