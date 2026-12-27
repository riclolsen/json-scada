package pipeline

import (
	"container/heap"
	"time"

	"alarm-analytics/internal/chatter"
	"alarm-analytics/internal/processor"
	"alarm-analytics/internal/scada"
	"alarm-analytics/internal/sim"

	"github.com/riclolsen/json-scada/src/go-common/jsscan"
)

// Timing holds the delays of the real path.
type Timing struct {
	Loader time.Duration // from the processor to PostgreSQL
	Query  time.Duration // period of the detection query
	Driver time.Duration // period of the driver's read of its instance document
}

// DefaultTiming follows section 2 of the plan: the processor writes its SQL
// file every 2 s and the loader looks for files every second.
func DefaultTiming() Timing {
	return Timing{Loader: 3 * time.Second, Query: 10 * time.Second, Driver: 5 * time.Second}
}

// Step is an action with its time.
type Step struct {
	Time time.Time
	chatter.Action
}

// ChatterRun is what happened in a scenario.
type ChatterRun struct {
	Steps    []Step
	Applied  map[int]time.Time // when the driver first throttled each point
	Alarms   []scada.Alarm
	Inserted int // alarms the service raised at a release
	Model    *processor.Model
	Offered  int // samples the drivers received
	Sent     int // samples the drivers wrote
	// Late is the longest time a final value waited in a gate.
	Late time.Duration
	// Hist are the rows written, by arrival.
	Hist []scada.HistRow
}

type timer struct {
	at   time.Time
	kind int
}
type timers []timer

func (t timers) Len() int { return len(t) }
func (t timers) Less(i, j int) bool {
	return t[i].at.Before(t[j].at) || (t[i].at.Equal(t[j].at) && t[i].kind < t[j].kind)
}
func (t timers) Swap(i, j int) { t[i], t[j] = t[j], t[i] }
func (t *timers) Push(x any)   { *t = append(*t, x.(timer)) }
func (t *timers) Pop() any     { o := *t; x := o[len(o)-1]; *t = o[:len(o)-1]; return x }

const (
	tickGate = iota
	tickDriver
	tickService
)

// Chatter runs a scenario with the detector, the controller and the gate.
func Chatter(sc *sim.Scenario, cfg chatter.Config, rule chatter.Rule, tm Timing) *ChatterRun {
	r := &ChatterRun{Applied: map[int]time.Time{}, Model: processor.New(sc.Site.Points)}
	g := &jsscan.Gate[int, scada.Sample]{}
	det := chatter.NewDetector(rule)
	ctl := chatter.NewController(cfg, sc.Site.Points)
	var made []*scada.Alarm
	counts := map[int]jsscan.Count{} // gate statistics written by the driver
	var traffic chatter.Traffic
	loaded := 0 // hist rows the detector has read

	process := func(s scada.Sample, now time.Time) {
		r.Sent++
		s.Time = maxTime(s.Time, now)
		res := r.Model.Process(sc.Site.Points[s.Point], s, now.Add(Processing))
		if res.Alarm != nil {
			made = append(made, res.Alarm)
		}
		if res.Hist != nil {
			r.Hist = append(r.Hist, *res.Hist)
		}
	}
	lastRef := map[int]int{}

	var q timers
	heap.Push(&q, timer{sc.Start.Add(100 * time.Millisecond), tickGate})
	heap.Push(&q, timer{sc.Start.Add(2300 * time.Millisecond), tickDriver})
	heap.Push(&q, timer{sc.Start.Add(7 * time.Second), tickService})
	flush := func(now time.Time) {
		g.Flush(now, func(s scada.Sample) {
			if lastRef[s.Point] == s.Ref {
				r.Late = max(r.Late, now.Sub(s.Time))
			}
			process(s, now)
		})
	}
	run := func(t timer) {
		now := t.at
		switch t.kind {
		case tickGate:
			flush(now)
			t.at = now.Add(100 * time.Millisecond)
		case tickDriver:
			g.Stats(func(id int, _ any, c jsscan.Count) { counts[id] = c })
			entries := map[int]jsscan.Entry{}
			for id, s := range ctl.Open() {
				entries[id] = jsscan.Entry{Interval: s.Interval, Until: s.Until}
				if _, ok := r.Applied[id]; !ok {
					r.Applied[id] = now
				}
			}
			g.Set(now, entries)
			flush(now)
			t.at = now.Add(tm.Driver)
		case tickService:
			until := loaded
			for until < len(r.Hist) && !r.Hist[until].Time.Add(tm.Loader).After(now) {
				until++
			}
			found := det.Add(now, chatter.Aggregate(r.Hist[loaded:until]))
			loaded = until
			for _, a := range ctl.Tick(now, found, traffic.Changes(counts)) {
				r.Steps = append(r.Steps, Step{now, a})
				if a.Observed {
					continue
				}
				p := sc.Site.Points[a.Point]
				switch a.Kind {
				case chatter.ActionShelve:
					r.Model.SetAlarmDisabled(a.Point, true)
				case chatter.ActionRelease:
					if a.From == chatter.Shelved {
						r.Model.SetAlarmDisabled(a.Point, false)
						if p.Digital && processor.DigitalActive(p, r.Model.Value(a.Point)) && r.Model.ActiveAlarm(a.Point) == nil {
							made = append(made, r.Model.InsertAlarm(p, now, lastRef[a.Point]))
							r.Inserted++
						}
					}
				}
			}
			t.at = now.Add(tm.Query)
		}
		heap.Push(&q, t)
	}
	for _, s := range sc.Samples {
		for !q[0].at.After(s.Time) {
			run(heap.Pop(&q).(timer))
		}
		r.Offered++
		lastRef[s.Point] = s.Ref
		if g.Offer(s.Time, s.Point, s.Value, s) {
			process(s, s.Time)
		}
	}
	// long enough for every suppression to end
	end := sc.End.Add(cfg.Quiet + time.Minute)
	for !q[0].at.After(end) {
		run(heap.Pop(&q).(timer))
	}
	for _, a := range made {
		r.Alarms = append(r.Alarms, *a)
	}
	return r
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
