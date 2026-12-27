/*
 * IEC 60870-5-101/104 protocol drivers for {json:scada} - scan control tests
 * {json:scada} - Copyright (c) 2020 - 2026 - Ricardo L. Olsen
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

package cliapp

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"iec60870-5/internal/conv"
	"iec60870-5/internal/model"
	"iec60870-5/internal/testmongo"
)

func gateEngine(uri, database string, conns ...float64) *Engine {
	jslog.SetLevel(0)
	e := New(jsconfig.Config{MongoConnectionString: uri, MongoDatabaseName: database},
		"IEC60870-5-104", 1, func() bool { return true })
	for _, n := range conns {
		e.Conns = append(e.Conns, &Conn{Cfg: model.ConnCfg{Name: "T", ProtocolConnectionNumber: n}})
	}
	return e
}

func (e *Engine) queued() (out []float64) {
	for len(e.dataQ) > 0 {
		out = append(out, (<-e.dataQ).Value)
	}
	return out
}

func suppression(id, conn float64, ca, ioa any, seconds float64, until time.Time) bson.M {
	return bson.M{"_id": id, "protocolSourceConnectionNumber": conn, "protocolSourceCommonAddress": ca,
		"protocolSourceObjectAddress": ioa, "scanMode": "throttled", "intervalSeconds": seconds, "until": until}
}

func TestScanGateHoldsSuppressedPoints(t *testing.T) {
	e := gateEngine("", "x", 1, 2)
	now := time.Now()
	// addresses may be configured as text
	e.applySuppressions(now, []bson.M{suppression(7, 1, "3", "100", 10, now.Add(time.Hour))})
	v := func(conn, ioa int, x float64) conv.IecValue {
		return conv.IecValue{ConnNumber: conn, CommonAddress: 3, Address: ioa, Value: x}
	}
	e.EnqueueValues([]conv.IecValue{v(1, 100, 1), v(1, 100, 2), v(1, 101, 3), v(2, 100, 4), v(1, 100, 5)})
	if q := e.queued(); len(q) != 3 || q[0] != 1 || q[1] != 3 || q[2] != 4 {
		t.Fatalf("queued %v, want the first value of the point and the other points", q)
	}
	st := e.AddScanStats(bson.M{}, 1)
	list, _ := st[jsscan.StatsPointsField].(bson.A)
	if len(list) != 1 || list[0].(bson.M)["pointKey"] != 7.0 || list[0].(bson.M)["changes"] != 2.0 {
		t.Fatalf("stats %v", st)
	}
	if _, ok := e.AddScanStats(bson.M{}, 2)[jsscan.StatsPointsField]; ok {
		t.Error("the other connection reports the point")
	}
	e.scanGate.Flush(now.Add(11*time.Second), e.enqueueValue)
	if q := e.queued(); len(q) != 1 || q[0] != 5 {
		t.Fatalf("queued %v, want the final value", q)
	}

	// a value held from before a link loss must not make the point valid
	e.EnqueueValues([]conv.IecValue{v(1, 100, 6)})
	e.dropHeld(1)
	e.scanGate.Flush(now.Add(time.Minute), e.enqueueValue)
	if q := e.queued(); len(q) != 0 {
		t.Fatalf("queued %v after the link loss", q)
	}
}

func TestScanOff(t *testing.T) {
	e := gateEngine("", "x", 1, 2)
	now := time.Now()
	off := suppression(7, 1, 3.0, 100.0, 0, now.Add(time.Hour))
	other := suppression(8, 2, 3.0, 100.0, 0, now.Add(time.Hour))
	off["scanMode"], other["scanMode"] = "off", "off"
	e.applySuppressions(now, []bson.M{off, other})
	e.EnqueueValues([]conv.IecValue{{ConnNumber: 1, CommonAddress: 3, Address: 100, Value: 1}, {ConnNumber: 1, CommonAddress: 3, Address: 100, Value: 2}})
	e.scanGate.Flush(now.Add(time.Minute), e.enqueueValue)
	if q := e.queued(); len(q) != 0 {
		t.Fatalf("queued %v with the scan off", q)
	}
	e.applySuppressions(now.Add(time.Minute), nil)
	e.scanGate.Flush(now.Add(time.Minute), e.enqueueValue)
	if q := e.queued(); len(q) != 1 || q[0] != 2 {
		t.Fatalf("queued %v, want the last value", q)
	}
	// only the connection that received nothing for its point asks for it
	if e.Conns[0].GIAsked() || !e.Conns[1].GIAsked() || e.Conns[1].GIAsked() {
		t.Fatal("wrong general interrogations")
	}
}

// The point is shown as not scanned, also when the driver writes a value that
// was already on its way, and a restart does not write it again.
func TestScanOffMarksThePoint(t *testing.T) {
	uri, client := testmongo.Start(t)
	ctx := context.Background()
	db := client.Database("scangate_" + bson.NewObjectID().Hex())
	defer db.Drop(ctx)
	points := db.Collection(jsmongo.RealtimeDataCollectionName)
	now := time.Now()
	source := bson.M{"valueAtSource": 5.0, "timeTag": now, "invalidAtSource": false}
	if _, err := points.InsertOne(ctx, bson.M{"_id": 1.0, "invalid": false, "blockedAtSource": false, "sourceDataUpdate": source}); err != nil {
		t.Fatal(err)
	}
	doc := suppression(1, 1, 3.0, 100.0, 0, now.Add(time.Hour))
	doc["scanMode"] = "off"
	if _, err := db.Collection(jsscan.CollectionName).InsertOne(ctx, doc); err != nil {
		t.Fatal(err)
	}
	read := func() (p bson.M) {
		t.Helper()
		if err := points.FindOne(ctx, bson.M{"_id": 1.0}).Decode(&p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	marked := func() bool {
		p := read()
		sdu := jsmongo.GetDoc(p, "sourceDataUpdate")
		return p["invalid"] == true && p["notTopicalAtSource"] == true && sdu["blockedAtSource"] == true &&
			sdu["invalidAtSource"] == true && sdu["valueAtSource"] == 5.0
	}
	inst := bson.M{jsscan.RevisionField: 1.0}
	e := gateEngine(uri, db.Name(), 1)
	e.ScanInstance(db, inst, true)
	if !marked() {
		t.Fatalf("not marked: %v", read())
	}
	// a value sent before
	if _, err := points.UpdateOne(ctx, bson.M{"_id": 1.0}, bson.M{"$set": bson.M{"invalid": false, "notTopicalAtSource": false, "blockedAtSource": false, "sourceDataUpdate": source}}); err != nil {
		t.Fatal(err)
	}
	e.ScanInstance(db, inst, true)
	if !marked() {
		t.Fatal("not marked again")
	}
	before := jsmongo.GetTime(read(), "timeTag")
	e2 := gateEngine(uri, db.Name(), 1)
	for range 4 {
		e2.ScanInstance(db, inst, true)
	}
	if !jsmongo.GetTime(read(), "timeTag").Equal(before) {
		t.Fatal("a restart wrote the point again")
	}
	if st := e2.AddScanStats(bson.M{}, 1); st[jsscan.StatsOffField] != true {
		t.Fatalf("%v", st)
	}
}

func TestScanInstance(t *testing.T) {
	uri, client := testmongo.Start(t)
	ctx := context.Background()
	db := client.Database("scangate_" + bson.NewObjectID().Hex())
	defer db.Drop(ctx)
	col := db.Collection(jsscan.CollectionName)
	now := time.Now()
	for _, d := range []bson.M{
		suppression(1, 1, 3.0, 100.0, 10, now.Add(time.Hour)),
		suppression(2, 1, 3.0, 101.0, 10, now.Add(-time.Second)), // ended
		suppression(3, 9, 3.0, 102.0, 10, now.Add(time.Hour)),    // another instance
	} {
		if _, err := col.InsertOne(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	e := gateEngine(uri, db.Name(), 1)

	// never suppressed, or standby: no read at all (it would crash here)
	e.ScanInstance(nil, bson.M{}, false)
	e.ScanInstance(nil, bson.M{}, true)
	if e.scanGate.Len() != 0 {
		t.Fatal("entries without a revision")
	}
	e.ScanInstance(db, bson.M{jsscan.RevisionField: 1.0}, true)
	if n := e.scanGate.Len(); n != 1 {
		t.Fatalf("%d entries, want the open one of this instance", n)
	}
	// the same revision is not read again
	e.ScanInstance(nil, bson.M{jsscan.RevisionField: 1.0}, true)

	// a failed read keeps the entries, and is tried again
	bad, err := jsmongo.Connect(jsconfig.Config{MongoConnectionString: "mongodb://127.0.0.1:1/?serverSelectionTimeoutMS=200", MongoDatabaseName: "x"})
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Disconnect(ctx)
	e.ScanInstance(bad.Database("x"), bson.M{jsscan.RevisionField: 2.0}, true)
	if e.scanGate.Len() != 1 || e.scanLoader.Revision() != 1 {
		t.Fatal("a failed read changed the entries")
	}
	if _, err := col.DeleteMany(ctx, bson.M{}); err != nil {
		t.Fatal(err)
	}
	e.ScanInstance(db, bson.M{jsscan.RevisionField: 2.0}, true)
	e.scanGate.Flush(time.Now(), e.enqueueValue)
	if e.scanGate.Len() != 0 {
		t.Fatal("a released point is still suppressed")
	}

	// after a takeover the entries are read again with the same revision
	if _, err := col.InsertOne(ctx, suppression(4, 1, 3.0, 104.0, 10, now.Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	e.ScanInstance(db, bson.M{jsscan.RevisionField: 2.0}, false)
	e.ScanInstance(db, bson.M{jsscan.RevisionField: 2.0}, true)
	if e.scanGate.Len() != 1 {
		t.Fatal("the entries were not read when the node became active")
	}
}

// Throttled points work the same when values go to the source data queue.
func TestScanGateWithSourceQueue(t *testing.T) {
	uri, client := testmongo.Start(t)
	ctx := context.Background()
	db := client.Database("scangate_" + bson.NewObjectID().Hex())
	defer db.Drop(ctx)
	if _, err := db.Collection(jsmongo.RealtimeDataCollectionName).InsertOne(ctx, bson.M{"_id": 1.0, "tag": "T1",
		"protocolSourceConnectionNumber": float64(testConn), "protocolSourceCommonAddress": float64(testCA),
		"protocolSourceObjectAddress": float64(testIOA)}); err != nil {
		t.Fatal(err)
	}
	e := gateEngine(uri, db.Name(), float64(testConn))
	e.EnableSourceQueue()
	e.applySuppressions(time.Now(), []bson.M{suppression(1, float64(testConn), float64(testCA), float64(testIOA), 1, time.Now().Add(time.Hour))})
	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	go e.RunMongoWriter()
	go e.RunScanGate(runCtx)
	const n = 100
	start := time.Now()
	for i := range n {
		e.EnqueueValues([]conv.IecValue{testValue(float64(i))})
	}
	q := db.Collection(SourceDataQueueCollectionName)
	deadline := time.Now().Add(20 * time.Second)
	for {
		got, _ := queuedValues(t, ctx, q)
		if len(got) == 2 && got[0] == 0 && got[1] == n-1 {
			// the reader looks only at the last second of time tags, and the
			// value was held for a second
			var last struct {
				TimeTag time.Time `bson:"timeTag"`
			}
			if err := q.FindOne(ctx, bson.M{}, options.FindOne().SetSort(bson.M{"timeTag": -1})).Decode(&last); err != nil {
				t.Fatal(err)
			}
			if d := last.TimeTag.Sub(start); d < 700*time.Millisecond {
				t.Fatalf("the held value has the time of its reception, %v after the start", d)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("queued %v, want the first and the last value", got)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
