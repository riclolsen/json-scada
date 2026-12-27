/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"alarm-analytics/internal/chatter"
	"alarm-analytics/internal/testdb"
)

type fixture struct {
	*testing.T
	Mongo
	ctx context.Context
}

func setup(t *testing.T) fixture {
	settle = 10 * time.Millisecond
	return fixture{t, Mongo{testdb.Mongo(t)}, context.Background()}
}

func (f fixture) insert(collection string, doc bson.M) {
	f.Helper()
	if _, err := f.DB.Collection(collection).InsertOne(f.ctx, doc); err != nil {
		f.Fatal(err)
	}
}

func (f fixture) digital(value float64, more bson.M) {
	d := bson.M{"_id": 7.0, "tag": "A", "type": "digital", "group1": "S1", "group2": "B", "description": "d", "priority": 1.0,
		"value": value, "valueString": "ON", "eventTextTrue": "TRIP", "eventTextFalse": "", "alarmState": 1.0,
		"alarmDisabled": false, "alarmed": false}
	for k, v := range more {
		d[k] = v
	}
	f.insert("realtimeData", d)
	f.insert("realtimeData", bson.M{"_id": beepPointKey, "tag": "_System.Status.Beep", "value": 0.0})
}

func (f fixture) entry() Entry {
	now := time.Now().UTC().Truncate(time.Millisecond)
	return Entry{Key: 7, Tag: "A", Type: "digital", Level: 2, ScanMode: "throttled", IntervalSeconds: 60, By: AutoUser,
		Since: now, Until: now.Add(time.Hour), Connection: 1}
}

func (f fixture) point() bson.M {
	f.Helper()
	var d bson.M
	if err := f.points().FindOne(f.ctx, bson.M{"_id": 7.0}).Decode(&d); err != nil {
		f.Fatal(err)
	}
	return d
}

func (f fixture) count(collection string, filter bson.M) int {
	f.Helper()
	n, err := f.DB.Collection(collection).CountDocuments(f.ctx, filter)
	if err != nil {
		f.Fatal(err)
	}
	return int(n)
}

func (f fixture) ok(err error) {
	f.Helper()
	if err != nil {
		f.Fatal(err)
	}
}

// released checks what must be true after every release of a point in alarm.
func (f fixture) released() {
	f.Helper()
	if d := f.point(); d["alarmDisabled"] != false || d["alarmed"] != true {
		f.Errorf("alarmDisabled %v alarmed %v", d["alarmDisabled"], d["alarmed"])
	}
	if n := f.count(alarmsCollection, bson.M{"pointKey": 7.0, "active": true, "ack": 0, "alarmText": "TRIP"}); n != 1 {
		f.Errorf("%d active alarms, want 1", n)
	}
	if n := f.count(jsscan.CollectionName, bson.M{}); n != 0 {
		f.Errorf("%d entries left", n)
	}
}

func TestShelveAndReleaseInAlarm(t *testing.T) {
	f := setup(t)
	f.digital(1, nil)
	e, err := f.Shelve(f.ctx, f.entry(), true)
	f.ok(err)
	if f.point()["alarmDisabled"] != true || !e.SetAlarmDisabled || e.Applying {
		t.Fatalf("not shelved: %+v", e)
	}
	if n := f.count(jsscan.CollectionName, bson.M{"applying": bson.M{"$exists": true}}); n != 0 {
		t.Error("applying stays set")
	}
	raised, err := f.Release(f.ctx, e, AutoUser, "quiet")
	f.ok(err)
	if !raised {
		t.Error("no alarm raised")
	}
	f.released()
	if n := f.count("realtimeData", bson.M{"_id": beepPointKey, "value": 1.0, "beepGroup1List": "S1"}); n != 1 {
		t.Error("no beep")
	}
	// the second check does not raise it again
	e.Releasing = &Release{ID: bson.NewObjectID()}
	raised, err = f.Recheck(f.ctx, e)
	f.ok(err)
	if raised {
		t.Error("raised twice")
	}
	f.released()
}

