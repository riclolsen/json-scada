package main

import "testing"

// A digital state change must not wait in the buffer, where the next change
// would overwrite it; repeats of a state and analog values are coalesced.
func TestQueuePointChangeKeepsStates(t *testing.T) {
	dig := rtData{ID: 1, Tag: "BRK", Type: "digital", Group1: "SUB_A"}
	ana := rtData{ID: 2, Tag: "MW", Type: "analog", Group1: "SUB_A"}
	model := buildModel([]rtData{dig, ana}, []protocolConnection{{Name: "C", ProtocolConnectionNumber: 9101}}, 0)
	ipD, ipA := model.ipByTag[dig.Tag], model.ipByTag[ana.Tag]
	pending := func() (d, a bool) {
		pendingChangesMu.Lock()
		defer pendingChangesMu.Unlock()
		_, d = pendingChanges[ipD]
		_, a = pendingChanges[ipA]
		return
	}
	defer flushPendingChanges(model.dataModel)

	for _, v := range []float64{0, 1, 0} {
		dig.Value = v
		queuePointChange(model.dataModel, ipD, dig)
		if d, _ := pending(); d {
			t.Fatalf("state %v was buffered", v)
		}
	}
	queuePointChange(model.dataModel, ipD, dig) // same state
	queuePointChange(model.dataModel, ipA, ana)
	if d, a := pending(); !d || !a {
		t.Fatalf("buffered digital repeat=%v analog=%v, want both", d, a)
	}
	dig.Invalid = true // quality change: supersedes the buffered repeat
	queuePointChange(model.dataModel, ipD, dig)
	if d, _ := pending(); d {
		t.Fatal("older buffered value must be dropped by a state change")
	}
}
