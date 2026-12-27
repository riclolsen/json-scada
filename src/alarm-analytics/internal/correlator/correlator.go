// Package correlator groups the alarms that follow from one event into an
// incident and proposes its cause. It is pure logic: the input is a list of
// alarms and a clock.
package correlator

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"time"

	"alarm-analytics/internal/scada"
	"alarm-analytics/internal/topology"
)

// Config holds the thresholds of section 7 of the plan.
type Config struct {
	Tau time.Duration // decay of a link with the time between two alarms
	// Effect replaces Tau for the later effects of an open incident in which
	// protection operated or a breaker changed: loss of voltage, auxiliary
	// supply or communication. They follow after seconds to a minute.
	Effect time.Duration
	// Instant replaces Tau for the links that only join simultaneous alarms.
	Instant time.Duration
	// Before is how long before the first protection operation or breaker
	// change an alarm can belong to its incident.
	Before  time.Duration
	MinLink float64 // two alarms are joined from this strength
	OpenAt  int     // points in alarm that make an incident
	// OpenPlain is the same without a protection operation or breaker change.
	OpenPlain int
	// Core is how many points must change together with an operation, from
	// Before earlier to CoreTime later. Polled analogs arrive some seconds
	// late, without an event time.
	Core     int
	CoreTime time.Duration
	// Signs is how many of these must be signs of a fault. With fewer, twice
	// Core points must change together: an operator also opens breakers.
	Signs int
	// Chatter is the number of alarms from which a point no longer holds an
	// incident together.
	Chatter int
	Quiet   time.Duration // closed to new alarms after this time without one
	MaxAge  time.Duration // closed after this time in any case
	// Noise is how many unrelated alarms are accepted in the time that joins
	// two alarms: in a station with many alarms the times get shorter and an
	// incident needs more points. 0 turns this off.
	Noise float64
	Late  time.Duration // late alarms still join by source time
	// Flood is the share of the points that may be unrelated alarms from which
	// an incident warns of it. FloodRate does the same for the alarms of the
	// whole site before the event, per minute.
	Flood     float64
	FloodRate float64
	// Burst is how long after a reconnection the alarms without a trusted
	// source time are taken as changes found late.
	Burst time.Duration
}

// Default is the configuration for electrical sites.
func Default() Config {
	return Config{
		Tau: 5 * time.Second, Effect: 45 * time.Second, Instant: time.Second, Before: 2 * time.Second,
		MinLink: 0.25, OpenAt: 5, OpenPlain: 15, Core: 3, Signs: 2, CoreTime: 4 * time.Second, Chatter: 5, Noise: 1,
		Quiet: 30 * time.Second, MaxAge: 2 * time.Minute, Late: 15 * time.Minute, Burst: time.Minute, Flood: 0.08, FloodRate: 20,
	}
}

// Cause is a proposed root cause.
type Cause struct {
	Point      int
	Confidence string // high, medium or low
	Score      float64
	Above      int // members it feeds or contains
	Reasons    []Reason
}

// Reason is why a cause is proposed. The codes are part of the contract of
// alarmIncidents: the viewer translates them.
type Reason struct {
	Code string // a kind of KindOf, or first, after, above
	N    int    // first, after: ms to the next or from the first; above: members
	Of   int    // above: other members
}

func (r Reason) String() string {
	switch r.Code {
	case "first":
		if r.N > 0 {
			return fmt.Sprintf("first by %d ms", r.N)
		}
	case "after":
		return fmt.Sprintf("%d ms after the first", r.N)
	case "above":
		return fmt.Sprintf("above %d of %d", r.N, r.Of)
	}
	return r.Code
}

// Incident is a group of alarms with a common origin.
type Incident struct {
	ID        int
	Alarms    []int // alarm IDs
	Points    []int
	Counts    []int     // alarms of each point
	Begin     time.Time // earliest event time
	Last      time.Time // arrival of the last alarm
	Opened    time.Time
	Burst     bool // changes found after a reconnection
	Connected int  // connection of a burst
	Closed    bool // takes no new alarm, except late ones; set by Changes
	// Flood tells that the stations had so many alarms before the event that
	// some of these may be unrelated.
	Flood  bool
	Causes []Cause
}

