/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Commands against the simulated PLC of go-ads. Every test counts the writes
// that reach the server: a command is sent once or not at all.

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/otfabric/go-ads/adscodec"
	"github.com/otfabric/go-ads/server"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type outcome struct {
	ok   bool
	text string
}

// fakeStore is a commandsQueue.
type fakeStore struct {
	mu      sync.Mutex
	claimed map[any]bool
	acks    map[any]outcome
	onClaim func()
	insert  chan bson.M
}

func newFakeStore() *fakeStore {
	return &fakeStore{claimed: map[any]bool{}, acks: map[any]outcome{}, insert: make(chan bson.M, 10)}
}

func (f *fakeStore) Watch(ctx context.Context, _ float64, onInsert func(bson.M)) {
	for {
		select {
		case <-ctx.Done():
			return
		case doc := <-f.insert:
			onInsert(doc)
		}
	}
}

func (f *fakeStore) Claim(_ context.Context, id any) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.claimed[id] {
		return false, nil
	}
	f.claimed[id] = true
	if f.onClaim != nil {
		f.onClaim()
	}
	return true, nil
}

func (f *fakeStore) Ack(_ context.Context, id any, ok bool, desc string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.acks[id] = outcome{ok, desc}
	return nil
}

func (f *fakeStore) got(id any) (outcome, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.acks[id]
	return o, ok
}

// plc is a simulated PLC that counts the writes and can spoil them.
type plc struct {
	s      *server.Server
	mu     sync.Mutex
	writes int
	fault  *server.Fault // of the writes
}

func (p *plc) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.writes
}

func (p *plc) spoil(f *server.Fault) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fault = f
}

