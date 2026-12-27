/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package sunspecapp

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"modbus-go/internal/clientapp"
	"modbus-go/internal/mbsec"

	"github.com/otfabric/go-modbus"
	"github.com/otfabric/go-sunspec"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// fakeDB is realtimeData, the sink and the command store in memory.
type fakeDB struct {
	mu    sync.Mutex
	tags  map[float64]bson.M
	next  float64
	sets  map[any]bson.M // last sourceDataUpdate per _id
	acks  map[any]string
	ackOK map[any]bool
}

func newFakeDB() *fakeDB {
	return &fakeDB{tags: map[float64]bson.M{}, next: 1000, sets: map[any]bson.M{}, acks: map[any]string{}, ackOK: map[any]bool{}}
}

func (f *fakeDB) Existing(_ context.Context, conn float64) (map[string]ExistingTag, map[string]bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	byKey, names := map[string]ExistingTag{}, map[string]bool{}
	for id, d := range f.tags {
		names[d["tag"].(string)] = true
		byKey[tagKey(int(jsmongo.GetDouble(d, "protocolSourceCommonAddress", 1)), d["protocolSourceObjectAddress"].(string),
			d["origin"] == "command")] = ExistingTag{ID: id}
	}
	return byKey, names, nil
}

func (f *fakeDB) NextKey(context.Context) float64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next++
	return f.next
}

func (f *fakeDB) Insert(_ context.Context, doc bson.M) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tags[doc["_id"].(float64)] = doc
	return nil
}

func (f *fakeDB) ResetKeys() {}

func (f *fakeDB) SetCommandOf(_ context.Context, id any, cmd float64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tags[id.(float64)]["commandOfSupervised"] = cmd
	return nil
}

func (f *fakeDB) Apply(_ context.Context, ops []clientapp.RtOp) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, op := range ops {
		if sdu, ok := op.Set["sourceDataUpdate"].(bson.M); ok {
			f.sets[op.ID] = sdu
		}
	}
	return nil
}

func (f *fakeDB) Watch(ctx context.Context, _ float64, _ func(bson.M)) { <-ctx.Done() }

func (f *fakeDB) Ack(_ context.Context, id any, ok bool, desc string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.acks[id], f.ackOK[id] = desc, ok
	return nil
}

func (f *fakeDB) bindings(context.Context) ([]bson.M, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []bson.M
	for _, d := range f.tags {
		if d["origin"] != "command" {
			out = append(out, d)
		}
	}
	return out, nil
}

func (f *fakeDB) byTag(tag string) bson.M {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range f.tags {
		if d["tag"] == tag {
			return d
		}
	}
	return nil
}

func (f *fakeDB) value(tag string) (bson.M, bool) {
	d := f.byTag(tag)
	if d == nil {
		return nil, false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.sets[d["_id"]]
	return v, ok
}

// device serves a SunSpec device on a loopback port.
func device(t *testing.T, unit uint8) (*sunspec.Server, string) {
	t.Helper()
	srv, err := sunspec.NewServer(&sunspec.ServerOptions{BaseAddress: 40000, UnitID: unit},
		sunspec.ServerModel{ID: 1, Values: (&sunspec.Values{}).
			Set("Mn", "Acme").Set("Md", "PV-5000").Set("Vr", "1.0.0").Set("SN", "A-0001")},
		sunspec.ServerModel{ID: 103, Values: (&sunspec.Values{}).
			Set("W", 4200).Set("W_SF", 0).Set("PhVphA", 230.4).Set("V_SF", -1).Set("St", "MPPT")},
		sunspec.ServerModel{ID: 123, Values: (&sunspec.Values{}).
			Set("WMaxLimPct", 100).Set("WMaxLimPct_SF", 0).Set("Conn", "CONNECT")},
	)
	if err != nil {
		t.Fatal(err)
	}
	ms, err := modbus.NewServer(&modbus.ServerConfig{URL: "tcp://127.0.0.1:0"}, srv)
	if err != nil {
		t.Fatal(err)
	}
	if err := ms.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ms.Stop() })
	return srv, ms.Addr().String()
}

