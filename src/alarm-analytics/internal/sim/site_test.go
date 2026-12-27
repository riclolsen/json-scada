package sim

import (
	"testing"

	"alarm-analytics/internal/network"
)

func TestSites(t *testing.T) {
	for _, load := range []func() (*Site, error){Demo, Svedala} {
		s, err := load()
		if err != nil {
			t.Fatal(err)
		}
		on := s.Net.NewState().Energized()
		dead := 0
		for _, v := range on {
			if !v {
				dead++
			}
		}
		roles := map[Role]int{}
		for _, id := range s.IDs {
			roles[s.Places[id].Role]++
		}
		kinds := map[network.Kind]int{}
		for _, e := range s.Net.Equipment {
			kinds[e.Kind]++
		}
		t.Logf("%s: %d points, %d nodes (%d without supply), equipment %v, roles %v", s.Name, len(s.IDs), s.Net.Nodes(), dead, kinds, roles)
		if len(s.IDs) < 2000 || roles[RoleTrip] < 50 || roles[RoleBreaker] < 50 || roles[RoleSupply] < 20 {
			t.Errorf("%s: too few points", s.Name)
		}
		if dead > s.Net.Nodes()/4 {
			t.Errorf("%s: %d of %d nodes have no supply at the start", s.Name, dead, s.Net.Nodes())
		}
	}
}
