/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package itest holds the MongoDB integration tests of the driver. They
// run only when JS_TEST_MONGO_URI names a disposable replica set (change
// streams need one), for example
//
//	docker run -d --rm --name iec61131-test-mongo -p 127.0.0.1:27099:27017 mongo:8.0 --replSet rs0
//	docker exec iec61131-test-mongo mongosh --eval 'rs.initiate()'
//	JS_TEST_MONGO_URI='mongodb://127.0.0.1:27099/?directConnection=true' go test ./internal/itest/
//
// Each test uses its own database, dropped at the end.
package itest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"iec61131-go/internal/commands"
	"iec61131-go/internal/engine"
	"iec61131-go/internal/mongoio"
	"iec61131-go/internal/project"
	"iec61131-go/internal/retainstore"

	nio "github.com/joyautomation/nautilus/io"
	"github.com/joyautomation/nautilus/retain"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func testDB(t *testing.T) *mongo.Database {
	t.Helper()
	uri := os.Getenv("JS_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("JS_TEST_MONGO_URI not set")
	}
	cli, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	db := cli.Database(fmt.Sprintf("iec61131_itest_%d", time.Now().UnixNano()))
	t.Cleanup(func() {
		_ = db.Drop(context.Background())
		_ = cli.Disconnect(context.Background())
	})
	return db
}

func TestMongoInputsAndOutputs(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	rt := db.Collection("realtimeData")
	old := time.Now().Add(-time.Hour)
	_, err := rt.InsertMany(ctx, []any{
		bson.M{"_id": 1.0, "tag": "A", "type": "analog", "value": 12.5, "invalid": false, "timeTag": time.Now()},
		bson.M{"_id": 2.0, "tag": "B", "type": "digital", "value": 1.0, "invalid": true, "timeTag": time.Now()},
		bson.M{"_id": 3.0, "tag": "C", "type": "analog", "value": 1e12, "invalid": false, "timeTag": old},
		bson.M{"_id": 10.0, "tag": "OUT", "type": "analog", "value": 0.0, "invalid": false},
	})
	if err != nil {
		t.Fatal(err)
	}
	publishing := atomic.Bool{}
	publishing.Store(true)
	d := &mongoio.Driver{Coll: rt, ConnNumber: 7, Originator: "IEC61131|7", MaxAge: time.Minute,
		Publishing: publishing.Load, Faulted: func() bool { return false }}
	d.SetBindings([]mongoio.InputBinding{
		{Variable: "A", Tag: "A", ID: 1.0, Field: project.FieldValue, Kind: engine.KindReal, QualityVariable: "A_Bad"},
		{Variable: "B", Tag: "B", ID: 2.0, Field: project.FieldValue, Kind: engine.KindBool},
		{Variable: "C", Tag: "C", ID: 3.0, Field: project.FieldValue, Kind: engine.KindInt, Bits: 16},
		{Variable: "D", Tag: "D", ID: 99.0, Field: project.FieldValue, Kind: engine.KindReal},
	}, []mongoio.OutputBinding{{ID: 10.0, Tag: "OUT", Path: "Out", Root: "Out", TagType: "analog"}})

	if !d.InputsReady() {
		t.Fatal("inputs not ready after a read")
	}
	vals, err := d.ReadInputs()
	if err != nil {
		t.Fatal(err)
	}
	if vals["A"] != 12.5 || vals["A_Bad"] != false || vals["B"] != true || vals["C"] != int64(32767) {
		t.Fatalf("values %v", vals)
	}
	q := d.Quality()
	if q["B"] != nio.Bad || q["C"] != nio.Stale || q["D"] != nio.NotConnected || q["A"] != nio.Good {
		t.Fatalf("quality %v", q)
	}
	if c := d.Counters(); c.Clamps != 2 || c.InputsUnresolved != 1 || c.InputsBad != 3 { // two reads: InputsReady and ReadInputs
		t.Fatalf("counters %+v", c)
	}

	if err := d.WriteOutputs(nio.Values{"Out": 3.25}); err != nil {
		t.Fatal(err)
	}
	var got struct {
		SDU bson.M `bson:"sourceDataUpdate"`
	}
	if err := rt.FindOne(ctx, bson.M{"_id": 10.0}).Decode(&got); err != nil {
		t.Fatal(err)
	}
	sdu := got.SDU
	if sdu == nil || sdu["valueAtSource"] != 3.25 || sdu["invalidAtSource"] != false || sdu["originator"] != "IEC61131|7" {
		t.Fatalf("sourceDataUpdate %v", sdu)
	}
	if v := sdu["timeTagAtSource"]; v != nil {
		t.Fatalf("timeTagAtSource %v: digital changes would become SOE", v)
	}

	// standby: nothing written
	publishing.Store(false)
	_ = d.WriteOutputs(nio.Values{"Out": 9.0})
	_ = rt.FindOne(ctx, bson.M{"_id": 10.0}).Decode(&got)
	if v := got.SDU["valueAtSource"]; v != 3.25 {
		t.Fatalf("standby wrote %v", v)
	}
}

func TestRetainStoreConflict(t *testing.T) {
	db := testDB(t)
	coll := db.Collection(project.RetainCollection)
	a := &retainstore.Store{Coll: coll, ConnNumber: 5, ProjectName: "p", NodeName: "n1"}
	if st, err := a.Load(); err != nil || len(st.Tags) != 0 {
		t.Fatalf("empty load: %v %v", st, err)
	}
	if err := a.Save(retain.State{Tags: map[string]any{"SP": 42.0}}); err != nil {
		t.Fatal(err)
	}
	b := &retainstore.Store{Coll: coll, ConnNumber: 5, ProjectName: "p", NodeName: "n2"}
	st, err := b.Load()
	if err != nil || st.Tags["SP"] != 42.0 {
		t.Fatalf("load: %v %v", st, err)
	}
	if err := b.Save(retain.State{Tags: map[string]any{"SP": 43.0}}); err != nil {
		t.Fatal(err)
	}
	// a saved before b: its sequence is stale now
	if err := a.Save(retain.State{Tags: map[string]any{"SP": 1.0}}); !errors.Is(err, retain.ErrConflict) {
		t.Fatalf("stale save: %v, want ErrConflict", err)
	}
}

func TestCommandsWatch(t *testing.T) {
	db := testDB(t)
	coll := db.Collection("commandsQueue")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan bson.M, 4)
	go commands.Watch(ctx, coll, map[int]func(bson.M){7: func(d bson.M) { got <- d }})
	time.Sleep(500 * time.Millisecond) // the stream starts from now

	_, _ = coll.InsertOne(ctx, bson.M{"protocolSourceConnectionNumber": 8.0, "protocolSourceObjectAddress": "X", "timeTag": time.Now()})
	_, _ = coll.InsertOne(ctx, bson.M{"protocolSourceConnectionNumber": 7.0, "protocolSourceObjectAddress": "SP", "value": 5.0, "timeTag": time.Now()})
	select {
	case d := <-got:
		if d["protocolSourceObjectAddress"] != "SP" {
			t.Fatalf("got %v", d)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no command delivered")
	}
	select {
	case d := <-got:
		t.Fatalf("command of another connection delivered: %v", d)
	case <-time.After(300 * time.Millisecond):
	}
}