func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if f() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestLoopbackDiscoveryAutotagPollCommand(t *testing.T) {
	srv, addr := device(t, 2)
	db := newFakeDB()
	cfg := Normalize(bson.M{
		"protocolConnectionNumber": 7.0, "name": "INV", "ipAddresses": bson.A{addr},
		"unitIds": bson.A{2.0}, "autoCreateTags": true, "pollingInterval": 100.0, "timeoutMs": 500.0,
	})
	c := NewConnection(cfg, db)
	c.Commands, c.Tags, c.LoadBindings = db, db, db.bindings
	w := jssecevents.NewWriter(64)
	c.SetSecurity(&mbsec.Reporter{W: w, Role: "client", Origin: jssecevents.Origin{ProtocolDriver: "SUNSPEC"}}, nil)
	c.Start()
	defer c.Stop()

	eventually(t, "the W value", func() bool {
		v, ok := db.value("INV;2;103/W")
		return ok && v["valueAtSource"] == 4200.0 && v["invalidAtSource"] == false
	})
	if v, _ := db.value("INV;2;103/PhVphA"); v["valueAtSource"] != 230.4 {
		t.Errorf("PhVphA = %v, want 230.4 (scale factor applied)", v["valueAtSource"])
	}
	if v, _ := db.value("INV;2;103/St"); v["valueStringAtSource"] != "MPPT" {
		t.Errorf("St string = %v, want the enum symbol", v["valueStringAtSource"])
	}
	w103 := db.byTag("INV;2;103/W")
	if w103["unit"] != "W" || w103["protocolSourceASDU"] != "int16" || w103["protocolSourceCommonAddress"] != 2.0 {
		t.Errorf("W tag = unit %v asdu %v ca %v", w103["unit"], w103["protocolSourceASDU"], w103["protocolSourceCommonAddress"])
	}
	for _, skipped := range []string{"INV;2;103/W_SF", "INV;2;103/ID", "INV;2;103/L", "INV;2;103/A"} {
		if db.byTag(skipped) != nil {
			t.Errorf("tag %s should not be created (scale factor, header or not implemented)", skipped)
		}
	}
	if db.byTag("INV;2;103/W;cmd") != nil {
		t.Error("read-only point got a command tag")
	}
	cmd := db.byTag("INV;2;123/WMaxLimPct;cmd")
	sup := db.byTag("INV;2;123/WMaxLimPct")
	if cmd == nil || sup == nil {
		t.Fatal("WMaxLimPct supervised and command tags not created")
	}
	if cmd["supervisedOfCommand"] != sup["_id"] || sup["commandOfSupervised"] != cmd["_id"] || cmd["origin"] != "command" {
		t.Errorf("command link: cmd.supervisedOfCommand=%v sup._id=%v sup.commandOfSupervised=%v cmd._id=%v",
			cmd["supervisedOfCommand"], sup["_id"], sup["commandOfSupervised"], cmd["_id"])
	}
	if id := c.PeerIdentity(); id == nil || !strings.Contains(identitySummary(id), "Acme/PV-5000/1.0.0/A-0001") {
		t.Errorf("peer identity = %v", id)
	}

	// a command: write WMaxLimPct and see it on the device and in the tag
	c.HandleCommand(context.Background(), bson.M{"_id": "c1", "tag": "INV;2;123/WMaxLimPct;cmd",
		"protocolSourceCommonAddress": 2.0, "protocolSourceObjectAddress": "123/WMaxLimPct", "value": 55.0,
		"timeTag": time.Now()})
	if !db.ackOK["c1"] {
		t.Fatalf("command not acknowledged: %q", db.acks["c1"])
	}
	m, err := srv.Model(2)
	if err != nil || m.Point("WMaxLimPct") == nil || m.Point("WMaxLimPct").RawValue != uint16(55) {
		t.Fatalf("device WMaxLimPct after the command: %v %v", m, err)
	}
	if v, _ := db.value("INV;2;123/WMaxLimPct"); v["valueAtSource"] != 55.0 {
		t.Errorf("supervised WMaxLimPct = %v after the write", v["valueAtSource"])
	}

	// refused commands
	c.HandleCommand(context.Background(), bson.M{"_id": "c2", "protocolSourceCommonAddress": 2.0,
		"protocolSourceObjectAddress": "103/W", "value": 1.0, "timeTag": time.Now()})
	c.HandleCommand(context.Background(), bson.M{"_id": "c3", "protocolSourceCommonAddress": 2.0,
		"protocolSourceObjectAddress": "999/X", "value": 1.0, "timeTag": time.Now()})
	c.HandleCommand(context.Background(), bson.M{"_id": "c4", "protocolSourceCommonAddress": 2.0,
		"protocolSourceObjectAddress": "123/WMaxLimPct", "value": 1.0, "timeTag": time.Now().Add(-time.Hour)})
	for _, id := range []string{"c2", "c3", "c4"} {
		if db.ackOK[id] {
			t.Errorf("command %s accepted", id)
		}
	}

	// a device value change is published
	if err := srv.SetPoint(1, "W", 3100); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the changed W value", func() bool {
		v, _ := db.value("INV;2;103/W")
		return v["valueAtSource"] == 3100.0
	})

	kinds := map[string]bool{}
	for done := false; !done; {
		select {
		case e := <-w.C():
			kinds[e.Kind] = true
			if e.Protocol == "" {
				t.Errorf("event %s without protocol", e.Kind)
			}
		default:
			done = true
		}
	}
	for _, k := range []string{mbsec.KindPeerIdentified, mbsec.KindCmdRejected, mbsec.KindCmdObjectUnknown, mbsec.KindCmdStaleTime} {
		if !kinds[k] {
			t.Errorf("no %s event (got %v)", k, kinds)
		}
	}
}