type member struct {
	point  *scada.Point
	alarms []int
	first  time.Time // event time of the first alarm
	last   time.Time
	exact  bool        // first is a trusted source time
	acts   []time.Time // of a protection operation or breaker change
	sign   bool        // some alarm is a sign of a fault
}

type group struct {
	id      int
	members map[int]*member
	order   []int // points, by arrival
	begin   time.Time
	created time.Time
	joined  time.Time       // arrival of the last alarm
	opened  time.Time       // zero while a candidate
	acts    []time.Time     // event times of protection operations and breaker changes
	tripped map[string]bool // stations of the acts
	burst   int             // connection + 1, 0 for a normal incident
	alarms  int
	dirty   bool // changed since the last Changes
	shut    bool // told as closed
}

// link is the last time a connection was lost.
type link struct{ down, up time.Time }

// Correlator is not safe for concurrent use.
type Correlator struct {
	cfg    Config
	topo   topology.Topology
	points map[int]*scada.Point
	groups []*group
	done   []*group
	nextID int
	links  map[int]link
	seen   map[int]time.Time // arrival of the known alarms
	merged [][2]int
	noise  noise
}

// New creates a correlator. points must hold every point of the alarms.
func New(cfg Config, topo topology.Topology, points map[int]*scada.Point) *Correlator {
	return &Correlator{cfg: cfg, topo: topo, points: points, nextID: 1,
		links: map[int]link{}, seen: map[int]time.Time{}}
}

// Reconnected tells that a connection returned online.
func (c *Correlator) Reconnected(conn int, at time.Time) { c.Link(conn, at, at) }

// Link tells when a connection was lost, and when it returned: zero while it
// is still down. Its state is published some seconds late, so the values of
// the interrogation can come before it.
func (c *Correlator) Link(conn int, down, up time.Time) { c.links[conn] = link{down, up} }

// changedOffline tells whether an alarm without a source time is a change that
// happened while its connection was down.
func (c *Correlator) changedOffline(conn int, at time.Time) bool {
	l, ok := c.links[conn]
	return ok && !at.Before(l.down) && (l.up.IsZero() || at.Sub(l.up) <= c.cfg.Burst)
}

// SetTopology changes the links used for the next alarms.
func (c *Correlator) SetTopology(t topology.Topology) { c.topo = t }

// Add processes new alarms, in arrival order. Known alarms are skipped.
func (c *Correlator) Add(alarms []scada.Alarm) {
	for i := range alarms {
		a := &alarms[i]
		if _, ok := c.seen[a.ID]; ok {
			continue
		}
		c.seen[a.ID] = a.Time
		if p := c.points[a.Point]; p != nil {
			c.add(a, p)
		}
	}
}

func (c *Correlator) add(a *scada.Alarm, p *scada.Point) {
	c.expire(a.Time)
	at, exact := c.eventTime(a)
	defer c.noise.add(p, a.Time)
	if !exact && c.changedOffline(p.Connection, a.Time) {
		c.addBurst(a, p, at)
		return
	}
	var join []*group
	var best *group
	strongest := 0.0
	for _, g := range c.groups {
		if g.burst != 0 {
			continue
		}
		if c.closed(g, a.Time) && !(exact && a.Time.Sub(at) > 5*time.Second && !at.After(g.joined)) {
			continue
		}
		if s := c.strength(g, p, at, exact); s >= c.cfg.MinLink {
			join = append(join, g)
			if s > strongest {
				strongest, best = s, g
			}
		}
	}
	var g *group
	if len(join) == 0 {
		g = c.newGroup(a.Time)
	} else {
		// Two groups with their own operations are two events. A later effect,
		// such as a loss of voltage near both, does not make them one: only
		// another operation or breaker change does.
		act := isAct(p)
		g = best
		for _, o := range join {
			if o != best && (act || len(o.acts) == 0 || len(best.acts) == 0) {
				if o.id < g.id { // the oldest keeps its number
					g, o = o, g
				}
				c.merge(g, o)
			}
		}
	}
	c.put(g, a, p, at, exact)
}

// isAct tells the protection operations and breaker changes.
func isAct(p *scada.Point) bool {
	k := kindOf(p)
	return k == kindBreaker || (k == kindOperated && p.IsEvent)
}

