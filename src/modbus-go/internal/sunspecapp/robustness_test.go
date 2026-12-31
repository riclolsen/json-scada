/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package sunspecapp

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"modbus-go/internal/clientapp"

	"github.com/otfabric/go-modbus"
	"github.com/otfabric/go-sunspec"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// multi serves several SunSpec units, with a hook that can fail requests.
type multi struct {
	*sunspec.Server
	units map[uint8]*sunspec.Server
	hook  func(r *modbus.HoldingRegistersRequest) error
}

func (m *multi) HandleHoldingRegisters(ctx context.Context, r *modbus.HoldingRegistersRequest) ([]uint16, error) {
	if m.hook != nil {
		if err := m.hook(r); err != nil {
			return nil, err
		}
	}
	s := m.units[r.UnitID]
	if s == nil {
		return nil, modbus.ErrGWTargetFailedToRespond
	}
	return s.HandleHoldingRegisters(ctx, r)
}

func mkUnit(t *testing.T, u uint8) *sunspec.Server {
	s, err := sunspec.NewServer(&sunspec.ServerOptions{BaseAddress: 40000, UnitID: u},
		sunspec.ServerModel{ID: 1, Values: (&sunspec.Values{}).Set("Mn", "Acme").Set("Md", "P").Set("SN", "1")},
		sunspec.ServerModel{ID: 123, Values: (&sunspec.Values{}).Set("WMaxLimPct", 100).Set("WMaxLimPct_SF", 0).Set("Conn", "CONNECT")})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func serve(t *testing.T, hook func(r *modbus.HoldingRegistersRequest) error, us ...uint8) (*multi, string) {
	m := &multi{units: map[uint8]*sunspec.Server{}, hook: hook}
	for _, u := range us {
		m.units[u] = mkUnit(t, u)
	}
	m.Server = m.units[us[0]]
	ms, err := modbus.NewServer(&modbus.ServerConfig{URL: "tcp://127.0.0.1:0", MaxClients: 20}, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := ms.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ms.Stop() })
	return m, ms.Addr().String()
}

func conn(addr string, db *fakeDB, extra bson.M) *Connection {
	d := bson.M{"protocolConnectionNumber": 7.0, "name": "I", "ipAddresses": bson.A{addr}, "autoCreateTags": true,
		"pollingInterval": 50.0, "timeoutMs": 200.0, "peerIdentification": false}
	for k, v := range extra {
		d[k] = v
	}
	c := NewConnection(Normalize(d), db)
	c.Commands, c.Tags, c.LoadBindings = db, db, db.bindings
	return c
}
func cmd(id string, u float64, v float64) bson.M {
	return bson.M{"_id": id, "protocolSourceCommonAddress": u, "protocolSourceObjectAddress": "123/WMaxLimPct", "value": v, "timeTag": time.Now()}
}

// A probe answered badly once during the integrity discovery keeps the unit.
func TestFailedRediscoveryKeepsTheUnit(t *testing.T) {
	var on atomic.Bool
	_, addr := serve(t, func(r *modbus.HoldingRegistersRequest) error {
		if r.UnitID == 2 && on.Load() && r.Quantity == 2 && r.Addr == 40000 {
			return modbus.ErrServerDeviceBusy
		}
		return nil
	}, 1, 2)
	db := newFakeDB()
	c := conn(addr, db, bson.M{"unitIds": bson.A{1.0, 2.0}, "giInterval": 1.0})
	c.Start()
	defer c.Stop()
	valid := func() bool { v, ok := db.value("I;2;123/WMaxLimPct"); return ok && v["invalidAtSource"] == false }
	eventually(t, "valid", valid)
	on.Store(true)
	d := c.Stats().Discoveries
	eventually(t, "two integrity discoveries", func() bool { return c.Stats().Discoveries >= d+4 })
	c.HandleCommand(context.Background(), cmd("x", 2, 50))
	if !valid() || !db.ackOK["x"] {
		t.Errorf("unit dropped: valid=%v command %q", valid(), db.acks["x"])
	}
}