func TestNotSunSpecUnitIsReported(t *testing.T) {
	_, addr := device(t, 1)
	db := newFakeDB()
	cfg := Normalize(bson.M{"protocolConnectionNumber": 1.0, "ipAddresses": bson.A{addr},
		"unitIds": bson.A{1.0, 9.0}, "timeoutMs": 300.0, "maxRetries": 0.0})
	c := NewConnection(cfg, db)
	w := jssecevents.NewWriter(64)
	c.SetSecurity(&mbsec.Reporter{W: w, Role: "client"}, nil)
	c.secNewLink(addr)
	cl, br, _, err := c.open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	if br != nil {
		defer br.Close()
	}
	found, _ := c.discoverUnits(context.Background(), cl, cfg.UnitIDs)
	if found != 1 {
		t.Fatalf("found %d units, want 1", found)
	}
	select {
	case e := <-w.C():
		if e.Kind != mbsec.KindAccessUnitUnknown || e.Protocol != Protocol {
			t.Errorf("event %s/%s, want %s", e.Protocol, e.Kind, mbsec.KindAccessUnitUnknown)
		}
	case <-time.After(time.Second):
		t.Error("no event for the unit without a device")
	}
}

func TestAddressRoundTrip(t *testing.T) {
	for _, s := range []string{"103/W", "160/module[2]/DCW", "160#2/module[1]/DCA", "705/curve[1]/pt[3]/V"} {
		a, err := ParseAddress(s)
		if err != nil || a.String() != s {
			t.Errorf("%s -> %v %v", s, a.String(), err)
		}
	}
	for _, s := range []string{"", "103", "x/W", "103#0/W", "160/module/DCW", "160/module[0]/DCW", "103/"} {
		if _, err := ParseAddress(s); err == nil {
			t.Errorf("%q parsed", s)
		}
	}
}

func TestPointValue(t *testing.T) {
	sf := 123.4
	cases := []struct {
		p    sunspec.DecodedPoint
		want Value
	}{
		{sunspec.DecodedPoint{Type: "int16", RawValue: int16(1234), ScaledValue: &sf, SFName: "W_SF", Implemented: true}, Value{Num: 123.4, Str: "123.4"}},
		{sunspec.DecodedPoint{Type: "uint16", RawValue: uint16(7), Implemented: true}, Value{Num: 7, Str: "7"}},
		{sunspec.DecodedPoint{Type: "int16", RawValue: int16(-32768), SFName: "W_SF"}, Value{Invalid: true}},
		{sunspec.DecodedPoint{Type: "uint16", RawValue: uint16(5), SFName: "A_SF", Implemented: true}, Value{Invalid: true}},
		{sunspec.DecodedPoint{Type: "enum16", RawValue: uint16(4), Symbols: []string{"MPPT"}, Implemented: true}, Value{Num: 4, Str: "MPPT"}},
		{sunspec.DecodedPoint{Type: "string", RawValue: "Acme", Implemented: true}, Value{Str: "Acme"}},
	}
	for i, c := range cases {
		if got := PointValue(&c.p); got != c.want {
			t.Errorf("case %d: %+v, want %+v", i, got, c.want)
		}
	}
}