// isSign tells whether an alarm is a sign of a fault: a protection started or
// operated, a breaker opened, or a measurement left its limits. A protection
// that resets and a breaker that closes are not.
func isSign(p *scada.Point, value float64) bool {
	switch kindOf(p) {
	case kindLimit:
		return true
	case kindStarted, kindOperated:
		return value != 0
	case kindBreaker:
		return value == 0
	}
	return false
}

func (c *Correlator) newGroup(now time.Time) *group {
	g := &group{id: c.nextID, members: map[int]*member{}, tripped: map[string]bool{}, created: now, joined: now}
	c.nextID++
	c.groups = append(c.groups, g)
	return g
}

func (c *Correlator) addBurst(a *scada.Alarm, p *scada.Point, at time.Time) {
	for _, g := range c.groups {
		if g.burst == p.Connection+1 && a.Time.Sub(g.created) <= c.cfg.Burst {
			c.put(g, a, p, at, false)
			return
		}
	}
	g := c.newGroup(a.Time)
	g.burst = p.Connection + 1
	c.put(g, a, p, at, false)
}

func (c *Correlator) put(g *group, a *scada.Alarm, p *scada.Point, at time.Time, exact bool) {
	m := g.members[p.ID]
	if m == nil {
		m = &member{point: p, first: at, last: at, exact: exact}
		g.members[p.ID] = m
		g.order = append(g.order, p.ID)
	}
	if at.Before(m.first) {
		m.first, m.exact = at, exact
	}
	if at.After(m.last) {
		m.last = at
	}
	m.alarms = append(m.alarms, a.ID)
	m.sign = m.sign || isSign(p, a.Value)
	if isAct(p) {
		g.acts = append(g.acts, at)
		g.tripped[p.Group1] = true
		m.acts = append(m.acts, at)
	}
	g.alarms++
	g.dirty = true
	if g.begin.IsZero() || at.Before(g.begin) {
		g.begin = at
	}
	if a.Time.After(g.joined) && len(m.alarms) <= c.cfg.Chatter {
		g.joined = a.Time
	}
	c.open(g, a.Time)
}

// open turns a candidate into an incident when it has enough points.
func (c *Correlator) open(g *group, now time.Time) {
	if !g.opened.IsZero() {
		return
	}
	need := c.cfg.OpenPlain
	if len(g.acts) > 0 || g.burst != 0 {
		need = c.cfg.OpenAt
	}
	if g.burst == 0 {
		need += c.expected(g, now)
	}
	if len(g.members) >= need && len(c.relevant(g)) >= need && (c.dense(g) || len(g.members) >= need+c.cfg.OpenPlain-c.cfg.OpenAt) {
		g.opened = now
	}
}

// dense tells whether enough points changed together with an operation. A trip
// changes several at once; a breaker opened by an operator does not, and the
// alarms of the next minute only look like its effects.
func (c *Correlator) dense(g *group) bool {
	if len(g.acts) == 0 || g.burst != 0 {
		return true
	}
	for _, t := range g.acts {
		n, signs := 0, 0
		for _, m := range g.members {
			if len(m.alarms) <= c.cfg.Chatter && !m.first.Before(t.Add(-c.cfg.Before)) && !m.first.After(t.Add(c.cfg.CoreTime)) {
				n++
				if m.sign {
					signs++
				}
			}
		}
		if n >= 2*c.cfg.Core || (n >= c.cfg.Core && signs >= c.cfg.Signs) {
			return true
		}
	}
	return false
}

// steady leaves out the points that repeat too often to be an effect of the
// event. A breaker or a protection stays: reclosing repeats them.
func (c *Correlator) steady(g *group, ids []int) []int {
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if m := g.members[id]; g.burst != 0 || len(m.alarms) <= c.cfg.Chatter || isAct(m.point) {
			out = append(out, id)
		}
	}
	return out
}

