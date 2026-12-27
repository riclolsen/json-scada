// Package network describes how the equipment of a power system is
// connected, and finds what loses supply when breakers open. The simulator
// computes its trips from it, so that they do not come from point groups.
package network

// Kind is the kind of an equipment.
type Kind string

// Equipment kinds. Every kind conducts between its nodes while closed.
const (
	Breaker     Kind = "breaker"
	Switch      Kind = "switch" // disconnector: does not open on a fault
	Busbar      Kind = "busbar"
	Line        Kind = "line"
	Transformer Kind = "transformer"
	Load        Kind = "load"
	Capacitor   Kind = "capacitor"
	Source      Kind = "source" // generator or a neighbour network
)

// Equipment is a device connected to one or two nodes.
type Equipment struct {
	Key     string
	Kind    Kind
	Name    string
	Station string
	Level   string // voltage level or bay
	KV      float64
	Nodes   []int
	Closed  bool // initial state
}

// Network is a set of nodes and the equipment between them.
type Network struct {
	Equipment []Equipment
	nodes     map[string]int
	byKey     map[string]int
	at        [][]int // equipment at each node
}

// New returns an empty network.
func New() *Network {
	return &Network{nodes: map[string]int{}, byKey: map[string]int{}}
}

// Node returns the index of a node, creating it when new.
func (n *Network) Node(name string) int {
	if i, ok := n.nodes[name]; ok {
		return i
	}
	i := len(n.at)
	n.nodes[name] = i
	n.at = append(n.at, nil)
	return i
}

// Nodes is the number of nodes.
func (n *Network) Nodes() int { return len(n.at) }

// Add appends an equipment and returns its index.
func (n *Network) Add(e Equipment) int {
	i := len(n.Equipment)
	n.Equipment = append(n.Equipment, e)
	n.byKey[e.Key] = i
	for _, nd := range e.Nodes {
		n.at[nd] = append(n.at[nd], i)
	}
	return i
}

// Find returns the index of the equipment with the key, or -1.
func (n *Network) Find(key string) int {
	if i, ok := n.byKey[key]; ok {
		return i
	}
	return -1
}

// At lists the equipment connected to a node.
func (n *Network) At(node int) []int { return n.at[node] }

// State holds the breaker positions and the equipment out of service.
type State struct {
	net    *Network
	Open   []bool
	Failed []bool // faulted: neither conducts nor feeds
}

// NewState is the initial state of the network.
func (n *Network) NewState() *State {
	s := &State{net: n, Open: make([]bool, len(n.Equipment)), Failed: make([]bool, len(n.Equipment))}
	for i, e := range n.Equipment {
		s.Open[i] = !e.Closed
	}
	return s
}

// Energized reports, for every node, whether a source reaches it.
func (s *State) Energized() []bool {
	on := make([]bool, len(s.net.at))
	var queue []int
	visit := func(nd int) {
		if !on[nd] {
			on[nd] = true
			queue = append(queue, nd)
		}
	}
	for i, e := range s.net.Equipment {
		if e.Kind == Source && !s.Open[i] && !s.Failed[i] {
			for _, nd := range e.Nodes {
				visit(nd)
			}
		}
	}
	for len(queue) > 0 {
		nd := queue[0]
		queue = queue[1:]
		for _, i := range s.net.at[nd] {
			if s.Open[i] || s.Failed[i] {
				continue
			}
			for _, other := range s.net.Equipment[i].Nodes {
				visit(other)
			}
		}
	}
	return on
}

// Clear returns the closed breakers that isolate a faulted equipment: the
// first ones met on every path that leaves it.
func (s *State) Clear(fault int) []int {
	seen := make([]bool, len(s.net.at))
	found := map[int]bool{}
	var queue, out []int
	push := func(nodes []int) {
		for _, nd := range nodes {
			if !seen[nd] {
				seen[nd] = true
				queue = append(queue, nd)
			}
		}
	}
	push(s.net.Equipment[fault].Nodes)
	for len(queue) > 0 {
		nd := queue[0]
		queue = queue[1:]
		for _, i := range s.net.at[nd] {
			if i == fault || s.Open[i] || s.Failed[i] {
				continue
			}
			if s.net.Equipment[i].Kind == Breaker {
				if !found[i] {
					found[i] = true
					out = append(out, i)
				}
				continue
			}
			push(s.net.Equipment[i].Nodes)
		}
	}
	return out
}

// Hops returns the distance, in lines and transformers crossed, from an
// equipment to every node, up to limit. Unreached nodes are -1. Open and
// closed breakers and disconnectors cost nothing: the distance describes the
// layout, not the moment.
func (n *Network) Hops(from, limit int) []int { return n.hops(n.Equipment[from].Nodes, limit) }

// HopsFromNode is Hops from a node.
func (n *Network) HopsFromNode(node, limit int) []int { return n.hops([]int{node}, limit) }

func (n *Network) hops(from []int, limit int) []int {
	dist := make([]int, len(n.at))
	for i := range dist {
		dist[i] = -1
	}
	level := append([]int(nil), from...)
	for _, nd := range level {
		dist[nd] = 0
	}
	for d := 0; len(level) > 0; d++ {
		var next []int
		for k := 0; k < len(level); k++ {
			for _, i := range n.at[level[k]] {
				e := &n.Equipment[i]
				cost := 0
				if e.Kind == Line || e.Kind == Transformer {
					cost = 1
				}
				if d+cost > limit {
					continue
				}
				for _, nd := range e.Nodes {
					if dist[nd] >= 0 {
						continue
					}
					dist[nd] = d + cost
					if cost == 0 {
						level = append(level, nd)
					} else {
						next = append(next, nd)
					}
				}
			}
		}
		level = next
	}
	return dist
}