// TestReadmeDocumentsEveryConfigKey fails when config.go reads a key that the
// driver README does not name.
func TestReadmeDocumentsEveryConfigKey(t *testing.T) {
	src, err := os.ReadFile("config.go")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile("../../cmd/sunspecclient/README.md")
	if err != nil {
		t.Fatal(err)
	}
	keys := regexp.MustCompile(`\(doc, "([A-Za-z0-9]+)"`).FindAllStringSubmatch(string(src), -1)
	if len(keys) < 7 {
		t.Fatalf("only %d keys found in config.go", len(keys))
	}
	shared := []string{"connectionMode", "ipAddresses", "ipAddressLocalBind", "portName", "baudRate", "parity",
		"stopBits", "timeoutMs", "maxRetries", "pollingInterval", "giInterval", "interRequestDelayMs",
		"autoCreateTags", "commandsEnabled", "peerIdentification", "keepProtocolRunningWhileInactive",
		"localCertFilePath", "privateKeyFilePath", "peerCertFilePath", "chainValidation"}
	for _, k := range keys {
		shared = append(shared, k[1])
	}
	for _, k := range shared {
		if !strings.Contains(string(readme), "`"+k+"`") {
			t.Errorf("config key %s is not documented in the README", k)
		}
	}
}

func TestUnitZeroIsRefused(t *testing.T) {
	if got := Normalize(bson.M{"unitIds": bson.A{0.0, 3.0}}).UnitIDs; len(got) != 1 || got[0] != 3 {
		t.Errorf("unitIds [0 3] -> %v, want [3]", got)
	}
	if got := Normalize(bson.M{"unitIds": bson.A{0.0}}).UnitIDs; len(got) != 1 || got[0] != 1 {
		t.Errorf("unitIds [0] -> %v, want the default [1]", got)
	}
}

// failingSink fails every write while fail is set.
type failingSink struct {
	*fakeDB
	fail bool
}

func (f *failingSink) Apply(ctx context.Context, ops []clientapp.RtOp) error {
	if f.fail {
		return errors.New("write failed")
	}
	return f.fakeDB.Apply(ctx, ops)
}

func TestPublishOrderAndInvalid(t *testing.T) {
	db := newFakeDB()
	sink := &failingSink{fakeDB: db}
	c := NewConnection(Normalize(bson.M{"protocolConnectionNumber": 3.0, "name": "S"}), sink)
	c.SetBindings([]bson.M{{"_id": 1.0, "tag": "t", "protocolSourceCommonAddress": 1.0, "protocolSourceObjectAddress": "103/W"}})
	b := c.bindings[0]
	ctx := context.Background()
	pub := func(v Value, seq uint64) error {
		u := newUpdater(3)
		c.publish(u, b, v, "3", false, seq)
		return c.flush(ctx, u)
	}
	val := func() bson.M { db.mu.Lock(); defer db.mu.Unlock(); return db.sets[1.0] }

	// a failed write does not move the cache: the same value is written again
	sink.fail = true
	if err := pub(Value{Num: 1}, c.nextSeq()); err == nil || !b.stale || b.seq != 0 {
		t.Fatalf("failed flush: err %v, last %v", err, b.last)
	}
	sink.fail = false
	if err := pub(Value{Num: 1}, c.nextSeq()); err != nil || val()["valueAtSource"] != 1.0 {
		t.Fatalf("value not written again after a failed flush: %v %v", err, val())
	}
	// a command read-back (newer read) is not overwritten by an older poll read
	pollSeq := c.nextSeq()
	if err := pub(Value{Num: 55}, c.nextSeq()); err != nil {
		t.Fatal(err)
	}
	if err := pub(Value{Num: 7}, pollSeq); err != nil || val()["valueAtSource"] != 55.0 {
		t.Fatalf("older read written over a newer one: %v", val())
	}
	// link down: the whole sourceDataUpdate, invalid, with the last value
	if !c.publishAllInvalid(ctx) {
		t.Fatal("invalidate failed")
	}
	v := val()
	if v["invalidAtSource"] != true || v["valueAtSource"] != 55.0 || v["originator"] != "SUNSPEC|3" || v["timeTag"] == nil {
		t.Errorf("invalid document = %v", v)
	}
	if err := pub(Value{Num: 55}, c.nextSeq()); err != nil || val()["invalidAtSource"] != false {
		t.Errorf("valid value after the outage not written: %v", val())
	}
}

