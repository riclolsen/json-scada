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
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func at(s float64) time.Time { return t0.Add(time.Duration(s * float64(time.Second))) }

func entry(interval, until float64) Entry {
	return Entry{Interval: time.Duration(interval * float64(time.Second)), Until: at(until)}
}

func flush(g *Gate[int, int], s float64) []int {
	var out []int
	g.Flush(at(s), func(v int) { out = append(out, v) })
	return out
}

func count(g *Gate[int, int], point int) (c Count) {
	g.Stats(func(k int, _ any, x Count) {
		if k == point {
			c = x
		}
	})
	return c
}

func TestPassesWithoutEntries(t *testing.T) {
	g := &Gate[int, int]{}
	if !g.Pass(1, 1, 1) || !g.Offer(t0, 1, 1, 1) || g.Len() != 0 {
		t.Fatal("an empty gate must let everything pass")
	}
	g.Set(at(0), map[int]Entry{1: entry(60, 600)})
	if !g.Offer(t0, 2, 1, 1) {
		t.Fatal("another point was held")
	}
	if n := testing.AllocsPerRun(100, func() { g.Offer(t0, 2, 1, 1) }); n != 0 {
		t.Fatalf("%v allocations for a point that is not suppressed", n)
	}
}

func TestThrottle(t *testing.T) {
	g := &Gate[int, int]{}
	g.Set(at(0), map[int]Entry{1: entry(10, 600)})
	if !g.Offer(at(0), 1, 1, 1) {
		t.Fatal("the first change must pass at once")
	}
	for i := 2; i <= 5; i++ {
		if g.Offer(at(float64(i)), 1, float64(i%2), i) {
			t.Fatalf("change %d passed inside the interval", i)
		}
	}
	if d := flush(g, 9); len(d) != 0 {
		t.Fatalf("sent early: %v", d)
	}
	if d := flush(g, 10); !slices.Equal(d, []int{5}) {
		t.Fatalf("got %v, want the newest value", d)
	}
	if c := count(g, 1); c.Changes != 4 || c.Discarded != 3 || !c.Since.Equal(at(0)) {
		t.Fatalf("stats %+v", c)
	}
	// an isolated change passes at once again
	if !g.Offer(at(30), 1, 0, 6) {
		t.Fatal("an isolated change was held")
	}
	// renewing the entry keeps the counts, and an invalid sample is no change
	g.Set(at(31), map[int]Entry{1: entry(10, 900)})
	g.Offer(at(32), 1, math.NaN(), 7)
	g.Offer(at(33), 1, 0, 8)
	if c := count(g, 1); c.Changes != 5 || !c.Since.Equal(at(0)) {
		t.Fatalf("stats %+v", c)
	}
}

func TestReleaseSendsTheHeldValue(t *testing.T) {
	g := &Gate[int, int]{}
	g.Set(at(0), map[int]Entry{1: entry(60, 600), 2: entry(60, 600)})
	for _, id := range []int{2, 1} {
		g.Offer(at(0), id, 0, 0)
		g.Offer(at(1), id, 1, id)
	}
	g.Set(at(2), nil)
	if d := flush(g, 2); !slices.Equal(d, []int{2, 1}) {
		t.Fatalf("got %v, want the held values, oldest first", d)
	}
	if g.Len() != 0 {
		t.Fatal("ended entries were kept")
	}
}

func TestExpiresWithoutTheService(t *testing.T) {
	g := &Gate[int, int]{}
	g.Set(at(0), map[int]Entry{1: entry(60, 30)})
	g.Offer(at(0), 1, 0, 1)
	g.Offer(at(10), 1, 1, 2)
	if d := flush(g, 31); !slices.Equal(d, []int{2}) || g.Len() != 0 {
		t.Fatalf("got %v, %d entries", d, g.Len())
	}
}

// A value held when the entry ends must not be sent after a newer one.
func TestExpiredEntryKeepsTheOrder(t *testing.T) {
	g := &Gate[int, int]{}
	g.Set(at(0), map[int]Entry{1: entry(60, 30)})
	g.Offer(at(0), 1, 0, 1)
	g.Offer(at(10), 1, 1, 2)
	if !g.Offer(at(31), 1, 0, 3) {
		t.Fatal("an ended entry must not hold values")
	}
	if d := flush(g, 32); len(d) != 0 {
		t.Fatalf("sent %v after a newer value", d)
	}
}