// relevant lists the points that belong to the incident: an effect does not
// come before its cause.
func (c *Correlator) relevant(g *group) []int {
	if len(g.acts) == 0 || g.burst != 0 {
		return g.order
	}
	first := g.acts[0]
	for _, t := range g.acts[1:] {
		if t.Before(first) {
			first = t
		}
	}
	first = first.Add(-c.cfg.Before)
	out := make([]int, 0, len(g.order))
	for _, id := range g.order {
		if !g.members[id].last.Before(first) {
			out = append(out, id)
		}
	}
	return out
}

func (c *Correlator) merge(into, from *group) {
	for _, id := range from.order {
		m := from.members[id]
		if t := into.members[id]; t != nil {
			t.alarms = append(t.alarms, m.alarms...)
			t.acts = append(t.acts, m.acts...)
			t.sign = t.sign || m.sign
			if m.first.Before(t.first) {
				t.first, t.exact = m.first, m.exact
			}
			if m.last.After(t.last) {
				t.last = m.last
			}
			continue
		}
		into.members[id] = m
		into.order = append(into.order, id)
	}
	into.alarms += from.alarms
	into.dirty = true
	c.merged = append(c.merged, [2]int{from.id, into.id})
	into.acts = append(into.acts, from.acts...)
	maps.Copy(into.tripped, from.tripped)
	if from.begin.Before(into.begin) {
		into.begin = from.begin
	}
	if from.joined.After(into.joined) {
		into.joined = from.joined
	}
	if into.opened.IsZero() {
		into.opened = from.opened
	}
	for i, g := range c.groups {
		if g == from {
			c.groups = append(c.groups[:i], c.groups[i+1:]...)
			break
		}
	}
}

func (c *Correlator) closed(g *group, now time.Time) bool {
	return now.Sub(g.joined) > c.cfg.Quiet || now.Sub(g.created) > c.cfg.MaxAge
}

// expire forgets the groups that no late alarm can join any more.
func (c *Correlator) expire(now time.Time) {
	keep := c.groups[:0]
	for _, g := range c.groups {
		if now.Sub(g.joined) > c.cfg.Late {
			c.done = append(c.done, g)
		} else {
			keep = append(keep, g)
		}
	}
	c.groups = keep
}

// strength is the strongest link of an alarm to the members of a group.
func (c *Correlator) strength(g *group, p *scada.Point, at time.Time, exact bool) float64 {
	k := kindOf(p)
	effect := len(g.acts) > 0 && (k == kindLimit || k == kindOther)
	// an effect of the event is counted from what caused it, not from the
	// last alarm that happened to be there
	sinceAct := time.Duration(math.MaxInt64)
	if effect {
		for _, t := range g.acts {
			if d := at.Sub(t); d >= 0 && d < sinceAct {
				sinceAct = d
			}
		}
	}
	short, long := c.window(c.cfg.Tau, p.Group1, g.begin), c.window(c.cfg.Effect, p.Group1, g.begin)
	best := 0.0
	for _, m := range g.members {
		if m.point.ID != p.ID && len(m.alarms) > c.cfg.Chatter {
			continue
		}
		var dt time.Duration
		switch {
		case at.Before(m.first):
			dt = m.first.Sub(at)
		case at.After(m.last):
			dt = at.Sub(m.last)
		}
		l := topology.Link{Weight: 1}
		if m.point.ID != p.ID {
			l = c.topo.Between(p, m.point)
		}
		if l.Weight <= best {
			continue
		}
		if l.Kind == "feeds" && !c.lostSupply(p, m.point) {
			l.Instant = true
		}
		// A relay that started for a trip of its own station does not relate
		// that trip to another station.
		if l.Instant && (late(p, exact) || late(m.point, m.exact) || kindOf(m.point) == kindStarted && g.tripped[m.point.Group1]) {
			continue
		}
		tau := short
		switch {
		case l.Instant:
			tau = c.cfg.Instant
		case effect && sinceAct != math.MaxInt64:
			tau = long
			if l.Wide {
				dt = sinceAct
			}
		}
		if s := l.Weight * math.Exp(-float64(dt)/float64(tau)); s > best {
			best = s
		}
	}
	return best
}

// late tells the polled measurements: they arrive seconds after the event, so
// they do not show that two alarms are simultaneous.
func late(p *scada.Point, exact bool) bool { return !exact && !p.Digital }

