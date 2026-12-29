/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package tagfeed

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"telegraf-go/internal/config"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestFeed(t *testing.T) {
	uri := os.Getenv("JS_TG_TEST_MONGO")
	if uri == "" {
		t.Skip("JS_TG_TEST_MONGO is not set")
	}
	ctx := context.Background()
	cli, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	db := cli.Database(fmt.Sprintf("tg_pub_%d", time.Now().UnixNano()))
	defer func() {
		_ = db.Drop(ctx)
		_ = cli.Disconnect(ctx)
	}()
	coll := db.Collection("realtimeData")
	at := time.UnixMilli(1_798_000_000_000)
	doc := func(id float64, tag, group, kind string, value float64, more bson.M) bson.M {
		d := bson.M{"_id": id, "tag": tag, "group1": group, "group2": "", "type": kind, "origin": "supervised",
			"value": value, "valueString": "", "invalid": false, "timeTag": at, "timeTagAtSource": nil}
		for k, v := range more {
			d[k] = v
		}
		return d
	}
	source := at.Add(-time.Second)
	_, err = coll.InsertMany(ctx, []any{
		doc(1, "A1", "A", "analog", 1.5, bson.M{"timeTagAtSource": source, "timeTagAtSourceOk": true}),
		doc(2, "A2", "A", "digital", 1, bson.M{"timeTagAtSource": source, "timeTagAtSourceOk": false}),
		doc(3, "A3", "A", "string", 0, bson.M{"valueString": "run"}),
		doc(4, "B1", "B", "analog", 2, bson.M{"invalid": true}),
		doc(5, "B2", "B", "analog", 2, nil),
		doc(6, "A4", "A", "analog", 2, bson.M{"origin": "command"}),
		doc(7, "A5", "A", "analog", 2, bson.M{"timeTag": nil}), // never had a value
		doc(8, "A6", "A", "json", 2, nil),
		doc(-1, "S", "A", "analog", 2, nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	f := New(db, config.Source{Group1: []string{"A"}, Tags: []string{"B1"}, Measurement: "m"})
	now := at.Add(time.Minute)
	read := func(commit bool) map[string]Value {
		t.Helper()
		body, n, done, err := f.Read(ctx, now)
		var list []Value
		if err != nil || json.Unmarshal(body, &list) != nil || list == nil || len(list) != n {
			t.Fatalf("%s, %d, %v", body, n, err)
		}
		out := map[string]Value{}
		for _, v := range list {
			out[v.Tag] = v
		}
		if commit {
			done()
		}
		return out
	}
	set := func(id float64, set bson.M) {
		t.Helper()
		if _, err := coll.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": set}); err != nil {
			t.Fatal(err)
		}
	}

	read(false)
	all := read(true) // what was not handed over comes again
	if len(all) != 4 {
		t.Fatalf("%v", all)
	}
	if v := all["A1"]; v.Name != "m" || v.Group1 != "A" || *v.Value != 1.5 || v.Text != nil || v.Time != source.UnixMilli() {
		t.Errorf("%+v", v)
	}
	if v := all["A2"]; *v.Value != 1 || v.Time != at.UnixMilli() {
		t.Errorf("a source time that is not good was used: %+v", v)
	}
	if v := all["A3"]; v.Value != nil || *v.Text != "run" {
		t.Errorf("%+v", v)
	}
	if !all["B1"].Invalid {
		t.Error("quality lost")
	}

	now = now.Add(time.Second)
	if got := read(true); len(got) != 0 {
		t.Errorf("unchanged values sent: %v", got)
	}
	set(1, bson.M{"value": 2.5, "timeTagAtSource": at.Add(time.Second)})
	set(4, bson.M{"invalid": false}) // without a new time
	got := read(true)
	if len(got) != 2 || got["A1"].Time != at.Add(time.Second).UnixMilli() || got["B1"].Time != now.UnixMilli() {
		t.Errorf("%+v", got)
	}
	now = now.Add(FullPeriod)
	got = read(true)
	if len(got) != 4 || got["B1"].Time != now.Add(-FullPeriod).UnixMilli() {
		t.Errorf("not all after the period: %+v", got)
	}

	every := New(db, config.Source{Measurement: "m"})
	list, err := every.Snapshot(ctx)
	var tags []string
	for _, v := range list {
		tags = append(tags, v.Tag)
	}
	slices.Sort(tags)
	if err != nil || !slices.Equal(tags, []string{"A1", "A2", "A3", "B1", "B2"}) {
		t.Errorf("%v, %v", tags, err)
	}
}
