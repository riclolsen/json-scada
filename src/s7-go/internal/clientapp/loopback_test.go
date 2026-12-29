/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The driver against the S7 server of the library, through a relay that can
// lose the answers or refuse the requests.

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/otfabric/go-s7comm/server"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// fakeDB stands for realtimeData and commandsQueue.
type fakeDB struct {
	mu    sync.Mutex
	docs  []bson.M
	sets  map[any]bson.M // last sourceDataUpdate per _id
	acks  map[any]string
	ackOK map[any]bool

	claimed  map[any]bool // commands taken
	claimErr error
}

func newFakeDB(docs ...bson.M) *fakeDB {
	return &fakeDB{docs: docs, sets: map[any]bson.M{}, acks: map[any]string{}, ackOK: map[any]bool{}, claimed: map[any]bool{}}
}

func (f *fakeDB) Apply(_ context.Context, ops []Op) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, op := range ops {
		f.sets[op.ID] = op.Set["sourceDataUpdate"].(bson.M)
	}
	return nil
}

func (f *fakeDB) Watch(ctx context.Context, _ float64, _ func(bson.M)) { <-ctx.Done() }

func (f *fakeDB) Claim(_ context.Context, id any) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.claimErr != nil {
		return false, f.claimErr
	}
	if f.claimed[id] {
		return false, nil
	}
	f.claimed[id] = true
	return true, nil
}

func (f *fakeDB) Ack(_ context.Context, id any, ok bool, desc string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.acks[id], f.ackOK[id] = desc, ok
	return nil
}

func (f *fakeDB) bindings(context.Context) ([]bson.M, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]bson.M(nil), f.docs...), nil
}

func (f *fakeDB) set(docs ...bson.M) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.docs = docs
}

func (f *fakeDB) value(id float64) bson.M {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sets[id]
}

// is tells whether a tag has a valid value.
func (f *fakeDB) is(id, v float64) bool {
	d := f.value(id)
	return d != nil && d["valueAtSource"] == v && d["invalidAtSource"] == false
}

func (f *fakeDB) invalid(id float64) bool {
	d := f.value(id)
	return d != nil && d["invalidAtSource"] == true
}

func tagDoc(id float64, addr, asdu string) bson.M {
	return bson.M{"_id": id, "tag": "PLC_" + addr, "origin": "supervised", "protocolSourceObjectAddress": addr, "protocolSourceASDU": asdu}
}

type testPLC struct {
	srv *server.Server
	// addr is the address of the relay.
	addr  string
	mute  atomic.Bool // loses the answers of the PLC
	deny  atomic.Bool // answers every request as a CPU without PUT/GET access
	mu    sync.Mutex
	conns []net.Conn
	ln    net.Listener
}

func startPLC(t *testing.T) *testPLC {
	t.Helper()
	srv, err := server.New(server.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{srv.RegisterDB(1, make([]byte, 100), server.AreaOptions{}), srv.RegisterDB(2, make([]byte, 1000), server.AreaOptions{}),
		srv.RegisterDB(3, make([]byte, 10), server.AreaOptions{ReadOnly: true}), srv.RegisterArea(server.AreaMerkers, make([]byte, 64), server.AreaOptions{}),
		srv.RegisterArea(server.AreaTimers, make([]byte, 20), server.AreaOptions{}), srv.RegisterArea(server.AreaCounters, make([]byte, 20), server.AreaOptions{})} {
		if err != nil {
			t.Fatal(err)
		}
	}
	back, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _ = srv.Serve(ctx, back) }()
	p := &testPLC{srv: srv}
	p.listen(t, "127.0.0.1:0", back.Addr().String())
	t.Cleanup(func() { cancel(); p.stop(); _ = srv.Close() })
	return p
}

// frame reads one TPKT frame.
func frame(r io.Reader) ([]byte, error) {
	h := make([]byte, 4)
	if _, err := io.ReadFull(r, h); err != nil {
		return nil, err
	}
	b := make([]byte, binary.BigEndian.Uint16(h[2:]))
	copy(b, h)
	_, err := io.ReadFull(r, b[4:])
	return b, err
}

