/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package store reads the historian and keeps the documents of the service in
// MongoDB.
package store

import (
	"context"
	"encoding/json"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"alarm-analytics/internal/chatter"
)

// PG reads the historian. Every statement has a time limit in the server, and
// the sessions cannot write, except the one of the sensor health.
type PG struct {
	pool *pgxpool.Pool
	own  *pgxpool.Pool // writes the tables of the schema analytics
}

// queryTimeout keeps a slow query from reaching the next one.
const queryTimeout = 8 * time.Second

// OpenPG prepares the connections, with the PG* environment variables over the
// configured URI (see connString). It does not connect yet.
func OpenPG(ctx context.Context, configured string) (*PG, error) {
	conn, err := connString(configured, os.Getenv)
	if err != nil {
		return nil, err
	}
	cfg, err := pgxpool.ParseConfig(conn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 2
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	cfg.ConnConfig.RuntimeParams["application_name"] = "alarm-analytics"
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "8000"
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	cfg = cfg.Copy()
	cfg.MaxConns = 1
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "20000"
	delete(cfg.ConnConfig.RuntimeParams, "default_transaction_read_only")
	own, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		pool.Close()
		return nil, err
	}
	return &PG{pool, own}, nil
}

// Close ends the connections.
func (p *PG) Close() { p.pool.Close(); p.own.Close() }

// Latest is the time of the newest row after a time, zero when there is none.
func (p *PG) Latest(ctx context.Context, after time.Time) (time.Time, error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	var t *time.Time
	err := p.pool.QueryRow(ctx, "SELECT max(time_tag) FROM hist WHERE time_tag > $1", after).Scan(&t)
	if err != nil || t == nil {
		return time.Time{}, err
	}
	return *t, nil
}

// TagBatch is a batch with the name of its point.
type TagBatch struct {
	Tag string
	chatter.Batch
}

// Batches summarizes the rows after from and up to to.
func (p *PG) Batches(ctx context.Context, from, to time.Time) ([]TagBatch, error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	rows, err := p.pool.Query(ctx, chatter.BatchesSQL, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (b TagBatch, err error) {
		err = r.Scan(&b.Tag, &b.Digital, &b.First, &b.Last, &b.FirstStep, &b.LastStep, &b.Changes, &b.Turns, &b.LastTime)
		return b, err
	})
}

// Attributes returns the realtimeData documents of the tags, as the processor
// mirrors them.
func (p *PG) Attributes(ctx context.Context, tags []string) (map[string]map[string]any, error) {
	if len(tags) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	rows, err := p.pool.Query(ctx, "SELECT tag, json_data::text FROM realtime_data WHERE tag = ANY($1)", tags)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]any{}
	for rows.Next() {
		var tag string
		var text *string
		if err := rows.Scan(&tag, &text); err != nil {
			return nil, err
		}
		var doc map[string]any
		if text != nil && json.Unmarshal([]byte(*text), &doc) == nil && doc != nil {
			out[tag] = doc
		}
	}
	return out, rows.Err()
}

// CalculationInputs returns the keys of the points that calculations use.
func (p *PG) CalculationInputs(ctx context.Context) (map[float64]bool, error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	rows, err := p.pool.Query(ctx, `SELECT DISTINCT (x #>> '{}')::float8 FROM realtime_data,
		LATERAL jsonb_array_elements(CASE jsonb_typeof(json_data->'parcels') WHEN 'array' THEN json_data->'parcels' ELSE '[]' END) x
		WHERE jsonb_typeof(x) = 'number'`)
	if err != nil {
		return nil, err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[float64])
	out := make(map[float64]bool, len(keys))
	for _, k := range keys {
		out[k] = true
	}
	return out, err
}
