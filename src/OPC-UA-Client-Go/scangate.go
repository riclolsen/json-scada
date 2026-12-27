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

// Scan control of suppressed points: the values of the points listed in
// pointSuppressions (written by the alarm-analytics service or by an
// operator) reach the writer at most once per interval. An item with its scan
// off is removed from its subscription, and created again when the scan is on:
// the server then reports its value. See go-common/jsscan.

package main

import (
	"context"
	"hash/fnv"
	"math"
	"slices"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"github.com/gopcua/opcua"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// scanPoint is a point as the protocol names it.
type scanPoint struct {
	conn int
	addr string
}

var (
	scanGate   jsscan.Gate[scanPoint, OPCValue]
	scanLoader = jsscan.Loader{Apply: applySuppressions}
	// scanConns are set before the first use of the gate, never changed.
	scanConns []*OPCUAConnection
)

func init() {
	scanGate.Returned = func(p scanPoint, _ bool) {
		for _, c := range scanConns {
			if c.ProtocolConnectionNumber == p.conn {
				c.scanSignal()
			}
		}
	}
}

func applySuppressions(now time.Time, docs []bson.M) {
	entries := make(map[scanPoint]jsscan.Entry, len(docs))
	for _, d := range docs {
		if e, ok := jsscan.EntryOf(d); ok {
			entries[scanPoint{
				conn: int(jsmongo.GetDouble(d, "protocolSourceConnectionNumber", 0)),
				addr: jsmongo.GetString(d, "protocolSourceObjectAddress", ""),
			}] = e
		}
	}
	scanGate.Set(now, entries)
	for _, c := range scanConns {
		c.scanSignal()
	}
}

// scanRetry is the pause before a change of the monitored items is tried again.
const scanRetry = 5 * time.Second

// scanSignal makes scanWatch compare the monitored items with the entries.
func (c *OPCUAConnection) scanSignal() {
	select {
	case c.scanChanged <- struct{}{}:
	default: // nil before the first session, or already signalled
	}
}

// resetScan forgets the monitored items of the previous session.
func (c *OPCUAConnection) resetScan() {
	c.scanMu.Lock()
	defer c.scanMu.Unlock()
	c.scanItems = nil
}

// scanOffItems registers the items of a subscription and returns the ones
// whose scan is off.
func (c *OPCUAConnection) scanOffItems(sub *opcua.Subscription, items []*monItem) map[*monItem]bool {
	c.scanMu.Lock()
	defer c.scanMu.Unlock()
	off := map[*monItem]bool{}
	now := time.Now()
	for _, it := range items {
		it.sub, it.itemID = sub, 0
		it.scanOff = scanGate.Off(now, scanPoint{c.ProtocolConnectionNumber, it.NodeID})
		if it.scanOff {
			off[it] = true
		}
	}
	c.scanItems = append(c.scanItems, items...)
	return off
}

// scanWatch follows the entries until the session ends.
func scanWatch(ctx context.Context, conn *OPCUAConnection) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-conn.scanChanged:
		}
		if !conn.syncScan(ctx) && ctx.Err() == nil {
			time.AfterFunc(scanRetry, conn.scanSignal)
		}
	}
}

// syncScan removes the items whose scan went off from their subscriptions, and
// creates again those whose scan is on. False when something failed. The gate
// holds the values of an item that could not be removed.
func (c *OPCUAConnection) syncScan(ctx context.Context) bool {
	remove, create := map[*opcua.Subscription][]*monItem{}, map[*opcua.Subscription][]*monItem{}
	c.scanMu.Lock()
	now := time.Now()
	for _, it := range c.scanItems {
		off := scanGate.Off(now, scanPoint{c.ProtocolConnectionNumber, it.NodeID})
		if off && it.itemID != 0 {
			remove[it.sub] = append(remove[it.sub], it)
		} else if !off && it.itemID == 0 && it.scanOff {
			create[it.sub] = append(create[it.sub], it)
		}
	}
	c.scanMu.Unlock()
	ok := true
	for sub, items := range remove {
		for chunk := range slices.Chunk(items, monitorChunk) {
			ids := make([]uint32, len(chunk))
			for i, it := range chunk {
				ids[i] = it.itemID
			}
			res, err := sub.Unmonitor(ctx, ids...)
			if err != nil {
				jslog.Log(jslog.LevelBasic, "%s - Error removing monitored items: %v", c.Name, err)
				ok = false
				continue
			}
			n := 0
			c.scanMu.Lock()
			for i, it := range chunk {
				// refused (the ids change when a subscription is recreated):
				// the item stays, and the gate holds its values
				if i < len(res.Results) && statusIsGood(res.Results[i]) {
					it.itemID, it.scanOff = 0, true
					n++
				}
			}
			c.scanMu.Unlock()
			jslog.Log(jslog.LevelBasic, "%s - Scan off: %d of %d items no longer monitored", c.Name, n, len(chunk))
		}
	}
	for sub, items := range create {
		n, failed := monitorItems(ctx, c, sub, items, nil)
		ok = ok && !failed
		c.scanMu.Lock()
		for _, it := range items {
			// an item the server refuses is not asked for again
			it.scanOff = failed && it.itemID == 0
		}
		c.scanMu.Unlock()
		jslog.Log(jslog.LevelBasic, "%s - Scan on: %d items monitored again", c.Name, n)
	}
	return ok
}

// scanPass reports whether an acquired value goes on now. A held one comes
// back through the gate's own goroutine.
func scanPass(ov OPCValue) bool {
	return scanGate.Pass(scanPoint{ov.ConnNumber, ov.Address}, scanValue(ov), ov)
}

// scanValue stands for the value when counting changes: texts and structures
// have no number of their own.
func scanValue(ov OPCValue) float64 {
	if ov.InvalidOnly {
		return math.NaN() // no measurement
	}
	if ov.ValueString == "" && ov.ValueJSON == "" {
		return ov.Value
	}
	h := fnv.New32a()
	h.Write([]byte(ov.ValueString))
	h.Write([]byte(ov.ValueJSON))
	return float64(h.Sum32())
}

// addScanStats adds the applied revision and the traffic of the suppressed
// points to the stats of a connection.
func addScanStats(st bson.M, connNumber int) {
	jsscan.StatsOf(st, &scanGate, &scanLoader, connNumber, func(p scanPoint) int { return p.conn },
		func(p scanPoint) bson.M { return bson.M{"protocolSourceObjectAddress": p.addr} })
}