func (p *testPLC) listen(t *testing.T, addr, back string) {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	p.ln, p.addr = ln, ln.Addr().String()
	go func() {
		for {
			in, err := ln.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", back)
			if err != nil {
				_ = in.Close()
				continue
			}
			p.mu.Lock()
			p.conns = append(p.conns, in, out)
			p.mu.Unlock()
			go p.relay(in, out, false)
			go p.relay(out, in, true)
		}
	}()
}

func (p *testPLC) relay(from, to net.Conn, answers bool) {
	defer from.Close()
	defer to.Close()
	for {
		b, err := frame(from)
		if err != nil {
			return
		}
		if answers && p.mute.Load() {
			continue
		}
		// a Read Var or Write Var job
		if !answers && p.deny.Load() && len(b) > 17 && b[8] == 1 && (b[17] == 4 || b[17] == 5) {
			r := []byte{3, 0, 0, 19, 2, 0xF0, 0x80, 0x32, 2, 0, 0, b[11], b[12], 0, 0, 0, 0, 0x81, 0x04}
			if _, err := from.Write(r); err != nil {
				return
			}
			continue
		}
		if _, err := to.Write(b); err != nil {
			return
		}
	}
}

// cut closes the connections; stop also refuses new ones.
func (p *testPLC) cut() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range p.conns {
		_ = c.Close()
	}
	p.conns = nil
}

func (p *testPLC) stop() {
	_ = p.ln.Close()
	p.cut()
}

func (p *testPLC) write(t *testing.T, db, start int, data ...byte) {
	t.Helper()
	area := server.AreaDB
	if db == 0 {
		area = server.AreaMerkers
	}
	if err := p.srv.Write(area, db, start, data); err != nil {
		t.Fatal(err)
	}
}

func (p *testPLC) read(t *testing.T, db, start, size int) string {
	t.Helper()
	b, err := p.srv.Read(server.AreaDB, db, start, size)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func startDriver(t *testing.T, db *fakeDB, over bson.M) (*Connection, *jssecevents.Writer) {
	t.Helper()
	doc := bson.M{"protocolConnectionNumber": 7.0, "name": "PLC", "pollingInterval": 50.0, "timeoutMs": 500.0, "peerIdentification": false, "commandsEnabled": true}
	for k, v := range over {
		doc[k] = v
	}
	cfg := Normalize(doc)
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	c := NewConnection(cfg, db)
	c.Commands, c.LoadBindings = db, db.bindings
	w := jssecevents.NewWriter(256)
	c.SetSecurity(w, jssecevents.Origin{ProtocolDriver: App.Name}, nil)
	if err := c.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	c.Start()
	t.Cleanup(c.Stop)
	return c, w
}

func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatalf("%s: not in time", what)
}

func online(c *Connection) func() bool { return func() bool { _, on := c.StatsDoc(); return on } }

func events(w *jssecevents.Writer) map[string][]jssecevents.Event {
	out := map[string][]jssecevents.Event{}
	for {
		select {
		case e := <-w.C():
			out[e.Kind] = append(out[e.Kind], e)
		default:
			return out
		}
	}
}

