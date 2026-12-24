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

package main

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Same cases as ../cs_data_processor/invalidation.test.js.

type fakePoint struct {
	id      int32
	tag     string
	invalid bool
	old     bool // matches the filter while valid
}

type fakePoints struct {
	points   []*fakePoint
	updates  int
	onUpdate func()
}

func (f *fakePoints) find(_ context.Context, filter bson.D, field string) ([]bson.RawValue, error) {
	var out []bson.RawValue
	for _, p := range f.points {
		match := p.invalid
		if len(filter) == 0 {
			match = p.old && !p.invalid
		} else if filter[0].Key == "_id" {
			match = p.invalid && inChunk(filter[0], p.id)
		}
		if !match {
			continue
		}
		raw, err := bson.Marshal(bson.D{{Key: "_id", Value: p.id}, {Key: "tag", Value: p.tag}})
		if err != nil {
			return nil, err
		}
		out = append(out, bson.Raw(raw).Lookup(field))
	}
	return out, nil
}

func (f *fakePoints) markInvalid(_ context.Context, filter bson.D) error {
	f.updates++
	if f.onUpdate != nil {
		f.onUpdate()
	}
	ids := filter[0].Value.(bson.A)[0].(bson.D)[0]
	for _, p := range f.points {
		if inChunk(ids, p.id) && p.old {
			p.invalid = true
		}
	}
	return nil
}

func inChunk(e bson.E, id int32) bool {
	for _, v := range e.Value.(bson.D)[0].Value.([]bson.RawValue) {
		if v.Int32() == id {
			return true
		}
	}
	return false
}

func collect(queue *[]invalidation) func(invalidation) {
	return func(i invalidation) { *queue = append(*queue, i) }
}

func TestInvalidationSQL(t *testing.T) {
	got := invalidation{
		tags:   []string{"A", "B'1"},
		before: time.Date(2026, 12, 23, 21, 15, 2, 340e6, time.UTC),
	}.sql()
	want := "UPDATE realtime_data SET json_data = jsonb_set(json_data, '{invalid}', 'true')\n" +
		"WHERE tag IN ('A','B''1')\n" +
		"  AND time_tag <= '2026-12-23T21:15:02.340Z'\n" +
		"  AND jsonb_typeof(json_data) = 'object'\n" +
		"  AND json_data->'invalid' IS DISTINCT FROM 'true'::jsonb;\n"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestInvalidateNoMatchWritesNothing(t *testing.T) {
	f := &fakePoints{points: []*fakePoint{{id: 1, tag: "A"}}}
	var queue []invalidation
	if err := invalidatePoints(context.Background(), f, bson.D{}, collect(&queue)); err != nil {
		t.Fatal(err)
	}
	if f.updates != 0 || len(queue) != 0 {
		t.Errorf("updates %d, queue %v", f.updates, queue)
	}
}

func TestOnlyPointsReallyInvalidatedAreQueued(t *testing.T) {
	f := &fakePoints{points: []*fakePoint{
		{id: 1, tag: "A", old: true}, {id: 2, tag: "B", old: true}, {id: 3, tag: "C"},
	}}
	// B is refreshed between the search and the update
	f.onUpdate = func() { f.points[1].old = false }
	var queue []invalidation
	if err := invalidatePoints(context.Background(), f, bson.D{}, collect(&queue)); err != nil {
		t.Fatal(err)
	}
	if len(queue) != 1 || !reflect.DeepEqual(queue[0].tags, []string{"A"}) || queue[0].before.IsZero() {
		t.Errorf("queue %v", queue)
	}
	if !f.points[0].invalid || f.points[1].invalid || f.points[2].invalid {
		t.Error("wrong points marked")
	}
}

func TestInvalidPointsQueuedOnActivation(t *testing.T) {
	f := &fakePoints{points: []*fakePoint{{id: 1, tag: "A", invalid: true}, {id: 2, tag: "B"}}}
	var queue []invalidation
	if err := queueInvalidPoints(context.Background(), f, collect(&queue)); err != nil {
		t.Fatal(err)
	}
	if len(queue) != 1 || !reflect.DeepEqual(queue[0].tags, []string{"A"}) || f.updates != 0 {
		t.Errorf("queue %v, updates %d", queue, f.updates)
	}
}

func TestInvalidationIsSplitInChunks(t *testing.T) {
	f := &fakePoints{}
	for i := range invalidationChunk + 1 {
		f.points = append(f.points, &fakePoint{id: int32(i), tag: "T", old: i == 0 || i == invalidationChunk, invalid: i != 0 && i != invalidationChunk})
	}
	var queue []invalidation
	if err := queueInvalidPoints(context.Background(), f, collect(&queue)); err != nil {
		t.Fatal(err)
	}
	if len(queue) != 1 {
		t.Fatalf("%d entries", len(queue))
	}
	f.points[0].invalid, f.points[invalidationChunk].invalid = true, true
	queue = nil
	if err := queueInvalidPoints(context.Background(), f, collect(&queue)); err != nil {
		t.Fatal(err)
	}
	if len(queue) != 2 || len(queue[0].tags) != invalidationChunk || len(queue[1].tags) != 1 {
		t.Errorf("%d entries", len(queue))
	}
}

func TestInvalidationsFollowTheValuesInTheSQLFile(t *testing.T) {
	inv := invalidation{tags: []string{"A"}, before: time.Now()}
	if got := rtSQLText(nil, nil); got != "" {
		t.Errorf("empty batch: %q", got)
	}
	if got := rtSQLText(nil, []invalidation{inv}); got != "\n"+inv.sql() {
		t.Errorf("only invalidations: %q", got)
	}
	got := rtSQLText([]string{"'A','x','{}'"}, []invalidation{inv, inv})
	if !strings.HasPrefix(got, "WITH ordered_values") || !strings.HasSuffix(got, "\n"+inv.sql()+"\n"+inv.sql()) {
		t.Errorf("values and invalidations: %q", got)
	}
}
