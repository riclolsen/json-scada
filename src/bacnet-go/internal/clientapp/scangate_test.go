/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

import (
	"context"
	"testing"
	"time"

	"github.com/otfabric/go-bacnet"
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

// A point with its scan off is neither read nor subscribed, keeps its tag, and
// returns without an operator.
func TestScanOff(t *testing.T) {
	t.Parallel()
	const tag = "BMS;1001;analog-input:1"
	dev := startDevice(t, 1001, "127.0.0.1:0")
	db := newFakeDB()
	c, _ := startDriver(t, db, bson.M{"ipAddresses": bson.A{dev.addr}, "pollingInterval": 60000.0})
	eventually(t, "the subscriptions", func() bool { d, _ := c.StatsDoc(); return d["covSubscriptions"] == int64(5) })
	eventually(t, "the first value", func() bool { return db.value(tag)["valueAtSource"] == 21.1 })
	id, tags := db.byTag(tag)["_id"], len(db.tags)

	now := time.Now()
	c.applySuppressions(now, []bson.M{suppression(id, jsscan.ModeOff, 0, now.Add(time.Hour))})
	eventually(t, "one subscription less", func() bool { d, _ := c.StatsDoc(); return d["covSubscriptions"] == int64(4) })
	if err := dev.points["AI"].SetPresentValue(bacnet.RealValue(30)); err != nil {
		t.Fatal(err)
	}
	// a reload reads the tags again, and the integrity read must not bring it back
	if err := c.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, d := range c.deviceList() {
		d.requestGI()
	}
	time.Sleep(500 * time.Millisecond)
	if v := db.value(tag); v["valueAtSource"] != 21.1 {
		t.Fatalf("written with the scan off: %v", v)
	}

	// the entry ends by itself
	c.applySuppressions(now, []bson.M{suppression(id, jsscan.ModeOff, 0, time.Now().Add(300*time.Millisecond))})
	eventually(t, "the value", func() bool { return db.value(tag)["valueAtSource"] == 30.0 })
	eventually(t, "the subscription", func() bool { d, _ := c.StatsDoc(); return d["covSubscriptions"] == int64(5) })
	if len(db.tags) != tags {
		t.Errorf("%d tags, before %d", len(db.tags), tags)
	}
}