func TestDropOnLinkLoss(t *testing.T) {
	g := &Gate[int, int]{}
	g.Set(at(0), map[int]Entry{1: entry(60, 600), 2: entry(60, 600)})
	for id := 1; id <= 2; id++ {
		g.Offer(at(0), id, 0, 0)
		g.Offer(at(1), id, 1, id)
	}
	g.Drop(func(k int) bool { return k == 1 })
	if !g.Offer(at(5), 1, 1, 9) {
		t.Fatal("the first value after the link returned was held")
	}
	if d := flush(g, 61); !slices.Equal(d, []int{2}) {
		t.Fatalf("got %v, want only the value of the other link", d)
	}
}

// Whatever happens, the last value sent is the last one offered.
func TestFinalValueAlwaysArrives(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for run := range 2000 {
		g := &Gate[int, int]{}
		now, sent, last := 0.0, 0, 0
		keep := func(v int) {
			if v < sent {
				t.Fatalf("run %d: %d sent after %d", run, v, sent)
			}
			sent = v
		}
		for i := 1; i <= 200; i++ {
			now += rng.Float64() * 5
			switch rng.IntN(10) {
			case 0:
				g.Set(at(now), map[int]Entry{1: entry(float64(rng.IntN(60)), now+rng.Float64()*100)})
			case 1:
				g.Set(at(now), nil)
			case 2, 3, 4:
				g.Flush(at(now), keep)
			default:
				last = i
				if g.Offer(at(now), 1, float64(i%2), i) {
					keep(i)
				}
			}
		}
		g.Flush(at(now+1000), keep)
		if sent != last {
			t.Fatalf("run %d: the last value sent is %d, not %d", run, sent, last)
		}
	}
}

// The same with real goroutines, for the race detector.
func TestConcurrent(t *testing.T) {
	const points, values = 8, 20000
	g := &Gate[int, [2]int]{}
	var sent [points]atomic.Int64
	send := func(v [2]int) {
		if old := sent[v[0]].Swap(int64(v[1])); old > int64(v[1]) {
			t.Errorf("point %d: %d sent after %d", v[0], v[1], old)
		}
	}
	stop := make(chan struct{})
	var others, feeds sync.WaitGroup
	loop := func(f func(i int)) {
		others.Add(1)
		go func() {
			defer others.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
					f(i)
				}
			}
		}()
	}
	loop(func(int) { g.Flush(time.Now(), send) })
	loop(func(i int) {
		e := map[int]Entry{}
		for p := range points {
			if (i+p)%3 != 0 {
				e[p] = Entry{Interval: 50 * time.Microsecond, Until: time.Now().Add(time.Millisecond)}
			}
		}
		g.Set(time.Now(), e)
		g.Stats(func(int, any, Count) {})
	})
	for p := range points {
		feeds.Add(1)
		go func() {
			defer feeds.Done()
			for i := 1; i <= values; i++ {
				if v := [2]int{p, i}; g.Pass(p, float64(i), v) {
					send(v)
				}
			}
		}()
	}
	feeds.Wait()
	close(stop)
	others.Wait()
	g.Flush(time.Now().Add(time.Hour), send)
	for p := range points {
		if n := sent[p].Load(); n != values {
			t.Errorf("point %d ended at %d, not %d", p, n, values)
		}
	}
}

func offEntry(until float64) Entry { return Entry{Off: true, Until: at(until)} }

func TestPoll(t *testing.T) {
	var g Gate[string, struct{}]
	now := time.Now()
	at := func(s int) time.Time { return now.Add(time.Duration(s) * time.Second) }
	if !g.Poll(now, "a", 1) || !g.Poll(now, "a", 1) {
		t.Fatal("a point that is not suppressed is limited")
	}
	g.Set(now, map[string]Entry{"a": {ID: 1, Interval: 10 * time.Second, Until: at(100)}})
	sent := 0
	for s := range 30 {
		if g.Poll(at(s), "a", float64(s)) {
			sent++
		}
	}
	if sent != 3 {
		t.Fatalf("sent %d times in 30 s, want 3", sent)
	}
	g.Stats(func(_ string, _ any, c Count) {
		if c.Changes != 29 || c.Discarded != 26 { // the last one is still to come
			t.Errorf("%+v", c)
		}
	})
	if g.Poll(at(31), "a", 29) != true {
		t.Fatal("the final value was not sent")
	}
	g.Set(at(40), map[string]Entry{"a": {ID: 1, Off: true, Until: at(100)}})
	if g.Poll(at(99), "a", 1) || !g.Poll(at(100), "a", 1) {
		t.Fatal("scan off")
	}
}

