package main

import (
	"testing"

	"github.com/dscsystems/go-iec61850/client"
)

// A command waiting while the node went standby is not executed, even if the
// node is active again.
func TestCommandOfAnEarlierActivationIsDropped(t *testing.T) {
	redundancy.ForceActive(true)
	defer redundancy.ForceActive(false)
	epoch := deactivations.Load()
	if !stillOwner(epoch) {
		t.Fatal("active node does not own its command")
	}
	redundancy.ForceActive(false)
	if stillOwner(epoch) {
		t.Fatal("standby node owns the command")
	}
	deactivations.Add(1) // what OnDeactivate does
	redundancy.ForceActive(true)
	if stillOwner(epoch) {
		t.Fatal("command survived a failover")
	}
}

// The EntryID of a segmented report is saved only with its last segment.
func TestSegmentedReportSavesEntryIDAtTheEnd(t *testing.T) {
	conn := &Iec61850Connection{Name: "T"}
	st := &rcbState{ref: "LD/LLN0.BR.brcb01", buffered: true}
	id := []byte{0, 0, 0, 0, 0, 0, 0, 1}
	for i, more := range []bool{true, true, false} {
		reportHandler(conn, st, &client.Report{EntryID: id, SubSeqNum: uint32(i), MoreFollows: more})
		if _, saved := conn.LastReportID(st.ref); saved == more {
			t.Fatalf("segment %d (more %v): saved %v", i, more, saved)
		}
	}
}
