/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package mongoio

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"iec61131-go/internal/engine"
)

// A rate-limited change that returns to the published value before the
// interval ends must not be published later by FlushPending.
func TestPendingDroppedWhenValueReturns(t *testing.T) {
	t0 := time.Now()
	d := &Driver{MinInterval: time.Second}
	b := OutputBinding{ID: 1.0, Path: "X", Root: "X", TagType: "analog"}
	p := engine.Publish(10.0)
	d.last = map[string]lastPub{IDKey(b.ID): {value: p.Value, str: p.ValueString, at: t0}}

	if _, _, _, ok := d.model(b, 20.0, false, t0.Add(100*time.Millisecond), false); ok {
		t.Fatal("20 inside the interval was published, want held")
	}
	if _, held := d.pending[IDKey(b.ID)]; !held {
		t.Fatal("20 not held pending")
	}
	if _, _, _, ok := d.model(b, 10.0, false, t0.Add(200*time.Millisecond), false); ok {
		t.Fatal("unchanged 10 was published")
	}
	if _, held := d.pending[IDKey(b.ID)]; held {
		t.Fatal("stale 20 still pending after the value returned to 10")
	}
}

// A republished json output keeps its JSON (the data processor would clear
// valueJson without it).
func TestRepublishKeepsJSON(t *testing.T) {
	d := &Driver{}
	d.last = map[string]lastPub{}
	b := OutputBinding{ID: 2.0, Path: "S", Root: "S", TagType: "json"}
	_, _, lp, ok := d.model(b, map[string]any{"a": 1.0}, false, time.Now(), false)
	if !ok || !lp.hasJSON || lp.json == "" {
		t.Fatalf("published %+v (ok %v), want its JSON recorded", lp, ok)
	}
	m := d.republish(b, lp, true, time.Now())
	if s := fmt.Sprintf("%v", m); !strings.Contains(s, "valueJsonAtSource") {
		t.Fatalf("republish lacks valueJsonAtSource: %s", s)
	}
}

// Newly bound outputs and a forget ask the runtime for every output once.
func TestOutputsWanted(t *testing.T) {
	d := &Driver{}
	d.SetBindings(nil, []OutputBinding{{ID: 3.0, Path: "X", Root: "X", TagType: "analog"}})
	if !d.OutputsWanted() || d.OutputsWanted() {
		t.Fatal("a new binding must ask for the outputs exactly once")
	}
	d.last[IDKey(3.0)] = lastPub{}
	d.SetBindings(nil, []OutputBinding{{ID: 3.0, Path: "X", Root: "X", TagType: "analog"}})
	if d.OutputsWanted() {
		t.Fatal("an already published binding asked for the outputs")
	}
	d.Forget()
	if !d.OutputsWanted() {
		t.Fatal("a forget did not ask for the outputs")
	}
}
