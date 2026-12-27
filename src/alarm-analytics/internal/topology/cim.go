package topology

import (
	"alarm-analytics/internal/network"
	"alarm-analytics/internal/scada"
)

// CIMWeights are the weights of a CIM network.
type CIMWeights struct {
	Near  float64 // connected without a line or transformer between them
	Decay float64 // factor for every line or transformer crossed
	Hops  int     // most lines and transformers crossed
	Fed   float64 // one feeds the other
}

// Spot is where a point is in the network.
type Spot struct {
	Equip int // -1 when none
	Node  int
}

// CIM relates points by the connections of a CIM network. Not safe for
// concurrent use: distances are computed when first needed.
type CIM struct {
	W     CIMWeights
	Net   *network.Network
	Spots map[int]Spot
	// Areas places the points without a spot by their group1 and group2.
	Areas map[Area]Spot

	dist map[int][]int8 // by node
	fed  map[int][]bool // nodes without supply when an equipment is out
	on   []bool
}

// NewCIM creates the topology of a network.
func NewCIM(w CIMWeights, net *network.Network, spots map[int]Spot) *CIM {
	return &CIM{W: w, Net: net, Spots: spots, dist: map[int][]int8{}, fed: map[int][]bool{}, on: net.NewState().Energized()}
}

func (c *CIM) spot(p *scada.Point) (Spot, bool) {
	if s, ok := c.Spots[p.ID]; ok {
		return s, true
	}
	if a, ok := AreaOf(p); ok {
		s, ok := c.Areas[a]
		return s, ok
	}
	return Spot{}, false
}

func (c *CIM) hops(from, to int) int {
	d, ok := c.dist[from]
	if !ok {
		all := c.Net.HopsFromNode(from, c.W.Hops)
		d = make([]int8, len(all))
		for i, v := range all {
			d[i] = int8(v)
		}
		c.dist[from] = d
	}
	return int(d[to])
}

func (c *CIM) feeds(equip, node int) bool {
	f, ok := c.fed[equip]
	if !ok {
		st := c.Net.NewState()
		for _, i := range st.Clear(equip) {
			st.Open[i] = true
		}
		st.Failed[equip] = true
		after := st.Energized()
		f = make([]bool, len(after))
		for i := range f {
			f[i] = c.on[i] && !after[i]
		}
		c.fed[equip] = f
	}
	return f[node]
}

// Between implements Topology.
func (c *CIM) Between(a, b *scada.Point) Link {
	x, ok1 := c.spot(a)
	y, ok2 := c.spot(b)
	if !ok1 || !ok2 {
		return Link{}
	}
	if c.W.Fed > 0 && ((x.Equip >= 0 && c.feeds(x.Equip, y.Node)) || (y.Equip >= 0 && c.feeds(y.Equip, x.Node))) {
		return Link{Weight: c.W.Fed, Kind: "feeds"}
	}
	d := c.hops(x.Node, y.Node)
	if d < 0 {
		return Link{}
	}
	w, crossed := c.W.Near, d > 0
	for ; d > 0; d-- {
		w *= c.W.Decay
	}
	return Link{Weight: w, Kind: "connected", Instant: crossed, Wide: true}
}

// Above implements Topology.
func (c *CIM) Above(a, b *scada.Point) bool {
	x, ok1 := c.spot(a)
	y, ok2 := c.spot(b)
	return ok1 && ok2 && x.Equip >= 0 && x.Equip != y.Equip && c.feeds(x.Equip, y.Node)
}

// Trusted implements Topology.
func (c *CIM) Trusted(p *scada.Point) bool { _, ok := c.spot(p); return ok }
