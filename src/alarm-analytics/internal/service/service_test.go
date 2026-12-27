/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"alarm-analytics/internal/store"
	"alarm-analytics/internal/testdb"
)

// site is a plant with one driver, on a clock of its own. The test plays the
// driver, the processor and the loader.
type site struct {
	*testing.T
	m     store.Mongo
	pg    *store.PG
	hist  *pgx.Conn
	c     *Chatter
	now   time.Time
	start time.Time
	gate  bool

	load    map[string]int // changes per 10 s of each point
	changes map[string]int // counted by the gate
	value   map[string]float64
}

var ctx = context.Background()

func newSite(t *testing.T, mode string, gate bool) *site {
	jslog.SetLevel(0)
	s := &site{T: t, hist: testdb.Postgres(t), m: store.Mongo{DB: testdb.Mongo(t)}, gate: gate,
		load: map[string]int{}, changes: map[string]int{}, value: map[string]float64{}}
	s.now = time.Now().Add(-6 * time.Hour).Truncate(time.Second)
	s.start = s.now
	var err error
	s.pg, err = store.OpenPG(ctx, "")
	s.ok(err)
	t.Cleanup(s.pg.Close)
	s.insert("protocolDriverInstances", bson.M{"protocolDriver": "D", "protocolDriverInstanceNumber": 1.0})
	s.insert("protocolConnections", bson.M{"name": "C", "protocolDriver": "D", "protocolDriverInstanceNumber": 1.0,
		"protocolConnectionNumber": 1.0})
	if mode != "" {
		s.insert(store.PoliciesCollection, bson.M{"name": "all", "enabled": true, "order": 1.0, "mode": mode})
	}
	s.c = NewChatter(s.m, s.pg)
	return s
}

func (s *site) ok(err error) {
	s.Helper()
	if err != nil {
		s.Fatal(err)
	}
}

func (s *site) insert(collection string, doc bson.M) {
	s.Helper()
	_, err := s.m.DB.Collection(collection).InsertOne(ctx, doc)
	s.ok(err)
}

func (s *site) point(key int, tag string, more bson.M) {
	s.Helper()
	d := bson.M{"_id": float64(key), "tag": tag, "type": "digital", "group1": "S", "origin": "supervised", "priority": 1.0,
		"protocolSourceConnectionNumber": 1.0, "protocolSourceCommonAddress": 1.0, "protocolSourceObjectAddress": float64(key),
		"alarmState": 1.0, "value": 0.0, "alarmDisabled": false, "alarmed": false}
	for k, v := range more {
		d[k] = v
	}
	s.insert("realtimeData", d)
	text, err := json.Marshal(d)
	s.ok(err)
	_, err = s.hist.Exec(ctx, "INSERT INTO realtime_data VALUES ($1, now(), $2::text::jsonb)", tag, string(text))
	s.ok(err)
}

// run plays the plant for some time.
func (s *site) run(d time.Duration) {
	s.Helper()
	for end := s.now.Add(d); s.now.Before(end); {
		s.step()
		s.ok(s.c.Tick(ctx, s.now))
	}
}

func (s *site) step() {
	s.Helper()
	entries, err := s.m.Entries(ctx)
	s.ok(err)
	throttled := map[string]float64{}
	for _, e := range entries {
		if s.gate {
			throttled[e.Tag] = e.Key
		}
	}
	var rows [][]any
	row := func(tag string, at time.Duration, v float64) {
		rows = append(rows, []any{tag, s.now.Add(at), v, "00000000"})
	}
	row("always", 9900*time.Millisecond, float64(len(s.changes)))
	for tag, n := range s.load {
		if n == 0 {
			continue
		}
		s.changes[tag] += n
		if _, ok := throttled[tag]; ok {
			n = 1
		}
		for i := range n {
			s.value[tag] = 1 - s.value[tag]
			row(tag, time.Duration(i)*10*time.Second/time.Duration(n)+time.Millisecond, s.value[tag])
		}
		_, err := s.m.DB.Collection("realtimeData").UpdateOne(ctx, bson.M{"tag": tag}, bson.M{"$set": bson.M{"value": s.value[tag]}})
		s.ok(err)
	}
	for _, r := range rows {
		_, err := s.hist.Exec(ctx, "INSERT INTO hist(tag, time_tag, value, flags) VALUES ($1, $2, $3, $4::text::bit(8))", r...)
		s.ok(err)
	}
	s.now = s.now.Add(10 * time.Second)
	if s.gate {
		points := bson.A{}
		for tag, key := range throttled {
			points = append(points, bson.M{"pointKey": key, "changes": float64(s.changes[tag]), "discarded": 0.0, "since": s.start})
		}
		_, err := s.m.DB.Collection("protocolConnections").UpdateOne(ctx, bson.M{"protocolConnectionNumber": 1.0},
			bson.M{"$set": bson.M{"stats": bson.M{"timeTag": s.now, "scanRevision": 1.0, "suppressedPoints": points}}})
		s.ok(err)
	}
}

