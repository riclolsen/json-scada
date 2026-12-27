// Package sim generates repeatable scenarios for the alarm analytics: field
// events of a simulated plant, and beside them the answers the analytics are
// scored against. See README.md.
package sim

import (
	"errors"
	"os"
	"path/filepath"
	"sort"

	"alarm-analytics/internal/network"
	"alarm-analytics/internal/scada"
)

// Role is what a point tells about its equipment.
type Role int

// Point roles.
const (
	RoleOther    Role = iota
	RoleBreaker       // breaker position, 1 closed
	RolePickup        // protection started
	RoleTrip          // protection operated
	RoleLockout       // lockout relay
	RoleRecloser      // recloser operated
	RoleVoltage       // measured voltage
	RoleFlow          // measured power or current
	RoleSupply        // loss of auxiliary or measuring voltage, 1 lost
	RoleComm          // communication failure, 1 failed
	RoleTrouble       // equipment trouble, 1 abnormal
)

// Place is where a point is in the network.
type Place struct {
	Role    Role
	Equip   int // the equipment of the point, -1 when none
	Node    int // the node whose supply it sees, -1 when none
	Breaker int // for RoleBreaker
}

// Site is a plant: its points, its network and where each point belongs.
type Site struct {
	Name    string
	Points  map[int]*scada.Point
	IDs     []int // sorted
	Net     *network.Network
	Places  map[int]Place
	ByEquip map[int][]int // points by equipment, breakers included
	ByNode  map[int][]int // points by node
}

func (s *Site) index() {
	s.IDs = s.IDs[:0]
	for id := range s.Points {
		s.IDs = append(s.IDs, id)
	}
	sort.Ints(s.IDs)
	s.ByEquip = map[int][]int{}
	s.ByNode = map[int][]int{}
	for _, id := range s.IDs {
		pl, ok := s.Places[id]
		if !ok {
			continue
		}
		if pl.Equip >= 0 {
			s.ByEquip[pl.Equip] = append(s.ByEquip[pl.Equip], id)
		}
		if pl.Node >= 0 {
			s.ByNode[pl.Node] = append(s.ByNode[pl.Node], id)
		}
	}
}

// Clone copies the site with its own points, for scenarios that change them.
func (s *Site) Clone() *Site {
	c := *s
	c.Points = make(map[int]*scada.Point, len(s.Points))
	for id, p := range s.Points {
		q := *p
		c.Points[id] = &q
	}
	return &c
}

// RepoRoot finds the repository from the working directory.
func RepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "demo-docker", "mongo_seed", "files", "demo_data.json")); err == nil {
			return dir, nil
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", errors.New("repository not found above the working directory (demo-docker/mongo_seed/files/demo_data.json)")
		}
		dir = up
	}
}

func setUndervoltage(p *scada.Point, base float64) {
	lo, lolo := base*0.9, base*0.8
	p.Lo[0], p.Lo[1] = &lo, &lolo
	p.Hysteresis = base * 0.005
	p.Initial = base
}
