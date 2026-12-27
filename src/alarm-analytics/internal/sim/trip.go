package sim

import (
	"fmt"
	"sort"
	"time"

	"alarm-analytics/internal/network"
)

// FaultKind selects where a trip starts.
type FaultKind string

// Fault kinds.
const (
	FaultFeeder      FaultKind = "feeder" // one bay
	FaultLine        FaultKind = "line"
	FaultBusbar      FaultKind = "busbar"
	FaultTransformer FaultKind = "transformer"
	FaultSupply      FaultKind = "supply" // an equipment whose loss blacks out others
)

// faultable lists the equipment where a fault of the kind can be placed.
func (b *builder) faultable(kind FaultKind) []int {
	st := b.site.Net.NewState()
	before := st.Energized()
	var out []int
	for i, e := range b.site.Net.Equipment {
		if !e.Closed || !before[e.Nodes[0]] {
			continue
		}
		switch kind {
		case FaultFeeder:
			if e.Kind != network.Load && e.Kind != network.Line {
				continue
			}
		case FaultSupply:
			if e.Kind == network.Breaker || e.Kind == network.Switch || e.Kind == network.Source {
				continue
			}
		default:
			if string(e.Kind) != string(kind) {
				continue
			}
		}
		clear := st.Clear(i)
		if len(clear) == 0 || len(clear) > 40 || !b.namesCause(i, clear) {
			continue
		}
		if kind == FaultSupply && b.lost(i, clear) < 6 {
			continue
		}
		out = append(out, i)
	}
	return out
}

// namesCause reports whether a point can tell that the fault was here.
func (b *builder) namesCause(fault int, clear []int) bool {
	for _, id := range b.site.ByEquip[fault] {
		if b.site.Places[id].Role == RoleTrip {
			return true
		}
	}
	return len(b.breakerPoints(clear)) > 0
}

// lost counts the nodes that lose supply beyond the faulted zone.
func (b *builder) lost(fault int, clear []int) int {
	st := b.site.Net.NewState()
	before := st.Energized()
	for _, i := range clear {
		st.Open[i] = true
	}
	st.Failed[fault] = true
	after := st.Energized()
	n := 0
	for nd := range before {
		if before[nd] && !after[nd] {
			n++
		}
	}
	return n
}

func (b *builder) breakerPoints(breakers []int) []int {
	want := map[int]bool{}
	for _, i := range breakers {
		want[i] = true
	}
	var out []int
	for _, id := range b.site.IDs {
		if pl := b.site.Places[id]; pl.Role == RoleBreaker && want[pl.Breaker] {
			out = append(out, id)
		}
	}
	return out
}

// trip adds a fault at t0 with everything that follows from it, computed
// from the network. It returns the stations with changes.
func (b *builder) trip(kind FaultKind, t0 time.Time, exclude map[string]bool) bool {
	candidates := b.faultable(kind)
	b.rng.Shuffle(len(candidates), func(i, j int) { candidates[i], candidates[j] = candidates[j], candidates[i] })
	for _, fault := range candidates {
		mark := len(b.events)
		tr, ok := b.tripAt(kind, fault, t0, exclude)
		if ok {
			b.answer.Trips = append(b.answer.Trips, tr)
			return true
		}
		b.events = b.events[:mark]
	}
	return false
}

