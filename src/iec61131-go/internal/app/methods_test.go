/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package app

import (
	"strings"
	"testing"

	"iec61131-go/internal/engine"
	"iec61131-go/internal/project"

	"github.com/riclolsen/json-scada/src/go-common/jscommands"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestMethodArgs(t *testing.T) {
	p, err := project.LoadDir("../../examples/tank_cleaning")
	if err != nil {
		t.Fatal(err)
	}
	a := engine.Analyze(p)
	if !a.OK() {
		t.Fatal(a.Diagnostics)
	}
	m := findMethod(p, "clean")
	if m == nil {
		t.Fatal("method not found case-insensitively")
	}
	args := func(doc bson.M) ([]string, []any, string) {
		return methodArgs(m, jscommands.FieldsFromDoc(doc), doc, a)
	}
	paths, vals, r := args(bson.M{"value": 25.0})
	if r != "" || len(paths) != 1 || paths[0] != "Clean_Seconds" || vals[0] != int64(25) {
		t.Fatalf("plain value: %v %v %q", paths, vals, r)
	}
	paths, vals, r = args(bson.M{"value": 0.0, "valueString": `{"clean_seconds": 5, "Clean_Rinse": true}`})
	if r != "" || len(paths) != 2 {
		t.Fatalf("json: %v %v %q", paths, vals, r)
	}
	for _, c := range []struct {
		doc  bson.M
		want string
	}{
		{bson.M{"valueString": `{"Nope": 1}`}, `unknown argument "Nope"`},
		{bson.M{"valueString": `{"Clean_Seconds": 1e12}`}, "out of range"},
		{bson.M{"valueString": `{bad`}, "not a JSON object"},
		{bson.M{"valueString": `{"Clean_Rinse": "x"}`}, "Clean_Rinse"},
	} {
		if _, _, r := args(c.doc); !strings.Contains(r, c.want) {
			t.Errorf("%v: reason %q, want %q", c.doc, r, c.want)
		}
	}
}