func (p *plc) value(t *testing.T, name string) []byte {
	t.Helper()
	b, err := p.s.Value(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func commandPLC(t *testing.T) *plc {
	p := &plc{s: plcWithTypes(t)}
	if err := p.s.AddSymbol(server.Symbol{Name: "Main.locked", Type: "INT"}); err != nil {
		t.Fatal(err)
	}
	p.s.SetFaults(func(r server.FaultRequest) (server.Fault, bool) {
		for _, it := range r.Items {
			if it.Operation == server.OperationWrite {
				p.mu.Lock()
				defer p.mu.Unlock()
				p.writes++
				if p.fault != nil {
					return *p.fault, true
				}
				break
			}
		}
		return server.Fault{}, false
	})
	return p
}

// commander is a connected driver that accepts commands. Its count tag is
// scaled: the value sent is (value - 10) / 2.
func commander(t *testing.T, p *plc, over bson.M) (*Connection, *fakeDB, *fakeStore) {
	t.Helper()
	cmdTag := tagDoc(100, "Main.count", "")
	cmdTag["origin"], cmdTag["kconv1"], cmdTag["kconv2"] = "command", 2.0, 10.0
	db := newFakeDB(tagDoc(1, "Main.flag", ""), tagDoc(2, "Main.count", ""), tagDoc(3, "Main.color", ""),
		tagDoc(4, "%MB0", "BYTE"), cmdTag)
	doc := bson.M{"ipAddresses": bson.A{serve(t, p.s)}, "commandsEnabled": true}
	for k, v := range over {
		doc[k] = v
	}
	c := newDriver(t, db, doc)
	store := newFakeStore()
	c.Commands = store
	c.Start()
	eventually(t, "connected", func() bool { return db.is(2, -7) })
	return c, db, store
}

var commandID int

func commandDoc(addr string, value any, extra ...any) bson.M {
	commandID++
	d := bson.M{"_id": commandID, "tag": "cmd " + addr, "protocolSourceObjectAddress": addr, "timeTag": time.Now()}
	if s, ok := value.(string); ok {
		d["valueString"] = s
	} else if value != nil {
		d["value"] = value
	}
	for i := 0; i+1 < len(extra); i += 2 {
		d[extra[i].(string)] = extra[i+1]
	}
	return d
}

func run(c *Connection, s *fakeStore, doc bson.M) outcome {
	c.HandleCommand(context.Background(), doc)
	o, _ := s.got(doc["_id"])
	return o
}

func TestCommandsAccepted(t *testing.T) {
	p := commandPLC(t)
	c, db, store := commander(t, p, nil)
	le := binary.LittleEndian
	for _, tc := range []struct {
		doc  bson.M
		name string
		want []byte
	}{
		{commandDoc("Main.flag", 0.0), "Main.flag", []byte{0}},
		{commandDoc("Main.flag", 0.0, "kconv1", -1.0), "Main.flag", []byte{1}},
		{commandDoc("main.COUNT", 30.0, "pointKey", 100.0), "Main.count", le16(10)},
		{commandDoc("Main.count", 2.6, "protocolSourceASDU", "int"), "Main.count", le16(3)},
		{commandDoc("Main.real", 1.25), "Main.real", le32(math.Float32bits(1.25))},
		{commandDoc("Main.name", "Pump 1"), "Main.name", append([]byte("Pump 1"), make([]byte, 5)...)},
		{commandDoc("Main.color", 1.0), "Main.color", le32(1)},
		{commandDoc("Main.level", -5.0), "Main.level", le16(-5)},
		{commandDoc("Main.time", 2500.0), "Main.time", le32(2500)},
		{commandDoc("Main.tod", 3600000.0), "Main.tod", le32(3600000)},
		{commandDoc("Main.date", 172800000.0), "Main.date", le32(172800)},
		{commandDoc("Main.big", 7.0), "Main.big", le.AppendUint64(nil, 7)},
	} {
		n := p.count()
		o := run(c, store, tc.doc)
		if !o.ok || o.text != "OK" || p.count() != n+1 || string(p.value(t, tc.name)) != string(tc.want) {
			t.Errorf("%s: %+v, %d writes, value %x, want %x", tc.doc["tag"], o, p.count()-n, p.value(t, tc.name), tc.want)
		}
	}
	// the supervised tags have what was read back
	eventually(t, "read back", func() bool { return db.is(1, 1) && db.is(2, 3) && db.is(3, 1) })

	// a direct address
	n := p.count()
	o := run(c, store, commandDoc("%MB0", 1.0, "protocolSourceASDU", "BYTE"))
	if !o.ok || p.count() != n+1 {
		t.Errorf("direct: %+v, %d writes", o, p.count()-n)
	}
	eventually(t, "direct read back", func() bool { return db.is(4, 1) })
	if stat(c, "commandsOk") != int64(13) || stat(c, "commandsFailed") != int64(0) {
		t.Error(c.StatsDoc())
	}
}

func TestCommandsNotSent(t *testing.T) {
	p := commandPLC(t)
	c, _, store := commander(t, p, nil)
	old := commandDoc("Main.count", 1.0)
	old["timeTag"] = time.Now().Add(-11 * time.Second)
	noTime := commandDoc("Main.count", 1.0)
	delete(noTime, "timeTag")
	for _, tc := range []struct {
		doc  bson.M
		want string
	}{
		{old, "expired"},
		{noTime, "timeTag"},
		{commandDoc("Main.nothing", 1.0), "no such variable"},
		{commandDoc("Main.locked", 1.0), "read only"},
		{commandDoc("Main.sample", 1.0), "structure or an array"},
		{commandDoc("Main.list", 1.0), "structure or an array"},
		{commandDoc("Main.ptr", 1.0), "read only"},
		{commandDoc("Main.count", 40000.0), "does not fit"},
		{commandDoc("Main.count", nil), "no valid number"},
		{commandDoc("Main.count", math.NaN()), "no valid number"},
		{commandDoc("Main.count", 1e30), "out of the range"},
		{commandDoc("Main.flag", 2.0), "0 or 1"},
		{commandDoc("Main.name", "eleven char"), "does not fit"},
		{commandDoc("Main.name", 1.0), "needs valueString"},
		{commandDoc("Main.color", 2.0), "not a value of the enumeration"},
		{commandDoc("Main.real", 1e300), "does not fit"},
		{commandDoc("Main.count", 1.0, "protocolSourceASDU", "DINT"), "the PLC has type INT"},
		{commandDoc("Main.x\x00", 1.0), "not"},
		{commandDoc("%IW0", 1.0, "protocolSourceASDU", "INT"), "not written"},
		{commandDoc("%QX0.0", 1.0, "protocolSourceASDU", "BOOL"), "not written"},
		{commandDoc("16#F006:0", 1.0, "protocolSourceASDU", "DINT"), "not written"},
		{commandDoc("%MW100", 1.0), "needs its type"},
		{commandDoc("%MB100", 1.0, "protocolSourceASDU", "INT"), "holds 1 bytes"},
		{commandDoc("Main.count", 1.0, "protocolSourceCommonAddress", 999.0), "no runtime at AMS port 999"},
	} {
		o := run(c, store, tc.doc)
		if o.ok || !strings.Contains(o.text, tc.want) {
			t.Errorf("%s %v: %+v, want %q", tc.doc["tag"], tc.doc["value"], o, tc.want)
		}
	}
	p.s.SetState(adscodec.DeviceState{ADS: adscodec.StateStop})
	if o := run(c, store, commandDoc("Main.count", 1.0)); o.ok || !strings.Contains(o.text, "not Run") {
		t.Errorf("stopped PLC: %+v", o)
	}
	if p.count() != 0 {
		t.Errorf("%d writes", p.count())
	}
}

func TestCommandsRefusedByNode(t *testing.T) {
	p := commandPLC(t)
	c, _, store := commander(t, p, nil)
	active := false
	c.Active = func() bool { return active }
	standby := commandDoc("Main.count", 1.0)
	c.HandleCommand(context.Background(), standby)
	if _, ok := store.got(standby["_id"]); ok || store.claimed[standby["_id"]] {
		t.Error("a standby node took a command")
	}
	// the node changes between the claim and the write
	active = true
	store.onClaim = c.Revoke
	if o := run(c, store, commandDoc("Main.count", 1.0)); o.ok || !strings.Contains(o.text, "no longer the active") {
		t.Errorf("revoked: %+v", o)
	}
	store.onClaim = nil
	c.Cfg.CommandsEnabled = false
	off := commandDoc("Main.count", 1.0)
	c.HandleCommand(context.Background(), off)
	if _, ok := store.got(off["_id"]); ok {
		t.Error("a disabled connection took a command")
	}
	if p.count() != 0 {
		t.Errorf("%d writes", p.count())
	}
}

func TestCommandExecutedOnce(t *testing.T) {
	p := commandPLC(t)
	c, _, store := commander(t, p, nil)
	doc := commandDoc("Main.count", 5.0)
	// from the watch, then replayed
	store.insert <- doc
	eventually(t, "ack", func() bool { o, ok := store.got(doc["_id"]); return ok && o.ok })
	c.HandleCommand(context.Background(), doc)
	if p.count() != 1 {
		t.Errorf("%d writes", p.count())
	}
}

func TestCommandFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		fault server.Fault
		want  string
	}{
		"refused":      {server.Fault{Kind: server.FaultRefuse, Code: adscodec.CodeAccessDenied}, "refused by the PLC"},
		"stale handle": {server.Fault{Kind: server.FaultRefuse, Code: adscodec.CodeSymbolVersionInvalid}, "(0x711)"},
		"no answer":    {server.Fault{Kind: server.FaultLoseAnswer}, "may have been executed"},
		"silence":      {server.Fault{Kind: server.FaultSilence}, "may have been executed"},
		"disconnected": {server.Fault{Kind: server.FaultDisconnect}, "may have been executed"},
	} {
		t.Run(name, func(t *testing.T) {
			p := commandPLC(t)
			c, db, store := commander(t, p, bson.M{"timeoutMs": 500.0})
			p.spoil(&tc.fault)
			o := run(c, store, commandDoc("Main.count", 5.0))
			if o.ok || !strings.Contains(o.text, tc.want) {
				t.Errorf("%+v, want %q", o, tc.want)
			}
			// it is not repeated, and the next one is sent
			time.Sleep(200 * time.Millisecond)
			if p.count() != 1 {
				t.Fatalf("%d writes", p.count())
			}
			p.spoil(nil)
			eventually(t, "connected again", func() bool { return c.current() != nil && db.is(2, int16Value(p, t)) })
			if o := run(c, store, commandDoc("Main.count", 6.0)); !o.ok || p.count() != 2 {
				t.Errorf("next command: %+v, %d writes", o, p.count())
			}
		})
	}
}

