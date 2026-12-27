/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package service

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"alarm-analytics/internal/correlator"
	"alarm-analytics/internal/pipeline"
	"alarm-analytics/internal/scada"
	"alarm-analytics/internal/score"
	"alarm-analytics/internal/sim"
	"alarm-analytics/internal/store"
	"alarm-analytics/internal/testdb"
)

// storm plays the alarms of a scenario into alarmsData, on its own clock.
type storm struct {
	*testing.T
	m    store.Mongo
	pg   *store.PG
	hist *pgx.Conn
	in   *Incidents
	now  time.Time

	sc     *sim.Scenario
	alarms []scada.Alarm
	docs   []bson.ObjectID // by index of alarms
	number map[bson.ObjectID]int
	late   map[int]time.Duration // alarms written later than their time, by index
	done   map[int]bool
}

func newStorm(t *testing.T) *storm {
	jslog.SetLevel(0)
	s := &storm{T: t, hist: testdb.Postgres(t), m: store.Mongo{DB: testdb.Mongo(t)}, number: map[bson.ObjectID]int{},
		late: map[int]time.Duration{}, done: map[int]bool{}}
	var err error
	s.pg, err = store.OpenPG(ctx, "")
	s.ok(err)
	t.Cleanup(s.pg.Close)
	s.ok(s.m.EnsureIncidentIndexes(ctx))
	s.in = NewIncidents(s.m, s.pg)
	return s
}

func (s *storm) ok(err error) {
	s.Helper()
	if err != nil {
		s.Fatal(err)
	}
}

func (s *storm) insert(collection string, docs ...any) {
	s.Helper()
	_, err := s.m.DB.Collection(collection).InsertMany(ctx, docs)
	s.ok(err)
}

const linkTag = "_System.Conn.Link_1.Status"

func (s *storm) set(collection string, filter, fields bson.M) {
	s.Helper()
	_, err := s.m.DB.Collection(collection).UpdateOne(ctx, filter, bson.M{"$set": fields})
	s.ok(err)
}

func (s *storm) scenario(name string, site *sim.Site, seed uint64) {
	s.Helper()
	spec, err := sim.Find(name)
	s.ok(err)
	s.sc = spec.Build(site, seed)
	s.alarms, _ = pipeline.Alarms(s.sc)
	s.now = s.sc.Start
	for i := range s.alarms {
		s.docs = append(s.docs, bson.NewObjectIDFromTimestamp(s.alarms[i].Time))
		s.number[s.docs[i]] = i
	}
	conns := map[int]bool{}
	var points []any
	for _, id := range s.sc.Site.IDs {
		p := s.sc.Site.Points[id]
		conns[p.Connection] = true
		d := bson.M{"_id": float64(id), "tag": p.Tag, "description": p.Description, "group1": p.Group1, "group2": p.Group2,
			"group3": p.Group3, "type": "analog", "unit": p.Unit, "priority": float64(p.Priority), "isEvent": p.IsEvent,
			"alarmState": float64(p.AlarmState), "stateTextTrue": p.StateOn, "commandOfSupervised": 0.0,
			"protocolSourceConnectionNumber": float64(p.Connection)}
		if p.Digital {
			d["type"] = "digital"
		}
		if p.HasCommand {
			d["commandOfSupervised"] = 1.0
		}
		points = append(points, d)
	}
	s.insert("realtimeData", points...)
	for c := range conns {
		s.insert("protocolConnections", bson.M{"protocolConnectionNumber": float64(c), "name": "Link 1"})
	}
	// The status tag of the connection, as the data processor keeps it: its
	// alarm is active while the connection is online.
	since := s.sc.Start.Add(-10 * time.Minute)
	s.insert("realtimeData", bson.M{"_id": -2000.0, "tag": linkTag, "type": "digital", "group1": "_System", "alarmState": 1.0,
		"value": 1.0, "invalid": false, "timeTag": since})
	s.insert("alarmsData", bson.M{"tag": linkTag, "pointKey": -2000.0, "group1": "_System", "timeTag": since, "value": 1.0,
		"active": true, "ack": int32(0), "timeTagNormal": nil})
}

