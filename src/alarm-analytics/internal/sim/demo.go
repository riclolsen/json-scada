package sim

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"alarm-analytics/internal/network"
	"alarm-analytics/internal/scada"
)

//go:embed demo-network.json
var demoNetwork []byte

type demoFile struct {
	Buses []struct {
		ID, Station string
		KV          float64
		Source      bool
		Modules     []string
	}
	Branches []struct {
		Kind, Name, From, To, FromModule, ToModule, Module string
	}
	Feeders []struct {
		Bus, Kind string
		Modules   []string
	}
	Services []struct {
		Bus     string
		Modules []string
	}
}

// demoConnection is the IEC 60870-5-104 connection of the demo substations.
const demoConnection = 61

var (
	rePickup = regexp.MustCompile(`(?i)start`)
	reOper   = regexp.MustCompile(`(?i)(oper|opr\b)`)
	// logical nodes that are protection functions
	reProtection = regexp.MustCompile(`^(PDIS|PTOC|PIOC|PDEF|PTOV|PDIF|PTUV|PTTR|PGRP|PSOF|YPBH|YCBH)`)
	reNotTrip    = regexp.MustCompile(`(?i)(fail|block|blck|incl|excl|local|superv|comun|communic|sync|sinc|alarm)`)
)

// demoRole reads the role from the tag code and the texts of the point.
func demoRole(code string, p *scada.Point) Role {
	ln := code
	if len(ln) > 4 {
		ln = ln[:4]
	}
	if !p.Digital {
		switch ln {
		case "MVPP", "MVPH":
			return RoleVoltage
		case "MTWT", "MTVR", "MAPH", "MTVA":
			return RoleFlow
		}
		return RoleOther
	}
	desc := p.Description
	if i := strings.LastIndex(desc, "~"); i >= 0 {
		desc = desc[i+1:]
	}
	switch {
	case ln == "XCBR" && p.HasCommand:
		return RoleBreaker
	case strings.Contains(code, "CmFl"):
		return RoleComm
	case ln == "TVDJ" || strings.HasSuffix(code, "LoAC"):
		return RoleSupply
	case ln == "RBLK" && reOper.MatchString(desc):
		return RoleLockout
	case ln == "RREC" && p.IsEvent && !reNotTrip.MatchString(desc):
		return RoleRecloser
	case reProtection.MatchString(ln) && p.IsEvent && !reNotTrip.MatchString(desc):
		if rePickup.MatchString(desc) {
			return RolePickup
		}
		if reOper.MatchString(desc) {
			return RoleTrip
		}
	case p.AlarmState == 1 && !p.IsEvent:
		return RoleTrouble
	}
	return RoleOther
}

var demoOnce = sync.OnceValues(loadDemo)

// Demo is the substations of the demo database, on a hand-written network.
// Do not change it: use Clone.
func Demo() (*Site, error) { return demoOnce() }

