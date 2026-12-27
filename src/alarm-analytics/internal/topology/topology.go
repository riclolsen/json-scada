// Package topology tells the correlator how close two points are. The
// weights are those of section 7.2 of the plan, as revised by simulation.
package topology

import "alarm-analytics/internal/scada"

// Link is how two points are related.
type Link struct {
	Weight float64 // 0 when not related
	Kind   string
	// Instant links join only simultaneous alarms: a fault is seen by the
	// neighbour stations at once, or not at all.
	Instant bool
	// Wide links relate a point to a whole station, not to its equipment.
	Wide bool
}

// Topology is a source of links between points.
type Topology interface {
	// Between returns the strongest link of two points.
	Between(a, b *scada.Point) Link
	// Above reports whether a feeds or contains b.
	Above(a, b *scada.Point) bool
	// Trusted reports whether the point is in an equipment model or in CIM,
	// not only in groups.
	Trusted(p *scada.Point) bool
}

// GroupWeights are the weights of group1, group2 and group3.
type GroupWeights struct {
	Station, Bay, Device float64
}

// Groups relates points by group1, group2 and group3.
type Groups struct{ W GroupWeights }

// Between implements Topology. An empty group never matches an empty group.
func (g Groups) Between(a, b *scada.Point) Link {
	switch {
	case a.Group1 == "" || a.Group1 != b.Group1:
		return Link{}
	case a.Group2 == "" || a.Group2 != b.Group2:
		return Link{Weight: g.W.Station, Kind: "station", Wide: true}
	case a.Group3 == "" || a.Group3 != b.Group3:
		return Link{Weight: g.W.Bay, Kind: "bay"}
	}
	return Link{Weight: g.W.Device, Kind: "device"}
}

// Above implements Topology: groups have no direction.
func (Groups) Above(_, _ *scada.Point) bool { return false }

// Trusted implements Topology.
func (Groups) Trusted(*scada.Point) bool { return false }

// Combined takes the strongest link of several sources.
type Combined []Topology

// Between implements Topology.
func (c Combined) Between(a, b *scada.Point) Link {
	var best Link
	for _, t := range c {
		if l := t.Between(a, b); l.Weight > best.Weight || (l.Weight == best.Weight && best.Instant) {
			best = l
		}
	}
	return best
}

// Above implements Topology.
func (c Combined) Above(a, b *scada.Point) bool {
	for _, t := range c {
		if t.Above(a, b) {
			return true
		}
	}
	return false
}

// Trusted implements Topology.
func (c Combined) Trusted(p *scada.Point) bool {
	for _, t := range c {
		if t.Trusted(p) {
			return true
		}
	}
	return false
}
