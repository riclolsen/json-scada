/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package engine

import (
	"context"
	"testing"

	"iec61131-go/internal/project"

	nio "github.com/joyautomation/nautilus/io"
)

// TestExampleProject keeps examples/pump_station compiling and running:
// level rises above StartLevel, the interlock permits, the sequence starts
// the pump and, with feedback, counts the start.
func TestExampleProject(t *testing.T) {
	p, err := project.LoadDir("../../examples/pump_station")
	if err != nil {
		t.Fatal(err)
	}
	a := Analyze(p)
	if !a.OK() {
		t.Fatalf("example does not compile: %v", a.Diagnostics)
	}
	d := &memDriver{in: nio.Values{"TankLevel": 10.0, "TankLevel_Bad": false, "PumpFeedback": false, "EmergencyStop": false}}
	r, _, err := Build(Options{
		Analysis: a, Driver: d, MainScan: 20_000_000,
		Binding: Binding{
			Inputs:    []string{"TankLevel", "TankLevel_Bad", "PumpFeedback", "EmergencyStop"},
			Outputs:   []string{"PumpStartCmd", "PumpStarts", "PumpPermissive"},
			Setpoints: map[string]any{"StartLevel": 60.0, "StopLevel": 30.0, "AutoMode": true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	// tasks run at their project periods (200/500 ms): shorten nothing, just wait
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	d.set("TankLevel", 70.0)
	waitFor(t, func() bool { v, _ := r.Read("PumpStartCmd"); return v == true })
	d.set("PumpFeedback", true)
	waitFor(t, func() bool { v, _ := r.Read("PumpStarts"); return v == int64(1) })
	// a retained (State-role) variable is still published
	waitFor(t, func() bool {
		d.mu.Lock()
		defer d.mu.Unlock()
		for _, w := range d.writes {
			if w["PumpStarts"] == int64(1) {
				return true
			}
		}
		return false
	})
	d.set("EmergencyStop", true)
	waitFor(t, func() bool { v, _ := r.Read("PumpPermissive"); return v == false })
}