func loadDemo() (*Site, error) {
	root, err := RepoRoot()
	if err != nil {
		return nil, err
	}
	docs, err := readDocs(filepath.Join(root, "demo-docker", "mongo_seed", "files", "demo_data.json"))
	if err != nil {
		return nil, err
	}
	var f demoFile
	if err := json.Unmarshal(demoNetwork, &f); err != nil {
		return nil, fmt.Errorf("demo-network.json: %w", err)
	}
	s := &Site{Name: "demo", Points: map[int]*scada.Point{}, Net: network.New(), Places: map[int]Place{}}

	inputs := map[int]bool{}
	for _, d := range docs {
		var parcels []json.RawMessage
		_ = json.Unmarshal(d["parcels"], &parcels)
		for _, x := range parcels {
			if v, ok := number(x); ok {
				inputs[int(v)] = true
			}
		}
	}

	// where each module is: station and characters 5 to 9 of the tag
	type spot struct{ equip, node, breaker int }
	spots := map[string]spot{}
	n := s.Net
	station := map[string]string{}
	kv := map[string]float64{}
	busEq := map[string]int{}
	nodeKV := map[int]float64{}
	for _, b := range f.Buses {
		station[b.ID], kv[b.ID] = b.Station, b.KV
		nd := n.Node(b.ID)
		nodeKV[nd] = b.KV
		kind := network.Busbar
		if b.Source {
			kind = network.Source
		}
		eq := n.Add(network.Equipment{Key: b.ID, Kind: kind, Name: b.ID, Station: b.Station, Level: b.ID, KV: b.KV, Nodes: []int{nd}, Closed: true})
		busEq[b.ID] = eq
		for _, m := range b.Modules {
			spots[b.Station+m] = spot{eq, nd, -1}
		}
	}
	// bay adds the breaker between a bus and the node of a bay
	bay := func(bus, name string) (node, breaker int, err error) {
		if _, ok := busEq[bus]; !ok {
			return 0, 0, fmt.Errorf("demo-network.json: unknown bus %q", bus)
		}
		node = n.Node(bus + "/" + name)
		nodeKV[node] = kv[bus]
		breaker = n.Add(network.Equipment{Key: bus + "/" + name + "/breaker", Kind: network.Breaker, Name: name,
			Station: station[bus], Level: bus, KV: kv[bus], Nodes: []int{n.Node(bus), node}, Closed: true})
		return node, breaker, nil
	}
	for _, b := range f.Branches {
		a, brA, err := bay(b.From, b.Name)
		if err != nil {
			return nil, err
		}
		c, brC, err := bay(b.To, b.Name)
		if err != nil {
			return nil, err
		}
		st := station[b.From]
		if st == "" {
			st = station[b.To]
		}
		eq := n.Add(network.Equipment{Key: b.Name, Kind: network.Kind(b.Kind), Name: b.Name, Station: st,
			Level: b.From, KV: kv[b.From], Nodes: []int{a, c}, Closed: true})
		if b.FromModule != "" {
			spots[station[b.From]+b.FromModule] = spot{eq, a, brA}
		}
		if b.ToModule != "" {
			spots[station[b.To]+b.ToModule] = spot{eq, c, brC}
		}
		if b.Module != "" {
			spots[st+b.Module] = spot{eq, a, -1}
		}
	}
	for _, fd := range f.Feeders {
		kind := network.Load
		if fd.Kind != "" {
			kind = network.Kind(fd.Kind)
		}
		for _, m := range fd.Modules {
			nd, br, err := bay(fd.Bus, m)
			if err != nil {
				return nil, err
			}
			eq := n.Add(network.Equipment{Key: station[fd.Bus] + " " + m, Kind: kind, Name: m, Station: station[fd.Bus],
				Level: fd.Bus, KV: kv[fd.Bus], Nodes: []int{nd}, Closed: true})
			spots[station[fd.Bus]+m] = spot{eq, nd, br}
		}
	}
	for _, sv := range f.Services {
		for _, m := range sv.Modules {
			spots[station[sv.Bus]+m] = spot{-1, n.Node(sv.Bus), -1}
		}
	}

	for _, d := range docs {
		if text(d["origin"]) != "supervised" {
			continue
		}
		p := pointOf(d)
		if p.Connection != demoConnection || len(p.Tag) < 10 {
			continue
		}
		sp, ok := spots[p.Tag[:9]]
		if !ok {
			continue
		}
		code := p.Tag[9:]
		pl := Place{Role: demoRole(code, p), Equip: sp.equip, Node: sp.node, Breaker: sp.breaker}
		if pl.Role == RoleBreaker && pl.Breaker < 0 {
			pl.Role = RoleOther // bus coupler: not switched by the simulator
		}
		p.Input = inputs[p.ID]
		if p.Digital {
			// at rest: breakers closed, no protection, no trouble
			p.Initial = 0
			if pl.Role == RoleBreaker || p.AlarmState == 0 {
				p.Initial = 1
			}
		} else if pl.Role == RoleVoltage {
			setUndervoltage(p, nodeKV[sp.node])
		}
		s.Points[p.ID] = p
		s.Places[p.ID] = pl
	}
	s.index()
	return s, nil
}
