package sim

import (
	"fmt"
	"math/rand/v2"

	"alarm-analytics/internal/network"
	"alarm-analytics/internal/topology"
)

// Weights are all the topology weights, together to be tuned.
type Weights = topology.Weights

// PlanWeights are the first proposal of the plan.
func PlanWeights() Weights {
	return Weights{
		Groups: topology.GroupWeights{Station: 0.3, Bay: 0.5, Device: 0.7},
		Model:  topology.ModelWeights{Asset: 0.9, Sibling: 0},
		CIM:    topology.CIMWeights{Near: 0.8, Decay: 0, Hops: 0},
	}
}

// DefaultWeights are the weights found by simulation (simrun tune).
func DefaultWeights() Weights { return topology.DefaultWeights() }

// unmodelled is the share of the points missing in the equipment models and
// in the CIM bindings: real models are never complete.
const unmodelled = 0.1

// TunedKinds are the topologies the thresholds were tuned with.
var TunedKinds = []string{"groups", "model", "cim"}

// TopologyKinds are the topologies every trip runs with. In "bindings" only
// the points that CIM-EMS binds are placed, as in the service: switches and
// measurements. The others follow from their groups.
var TopologyKinds = append(TunedKinds[:3:3], "bindings")

// Topology builds what the correlator knows about a site. The points of
// the scenario carry the groups, which can be damaged.
func Topology(kind string, w Weights, s *Site, seed uint64) (topology.Topology, error) {
	groups := topology.Groups{W: w.Groups}
	rng := rand.New(rand.NewPCG(seed, 77))
	switch kind {
	case "groups":
		return groups, nil
	case "model":
		// an asset per equipment, below its busbar or voltage level, below
		// its station
		m := &topology.Model{W: w.Model, Asset: map[int]int{}}
		named := map[string]int{}
		asset := func(name string, parent int) int {
			if i, ok := named[name]; ok {
				return i
			}
			named[name] = len(m.Parent)
			m.Parent = append(m.Parent, parent)
			return len(m.Parent) - 1
		}
		for _, id := range s.IDs {
			pl := s.Places[id]
			skip := rng.Float64() < unmodelled
			if pl.Node < 0 || skip {
				continue
			}
			st := s.Points[id].Group1
			station := asset("station "+st, -1)
			if pl.Equip < 0 {
				m.Asset[id] = station
				continue
			}
			e := s.Net.Equipment[pl.Equip]
			level := asset("level "+st+" "+levelAt(s, pl), station)
			if e.Kind == network.Busbar {
				m.Asset[id] = level
				continue
			}
			key := e.Key
			if e.Kind == network.Line {
				key += "@" + st // every end of a line belongs to its station
			}
			m.Asset[id] = asset(key, level)
		}
		return topology.Combined{m, groups}, nil
	case "bindings":
		spots := map[int]topology.Spot{}
		for _, id := range s.IDs {
			pl := s.Places[id]
			bound := pl.Role == RoleBreaker || pl.Role == RoleVoltage || pl.Role == RoleFlow ||
				pl.Equip >= 0 && s.Net.Equipment[pl.Equip].Kind == network.Switch
			if bound && pl.Node >= 0 {
				spots[id] = topology.Spot{Equip: pl.Equip, Node: pl.Node}
			}
		}
		c := topology.NewCIM(w.CIM, s.Net, spots)
		c.Areas = topology.Areas(s.Net, spots, s.Points)
		return topology.Combined{c, groups}, nil
	case "cim":
		spots := map[int]topology.Spot{}
		for _, id := range s.IDs {
			pl := s.Places[id]
			skip := rng.Float64() < unmodelled
			if pl.Node >= 0 && !skip {
				spots[id] = topology.Spot{Equip: pl.Equip, Node: pl.Node}
			}
		}
		return topology.Combined{topology.NewCIM(w.CIM, s.Net, spots), groups}, nil
	}
	return nil, fmt.Errorf("unknown topology %q", kind)
}

// levelAt is the busbar or voltage level a bay is connected to.
func levelAt(s *Site, pl Place) string {
	for _, i := range s.Net.At(pl.Node) {
		if e := s.Net.Equipment[i]; e.Kind == network.Breaker || e.Kind == network.Busbar {
			return e.Level
		}
	}
	return s.Net.Equipment[pl.Equip].Level
}