func (s *site) entry(tag string) *store.Entry {
	s.Helper()
	all, err := s.m.Entries(ctx)
	s.ok(err)
	for _, e := range all {
		if e.Tag == tag {
			return &e
		}
	}
	return nil
}

func (s *site) disabled(tag string) bool {
	s.Helper()
	var d struct {
		AlarmDisabled bool `bson:"alarmDisabled"`
	}
	s.ok(s.m.DB.Collection("realtimeData").FindOne(ctx, bson.M{"tag": tag}).Decode(&d))
	return d.AlarmDisabled
}

func (s *site) revision() float64 {
	s.Helper()
	var d struct {
		R float64 `bson:"scanRevision"`
	}
	s.ok(s.m.DB.Collection("protocolDriverInstances").FindOne(ctx, bson.M{"protocolDriver": "D"}).Decode(&d))
	return d.R
}

func (s *site) logged(filter bson.M) int {
	s.Helper()
	n, err := s.m.DB.Collection(store.LogCollection).CountDocuments(ctx, filter)
	s.ok(err)
	return int(n)
}

func TestChatterIsThrottledShelvedAndReleased(t *testing.T) {
	s := newSite(t, "enforce", true)
	s.point(1, "bad", nil)
	s.point(2, "good", nil)
	s.load["bad"], s.load["good"] = 10, 0
	s.run(40 * time.Second)
	e := s.entry("bad")
	if e == nil || e.Level != 1 || e.IntervalSeconds != 10 || e.ObjectAddress != 1.0 || e.Policy != "all" || !e.Auto() {
		t.Fatalf("after 40 s: %+v", e)
	}
	if s.revision() != 1 || s.disabled("bad") {
		t.Errorf("revision %v, disabled %v", s.revision(), s.disabled("bad"))
	}
	s.run(3 * time.Minute)
	if e = s.entry("bad"); e == nil || e.Level != 2 || !s.disabled("bad") || s.revision() != 2 {
		t.Fatalf("not shelved: %+v revision %v", e, s.revision())
	}

	// the service starts again and goes on from the database
	s.c = NewChatter(s.m, s.pg)
	s.run(12 * time.Minute)
	if e = s.entry("bad"); e == nil || e.Level != 2 {
		t.Fatalf("lost at the restart: %+v", e)
	}
	if !e.Until.After(s.now.Add(renewBefore - time.Minute)) {
		t.Errorf("not renewed: %v left", e.Until.Sub(s.now))
	}
	s.load["bad"] = 0
	s.run(9 * time.Minute)
	if s.entry("bad") == nil {
		t.Fatal("released too early")
	}
	before := s.revision()
	s.run(2 * time.Minute)
	if s.entry("bad") != nil || s.disabled("bad") || s.revision() != before+1 {
		t.Errorf("not released: %+v", s.entry("bad"))
	}
	for _, a := range []string{"throttle", "shelve", "release"} {
		if n := s.logged(bson.M{"action": a, "tag": "bad", "observed": false}); n != 1 {
			t.Errorf("%s logged %d times", a, n)
		}
	}
	if s.logged(bson.M{"tag": bson.M{"$ne": "bad"}}) != 0 {
		t.Error("other points were touched")
	}
}

