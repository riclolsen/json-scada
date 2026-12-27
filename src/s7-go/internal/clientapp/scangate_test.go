/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

import (
	"testing"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func suppression(id any, mode string, seconds float64, until time.Time) bson.M {
	return bson.M{"_id": id, "protocolSourceConnectionNumber": 7.0, "scanMode": mode, "intervalSeconds": seconds, "until": until}
}

func TestThrottledPoint(t *testing.T) {
	db := newFakeDB()
	c := NewConnection(Normalize(bson.M{"protocolConnectionNumber": 7.0}), db)
	now := time.Now()
	c.applySuppressions(now, []bson.M{suppression(1.0, jsscan.ModeThrottled, 60, now.Add(time.Hour)),
		{"_id": 2.0, "protocolSourceConnectionNumber": 8.0, "scanMode": jsscan.ModeOff, "until": now.Add(time.Hour)}})
	a, b := &binding{ID: 1.0, key: "a"}, &binding{ID: 2.0, key: "b"}
	c.pub.enable(true)
	taken := func() (out []float64) {
		for {
			ops := c.pub.take()
			if len(ops) == 0 {
				return out
			}
			for _, op := range ops {
				out = append(out, op.Set["sourceDataUpdate"].(bson.M)["valueAtSource"].(float64))
			}
		}
	}
	for i := range 10 {
		c.pub.put(a, Value{Num: float64(i)}, cotSpontaneous, false, uint64(i))
	}
	c.pub.put(b, Value{Num: 50}, cotSpontaneous, false, 1)
	if got := taken(); len(got) != 2 || got[0] != 0 || got[1] != 50 {
		t.Fatalf("queued %v, want the first value and the other point", got)
	}
	c.pub.flushHeld(now.Add(61 * time.Second))
	if got := taken(); len(got) != 1 || got[0] != 9 {
		t.Fatalf("queued %v, want the final value", got)
	}
	var l jsscan.Loader
	st := bson.M{}
	c.addScanStats(st, &l)
	if list, _ := st[jsscan.StatsPointsField].(bson.A); len(list) != 1 || list[0].(bson.M)["changes"] != 9.0 {
		t.Fatalf("stats %v", st)
	}
	// a lost device is shown at once, and a held value does not hide it
	c.pub.put(a, Value{Num: 10}, cotSpontaneous, false, 20)
	c.pub.put(a, unread, cotSpontaneous, false, 21)
	c.pub.flushHeld(now.Add(time.Hour))
	if got := taken(); len(got) != 1 || !c.pub.last["a"].v.Invalid {
		t.Fatalf("queued %v, want the invalidation", got)
	}
}

// A point with its scan off is not read, and returns without an operator.
func TestScanOff(t *testing.T) {
	t.Parallel()
	plc := startPLC(t)
	db := newFakeDB(tagDoc(1, "DB1.DBW0", ""), tagDoc(2, "DB1.DBW2", ""))
	c, _ := startDriver(t, db, bson.M{"ipAddresses": bson.A{plc.addr}})
	eventually(t, "the first values", func() bool { return db.is(1, 0) && db.is(2, 0) })
	now := time.Now()
	c.applySuppressions(now, []bson.M{suppression(1.0, jsscan.ModeOff, 0, now.Add(time.Hour))})
	time.Sleep(200 * time.Millisecond) // a read in progress
	plc.write(t, 1, 0, 0, 5, 0, 6)
	c.requestGI()
	eventually(t, "the other point", func() bool { return db.is(2, 6) })
	if !db.is(1, 0) {
		t.Fatalf("written with the scan off: %v", db.value(1))
	}
	c.applySuppressions(now, []bson.M{suppression(1.0, jsscan.ModeOff, 0, time.Now().Add(300*time.Millisecond))})
	eventually(t, "the value", func() bool { return db.is(1, 5) })
}