func TestScanOff(t *testing.T) {
	type back struct {
		k    int
		sent bool
	}
	var returned []back
	g := &Gate[int, int]{Returned: func(k int, sent bool) { returned = append(returned, back{k, sent}) }}
	check := func(what string, want ...back) {
		t.Helper()
		if !slices.Equal(returned, want) {
			t.Fatalf("%s: returned %v, not %v", what, returned, want)
		}
		returned = nil
	}
	g.Set(at(0), map[int]Entry{1: offEntry(100), 2: offEntry(100)})
	for s := range 50 {
		if g.Offer(at(float64(s)), 1, float64(s%2), s) || len(flush(g, float64(s))) != 0 {
			t.Fatal("a value of a point with the scan off was sent")
		}
	}
	if !g.Off(at(50), 1) || g.Off(at(50), 3) || g.Off(at(100), 1) {
		t.Fatal("Off is wrong")
	}
	check("while off")
	if c := count(g, 1); c.Changes != 49 {
		t.Fatalf("%+v", c)
	}
	// released: the last value arrives, and the point without one is reported
	g.Set(at(60), nil)
	if out := flush(g, 60); !slices.Equal(out, []int{49}) {
		t.Fatalf("sent %v", out)
	}
	slices.SortFunc(returned, func(a, b back) int { return a.k - b.k })
	check("released", back{1, true}, back{2, false})
	if g.Len() != 0 || len(flush(g, 61)) != 0 {
		t.Fatal("the entries did not end")
	}
	check("once only")

	// it ends by itself, and a value that comes before Flush counts as sent
	g.Set(at(200), map[int]Entry{1: offEntry(210)})
	if !g.Offer(at(211), 1, 1, 7) || len(flush(g, 211)) != 0 {
		t.Fatal("the entry did not end by itself")
	}
	check("expired", back{1, true})

	// from off to throttled: the scan is on again
	g.Set(at(300), map[int]Entry{1: offEntry(900), 2: offEntry(900)})
	g.Offer(at(301), 1, 1, 8)
	g.Set(at(310), map[int]Entry{1: entry(10, 900), 2: entry(10, 900)})
	if out := flush(g, 310); !slices.Equal(out, []int{8}) {
		t.Fatalf("sent %v", out)
	}
	slices.SortFunc(returned, func(a, b back) int { return a.k - b.k })
	check("throttled", back{1, true}, back{2, false})
	if g.Len() != 2 {
		t.Fatal("the throttle was lost")
	}
}

func TestScanOffKeepsNothingOfALostLink(t *testing.T) {
	var sent []bool
	g := &Gate[int, int]{Returned: func(_ int, s bool) { sent = append(sent, s) }}
	g.Set(at(0), map[int]Entry{1: offEntry(100)})
	g.Offer(at(1), 1, 1, 1)
	g.Drop(func(int) bool { return true })
	if g.Offer(at(2), 1, 1, 2) {
		t.Fatal("the scan went on after a lost link")
	}
	g.Drop(func(int) bool { return true })
	g.Set(at(3), nil)
	if out := flush(g, 3); len(out) != 0 || !slices.Equal(sent, []bool{false}) {
		t.Fatalf("%v %v", out, sent)
	}
}

func TestBusiest(t *testing.T) {
	g := &Gate[int, int]{}
	of := func(k int) int { return k / 100 }
	if len(g.busy.busiest(at(0), 1, of)) != 0 {
		t.Fatal("not empty")
	}
	for i := range 20 { // point 100+i is written 10 i times, half of them changes
		for n := range 10 * i {
			g.Offer(at(float64(n)/10), 100+i, float64(n/2), 0)
		}
	}
	g.Offer(at(1), 200, 1, 0) // not busy
	if len(g.busy.busiest(at(59), 1, of)) != 0 {
		t.Fatal("before the minute")
	}
	top := g.busy.busiest(at(60), 1, of)
	if len(top) != busyTop || top[0] != (Busy[int]{119, 190, 94}) || top[9].Point != 110 {
		t.Fatalf("%v", top)
	}
	if len(g.busy.busiest(at(61), 1, of)) != busyTop || len(g.busy.busiest(at(61), 2, of)) != 0 {
		t.Fatal("wrong connection or forgotten")
	}
	if len(g.busy.busiest(at(125), 1, of)) != 0 {
		t.Fatal("not counted again")
	}
}

