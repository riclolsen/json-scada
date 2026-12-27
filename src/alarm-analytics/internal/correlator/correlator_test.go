package correlator

import (
	"testing"
	"time"

	"alarm-analytics/internal/scada"
	"alarm-analytics/internal/topology"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// station has one bay with a protection, a breaker and equipment alarms.
func station(first int, name string, into map[int]*scada.Point) {
	add := func(n int, on string, event bool) {
		into[first+n] = &scada.Point{ID: first + n, Tag: name, Group1: name, Group2: "BAY1", Digital: true, StateOn: on, IsEvent: event, AlarmState: 1, Priority: 1}
	}
	add(0, "OPERATED", true)
	add(1, "CLOSED", false)
	into[first+1].HasCommand = true
	for i := 2; i < 30; i++ {
		add(i, "FAILURE", false)
	}
}

func setup(t *testing.T) (*Correlator, func(point int, ms int) scada.Alarm) {
	t.Helper()
	points := map[int]*scada.Point{}
	station(100, "A", points)
	station(200, "B", points)
	id := 0
	return New(Default(), topology.Groups{W: topology.GroupWeights{Station: 0.4, Bay: 0.8, Device: 0.9}}, points), func(point, ms int) scada.Alarm {
		id++
		at := t0.Add(time.Duration(ms) * time.Millisecond)
		return scada.Alarm{ID: id, Point: point, Time: at.Add(300 * time.Millisecond), Source: at, SourceOK: true, Value: 1, Active: true}
	}
}

func TestTripMakesOneIncident(t *testing.T) {
	c, a := setup(t)
	var alarms []scada.Alarm
	alarms = append(alarms, a(100, 0), a(101, 60))
	for i := 2; i < 12; i++ {
		alarms = append(alarms, a(100+i, 500+i*300))
	}
	c.Add(alarms)
	c.Add(alarms) // read again: no effect
	in := c.Incidents()
	if len(in) != 1 || len(in[0].Alarms) != 12 {
		t.Fatalf("%+v", in)
	}
	if len(in[0].Causes) == 0 || in[0].Causes[0].Point != 100 {
		t.Fatalf("causes %+v, want the protection", in[0].Causes)
	}
}

func TestStationsStayApart(t *testing.T) {
	c, a := setup(t)
	for i := range 10 {
		c.Add([]scada.Alarm{a(100+i, i*100), a(200+i, i*100+20)})
	}
	if in := c.Incidents(); len(in) != 2 || len(in[0].Points) != 10 || len(in[1].Points) != 10 {
		t.Fatalf("%+v", in)
	}
}

func TestOperatorOpensABreaker(t *testing.T) {
	c, a := setup(t)
	c.Add([]scada.Alarm{a(101, 0)})
	for i := range 6 { // unrelated alarms, one every 6 s
		c.Add([]scada.Alarm{a(102+i, 6000*(i+1))})
	}
	if in := c.Incidents(); len(in) != 0 {
		t.Fatalf("an incident from unrelated alarms: %+v", in)
	}
}

// An operator opens a breaker while a few unrelated alarms come at once.
func TestOperationNeedsSignsOfAFault(t *testing.T) {
	c, a := setup(t)
	open := a(101, 0)
	open.Value = 0
	c.Add([]scada.Alarm{open, a(102, 600), a(103, 2400), a(104, 3500), a(105, 9000), a(106, 12000)})
	if in := c.Incidents(); len(in) != 0 {
		t.Fatalf("an incident from one breaker and unrelated alarms: %+v", in)
	}
	c, a = setup(t)
	first := a(100, 0)
	open = a(101, 60)
	open.Value = 0
	c.Add([]scada.Alarm{first, open, a(102, 600), a(105, 9000), a(106, 12000)})
	if in := c.Incidents(); len(in) != 1 {
		t.Fatalf("a small trip is missed: %+v", in)
	}
}

// neighbours joins two stations by a line, for simultaneous alarms only.
type neighbours struct{ topology.Groups }

func (n neighbours) Between(x, y *scada.Point) topology.Link {
	if x.Group1 != y.Group1 {
		return topology.Link{Weight: 0.5, Kind: "feeds", Instant: true}
	}
	return n.Groups.Between(x, y)
}

// Two trips in neighbour stations. After the first one a relay of the line to
// the other station starts, and a polled voltage arrives during the second.
func TestNeighbourTripsStayApart(t *testing.T) {
	points := map[int]*scada.Point{}
	station(100, "A", points)
	station(200, "B", points)
	points[102].StateOn, points[102].IsEvent = "STARTED", true
	points[103].Digital = false
	c := New(Default(), neighbours{topology.Groups{W: topology.DefaultWeights().Groups}}, points)
	id := 0
	a := func(p, ms int, v float64) scada.Alarm {
		id++
		at := t0.Add(time.Duration(ms) * time.Millisecond)
		return scada.Alarm{ID: id, Point: p, Time: at, Source: at, SourceOK: points[p].Digital, Value: v}
	}
	c.Add([]scada.Alarm{a(100, 0, 1), a(101, 40, 0), a(104, 60, 1), a(105, 70, 1), a(102, 400, 1)})
	c.Add([]scada.Alarm{a(103, 790, 0), a(200, 800, 1), a(201, 860, 0), a(202, 900, 1), a(203, 910, 1), a(204, 920, 1)})
	in := c.Incidents()
	if len(in) != 2 || len(in[0].Points) != 6 || len(in[1].Points) != 5 {
		t.Fatalf("%+v", in)
	}
}

func TestLateAlarmJoinsByEventTime(t *testing.T) {
	c, a := setup(t)
	for i := range 8 {
		c.Add([]scada.Alarm{a(100+i, i*100)})
	}
	late := a(110, 900)
	late.Time = t0.Add(3 * time.Minute)
	c.Add([]scada.Alarm{late})
	if in := c.Incidents(); len(in) != 1 || len(in[0].Points) != 9 {
		t.Fatalf("%+v", in)
	}
}

func TestReconnectionClaimsNoCause(t *testing.T) {
	c, a := setup(t)
	c.Reconnected(0, t0)
	for i := range 10 {
		x := a(100+i, 1000+i)
		x.Source, x.SourceOK = time.Time{}, false
		c.Add([]scada.Alarm{x})
	}
	in := c.Incidents()
	if len(in) != 1 || !in[0].Burst || len(in[0].Causes) != 0 {
		t.Fatalf("%+v", in)
	}
}

func TestRepeatingPointLeavesTheIncident(t *testing.T) {
	c, a := setup(t)
	for i := range 8 {
		c.Add([]scada.Alarm{a(100+i, i*100)})
	}
	for i := range 20 {
		c.Add([]scada.Alarm{a(115, 1000+i*500)})
	}
	in := c.Incidents()
	if len(in) != 1 || len(in[0].Points) != 8 {
		t.Fatalf("%+v", in)
	}
}

func trip(a func(int, int) scada.Alarm, first, points int) []scada.Alarm {
	var out []scada.Alarm
	for i := range points {
		out = append(out, a(first+i, i*100))
	}
	return out
}

func TestChanges(t *testing.T) {
	c, a := setup(t)
	alarms := trip(a, 100, 8)
	c.Add(alarms[:4])
	if in, _ := c.Changes(t0.Add(time.Second)); len(in) != 0 {
		t.Fatalf("a candidate was told: %+v", in)
	}
	c.Add(alarms[4:])
	in, _ := c.Changes(t0.Add(time.Second))
	if len(in) != 1 || in[0].Closed || len(in[0].Alarms) != 8 {
		t.Fatalf("%+v", in)
	}
	if in, _ := c.Changes(t0.Add(2 * time.Second)); len(in) != 0 {
		t.Fatalf("told again without a change: %+v", in)
	}
	in, _ = c.Changes(t0.Add(time.Minute))
	if len(in) != 1 || !in[0].Closed {
		t.Fatalf("want the incident closed: %+v", in)
	}
	c.Prune(t0.Add(time.Hour), t0.Add(30*time.Minute))
	if c.Groups() != 0 || len(c.seen) != 0 || len(c.Incidents()) != 0 {
		t.Fatal("old memory is kept")
	}
}

func TestMergeIsTold(t *testing.T) {
	points := map[int]*scada.Point{}
	station(100, "A", points)
	for i := 110; i < 130; i++ {
		points[i].Group2 = "BAY2"
	}
	// only the point 110 relates to both bays
	c := New(Default(), topology.Combined{bays{points[110]}}, points)
	id := 0
	a := func(p, ms int) scada.Alarm {
		id++
		at := t0.Add(time.Duration(ms) * time.Millisecond)
		return scada.Alarm{ID: id, Point: p, Time: at, Source: at, SourceOK: true}
	}
	c.Add(trip(a, 100, 8))
	c.Add(trip(a, 111, 19))
	in, _ := c.Changes(t0.Add(3 * time.Second))
	if len(in) != 2 {
		t.Fatalf("%+v", in)
	}
	c.Add([]scada.Alarm{a(110, 1000)})
	after, merged := c.Changes(t0.Add(3 * time.Second))
	if len(after) != 1 || len(merged) != 1 || merged[0] != [2]int{in[1].ID, in[0].ID} || len(after[0].Points) != 28 {
		t.Fatalf("merged %v, incidents %+v", merged, after)
	}
}

// bays joins the points of a bay, and one point with all.
type bays struct{ both *scada.Point }

func (b bays) Between(x, y *scada.Point) topology.Link {
	if x == b.both || y == b.both || x.Group2 == y.Group2 {
		return topology.Link{Weight: 0.9}
	}
	return topology.Link{}
}
func (bays) Above(_, _ *scada.Point) bool { return false }
func (bays) Trusted(*scada.Point) bool    { return false }

func TestRemovedAlarmStaysOut(t *testing.T) {
	c, a := setup(t)
	alarms := trip(a, 100, 8)
	c.Add(alarms)
	c.Changes(t0)
	c.Remove(alarms[0].ID)
	c.Add(alarms)
	in, _ := c.Changes(t0.Add(time.Second))
	if len(in) != 1 || len(in[0].Alarms) != 7 || len(in[0].Causes) == 0 || in[0].Causes[0].Point != 101 {
		t.Fatalf("%+v", in)
	}
	c.Remove(12345) // unknown: no effect
}

func TestChangesFoundBeforeTheLinkIsTold(t *testing.T) {
	c, a := setup(t)
	c.Link(0, t0.Add(-time.Minute), time.Time{}) // still told as down
	for i := range 10 {
		x := a(100+i, 1000+i)
		x.SourceOK = false
		c.Add([]scada.Alarm{x})
	}
	if in := c.Incidents(); len(in) != 1 || !in[0].Burst {
		t.Fatalf("%+v", in)
	}
}

func TestFirstTellsItsMargin(t *testing.T) {
	points := map[int]*scada.Point{}
	station(100, "A", points)
	points[102].StateOn, points[102].IsEvent, points[102].Group2 = "OPERATED", true, "BAY2"
	c := New(Default(), topology.Groups{W: topology.GroupWeights{Station: 0.4, Bay: 0.8, Device: 0.9}}, points)
	for i, ms := range []int{0, 60, 38, 500, 600, 700} {
		at := t0.Add(time.Duration(ms) * time.Millisecond)
		c.Add([]scada.Alarm{{ID: i, Point: 100 + i, Time: at, Source: at, SourceOK: true}})
	}
	in := c.Incidents()
	if len(in) != 1 || len(in[0].Causes) < 2 {
		t.Fatalf("%+v", in)
	}
	r := in[0].Causes[0].Reasons
	if len(r) != 2 || r[0].Code != "protectionOperated" || r[1] != (Reason{Code: "first", N: 38}) {
		t.Fatalf("reasons %v", r)
	}
}

// A storm of a whole site: every alarm looks at the members of its incident.
func BenchmarkStorm(b *testing.B) {
	points := map[int]*scada.Point{}
	for i := range 10000 {
		points[i] = &scada.Point{ID: i, Group1: "A", Group2: string(rune('a' + i%20)), Digital: true, StateOn: "FAILURE"}
	}
	points[0].StateOn, points[0].IsEvent = "OPERATED", true
	for b.Loop() {
		c := New(Default(), topology.Groups{W: topology.DefaultWeights().Groups}, points)
		for i := range 10000 {
			at := t0.Add(time.Duration(i) * 2 * time.Millisecond)
			c.Add([]scada.Alarm{{ID: i, Point: i, Time: at, Source: at, SourceOK: true}})
		}
		c.Changes(t0.Add(time.Minute))
	}
}
