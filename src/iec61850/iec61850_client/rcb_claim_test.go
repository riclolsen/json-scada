package main

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/dscsystems/go-iec61850/client"
)

// The driver never disables a block it has no evidence of owning (#430).
func TestClaimRCB(t *testing.T) {
	us := netip.MustParseAddr("10.0.0.5")
	them := []byte{10, 0, 0, 9}
	ours := []byte{10, 0, 0, 5}
	cases := []struct {
		name              string
		occ               rcbOccupancy
		explicit, resumed bool
		use, mayDisable   bool
	}{
		{"idle block", rcbOccupancy{enabledKnown: true}, false, false, true, false},
		{"idle block in topics", rcbOccupancy{enabledKnown: true}, true, false, true, false},
		{"Ed1 enabled, no evidence", rcbOccupancy{enabledKnown: true, enabled: true}, false, false, false, false},
		{"Ed1 enabled, in topics", rcbOccupancy{enabledKnown: true, enabled: true}, true, false, true, true},
		{"Ed1 enabled, saved EntryID", rcbOccupancy{enabledKnown: true, enabled: true}, false, true, true, true},
		{"URCB reserved, no evidence", rcbOccupancy{enabledKnown: true, reserved: true}, false, false, false, false},
		{"Ed2 enabled by another host", rcbOccupancy{enabledKnown: true, enabled: true, owner: them}, true, true, false, false},
		{"Ed2 reserved by another host", rcbOccupancy{enabledKnown: true, reserved: true, owner: them}, false, false, false, false},
		{"Ed2 enabled by this host", rcbOccupancy{enabledKnown: true, enabled: true, owner: ours}, false, false, true, true},
		{"unparsable Owner, enabled", rcbOccupancy{enabledKnown: true, enabled: true, owner: []byte{1, 2, 3}}, true, false, false, false},
		{"stale Owner on idle block", rcbOccupancy{enabledKnown: true, owner: them}, false, false, true, false},
		{"state unknown, no evidence", rcbOccupancy{}, false, false, true, false},
		{"state unknown, in topics", rcbOccupancy{}, true, false, true, true},
	}
	for _, c := range cases {
		got := claimRCB(c.occ, us, c.explicit, c.resumed)
		if got.use != c.use || got.mayDisable != c.mayDisable {
			t.Errorf("%s: use=%v mayDisable=%v, want use=%v mayDisable=%v (%s)",
				c.name, got.use, got.mayDisable, c.use, c.mayDisable, got.reason)
		}
	}
}

// A block another client holds is read as enabled with that client's
// Owner. When the Owner is not this host the driver must leave the block
// alone, and keep the data set free for another block.
func TestLoopbackRCBOfAnotherHostIsLeftAlone(t *testing.T) {
	addr, _ := startTestIED(t)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	other, err := client.Dial(ctx, addr, client.WithTimeout(5*time.Second))
	if err != nil {
		t.Fatalf("dial the other client: %v", err)
	}
	defer other.Close()
	held, err := other.GetRCB(ctx, sampleBRCB)
	if err != nil {
		t.Fatalf("GetRCB: %v", err)
	}
	held.Buffered = true
	if _, err := other.EnableReporting(ctx, held, func(*client.Report) {}); err != nil {
		t.Fatalf("the other client could not take the block: %v", err)
	}

	conn := newTestConnection(addr)
	redundancy.ForceActive(true)
	defer redundancy.ForceActive(false)
	connectTest(t, conn)
	drainQueue()
	defer drainQueue()

	domain, item := rcbToMMS(sampleBRCB)
	occ := readRCBOccupancy(ctx, conn.Client(), domain, item, true)
	if !occ.enabledKnown || !occ.enabled {
		t.Fatalf("occupancy = %+v, want the block read as enabled", occ)
	}
	if owner, ok := ownerAddr(occ.owner); !ok || owner != netip.MustParseAddr("127.0.0.1") {
		t.Fatalf("Owner = %x, want the other client's 127.0.0.1", occ.owner)
	}

	// The other client is on another host as far as the driver knows.
	conn.localIP = netip.MustParseAddr("192.0.2.1")
	conn.Topics = []string{string(sampleBRCB)} // even when listed explicitly
	enableRCB(ctx, conn, sampleBRCB, true)
	if len(conn.Subs) != 0 {
		t.Errorf("subscriptions = %d, want none on another host's block", len(conn.Subs))
	}
	if len(conn.RcbByDataSet) != 0 {
		t.Errorf("data set claimed by another host's block: %v", conn.RcbByDataSet)
	}
	if occ := readRCBOccupancy(ctx, conn.Client(), domain, item, true); !occ.enabled {
		t.Error("the other client's block was disabled")
	}
}