func TestReleaseWithoutAlarmToRaise(t *testing.T) {
	for name, more := range map[string]bson.M{
		"normal":          {"value": 0.0},
		"never alarms":    {"alarmState": -1.0},
		"already in list": {"value": 1.0},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			f.digital(1, more)
			known := 0
			if name == "already in list" {
				f.insert(alarmsCollection, bson.M{"pointKey": 7.0, "active": true, "ack": 1, "timeTag": time.Now()})
				known = 1
			}
			e, err := f.Shelve(f.ctx, f.entry(), true)
			f.ok(err)
			raised, err := f.Release(f.ctx, e, AutoUser, "quiet")
			f.ok(err)
			if raised || f.count(alarmsCollection, bson.M{}) != known || f.point()["alarmDisabled"] != false {
				t.Errorf("raised %v, %d alarms", raised, f.count(alarmsCollection, bson.M{}))
			}
		})
	}
}

// A release that stopped after any of its steps ends the same when it is
// called again.
func TestReleaseInterrupted(t *testing.T) {
	for name, steps := range map[string]int{"marked": 0, "alarms enabled": 1, "point alarmed": 2, "alarm inserted": 3} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			f.digital(1, nil)
			e, err := f.Shelve(f.ctx, f.entry(), true)
			f.ok(err)
			e.Releasing = &Release{ID: bson.NewObjectID(), At: time.Now(), By: "ann", Reason: "test"}
			_, err = f.entries().UpdateOne(f.ctx, bson.M{"_id": 7.0}, bson.M{"$set": bson.M{"releasing": e.Releasing}})
			f.ok(err)
			set := bson.M{}
			if steps >= 1 {
				set["alarmDisabled"] = false
			}
			if steps >= 2 {
				set["alarmed"] = true
			}
			if len(set) > 0 {
				_, err = f.points().UpdateOne(f.ctx, bson.M{"_id": 7.0}, bson.M{"$set": set})
				f.ok(err)
			}
			if steps >= 3 {
				f.insert(alarmsCollection, bson.M{"_id": e.Releasing.ID, "pointKey": 7.0, "active": true, "ack": 0,
					"alarmText": "TRIP", "timeTag": time.Now()})
			}
			// the author may still be working on it
			if _, err := f.Release(f.ctx, e, "", ""); !errors.Is(err, ErrTaken) {
				t.Fatalf("a fresh release was taken: %v", err)
			}
			e.Releasing.At = time.Now().Add(-time.Minute)
			raised, err := f.Release(f.ctx, e, "", "")
			f.ok(err)
			if !raised {
				t.Error("raised is false")
			}
			f.released()
		})
	}
}

func TestShelveInterrupted(t *testing.T) {
	f := setup(t)
	f.digital(1, nil)
	e := f.entry()
	e.SetAlarmDisabled, e.Applying = true, true
	f.ok(f.Throttle(f.ctx, e)) // stopped before alarmDisabled
	f.ok(f.FinishShelve(f.ctx, &e))
	if f.point()["alarmDisabled"] != true {
		t.Fatal("not shelved")
	}
	_, err := f.Release(f.ctx, e, AutoUser, "quiet")
	f.ok(err)
	f.released()
}