// A write the device took is not reported as failed when the read-back is.
func TestWriteWithFailedReadBackIsAcknowledged(t *testing.T) {
	var wrote atomic.Bool
	m, addr := serve(t, func(r *modbus.HoldingRegistersRequest) error {
		if r.IsWrite {
			wrote.Store(true)
		} else if wrote.Load() {
			return modbus.ErrServerDeviceBusy
		}
		return nil
	}, 1)
	db := newFakeDB()
	c := conn(addr, db, bson.M{"pollingInterval": 60000.0})
	c.Start()
	defer c.Stop()
	eventually(t, "the first poll", func() bool { _, ok := db.value("I;1;123/WMaxLimPct"); return ok })
	c.HandleCommand(context.Background(), cmd("w", 1, 42))
	mod, _ := m.units[1].Model(1)
	if v := mod.Point("WMaxLimPct").RawValue; v != uint16(42) || !db.ackOK["w"] || c.Stats().Writes != 1 {
		t.Errorf("device %v, ack %v %q", v, db.ackOK["w"], db.acks["w"])
	}
}

// A restart with the device down keeps the stored value.
func TestLinkDownKeepsTheStoredValue(t *testing.T) {
	db := newFakeDB()
	c := conn("127.0.0.1:1", db, nil)
	c.LoadBindings = nil
	c.SetBindings([]bson.M{{"_id": 1.0, "tag": "t", "protocolSourceCommonAddress": 1.0, "protocolSourceObjectAddress": "103/W",
		"sourceDataUpdate": bson.D{{Key: "valueAtSource", Value: 4200.0}, {Key: "valueStringAtSource", Value: "4200"}}}})
	c.Start()
	defer c.Stop()
	eventually(t, "the invalidation", func() bool { db.mu.Lock(); defer db.mu.Unlock(); return db.sets[1.0] != nil })
	db.mu.Lock()
	defer db.mu.Unlock()
	if v := db.sets[1.0]; v["invalidAtSource"] != true || v["valueAtSource"] != 4200.0 || v["valueStringAtSource"] != "4200" {
		t.Errorf("invalid document = %v", v)
	}
}

// A silent unit neither delays the others nor holds up their commands.
func TestSilentUnitDoesNotBlockCommands(t *testing.T) {
	_, addr := serve(t, func(r *modbus.HoldingRegistersRequest) error {
		if r.UnitID == 9 {
			return modbus.ErrNoResponse
		}
		return nil
	}, 1)
	db := newFakeDB()
	c := conn(addr, db, bson.M{"unitIds": bson.A{9.0, 1.0}, "timeoutMs": 300.0, "autoCreateTags": false})
	c.LoadBindings = nil
	c.Start()
	defer c.Stop()
	// unit 9 is probed first: 8 base addresses, 3 attempts each
	eventually(t, "the silent unit's probes", func() bool { return c.Stats().Discoveries == 2 })
	eventually(t, "the live unit", c.Connected)
	start := time.Now()
	c.HandleCommand(context.Background(), cmd("d", 1, 42))
	if !db.ackOK["d"] || time.Since(start) > 2*time.Second {
		t.Errorf("command %q after %v", db.acks["d"], time.Since(start))
	}
}

// dupID refuses a key in use, as the _id index does.
type dupID struct{ *fakeDB }

func (s dupID) Insert(ctx context.Context, d bson.M) error {
	s.mu.Lock()
	_, taken := s.tags[d["_id"].(float64)]
	s.mu.Unlock()
	if taken {
		return mongo.WriteException{WriteErrors: []mongo.WriteError{{Code: 11000,
			Message: "E11000 duplicate key error collection: db.realtimeData index: _id_ dup key"}}}
	}
	return s.fakeDB.Insert(ctx, d)
}

