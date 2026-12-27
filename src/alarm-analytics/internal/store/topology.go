/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package store

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"alarm-analytics/internal/cgmes"
)

// CIMModel is an active network model of the CIM-EMS driver, with its latest
// bindings. Equal values have the same content.
type CIMModel struct {
	ID              string
	Revision        int
	Artifact        bson.ObjectID
	BindingRevision int
}

// CIMModels returns the active models that have bindings.
func (m Mongo) CIMModels(ctx context.Context) ([]CIMModel, error) {
	docs, err := jsmongo.FindAll(ctx, m.DB.Collection("cimModels"), bson.M{"status": "active"}, options.Find().
		SetProjection(bson.M{"modelId": 1, "revision": 1, "sourceArtifactId": 1}).SetSort(bson.M{"modelId": 1}))
	if err != nil {
		return nil, err
	}
	var out []CIMModel
	for _, d := range docs {
		c := CIMModel{ID: jsmongo.GetString(d, "modelId", ""), Revision: jsmongo.GetInt(d, "revision", 0)}
		c.Artifact, _ = d["sourceArtifactId"].(bson.ObjectID)
		last, err := jsmongo.FindAll(ctx, m.DB.Collection("cimMeasurementBindings"), bson.M{"modelId": c.ID}, options.Find().
			SetProjection(bson.M{"bindingRevision": 1}).SetSort(bson.M{"bindingRevision": -1}).SetLimit(1))
		if err != nil {
			return nil, err
		}
		if len(last) > 0 {
			c.BindingRevision = jsmongo.GetInt(last[0], "bindingRevision", 0)
			out = append(out, c)
		}
	}
	return out, nil
}

// maxPackage limits the size of a CGMES package.
const maxPackage = 256 << 20

// CIMNetwork reads the network of a model.
func (m Mongo) CIMNetwork(ctx context.Context, c CIMModel) (*cgmes.Model, error) {
	s, err := m.DB.GridFSBucket(options.GridFSBucket().SetName("cimArtifacts")).OpenDownloadStream(ctx, c.Artifact)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	data, err := io.ReadAll(io.LimitReader(s, maxPackage+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxPackage {
		return nil, errors.New("the CGMES package is too large")
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	return cgmes.Read(z)
}

// CIMBinding relates a point to an equipment or voltage level.
type CIMBinding struct {
	PointKey float64
	Tag      string
	Element  string // mRID
	Side     int
}

// CIMBindings returns the approved bindings of a model.
func (m Mongo) CIMBindings(ctx context.Context, c CIMModel) ([]CIMBinding, error) {
	docs, err := jsmongo.FindAll(ctx, m.DB.Collection("cimMeasurementBindings"),
		bson.M{"modelId": c.ID, "bindingRevision": c.BindingRevision, "approved": true},
		options.Find().SetProjection(bson.M{"tag": 1, "point_key": 1, "cimMeasurementMrid": 1, "side": 1}))
	if err != nil {
		return nil, err
	}
	out := make([]CIMBinding, 0, len(docs))
	for _, d := range docs {
		out = append(out, CIMBinding{jsmongo.GetDouble(d, "point_key", 0), jsmongo.GetString(d, "tag", ""),
			jsmongo.GetString(d, "cimMeasurementMrid", ""), jsmongo.GetInt(d, "side", 0)})
	}
	return out, nil
}

// EquipmentModel is the part of a deployed equipment model that relates
// points, or compares them.
type EquipmentModel struct {
	Schema     string `json:"-"` // of its views
	Format     string `json:"format"`
	Name       string `json:"name"`
	Attributes []struct {
		Name       string  `json:"name"`
		Unit       string  `json:"unit"`
		Expression *string `json:"expression"`
		Residual   bool    `json:"residual"`
	} `json:"attributes"`
	Instances []struct {
		AssetID  string            `json:"assetId"`
		Parent   string            `json:"parent"`
		Bindings map[string]string `json:"bindings"` // tag by attribute
	} `json:"instances"`
}

const equipmentFormat = "json-scada-data-model/1"

// EquipmentModels reads the deployed equipment models from their _model views,
// as configuration-prune.js of server_realtime_auth does.
func (p *PG) EquipmentModels(ctx context.Context) ([]EquipmentModel, error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	rows, err := p.pool.Query(ctx, `SELECT n.nspname, c.relname
		FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind = 'v' AND right(c.relname, 6) = '_model'
		AND n.nspname NOT IN ('public', 'information_schema') AND left(n.nspname, 3) <> 'pg_'
		AND has_schema_privilege(n.oid, 'USAGE') AND has_table_privilege(c.oid, 'SELECT')
		AND (SELECT count(*) FROM pg_catalog.pg_attribute a WHERE a.attrelid = c.oid
			AND a.attname IN ('format', 'name', 'spec') AND NOT a.attisdropped) = 3
		ORDER BY 1, 2`)
	if err != nil {
		return nil, err
	}
	views, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (v pgx.Identifier, err error) {
		v = make(pgx.Identifier, 2)
		return v, r.Scan(&v[0], &v[1])
	})
	if err != nil {
		return nil, err
	}
	var out []EquipmentModel
	for _, v := range views {
		var text string
		if err := p.pool.QueryRow(ctx, "SELECT spec::text FROM "+v.Sanitize()+" LIMIT 1").Scan(&text); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return nil, fmt.Errorf("%s: %w", v.Sanitize(), err)
		}
		var e EquipmentModel
		if json.Unmarshal([]byte(text), &e) == nil && e.Format == equipmentFormat {
			e.Schema = v[0]
			out = append(out, e)
		}
	}
	return out, nil
}
