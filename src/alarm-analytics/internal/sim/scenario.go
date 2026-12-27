package sim

import (
	"math/rand/v2"
	"sort"
	"time"

	"alarm-analytics/internal/scada"
)

// Scenario is what the drivers receive, and the answers.
type Scenario struct {
	Name    string
	Seed    uint64
	Site    *Site
	Start   time.Time
	End     time.Time
	Samples []scada.Sample // by arrival; Ref is the index
	Links   []LinkEvent
	Answer  Answer
}

// LinkEvent is a connection that returned online.
type LinkEvent struct {
	Time       time.Time
	Connection int
}

// Answer is the truth of a scenario. Only the scoring reads it.
type Answer struct {
	// Labels holds, for every sample, the trip that caused it; 0 for none.
	Labels  []int
	Trips   []Trip
	Chatter []Chatter
	// Normal points move a lot for a good reason: they must stay untouched.
	Normal []int
}

// Trip is a fault and its consequences.
type Trip struct {
	ID       int
	Time     time.Time
	Equip    int
	Name     string
	Kind     string
	Causes   []int // points that name the true cause: its protection and its breakers
	Stations []string
	Reclosed bool
	Burst    bool // changes found after a reconnection: no root cause to claim
}

// Chatter is a point that oscillates.
type Chatter struct {
	Point    int
	Kind     string
	From, To time.Time
}

// View is how the field looks from the drivers.
type View struct {
	// SourceTimes is the share of stations that send their event times.
	SourceTimes float64
	// ClockError is the largest error of a synchronized clock.
	ClockError time.Duration
	// WrongClocks is the share of the stations with times whose clock is
	// wrong by minutes, while they declare it valid.
	WrongClocks float64
	EventDelay  time.Duration // longest delay of a digital change
	Poll        time.Duration // longest polling period of analogs
	Lost        float64       // share of digital changes lost, never the last one of a point
	Repeated    float64       // share of digital changes received twice
}

// GoodView is a site with synchronized clocks.
func GoodView() View {
	return View{SourceTimes: 1, ClockError: 3 * time.Millisecond, EventDelay: 600 * time.Millisecond,
		Poll: 4 * time.Second, Lost: 0.002, Repeated: 0.005}
}

// PoorView is a site where a third of the stations send no times and some
// clocks are wrong.
func PoorView() View {
	v := GoodView()
	v.SourceTimes, v.WrongClocks, v.EventDelay, v.Lost, v.Repeated = 0.67, 0.1, 2*time.Second, 0.01, 0.02
	return v
}

// fieldEvent is a change in the plant, before the drivers see it.
type fieldEvent struct {
	at      time.Time
	point   int
	value   float64
	label   int
	exact   bool // arrives at this time, without the view's delays
	invalid bool
	gi      bool
}

type stationView struct {
	times bool
	clock time.Duration
	poll  time.Duration
	phase time.Duration
	last  time.Time
}

// builder collects field events and turns them into samples.
type builder struct {
	rng    *rand.Rand
	site   *Site
	view   View
	start  time.Time
	events []fieldEvent
	answer Answer
	links  []LinkEvent
	stuck  bool         // a breaker of the next trip does not open
	busy   map[int]bool // points already used by the scenario
}

// scenarioStart is the fixed time of every scenario, to make runs repeatable.
var scenarioStart = time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

func newBuilder(site *Site, seed uint64, v View) *builder {
	return &builder{rng: rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15)), site: site, view: v,
		start: scenarioStart, busy: map[int]bool{}}
}

func (b *builder) emit(at time.Time, point int, value float64, label int) {
	b.events = append(b.events, fieldEvent{at: at, point: point, value: value, label: label})
}

func (b *builder) exact(at time.Time, point int, value float64, label int) {
	b.events = append(b.events, fieldEvent{at: at, point: point, value: value, label: label, exact: true})
}

// between returns a random duration in [lo, hi).
func (b *builder) between(lo, hi time.Duration) time.Duration {
	if hi <= lo {
		return lo
	}
	return lo + time.Duration(b.rng.Int64N(int64(hi-lo)))
}