// A release or an operator between the two writes of a shelving wins: the
// alarms are not disabled without an entry.
func TestShelveOvertaken(t *testing.T) {
	for _, by := range []string{"release", "releasing", "operator"} {
		t.Run(by, func(t *testing.T) {
			f := setup(t)
			f.digital(0, nil)
			e := f.entry()
			e.SetAlarmDisabled, e.Applying = true, true
			f.ok(f.Throttle(f.ctx, e))
			set := bson.M{"setAlarmDisabled": false, "operatorSet": true}
			switch by {
			case "release":
				_, err := f.Release(f.ctx, e, "ann", "")
				f.ok(err)
			case "releasing":
				set = bson.M{"releasing": Release{ID: bson.NewObjectID(), At: time.Now()}}
				fallthrough
			default:
				_, err := f.entries().UpdateOne(f.ctx, bson.M{"_id": 7.0}, bson.M{"$set": set})
				f.ok(err)
			}
			if err := f.FinishShelve(f.ctx, &e); !errors.Is(err, ErrTaken) {
				t.Errorf("%v, want ErrTaken", err)
			}
			if f.point()["alarmDisabled"] != false {
				t.Error("the alarms were disabled")
			}
		})
	}
}

// Shelving and release at the same time, while the point changes: the alarms
// are disabled exactly while there is an entry.
func TestShelveAndReleaseTogether(t *testing.T) {
	f := setup(t)
	f.digital(0, nil)
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for i := 0.0; ; i++ {
			select {
			case <-stop:
				return
			default:
				_, _ = f.points().UpdateOne(f.ctx, bson.M{"_id": 7.0}, bson.M{"$set": bson.M{"changes": i}})
			}
		}
	}()
	defer func() { close(stop); <-stopped }()
	overtaken := 0
	for i := range 100 {
		e := f.entry()
		e.SetAlarmDisabled, e.Applying = true, true
		f.ok(f.Throttle(f.ctx, e))
		released := make(chan error)
		go func() {
			time.Sleep(time.Duration(i%10) * 200 * time.Microsecond)
			_, err := f.Release(f.ctx, e, "ann", "")
			released <- err
		}()
		mine := e
		if err := f.FinishShelve(f.ctx, &mine); errors.Is(err, ErrTaken) {
			overtaken++
		} else {
			f.ok(err)
		}
		f.ok(<-released)
		if f.point()["alarmDisabled"] != false || f.count(jsscan.CollectionName, bson.M{}) != 0 {
			t.Fatalf("round %d: the alarms stay disabled", i)
		}
	}
	t.Logf("%d of 100 overtaken", overtaken)
}

// The end of the entry was moved after the service read it.
func TestReleaseOfAnExtendedEntry(t *testing.T) {
	f := setup(t)
	f.digital(0, nil)
	e := f.entry()
	e.By = "ann"
	e, err := f.Shelve(f.ctx, e, true)
	f.ok(err)
	later := e.Until.Add(time.Hour)
	_, err = f.entries().UpdateOne(f.ctx, bson.M{"_id": 7.0}, bson.M{"$set": bson.M{"until": later}})
	f.ok(err)
	if _, err := f.Release(f.ctx, e, AutoUser, "time is over"); !errors.Is(err, ErrTaken) {
		t.Errorf("%v, want ErrTaken", err)
	}
	if f.point()["alarmDisabled"] != true {
		t.Error("the extension was lost")
	}
	e.Until = later
	_, err = f.Release(f.ctx, e, AutoUser, "time is over")
	f.ok(err)
	if f.point()["alarmDisabled"] != false {
		t.Error("not released")
	}
}

// Alarms that a person disabled stay as they are.
func TestAlarmsDisabledByPersons(t *testing.T) {
	f := setup(t)
	f.digital(1, bson.M{"alarmDisabled": true})
	e, err := f.Shelve(f.ctx, f.entry(), true)
	f.ok(err)
	_, err = f.Release(f.ctx, e, AutoUser, "quiet")
	f.ok(err)
	if f.point()["alarmDisabled"] != true || f.count(alarmsCollection, bson.M{}) != 0 {
		t.Error("the alarms of the operator were enabled")
	}

	// changed while it was shelved: the server marks the entry, and the copy
	// the service has is old
	_, err = f.points().UpdateOne(f.ctx, bson.M{"_id": 7.0}, bson.M{"$set": bson.M{"alarmDisabled": false}})
	f.ok(err)
	e, err = f.Shelve(f.ctx, f.entry(), true)
	f.ok(err)
	_, err = f.entries().UpdateOne(f.ctx, bson.M{"_id": 7.0}, bson.M{"$set": bson.M{"setAlarmDisabled": false, "operatorSet": true}})
	f.ok(err)
	_, err = f.Release(f.ctx, e, AutoUser, "quiet")
	f.ok(err)
	if f.point()["alarmDisabled"] != true {
		t.Error("the alarms of the operator were enabled")
	}
}