func int16Value(p *plc, t *testing.T) float64 {
	return float64(int16(binary.LittleEndian.Uint16(p.value(t, "Main.count"))))
}

// The claim is atomic in MongoDB: set ADS_TEST_MONGO to a connection string.
func TestMongoClaim(t *testing.T) {
	uri := os.Getenv("ADS_TEST_MONGO")
	if uri == "" {
		t.Skip("ADS_TEST_MONGO is not set")
	}
	ctx := context.Background()
	cli, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cli.Disconnect(ctx) }()
	coll := cli.Database("ads_go_test").Collection("commandsQueue")
	defer func() { _ = coll.Database().Drop(ctx) }()
	store := MongoCommands{Coll: coll, Name: "test"}
	for id, doc := range []bson.M{{}, {"delivered": true}, {"ackTimeTag": time.Now()}, {"cancelReason": "expired"}} {
		doc["_id"] = id
		if _, err := coll.InsertOne(ctx, doc); err != nil {
			t.Fatal(err)
		}
	}
	var taken atomic.Int32
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() {
			ok, err := store.Claim(ctx, i%4)
			if err != nil {
				t.Error(err)
			}
			if ok {
				taken.Add(1)
			}
		})
	}
	wg.Wait()
	if taken.Load() != 1 {
		t.Errorf("%d claims, want one", taken.Load())
	}
}

func TestCommandWithoutConnection(t *testing.T) {
	db := newFakeDB()
	c := newDriver(t, db, bson.M{"ipAddresses": bson.A{"127.0.0.1:1"}, "commandsEnabled": true})
	store := newFakeStore()
	c.Commands = store
	o := run(c, store, commandDoc("Main.count", 1.0))
	if o.ok || o.text != noConnection {
		t.Error(fmt.Sprintf("%+v", o))
	}
}