func (b *builder) tripAt(kind FaultKind, fault int, t0 time.Time, exclude map[string]bool) (Trip, bool) {
	const ms = time.Millisecond
	site, net := b.site, b.site.Net
	eq := net.Equipment[fault]
	label := len(b.answer.Trips) + 1
	tr := Trip{ID: label, Time: t0, Equip: fault, Name: eq.Name, Kind: string(kind)}
	first := len(b.events)

	st := net.NewState()
	before := st.Energized()
	clear := st.Clear(fault)

	// protection of the faulted equipment
	var trips, pickups, reclosers, lockouts []int
	for _, id := range site.ByEquip[fault] {
		switch site.Places[id].Role {
		case RoleTrip:
			trips = append(trips, id)
		case RolePickup:
			pickups = append(pickups, id)
		case RoleRecloser:
			reclosers = append(reclosers, id)
		case RoleLockout:
			lockouts = append(lockouts, id)
		}
	}
	var acted []int // protection points to reset
	operate := func(at time.Time) time.Time {
		for _, id := range pickups {
			if b.chance(0.6) {
				b.emit(at.Add(b.between(8*ms, 25*ms)), id, 1, label)
				acted = append(acted, id)
			}
		}
		sure := -1
		if len(trips) > 0 {
			sure = b.rng.IntN(len(trips))
		}
		for i, id := range trips {
			if i == sure || b.chance(0.35) {
				b.emit(at.Add(b.between(28*ms, 60*ms)), id, 1, label)
				acted = append(acted, id)
			}
		}
		return at.Add(70 * ms)
	}
	tTrip := operate(t0)

	// other relays see the fault current and start, also in other stations
	dist := net.Hops(fault, 1)
	for _, id := range site.IDs {
		pl := site.Places[id]
		if pl.Role != RolePickup || pl.Equip == fault || pl.Node < 0 || dist[pl.Node] < 0 {
			continue
		}
		p := 0.12
		if dist[pl.Node] == 1 {
			p = 0.04
		}
		if b.chance(p) {
			b.emit(t0.Add(b.between(15*ms, 45*ms)), id, 1, label)
			acted = append(acted, id)
		}
	}

	breakerPts := b.breakerPoints(clear)
	open := func(at time.Time) time.Time {
		for _, id := range breakerPts {
			b.emit(at.Add(b.between(20*ms, 90*ms)), id, 0, label)
		}
		return at.Add(90 * ms)
	}
	tOpen := open(tTrip)

	if b.stuck && len(clear) > 0 {
		// one breaker stays closed: the breakers behind it clear the fault
		k := b.rng.IntN(len(clear))
		stuckAt := clear[k]
		kept := b.events[:first]
		for _, e := range b.events[first:] {
			if pl := site.Places[e.point]; pl.Role != RoleBreaker || pl.Breaker != stuckAt {
				kept = append(kept, e)
			}
		}
		b.events = kept
		for _, i := range clear {
			st.Open[i] = i != stuckAt
		}
		var second []int
		for _, i := range st.Clear(stuckAt) {
			if !contains(clear, i) {
				second = append(second, i)
			}
		}
		tb := tOpen.Add(b.between(200*ms, 400*ms))
		for _, id := range b.breakerPoints(second) {
			// the backup function of some of these bays also operates
			for _, q := range site.ByEquip[site.Places[id].Equip] {
				if site.Places[q].Role == RoleTrip && b.chance(0.15) {
					b.emit(tb.Add(-b.between(0, 40*ms)), q, 1, label)
					acted = append(acted, q)
				}
			}
			b.emit(tb.Add(b.between(20*ms, 90*ms)), id, 0, label)
		}
		clear = append(clear, second...)
		tOpen = tb.Add(90 * ms)
	}

	reclose := !b.stuck && (kind == FaultFeeder || eq.Kind == network.Line) && b.chance(0.5)
	permanent := !reclose || b.chance(0.4)
	if len(lockouts) > 0 && permanent && eq.Kind != network.Line {
		for _, id := range lockouts {
			b.emit(tTrip.Add(b.between(5*ms, 20*ms)), id, 1, label)
		}
	}
	tBack := time.Time{}
	if reclose {
		tr.Reclosed = true
		tc := tOpen.Add(b.between(500*ms, 5*time.Second))
		for _, id := range reclosers {
			if b.chance(0.5) {
				b.emit(tc.Add(b.between(0, 40*ms)), id, 1, label)
				acted = append(acted, id)
			}
		}
		for _, id := range breakerPts {
			b.emit(tc.Add(b.between(40*ms, 100*ms)), id, 1, label)
		}
		if permanent {
			// repeated trip on the same fault
			for _, id := range acted {
				b.emit(tc.Add(-b.between(20*ms, 200*ms)), id, 0, label)
			}
			acted = nil
			tOpen = open(operate(tc.Add(150 * ms)))
		} else {
			tBack = tc.Add(100 * ms)
		}
	}
	for _, id := range acted {
		b.emit(tOpen.Add(b.between(300*ms, 3*time.Second)), id, 0, label)
	}

	// what loses supply
	for _, i := range clear {
		st.Open[i] = true
	}
	st.Failed[fault] = true
	after := st.Energized()
	quick := !tBack.IsZero()
	for _, id := range site.IDs {
		pl := site.Places[id]
		p := site.Points[id]
		if pl.Node < 0 || b.busy[id] {
			continue
		}
		dead := before[pl.Node] && !after[pl.Node]
		if !dead {
			if pl.Role == RoleFlow && pl.Equip == fault {
				b.emit(tOpen, id, 0, label)
				if quick {
					b.emit(tBack.Add(time.Second), id, p.Initial, label)
				}
			}
			continue
		}
		down, up := time.Time{}, time.Time{}
		switch pl.Role {
		case RoleVoltage, RoleFlow:
			down = tOpen
		case RoleSupply:
			if b.chance(0.8) {
				down = tOpen.Add(b.between(300*ms, 8*time.Second))
			}
		case RoleComm:
			if b.chance(0.35) {
				down = tOpen.Add(b.between(10*time.Second, 60*time.Second))
			}
		case RoleTrouble:
			if p.Digital && b.chance(0.04) {
				down = tOpen.Add(b.between(2*time.Second, 45*time.Second))
			}
		case RoleBreaker:
			// capacitor banks trip on undervoltage
			if be := net.Equipment[pl.Breaker]; !contains(clear, pl.Breaker) && pl.Equip >= 0 &&
				net.Equipment[pl.Equip].Kind == network.Capacitor && be.Closed && b.chance(0.8) {
				down = tOpen.Add(b.between(time.Second, 3*time.Second))
			}
		}
		if down.IsZero() {
			continue
		}
		if quick && !down.Before(tBack) {
			continue // supply came back first
		}
		if quick {
			up = tBack.Add(b.between(300*ms, 5*time.Second))
		}
		failed := 1.0
		if !p.Digital || pl.Role == RoleBreaker {
			failed = 0
		}
		b.emit(down, id, failed, label)
		if !up.IsZero() && pl.Role != RoleBreaker {
			b.emit(up, id, p.Initial, label)
		}
	}

	stations := map[string]bool{}
	for _, e := range b.events[first:] {
		st := b.stationOf(e.point)
		if exclude[st] || b.busy[e.point] {
			return tr, false
		}
		stations[st] = true
	}
	for _, e := range b.events[first:] {
		b.busy[e.point] = true
	}
	for s := range stations {
		tr.Stations = append(tr.Stations, s)
	}
	sort.Strings(tr.Stations)
	tr.Causes = append(append(append(append(tr.Causes, trips...), pickups...), lockouts...), breakerPts...)
	return tr, len(b.events)-first >= 3
}

func contains(a []int, v int) bool {
	for _, x := range a {
		if x == v {
			return true
		}
	}
	return false
}

func (t Trip) String() string {
	return fmt.Sprintf("trip %d: %s %s, %d stations", t.ID, t.Kind, t.Name, len(t.Stations))
}
