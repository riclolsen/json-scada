package sim

import (
	"fmt"
	"math"
	"time"

	"alarm-analytics/internal/scada"
)

// Spec is an entry of the scenario catalogue.
type Spec struct {
	Name string
	// Group is "trip" (scored on incidents) or "chatter".
	Group string
	// HeldOut scenarios are never used to tune the thresholds.
	HeldOut bool
	About   string
	build   func(b *builder) time.Duration
	view    func() View
	groups  GroupDamage
}

// Poor tells that some stations of the scenario send no event times.
func (s Spec) Poor() bool { return s.view().SourceTimes < 1 }

// GroupDamage makes the groups of a site less useful, as in real databases.
type GroupDamage struct {
	Empty float64 // share of the points without group2
	Wrong float64 // share of the points with the group2 of another point
}

// Build generates the scenario on a site.
func (s Spec) Build(site *Site, seed uint64) *Scenario {
	b := newBuilder(site, seed, s.view())
	if s.groups != (GroupDamage{}) {
		b.site = damageGroups(b, s.groups)
	}
	length := s.build(b)
	return b.finish(s.Name, seed, length)
}

func damageGroups(b *builder, d GroupDamage) *Site {
	c := b.site.Clone()
	for _, id := range c.IDs {
		switch r := b.rng.Float64(); {
		case r < d.Empty:
			c.Points[id].Group2 = ""
		case r < d.Empty+d.Wrong:
			c.Points[id].Group2 = b.site.Points[c.IDs[b.rng.IntN(len(c.IDs))]].Group2
		}
	}
	return c
}

const tripLength = 6 * time.Minute

func oneTrip(kind FaultKind) func(*builder) time.Duration {
	return func(b *builder) time.Duration {
		b.background(tripLength, 1)
		b.trip(kind, b.start.Add(b.between(60*time.Second, 90*time.Second)), nil)
		return tripLength
	}
}

// Catalogue lists every scenario.
func Catalogue() []Spec {
	return []Spec{
		{Name: "trip-feeder", Group: "trip", view: GoodView, build: oneTrip(FaultFeeder), About: "fault on one bay"},
		{Name: "trip-busbar", Group: "trip", view: GoodView, build: oneTrip(FaultBusbar), About: "fault on a busbar"},
		{Name: "trip-transformer", Group: "trip", view: GoodView, build: oneTrip(FaultTransformer), About: "fault on a transformer"},
		{Name: "trip-supply", Group: "trip", view: GoodView, build: oneTrip(FaultSupply), About: "fault that takes the supply from others"},
		{Name: "trip-poor-times", Group: "trip", view: PoorView, build: oneTrip(FaultSupply), About: "a third of the stations without event times, some clocks minutes wrong, lost and repeated changes"},
		{Name: "trip-bad-groups", Group: "trip", view: GoodView, build: oneTrip(FaultSupply), groups: GroupDamage{0.2, 0.05}, About: "a fifth of the points without group2, some with a wrong one"},
		{Name: "trip-flood", Group: "trip", view: GoodView, build: tripInFlood, About: "a trip during 60 unrelated alarms per minute"},
		{Name: "trip-chatter", Group: "trip", view: GoodView, build: tripWithChatter, About: "a trip while points chatter, with nothing suppressed yet"},
		{Name: "trip-two", Group: "trip", view: GoodView, build: twoTrips, About: "two trips within 2 s in different stations"},
		{Name: "trip-sequence", Group: "trip", HeldOut: true, view: GoodView, build: tripSequence, About: "a second fault in the same area 20 to 40 s after the first"},
		{Name: "trip-poor-two", Group: "trip", HeldOut: true, view: PoorView, build: twoTrips, About: "two trips with poor times"},
		{Name: "trip-breaker-fail", Group: "trip", HeldOut: true, view: GoodView, build: breakerFailure, About: "a breaker does not open and backup protection trips the neighbours 0.2 to 0.4 s later"},
		{Name: "reconnection", Group: "trip", HeldOut: true, view: GoodView, build: reconnection, About: "changes found by the interrogation after a link loss"},
		{Name: "quiet", Group: "trip", view: GoodView, build: quiet, About: "only unrelated alarms, 4 per minute"},

		{Name: "chatter-steady", Group: "chatter", view: GoodView, build: chatterSteady, About: "20 points, 0.2 to 50 changes per second"},
		{Name: "chatter-bursts", Group: "chatter", view: GoodView, build: chatterBursts, About: "bursts with pauses around the release time"},
		{Name: "chatter-analog", Group: "chatter", view: GoodView, build: chatterAnalog, About: "analogs that oscillate across a limit"},
		{Name: "chatter-device", Group: "chatter", HeldOut: true, view: GoodView, build: chatterDevice, About: "one device with 100 chattering points"},
		{Name: "chatter-protected", Group: "chatter", view: GoodView, build: chatterProtected, About: "protected points that chatter"},
		{Name: "normal-activity", Group: "chatter", view: GoodView, build: normalActivity, About: "trips with reclosing, ramps, tap changers, pumps: nothing to suppress"},
		{Name: "chatter-and-trip", Group: "chatter", HeldOut: true, view: PoorView, build: chatterAndTrip, About: "points chatter and a trip happens after they are throttled"},
	}
}

