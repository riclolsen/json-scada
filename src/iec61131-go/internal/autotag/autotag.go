/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package autotag creates the realtimeData tags a PLC connection publishes
// and missing from the database: one supervised tag per program variable
// the driver does not read, a command tag per operator-writable variable,
// and the diagnostic tags. Tags are never renamed or deleted.
package autotag

import (
	"context"
	"fmt"
	"maps"
	"math"
	"strings"

	"iec61131-go/internal/engine"
	"iec61131-go/internal/mongoio"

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
	// Existing tags of the connection.
	Supervised, Commands []mongoio.ConnTag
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
		p.Supervised = append(p.Supervised, NewTag{Name: r.ConnName + "." + v.Name, Address: v.Name, Type: typ, Description: v.Name + " (" + v.TypeName + ")"})
		have[k] = true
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

// Create inserts the planned tags, linking each command tag with the
// supervised tag of its variable. It returns how many tags it created.
func Create(ctx context.Context, rt *mongo.Collection, r Request, invalidDetectMs float64) (int, error) {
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
		timeout := invalidDetectMs
		if strings.HasPrefix(t.Address, "$") {
			timeout = math.Max(60000, invalidDetectMs)
		}
		doc := tagDoc(r, t, id, "supervised", timeout)
		if err := insert(ctx, rt, doc); err != nil {
			return created, err
		}
		supIDs[strings.ToLower(t.Address)] = id
		created++
	}
	for _, t := range p.Commands {
		id := keys.Next(ctx, rt, r.ConnNumber)
		if id >= keys.Top(r.ConnNumber) {
			return created, fmt.Errorf("connection %d: no free tag key", r.ConnNumber)
		}
		doc := tagDoc(r, t, id, "command", 0)
		if sup, ok := supIDs[strings.ToLower(t.Address)]; ok {
			doc["supervisedOfCommand"] = sup
			_, _ = rt.UpdateOne(ctx, bson.M{"_id": sup}, bson.M{"$set": bson.M{"commandOfSupervised": id}})
		}
		if err := insert(ctx, rt, doc); err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}

func insert(ctx context.Context, rt *mongo.Collection, doc bson.M) error {
	_, err := rt.InsertOne(ctx, doc)
	if mongo.IsDuplicateKeyError(err) {
		// a tag of that name exists elsewhere (another connection): keep it
		jslog.Log(jslog.LevelBasic, "Auto tags - tag %v exists, not created", doc["tag"])
		return nil
	}
	return err
}

func tagDoc(r Request, t NewTag, id float64, origin string, invalidDetectMs float64) bson.M {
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
		"invalidDetectTimeout":           invalidDetectMs,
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
	return doc
}