func TestMarkUpdate(t *testing.T) {
	source := bson.M{"timeTag": at(1), "valueAtSource": 5.0, "timeTagAtSource": at(0), "invalidAtSource": false}
	f, u := markUpdate(bson.M{"_id": 1.0, "sourceDataUpdate": source}, false, at(10))
	next := u["sourceDataUpdate"].(bson.M)
	if f["sourceDataUpdate.timeTag"] != at(1) || u["invalid"] != true || u["blockedAtSource"] != true ||
		next["valueAtSource"] != 5.0 || next["invalidAtSource"] != true || next["notTopicalAtSource"] != true ||
		next["blockedAtSource"] != true || next["rangeCheck"] == nil || next["timeTagAtSource"] != at(0) {
		t.Fatalf("%v %v", f, u)
	}
	if source["invalidAtSource"] != false {
		t.Fatal("the source was changed")
	}
	// the value of the operator stays valid
	if _, u := markUpdate(bson.M{"_id": 1.0, "substituted": true, "sourceDataUpdate": source}, false, at(10)); u["invalid"] != nil || u["sourceDataUpdate"] == nil {
		t.Fatalf("%v", u)
	}
	// with the queue the stored update can be old
	if _, u := markUpdate(bson.M{"_id": 1.0, "sourceDataUpdate": source}, true, at(10)); u["invalid"] != true || u["sourceDataUpdate"] != nil {
		t.Fatalf("%v", u)
	}
	if _, u := markUpdate(bson.M{"_id": 1.0, "substituted": true}, true, at(10)); u != nil {
		t.Fatalf("%v", u)
	}
}

func TestEntryOf(t *testing.T) {
	until := bson.NewDateTimeFromTime(at(60))
	e, ok := EntryOf(bson.M{"_id": 7.0, "scanMode": "throttled", "intervalSeconds": 10.0, "until": until})
	if off, ok := EntryOf(bson.M{"_id": 7.0, "scanMode": "off", "until": until}); !ok || !off.Off || off.ID != 7.0 {
		t.Fatalf("%+v %v", off, ok)
	}
	if !ok || e.Off || e.ID != 7.0 || e.Interval != 10*time.Second || !e.Until.Equal(at(60)) {
		t.Fatalf("%+v %v", e, ok)
	}
	for _, doc := range []bson.M{
		{"scanMode": "throttled", "intervalSeconds": 10.0},
		{"scanMode": "throttled", "intervalSeconds": 0.0, "until": until},
		{"scanMode": "off"},
		{"scanMode": "normal", "intervalSeconds": 10.0, "until": until},
	} {
		if _, ok := EntryOf(doc); ok {
			t.Errorf("%v must not throttle", doc)
		}
	}
}

func TestStatsOf(t *testing.T) {
	g, l := &Gate[int, int]{}, &Loader{}
	st := bson.M{}
	StatsOf(st, g, l, 1, func(k int) int { return k / 10 }, func(k int) bson.M { return KeyName(k) })
	if _, ok := st[StatsPointsField]; ok || st[StatsRevisionField] != 0.0 {
		t.Fatalf("%v", st)
	}
	e := entry(10, 600)
	e.ID = 5.0
	g.Set(at(0), map[int]Entry{11: e, 21: e})
	StatsOf(st, g, l, 1, func(k int) int { return k / 10 }, func(k int) bson.M { return KeyName(k) })
	if a, _ := st[StatsPointsField].(bson.A); len(a) != 1 {
		t.Fatalf("%v", st)
	}
}

func BenchmarkPassNothingSuppressed(b *testing.B) {
	g := &Gate[[3]int, [64]byte]{}
	for b.Loop() {
		g.Pass([3]int{61, 1, 1234}, 1, [64]byte{})
	}
}

func BenchmarkPassOthersSuppressed(b *testing.B) {
	g := &Gate[[3]int, [64]byte]{}
	e := map[[3]int]Entry{}
	for i := range 100 {
		e[[3]int{61, 1, i}] = Entry{Interval: time.Second, Until: time.Now().Add(time.Hour)}
	}
	g.Set(time.Now(), e)
	for b.Loop() {
		g.Pass([3]int{61, 1, 1234}, 1, [64]byte{})
	}
}