func TestObserveOnlyLogs(t *testing.T) {
	s := newSite(t, "", true) // no policy: the built-in one observes
	s.point(1, "bad", nil)
	s.load["bad"] = 10
	s.run(5 * time.Minute)
	if s.entry("bad") != nil || s.revision() != 0 || s.disabled("bad") {
		t.Error("something was applied")
	}
	if s.logged(bson.M{"action": "throttle", "observed": true}) != 1 || s.logged(bson.M{"action": "shelve", "observed": true}) != 1 ||
		s.logged(bson.M{"observed": false}) != 0 {
		t.Error("wrong log")
	}
}

func TestProtectedPointsAreReported(t *testing.T) {
	s := newSite(t, "enforce", true)
	s.point(1, "p0", bson.M{"priority": 0.0})
	s.point(2, "event", bson.M{"isEvent": true})
	s.point(3, "command", bson.M{"commandOfSupervised": 9.0})
	s.point(4, "calcinput", nil)
	s.point(5, "calc", bson.M{"origin": "calculated", "parcels": []any{4.0}})
	s.point(6, "plcinput", nil)
	s.point(7, "listed", nil)
	s.insert("iec61131Projects", bson.M{"inputs": bson.A{bson.M{"tag": "plcinput"}}})
	s.insert(store.PoliciesCollection, bson.M{"_id": store.SettingsID, "protectedTags": bson.A{"list*"}})
	tags := []string{"p0", "event", "command", "calcinput", "calc", "plcinput", "listed"}
	for _, tag := range tags {
		s.load[tag] = 10
	}
	s.run(5 * time.Minute)
	for _, tag := range tags {
		if s.entry(tag) != nil || s.logged(bson.M{"tag": tag, "action": "report"}) != 1 || s.logged(bson.M{"tag": tag}) != 1 {
			t.Errorf("%s: %+v, %d reports", tag, s.entry(tag), s.logged(bson.M{"tag": tag}))
		}
	}
}

func TestBudgetStopsTheShelving(t *testing.T) {
	s := newSite(t, "enforce", true)
	s.ok(s.m.CreateSystemPoint(ctx, budgetKey, BudgetTag, "x", "TOO MANY", "NORMAL"))
	tags := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	for i, tag := range tags {
		s.point(i+1, tag, nil)
		s.load[tag] = 10
	}
	s.run(4 * time.Minute)
	shelved := 0
	for _, tag := range tags {
		if e := s.entry(tag); e == nil {
			t.Errorf("%s is not throttled", tag)
		} else if e.Level == 2 {
			shelved++
		}
	}
	var d bson.M
	s.ok(s.m.DB.Collection("realtimeData").FindOne(ctx, bson.M{"tag": BudgetTag}).Decode(&d))
	src, _ := d["sourceDataUpdate"].(bson.M)
	if shelved != 5 || src["valueAtSource"] != 1.0 {
		t.Errorf("%d shelved, system point %v", shelved, src)
	}
}

func TestDriverWithoutGate(t *testing.T) {
	s := newSite(t, "enforce", false)
	s.point(1, "bad", nil)
	s.load["bad"] = 10
	s.run(40 * time.Second)
	if e := s.entry("bad"); e == nil || e.Level != 2 || !s.disabled("bad") {
		t.Fatalf("not shelved: %+v", e)
	}
	s.load["bad"] = 0
	s.run(12 * time.Minute)
	if s.entry("bad") != nil || s.disabled("bad") {
		t.Error("not released")
	}
}

