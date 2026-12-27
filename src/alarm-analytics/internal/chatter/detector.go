// Package chatter finds points that change too often and decides how to
// suppress them. It is pure logic: detection works on the changes counted by
// a PostgreSQL query (or by Aggregate in memory), with an explicit clock.
package chatter

import (
	"sort"
	"time"

	"alarm-analytics/internal/scada"
)

// Batch summarizes the hist rows of one point since the last query. Invalid
// samples and integrity records are left out.
type Batch struct {
	Point     int
	Digital   bool
	First     float64 // value of the first row
	Last      float64
	FirstStep float64 // first difference that is not zero
	LastStep  float64
	Changes   int // value changes between the rows
	Turns     int // changes of direction between the rows
	LastTime  time.Time
}

// Aggregate makes the batches from rows, as the query of the service does.
func Aggregate(rows []scada.HistRow) []Batch {
	sorted := append([]scada.HistRow(nil), rows...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Point != sorted[j].Point {
			return sorted[i].Point < sorted[j].Point
		}
		return sorted[i].Time.Before(sorted[j].Time)
	})
	var out []Batch
	for _, r := range sorted {
		if r.Invalid || r.Integrity {
			continue
		}
		if n := len(out); n == 0 || out[n-1].Point != r.Point {
			out = append(out, Batch{Point: r.Point, Digital: !r.Analog, First: r.Value, Last: r.Value, LastTime: r.Time})
			continue
		}
		b := &out[len(out)-1]
		if step := r.Value - b.Last; step != 0 {
			b.Changes++
			if b.LastStep == 0 {
				b.FirstStep = step
			} else if (step > 0) != (b.LastStep > 0) {
				b.Turns++
			}
			b.LastStep = step
		}
		b.Last, b.LastTime = r.Value, r.Time
	}
	return out
}

// Rule is what counts as chattering.
type Rule struct {
	Window  time.Duration
	Digital int // more changes than this in a window
	Analog  int
	// Turns is the smallest share of the analog changes that go back.
	Turns float64
}

// DefaultRule is the rule of section 3.2 of the plan.
func DefaultRule() Rule {
	return Rule{Window: time.Minute, Digital: 5, Analog: 60, Turns: 0.5}
}

type bucket struct {
	at             time.Time
	changes, turns int
}

type history struct {
	digital bool
	last    float64
	step    float64
	buckets []bucket
}

// Detector counts the changes of every point in a sliding window.
type Detector struct {
	rule   Rule
	points map[int]*history
}

// SetRule changes the rule, keeping what was counted.
func (d *Detector) SetRule(r Rule) { d.rule = r }

// NewDetector creates a detector.
func NewDetector(rule Rule) *Detector { return &Detector{rule: rule, points: map[int]*history{}} }

// Add takes the batches of one query and returns the chattering points,
// sorted, with their changes in the window.
func (d *Detector) Add(now time.Time, batches []Batch) []Detection {
	for _, b := range batches {
		h := d.points[b.Point]
		if h == nil {
			h = &history{digital: b.Digital, last: b.First}
			d.points[b.Point] = h
		}
		k := bucket{at: now, changes: b.Changes, turns: b.Turns}
		if step := b.First - h.last; step != 0 { // between two queries
			k.changes++
			if h.step != 0 && (step > 0) != (h.step > 0) {
				k.turns++
			}
			h.step = step
		}
		if b.LastStep != 0 {
			if h.step != 0 && (b.FirstStep > 0) != (h.step > 0) {
				k.turns++
			}
			h.step = b.LastStep
		}
		h.last = b.Last
		h.buckets = append(h.buckets, k)
	}
	var out []Detection
	for id, h := range d.points {
		for len(h.buckets) > 0 && now.Sub(h.buckets[0].at) >= d.rule.Window {
			h.buckets = h.buckets[1:]
		}
		if len(h.buckets) == 0 {
			// the last value stays, to notice the next change
			continue
		}
		changes, turns := 0, 0
		for _, k := range h.buckets {
			changes += k.changes
			turns += k.turns
		}
		if h.digital && changes > d.rule.Digital ||
			!h.digital && changes > d.rule.Analog && float64(turns) >= d.rule.Turns*float64(changes) {
			out = append(out, Detection{Point: id, Changes: changes, Turns: turns, at: now, buckets: h.buckets})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Point < out[j].Point })
	return out
}

// Detection is a chattering point.
type Detection struct {
	Point   int
	Changes int // in the window
	Turns   int

	at      time.Time
	buckets []bucket
}

// Within counts the changes of the last d, at most the window of the rule.
func (d Detection) Within(w time.Duration) (changes, turns int) {
	if d.buckets == nil {
		return d.Changes, d.Turns
	}
	for _, k := range d.buckets {
		if d.at.Sub(k.at) < w {
			changes += k.changes
			turns += k.turns
		}
	}
	return changes, turns
}
