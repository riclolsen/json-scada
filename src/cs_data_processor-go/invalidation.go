/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

// Invalidation of points that stopped being updated: marks them in
// realtimeData and queues the same change for the PostgreSQL realtime_data
// table, whose rows are otherwise written only when a value is processed.
// Port of ../cs_data_processor/invalidation.js: change both together.

package main

import (
	"context"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// invalidationChunk is the number of points per update and SQL statement.
const invalidationChunk = 5000

// invalidation holds tags to mark invalid in PostgreSQL, unless their row was
// written after `before`.
type invalidation struct {
	tags   []string
	before time.Time
}

// pointStore is the access to realtimeData the invalidation needs.
type pointStore interface {
	// find returns one field of the points matching filter
	find(ctx context.Context, filter bson.D, field string) ([]bson.RawValue, error)
	markInvalid(ctx context.Context, filter bson.D) error
}

type mongoPoints struct{ coll *mongo.Collection }

func (m mongoPoints) find(ctx context.Context, filter bson.D, field string) ([]bson.RawValue, error) {
	projection := bson.D{{Key: field, Value: 1}}
	if field != "_id" {
		projection = append(projection, bson.E{Key: "_id", Value: 0})
	}
	cur, err := m.coll.Find(ctx, filter, options.Find().SetProjection(projection))
	if err != nil {
		return nil, err
	}
	var docs []bson.Raw
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	values := make([]bson.RawValue, 0, len(docs))
	for _, d := range docs {
		if v, err := d.LookupErr(field); err == nil {
			values = append(values, v)
		}
	}
	return values, nil
}

func (m mongoPoints) markInvalid(ctx context.Context, filter bson.D) error {
	_, err := m.coll.UpdateMany(ctx, filter,
		bson.D{{Key: "$set", Value: bson.D{{Key: "invalid", Value: true}}}})
	return err
}

func tagsOf(values []bson.RawValue) []string {
	tags := make([]string, 0, len(values))
	for _, v := range values {
		if t, ok := v.StringValueOK(); ok && t != "" {
			tags = append(tags, t)
		}
	}
	return tags
}

// invalidatePoints marks invalid the points matching filter and queues one
// entry per chunk of points actually marked. Nothing is written when no point
// matches. The filter is applied again by the update, so a point refreshed in
// the meantime stays valid.
func invalidatePoints(ctx context.Context, points pointStore, filter bson.D, queue func(invalidation)) error {
	found, err := points.find(ctx, filter, "_id")
	if err != nil {
		return err
	}
	for len(found) > 0 {
		n := min(len(found), invalidationChunk)
		inChunk := bson.E{Key: "_id", Value: bson.D{{Key: "$in", Value: found[:n]}}}
		found = found[n:]
		// rows written after this instant carry a newer value than the invalidation
		before := time.Now()
		if err := points.markInvalid(ctx, bson.D{{Key: "$and", Value: bson.A{bson.D{inChunk}, filter}}}); err != nil {
			return err
		}
		done, err := points.find(ctx, bson.D{inChunk, {Key: "invalid", Value: true}}, "tag")
		if err != nil {
			return err
		}
		if tags := tagsOf(done); len(tags) > 0 {
			queue(invalidation{tags: tags, before: before})
		}
	}
	return nil
}

// queueInvalidPoints queues every supervised point that is invalid now: run
// once when the node becomes active, for invalidations that never reached
// PostgreSQL.
func queueInvalidPoints(ctx context.Context, points pointStore, queue func(invalidation)) error {
	before := time.Now()
	found, err := points.find(ctx, bson.D{
		{Key: "origin", Value: "supervised"},
		{Key: "invalid", Value: true},
	}, "tag")
	if err != nil {
		return err
	}
	tags := tagsOf(found)
	for len(tags) > 0 {
		n := min(len(tags), invalidationChunk)
		queue(invalidation{tags: tags[:n], before: before})
		tags = tags[n:]
	}
	return nil
}

// sql is the statement of one entry. time_tag is kept (it is the time of the
// last value) and protects the rows written after the invalidation.
func (i invalidation) sql() string {
	var b strings.Builder
	b.WriteString("UPDATE realtime_data SET json_data = jsonb_set(json_data, '{invalid}', 'true')\nWHERE tag IN (")
	for n, t := range i.tags {
		if n > 0 {
			b.WriteByte(',')
		}
		b.WriteString("'" + strings.ReplaceAll(t, "'", "''") + "'")
	}
	b.WriteString(")\n  AND time_tag <= '" + i.before.UTC().Format("2006-01-02T15:04:05.000Z") +
		"'\n  AND jsonb_typeof(json_data) = 'object'" +
		"\n  AND json_data->'invalid' IS DISTINCT FROM 'true'::jsonb;\n")
	return b.String()
}

// emitInvalidation hands an entry to the SQL writer. Unlike values it is
// never dropped: nothing would repeat it.
func (p *Processor) emitInvalidation(ctx context.Context, i invalidation) {
	select {
	case p.invalidCh <- i:
	case <-ctx.Done():
	}
}
