/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package cgmes reads the connections of a node-breaker network from a CGMES
// package: the equipment profile, and the switch positions of the steady
// state profile.
package cgmes

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"alarm-analytics/internal/network"
)

// maxFile limits the size of an uncompressed profile.
const maxFile = 1 << 30

var kinds = map[string]network.Kind{
	"Breaker": network.Breaker, "Disconnector": network.Switch, "LoadBreakSwitch": network.Switch,
	"BusbarSection": network.Busbar, "ACLineSegment": network.Line, "SeriesCompensator": network.Line,
	"EquivalentBranch": network.Line, "PowerTransformer": network.Transformer,
	"ConformLoad": network.Load, "NonConformLoad": network.Load, "EnergyConsumer": network.Load,
	"StationSupply": network.Load, "AsynchronousMachine": network.Load,
	"LinearShuntCompensator": network.Capacitor, "NonlinearShuntCompensator": network.Capacitor,
	"SynchronousMachine": network.Source, "EquivalentInjection": network.Source,
	"ExternalNetworkInjection": network.Source,
}

// others are the classes read besides the equipment.
var others = map[string]bool{"Terminal": true, "ConnectivityNode": true, "VoltageLevel": true, "Bay": true,
	"Substation": true, "BaseVoltage": true}

type object struct {
	class string
	props map[string]string
}

// Level is a voltage level.
type Level struct {
	Station, Name string
	KV            float64
}

// Model is a network with the names of its parts. The key of an equipment is
// its mRID.
type Model struct {
	Net *network.Network
	// Busbar is a busbar node of every voltage level, by the mRID of the level.
	Busbar map[string]int
	levels map[string]Level
	sides  map[string][]string // voltage level of each terminal, by equipment
}

// Level returns the voltage level with the mRID, empty when unknown.
func (m *Model) Level(id string) Level { return m.levels[id] }

// Side returns the voltage level of a terminal of an equipment.
func (m *Model) Side(equipment string, side int) Level { return m.levels[m.sides[equipment][side]] }

// Levels returns the sorted mRIDs of the levels with a busbar.
func (m *Model) Levels() []string {
	out := make([]string, 0, len(m.Busbar))
	for id := range m.Busbar {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

var (
	equipmentFile = regexp.MustCompile(`(?i)(^|[_-])EQ([_.-]|$)`)
	stateFile     = regexp.MustCompile(`(?i)(^|[_-])SSH([_.-]|$)`)
)

// Read reads a package.
func Read(z *zip.Reader) (*Model, error) {
	objs := map[string]*object{}
	for _, part := range []*regexp.Regexp{equipmentFile, stateFile} {
		for _, f := range z.File {
			name := f.Name[strings.LastIndex(f.Name, "/")+1:]
			if !part.MatchString(name) || !strings.HasSuffix(strings.ToLower(name), ".xml") {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return nil, err
			}
			err = parse(io.LimitReader(r, maxFile), objs)
			r.Close()
			if err != nil {
				return nil, fmt.Errorf("%s: %w", f.Name, err)
			}
		}
	}
	return build(objs)
}

// parse adds the objects of a CIM/XML profile to objs.
func parse(r io.Reader, objs map[string]*object) error {
	dec := xml.NewDecoder(r)
	var obj *object // nil while the class is not used
	var prop string
	var val strings.Builder
	depth := 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch e := tok.(type) {
		case xml.StartElement:
			depth++
			switch depth {
			case 2:
				id := ""
				for _, a := range e.Attr {
					if a.Name.Local == "ID" || a.Name.Local == "about" {
						id = mrid(a.Value)
					}
				}
				// the state profile can name an object by a general class
				_, used := kinds[e.Name.Local]
				if obj = objs[id]; obj == nil && (used || others[e.Name.Local]) {
					obj = &object{class: e.Name.Local, props: map[string]string{}}
					objs[id] = obj
				}
			case 3:
				prop = e.Name.Local
				val.Reset()
				for _, a := range e.Attr {
					if a.Name.Local == "resource" {
						val.WriteString(mrid(a.Value))
					}
				}
			}
		case xml.CharData:
			if depth == 3 && obj != nil {
				val.Write(e)
			}
		case xml.EndElement:
			if depth == 3 && obj != nil {
				obj.props[prop] = strings.TrimSpace(val.String())
			}
			depth--
		}
	}
}

func mrid(s string) string { return strings.TrimLeft(strings.TrimPrefix(s, "urn:uuid:"), "#_") }

func build(objs map[string]*object) (*Model, error) {
	ids := make([]string, 0, len(objs)) // sorted: the same file gives the same network
	for id := range objs {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	m := &Model{Net: network.New(), Busbar: map[string]int{}, levels: map[string]Level{}, sides: map[string][]string{}}
	type term struct {
		seq  int
		node string
	}
	terms := map[string][]term{}
	for _, id := range ids {
		switch o := objs[id]; o.class {
		case "Terminal":
			node := o.props["Terminal.ConnectivityNode"]
			if node == "" {
				continue // a bus-branch model has no connections between breakers
			}
			seq, _ := strconv.Atoi(o.props["ACDCTerminal.sequenceNumber"])
			ce := o.props["Terminal.ConductingEquipment"]
			terms[ce] = append(terms[ce], term{seq, node})
		case "VoltageLevel":
			l := Level{Name: o.props["IdentifiedObject.name"]}
			if st := objs[o.props["VoltageLevel.Substation"]]; st != nil {
				l.Station = st.props["IdentifiedObject.name"]
			}
			if b := objs[o.props["VoltageLevel.BaseVoltage"]]; b != nil {
				l.KV, _ = strconv.ParseFloat(b.props["BaseVoltage.nominalVoltage"], 64)
			}
			m.levels[id] = l
		}
	}
	// levelOf returns the voltage level that holds a connectivity node
	levelOf := func(node string) string {
		o := objs[node]
		if o == nil {
			return ""
		}
		id := o.props["ConnectivityNode.ConnectivityNodeContainer"]
		if c := objs[id]; c != nil && c.class == "Bay" {
			id = c.props["Bay.VoltageLevel"]
		}
		return id
	}
	for _, id := range ids {
		o := objs[id]
		kind, ok := kinds[o.class]
		ts := terms[id]
		if !ok || len(ts) == 0 {
			continue
		}
		sort.SliceStable(ts, func(i, j int) bool { return ts[i].seq < ts[j].seq })
		var nodes []int
		for _, t := range ts {
			nodes = append(nodes, m.Net.Node(t.node))
			m.sides[id] = append(m.sides[id], levelOf(t.node))
		}
		l := m.Side(id, 0)
		if kind == network.Transformer && l.Station == "" && len(ts) > 1 {
			l = m.Side(id, 1)
		}
		closed := o.props["Switch.open"] != "true"
		if kind != network.Breaker && kind != network.Switch {
			closed = o.props["Equipment.inService"] != "false"
		}
		if kind == network.Busbar && m.sides[id][0] != "" {
			if _, ok := m.Busbar[m.sides[id][0]]; !ok {
				m.Busbar[m.sides[id][0]] = nodes[0]
			}
		}
		m.Net.Add(network.Equipment{Key: id, Kind: kind, Name: o.props["IdentifiedObject.name"],
			Station: l.Station, Level: l.Name, KV: l.KV, Nodes: nodes, Closed: closed})
	}
	if len(m.Net.Equipment) == 0 {
		return nil, errors.New("no equipment with connectivity nodes: a node-breaker equipment profile is needed")
	}
	return m, nil
}