func TestPolling(t *testing.T) {
	t.Parallel()
	plc := startPLC(t)
	plc.write(t, 1, 0, 0x05, 0, 0xFF, 0xFE, 0x41, 0x20, 0, 0)
	plc.write(t, 2, 600, append([]byte{254, 2}, "OK"...)...)
	plc.write(t, 0, 10, 0x80)
	if err := plc.srv.Write(server.AreaTimers, 0, 2, []byte{0x21, 0x27}); err != nil {
		t.Fatal(err)
	}
	db := newFakeDB(tagDoc(1, "DB1.DBX0.2", ""), tagDoc(2, "DB1.DBW2", "int"), tagDoc(3, "DB1.DBD4", "real"), tagDoc(4, "M10.7", ""),
		tagDoc(5, "T1", ""), tagDoc(6, "DB2.DBB600", "string"), tagDoc(7, "DB2.DBW0", ""), tagDoc(8, "nonsense", ""))
	c, _ := startDriver(t, db, bson.M{"ipAddresses": bson.A{plc.addr}, "maxPduSize": 240.0})
	for id, v := range map[float64]float64{1: 1, 2: -2, 3: 10, 4: 1, 5: 127000, 7: 0} {
		eventually(t, fmt.Sprintf("tag %v", id), func() bool { return db.is(id, v) })
	}
	eventually(t, "the string", func() bool { return db.value(6)["valueStringAtSource"] == "OK" })
	if v := db.value(3); v["causeOfTransmissionAtSource"] != cotInterrogate || v["asduAtSource"] != "real" || v["originator"] != "S7|7" {
		t.Errorf("%v", v)
	}
	plc.write(t, 1, 2, 0, 9)
	eventually(t, "the change", func() bool { return db.is(2, 9) })
	if v := db.value(2)["causeOfTransmissionAtSource"]; v != cotSpontaneous {
		t.Errorf("cause %v", v)
	}
	st, on := c.StatsDoc()
	if !on || st["tags"] != 7 || st["tagsRefused"] != 0 || st["pduSize"] != 240 || st["address"] != plc.addr {
		t.Errorf("%v %v", on, st)
	}

	// a new tag is read without waiting for the integrity read
	db.set(append(db.docs, tagDoc(9, "DB1.DBB3", ""))...)
	if err := c.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the new tag", func() bool { return db.is(9, 9) })
}

// A tag past the end of its data block, or of one that does not exist, is
// invalid and spoils no other.
func TestRefusedTags(t *testing.T) {
	t.Parallel()
	plc := startPLC(t)
	plc.write(t, 1, 96, 0, 1, 0, 2)
	db := newFakeDB(tagDoc(1, "DB1.DBW96", ""), tagDoc(2, "DB1.DBW98", ""), tagDoc(3, "DB1.DBW100", ""), tagDoc(4, "DB99.DBW0", ""), tagDoc(5, "MW0", ""))
	c, w := startDriver(t, db, bson.M{"ipAddresses": bson.A{plc.addr}})
	eventually(t, "the good tags", func() bool { return db.is(1, 1) && db.is(2, 2) && db.is(5, 0) })
	eventually(t, "the bad tags", func() bool { return db.invalid(3) && db.invalid(4) })
	plc.write(t, 1, 96, 0, 3)
	eventually(t, "the change", func() bool { return db.is(1, 3) })
	eventually(t, "the count", func() bool { st, _ := c.StatsDoc(); return st["tagsRefused"] == 2 })
	st, _ := c.StatsDoc()
	ex := st["exceptions"].(int64)
	time.Sleep(300 * time.Millisecond)
	if st, on := c.StatsDoc(); st["exceptions"] != ex || !on || st["sessions"] != int64(1) {
		t.Errorf("the refused tags are read with every poll: %v", st)
	}
	ev := events(w)[KindAccessObjectNonexistent]
	if len(ev) != 2 || ev[0].PeerAddress != plc.addr {
		t.Errorf("events %+v", ev)
	}
	// the data block is loaded later
	if err := plc.srv.RegisterDB(99, []byte{0, 7}, server.AreaOptions{}); err != nil {
		t.Fatal(err)
	}
	c.requestGI()
	eventually(t, "the new data block", func() bool { return db.is(4, 7) })
}

func TestReconnection(t *testing.T) {
	t.Parallel()
	a, b := startPLC(t), startPLC(t)
	b.write(t, 1, 0, 0, 2)
	a.write(t, 1, 0, 0, 1)
	db := newFakeDB(tagDoc(1, "DB1.DBW0", ""))
	c, _ := startDriver(t, db, bson.M{"ipAddresses": bson.A{a.addr, b.addr}})
	eventually(t, "the first address", func() bool { return db.is(1, 1) })
	a.cut()
	eventually(t, "a new session", func() bool { st, on := c.StatsDoc(); return on && st["sessions"] == int64(2) })
	eventually(t, "the value again", func() bool { return db.is(1, 1) })
	a.stop()
	eventually(t, "the second address", func() bool { return db.is(1, 2) })
	b.mute.Store(true) // the link is up and nothing answers
	eventually(t, "the invalid tag", func() bool { return db.invalid(1) })
	if v := db.value(1); v["valueAtSource"] != 2.0 {
		t.Errorf("the last value is lost: %v", v)
	}
	if _, on := c.StatsDoc(); on {
		t.Error("connected without an answer")
	}
	b.mute.Store(false)
	eventually(t, "the return", func() bool { return db.is(1, 2) })
}