// Find returns a scenario of the catalogue.
func Find(name string) (Spec, error) {
	for _, s := range Catalogue() {
		if s.Name == name {
			return s, nil
		}
	}
	return Spec{}, fmt.Errorf("unknown scenario %q", name)
}

// background adds unrelated alarms, perMinute in the whole site. A few are
// breakers switched by an operator.
func (b *builder) background(length time.Duration, perMinute float64) {
	pool := b.quietPoints()
	var breakers []int
	for _, id := range b.site.IDs {
		if b.site.Places[id].Role == RoleBreaker && b.site.Points[id].Initial == 1 {
			breakers = append(breakers, id)
		}
	}
	for t := time.Duration(0); ; {
		t += time.Duration(b.rng.ExpFloat64() / perMinute * float64(time.Minute))
		if t >= length {
			return
		}
		id := pool[b.rng.IntN(len(pool))]
		if b.chance(0.03) { // an operator opens a breaker
			id = breakers[b.rng.IntN(len(breakers))]
		}
		if b.busy[id] {
			continue
		}
		b.busy[id] = true
		at := b.start.Add(t)
		v := b.site.Points[id].Initial
		b.emit(at, id, 1-v, 0)
		if back := t + b.between(20*time.Second, 4*time.Minute); back < length {
			b.emit(b.start.Add(back), id, v, 0)
		}
	}
}

// quietPoints are plain digital points that take no part in a trip.
func (b *builder) quietPoints() []int {
	var out []int
	for _, id := range b.site.IDs {
		p := b.site.Points[id]
		r := b.site.Places[id].Role
		if p.Digital && !p.IsEvent && !p.HasCommand && p.Priority > 0 && !b.busy[id] && (r == RoleTrouble || r == RoleOther) {
			out = append(out, id)
		}
	}
	return out
}

// pick takes n points at random that no other part of the scenario uses.
func (b *builder) pick(pool []int, n int) []int {
	b.rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	var out []int
	for _, id := range pool {
		if len(out) == n {
			break
		}
		if !b.busy[id] {
			b.busy[id] = true
			out = append(out, id)
		}
	}
	return out
}

// toggle makes a digital point change at a mean rate, in changes per second.
// jitter 0 is regular, 1 is as irregular as a Poisson process.
func (b *builder) toggle(id int, rate, jitter float64, from, to time.Time) {
	v := b.site.Points[id].Initial
	period := float64(time.Second) / rate
	t := from
	for {
		step := period * (1 - jitter + jitter*b.rng.ExpFloat64())
		t = t.Add(max(time.Duration(step), 2*time.Millisecond))
		if t.After(to) {
			return
		}
		v = 1 - v
		b.exact(t, id, v, 0)
	}
}

func (b *builder) chatter(kind string, id int, rate, jitter float64, from, to time.Time) {
	b.answer.Chatter = append(b.answer.Chatter, Chatter{Point: id, Kind: kind, From: from, To: to})
	b.toggle(id, rate, jitter, from, to)
}

func breakerFailure(b *builder) time.Duration {
	b.stuck = true
	return oneTrip(FaultFeeder)(b)
}

func quiet(b *builder) time.Duration {
	b.background(tripLength, 4)
	return tripLength
}

func tripInFlood(b *builder) time.Duration {
	b.background(tripLength, 60)
	b.trip(FaultSupply, b.start.Add(b.between(90*time.Second, 120*time.Second)), nil)
	return tripLength
}