// With go-iec61850 v0.9.0 a buffered block is reserved with ResvTms (#432).
// After an association is lost, the IED keeps the block for this host:
// it reads reserved, with this host as Owner, and the driver takes it back
// on the next association. A clean shutdown releases the reservation.
func TestLoopbackBRCBReservationAcrossReconnect(t *testing.T) {
	addr, _ := startTestIED(t)
	redundancy.ForceActive(true)
	defer redundancy.ForceActive(false)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	domain, item := rcbToMMS(sampleBRCB)
	us := netip.MustParseAddr("127.0.0.1")

	first := newTestConnection(addr)
	connectTest(t, first)
	first.localIP = us
	drainQueue()
	defer drainQueue()
	enableRCB(ctx, first, sampleBRCB, true)
	if len(first.Subs) != 1 {
		t.Fatalf("first association: subscriptions = %d, want 1", len(first.Subs))
	}
	occ := readRCBOccupancy(ctx, first.Client(), domain, item, true)
	if !occ.enabled || !occ.reserved {
		t.Fatalf("enabled block = %+v, want enabled and reserved (ResvTms written)", occ)
	}

	// The association drops without disabling anything.
	_ = first.Client().MMS().Abort()
	first.TakeSubscriptions()
	first.SetClient(nil)

	probe := newTestConnection(addr)
	connectTest(t, probe)
	deadline := time.Now().Add(5 * time.Second)
	for {
		occ = readRCBOccupancy(ctx, probe.Client(), domain, item, true)
		if !occ.enabled || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if occ.enabled || !occ.reserved {
		t.Fatalf("after the drop = %+v, want disabled and still reserved", occ)
	}
	if owner, ok := ownerAddr(occ.owner); !ok || owner != us {
		t.Fatalf("Owner after the drop = %x, want this host", occ.owner)
	}

	// Another node of a redundant pair does not take it.
	other := newTestConnection(addr)
	connectTest(t, other)
	other.localIP = netip.MustParseAddr("192.0.2.1")
	enableRCB(ctx, other, sampleBRCB, true)
	if len(other.Subs) != 0 {
		t.Errorf("another host: subscriptions = %d, want none on a block reserved for this host", len(other.Subs))
	}

	// This host gets it back on its next association.
	second := newTestConnection(addr)
	connectTest(t, second)
	second.localIP = us
	enableRCB(ctx, second, sampleBRCB, true)
	if len(second.Subs) != 1 {
		t.Fatalf("reconnect: subscriptions = %d, want the reserved block back", len(second.Subs))
	}

	// A clean shutdown disables the block and gives the reservation up.
	closeConnection(second)
	occ = readRCBOccupancy(ctx, probe.Client(), domain, item, true)
	if occ.enabled || occ.reserved || occ.owner != nil {
		t.Errorf("after a clean shutdown = %+v, want free", occ)
	}
}

// A block skipped because another client held it is tried again later on
// the same association (retryRCBs), and taken once the holder lets it go.
func TestLoopbackSkippedRCBIsRetried(t *testing.T) {
	addr, _ := startTestIED(t)
	redundancy.ForceActive(true)
	defer redundancy.ForceActive(false)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	other, err := client.Dial(ctx, addr, client.WithTimeout(5*time.Second))
	if err != nil {
		t.Fatalf("dial the other client: %v", err)
	}
	defer other.Close()
	held, err := other.GetRCB(ctx, sampleBRCB)
	if err != nil {
		t.Fatalf("GetRCB: %v", err)
	}
	held.Buffered = true
	sub, err := other.EnableReporting(ctx, held, func(*client.Report) {})
	if err != nil {
		t.Fatalf("the other client could not take the block: %v", err)
	}

	conn := newTestConnection(addr)
	connectTest(t, conn)
	conn.localIP = netip.MustParseAddr("192.0.2.1")
	drainQueue()
	defer drainQueue()
	enableRCB(ctx, conn, sampleBRCB, true)
	if len(conn.Subs) != 0 || !conn.retryRCBs[string(sampleBRCB)] {
		t.Fatalf("held block: subscriptions = %d, retry = %v; want none and a retry", len(conn.Subs), conn.retryRCBs)
	}

	// Still held: the retry leaves it alone and keeps it pending.
	retryRCBs(ctx, conn)
	if len(conn.Subs) != 0 || !conn.retryRCBs[string(sampleBRCB)] {
		t.Fatalf("still held: subscriptions = %d, retry = %v", len(conn.Subs), conn.retryRCBs)
	}

	// The other client stops cleanly (disable and release): the next
	// retry takes the block.
	if err := sub.Disable(ctx); err != nil {
		t.Fatalf("the other client could not release the block: %v", err)
	}
	_ = other.Close()
	time.Sleep(100 * time.Millisecond)
	retryRCBs(ctx, conn)
	if len(conn.Subs) != 1 {
		t.Fatalf("after the release: subscriptions = %d, want the block taken", len(conn.Subs))
	}
	if len(conn.retryRCBs) != 0 {
		t.Errorf("retry still pending after enabling: %v", conn.retryRCBs)
	}
	if n := len(conn.Brcb); n != 1 {
		t.Errorf("Brcb lists the block %d times, want once", n)
	}
}