func TestNoTags(t *testing.T) {
	t.Parallel()
	plc := startPLC(t)
	c, _ := startDriver(t, newFakeDB(), bson.M{"ipAddresses": bson.A{plc.addr}})
	eventually(t, "the session", online(c))
	plc.mute.Store(true)
	eventually(t, "the dead link", func() bool { return !online(c)() })
}

func TestAccessOff(t *testing.T) {
	t.Parallel()
	plc := startPLC(t)
	plc.deny.Store(true)
	db := newFakeDB(tagDoc(1, "DB1.DBW0", ""), tagDoc(2, "MW0", ""))
	c, w := startDriver(t, db, bson.M{"ipAddresses": bson.A{plc.addr}})
	eventually(t, "the invalid tags", func() bool { return db.invalid(1) && db.invalid(2) })
	st, on := c.StatsDoc()
	if on || !strings.Contains(st["lastError"].(string), "PUT/GET") {
		t.Errorf("%v %v", on, st)
	}
	if ev := events(w)[KindAccessReadDenied]; len(ev) != 1 || ev[0].PeerAddress != plc.addr {
		t.Errorf("events %+v", ev)
	}
	plc.deny.Store(false)
	eventually(t, "the values", func() bool { return db.is(1, 0) && db.is(2, 0) })
}

func command(t *testing.T, c *Connection, db *fakeDB, over bson.M) (bool, string) {
	t.Helper()
	id := bson.NewObjectID()
	doc := bson.M{"_id": id, "tag": "CMD", "timeTag": bson.NewDateTimeFromTime(time.Now())}
	for k, v := range over {
		doc[k] = v
	}
	c.HandleCommand(context.Background(), doc)
	db.mu.Lock()
	defer db.mu.Unlock()
	return db.ackOK[id], db.acks[id]
}

