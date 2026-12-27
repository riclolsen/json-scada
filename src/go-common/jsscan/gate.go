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

// Package jsscan limits how often the values of suppressed points leave a
// protocol driver, so that a chattering point costs less on the whole path
// after it. It is opt-in: a driver offers its values to a Gate before its own
// queue and gives the Loader the instance document it already reads.
//
// The points to suppress are in the pointSuppressions collection, written by
// the alarm-analytics service or by an operator. A change passes at once if
// none was sent in the last interval. Otherwise the newest value is held and
// sent when the interval ends, so the final state always arrives, at most one
// interval late, with its own source time.
//
// A point with its scan off sends nothing. The newest value is held all the
// same and sent when the entry ends, and the Loader marks the point as not
// topical and blocked meanwhile.
//
// It fails open: every entry has an end time that the gate applies by itself,
// and a driver that cannot read the entries scans everything.
package jsscan

import (
	"cmp"
	"context"
	"maps"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// Entry is a suppressed point.
type Entry struct {
	ID       any // key of the point, reported back in the statistics
	Interval time.Duration
	Off      bool      // scan off: no value goes on until the entry ends
	Until    time.Time // the gate ends the entry by itself at this time
}

// Count is the traffic of a suppressed point since its entry began. The
// numbers only grow, so a reader that misses an update loses nothing; Since
// tells it when they started again (driver restart, new entry).
type Count struct {
	Changes   int64 // value changes received
	Discarded int64 // values not sent
	Since     time.Time
}

type item[T any] struct {
	mu sync.Mutex
	Entry
	lastSent time.Time
	held     T
	holding  bool
	seq      int64 // order in which the values were held
	last     float64
	hasLast  bool
	owed     bool // the point was off, and Returned was not called yet
	resumed  bool // a value passed since the scan is on again
	unsent   bool // the last value given to Poll was not to be sent
	count    Count
}

// note counts a change of the value (mu held).
func (it *item[T]) note(value float64) (changed bool) {
	if math.IsNaN(value) || (it.hasLast && it.last == value) {
		return false
	}
	if it.hasLast {
		it.count.Changes++
	}
	it.last, it.hasLast = value, true
	return true
}

// setEntry changes the entry (mu held).
func (it *item[T]) setEntry(e Entry) {
	it.Entry = e
	if e.Off {
		it.owed, it.resumed = true, false
	}
}

// Gate holds the values of the suppressed points. K identifies a point in the
// protocol. Offer and Poll may be called from several goroutines, as long as the
// values of one point come from one of them.
type Gate[K comparable, T any] struct {
	// Returned, when set before the first Set, is called by Flush for every
	// point whose scan is on again. sent tells whether a value received while
	// it was off was sent now. Without one the driver has to ask the device,
	// or the point would wait for its next change.
	Returned func(k K, sent bool)

	busy meter[K]

	// items is replaced, never changed, so Offer takes no lock for the points
	// that are not suppressed.
	items atomic.Pointer[map[K]*item[T]]
	mu    sync.Mutex // serializes the replacements
	flush sync.Mutex // one Flush at a time
	seq   atomic.Int64
}

func (g *Gate[K, T]) load() map[K]*item[T] {
	if m := g.items.Load(); m != nil {
		return *m
	}
	return nil
}

// Len is the number of suppressed points.
func (g *Gate[K, T]) Len() int { return len(g.load()) }

// Set replaces the suppressed points. The ones that are no longer in the list
// end now: their held value goes out with the next Flush.
func (g *Gate[K, T]) Set(now time.Time, entries map[K]Entry) {
	g.mu.Lock()
	defer g.mu.Unlock()
	old := g.load()
	next := make(map[K]*item[T], len(entries))
	for k, e := range entries {
		it := old[k]
		if it == nil {
			it = &item[T]{count: Count{Since: now}}
		}
		it.mu.Lock()
		it.setEntry(e)
		it.mu.Unlock()
		next[k] = it
	}
	for k, it := range old {
		if next[k] == nil {
			it.mu.Lock()
			it.Until = now
			it.mu.Unlock()
			next[k] = it // until Flush sends what it holds
		}
	}
	g.items.Store(&next)
}

// Has reports whether a point is suppressed.
func (g *Gate[K, T]) Has(k K) bool { return g.load()[k] != nil }

// Off reports whether the scan of a point is off now.
func (g *Gate[K, T]) Off(now time.Time, k K) bool {
	it := g.load()[k]
	if it == nil {
		return false
	}
	it.mu.Lock()
	defer it.mu.Unlock()
	return it.Entry.Off && now.Before(it.Until)
}

// Pass is Offer at the current time.
func (g *Gate[K, T]) Pass(k K, value float64, v T) bool {
	return g.Offer(time.Now(), k, value, v)
}

// Offer reports whether the caller must send the value now. When false the
// gate keeps it, and hands it to Flush later unless a newer one comes. value
// is only used to count changes; NaN stands for no measurement and is not
// counted.
func (g *Gate[K, T]) Offer(now time.Time, k K, value float64, v T) bool {
	it := g.load()[k]
	if it == nil {
		g.busy.add(k, value)
		return true
	}
	it.mu.Lock()
	defer it.mu.Unlock()
	if !now.Before(it.Until) {
		// the entry ended: a value still held is older than this one and
		// must not be sent after it
		it.drop()
		it.resumed = true
		g.busy.add(k, value)
		return true
	}
	it.note(value)
	if !it.Entry.Off && !it.holding && now.Sub(it.lastSent) >= it.Interval {
		it.lastSent, it.resumed = now, true
		g.busy.add(k, value)
		return true
	}
	if it.holding {
		it.count.Discarded++
	}
	it.held, it.holding, it.seq = v, true, g.seq.Add(1)
	return false
}

// Poll is Offer for a driver that reads the point again and again: nothing is
// held, the driver must give the value again after its next read. Flush is
// still to be called, for the points whose scan is on again.
func (g *Gate[K, T]) Poll(now time.Time, k K, value float64) bool {
	it := g.load()[k]
	if it == nil {
		g.busy.add(k, value)
		return true
	}
	it.mu.Lock()
	defer it.mu.Unlock()
	if it.note(value) && it.unsent {
		it.count.Discarded++
	}
	if now.Before(it.Until) && (it.Entry.Off || now.Sub(it.lastSent) < it.Interval) {
		it.unsent = true
		return false
	}
	it.lastSent, it.resumed, it.unsent = now, true, false
	g.busy.add(k, value)
	return true
}

// drop forgets the held value (mu held).
func (it *item[T]) drop() {
	var none T
	it.held, it.holding = none, false
}

// Flush sends the held values whose interval ended and those of ended
// entries, oldest first, and forgets the ended entries. A value is sent while
// its point is locked, so a newer one cannot overtake it: send may block, but
// must not call the gate.
func (g *Gate[K, T]) Flush(now time.Time, send func(T)) {
	if g.Len() == 0 {
		return
	}
	g.flush.Lock()
	defer g.flush.Unlock()
	type due struct {
		k   K
		it  *item[T]
		seq int64
	}
	type back struct {
		k    K
		sent bool
	}
	var returned []back
	var list []due
	ended := false
	for k, it := range g.load() {
		it.mu.Lock()
		over := !now.Before(it.Until)
		ended = ended || over
		on := over || !it.Entry.Off
		if it.owed && on {
			returned = append(returned, back{k, it.holding || it.resumed})
			it.owed = false
		}
		if it.holding && on && (over || now.Sub(it.lastSent) >= it.Interval) {
			list = append(list, due{k, it, it.seq})
		}
		it.mu.Unlock()
	}
	slices.SortFunc(list, func(a, b due) int { return cmp.Compare(a.seq, b.seq) })
	for _, d := range list {
		d.it.mu.Lock()
		// an Offer after the end of the entry may have dropped it meanwhile
		if d.it.holding {
			send(d.it.held)
			g.busy.add(d.k, d.it.last)
			d.it.drop()
			d.it.lastSent = now
		}
		d.it.mu.Unlock()
	}
	if g.Returned != nil {
		for _, b := range returned {
			g.Returned(b.k, b.sent)
		}
	}
	if !ended {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	next := maps.Clone(g.load())
	for k, it := range next {
		it.mu.Lock()
		if !now.Before(it.Until) && !it.holding && !it.owed {
			delete(next, k)
		}
		it.mu.Unlock()
	}
	g.items.Store(&next)
}

// FlushPeriod is how often Run looks for values to send.
const FlushPeriod = 200 * time.Millisecond

// Run calls Flush until the context ends. A value reaches send up to one
// interval after it was received: when something after the driver selects by the
// time of reception (the source data queue does), send must renew that time.
func (g *Gate[K, T]) Run(ctx context.Context, send func(T)) {
	t := time.NewTicker(FlushPeriod)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			g.Flush(now, send)
		}
	}
}

// Drop forgets the held values of the points that match, and lets their next
// value pass at once. For a lost link: a value held from before it must not
// make the point valid again.
func (g *Gate[K, T]) Drop(match func(K) bool) {
	for k, it := range g.load() {
		if match(k) {
			it.mu.Lock()
			it.drop()
			it.lastSent = time.Time{}
			it.mu.Unlock()
		}
	}
}

// Stats calls f with the traffic of every suppressed point.
func (g *Gate[K, T]) Stats(f func(k K, id any, c Count)) {
	for k, it := range g.load() {
		it.mu.Lock()
		id, c := it.ID, it.count
		it.mu.Unlock()
		f(k, id, c)
	}
}