func TestTakenKeyDoesNotStopTagCreation(t *testing.T) {
	_, addr := serve(t, nil, 1)
	tagsWith := func(taken ...float64) int {
		db := newFakeDB()
		for _, id := range taken {
			db.tags[id] = bson.M{"_id": id, "tag": fmt.Sprint("other", id), "protocolSourceObjectAddress": "x"}
		}
		c := conn(addr, db, nil)
		c.Tags = dupID{db}
		cl, _, _, err := c.open(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer cl.Close()
		c.discoverUnits(context.Background(), cl, []int{1})
		c.afterDiscovery(context.Background(), true)
		return len(db.tags) - len(taken)
	}
	if want, got := tagsWith(), tagsWith(1003, 1004); got != want || want == 0 {
		t.Errorf("%d tags with taken keys, want %d", got, want)
	}
}

// With no request to make, the poll loop does not spin.
func TestNothingToReadDoesNotSpin(t *testing.T) {
	_, addr := serve(t, nil, 1)
	db := newFakeDB()
	c := conn(addr, db, bson.M{"autoCreateTags": false, "pollingInterval": 0.0})
	c.LoadBindings = nil
	c.SetBindings([]bson.M{{"_id": 1.0, "tag": "t", "protocolSourceCommonAddress": 1.0, "protocolSourceObjectAddress": "999/W"}})
	c.Start()
	defer c.Stop()
	eventually(t, "connected", c.Connected)
	before := c.readSeq.Load()
	time.Sleep(500 * time.Millisecond)
	if n := c.readSeq.Load() - before; n > 2 {
		t.Errorf("%d poll cycles in 500 ms without a request", n)
	}
}

// A standby node creates no tags; it does once it takes over.
func TestStandbyCreatesNoTags(t *testing.T) {
	_, addr := serve(t, nil, 1)
	db := newFakeDB()
	c := conn(addr, db, nil)
	var active atomic.Bool
	c.Active = active.Load
	c.Start()
	defer c.Stop()
	eventually(t, "connected", c.Connected)
	time.Sleep(300 * time.Millisecond)
	count := func() int { db.mu.Lock(); defer db.mu.Unlock(); return len(db.tags) }
	if n := count(); n != 0 {
		t.Fatalf("standby created %d tags", n)
	}
	active.Store(true)
	eventually(t, "tags after taking over", func() bool { return count() > 0 })
}

// After a deactivation the stored value, written by the other node, wins.
func TestReloadAfterRevokeTakesTheStoredValue(t *testing.T) {
	c := NewConnection(Normalize(bson.M{"protocolConnectionNumber": 3.0}), &memSink{})
	doc := func(v float64) []bson.M {
		return []bson.M{{"_id": 1.0, "tag": "t", "protocolSourceCommonAddress": 1.0, "protocolSourceObjectAddress": "103/W",
			"sourceDataUpdate": bson.M{"valueAtSource": v}}}
	}
	c.SetBindings(doc(1))
	u := newUpdater(3)
	c.publish(u, c.bindings[0], Value{Num: 2}, "3", false, c.nextSeq())
	if err := c.flush(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	c.SetBindings(doc(1)) // a document read before the write
	if got := c.bindings[0].last.Num; got != 2 {
		t.Errorf("active node: last = %v, want its own read 2", got)
	}
	c.Revoke()
	c.SetBindings(doc(7))
	if got := c.bindings[0].last.Num; got != 7 {
		t.Errorf("after Revoke: last = %v, want the stored 7", got)
	}
}

// allowOnlySpecificCertificates without peerCertFilePath is refused before the
// device is dialed: nothing would be verified with chainValidation off.
func TestPinningWithoutCertificatesIsRefused(t *testing.T) {
	c := NewConnection(Normalize(bson.M{"protocolConnectionNumber": 3.0, "connectionMode": clientapp.ModeTLS,
		"ipAddresses": bson.A{"127.0.0.1:1"}, "allowOnlySpecificCertificates": true, "chainValidation": false}), &memSink{})
	_, _, _, err := c.open(context.Background())
	if err == nil || !strings.Contains(err.Error(), "allowOnlySpecificCertificates is set but peerCertFilePath is empty") {
		t.Fatalf("err = %v, want the pinning refused", err)
	}
}