func TestCommands(t *testing.T) {
	t.Parallel()
	plc := startPLC(t)
	plc.write(t, 1, 10, 0xFF)
	plc.write(t, 1, 40, 5, 0, 'x', 'x', 'x', 'x', 'x', 'Z')
	cmd := func(id float64, addr, asdu string, k1, k2 float64) bson.M {
		d := tagDoc(id, addr, asdu)
		d["origin"], d["kconv1"], d["kconv2"] = "command", k1, k2
		return d
	}
	db := newFakeDB(tagDoc(1, "DB1.DBX10.3", ""), tagDoc(2, "DB1.DBD20", "real"), tagDoc(3, "DB1.DBB40", "string[5]"),
		cmd(11, "DB1.DBX10.3", "", 1, 0), cmd(12, "DB1.DBW30", "int", 0.1, 5), cmd(13, "DB1.DBX10.4", "", -1, 0))
	c, w := startDriver(t, db, bson.M{"ipAddresses": bson.A{plc.addr}, "pollingInterval": 60000.0})
	eventually(t, "the session", online(c))
	eventually(t, "the values", func() bool { return db.value(1) != nil && db.is(2, 0) })
	events(w)

	send := func(want string, over bson.M) {
		t.Helper()
		if ok, desc := command(t, c, db, over); ok != (want == "OK") || !strings.Contains(desc, want) {
			t.Errorf("%v: %v %q, want %q", over, ok, desc, want)
		}
	}
	send("OK", bson.M{"protocolSourceObjectAddress": "DB1.DBX10.3", "value": 0.0, "pointKey": 11.0})
	if got := plc.read(t, 1, 10, 1); got != "\xF7" { // the other bits stay
		t.Errorf("bit write left % X", got)
	}
	eventually(t, "the bit read back", func() bool { return db.is(1, 0) }) // not the poll: it is a minute away
	send("OK", bson.M{"protocolSourceObjectAddress": "DB1.DBX10.4", "value": 1.0, "pointKey": 13.0})
	if got := plc.read(t, 1, 10, 1); got != "\xE7" {
		t.Errorf("inverted bit write left % X", got)
	}
	send("OK", bson.M{"protocolSourceObjectAddress": "DB1.DBD20", "protocolSourceASDU": "real", "value": 1.5})
	eventually(t, "the real read back", func() bool { return db.is(2, 1.5) })
	send("OK", bson.M{"protocolSourceObjectAddress": "DB1.DBW30", "protocolSourceASDU": "int", "value": 25.0, "pointKey": 12.0})
	if got := plc.read(t, 1, 30, 2); got != "\x00\xC8" {
		t.Errorf("scaled write % X", got)
	}
	send("OK", bson.M{"protocolSourceObjectAddress": "DB1.DBB40", "protocolSourceASDU": "string[5]", "valueString": "abc"})
	if got := plc.read(t, 1, 40, 8); got != "\x05\x03abcxxZ" {
		t.Errorf("string write %q", got)
	}
	eventually(t, "the string read back", func() bool { return db.value(3)["valueStringAtSource"] == "abc" })
	if ev := events(w); len(ev) != 0 {
		t.Errorf("events of good commands: %v", ev)
	}

	before := plc.read(t, 1, 0, 100)
	for _, x := range []struct {
		want, kind string
		over       bson.M
	}{
		{"takes 5", KindCmdRejected, bson.M{"protocolSourceObjectAddress": "DB1.DBB40", "protocolSourceASDU": "string[20]", "valueString": "123456"}},
		{"valueString", KindCmdRejected, bson.M{"protocolSourceObjectAddress": "DB1.DBB40", "protocolSourceASDU": "string[5]", "value": 1.0}},
		{"out of range", KindCmdRejected, bson.M{"protocolSourceObjectAddress": "DB1.DBW0", "protocolSourceASDU": "int", "value": 40000.0}},
		{"0 or 1", KindCmdRejected, bson.M{"protocolSourceObjectAddress": "DB1.DBX0.0", "value": 2.0}},
		{"invalid command value", KindCmdRejected, bson.M{"protocolSourceObjectAddress": "DB1.DBX0.0"}},
		{"invalid command value", KindCmdRejected, bson.M{"protocolSourceObjectAddress": "DB1.DBX0.0", "value": ""}},
		{"timeTag", KindCmdRejected, bson.M{"protocolSourceObjectAddress": "DB1.DBX0.0", "value": 1.0, "timeTag": nil}},
		{"expired", KindCmdStaleTime, bson.M{"protocolSourceObjectAddress": "DB1.DBX0.0", "value": 1.0, "timeTag": bson.NewDateTimeFromTime(time.Now().Add(-time.Minute))}},
		{"invalid object address", KindCmdObjectUnknown, bson.M{"protocolSourceObjectAddress": "", "value": 1.0}},
		{"read-only", KindCmdRejected, bson.M{"protocolSourceObjectAddress": "T1", "value": 1.0}},
		{"cannot be commanded", KindCmdRejected, bson.M{"protocolSourceObjectAddress": "DB1.DBB0", "protocolSourceASDU": "dtl", "value": 1.0}},
		{"past the end", KindCmdObjectUnknown, bson.M{"protocolSourceObjectAddress": "DB1.DBW200", "value": 1.0}},
		{"access denied", KindCmdRejected, bson.M{"protocolSourceObjectAddress": "DB3.DBW0", "value": 1.0}},
	} {
		send(x.want, x.over)
		if ev := events(w); len(ev[x.kind]) != 1 {
			t.Errorf("%v: events %v, want %s", x.over, ev, x.kind)
		}
	}
	if plc.read(t, 1, 0, 100) != before {
		t.Error("a refused command wrote")
	}

	c.Active = func() bool { return false }
	if ok, desc := command(t, c, db, bson.M{"protocolSourceObjectAddress": "DB1.DBW0", "value": 1.0}); ok || desc != "" {
		t.Errorf("inactive node: %v %q", ok, desc)
	}
	c.Active = nil

	// the answer of the write is lost: it may have been executed, and is not
	// repeated
	plc.mute.Store(true)
	send("may have been executed", bson.M{"protocolSourceObjectAddress": "DB1.DBW0", "value": 7.0})
	if got := plc.read(t, 1, 0, 2); got != "\x00\x07" {
		t.Errorf("% X", got)
	}
	eventually(t, "the link found down", func() bool { return db.invalid(2) })
	send("no connection", bson.M{"protocolSourceObjectAddress": "DB1.DBW0", "value": 8.0})
}