func (s *storm) write(i int) {
	a := s.alarms[i]
	p := s.sc.Site.Points[a.Point]
	d := bson.M{"_id": s.docs[i], "tag": p.Tag, "pointKey": float64(p.ID), "group1": p.Group1, "timeTag": a.Time, "value": a.Value,
		"timeTagAtSource": nil, "timeTagAtSourceOk": nil, "active": a.Active, "ack": int32(0), "priority": float64(p.Priority)}
	if !a.Source.IsZero() {
		d["timeTagAtSource"], d["timeTagAtSourceOk"] = a.Source, a.SourceOK
	}
	s.insert("alarmsData", d)
	s.done[i] = true
}

// step advances the clock by one poll.
func (s *storm) step() {
	s.Helper()
	s.now = s.now.Add(PollPeriod)
	for i, a := range s.alarms {
		if !s.done[i] && a.Time.Add(s.late[i]).Before(s.now) {
			s.write(i)
		}
	}
	s.ok(s.in.Tick(ctx, s.now))
}

func (s *storm) run(d time.Duration) {
	s.Helper()
	for end := s.now.Add(d); s.now.Before(end); {
		s.step()
	}
}

func (s *storm) play() {
	s.Helper()
	s.run(s.sc.End.Sub(s.sc.Start) + 2*time.Minute)
	if len(s.done) != len(s.alarms) {
		s.Fatalf("only %d of %d alarms played", len(s.done), len(s.alarms))
	}
}

// restart is a new process, or the other node.
func (s *storm) restart() { s.in = NewIncidents(s.m, s.pg) }

func (s *storm) incidents() []store.Incident {
	s.Helper()
	cur, err := s.m.DB.Collection(store.IncidentsCollection).Find(ctx, bson.M{"status": bson.M{"$ne": store.IncidentMerged}},
		options.Find().SetSort(bson.M{"timeBegin": 1}))
	s.ok(err)
	var out []store.Incident
	s.ok(cur.All(ctx, &out))
	return out
}

// stored returns the incidents of the database as the memory logic has them.
func (s *storm) stored() []correlator.Incident {
	s.Helper()
	keys := map[string]int{}
	for id, p := range s.sc.Site.Points {
		keys[p.Tag] = id
	}
	var out []correlator.Incident
	for i, d := range s.incidents() {
		in := correlator.Incident{ID: i + 1, Burst: d.Kind == store.KindReconnection}
		for _, id := range d.AlarmIDs {
			in.Alarms = append(in.Alarms, s.alarms[s.number[id]].ID)
		}
		slices.Sort(in.Alarms)
		for _, c := range d.Causes {
			in.Causes = append(in.Causes, correlator.Cause{Point: keys[c.Tag], Confidence: c.Confidence})
		}
		out = append(out, in)
	}
	return out
}

// same compares the database with the memory logic.
func (s *storm) same(kind string) {
	s.Helper()
	topo, err := sim.Topology(kind, sim.DefaultWeights(), s.sc.Site, s.sc.Seed)
	s.ok(err)
	want := pipeline.Correlate(s.sc, s.alarms, correlator.Default(), topo)
	got := s.stored()
	set := func(all []correlator.Incident) map[int][]int { // by first alarm
		m := map[int][]int{}
		for _, in := range all {
			a := slices.Clone(in.Alarms)
			slices.Sort(a)
			if len(a) > 0 {
				m[a[0]] = a
			}
		}
		return m
	}
	w, g := set(want), set(got)
	differ := len(w) != len(g)
	for k, a := range w {
		differ = differ || !slices.Equal(a, g[k])
	}
	if differ {
		s.Errorf("incidents differ from the memory logic: %d and %d\nwant %v\ngot  %v", len(want), len(got), w, g)
	}
	r := score.ScoreIncidents(s.sc, s.alarms, got, correlator.Default().OpenAt)
	s.Logf("%s seed %d, %s: %d alarms, %d incidents, right pairs %.0f%%, found pairs %.0f%%, cause in 3: %d of %d", s.sc.Name,
		s.sc.Seed, kind, len(s.alarms), len(got), 100*r.Precision(), 100*r.Recall(), r.Top3, r.Causes)
}