// A throttled value arrives with a later read, and a point whose scan is on
// again is written even if unchanged: it was marked as not scanned.
func TestScanGate(t *testing.T) {
	db := newFakeDB()
	c := NewConnection(Normalize(bson.M{"protocolConnectionNumber": 3.0, "name": "S"}), db)
	c.SetBindings([]bson.M{{"_id": 1.0, "tag": "t", "protocolSourceCommonAddress": 1.0, "protocolSourceObjectAddress": "103/W"}})
	read := func(v float64) any {
		c.scanTick()
		u := newUpdater(3)
		for _, b := range c.bindings {
			c.publish(u, b, Value{Num: v}, "3", false, c.nextSeq())
		}
		if err := c.flush(context.Background(), u); err != nil {
			t.Fatal(err)
		}
		return db.sets[1.0]["valueAtSource"]
	}
	entry := func(mode string, seconds float64) []bson.M {
		return []bson.M{{"_id": 1.0, "protocolSourceConnectionNumber": 3.0, "scanMode": mode, "intervalSeconds": seconds,
			"until": time.Now().Add(time.Hour)}}
	}
	c.Scan().Apply(time.Now(), entry("throttled", 0.2))
	if v := read(1); v != 1.0 {
		t.Fatalf("first value %v", v)
	}
	if v := read(2); v != 1.0 {
		t.Fatalf("written %v within the interval", v)
	}
	time.Sleep(210 * time.Millisecond)
	if v := read(2); v != 2.0 {
		t.Fatalf("the final value was not written: %v", v)
	}
	c.Scan().Apply(time.Now(), entry("off", 0))
	delete(db.sets, 1.0)
	read(2)
	if !c.publishAllInvalid(context.Background()) || db.sets[1.0] != nil {
		t.Fatalf("written with the scan off: %v", db.sets[1.0])
	}
	c.Scan().Apply(time.Now(), nil)
	if v := read(2); v != 2.0 {
		t.Fatalf("after the return: %v", v)
	}
}

// takenStore refuses the tag names of other connections like the unique index.
type takenStore struct {
	*fakeDB
	taken map[string]bool
}

func (s takenStore) Insert(ctx context.Context, doc bson.M) error {
	if s.taken[doc["tag"].(string)] {
		return mongo.WriteException{WriteErrors: []mongo.WriteError{{Code: 11000, Message: "E11000 duplicate key"}}}
	}
	return s.fakeDB.Insert(ctx, doc)
}

func TestInsertUniqueSkipsNamesOfOtherConnections(t *testing.T) {
	s := takenStore{fakeDB: newFakeDB(), taken: map[string]bool{"X": true, "X~2": true}}
	names := map[string]bool{}
	_, err := insertUnique(context.Background(), s, names, "X", func(tag string, id float64) bson.M {
		return bson.M{"_id": id, "tag": tag}
	})
	if err != nil || s.byTag("X~3") == nil {
		t.Fatalf("err %v, tags %v", err, s.tags)
	}
}

// A standby node keeps what it reads but writes nothing; what it read is
// written once it takes over, even if unchanged from what it wrote before.
func TestStandbyPublication(t *testing.T) {
	sink := &memSink{}
	c := NewConnection(Normalize(bson.M{"protocolConnectionNumber": 3.0}), sink)
	active := true
	c.Active = func() bool { return active }
	addr, err := ParseAddress("103/W")
	if err != nil {
		t.Fatal(err)
	}
	b := &binding{ID: 1.0, Tag: "T", Unit: 1, Addr: addr}
	c.bindings, c.byID = []*binding{b}, map[string]*binding{"1": b}
	read := func(v float64) {
		u := newUpdater(3)
		c.publish(u, b, Value{Num: v}, "3", false, c.nextSeq())
		if err := c.flush(context.Background(), u); err != nil {
			t.Fatal(err)
		}
	}
	read(5)
	active = false
	read(5)
	read(6)
	if c.publishAllInvalid(context.Background()) || sink.n != 1 {
		t.Fatalf("standby wrote %d time(s)", sink.n-1)
	}
	active = true
	read(6)
	read(6)
	if sink.n != 2 {
		t.Fatalf("%d writes, want 2", sink.n)
	}
}

type memSink struct{ n int }

func (s *memSink) Apply(context.Context, []clientapp.RtOp) error { s.n++; return nil }