func TestPersonsDecide(t *testing.T) {
	s := newSite(t, "enforce", true)
	s.point(1, "bad", nil)
	s.load["bad"] = 10
	s.run(40 * time.Second)
	// released by hand, through the server
	_, err := s.m.Release(ctx, *s.entry("bad"), "ann", "")
	s.ok(err)
	s.run(10 * time.Minute)
	if s.entry("bad") != nil {
		t.Error("suppressed again right after a person released it")
	}
	// shelved by hand: stays, whatever the traffic, until its time is over
	s.load["bad"] = 0
	e := store.Entry{Key: 1, Tag: "bad", Type: "digital", Connection: 1, Level: 2, IntervalSeconds: 60, By: "ann",
		Since: s.now, Until: s.now.Add(30 * time.Minute)}
	_, err = s.m.Shelve(ctx, e, true)
	s.ok(err)
	s.run(29 * time.Minute)
	if s.entry("bad") == nil || !s.disabled("bad") {
		t.Fatal("the entry of a person was dropped")
	}
	s.run(2 * time.Minute)
	if s.entry("bad") != nil || s.disabled("bad") {
		t.Error("not released at its end")
	}
}

// A person stopped the scan of a chattering point, that was shelved before.
// The automatic control must neither throttle, renew nor release it.
func TestScanOffStaysUntilItsEnd(t *testing.T) {
	s := newSite(t, "enforce", true)
	s.point(1, "bad", nil)
	s.load["bad"] = 10
	e := store.Entry{Key: 1, Tag: "bad", Type: "digital", Connection: 1, Level: 2, ScanMode: "throttled",
		IntervalSeconds: 60, By: "ann", Since: s.now, Until: s.now.Add(time.Hour)}
	_, err := s.m.Shelve(ctx, e, true)
	s.ok(err)
	until := s.now.Add(3 * time.Hour)
	_, err = s.m.DB.Collection("pointSuppressions").UpdateOne(ctx, bson.M{"_id": 1.0},
		bson.M{"$set": bson.M{"level": 3.0, "scanMode": "off", "until": until}})
	s.ok(err)
	s.run(20 * time.Minute)
	s.load["bad"] = 0 // the driver sends nothing: quiet, but not a reason to release
	s.run(160*time.Minute - 10*time.Second)
	got := s.entry("bad")
	if got == nil || got.Level != 3 || got.ScanMode != "off" || got.By != "ann" || !got.SetAlarmDisabled ||
		got.Until.Sub(until).Abs() > time.Second || !s.disabled("bad") {
		t.Fatalf("the entry was changed: %+v", got)
	}
	if s.c.Status.ScanOff != 1 || s.c.Status.Shelved != 0 {
		t.Errorf("status %+v", s.c.Status)
	}
	if n := s.logged(bson.M{"action": bson.M{"$in": bson.A{"throttle", "shelve", "release"}}}); n != 0 {
		t.Errorf("%d actions on it", n)
	}
	s.run(time.Minute)
	if s.entry("bad") != nil || s.disabled("bad") {
		t.Error("not released at its end")
	}
	if s.logged(bson.M{"action": "release", "level": 3.0, "reason": "time is over"}) != 1 {
		t.Error("the end is not in the log")
	}
}

// The service was down longer than its entries last.
func TestStartAfterALongStop(t *testing.T) {
	s := newSite(t, "enforce", true)
	s.point(1, "bad", nil)
	s.load["bad"] = 10
	s.run(4 * time.Minute)
	if !s.disabled("bad") {
		t.Fatal("not shelved")
	}
	s.load["bad"] = 0
	s.now = s.now.Add(2 * time.Hour)
	s.c = NewChatter(s.m, s.pg)
	s.run(20 * time.Second)
	if s.entry("bad") != nil || s.disabled("bad") {
		t.Error("the alarms stay disabled")
	}
}

// Interrupted between the two writes of the shelving.
func TestStartFinishesTheShelving(t *testing.T) {
	s := newSite(t, "enforce", true)
	s.point(1, "bad", nil)
	s.ok(s.m.Throttle(ctx, store.Entry{Key: 1, Tag: "bad", Type: "digital", Connection: 1, Level: 2, By: store.AutoUser,
		SetAlarmDisabled: true, Applying: true, Since: s.now, Until: s.now.Add(time.Hour)}))
	s.run(10 * time.Second)
	if e := s.entry("bad"); !s.disabled("bad") || e == nil || e.Applying {
		t.Errorf("not finished: %+v", e)
	}
	if s.revision() != 1 {
		t.Error("the driver was not told")
	}
}