func demoSite(t *testing.T) *sim.Site {
	site, err := sim.Demo()
	if err != nil {
		t.Fatal(err)
	}
	return site
}

func TestIncidentsAsInMemory(t *testing.T) {
	for _, name := range []string{"trip-supply", "trip-two", "trip-sequence", "trip-poor-two", "trip-breaker-fail", "trip-chatter", "quiet"} {
		t.Run(name, func(t *testing.T) {
			s := newStorm(t)
			s.scenario(name, demoSite(t), 11)
			s.play()
			s.same("groups")
		})
	}
}

// loadSeed loads a file of the demo database.
func (s *storm) loadSeed(file, collection string) {
	s.Helper()
	root, err := sim.RepoRoot()
	s.ok(err)
	raw, err := os.ReadFile(filepath.Join(root, "demo-docker", "mongo_seed", "files", file))
	s.ok(err)
	var docs []any
	for _, line := range bytes.Split(raw, []byte("\n")) {
		if line = bytes.TrimSpace(line); len(line) > 0 {
			var d bson.M
			s.ok(bson.UnmarshalExtJSON(line, false, &d))
			docs = append(docs, d)
		}
	}
	s.insert(collection, docs...)
}

// The network and the bindings come from the collections of the CIM-EMS
// driver.
func TestIncidentsWithCIM(t *testing.T) {
	for _, name := range []string{"trip-supply", "trip-breaker-fail"} {
		t.Run(name, func(t *testing.T) {
			s := newStorm(t)
			site, err := sim.Svedala()
			s.ok(err)
			s.loadSeed("demo_cim_models.json", "cimModels")
			s.loadSeed("demo_cim_artifacts_files.json", "cimArtifacts.files")
			s.loadSeed("demo_cim_artifacts_chunks.json", "cimArtifacts.chunks")
			s.loadSeed("demo_cim_bindings.json", "cimMeasurementBindings")
			s.scenario(name, site, 11)
			s.play()
			if s.in.Status.CIM < 2000 || s.in.Status.TopologyText != "" {
				t.Fatalf("%+v", s.in.Status)
			}
			s.same("bindings")
		})
	}
}

func TestIncidentsAfterRestarts(t *testing.T) {
	for _, every := range []time.Duration{4 * time.Second, 14 * time.Second} {
		s := newStorm(t)
		s.scenario("trip-breaker-fail", demoSite(t), 12)
		for end := s.sc.End.Add(2 * time.Minute); s.now.Before(end); {
			s.run(every)
			s.restart()
		}
		s.step()
		s.same("groups")
	}
}

func TestIncidentsWithLateAlarms(t *testing.T) {
	s := newStorm(t)
	s.scenario("trip-supply", demoSite(t), 13)
	for i := range s.alarms {
		switch i % 7 {
		case 3:
			s.late[i] = 20 * time.Second // MongoDB failed over
		case 5:
			s.late[i] = 100 * time.Second
		}
	}
	s.play()
	s.run(3 * time.Minute)
	all := map[bson.ObjectID]int{}
	for _, in := range s.incidents() {
		for _, id := range in.AlarmIDs {
			all[id]++
		}
	}
	for id, n := range all {
		if n > 1 {
			t.Errorf("alarm %v is in %d incidents", id, n)
		}
	}
	r := score.ScoreIncidents(s.sc, s.alarms, s.stored(), correlator.Default().OpenAt)
	if r.Missed > 0 || r.Fragments > 0 || r.Recall() < 0.8 {
		t.Errorf("%+v", r)
	}
	t.Logf("right pairs %.0f%%, found pairs %.0f%%", 100*r.Precision(), 100*r.Recall())
}

func TestIncidentsReconnection(t *testing.T) { testReconnection(t, false) }

// The service starts while the connection is down.
func TestIncidentsReconnectionAfterStart(t *testing.T) { testReconnection(t, true) }

