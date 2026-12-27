package score

import (
	"time"

	"alarm-analytics/internal/chatter"
	"alarm-analytics/internal/pipeline"
	"alarm-analytics/internal/processor"
	"alarm-analytics/internal/sim"
)

// Chatter is the score of the chatter control. Scores of several runs add up.
type Chatter struct {
	Runs int
	// Over are the points that passed the threshold and may be suppressed.
	Over, Throttled, Late int
	Worst                 time.Duration // longest time from the threshold to the throttle
	Below                 int           // chattering points that never pass the threshold
	Normal                int           // points throttled without passing the threshold, or marked normal
	Protected             int           // protected points touched
	ProtectedOver         int           // protected points over the threshold: reported, not touched
	Shelved               int
	Releases, Repeats     int // releases, and points suppressed more than once
	WrongFinal            int // final value not the last one of the field
	MissingAlarm          int // active condition without an active alarm at the end
	StillOpen             int // points still suppressed at the end
	Offered, Sent         int
	Writes, WritesBefore  int // MongoDB writes with the control and without
	Alarms, AlarmsBefore  int
	Slowest               time.Duration // longest delay of a final value
}

// Add accumulates another score.
func (s *Chatter) Add(o Chatter) {
	s.Runs += o.Runs
	s.Over += o.Over
	s.Throttled += o.Throttled
	s.Late += o.Late
	s.Worst = max(s.Worst, o.Worst)
	s.Below += o.Below
	s.Normal += o.Normal
	s.Protected += o.Protected
	s.ProtectedOver += o.ProtectedOver
	s.Shelved += o.Shelved
	s.Releases += o.Releases
	s.Repeats += o.Repeats
	s.WrongFinal += o.WrongFinal
	s.MissingAlarm += o.MissingAlarm
	s.StillOpen += o.StillOpen
	s.Offered += o.Offered
	s.Sent += o.Sent
	s.Writes += o.Writes
	s.WritesBefore += o.WritesBefore
	s.Alarms += o.Alarms
	s.AlarmsBefore += o.AlarmsBefore
	s.Slowest = max(s.Slowest, o.Slowest)
}

// WritesSaved is the share of the MongoDB writes that suppression avoids.
func (s Chatter) WritesSaved() float64 { return 1 - ratio(s.Writes, s.WritesBefore) }

// crossings finds when each point passes the threshold, straight from the
// samples: an independent count to compare the detector with.
func crossings(sc *sim.Scenario, rule chatter.Rule) map[int]time.Time {
	type track struct {
		has     bool
		last    float64
		step    float64
		changes []time.Time
		turns   []time.Time
	}
	out := map[int]time.Time{}
	all := map[int]*track{}
	drop := func(a []time.Time, now time.Time) []time.Time {
		for len(a) > 0 && now.Sub(a[0]) >= rule.Window {
			a = a[1:]
		}
		return a
	}
	for _, s := range sc.Samples {
		p := sc.Site.Points[s.Point]
		t := all[s.Point]
		if t == nil {
			t = &track{last: p.Initial}
			all[s.Point] = t
		}
		if s.GI || s.Invalid || s.Value == t.last {
			continue
		}
		step := s.Value - t.last
		if t.step != 0 && (step > 0) != (t.step > 0) {
			t.turns = append(t.turns, s.Time)
		}
		t.last, t.step = s.Value, step
		t.changes = append(drop(t.changes, s.Time), s.Time)
		t.turns = drop(t.turns, s.Time)
		if _, ok := out[s.Point]; ok {
			continue
		}
		if p.Digital && len(t.changes) > rule.Digital ||
			!p.Digital && len(t.changes) > rule.Analog && float64(len(t.turns)) >= rule.Turns*float64(len(t.changes)) {
			out[s.Point] = s.Time
		}
	}
	return out
}

// ScoreChatter compares a run with the answers. limit is the longest time
// allowed from the threshold to the throttle.
func ScoreChatter(sc *sim.Scenario, run *pipeline.ChatterRun, cfg chatter.Config, rule chatter.Rule, limit time.Duration) Chatter {
	s := Chatter{Runs: 1, Offered: run.Offered, Sent: run.Sent, Writes: run.Model.Count.Writes,
		Alarms: run.Model.Count.Alarms, Slowest: run.Late}
	before := pipeline.Chatter(sc, off(cfg), rule, pipeline.DefaultTiming())
	s.WritesBefore, s.AlarmsBefore = before.Model.Count.Writes, before.Model.Count.Alarms

	over := crossings(sc, rule)
	chattering := map[int]bool{}
	for _, c := range sc.Answer.Chatter {
		chattering[c.Point] = true
		if _, ok := over[c.Point]; !ok {
			s.Below++
		}
	}
	for id, at := range over {
		if yes, _ := cfg.Protected(sc.Site.Points[id]); yes {
			s.ProtectedOver++
			continue
		}
		if !chattering[id] {
			continue // counted below when it was throttled
		}
		s.Over++
		applied, ok := run.Applied[id]
		if !ok {
			continue
		}
		s.Throttled++
		if d := applied.Sub(at); d > limit {
			s.Late++
			s.Worst = max(s.Worst, d)
		} else {
			s.Worst = max(s.Worst, d)
		}
	}
	normal := map[int]bool{}
	for _, id := range sc.Answer.Normal {
		normal[id] = true
	}
	for id := range run.Applied {
		_, passed := over[id]
		if yes, _ := cfg.Protected(sc.Site.Points[id]); yes {
			s.Protected++
		} else if !chattering[id] || normal[id] || !passed {
			s.Normal++
		}
	}
	times := map[int]int{}
	open := map[int]bool{}
	for _, st := range run.Steps {
		if st.Observed {
			continue
		}
		switch st.Kind {
		case chatter.ActionThrottle:
			times[st.Point]++
			open[st.Point] = true
		case chatter.ActionShelve:
			s.Shelved++
		case chatter.ActionRelease:
			s.Releases++
			delete(open, st.Point)
		}
	}
	for _, n := range times {
		if n > 1 {
			s.Repeats++
		}
	}
	s.StillOpen = len(open)

	last := map[int]float64{}
	for _, x := range sc.Samples {
		last[x.Point] = x.Value
	}
	for id, v := range last {
		p := sc.Site.Points[id]
		if p.Digital && p.IsEvent {
			continue // the OFF state of a protection event is not written
		}
		if run.Model.Value(id) != v {
			s.WrongFinal++
		}
		if _, touched := run.Applied[id]; !touched || open[id] {
			continue
		}
		active := p.Digital && processor.DigitalActive(p, v) && v != p.Initial || !p.Digital && processor.AlarmRangeOf(p, v) != 0
		if active && run.Model.ActiveAlarm(id) == nil {
			s.MissingAlarm++
		}
	}
	return s
}

func off(c chatter.Config) chatter.Config { c.Mode = chatter.Off; return c }
