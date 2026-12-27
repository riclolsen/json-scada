package network

import (
	"slices"
	"testing"
)

// source -- breaker A -- busbar -- breaker B -- line -- breaker C -- load bus
func radial() (*Network, map[string]int) {
	n := New()
	id := map[string]int{}
	add := func(key string, k Kind, nodes ...string) {
		e := Equipment{Key: key, Kind: k, Closed: true}
		for _, nd := range nodes {
			e.Nodes = append(e.Nodes, n.Node(nd))
		}
		id[key] = n.Add(e)
	}
	add("source", Source, "1")
	add("A", Breaker, "1", "2")
	add("bus", Busbar, "2")
	add("B", Breaker, "2", "3")
	add("line", Line, "3", "4")
	add("C", Breaker, "4", "5")
	add("load", Load, "5")
	return n, id
}

func TestClearAndSupply(t *testing.T) {
	n, id := radial()
	s := n.NewState()
	if slices.Contains(s.Energized(), false) {
		t.Fatal("every node has supply at the start")
	}
	open := s.Clear(id["line"])
	slices.Sort(open)
	if !slices.Equal(open, []int{id["B"], id["C"]}) {
		t.Fatalf("a line fault opens %v, want B and C", open)
	}
	for _, b := range open {
		s.Open[b] = true
	}
	s.Failed[id["line"]] = true
	on := s.Energized()
	for node, want := range map[string]bool{"1": true, "2": true, "3": false, "4": false, "5": false} {
		if on[n.Node(node)] != want {
			t.Errorf("node %s: supply %v", node, !want)
		}
	}
}

func TestHops(t *testing.T) {
	n, id := radial()
	d := n.Hops(id["bus"], 0)
	if d[n.Node("3")] != 0 || d[n.Node("5")] != -1 {
		t.Fatalf("without crossing the line: %v", d)
	}
	if d = n.Hops(id["bus"], 1); d[n.Node("5")] != 1 {
		t.Fatalf("across the line: %v", d)
	}
}