func tripWithChatter(b *builder) time.Duration {
	for _, id := range b.pick(b.quietPoints(), 5) {
		b.chatter("steady", id, 0.3+b.rng.Float64(), 0.5, b.start, b.start.Add(tripLength))
	}
	b.trip(FaultSupply, b.start.Add(b.between(90*time.Second, 120*time.Second)), nil)
	return tripLength
}

func twoTrips(b *builder) time.Duration {
	b.background(tripLength, 1)
	t0 := b.start.Add(b.between(60*time.Second, 90*time.Second))
	if b.trip(FaultTransformer, t0, nil) {
		used := map[string]bool{}
		for _, s := range b.answer.Trips[0].Stations {
			used[s] = true
		}
		b.trip(FaultFeeder, t0.Add(b.between(0, 2*time.Second)), used)
	}
	return tripLength
}

func tripSequence(b *builder) time.Duration {
	b.background(tripLength, 1)
	t0 := b.start.Add(b.between(60*time.Second, 90*time.Second))
	b.trip(FaultFeeder, t0, nil)
	b.trip(FaultFeeder, t0.Add(b.between(20*time.Second, 40*time.Second)), nil)
	return tripLength
}

// reconnection: a link is lost, a trip and other changes happen meanwhile,
// and the interrogation finds the final states, without event times.
func reconnection(b *builder) time.Duration {
	t0 := b.start.Add(30 * time.Second)
	b.trip(FaultSupply, t0, nil)
	b.background(90*time.Second, 10)
	back := b.start.Add(2 * time.Minute)
	last := map[int]fieldEvent{}
	conns := map[int]bool{}
	for _, e := range b.events {
		if prev, ok := last[e.point]; !ok || !e.at.Before(prev.at) {
			last[e.point] = e
		}
	}
	b.events = b.events[:0]
	n := 0
	for _, id := range b.site.IDs {
		e, ok := last[id]
		if !ok || e.value == b.site.Points[id].Initial {
			continue
		}
		conns[b.site.Points[id].Connection] = true
		b.events = append(b.events, fieldEvent{at: back.Add(500*time.Millisecond + time.Duration(n)*4*time.Millisecond),
			point: id, value: e.value, label: 1, exact: true, gi: true})
		n++
	}
	for c := range conns {
		b.links = append(b.links, LinkEvent{Time: back, Connection: c})
	}
	b.answer.Trips = []Trip{{ID: 1, Time: back, Kind: "reconnection", Name: "reconnection", Burst: true}}
	return tripLength
}

const chatterLength = 30 * time.Minute

func (b *builder) unprotected() []int { return b.quietPoints() }

func chatterSteady(b *builder) time.Duration {
	ids := b.pick(b.unprotected(), 20)
	for i, id := range ids {
		// 0.2 to 50 changes per second, evenly on a logarithmic scale
		rate := 0.2 * math.Pow(250, float64(i)/float64(len(ids)-1))
		from := b.start.Add(b.between(10*time.Second, 2*time.Minute))
		length := b.between(3*time.Minute, 12*time.Minute)
		if rate > 10 {
			length = 2 * time.Minute
		}
		b.chatter("steady", id, rate, 0.7*b.rng.Float64(), from, from.Add(length))
	}
	b.background(chatterLength, 2)
	return chatterLength
}

func chatterBursts(b *builder) time.Duration {
	const length = 75 * time.Minute
	for _, id := range b.pick(b.unprotected(), 8) {
		t := b.start.Add(b.between(10*time.Second, 60*time.Second))
		for t.Before(b.start.Add(50 * time.Minute)) {
			end := t.Add(b.between(40*time.Second, 3*time.Minute))
			b.chatter("burst", id, 0.5+3*b.rng.Float64(), 0.5, t, end)
			t = end.Add(b.between(5*time.Minute, 14*time.Minute))
		}
	}
	b.background(length, 2)
	return length
}

// analogs returns points with an undervoltage limit, made unprotected.
func (b *builder) analogs(n int) []int {
	b.site = b.site.Clone()
	var pool []int
	for _, id := range b.site.IDs {
		if b.site.Places[id].Role == RoleVoltage {
			pool = append(pool, id)
		}
	}
	ids := b.pick(pool, n)
	for _, id := range ids {
		p := b.site.Points[id]
		p.Priority, p.Input = 2, false
	}
	return ids
}

