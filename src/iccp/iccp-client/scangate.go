/*
 * ICCP/TASE.2 Client Driver for JSON-SCADA
 * {json:scada} - Copyright (c) 2020-present - Ricardo L. Olsen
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

// The values of the points listed in pointSuppressions (written by the
// alarm-analytics service or by an operator) leave the driver at most once per
// interval, or not at all while their scan is off. See go-common/jsscan.

package main

import (
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// scanLoader reads the suppressed points of the instance. Its Tick runs in the
// redundancy loop.
var scanLoader jsscan.Loader

// initScan makes the loader serve the connections. Called before the
// redundancy loop starts.
func initScan(runtimes []*connRuntime) {
	scanLoader.Connections = nil
	for _, r := range runtimes {
		scanLoader.Connections = append(scanLoader.Connections, r.conn.ProtocolConnectionNumber)
	}
	scanLoader.Apply = func(now time.Time, docs []bson.M) {
		for _, r := range runtimes {
			r.applySuppressions(now, docs)
		}
	}
}

// applySuppressions takes the points of the connection from docs.
func (r *connRuntime) applySuppressions(now time.Time, docs []bson.M) {
	entries := map[string]jsscan.Entry{}
	for _, d := range docs {
		en, ok := jsscan.EntryOf(d)
		if ok && jsmongo.GetInt(d, "protocolSourceConnectionNumber", 0) == r.conn.ProtocolConnectionNumber {
			entries[objAddrToString(d["protocolSourceObjectAddress"])] = en
		}
	}
	r.gate.Set(now, entries)
}

// runScanGate sends the values held of suppressed points when their interval
// ends.
func (r *connRuntime) runScanGate() {
	for now := range time.Tick(jsscan.FlushPeriod) {
		r.flushHeld(now)
	}
}

func (r *connRuntime) flushHeld(now time.Time) {
	if r.gate.Len() == 0 {
		return
	}
	// r.mu comes before the locks of the gate, as in publish. scanReturned and
	// the function below run with it held.
	r.mu.Lock()
	defer r.mu.Unlock()
	if !isActive.Load() {
		r.gate.Drop(func(string) bool { return true })
	}
	r.gate.Flush(now, func(upd dataUpdate) {
		upd.timeTag = time.Now()
		if !r.queue(upd) {
			r.held[upd.protocolSourceObjectAddress] = upd
			r.startRetry()
		}
	})
}

// scanReturned notes a point whose scan is on again and for which nothing was
// received meanwhile. The connection polls it: without that it would stay
// invalid until its next change.
func (r *connRuntime) scanReturned(address string, sent bool) {
	if !sent {
		r.asked[address] = true
	}
}

// takeAsked returns, once, the points to poll now.
func (r *connRuntime) takeAsked(mappings []tagMapping) (out []tagMapping) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.asked) == 0 {
		return nil
	}
	for _, m := range mappings {
		if r.asked[objAddrToString(m.tag.ProtocolSourceObjectAddress)] {
			out = append(out, m)
		}
	}
	clear(r.asked)
	return out
}

// scanStats is the applied revision and the traffic of the points, for the
// stats of the connection.
func (r *connRuntime) scanStats() bson.M {
	st := bson.M{}
	jsscan.StatsOf(st, &r.gate, &scanLoader, r.conn.ProtocolConnectionNumber,
		func(string) int { return r.conn.ProtocolConnectionNumber },
		func(address string) bson.M { return bson.M{"protocolSourceObjectAddress": address} })
	return st
}
