package health

import (
	"slices"
	"time"
)

// Tracker follows the findings of the points of one equipment from their
// hours. It does what the service does with its databases, for tests and the
// simulator.
type Tracker struct {
	Config Config
	points []tracked
}

type tracked struct {
	open   map[Kind]Found
	hours  []Hour
	base   Baseline
	baseAt int64
}

// Change is a finding that began or ended.
type Change struct {
	Found
	Point int
	At    time.Time
	Ended bool
}

// Add takes the same hour of every point: one without samples only moves the
// time.
func (t *Tracker) Add(hours ...Hour) []Change {
	if t.points == nil {
		t.points = make([]tracked, len(hours))
	}
	now := hours[0].At.Add(time.Hour)
	verdicts, places, known := make([]Verdict, len(hours)), make([]string, len(hours)), make([]bool, len(hours))
	for i, h := range hours {
		p := &t.points[i]
		if p.open == nil {
			p.open = map[Kind]Found{}
		}
		if h.Samples > 0 {
			p.hours = append(p.hours, h)
		}
		if day := now.Unix() / 86400; day != p.baseAt {
			p.baseAt = day
			p.base = t.Config.BaselineOf(p.hours, p.open, now)
		}
		verdicts[i], places[i] = t.Config.Judge(p.base, p.hours, now), "same"
		_, known[i] = p.open[Noise]
	}
	t.Config.Compare(verdicts, places, known)
	var out []Change
	for i, v := range verdicts {
		open := t.points[i].open
		for _, f := range v.Found {
			if _, ok := open[f.Kind]; !ok {
				open[f.Kind] = f
				out = append(out, Change{f, i, now, false})
			}
		}
		for _, k := range Kinds {
			if f, ok := open[k]; ok && v.Of(k) == Good {
				delete(open, k)
				out = append(out, Change{f, i, now, true})
			}
		}
	}
	return out
}

// BaselineOf makes the baseline of a point with some findings.
func (c Config) BaselineOf(hours []Hour, open map[Kind]Found, now time.Time) Baseline {
	b := c.NewBaseline(c.Window(hours, open, now))
	if b.Days < c.MinDays {
		n, s := open[Noise], open[Spikes]
		if n.Usual > 0 || s.Kind != "" {
			return c.Remembered(n.Usual, s.Usual)
		}
	}
	return b
}

// Window returns the hours that make the baseline: those of BaselineDays,
// before any noise or spikes already found, which would become usual.
func (c Config) Window(hours []Hour, open map[Kind]Found, now time.Time) []Hour {
	from, to := now.AddDate(0, 0, -c.BaselineDays), now
	for _, k := range []Kind{Noise, Spikes} {
		if f, ok := open[k]; ok && f.Since.Before(to) {
			to = f.Since
			from = to.AddDate(0, 0, -c.BaselineDays)
		}
	}
	before := func(t time.Time) int {
		i, _ := slices.BinarySearchFunc(hours, t, func(h Hour, t time.Time) int { return h.At.Compare(t) })
		return i
	}
	return hours[before(from):before(to)]
}
