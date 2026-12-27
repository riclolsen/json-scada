/*
 * Shared {json:scada} driver support library, in Go.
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

package jsscan

import (
	"context"
	"math"
	"reflect"
	"slices"
	"sync/atomic"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	// CollectionName is the collection of the suppressed points.
	CollectionName = "pointSuppressions"
	// RevisionField of protocolDriverInstances is increased after every
	// change of pointSuppressions that concerns the instance.
	RevisionField = "scanRevision"
	// StatsRevisionField of the connection stats is the revision the driver
	// applied. Its presence tells the service that the driver has a gate.
	StatsRevisionField = "scanRevision"
	// StatsPointsField of the connection stats lists the traffic of the
	// suppressed points. Absent when there are none.
	StatsPointsField = "suppressedPoints"
	// StatsOffField of the connection stats is true when the driver can set
	// the scan of a point off.
	StatsOffField = "scanOff"
	// StatsBusyField of the connection stats lists the points written most
	// often in the last minute. Absent when none is busy.
	StatsBusyField = "busiestPoints"

	// ModeThrottled and ModeOff are the values of scanMode.
	ModeThrottled = "throttled"
	ModeOff       = "off"

	readTimeout = 5 * time.Second
	// recheckPeriod is how often the entries are read without a new revision:
	// a writer that stopped between the entry and the revision told nobody.
	recheckPeriod = time.Minute
)

// Loader reads the suppressed points of a driver instance when their revision
// in the instance document changed or the node became active, and once a minute
// in case a revision is missing. Entries that did not change are not applied
// again.
type Loader struct {
	// Connections are the protocolConnectionNumber of the instance.
	Connections []int
	// Apply receives the documents of the suppressed points, not ended yet.
	Apply func(now time.Time, docs []bson.M)

	loaded   bool
	readAt   time.Time     // last time the entries were read
	docs     []bson.M      // the entries applied
	revision atomic.Uint64 // bits of the float
	off      []any         // keys of the points with the scan off
	marks    int           // how many times they are still to be marked
}

// Tick is the OnInstance callback of jsredundancy.Controller. After a failed
// read the entries in use stay until they end, and the next Tick tries again.
func (l *Loader) Tick(db *mongo.Database, inst bson.M, active bool) {
	if !active {
		l.loaded = false
		return
	}
	rev := jsmongo.GetDouble(inst, RevisionField, 0)
	now := time.Now()
	if !l.loaded && rev == 0 {
		// nothing was ever suppressed, as far as the revision tells
		l.loaded, l.readAt = true, now
		l.revision.Store(0)
		return
	}
	same := l.loaded && rev == l.Revision()
	if same && now.Sub(l.readAt) < recheckPeriod {
		l.mark(db)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
	defer cancel()
	cur, err := db.Collection(CollectionName).Find(ctx, bson.M{
		"protocolSourceConnectionNumber": bson.M{"$in": l.Connections},
		"until":                          bson.M{"$gt": now},
	}, options.Find().SetSort(bson.M{"_id": 1}))
	var docs []bson.M
	if err == nil {
		err = cur.All(ctx, &docs)
	}
	if err != nil {
		jslog.Log(jslog.LevelBasic, "Suppressed points - Error reading, keeping the last ones: %v", err)
		return
	}
	l.readAt = now
	if same && slices.EqualFunc(docs, l.docs, func(a, b bson.M) bool { return reflect.DeepEqual(a, b) }) {
		l.mark(db)
		return
	}
	l.loaded, l.docs = true, docs
	l.revision.Store(math.Float64bits(rev))
	l.Apply(now, docs)
	l.off, l.marks = nil, markTimes
	for _, d := range docs {
		if e, ok := EntryOf(d); ok && e.Off {
			l.off = append(l.off, e.ID)
		}
	}
	l.mark(db)
	jslog.Log(jslog.LevelBasic, "Suppressed points - Revision %v: %d", rev, len(docs))
}

// Revision is the revision in use, for the connection stats.
func (l *Loader) Revision() float64 { return math.Float64frombits(l.revision.Load()) }

// EntryOf reads the fields every driver needs of a pointSuppressions
// document. False when the driver has nothing to do for it.
func EntryOf(doc bson.M) (Entry, bool) {
	e := Entry{
		ID:       doc["_id"],
		Interval: time.Duration(jsmongo.GetDouble(doc, "intervalSeconds", 0) * float64(time.Second)),
		Until:    jsmongo.GetTime(doc, "until"),
	}
	switch jsmongo.GetString(doc, "scanMode", "") {
	case ModeOff:
		e.Off = true
		return e, !e.Until.IsZero()
	case ModeThrottled:
		return e, e.Interval > 0 && !e.Until.IsZero()
	}
	return e, false
}

// StatsOf adds the state of the gate to the stats of a connection. of tells
// which connection a point belongs to, and name how it is found in
// realtimeData: its pointKey, or the fields of its address.
func StatsOf[K comparable, T any](st bson.M, g *Gate[K, T], l *Loader, connection int, of func(K) int, name func(K) bson.M) {
	st[StatsRevisionField] = l.Revision()
	st[StatsOffField] = true
	var busy bson.A
	for _, b := range g.busy.busiest(time.Now(), connection, of) {
		doc := name(b.Point)
		doc["writes"], doc["changes"] = float64(b.Writes), float64(b.Changes)
		busy = append(busy, doc)
	}
	if len(busy) > 0 {
		st[StatsBusyField] = busy
	}
	if g.Len() == 0 {
		return
	}
	var list bson.A
	g.Stats(func(k K, id any, c Count) {
		if of(k) == connection {
			list = append(list, bson.M{"pointKey": id, "changes": float64(c.Changes),
				"discarded": float64(c.Discarded), "since": c.Since})
		}
	})
	if len(list) > 0 {
		st[StatsPointsField] = list
	}
}

// KeyName is the name function of StatsOf for drivers that know a point by
// its key.
func KeyName(key any) bson.M { return bson.M{"pointKey": key} }
