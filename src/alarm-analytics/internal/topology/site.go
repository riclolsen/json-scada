package topology

import (
	"alarm-analytics/internal/cgmes"
	"alarm-analytics/internal/network"
	"alarm-analytics/internal/scada"
)

// Weights are all the topology weights.
type Weights struct {
	Groups GroupWeights
	Model  ModelWeights
	CIM    CIMWeights
}

// DefaultWeights are the weights found by simulation (simrun tune).
func DefaultWeights() Weights {
	return Weights{
		Groups: GroupWeights{Station: 0.4, Bay: 0.8, Device: 0.9},
		Model:  ModelWeights{Asset: 0.7, Sibling: 0},
		CIM:    CIMWeights{Near: 0.7, Decay: 0.6, Hops: 1, Fed: 0.5},
	}
}

// Area is a group1 and group2.
type Area [2]string

// AreaOf returns the area of a point, and whether it has both groups.
func AreaOf(p *scada.Point) (Area, bool) {
	return Area{p.Group1, p.Group2}, p.Group1 != "" && p.Group2 != ""
}

// BindingSpot returns the place of a CIM-EMS measurement binding: the element
// is the mRID of an equipment, or of a voltage level for a voltage.
func BindingSpot(m *cgmes.Model, element string, side int) (Spot, bool) {
	if e := m.Net.Find(element); e >= 0 {
		nodes := m.Net.Equipment[e].Nodes
		if side < 0 || side > len(nodes) {
			return Spot{}, false
		}
		return Spot{Equip: e, Node: nodes[max(side-1, 0)]}, true
	}
	if nd, ok := m.Busbar[element]; ok {
		return Spot{Equip: -1, Node: nd}, true
	}
	return Spot{}, false
}

// Areas places the group1 and group2 of the bound points in the network. Only
// switches and measurements are bound to CIM. Relays and auxiliary points get
// the place of their area: its only equipment besides switches, or the busbar
// of its only voltage level.
func Areas(net *network.Network, spots map[int]Spot, points map[int]*scada.Point) map[Area]Spot {
	type found struct {
		equip, node  int // -1 none, -2 several
		station, lvl string
		one          bool // one voltage level
	}
	all := map[Area]*found{}
	for id, s := range spots {
		p := points[id]
		if p == nil || s.Equip < 0 {
			continue
		}
		area, ok := AreaOf(p)
		if !ok {
			continue
		}
		e := net.Equipment[s.Equip]
		f := all[area]
		if f == nil {
			f = &found{equip: -1, node: -1, one: true}
			all[area] = f
		}
		switch {
		case e.Kind == network.Breaker || e.Kind == network.Switch:
			// a line or transformer also belongs to the level of its other end
			f.one = f.one && (f.station == "" || f.station == e.Station && f.lvl == e.Level)
			f.station, f.lvl = e.Station, e.Level
		case f.equip == -2:
		case f.equip == -1:
			f.equip, f.node = s.Equip, s.Node
		case f.equip != s.Equip:
			f.equip = -2
		case s.Node < f.node: // the same choice in every run
			f.node = s.Node
		}
	}
	bus := map[[2]string]int{}
	for _, e := range net.Equipment {
		k := [2]string{e.Station, e.Level}
		if _, ok := bus[k]; !ok && e.Kind == network.Busbar {
			bus[k] = e.Nodes[0]
		}
	}
	out := map[Area]Spot{}
	for area, f := range all {
		if f.equip >= 0 {
			out[area] = Spot{Equip: f.equip, Node: f.node}
		} else if nd, ok := bus[[2]string{f.station, f.lvl}]; ok && f.one {
			out[area] = Spot{Equip: -1, Node: nd}
		}
	}
	return out
}