func testReconnection(t *testing.T, restart bool) {
	s := newStorm(t)
	s.scenario("reconnection", demoSite(t), 11)
	if len(s.sc.Links) == 0 {
		t.Fatal("no reconnection in the scenario")
	}
	back := s.sc.Links[0].Time
	down := back.Add(-3 * time.Minute)
	for s.now.Before(down) {
		s.step()
	}
	// the processor ends the alarm of the online connection and writes an
	// inactive one of the loss
	s.set("alarmsData", bson.M{"tag": linkTag}, bson.M{"active": false, "timeTagNormal": down})
	s.insert("alarmsData", bson.M{"tag": linkTag, "pointKey": -2000.0, "group1": "_System", "timeTag": down, "value": 0.0,
		"active": false, "ack": int32(0), "timeTagNormal": down})
	s.set("realtimeData", bson.M{"tag": linkTag}, bson.M{"value": 0.0, "timeTag": down})
	if restart {
		s.in = NewIncidents(s.m, s.pg)
	}
	for s.now.Before(back.Add(4 * time.Second)) {
		s.step()
	}
	// it sees the connection again some seconds later
	online := back.Add(4 * time.Second)
	s.insert("alarmsData", bson.M{"tag": linkTag, "pointKey": -2000.0, "timeTag": online, "value": 1.0,
		"active": true, "ack": int32(0), "timeTagNormal": nil})
	s.set("realtimeData", bson.M{"tag": linkTag}, bson.M{"value": 1.0, "timeTag": online})
	s.play()
	n := 0
	for _, in := range s.incidents() {
		if in.Kind == store.KindReconnection {
			n++
			if in.Connection != "Link 1" || len(in.Causes) != 0 {
				t.Errorf("%+v", in)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d reconnections", n)
	}
}

func TestIncidentLife(t *testing.T) {
	s := newStorm(t)
	s.scenario("trip-supply", demoSite(t), 11)
	for len(s.incidents()) == 0 {
		s.step()
	}
	if in := s.incidents()[0]; in.Status != store.IncidentOpen {
		t.Fatalf("%+v", in)
	}
	s.play()
	in := s.incidents()[0]
	counted := 0.0
	for _, st := range in.Stations {
		counted += st.Protection + st.Breakers + st.Limits + st.Others
	}
	if in.Status != store.IncidentClosed || counted != in.AlarmCount || len(in.Causes) == 0 || in.Title == "" || int(in.AlarmCount) != len(in.AlarmIDs) || len(in.ProtectionPoints) == 0 {
		t.Fatalf("%+v", in)
	}

	// an operator takes an alarm out, as server_realtime_auth does
	out := in.AlarmIDs[2]
	coll := s.m.DB.Collection(store.IncidentsCollection)
	_, err := coll.UpdateOne(ctx, bson.M{"_id": in.ID}, bson.M{"$pull": bson.M{"alarmIds": out},
		"$addToSet": bson.M{"removed": out}, "$inc": bson.M{"alarmCount": -1}})
	s.ok(err)
	for range 3 {
		s.run(time.Minute)
		if now := s.incidents()[0]; slices.Contains(now.AlarmIDs, out) || int(now.AlarmCount) != len(in.AlarmIDs)-1 {
			t.Fatalf("the removed alarm returned: %d of %d", len(now.AlarmIDs), len(in.AlarmIDs))
		}
		s.restart()
	}

	// ended when every alarm is inactive and acknowledged, not before
	alarms := s.m.DB.Collection("alarmsData")
	_, err = alarms.UpdateMany(ctx, bson.M{"_id": bson.M{"$ne": in.AlarmIDs[0]}}, bson.M{"$set": bson.M{"active": false, "ack": int32(1)}})
	s.ok(err)
	s.run(3 * time.Minute)
	if now := s.incidents()[0]; now.Status != store.IncidentClosed {
		t.Fatalf("status %s with an alarm left", now.Status)
	}
	_, err = alarms.UpdateMany(ctx, bson.M{}, bson.M{"$set": bson.M{"active": false, "ack": int32(1)}})
	s.ok(err)
	s.run(3 * time.Minute)
	for _, now := range s.incidents() {
		if now.Status != store.IncidentEnded {
			t.Errorf("status %s, want ended", now.Status)
		}
	}
	if s.in.Status.Active != 0 {
		t.Errorf("%+v", s.in.Status)
	}

	// removed with the alarms
	s.insert("systemSettings", bson.M{"key": "global", "alarmsRetentionDays": 1.0})
	s.now = s.now.Add(49 * time.Hour)
	s.run(3 * time.Minute)
	if left := s.incidents(); len(left) != 0 {
		t.Errorf("%d incidents left after the retention", len(left))
	}
}

func TestEquipmentModelsRelatePoints(t *testing.T) {
	s := newStorm(t)
	_, err := s.hist.Exec(ctx, `CREATE SCHEMA models; CREATE VIEW models.trafo_model AS SELECT 'json-scada-data-model/1'::text AS format,
		'trafo'::text AS name, '{"format":"json-scada-data-model/1","name":"trafo","instances":[
		{"assetId":"TR1","parent":"BUS","bindings":{"p":"T1"}},{"assetId":"TR2","parent":"BUS","bindings":{"p":"T2","q":"T3"}},
		{"assetId":"BUS","bindings":{"v":"B1"}}]}'::jsonb AS spec;
		CREATE VIEW models.other_model AS SELECT 'x'::text AS format, 'other'::text AS name, '{}'::jsonb AS spec`)
	s.ok(err)
	changed, errs := s.in.topo.refresh(ctx)
	if !changed || len(errs) > 0 {
		t.Fatal(changed, errs)
	}
	p := func(tag string) *scada.Point { return &scada.Point{ID: s.in.ids.id(tag)} }
	topo := s.in.topo.topology()
	if !topo.Above(p("B1"), p("T2")) || topo.Above(p("T1"), p("T2")) || topo.Between(p("T2"), p("T3")).Kind != "asset" || topo.Trusted(p("Z")) {
		t.Fatal("wrong relations")
	}
	if changed, _ := s.in.topo.refresh(ctx); changed {
		t.Error("changed without a change")
	}
}

// An alarm taken out of an incident stays out when that one is merged into
// another, from the first write on and after a restart.
func TestRemovedAlarmSurvivesTheMerge(t *testing.T) {
	s := newStorm(t)
	s.scenario("trip-supply", demoSite(t), 11)
	for len(s.incidents()) == 0 || len(s.incidents()[0].AlarmIDs) < 4 {
		s.step()
	}
	in := s.incidents()[0]
	out, other := in.AlarmIDs[2], bson.NewObjectID()
	s.insert(store.IncidentsCollection, bson.M{"_id": other, "status": store.IncidentClosed, "timeBegin": in.TimeBegin,
		"alarmIds": bson.A{}, "removed": bson.A{out}})
	id := 0
	for k, st := range s.in.states {
		if st.doc == in.ID {
			id = k
		}
	}
	// merged by way of a third one that was never written
	s.in.states[-1], s.in.states[-2] = &incidentState{doc: other}, &incidentState{doc: bson.NewObjectID()}
	s.in.merge(-1, -2)
	s.in.merge(-2, id)
	for _, x := range s.in.c.Incidents() {
		if x.ID == id {
			s.in.changed[id] = x
		}
	}
	s.ok(s.in.save(ctx, s.now.Add(time.Millisecond))) // without the periodic work
	check := func(when string) {
		t.Helper()
		for _, now := range s.incidents() {
			if slices.Contains(now.AlarmIDs, out) || int(now.AlarmCount) != len(now.AlarmIDs) {
				t.Fatalf("%s: the removed alarm returned", when)
			}
		}
	}
	check("merge")
	if now := s.incidents(); len(now) != 1 || !slices.Contains(now[0].Removed, out) {
		t.Fatalf("%+v", now)
	}
	s.restart()
	s.step()
	check("restart")
	s.play()
	check("end")
}
