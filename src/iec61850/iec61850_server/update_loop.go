/*
 * IEC 61850 MMS Server driver (IEC61850-90-2 gateway) for {json:scada}, in Go.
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

// The model update path: a single writer drains the queue fed by the
// MongoDB change stream and applies batches atomically, which is what
// drives report generation.

package main

import (
	"context"
	"sync"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"github.com/dscsystems/go-iec61850/mms"
	"github.com/dscsystems/go-iec61850/model"
	"github.com/dscsystems/go-iec61850/server"
)

// updateBatchLimit is how many point updates are applied under one model
// transaction, as in the C# driver.
const updateBatchLimit = 500

// PointUpdate is a pending value change to push into the model.
type PointUpdate struct {
	Point       *MappedPoint
	Value       float64
	ValueString string
	Invalid     bool
	Substituted bool
	Overflow    bool
	Transient   bool
	NotTopical  bool
	Blocked     bool
	Test        bool
	Src         *SourceQuality // as sent by the source, nil: from the flags above

	SourceTime    time.Time
	HasSourceTime bool
	SourceTimeOk  bool
}

// updateQueue holds pending updates between the change stream and the
// model writer.
var updateQueue struct {
	mu    sync.Mutex
	items []PointUpdate
}

// updateQueueLimit bounds the updates kept while the model cannot take
// them (the listener is not bound yet). Above it the oldest are dropped: the
// resync of the change stream and the newest updates carry the current
// values.
const updateQueueLimit = 200000

func enqueueUpdate(u PointUpdate) {
	updateQueue.mu.Lock()
	updateQueue.items = append(updateQueue.items, u)
	n := len(updateQueue.items) - updateQueueLimit
	if n > 0 {
		updateQueue.items = updateQueue.items[n:]
	}
	updateQueue.mu.Unlock()
	if n > 0 {
		jslog.Log(jslog.LevelDetailed, "Update queue full: %d oldest update(s) discarded", n)
	}
}

func dequeueUpdate() (PointUpdate, bool) {
	updateQueue.mu.Lock()
	defer updateQueue.mu.Unlock()
	if len(updateQueue.items) == 0 {
		return PointUpdate{}, false
	}
	u := updateQueue.items[0]
	updateQueue.items = updateQueue.items[1:]
	return u, true
}

// dequeueUpdateUnless takes the next update unless its point is in seen.
func dequeueUpdateUnless(seen map[*MappedPoint]bool) (PointUpdate, bool) {
	updateQueue.mu.Lock()
	defer updateQueue.mu.Unlock()
	if len(updateQueue.items) == 0 || seen[updateQueue.items[0].Point] {
		return PointUpdate{}, false
	}
	u := updateQueue.items[0]
	updateQueue.items = updateQueue.items[1:]
	return u, true
}

// takeBatch returns first and the queued updates that can share its model
// transaction. Reports are made when a transaction ends, with the values
// the model then has: a second change of a point in it would overwrite the
// first one (a breaker opening and closing would not be seen), so the batch
// ends before a point repeats.
func takeBatch(first PointUpdate) []PointUpdate {
	batch := []PointUpdate{first}
	seen := map[*MappedPoint]bool{first.Point: true}
	for len(batch) < updateBatchLimit {
		u, ok := dequeueUpdateUnless(seen)
		if !ok {
			break
		}
		seen[u.Point] = true
		batch = append(batch, u)
	}
	return batch
}

func updateQueueLen() int {
	updateQueue.mu.Lock()
	defer updateQueue.mu.Unlock()
	return len(updateQueue.items)
}

// updateFromPoint builds an update from a realtimeData document.
func updateFromPoint(mp *MappedPoint, p *Point) PointUpdate {
	return PointUpdate{
		Point:         mp,
		Value:         p.Value,
		ValueString:   p.ValueString,
		Invalid:       p.Invalid,
		Substituted:   p.Substituted,
		Overflow:      p.Overflow,
		Transient:     p.Transient,
		NotTopical:    p.NotTopical,
		Blocked:       p.Blocked,
		Src:           p.Src,
		SourceTime:    p.TimeTagAtSource,
		HasSourceTime: p.HasTimeTagAtSource,
		SourceTimeOk:  p.TimeTagAtSourceOk,
	}
}

// updateLoop is the single model writer, one transaction per takeBatch.
func updateLoop(ctx context.Context, g *Gateway) {
	for ctx.Err() == nil {
		if !g.Serving() {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		upd, ok := dequeueUpdate()
		if !ok {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		batch := takeBatch(upd)
		g.srv.Update(func(tx *server.Tx) {
			for _, u := range batch {
				applyUpdate(tx, u)
			}
		})
	}
}

// applyUpdate writes one point into the model: timestamp first, then
// quality, then the value — the value write is the report trigger, so the
// other two are already in place when the report fires.
func applyUpdate(tx *server.Tx, upd PointUpdate) {
	mp := upd.Point
	if mp == nil {
		return
	}

	ts := upd.SourceTime
	tq := mms.TimeAccuracy(10)
	if !upd.HasSourceTime {
		ts = time.Now().UTC()
		tq |= mms.TimeClockNotSynchronized
	} else if !upd.SourceTimeOk {
		tq |= mms.TimeClockNotSynchronized
	}
	tx.Set(mp.TRef, mp.FC, mms.NewUTCTime(ts, tq))
	tx.Set(mp.QRef, mp.FC, mapQuality(upd).Value())

	switch mp.Kind {
	case KindSPS, KindSPC:
		tx.Set(mp.ValueRef, mp.FC, mms.NewBool(upd.Value != 0))
	case KindMV, KindAPC:
		tx.Set(mp.ValueRef, mp.FC, mms.NewFloat32(float32(upd.Value)))
	case KindINS, KindINC:
		tx.Set(mp.ValueRef, mp.FC, mms.NewInt32(int32(upd.Value)))
	case KindVSS:
		tx.Set(mp.ValueRef, mp.FC, mms.NewVisibleString(upd.ValueString))
	}
}

// mapSourceQuality maps the quality the source sent (IEC 61850-80-1): IV gives
// invalid, NT questionable + oldData, OV questionable + overflow, SB source
// substituted, BL operatorBlocked. A point marked invalid for no reason the
// source gave (link lost, stale) is questionable + oldData (invalid + oldData
// when it was invalid already). A double point in intermediate or faulty state
// is invalid: the model carries it as a bool.
func mapSourceQuality(upd PointUpdate) model.Quality {
	s := upd.Src
	dpBad := s.DoublePoint == 0 || s.DoublePoint == 3
	old := s.NotTopical || (upd.Invalid && !(s.Invalid || s.NotTopical || upd.Overflow || upd.Transient || dpBad))
	q := model.QualityGood
	switch {
	case s.Invalid || dpBad:
		q = q.WithValidity(model.ValidityInvalid)
	case old || upd.Overflow:
		q = q.WithValidity(model.ValidityQuestionable)
		if upd.Overflow {
			q |= model.QualityOverflow
		}
	default:
		q = q.WithValidity(model.ValidityGood)
	}
	// oldData also next to invalid: a lost link must reach the client for a
	// point that was already invalid (a double point in faulty state)
	if old {
		q |= model.QualityOldData
	}
	if s.Substituted || upd.Substituted {
		q |= model.QualitySubstituted
	}
	if s.Blocked {
		q |= model.QualityOperatorBlocked
	}
	if upd.Test {
		q |= model.QualityTest
	}
	return q
}

// mapQuality maps the json-scada quality flags onto an IEC 61850-7-3
// Quality, exactly as the C# driver does.
func mapQuality(upd PointUpdate) model.Quality {
	if upd.Src != nil {
		return mapSourceQuality(upd)
	}
	q := model.QualityGood
	switch {
	case upd.Invalid:
		q = q.WithValidity(model.ValidityInvalid)
	case upd.Overflow || upd.Transient || upd.NotTopical:
		q = q.WithValidity(model.ValidityQuestionable)
		if upd.Overflow {
			q |= model.QualityOverflow
		}
		if upd.Transient {
			q |= model.QualityOscillatory
		}
	default:
		q = q.WithValidity(model.ValidityGood)
	}
	if upd.NotTopical {
		q |= model.QualityOldData
	}
	if upd.Blocked {
		q |= model.QualityOperatorBlocked
	}
	if upd.Substituted {
		q |= model.QualitySubstituted
	}
	if upd.Test {
		q |= model.QualityTest
	}
	return q
}

// applyInitialValues pushes the startup snapshot of the database into the
// model, so a client that connects before the first change stream event
// still reads current data.
func applyInitialValues(g *Gateway, points []*Point) {
	n := 0
	g.srv.Update(func(tx *server.Tx) {
		for _, p := range points {
			mp := g.built.ByTag[p.Tag]
			if mp == nil || mp.IsCommand {
				continue
			}
			applyUpdate(tx, updateFromPoint(mp, p))
			n++
		}
	})
	jslog.Log(jslog.LevelBasic, "Initial values loaded into the model (%d points).", n)
}