func chatterAnalog(b *builder) time.Duration {
	for _, id := range b.analogs(5) {
		p := b.site.Points[id]
		from := b.start.Add(b.between(10*time.Second, 90*time.Second))
		to := from.Add(b.between(3*time.Minute, 8*time.Minute))
		b.answer.Chatter = append(b.answer.Chatter, Chatter{Point: id, Kind: "analog", From: from, To: to})
		period := b.between(150*time.Millisecond, 600*time.Millisecond)
		up := true
		for t := from; t.Before(to); t = t.Add(period) {
			off := (0.01 + 0.02*b.rng.Float64()) * p.Initial
			if up {
				off = -off
			}
			up = !up
			b.exact(t, id, *p.Lo[0]+off, 0)
		}
		b.exact(to, id, p.Initial*(0.98+0.04*b.rng.Float64()), 0)
	}
	b.background(chatterLength, 2)
	return chatterLength
}

func chatterDevice(b *builder) time.Duration {
	pool := b.unprotected()
	byStation := map[string][]int{}
	best := ""
	for _, id := range pool {
		g := b.site.Points[id].Group1
		byStation[g] = append(byStation[g], id)
		if len(byStation[g]) >= 100 && best == "" {
			best = g
		}
	}
	ids := pool
	if best != "" {
		ids = byStation[best]
	}
	from := b.start.Add(30 * time.Second)
	for _, id := range b.pick(ids, 100) {
		b.chatter("device", id, 0.5+b.rng.Float64(), 0.6, from.Add(b.between(0, 5*time.Second)), from.Add(b.between(4*time.Minute, 6*time.Minute)))
	}
	return chatterLength
}

func chatterProtected(b *builder) time.Duration {
	var pool []int
	for _, id := range b.site.IDs {
		p := b.site.Points[id]
		if p.Digital && (p.IsEvent || p.HasCommand || p.Priority == 0) {
			pool = append(pool, id)
		}
	}
	for _, id := range b.pick(pool, 8) {
		from := b.start.Add(b.between(10*time.Second, 2*time.Minute))
		b.chatter("protected", id, 0.3+b.rng.Float64(), 0.5, from, from.Add(5*time.Minute))
	}
	b.background(chatterLength, 2)
	return chatterLength
}

func normalActivity(b *builder) time.Duration {
	normal := func(id int) { b.answer.Normal = append(b.answer.Normal, id) }
	b.site = b.site.Clone()
	var flows []int
	for _, id := range b.site.IDs {
		if b.site.Places[id].Role == RoleFlow {
			flows = append(flows, id)
		}
	}
	free := func(p *scada.Point) { p.Priority, p.Input = 2, false }
	end := b.start.Add(chatterLength)
	for i, id := range b.pick(flows, 12) {
		p := b.site.Points[id]
		free(p)
		normal(id)
		v := 100.0
		p.Initial = v
		switch i % 3 {
		case 0: // ramp, one value every 0.4 s
			at := b.start.Add(b.between(time.Minute, 5*time.Minute))
			for k := 0; k < 400; k++ {
				v += 0.2 + 0.1*b.rng.Float64()
				b.exact(at.Add(time.Duration(k)*400*time.Millisecond), id, v, 0)
			}
		case 1: // tap changer: a step every 8 s, up and later down
			at := b.start.Add(b.between(time.Minute, 5*time.Minute))
			for k := 0; k < 40; k++ {
				if k < 20 {
					v++
				} else {
					v--
				}
				b.exact(at.Add(time.Duration(k)*8*time.Second), id, v, 0)
			}
		case 2: // noisy measurement every 2 s
			for t := b.start.Add(time.Second); t.Before(end); t = t.Add(2 * time.Second) {
				b.exact(t, id, 100+b.rng.NormFloat64(), 0)
			}
		}
	}
	for _, id := range b.pick(b.unprotected(), 6) { // pumps
		normal(id)
		b.toggle(id, 2.0/60, 0.1, b.start.Add(b.between(0, time.Minute)), end)
	}
	for i := 0; i < 4; i++ {
		b.trip(FaultFeeder, b.start.Add(time.Duration(i+1)*5*time.Minute), nil)
	}
	b.background(chatterLength, 3)
	return chatterLength
}

func chatterAndTrip(b *builder) time.Duration {
	for _, id := range b.pick(b.unprotected(), 12) {
		from := b.start.Add(b.between(10*time.Second, time.Minute))
		b.chatter("steady", id, 0.3+3*b.rng.Float64(), 0.5, from, from.Add(8*time.Minute))
	}
	b.trip(FaultSupply, b.start.Add(5*time.Minute), nil)
	b.background(chatterLength, 2)
	return chatterLength
}
