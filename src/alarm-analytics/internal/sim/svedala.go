package sim

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"alarm-analytics/internal/cgmes"
	"alarm-analytics/internal/network"
	"alarm-analytics/internal/scada"
)

// The Svedala network model (ReliCapGrid, CC BY-SA 4.0) is read from the
// CGMES package of the CIM-EMS demo seed. Its field points are breakers,
// disconnectors and measurements. The simulator adds what a substation also
// has: protection, loss of supply and communication points, and undervoltage
// limits.

const (
	svedalaConnection = 91
	svedalaExtraID    = 95000001 // first added point
)

func svedalaPackage(root string) (*zip.Reader, error) {
	docs, err := readDocs(filepath.Join(root, "demo-docker", "mongo_seed", "files", "demo_cim_artifacts_chunks.json"))
	if err != nil {
		return nil, err
	}
	type chunk struct {
		n    float64
		data []byte
	}
	var chunks []chunk
	for _, d := range docs {
		n, _ := number(d["n"])
		var b struct {
			Binary struct {
				Base64 string `json:"base64"`
			} `json:"$binary"`
		}
		if err := json.Unmarshal(d["data"], &b); err != nil {
			return nil, err
		}
		raw, err := base64.StdEncoding.DecodeString(b.Binary.Base64)
		if err != nil {
			return nil, err
		}
		chunks = append(chunks, chunk{n, raw})
	}
	sort.Slice(chunks, func(i, j int) bool { return chunks[i].n < chunks[j].n })
	var buf bytes.Buffer
	for _, c := range chunks {
		buf.Write(c.data)
	}
	return zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
}

var svedalaOnce = sync.OnceValues(loadSvedala)

// Svedala is the CIM-EMS demo network. Do not change it: use Clone.
func Svedala() (*Site, error) { return svedalaOnce() }

func loadSvedala() (*Site, error) {
	root, err := RepoRoot()
	if err != nil {
		return nil, err
	}
	zr, err := svedalaPackage(root)
	if err != nil {
		return nil, err
	}
	m, err := cgmes.Read(zr)
	if err != nil {
		return nil, err
	}
	n := m.Net
	s := &Site{Name: "svedala", Points: map[int]*scada.Point{}, Net: n, Places: map[int]Place{}}

	docs, err := readDocs(filepath.Join(root, "demo-docker", "mongo_seed", "files", "demo_cim_data.json"))
	if err != nil {
		return nil, err
	}
	for _, d := range docs {
		p := pointOf(d)
		if p.Connection != svedalaConnection || text(d["origin"]) != "supervised" {
			continue
		}
		p.Input = true // bound to the estimator
		addr := strings.Split(text(d["protocolSourceObjectAddress"]), "|")
		pl := Place{Equip: -1, Node: -1, Breaker: -1}
		if p.Digital {
			eq := n.Find(addr[0])
			if eq < 0 {
				continue
			}
			e := n.Equipment[eq]
			if e.Closed {
				p.Initial = 1
			}
			pl.Equip, pl.Node, pl.Breaker = eq, e.Nodes[0], eq
			if e.Kind == network.Breaker {
				pl.Role = RoleBreaker
			}
		} else if len(addr) == 3 && addr[2] == "V" {
			nd, ok := m.Busbar[addr[0]]
			if !ok {
				continue
			}
			pl.Role, pl.Node = RoleVoltage, nd
			setUndervoltage(p, m.Level(addr[0]).KV)
		} else if len(addr) == 3 {
			eq := n.Find(addr[0])
			side, _ := strconv.Atoi(addr[1])
			if eq < 0 || side < 0 || side > len(n.Equipment[eq].Nodes) {
				continue
			}
			pl.Role, pl.Equip, pl.Node = RoleFlow, eq, n.Equipment[eq].Nodes[max(side-1, 0)]
			p.Initial = 50 + float64(p.ID%200)
		}
		s.Points[p.ID] = p
		s.Places[p.ID] = pl
	}

	// added points
	next := svedalaExtraID
	add := func(role Role, eq, node int, tag, desc, on, station, lev string, alarmState, priority int, event bool) {
		p := &scada.Point{ID: next, Tag: tag, Description: desc, Group1: station, Group2: lev, Digital: true, StateOn: on,
			Priority: priority, AlarmState: alarmState, IsEvent: event, Connection: svedalaConnection, InvalidAfter: 180}
		next++
		s.Points[p.ID] = p
		s.Places[p.ID] = Place{Role: role, Equip: eq, Node: node, Breaker: -1}
	}
	for i, e := range n.Equipment {
		if e.Kind != network.Line && e.Kind != network.Transformer && e.Kind != network.Busbar {
			continue
		}
		functions := []string{"21", "67N"}
		if e.Kind != network.Line {
			functions = []string{"87", "50"}
		}
		for side, nd := range e.Nodes {
			l := m.Side(e.Key, side)
			st, lev := l.Station, l.Name
			if st == "" {
				continue
			}
			base := fmt.Sprintf("%s;%s;%s;%d", st, lev, e.Name, side+1)
			for _, f := range functions {
				add(RolePickup, i, nd, base+";"+f+"S", "("+f+") started "+e.Name, "STARTED", st, lev, 3, 1, true)
				add(RoleTrip, i, nd, base+";"+f+"T", "("+f+") operated "+e.Name, "OPERATED", st, lev, 3, 1, true)
			}
			if e.Kind != network.Line {
				add(RoleLockout, i, nd, base+";86", "(86) lockout "+e.Name, "OPERATED", st, lev, 1, 0, false)
			}
			add(RoleSupply, i, nd, base+";VTMCB", "Measuring voltage lost "+e.Name, "ALARMED", st, lev, 1, 1, false)
			add(RoleTrouble, i, nd, base+";SPRING", "Breaker spring "+e.Name, "ALARMED", st, lev, 1, 2, false)
			add(RoleComm, i, nd, base+";COMM", "Relay communication "+e.Name, "NO_COMMS", st, lev, 1, 3, false)
		}
	}
	for _, vl := range m.Levels() {
		st, lev := m.Level(vl).Station, m.Level(vl).Name
		add(RoleSupply, -1, m.Busbar[vl], st+";"+lev+";AUXAC", "Auxiliary AC supply lost", "ALARMED", st, "Auxiliary", 1, 1, false)
		add(RoleSupply, -1, m.Busbar[vl], st+";"+lev+";CHARGER", "Battery charger fault", "ALARMED", st, "Auxiliary", 1, 1, false)
		add(RoleComm, -1, m.Busbar[vl], st+";"+lev+";GATEWAY", "Bay controller communication", "NO_COMMS", st, "Auxiliary", 1, 2, false)
	}
	s.index()
	return s, nil
}