// A command waiting for its turn is dropped when the node stops being active,
// even if it becomes active again.
func TestCommandRevoked(t *testing.T) {
	t.Parallel()
	plc := startPLC(t)
	db := newFakeDB()
	c, _ := startDriver(t, db, bson.M{"ipAddresses": bson.A{plc.addr}, "pollingInterval": 60000.0})
	eventually(t, "the session", online(c))
	c.io.Lock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		if ok, desc := command(t, c, db, bson.M{"protocolSourceObjectAddress": "DB1.DBW0", "value": 1.0}); ok || !strings.Contains(desc, "no longer the active") {
			t.Errorf("%v %q", ok, desc)
		}
	}()
	time.Sleep(100 * time.Millisecond)
	c.Revoke()
	c.io.Unlock()
	<-done
	if plc.read(t, 1, 0, 2) != "\x00\x00" {
		t.Error("written")
	}
}

func TestCommandsDisabled(t *testing.T) {
	t.Parallel()
	plc := startPLC(t)
	db := newFakeDB()
	c, _ := startDriver(t, db, bson.M{"ipAddresses": bson.A{plc.addr}, "commandsEnabled": false})
	eventually(t, "the session", online(c))
	if ok, desc := command(t, c, db, bson.M{"protocolSourceObjectAddress": "DB1.DBW0", "value": 1.0}); ok || desc != "" {
		t.Errorf("%v %q", ok, desc)
	}
	cl, _ := c.session()
	if err := cl.WriteDB(context.Background(), 1, 0, []byte{1}); err == nil {
		t.Error("the client can write")
	}
}

// The server has no identification: the driver works without it.
func TestNoIdentification(t *testing.T) {
	t.Parallel()
	plc := startPLC(t)
	db := newFakeDB(tagDoc(1, "DB1.DBW0", ""))
	c, _ := startDriver(t, db, bson.M{"ipAddresses": bson.A{plc.addr}, "peerIdentification": true})
	eventually(t, "the value", func() bool { return db.is(1, 0) })
	if id := c.PeerIdentity(); id == nil || id["address"] != plc.addr {
		t.Errorf("%v", id)
	}
}

func TestIdentityChanges(t *testing.T) {
	old := lookupMAC
	defer func() { lookupMAC = old }()
	lookupMAC = func(netip.Addr) string { return "00:1c:06:00:00:01" }
	c := NewConnection(Normalize(bson.M{}), newFakeDB())
	w := jssecevents.NewWriter(16)
	c.SetSecurity(w, jssecevents.Origin{}, nil)
	e := Endpoint{"10.0.0.1", 102}
	seen := func(c *Connection, dev string) {
		c.secIdentified(e, bson.M{}, map[string]string{"device|" + e.String(): dev})
	}
	seen(c, "A")
	seen(c, "A")
	if ev := events(w); len(ev) != 1 || len(ev[KindPeerIdentified]) != 1 {
		t.Errorf("first identification: %v", ev)
	}
	// after a restart the stored identity is the reference
	raw, err := bson.Marshal(bson.M{"stats": bson.M{"peerIdentity": c.PeerIdentity()}})
	if err != nil {
		t.Fatal(err)
	}
	var doc bson.M
	if err := bson.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	c = NewConnection(Normalize(doc), newFakeDB())
	c.SetSecurity(w, jssecevents.Origin{}, nil)
	seen(c, "B")
	lookupMAC = func(netip.Addr) string { return "00:1c:06:00:00:02" }
	seen(c, "B")
	ev := events(w)
	if len(ev) != 2 || len(ev[KindPeerIdentityChanged]) != 1 || ev[KindPeerIdentityChanged][0].Previous != "A" || len(ev[KindPeerMACChanged]) != 1 {
		t.Errorf("changes: %v", ev)
	}
}
