package topology

import "alarm-analytics/internal/scada"

// ModelWeights are the weights of an equipment model.
type ModelWeights struct {
	Asset   float64 // same asset, or an asset and its parent
	Sibling float64 // two assets with the same parent
}

// Model relates points by the instances of the equipment models and their
// optional parent.
type Model struct {
	W      ModelWeights
	Parent []int       // parent of every asset, -1 when none
	Asset  map[int]int // asset by point ID
}

// Between implements Topology.
func (m *Model) Between(a, b *scada.Point) Link {
	x, ok1 := m.Asset[a.ID]
	y, ok2 := m.Asset[b.ID]
	if !ok1 || !ok2 {
		return Link{}
	}
	px, py := m.Parent[x], m.Parent[y]
	switch {
	case x == y || px == y || py == x:
		return Link{Weight: m.W.Asset, Kind: "asset"}
	case px >= 0 && px == py:
		return Link{Weight: m.W.Sibling, Kind: "sibling", Wide: true}
	}
	return Link{}
}

// Above implements Topology.
func (m *Model) Above(a, b *scada.Point) bool {
	x, ok1 := m.Asset[a.ID]
	y, ok2 := m.Asset[b.ID]
	if !ok1 || !ok2 {
		return false
	}
	for i := 0; i < 16; i++ {
		if y = m.Parent[y]; y < 0 {
			return false
		}
		if y == x {
			return true
		}
	}
	return false
}

// Trusted implements Topology.
func (m *Model) Trusted(p *scada.Point) bool { _, ok := m.Asset[p.ID]; return ok }
