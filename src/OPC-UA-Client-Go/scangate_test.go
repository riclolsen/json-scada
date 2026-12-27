/*
 * OPC-UA Client Protocol driver for {json:scada}, in Go.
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
	"testing"
	"time"

	"github.com/gopcua/opcua/ua"

	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestScanGate(t *testing.T) {
	drain := func() (out []OPCValue) {
		for {
			v, ok := dequeueValue()
			if !ok {
				return out
			}
			out = append(out, v)
		}
	}
	drain()
	defer func() { applySuppressions(time.Now(), nil); scanGate.Flush(time.Now(), queueValue); drain() }()
	now := time.Now()
	applySuppressions(now, []bson.M{{"_id": 7.0, "protocolSourceConnectionNumber": 1.0,
		"protocolSourceObjectAddress": "ns=2;s=Door", "scanMode": "throttled", "intervalSeconds": 10.0, "until": now.Add(time.Hour)}})
	v := func(conn int, addr, text string) OPCValue {
		return OPCValue{ConnNumber: conn, Address: addr, ValueString: text, Quality: true}
	}
	enqueueValue(v(1, "ns=2;s=Door", "a"))
	enqueueValue(v(1, "ns=2;s=Door", "b"))
	enqueueValue(v(1, "ns=2;s=Other", "c"))
	enqueueValue(v(2, "ns=2;s=Door", "d"))
	enqueueValue(OPCValue{ConnNumber: 1, Address: "ns=2;s=Door", InvalidOnly: true})
	if q := drain(); len(q) != 3 || q[0].ValueString != "a" || q[1].ValueString != "c" || q[2].ValueString != "d" {
		t.Fatalf("queued %+v", q)
	}
	st := bson.M{}
	addScanStats(st, 1)
	list, _ := st[jsscan.StatsPointsField].(bson.A)
	if len(list) != 1 || list[0].(bson.M)["changes"] != 1.0 || list[0].(bson.M)["discarded"] != 1.0 {
		t.Fatalf("stats %v", st)
	}
	scanGate.Flush(now.Add(11*time.Second), queueValue)
	if q := drain(); len(q) != 1 || !q[0].InvalidOnly {
		t.Fatalf("queued %+v, want the bad status, the last thing received", q)
	}
}

// With its scan off an item is not monitored, in the running session and in a
// new one, and its value arrives when the scan is on again.
func TestScanOff(t *testing.T) {
	cli, _, ns := startTestServer(t)
	conn := testConn()
	conn.AutoCreateTags = false
	temp := &monItem{NodeID: "ns=1;s=Boiler.Temp", SamplingMs: 50, QueueSize: 5}
	level := &monItem{NodeID: "ns=1;s=Boiler.Drum.Level", SamplingMs: 50, QueueSize: 5}
	conn.OpcSubscriptions[0.1] = []*monItem{temp, level}
	conn.SubscriptionOrder = []float64{0.1}
	scanConns = []*OPCUAConnection{conn}
	set := func(docs ...bson.M) { applySuppressions(time.Now(), docs) }
	off := func(addr string, d time.Duration) bson.M {
		return bson.M{"_id": 7.0, "protocolSourceConnectionNumber": conn.ProtocolConnectionNumber,
			"protocolSourceObjectAddress": addr, "scanMode": "off", "until": time.Now().Add(d)}
	}
	defer func() { set(); scanGate.Flush(time.Now(), queueValue); scanConns = nil; drainQueue() }()
	go scanGate.Run(t.Context(), queueValue)
	monitored := func(it *monItem) bool {
		conn.scanMu.Lock()
		defer conn.scanMu.Unlock()
		return it.itemID != 0
	}
	last := map[string]float64{}
	arrives := func(what, addr string, v float64) {
		t.Helper()
		waitFor(t, 10*time.Second, what, func() bool {
			for _, ov := range drainQueue() {
				last[ov.Address] = ov.Value
			}
			return last[addr] == v
		})
	}

	drainQueue()
	ctx, cancel := context.WithCancel(t.Context())
	if err := setupSubscriptions(ctx, cli, conn, newSessionHealth()); err != nil {
		t.Fatal(err)
	}
	setServerValue(t, ns, ua.NewStringNodeID(1, "Boiler.Temp"), 7.5)
	arrives("the first value", temp.NodeID, 7.5)

	set(off(temp.NodeID, time.Hour))
	waitFor(t, 5*time.Second, "the item to be removed", func() bool { return !monitored(temp) })
	if !monitored(level) {
		t.Fatal("the other item was removed")
	}
	setServerValue(t, ns, ua.NewStringNodeID(1, "Boiler.Temp"), 8.5)
	setServerValue(t, ns, ua.NewStringNodeID(1, "Boiler.Drum.Level"), 3.5)
	arrives("the other item", level.NodeID, 3.5)
	if last[temp.NodeID] != 7.5 {
		t.Fatalf("a value of the point arrived: %v", last)
	}
	set()
	arrives("the value after the release", temp.NodeID, 8.5)

	// a new session with the scan off, which ends by itself
	set(off(temp.NodeID, 2*time.Second))
	cancel()
	setServerValue(t, ns, ua.NewStringNodeID(1, "Boiler.Temp"), 9.5)
	if err := setupSubscriptions(t.Context(), cli, conn, newSessionHealth()); err != nil {
		t.Fatal(err)
	}
	if monitored(temp) || !monitored(level) {
		t.Fatal("wrong items in the new session")
	}
	arrives("the value after the end", temp.NodeID, 9.5)
}
