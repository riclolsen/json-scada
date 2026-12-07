/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package autotag

import (
	"math"
	"testing"

	"iec61131-go/internal/engine"
	"iec61131-go/internal/mongoio"
	"iec61131-go/internal/project"
)

func TestPlanWithSpecsAndMethods(t *testing.T) {
	p, err := project.LoadDir("../../examples/tank_cleaning")
	if err != nil {
		t.Fatal(err)
	}
	a := engine.Analyze(p)
	if !a.OK() {
		t.Fatal(a.Diagnostics)
	}
	r := Request{ConnNumber: 1, ConnName: "PLC", Analysis: a, Skip: map[string]bool{}, Specs: p.Tags, Methods: p.Methods,
		Commands: []mongoio.ConnTag{}}
	plan := MakePlan(r)
	byAddr := map[string]NewTag{}
	for _, nt := range plan.Supervised {
		byAddr[nt.Address] = nt
	}
	if nt := byAddr["Tank.Level"]; nt.Name != "TANK1.LEVEL" || nt.Type != "analog" || nt.Spec == nil {
		t.Fatalf("member tag: %+v", nt)
	}
	if nt := byAddr["HighLevel"]; nt.Name != "TANK1.HIGH" || nt.Type != "digital" {
		t.Fatalf("renamed tag: %+v", nt)
	}
	if nt := byAddr["Tank"]; nt.Name != "PLC.Tank" || nt.Type != "json" {
		t.Fatalf("default tag: %+v", nt)
	}
	if len(plan.Commands) != 1 || plan.Commands[0].Name != "PLC.Clean" || plan.Commands[0].Address != "method:Clean" ||
		plan.Commands[0].Type != "analog" {
		t.Fatalf("method command tag: %+v", plan.Commands)
	}
	// an existing method tag is not planned again
	r.Commands = []mongoio.ConnTag{{Address: "method:clean"}}
	if n := len(MakePlan(r).Commands); n != 0 {
		t.Fatalf("existing method tag planned again: %d", n)
	}
}

func TestSpecFields(t *testing.T) {
	hi, lo, prio := 80.0, 5.0, 2.0
	f := SpecFields(&project.TagSpec{Tag: "T", Description: "Level", Group1: "G", Unit: "%", Priority: &prio,
		Alarm: &project.Alarm{Hi: &hi, Lo: &lo}}, "PLC", "analog", "x")
	if f["tag"] != "T" || f["description"] != "G~Level" || f["group1"] != "G" || f["unit"] != "%" || f["priority"] != 2.0 ||
		f["hiLimit"] != 80.0 || f["loLimit"] != 5.0 || f["hihiLimit"] != math.MaxFloat64 || f["hysteresis"] != 0.0 {
		t.Fatalf("analog: %v", f)
	}
	no := false
	f = SpecFields(&project.TagSpec{Historize: &no, Alarm: &project.Alarm{State: "off", Text: "Lost", NormalText: "Back"}}, "PLC", "digital", "x")
	if f["alarmState"] != 0.0 || f["eventTextFalse"] != "Lost" || f["eventTextTrue"] != "Back" || f["historianPeriod"] != -1.0 {
		t.Fatalf("digital off: %v", f)
	}
	if _, has := f["description"]; has {
		t.Fatal("description written without description or groups")
	}
	f = SpecFields(&project.TagSpec{Alarm: &project.Alarm{State: "rising"}}, "PLC", "digital", "x")
	if f["alarmState"] != 3.0 || f["isEvent"] != true || f["alarmDisabled"] != false {
		t.Fatalf("digital rising: %v", f)
	}
	f = SpecFields(&project.TagSpec{Alarm: &project.Alarm{State: "none"}}, "PLC", "digital", "x")
	if f["alarmState"] != -1.0 || f["alarmDisabled"] != true {
		t.Fatalf("digital none: %v", f)
	}
	// limits on a digital tag (a member whose type changed) are not written
	if f = SpecFields(&project.TagSpec{Alarm: &project.Alarm{Hi: &hi}}, "PLC", "digital", "x"); len(f) != 0 {
		t.Fatalf("limits on digital: %v", f)
	}
}
