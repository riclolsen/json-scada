/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package engine

import (
	"errors"
	"math"
	"strings"
	"testing"

	"iec61131-go/internal/project"
)

// 2^63 is past the int64 range: it clamps to MaxInt64 instead of wrapping.
func TestCoerceClampsAtInt64Top(t *testing.T) {
	v, err := CoerceKind(KindInt, 64, math.Ldexp(1, 63))
	if !errors.Is(err, ErrClamped) || v != int64(math.MaxInt64) {
		t.Fatalf("got %v, %v; want MaxInt64, ErrClamped", v, err)
	}
}

// check reports a state init that does not fit and an unknown command
// output variable, which otherwise fail only when the driver builds.
func TestAnalyzeStateInitAndCommandOutputs(t *testing.T) {
	src := `PROGRAM Main
VAR_EXTERNAL
    R : REAL; B : BOOL;
END_VAR
    R := R + 1.0;
END_PROGRAM`
	p := &project.Project{Name: "p", MainTask: project.Task{Program: "main.st", ScanMs: 100},
		Sources:        []project.Source{{Name: "main.st", Text: src}},
		State:          []project.StateVar{{Variable: "R", Init: "abc"}},
		CommandOutputs: []project.CommandOutput{{Variable: "B", CommandTag: "T1"}, {Variable: "Nope", CommandTag: "T2"}},
	}
	p.Normalize()
	a := Analyze(p)
	var msgs []string
	for _, d := range a.Diagnostics {
		msgs = append(msgs, d.Message)
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{`state variable "R" init`, `command output "Nope"`} {
		if !strings.Contains(all, want) {
			t.Errorf("diagnostics lack %q:\n%s", want, all)
		}
	}
	if strings.Contains(all, `command output "B"`) {
		t.Errorf("a valid command output was reported:\n%s", all)
	}
}