// lostSupply tells whether the alarm of the fed equipment can be an effect of
// the other one. A relay that only started did not switch anything off, and a
// protection does not operate because its supply went away.
func (c *Correlator) lostSupply(a, b *scada.Point) bool {
	if c.topo.Above(b, a) {
		a, b = b, a
	}
	return kindOf(a) != kindStarted && !isAct(b)
}

// eventTime is the best known time of the event, and whether it is a trusted
// source time.
func (c *Correlator) eventTime(a *scada.Alarm) (time.Time, bool) {
	if a.Source.IsZero() || !a.SourceOK {
		return a.Time, false
	}
	d := a.Time.Sub(a.Source)
	if d < -2*time.Second || d > c.cfg.Late {
		return a.Time, false
	}
	return a.Source, true
}

// Incidents returns every incident so far, with its causes.
func (c *Correlator) Incidents() []Incident {
	var out []Incident
	for _, gs := range [][]*group{c.done, c.groups} {
		for _, g := range gs {
			if !g.opened.IsZero() {
				out = append(out, c.incident(g))
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (c *Correlator) incident(g *group) Incident {
	in := Incident{ID: g.id, Points: c.steady(g, c.relevant(g)), Begin: g.begin, Last: g.joined, Opened: g.opened}
	for _, id := range in.Points {
		in.Alarms = append(in.Alarms, g.members[id].alarms...)
		in.Counts = append(in.Counts, len(g.members[id].alarms))
	}
	if g.burst != 0 {
		in.Burst, in.Connected = true, g.burst-1
	} else {
		in.Causes = c.causes(g)
		in.Flood = c.usual(g, g.joined, c.noise.mean) > c.cfg.Flood*float64(len(in.Points)) ||
			60*c.noise.mean(site, g.begin) >= c.cfg.FloodRate
	}
	return in
}

// Changes returns the incidents that changed since the last call, and the
// merges since then, as pairs of IDs: the second one took the alarms of the
// first one, which can be unknown to the caller.
func (c *Correlator) Changes(now time.Time) ([]Incident, [][2]int) {
	var out []Incident
	for _, g := range c.groups {
		if g.opened.IsZero() {
			continue
		}
		if shut := c.closed(g, now); g.dirty || shut != g.shut {
			g.dirty, g.shut = false, shut
			in := c.incident(g)
			in.Closed = shut
			out = append(out, in)
		}
	}
	merged := c.merged
	c.merged = nil
	return out, merged
}

// Prune forgets what no later alarm needs. Alarms that arrived before the
// given time must not be added again.
func (c *Correlator) Prune(now, before time.Time) {
	c.expire(now)
	c.done = nil
	for id, t := range c.seen {
		if t.Before(before) {
			delete(c.seen, id)
		}
	}
}

// Groups is the number of groups in memory, candidates included.
func (c *Correlator) Groups() int { return len(c.groups) }

// Live returns the IDs of the groups in memory.
func (c *Correlator) Live() map[int]bool {
	out := make(map[int]bool, len(c.groups))
	for _, g := range c.groups {
		out[g.id] = true
	}
	return out
}

// Holds returns the alarms of the groups in memory.
func (c *Correlator) Holds() map[int]bool {
	out := map[int]bool{}
	for _, g := range c.groups {
		for _, m := range g.members {
			for _, a := range m.alarms {
				out[a] = true
			}
		}
	}
	return out
}

// Remove takes an alarm out of its incident, as an operator asked. It never
// joins another one.
func (c *Correlator) Remove(alarm int) {
	for _, g := range c.groups {
		for i, id := range g.order {
			m := g.members[id]
			k := slices.Index(m.alarms, alarm)
			if k < 0 {
				continue
			}
			m.alarms = slices.Delete(m.alarms, k, k+1)
			g.alarms--
			g.dirty = true
			if len(m.alarms) == 0 {
				delete(g.members, id)
				g.order = slices.Delete(g.order, i, i+1)
				g.acts = nil
				clear(g.tripped)
				for _, id := range g.order {
					if m := g.members[id]; len(m.acts) > 0 {
						g.acts = append(g.acts, m.acts...)
						g.tripped[m.point.Group1] = true
					}
				}
			}
			return
		}
	}
}
