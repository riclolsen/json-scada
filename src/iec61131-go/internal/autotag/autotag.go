/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package autotag creates the realtimeData tags a PLC connection publishes
// and missing from the database: one supervised tag per program variable
// the driver does not read (and per member a tags entry names), a command
// tag per operator-writable variable and per method, and the diagnostic
// tags. It also writes the properties a project's tags section declares
// (name, description, groups, unit, priority, texts, historian, alarm) to
// the tags of the connection, at every deploy. Tags are never deleted.
package autotag

import (
	"context"
	"fmt"
	"maps"
	"math"
	"strings"

	"iec61131-go/internal/engine"
	"iec61131-go/internal/mongoio"
	"iec61131-go/internal/project"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jstags"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Diagnostic tag addresses and their tag types.
var Diagnostics = []struct{ Address, Type, Desc string }{
	{"$running", "digital", "PLC running (leading, run mode, inputs read)"},
	{"$faulting", "digital", "PLC logic fault"},
	{"$leading", "digital", "PLC scanning on this node"},
	{"$scanCount", "analog", "Scans since start"},
	{"$scanAvgMs", "analog", "Average scan time (ms)"},
	{"$scanMaxMs", "analog", "Maximum scan time (ms)"},
	{"$readMs", "analog", "Last input read time (ms)"},
	{"$execUs", "analog", "Last logic execution time (us)"},
	{"$writeMs", "analog", "Last output write time (ms)"},
	{"$lateScans", "analog", "Late scans"},
	{"$overruns", "analog", "Scan overruns"},
	{"$ioErrors", "analog", "Input read errors"},
	{"$logicErrors", "analog", "Logic errors"},
	{"$divZero", "analog", "Divisions by zero"},
	{"$inputsBad", "analog", "Inputs not good"},
	{"$deployedVersion", "analog", "Deployed project version"},
}

// Request describes what one connection needs.
type Request struct {
	ConnNumber int
	ConnName   string
	Analysis   *engine.Analysis
	// Skip are variables (lower-case) that get no supervised tag: inputs,
	// quality variables, command-output feedback.
	Skip map[string]bool
	// Setpoints are the operator-writable variables that need a command tag.
	Setpoints []string
	// Specs are the project's tags section; Methods get a command tag each.
	Specs   []project.TagSpec
	Methods []project.Method
	// Existing tags of the connection.
	Supervised, Commands []mongoio.ConnTag
}

func (r Request) spec(path string) *project.TagSpec {
	for i := range r.Specs {
		if strings.EqualFold(r.Specs[i].Variable, path) {
			return &r.Specs[i]
		}
	}
	return nil
}

// MethodTagType is the tag type of a method's command tag: digital without
// arguments, else the type of the first argument.
func MethodTagType(a *engine.Analysis, m project.Method) string {
	if len(m.Args) == 0 {
		return "digital"
	}
	if v, ok := a.Var(m.Args[0]); ok {
		if t := TagType(v.Kind); t != "" && t != "json" {
			return t
		}
	}
	return "analog"
}

// Plan lists the tags to create: supervised variables, setpoint command
// tags and diagnostics. It is pure, for tests.
type Plan struct {
	Supervised []NewTag
	Commands   []NewTag
}

// NewTag is one tag to create.
type NewTag struct {
	Name, Address, Type, Description string
	Spec                             *project.TagSpec
	// Feedback is the variable whose supervised tag a command tag links to
	// (default: the variable it writes).
	Feedback string
}

// TagType is the realtimeData type of a variable kind; "" when the kind has none.
func TagType(k engine.Kind) string {
	switch k {
	case engine.KindBool:
		return "digital"
	case engine.KindInt, engine.KindReal, engine.KindTime:
		return "analog"
	case engine.KindString:
		return "string"
	case engine.KindStruct, engine.KindArray:
		return "json"
	}
	return ""
}

// MakePlan decides which tags are missing.
func MakePlan(r Request) Plan {
	have := map[string]bool{}
	for _, t := range r.Supervised {
		have[strings.ToLower(t.Address)] = true
	}
	haveCmd := map[string]bool{}
	for _, t := range r.Commands {
		haveCmd[strings.ToLower(t.Address)] = true
	}
	var p Plan
	for _, name := range r.Analysis.VarNames() {
		v, _ := r.Analysis.Var(name)
		k := strings.ToLower(name)
		typ := TagType(v.Kind)
		if r.Skip[k] || typ == "" || have[k] {
			continue
		}
		p.Supervised = append(p.Supervised, r.newSupervised(v.Name, typ, v.TypeName))
		have[k] = true
	}
	// members and elements a tags entry names
	for _, sp := range r.Specs {
		k := strings.ToLower(sp.Variable)
		if have[k] || !strings.ContainsAny(sp.Variable, ".[") || r.Skip[strings.ToLower(project.RootName(sp.Variable))] {
			continue
		}
		kind, typeName, ok := r.Analysis.PathType(sp.Variable)
		typ := TagType(kind)
		if !ok || typ == "" {
			continue
		}
		p.Supervised = append(p.Supervised, r.newSupervised(sp.Variable, typ, typeName))
		have[k] = true
	}
	for _, m := range r.Methods {
		addr := project.MethodAddressPrefix + m.Name
		if haveCmd[strings.ToLower(addr)] {
			continue
		}
		desc := m.Description
		if desc == "" {
			desc = m.Name + " (method)"
		}
		fb := m.Busy
		if fb == "" {
			fb = m.Done
		}
		p.Commands = append(p.Commands, NewTag{Name: r.ConnName + "." + m.Name, Address: addr,
			Type: MethodTagType(r.Analysis, m), Description: desc, Feedback: fb})
	}
	for _, sp := range r.Setpoints {
		v, ok := r.Analysis.Var(sp)
		if !ok || haveCmd[strings.ToLower(sp)] {
			continue
		}
		typ := TagType(v.Kind)
		if typ == "" || typ == "json" {
			continue
		}
		p.Commands = append(p.Commands, NewTag{Name: r.ConnName + "." + v.Name + ".CMD", Address: v.Name, Type: typ, Description: v.Name + " (" + v.TypeName + ") command"})
	}
	for _, d := range Diagnostics {
		if !have[strings.ToLower(d.Address)] {
			p.Supervised = append(p.Supervised, NewTag{Name: r.ConnName + "." + d.Address, Address: d.Address, Type: d.Type, Description: d.Desc})
		}
	}
	return p
}

func (r Request) newSupervised(path, typ, typeName string) NewTag {
	t := NewTag{Name: r.ConnName + "." + path, Address: path, Type: typ, Description: path + " (" + typeName + ")"}
	if sp := r.spec(path); sp != nil {
		t.Spec = sp
		if n := strings.TrimSpace(sp.Tag); n != "" {
			t.Name = n
		}
	}
	return t
}

// SpecFields are the realtimeData fields a tags entry declares, for a tag
// of type tagType whose description without groups defaults to defDesc.
func SpecFields(sp *project.TagSpec, connName, tagType, defDesc string) bson.M {
	f := bson.M{}
	if n := strings.TrimSpace(sp.Tag); n != "" {
		f["tag"] = n
	}
	if sp.Description != "" || sp.Group1 != "" || sp.Group2 != "" || sp.Group3 != "" {
		g1 := sp.Group1
		if g1 == "" {
			g1 = connName
		}
		desc := sp.Description
		if desc == "" {
			desc = defDesc
		}
		var parts []string
		for _, x := range []string{g1, sp.Group2, sp.Group3, desc} {
			if x != "" {
				parts = append(parts, x)
			}
		}
		f["group1"], f["group2"], f["group3"] = g1, sp.Group2, sp.Group3
		f["ungroupedDescription"], f["description"] = desc, strings.Join(parts, "~")
	}
	if sp.Unit != "" {
		f["unit"] = sp.Unit
	}
	if sp.Priority != nil {
		f["priority"] = *sp.Priority
	}
	if sp.StateTextTrue != "" {
		f["stateTextTrue"] = sp.StateTextTrue
	}
	if sp.StateTextFalse != "" {
		f["stateTextFalse"] = sp.StateTextFalse
	}
	if sp.Historize != nil {
		f["historianPeriod"] = 0.0
		if !*sp.Historize {
			f["historianPeriod"] = -1.0
		}
	}
	a := sp.Alarm
	switch {
	case a == nil:
	case tagType == "analog" && a.Analog():
		lim := func(p *float64, def float64) float64 {
			if p == nil {
				return def
			}
			return *p
		}
		f["hiLimit"], f["hihiLimit"], f["hihihiLimit"] = lim(a.Hi, math.MaxFloat64), lim(a.HiHi, math.MaxFloat64), lim(a.HiHiHi, math.MaxFloat64)
		f["loLimit"], f["loloLimit"], f["lololoLimit"] = lim(a.Lo, -math.MaxFloat64), lim(a.LoLo, -math.MaxFloat64), lim(a.LoLoLo, -math.MaxFloat64)
		f["hysteresis"] = lim(a.Hysteresis, 0)
		f["alarmDisabled"] = false
	case tagType == "digital" && !a.Analog():
		// the data processor lists every digital change unless alarms are
		// disabled; alarmState only decides whether the entry is active
		f["alarmDisabled"] = a.State == project.AlarmNone
		state := map[string]float64{project.AlarmNone: -1, project.AlarmOn: 1, project.AlarmOff: 0,
			project.AlarmChange: 2, project.AlarmRising: 3}[a.State]
		f["alarmState"] = state
		f["isEvent"] = a.State == project.AlarmRising
		alarmText, normalText := "eventTextTrue", "eventTextFalse"
		if a.State == project.AlarmOff {
			alarmText, normalText = normalText, alarmText
		}
		if a.Text != "" {
			f[alarmText] = a.Text
		}
		if a.NormalText != "" {
			f[normalText] = a.NormalText
		}
	}
	return f
}

// ApplySpecs writes the declared properties of the tags entries to the
// existing tags of the connection, and the description of method command
// tags. A rename to a name another tag has is logged and skipped. It
// returns how many tags it changed.
func ApplySpecs(ctx context.Context, rt *mongo.Collection, r Request) int {
	changed := 0
	update := func(id any, tag string, f bson.M) {
		if len(f) == 0 {
			return
		}
		res, err := rt.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": f})
		switch {
		case mongo.IsDuplicateKeyError(err):
			jslog.Log(jslog.LevelBasic, "Auto tags - %s: tag name %v exists, properties not applied", tag, f["tag"])
		case err != nil:
			jslog.Log(jslog.LevelBasic, "Auto tags - %s: %v", tag, err)
		case res.ModifiedCount > 0:
			changed++
		}
	}
	for _, t := range r.Supervised {
		sp := r.spec(t.Address)
		if sp == nil {
			continue
		}
		def := t.Address
		if kind, typeName, ok := r.Analysis.PathType(t.Address); ok && kind != engine.KindOther {
			def += " (" + typeName + ")"
		}
		update(t.ID, t.Tag, SpecFields(sp, r.ConnName, t.Type, def))
	}
	for _, t := range r.Commands {
		name, ok := strings.CutPrefix(t.Address, project.MethodAddressPrefix)
		if !ok {
			continue
		}
		for _, m := range r.Methods {
			if strings.EqualFold(m.Name, name) && m.Description != "" {
				update(t.ID, t.Tag, bson.M{"ungroupedDescription": m.Description, "description": r.ConnName + "~" + m.Description})
			}
		}
	}
	return changed
}

// Create inserts the planned tags, linking each command tag with the
// supervised tag of its variable. It returns how many tags it created.
func Create(ctx context.Context, rt *mongo.Collection, r Request, invalidDetectS float64) (int, error) {
	p := MakePlan(r)
	if len(p.Supervised)+len(p.Commands) == 0 {
		return 0, nil
	}
	var keys jstags.KeyAllocator
	created := 0
	supIDs := map[string]any{}
	for _, t := range r.Supervised {
		supIDs[strings.ToLower(t.Address)] = t.ID
	}
	for _, t := range p.Supervised {
		id := keys.Next(ctx, rt, r.ConnNumber)
		if id >= keys.Top(r.ConnNumber) {
			return created, fmt.Errorf("connection %d: no free tag key", r.ConnNumber)
		}
		doc := tagDoc(r, t, id, "supervised", invalidDetectS)
		ok, err := insert(ctx, rt, doc)
		if err != nil {
			return created, err
		}
		if ok {
			supIDs[strings.ToLower(t.Address)] = id
			created++
		}
	}
	for _, t := range p.Commands {
		id := keys.Next(ctx, rt, r.ConnNumber)
		if id >= keys.Top(r.ConnNumber) {
			return created, fmt.Errorf("connection %d: no free tag key", r.ConnNumber)
		}
		doc := tagDoc(r, t, id, "command", 0)
		fb := t.Address
		if t.Feedback != "" || strings.HasPrefix(t.Address, project.MethodAddressPrefix) {
			fb = t.Feedback
		}
		sup, linked := supIDs[strings.ToLower(fb)]
		linked = linked && fb != ""
		if linked {
			doc["supervisedOfCommand"] = sup
		}
		ok, err := insert(ctx, rt, doc)
		if err != nil {
			return created, err
		}
		if ok {
			created++
			// link back only to a command tag that exists
			if linked {
				_, _ = rt.UpdateOne(ctx, bson.M{"_id": sup}, bson.M{"$set": bson.M{"commandOfSupervised": id}})
			}
		}
	}
	return created, nil
}

// insert adds a tag; false when a tag of that name exists elsewhere
// (another connection), which is kept.
func insert(ctx context.Context, rt *mongo.Collection, doc bson.M) (bool, error) {
	_, err := rt.InsertOne(ctx, doc)
	if mongo.IsDuplicateKeyError(err) {
		jslog.Log(jslog.LevelBasic, "Auto tags - tag %v exists, not created", doc["tag"])
		return false, nil
	}
	return err == nil, err
}

// tagDoc builds a new tag; invalidDetectS is its invalidDetectTimeout in seconds.
func tagDoc(r Request, t NewTag, id float64, origin string, invalidDetectS float64) bson.M {
	doc := jstags.BaseDoc()
	maps.Copy(doc, bson.M{
		"_id":                            id,
		"tag":                            t.Name,
		"type":                           t.Type,
		"origin":                         origin,
		"description":                    r.ConnName + "~" + t.Description,
		"ungroupedDescription":           t.Description,
		"group1":                         r.ConnName,
		"group2":                         "",
		"group3":                         "",
		"protocolSourceConnectionNumber": float64(r.ConnNumber),
		"protocolSourceCommonAddress":    "",
		"protocolSourceObjectAddress":    t.Address,
		"protocolSourceASDU":             "",
		"protocolSourceCommandDuration":  0.0,
		"protocolSourceCommandUseSBO":    false,
		"alarmState":                     -1.0,
		"stateTextFalse":                 "",
		"stateTextTrue":                  "",
		"eventTextFalse":                 "",
		"eventTextTrue":                  "",
		"value":                          0.0,
		"valueString":                    "",
		"valueJson":                      nil,
		"commandOfSupervised":            0.0,
		"supervisedOfCommand":            0.0,
		"invalid":                        true,
		"invalidDetectTimeout":           invalidDetectS,
		"protocolDestinations":           bson.A{},
		"timeTag":                        jsmongo.Now(),
	})
	if t.Type == "digital" {
		doc["stateTextTrue"], doc["stateTextFalse"] = "TRUE", "FALSE"
	}
	if origin == "command" {
		doc["invalid"] = false
		doc["invalidDetectTimeout"] = 0.0
	}
	if t.Spec != nil {
		maps.Copy(doc, SpecFields(t.Spec, r.ConnName, t.Type, t.Description))
	}
	return doc
}