func TestShelveTakenByAPerson(t *testing.T) {
	f := setup(t)
	f.digital(0, nil)
	manual := f.entry()
	manual.By = "ann"
	f.ok(f.Throttle(f.ctx, manual))
	for _, isNew := range []bool{true, false} {
		if _, err := f.Shelve(f.ctx, f.entry(), isNew); !errors.Is(err, ErrTaken) {
			t.Errorf("new %v: %v", isNew, err)
		}
	}
	if _, err := f.Release(f.ctx, f.entry(), AutoUser, "quiet"); !errors.Is(err, ErrTaken) {
		t.Errorf("released the entry of a person: %v", err)
	}
	if f.point()["alarmDisabled"] != false {
		t.Error("alarms were disabled")
	}
	e := f.entry()
	e.Key = 8
	if _, err := f.Shelve(f.ctx, e, true); !errors.Is(err, ErrNoPoint) {
		t.Errorf("shelved a point that does not exist: %v", err)
	}
}

func TestReleaseAnalogChecksTheLimits(t *testing.T) {
	f := setup(t)
	at := time.Now().UTC().Truncate(time.Millisecond)
	f.insert("realtimeData", bson.M{"_id": 7.0, "tag": "A", "type": "analog", "value": 5.0, "alarmDisabled": false,
		"invalid": false, "sourceDataUpdate": bson.M{"valueAtSource": 5.0, "timeTag": at}})
	e := f.entry()
	e.Type = "analog"
	e, err := f.Shelve(f.ctx, e, true)
	f.ok(err)
	_, err = f.Release(f.ctx, e, "ann", "")
	f.ok(err)
	src, _ := f.point()["sourceDataUpdate"].(bson.M)
	if src["rangeCheck"] == nil || src["valueAtSource"] != 5.0 {
		t.Errorf("sourceDataUpdate %v", src)
	}
}

func TestParseSettings(t *testing.T) {
	s := ParseSettings([]bson.M{
		{"_id": "x", "name": "analogs", "enabled": true, "mode": "enforce", "maxLevel": 1.0, "throttleSeconds": 500.0,
			"match":   bson.M{"types": bson.A{"analog"}, "connections": bson.A{3.0}, "tags": bson.A{"A*"}},
			"chatter": bson.M{"analogChanges": 90.0, "windowSeconds": 1.0}},
		{"_id": "y", "name": "not enabled", "mode": "enforce"},
		{"_id": SettingsID, "protectedTags": bson.A{"KEEP*"}, "budgetPercent": 10.0, "protectForwarded": true},
	})
	if len(s.Policies) != 1 || len(s.ProtectedTags) != 1 || s.Site.Mode != chatter.Observe {
		t.Fatalf("%+v", s)
	}
	c := s.Policies[0].Config
	if c.Mode != chatter.Enforce || c.MaxLevel != chatter.Throttled || c.Throttle != time.Minute ||
		c.Rule.Window != 20*time.Second || c.AnalogQuiet != 30 || c.BudgetShare != 0.1 || !c.ProtectForwarded || c.Rule.Digital != 5 {
		t.Errorf("%+v", c)
	}
	if m := s.Policies[0].Match; m.Digital == nil || *m.Digital || len(m.Connections) != 1 || m.Connections[0] != 3 {
		t.Errorf("%+v", m)
	}
}
