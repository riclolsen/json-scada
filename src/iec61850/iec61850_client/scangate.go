/*
 * IEC 61850 MMS Client driver for {json:scada}, in Go.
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

// The values of the points listed in pointSuppressions (written by the
// alarm-analytics service or by an operator) leave the driver at most once per
// interval, or not at all while their scan is off. See go-common/jsscan.

package main

import (
	"context"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// scanPoint is a point as updateModel finds it: without the functional
// constraint.
type scanPoint struct {
	conn    int
	address string
}

var (
	scanGate   jsscan.Gate[scanPoint, IECValue]
	scanLoader jsscan.Loader
)

// initScan prepares the gate for the connections. Called before any goroutine
// that uses it starts.
func initScan(conns []*Iec61850Connection) {
	scanLoader.Apply, scanLoader.Connections = applySuppressions, nil
	for _, c := range conns {
		scanLoader.Connections = append(scanLoader.Connections, c.ProtocolConnectionNumber)
	}
	scanGate.Returned = func(p scanPoint, sent bool) {
		if conn := connByNumber(conns, p.conn); conn != nil && !sent {
			conn.askRead(p.address)
		}
	}
}

// scanInstance follows the suppressed points of the instance. It is the
// OnInstance callback of the redundancy controller.
func scanInstance(db *mongo.Database, inst bson.M, active bool) { scanLoader.Tick(db, inst, active) }

func applySuppressions(now time.Time, docs []bson.M) {
	entries := make(map[scanPoint]jsscan.Entry, len(docs))
	for _, d := range docs {
		if en, ok := jsscan.EntryOf(d); ok {
			entries[scanPoint{jsmongo.GetInt(d, "protocolSourceConnectionNumber", 0),
				jsmongo.GetString(d, "protocolSourceObjectAddress", "")}] = en
		}
	}
	scanGate.Set(now, entries)
}

// sendHeld queues a value that was held, as received now. The time at the
// source stays.
func sendHeld(iv IECValue) {
	iv.ServerTimestamp = time.Now()
	dataQueue.Enqueue(iv)
}

// dropHeld forgets the values held for a connection whose association ended.
func dropHeld(conn int) { scanGate.Drop(func(p scanPoint) bool { return p.conn == conn }) }

// addScanStats adds the applied revision and the traffic of the points to the
// stats of a connection.
func addScanStats(st bson.M, conn int) bson.M {
	if st == nil {
		st = bson.M{}
	}
	jsscan.StatsOf(st, &scanGate, &scanLoader, conn, func(p scanPoint) int { return p.conn },
		func(p scanPoint) bson.M { return bson.M{"protocolSourceObjectAddress": p.address} })
	return st
}

// askRead makes the connection read a point, reported or not. Its scan is on
// again and nothing was received for it meanwhile: without a read it would stay
// invalid until its next change.
func (c *Iec61850Connection) askRead(address string) {
	c.mu.Lock()
	if c.asked == nil {
		c.asked = map[string]bool{}
	}
	c.asked[address] = true
	c.mu.Unlock()
}

// readAsked reads the points asked for. An error means the association is down.
func readAsked(ctx context.Context, conn *Iec61850Connection) error {
	conn.mu.Lock()
	asked := conn.asked
	conn.asked = nil
	var keys []string
	if len(asked) > 0 {
		for _, key := range conn.EntryOrder {
			if e := conn.Entries[key]; e != nil && e.wants(asked) {
				keys = append(keys, key)
			}
		}
	}
	conn.mu.Unlock()
	if len(keys) == 0 {
		return nil
	}
	jslog.Log(jslog.LevelBasic, "%s Reading %d object(s): the scan of their points is on again", conn.Name, len(keys))
	return readEntries(ctx, conn, keys, true)
}

// wants reports whether the entry, or one of its parts, is an address asked for.
func (e *Iec61850Entry) wants(addresses map[string]bool) bool {
	if addresses[e.Path] {
		return true
	}
	for _, p := range e.Parts {
		if addresses[p.Path] {
			return true
		}
	}
	return false
}
