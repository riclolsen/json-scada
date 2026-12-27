/*
 * DNP3 Client Protocol driver for {json:scada}, in Go.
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

package clientapp

import (
	"context"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	dnp3 "github.com/dscsystems/go-dnp3"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// scanInstance follows the suppressed points of the instance. It is the
// OnInstance callback of the redundancy controller.
func (e *Engine) scanInstance(db *mongo.Database, inst bson.M, active bool) {
	if e.scanLoader.Apply == nil {
		for _, c := range e.conns {
			e.scanLoader.Connections = append(e.scanLoader.Connections, c.ProtocolConnectionNumber)
		}
		e.scanLoader.Apply = e.applySuppressions
	}
	e.scanLoader.Tick(db, inst, active)
}

func (e *Engine) applySuppressions(now time.Time, docs []bson.M) {
	entries := make(map[valueKey]jsscan.Entry, len(docs))
	for _, d := range docs {
		if en, ok := jsscan.EntryOf(d); ok {
			entries[valueKey{
				conn:      int(jsmongo.GetDouble(d, "protocolSourceConnectionNumber", 0)),
				baseGroup: int(jsmongo.GetDouble(d, "protocolSourceCommonAddress", 0)),
				address:   int(jsmongo.GetDouble(d, "protocolSourceObjectAddress", 0)),
			}] = en
		}
	}
	e.scanGate.Set(now, entries)
}

// receive queues an acquired value, or leaves it in the gate when its point is
// suppressed.
func (e *Engine) receive(v Dnp3Value) {
	if e.scanGate.Pass(keyOf(v), v.Value, v) {
		e.queue.Push(v)
	}
}

// sendHeld queues a value that was held, as received now. The time at the
// source stays.
func (e *Engine) sendHeld(v Dnp3Value) {
	v.ServerTimestamp = time.Now().UnixMilli()
	e.queue.Push(v)
}

// dropHeld forgets the values held for a connection whose link was lost.
func (e *Engine) dropHeld(conn int) {
	e.scanGate.Drop(func(k valueKey) bool { return k.conn == conn })
}

// scanReturned asks for an integrity scan when the scan of a point is on again
// and nothing was received for it meanwhile: without one the point would stay
// invalid until its next event. One scan serves all the points that return
// together, and a new session begins with one anyway.
func (e *Engine) scanReturned(k valueKey, sent bool) {
	conn := e.byNum[k.conn]
	if conn == nil || sent || !conn.integrityAsked.CompareAndSwap(false, true) {
		return
	}
	go func() {
		time.Sleep(jsscan.FlushPeriod)
		conn.integrityAsked.Store(false)
		session := conn.Session()
		if session == nil || !session.Connected() {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), identifyTimeout)
		defer cancel()
		jslog.Log(jslog.LevelBasic, "%s - Integrity scan: the scan of a point is on again", conn.Name)
		if err := session.ScanClasses(ctx, dnp3.ClassAll); err != nil {
			jslog.Log(jslog.LevelBasic, "%s - Integrity scan failed: %v", conn.Name, err)
		}
	}()
}

// addScanStats adds the applied revision and the traffic of the points to the
// stats of a connection.
func (e *Engine) addScanStats(st bson.M, conn int) {
	jsscan.StatsOf(st, &e.scanGate, &e.scanLoader, conn, func(k valueKey) int { return k.conn },
		func(k valueKey) bson.M {
			return bson.M{"protocolSourceCommonAddress": k.baseGroup, "protocolSourceObjectAddress": k.address}
		})
}