func (b *builder) chance(p float64) bool { return b.rng.Float64() < p }

func (b *builder) finish(name string, seed uint64, length time.Duration) *Scenario {
	sc := &Scenario{Name: name, Seed: seed, Site: b.site, Start: b.start, End: b.start.Add(length), Links: b.links}
	sort.SliceStable(b.events, func(i, j int) bool { return b.events[i].at.Before(b.events[j].at) })
	lastOf := map[int]int{}
	for i, e := range b.events {
		lastOf[e.point] = i
	}
	views := map[string]*stationView{}
	viewOf := func(st string) *stationView {
		sv := views[st]
		if sv == nil {
			sv = &stationView{times: b.chance(b.view.SourceTimes),
				poll: b.between(b.view.Poll/2, b.view.Poll)}
			sv.phase = b.between(0, sv.poll)
			sv.clock = b.between(-b.view.ClockError, b.view.ClockError+1)
			if b.chance(b.view.WrongClocks) {
				sv.clock = b.between(2*time.Minute, 10*time.Minute)
				if b.chance(0.5) {
					sv.clock = -sv.clock
				}
			}
			views[st] = sv
		}
		return sv
	}
	// one view per station whatever the events are, in a fixed order
	stations := map[string]bool{}
	for _, id := range b.site.IDs {
		if g := b.stationOf(id); !stations[g] {
			stations[g] = true
			viewOf(g)
		}
	}

	type out struct {
		s     scada.Sample
		label int
	}
	var samples []out
	for i, e := range b.events {
		p := b.site.Points[e.point]
		sv := viewOf(b.stationOf(e.point))
		s := scada.Sample{Point: e.point, Value: e.value, Invalid: e.invalid, GI: e.gi, Time: e.at}
		switch {
		case e.exact:
			if p.Digital && sv.times && !e.gi {
				s.Source, s.SourceOK = e.at.Add(sv.clock).Truncate(time.Millisecond), true
			}
		case p.Digital:
			if lastOf[e.point] != i && b.chance(b.view.Lost) {
				continue
			}
			if sv.times {
				s.Source, s.SourceOK = e.at.Add(sv.clock).Truncate(time.Millisecond), true
			}
			// one link per station: changes arrive in the order they happened
			s.Time = e.at.Add(b.between(b.view.EventDelay/10, b.view.EventDelay))
			if s.Time.Before(sv.last) {
				s.Time = sv.last.Add(time.Millisecond)
			}
			sv.last = s.Time
		default:
			since := e.at.Sub(b.start) - sv.phase
			n := since / sv.poll
			if since > 0 {
				n++
			}
			s.Time = b.start.Add(sv.phase + n*sv.poll + b.between(0, 200*time.Millisecond))
		}
		s.Time = s.Time.Truncate(time.Millisecond)
		samples = append(samples, out{s, e.label})
		if p.Digital && !e.exact && b.chance(b.view.Repeated) {
			s.Time = s.Time.Add(50 * time.Millisecond)
			samples = append(samples, out{s, e.label})
		}
	}
	sort.SliceStable(samples, func(i, j int) bool { return samples[i].s.Time.Before(samples[j].s.Time) })
	sc.Answer = b.answer
	sc.Answer.Labels = make([]int, len(samples))
	sc.Samples = make([]scada.Sample, len(samples))
	for i, o := range samples {
		o.s.Ref = i
		sc.Samples[i] = o.s
		sc.Answer.Labels[i] = o.label
	}
	return sc
}

// stationOf is where the point really is, whatever its groups say.
func (b *builder) stationOf(id int) string {
	pl := b.site.Places[id]
	if pl.Equip >= 0 {
		if st := b.site.Net.Equipment[pl.Equip].Station; st != "" && b.site.Net.Equipment[pl.Equip].Kind != "line" {
			return st
		}
	}
	return b.site.Points[id].Group1
}
