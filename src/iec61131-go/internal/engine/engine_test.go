/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package engine

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"iec61131-go/internal/project"

	nio "github.com/joyautomation/nautilus/io"
)

const libTypes = `TYPE Motor : STRUCT Speed : REAL; Run : BOOL; END_STRUCT; END_TYPE`

const mainST = `PROGRAM Main
VAR_EXTERNAL
  Level : REAL; Level_Bad : BOOL; StartLvl : REAL;
  PumpRun : BOOL; P1 : Motor; Starts : DINT;
END_VAR
VAR t : TON; edge : R_TRIG; END_VAR
t(IN := (Level > StartLvl) AND NOT Level_Bad, PT := T#100MS);
PumpRun := t.Q;
edge(CLK := PumpRun);
IF edge.Q THEN Starts := Starts + 1; END_IF;
P1.Run := PumpRun;
P1.Speed := Level * 2.0;
END_PROGRAM`

const interlockLD = `PROGRAM Interlocks
VAR_EXTERNAL
  PumpRun : BOOL;
  Lamp : BOOL;
END_VAR
LD
  RUNG lamp
    PumpRun ( Lamp )
END_LD
END_PROGRAM
`

func testProject() *project.Project {
	p := &project.Project{
		Name:     "t",
		MainTask: project.Task{Program: "main.st", ScanMs: 20},
		Tasks:    []project.Task{{Name: "interlocks", Program: "interlocks.ld", ScanMs: 20}},
		Sources: []project.Source{
			{Name: "types.st", Text: libTypes},
			{Name: "main.st", Text: mainST},
			{Name: "interlocks.ld", Text: interlockLD},
		},
		State: []project.StateVar{{Variable: "Starts", Init: 0, Retain: true}},
	}
	p.Normalize()
	return p
}

// memDriver records every WriteOutputs call.
type memDriver struct {
	mu     sync.Mutex
	in     nio.Values
	writes []nio.Values
}

func (d *memDriver) ReadInputs() (nio.Values, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := nio.Values{}
	for k, v := range d.in {
		out[k] = v
	}
	return out, nil
}

func (d *memDriver) WriteOutputs(v nio.Values) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	c := nio.Values{}
	for k, x := range v {
		c[k] = x
	}
	d.writes = append(d.writes, c)
	return nil
}

func (d *memDriver) set(k string, v any) {
	d.mu.Lock()
	d.in[k] = v
	d.mu.Unlock()
}

func (d *memDriver) last() nio.Values {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.writes) == 0 {
		return nil
	}
	return d.writes[len(d.writes)-1]
}

func TestAnalyzeVarsAndLanguages(t *testing.T) {
	a := Analyze(testProject())
	if !a.OK() {
		t.Fatalf("diagnostics: %v", a.Diagnostics)
	}
	want := map[string]Kind{"level": KindReal, "level_bad": KindBool, "pumprun": KindBool, "p1": KindStruct, "starts": KindInt, "lamp": KindBool, "startlvl": KindReal}
	for k, kind := range want {
		v, ok := a.Vars[k]
		if !ok {
			t.Fatalf("missing var %s; have %v", k, a.VarNames())
		}
		if v.Kind != kind {
			t.Errorf("%s kind %v want %v", k, v.Kind, kind)
		}
	}
	if v := a.Vars["pumprun"]; len(v.Tasks) != 2 {
		t.Errorf("PumpRun tasks %v, want main and interlocks", v.Tasks)
	}
	if a.Vars["p1"].TypeName != "Motor" {
		t.Errorf("P1 type %q", a.Vars["p1"].TypeName)
	}
}

func TestAnalyzeLocatesErrors(t *testing.T) {
	p := testProject()
	p.Sources[1].Text = strings.Replace(mainST, "PumpRun := t.Q;", "PumpRun := t.Q +;", 1)
	a := Analyze(p)
	if a.OK() {
		t.Fatal("expected an error")
	}
	d := a.Diagnostics[0]
	if d.Source != "main.st" || d.Line != 8 {
		t.Fatalf("diagnostic %+v, want main.st line 8", d)
	}
}

func TestAnalyzeTypeConflict(t *testing.T) {
	p := testProject()
	p.Sources[2].Text = strings.Replace(interlockLD, "Lamp : BOOL;", "Lamp : BOOL; Level : INT;", 1)
	if a := Analyze(p); a.OK() {
		t.Fatal("expected a type conflict between tasks")
	}
}

