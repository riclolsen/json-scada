/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package project

import (
	"strings"
	"testing"
)

func f(x float64) *float64 { return &x }

func base() *Project {
	return &Project{Name: "p", MainTask: Task{Program: "main.st", ScanMs: 100},
		Sources: []Source{{Name: "main.st", Text: "PROGRAM Main END_PROGRAM"}},
		Inputs:  []Input{{Variable: "In1", Tag: "X"}}}
}

func TestValidateTagsAndMethods(t *testing.T) {
	p := base()
	p.Tags = []TagSpec{
		{Variable: "Level", Tag: "T.LEVEL", Alarm: &Alarm{Hi: f(80), Lo: f(5)}},
		{Variable: "Alarm1", Alarm: &Alarm{}},
	}
	p.Methods = []Method{{Name: "Clean", Execute: "Exec", Args: []string{"A"}, Done: "Done"}}
	p.Normalize()
	if errs := p.Validate(); len(errs) != 0 {
		t.Fatalf("valid project: %v", errs)
	}
	if p.Tags[1].Alarm.State != AlarmOn || p.Methods[0].TimeoutMs != DefaultMethodTimeoutMs {
		t.Fatalf("defaults: %+v %+v", p.Tags[1].Alarm, p.Methods[0])
	}
	h := p.Hash()
	p.Tags = nil
	p.Methods = nil
	if p.Hash() == h {
		t.Fatal("tags and methods must change the hash")
	}
	empty := base()
	empty.Normalize()
	empty.Tags, empty.Methods = []TagSpec{}, []Method{}
	if empty.Hash() != p.Hash() {
		t.Fatal("empty tags and methods must not change the hash")
	}

	bad := base()
	bad.Tags = []TagSpec{
		{Variable: "In1"},
		{Variable: "X", Tag: "A"}, {Variable: "Y", Tag: "a"},
		{Variable: "Z", Priority: f(12)},
		{Variable: "W", Alarm: &Alarm{State: "maybe"}},
		{Variable: "V", Alarm: &Alarm{State: "on", Hi: f(1)}},
		{Variable: "U", Alarm: &Alarm{Hi: f(1), HiHi: f(0)}},
	}
	bad.Methods = []Method{
		{Name: "1bad", Execute: "E"},
		{Name: "M", Execute: "In1", TimeoutMs: 10},
		{Name: "m", Execute: "E2", Args: []string{"E2"}},
	}
	bad.Normalize()
	got := ""
	for _, e := range bad.Validate() {
		got += e.Error() + "\n"
	}
	for _, want := range []string{"is an input (inputs get no tag)", `tag name "a" used more than once`, "priority 12",
		`unknown alarm state "maybe"`, "either a digital state or analog limits", "must not decrease",
		`method "1bad": the name`, `execute "In1" is an input`, "timeoutMs 10", `duplicate method name "m"`, `variable "E2" used twice`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestHashEmptyListsEqualMissing(t *testing.T) {
	a := &Project{Name: "p", MainTask: Task{Program: "main.st"}, Sources: []Source{{Name: "main.st", Text: "x"}}}
	b := *a
	b.Tasks, b.Inputs, b.State, b.CommandOutputs = []Task{}, []Input{}, []StateVar{}, []CommandOutput{}
	if a.Hash() != b.Hash() {
		t.Fatal("empty and missing lists hash differently")
	}
}
