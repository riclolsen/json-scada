/*
 * IEC 60870-5-101/104 protocol drivers for {json:scada} - scan control of suppressed points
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

// The values of the points listed in pointSuppressions (written by the
// alarm-analytics service or by an operator) leave the driver at most once per
// interval, or not at all while their scan is off. See go-common/jsscan.

package cliapp

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"iec60870-5/internal/conv"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"
)

// scanPoint is a point as the protocol names it.
type scanPoint struct{ conn, ca, ioa int }

// ScanInstance follows the suppressed points of the instance. It is the
// OnInstance callback of the redundancy controller.
func (e *Engine) ScanInstance(db *mongo.Database, inst bson.M, active bool) {
	if e.scanLoader.Apply == nil {
		for _, c := range e.Conns {
			e.scanLoader.Connections = append(e.scanLoader.Connections, int(c.Cfg.ProtocolConnectionNumber))
		}
		e.scanLoader.Apply = e.applySuppressions
	}
	e.scanLoader.Tick(db, inst, active)
}

func (e *Engine) applySuppressions(now time.Time, docs []bson.M) {
	entries := make(map[scanPoint]jsscan.Entry, len(docs))
	for _, d := range docs {
		if en, ok := jsscan.EntryOf(d); ok {
			entries[scanPoint{
				conn: int(jsmongo.GetDouble(d, "protocolSourceConnectionNumber", 0)),
				ca:   int(jsmongo.GetU32(d, "protocolSourceCommonAddress", 0)),
				ioa:  int(jsmongo.GetU32(d, "protocolSourceObjectAddress", 0)),
			}] = en
		}
	}
	e.scanGate.Set(now, entries)
}

// RunScanGate sends the values held of suppressed points when their interval
// ends. Runs until the context ends; call as goroutine.
func (e *Engine) RunScanGate(ctx context.Context) { e.scanGate.Run(ctx, e.sendHeld) }

// heldMargin keeps a held value behind one received while it is being sent.
// Must be well below the window of the queue reader (JS_CSDATAPROC_QUEUE_POLL_LAG_MS).
const heldMargin = 100 * time.Millisecond

// sendHeld sends a value that was held, as received now: the reader of the
// source data queue looks only at the last second of server times, so it would
// never see an older one. The time at the source stays.
func (e *Engine) sendHeld(v conv.IecValue) {
	if t := time.Now().Add(-heldMargin); v.ServerTimestamp.Before(t) {
		v.ServerTimestamp = t
	}
	e.enqueueValue(v)
}

// AddScanStats adds the applied revision and the traffic of the suppressed
// points to the stats of a connection. Call from OnTick.
func (e *Engine) AddScanStats(st bson.M, connNumber int) bson.M {
	jsscan.StatsOf(st, &e.scanGate, &e.scanLoader, connNumber, func(p scanPoint) int { return p.conn },
		func(p scanPoint) bson.M {
			return bson.M{"protocolSourceCommonAddress": p.ca, "protocolSourceObjectAddress": p.ioa}
		})
	return st
}

// scanReturned asks for a general interrogation when the scan of a point is on
// again and nothing was received for it meanwhile: without one the point would
// stay invalid until its next change.
func (e *Engine) scanReturned(p scanPoint, sent bool) {
	if c := e.FindConn(p.conn); c != nil && !sent {
		c.AskGI()
	}
}

// AskGI makes the next cycle of the connection send a general interrogation.
func (c *Conn) AskGI() { c.giAsked.Store(true) }

// GIAsked reports, once, that a general interrogation was asked for.
func (c *Conn) GIAsked() bool { return c.giAsked.Swap(false) }

// scanPass reports whether an acquired value goes on now. A held one comes
// back through RunScanGate.
func (e *Engine) scanPass(v conv.IecValue) bool {
	return e.scanGate.Pass(scanPoint{v.ConnNumber, v.CommonAddress, v.Address}, v.Value, v)
}

// dropHeld forgets the values held for a connection whose link was lost.
func (e *Engine) dropHeld(connNumber int) {
	e.scanGate.Drop(func(p scanPoint) bool { return p.conn == connNumber })
}
