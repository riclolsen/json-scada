/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package engine

import (
	"strings"
	"testing"

	"iec61131-go/internal/project"
)

func fp(x float64) *float64 { return &x }

func TestAnalyzeTankCleaningExample(t *testing.T) {
	p, err := project.LoadDir("../../examples/tank_cleaning")
	if err != nil {
		t.Fatal(err)
	}
	a := Analyze(p)
	if !a.OK() {
		t.Fatalf("example does not compile: %v", a.Diagnostics)
	}
	for path, want := range map[string]Kind{"Tank.Level": KindReal, "Tank.Draining": KindBool, "Tank": KindStruct, "Clean_Seconds": KindInt} {
		if k, _, ok := a.PathType(path); !ok || k != want {
			t.Errorf("PathType(%s) = %v %v, want %v", path, k, ok, want)
		}
	}
	if _, _, ok := a.PathType("Tank.Nope"); ok {
		t.Error("unknown member resolved")
	}
}

func TestAnalyzeTagAndMethodTypes(t *testing.T) {
	src := `PROGRAM Main
VAR_EXTERNAL
    R : REAL; B : BOOL; I : DINT; S : STRING;
END_VAR
    R := R + 1.0;
END_PROGRAM`
	p := &project.Project{Name: "p", MainTask: project.Task{Program: "main.st", ScanMs: 100},
		Sources: []project.Source{{Name: "main.st", Text: src}},
		Tags: []project.TagSpec{
			{Variable: "R", Alarm: &project.Alarm{State: "on"}},
			{Variable: "B", Alarm: &project.Alarm{Hi: fp(1)}},
			{Variable: "Missing"},
			{Variable: "R.X"},
		},
		Methods: []project.Method{
			{Name: "M1", Execute: "I", Done: "S"},
			{Name: "R", Execute: "B"},
			{Name: "M3", Execute: "B", Args: []string{"Nope"}},
		},
	}
	p.Normalize()
	a := Analyze(p)
	got := ""
	for _, d := range a.Diagnostics {
		got += d.Message + "\n"
	}
	for _, want := range []string{
		`tag of "R": a digital alarm state needs a BOOL variable`,
		`tag of "B": alarm limits need a numeric variable`,
		`tag of "Missing": not a global variable`,
		`tag of "R.X": REAL has no member`,
		`method "M1": execute "I" must be BOOL`,
		`method "M1": done "S" must be BOOL`,
		`method "R": a global variable has the same name`,
		`method "M3": arg "Nope" is not a global variable`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

// TestAnalyzeLevelControlExample keeps the examples/level_control demo (its
// display svg/plc_level_control.svg binds these tags) valid and compiling.
func TestAnalyzeLevelControlExample(t *testing.T) {
	p, err := project.LoadDir("../../examples/level_control")
	if err != nil {
		t.Fatal(err)
	}
	if errs := p.Validate(); len(errs) > 0 {
		t.Fatalf("example is not valid: %v", errs)
	}
	a := Analyze(p)
	if !a.OK() {
		t.Fatalf("example does not compile: %v", a.Diagnostics)
	}
	if len(p.Tags) == 0 || len(p.Methods) != 2 {
		t.Fatalf("tags %d, methods %d", len(p.Tags), len(p.Methods))
	}
}