func TestBuildRunWriteRead(t *testing.T) {
	a := Analyze(testProject())
	if !a.OK() {
		t.Fatal(a.Diagnostics)
	}
	d := &memDriver{in: nio.Values{"Level": 10.0, "Level_Bad": false}}
	r, diags, err := Build(Options{
		Analysis: a, Driver: d,
		Binding: Binding{
			Inputs:    []string{"Level", "Level_Bad", "NotUsed"},
			Outputs:   []string{"PumpRun", "P1.Speed", "Lamp", "StartLvl"},
			Setpoints: map[string]any{"StartLvl": 40.0},
		},
	})
	if err != nil {
		t.Fatalf("build: %v %v", err, diags)
	}
	if len(diags) != 1 || !strings.Contains(diags[0].Message, "NotUsed") {
		t.Errorf("want one warning for NotUsed, got %v", diags)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	waitFor(t, func() bool { return r.Scans() > 3 })
	if v, _ := r.Read("PumpRun"); v != false {
		t.Fatalf("PumpRun %v before level rises", v)
	}
	d.set("Level", 50.0)
	waitFor(t, func() bool { v, _ := r.Read("Lamp"); return v == true })
	if v, _ := r.Read("Starts"); v != int64(1) {
		t.Errorf("Starts %v want 1", v)
	}
	if v, _ := r.Read("P1.Speed"); v != 100.0 {
		t.Errorf("P1.Speed %v want 100", v)
	}
	// operator raises the setpoint above the level: the pump stops
	if err := r.Write("StartLvl", 60.0, "user:test"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { v, _ := r.Read("PumpRun"); return v == false })
	waitFor(t, func() bool { l := d.last(); return l != nil && l["StartLvl"] == 60.0 })
	if role, _, _ := r.RoleOf("P1.Speed"); role != RoleOutput {
		t.Errorf("P1 role %v", role)
	}
	if role, _, _ := r.RoleOf("startlvl"); role != RoleSetpoint {
		t.Errorf("StartLvl role %v", role)
	}
	if s := r.Stats(); s.LogicErrors != 0 {
		t.Errorf("logic errors: %+v", s)
	}
}

func TestBuildRejectsBadBinding(t *testing.T) {
	a := Analyze(testProject())
	_, _, err := Build(Options{Analysis: a, Driver: &memDriver{in: nio.Values{}},
		Binding: Binding{Inputs: []string{"P1"}}})
	if err == nil {
		t.Fatal("a struct input must be refused")
	}
	_, _, err = Build(Options{Analysis: a, Driver: &memDriver{in: nio.Values{}},
		Binding: Binding{Inputs: []string{"PumpRun"}, Outputs: []string{"PumpRun"}}})
	if err == nil {
		t.Fatal("a variable bound as input and output must be refused")
	}
}

func TestLeaderGate(t *testing.T) {
	a := Analyze(testProject())
	var mu sync.Mutex
	leader := false
	r, _, err := Build(Options{Analysis: a, Driver: &memDriver{in: nio.Values{}},
		Leader: func() bool { mu.Lock(); defer mu.Unlock(); return leader }})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	time.Sleep(150 * time.Millisecond)
	if n := r.Scans(); n != 0 {
		t.Fatalf("standby scanned %d times", n)
	}
	mu.Lock()
	leader = true
	mu.Unlock()
	waitFor(t, func() bool { return r.Scans() > 2 })
}

func TestCoerce(t *testing.T) {
	cases := []struct {
		k    Kind
		bits int
		in   any
		want any
		err  bool
	}{
		{KindBool, 0, 1.0, true, false},
		{KindBool, 0, 0.0, false, false},
		{KindBool, 0, "on", true, false},
		{KindBool, 0, "x", false, true},
		{KindInt, 16, 2.5, int64(3), false},
		{KindInt, 16, -2.5, int64(-3), false},
		{KindInt, 16, 40000.0, int64(32767), true},
		{KindInt, 32, "12", int64(12), false},
		{KindReal, 0, int32(4), 4.0, false},
		{KindReal, 0, "1.5", 1.5, false},
		{KindReal, 0, true, 1.0, false},
		{KindString, 0, 2.0, "2", false},
		{KindString, 0, "abc", "abc", false},
	}
	for _, c := range cases {
		got, err := CoerceKind(c.k, c.bits, c.in)
		if (err != nil) != c.err || got != c.want {
			t.Errorf("CoerceKind(%v,%d,%v) = %v,%v want %v,err=%v", c.k, c.bits, c.in, got, err, c.want, c.err)
		}
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}
