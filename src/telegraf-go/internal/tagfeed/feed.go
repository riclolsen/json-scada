/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package tagfeed gives telegraf the values of the tags of an output
// connection. It reads the points each time telegraf asks for them, so it puts
// no load on the change streams, and none at all while telegraf does not run.
package tagfeed

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sync"
	"time"

	"telegraf-go/internal/config"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	// MaxTags is the most tags of one connection.
	MaxTags = 20000
	// FullPeriod is how often all the values are sent again, for a target that
	// lost some.
	FullPeriod = 10 * time.Minute
)

// Keys of a value, as telegraf reads them. The name and the time are not
// fields of the metric.
const (
	KeyName = "name"
	KeyTime = "time"
	KeyText = "text"
)

// TagKeys are the tags of a metric.
var TagKeys = []string{"tag", "group1", "group2", "group3"}

// Value is a tag as one metric: digitals are 0 or 1.
type Value struct {
	Name   string   `json:"name" bson:"name"`
	Time   int64    `json:"time" bson:"time"` // ms
	Tag    string   `json:"tag" bson:"tag"`
	Group1 string   `json:"group1,omitempty" bson:"group1,omitempty"`
	Group2 string   `json:"group2,omitempty" bson:"group2,omitempty"`
	Group3 string   `json:"group3,omitempty" bson:"group3,omitempty"`
	Value  *float64 `json:"value,omitempty" bson:"value,omitempty"`
	Text   *string  `json:"text,omitempty" bson:"text,omitempty"`
	// Invalid is the quality of the point.
	Invalid bool `json:"invalid" bson:"invalid"`
}

// state is what of a value makes it a change.
type state struct {
	value   float64
	text    string
	invalid bool
	time    int64
}

func (v Value) state() state {
	s := state{invalid: v.Invalid, time: v.Time}
	if v.Value != nil {
		s.value = *v.Value
	}
	if v.Text != nil {
		s.text = *v.Text
	}
	return s
}

// Feed gives the changes to one run of telegraf.
type Feed struct {
	coll   *mongo.Collection
	source config.Source

	mu   sync.Mutex
	sent map[string]state // by tag
	full time.Time        // when all were sent
}

// New returns a feed that begins with all the values.
func New(db *mongo.Database, source config.Source) *Feed {
	return &Feed{coll: db.Collection(jsmongo.RealtimeDataCollectionName), source: source, sent: map[string]state{}}
}

func (f *Feed) filter() bson.M {
	filter := bson.M{"_id": bson.M{"$gt": 0}, "origin": bson.M{"$ne": "command"},
		"type": bson.M{"$in": bson.A{"digital", "analog", "string"}}}
	var any bson.A
	if len(f.source.Group1) > 0 {
		any = append(any, bson.M{"group1": bson.M{"$in": f.source.Group1}})
	}
	if len(f.source.Tags) > 0 {
		any = append(any, bson.M{"tag": bson.M{"$in": f.source.Tags}})
	}
	if any != nil {
		filter["$or"] = any
	}
	return filter
}

var projection = bson.M{"_id": 0, "tag": 1, "type": 1, "group1": 1, "group2": 1, "group3": 1, "value": 1, "valueString": 1,
	"invalid": 1, "timeTag": 1, "timeTagAtSource": 1, "timeTagAtSourceOk": 1}

// Snapshot reads the selected points.
func (f *Feed) Snapshot(ctx context.Context) ([]Value, error) {
	docs, err := jsmongo.FindAll(ctx, f.coll, f.filter(), options.Find().SetProjection(projection).SetLimit(MaxTags+1))
	if err != nil {
		return nil, err
	}
	if len(docs) > MaxTags {
		return nil, fmt.Errorf("the source selects more than %d tags", MaxTags)
	}
	out := make([]Value, 0, len(docs))
	for _, d := range docs {
		if v, ok := f.value(d); ok {
			out = append(out, v)
		}
	}
	return out, nil
}

// value is a point as a metric. One that never had a value is left out.
func (f *Feed) value(d bson.M) (Value, bool) {
	str := func(k string) string { return jsmongo.GetString(d, k, "") }
	v := Value{Name: f.source.Measurement, Tag: str("tag"), Group1: str("group1"), Group2: str("group2"),
		Group3: str("group3"), Invalid: jsmongo.GetBool(d, "invalid", false)}
	at := jsmongo.GetTime(d, "timeTagAtSource")
	if at.IsZero() || !jsmongo.GetBool(d, "timeTagAtSourceOk", true) {
		at = jsmongo.GetTime(d, "timeTag")
	}
	if v.Tag == "" || at.IsZero() {
		return v, false
	}
	v.Time = at.UnixMilli()
	if str("type") == "string" {
		text := str("valueString")
		v.Text = &text
		return v, true
	}
	n := jsmongo.GetDouble(d, "value", 0)
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return v, false
	}
	v.Value = &n
	return v, true
}

// Read gives the values that changed since those of the last commit, and how
// many. commit is called once they were handed over.
func (f *Feed) Read(ctx context.Context, now time.Time) (body []byte, count int, commit func(), err error) {
	values, err := f.Snapshot(ctx)
	if err != nil {
		return nil, 0, nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	full := now.Sub(f.full) >= FullPeriod
	next := make(map[string]state, len(values))
	changed := []Value{}
	for _, v := range values {
		old, was := f.sent[v.Tag]
		s := v.state()
		same := was && old.value == s.value && old.text == s.text && old.invalid == s.invalid
		if same && !full {
			next[v.Tag] = old
			continue
		}
		if was && !same && s.time <= old.time {
			// a change without a time of its own, as of the quality, must
			// not take the place of the value before it
			v.Time = now.UnixMilli()
			s.time = v.Time
		} else if same {
			v.Time = max(v.Time, old.time)
			s.time = v.Time
		}
		next[v.Tag] = s
		changed = append(changed, v)
	}
	body, err = json.Marshal(changed)
	if err != nil {
		return nil, 0, nil, err
	}
	return body, len(changed), func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.sent = next
		if full {
			f.full = now
		}
	}, nil
}
