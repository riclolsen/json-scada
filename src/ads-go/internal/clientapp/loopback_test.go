/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The driver against the simulated PLC of the library, directly or through a
// relay that can cut the connection. The interoperability tests
// (interop_test.go) run it against other implementations.

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/otfabric/go-ads/adscodec"
	"github.com/otfabric/go-ads/ams"
	"github.com/otfabric/go-ads/discovery"
	"github.com/otfabric/go-ads/server"

	"go.mongodb.org/mongo-driver/v2/bson"
)

var (
	plcNetID   = ams.NetID{10, 0, 0, 5, 1, 1}
	localNetID = ams.NetID{127, 0, 0, 1, 1, 1}
	loopback   = netip.MustParseAddr("127.0.0.1")
)

// fakeDB stands for realtimeData.
type fakeDB struct {
	mu   sync.Mutex
	docs []bson.M
	sets map[any]bson.M // last sourceDataUpdate per _id
	n    int            // updates written
}

func newFakeDB(docs ...bson.M) *fakeDB { return &fakeDB{docs: docs, sets: map[any]bson.M{}} }

func (f *fakeDB) Apply(_ context.Context, ops []Op) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, op := range ops {
		f.sets[op.ID] = op.Set["sourceDataUpdate"].(bson.M)
		f.n++
	}
	return nil
}

func (f *fakeDB) bindings(context.Context) ([]bson.M, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.docs, nil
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

func (f *fakeDB) writes() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n
}

// is tells whether a tag has a valid value.
func (f *fakeDB) is(id, v float64) bool {
	s := f.value(id)
	return s != nil && s["valueAtSource"] == v && s["invalidAtSource"] == false
}

func (f *fakeDB) text(id float64, v string) bool {
	s := f.value(id)
	return s != nil && s["valueStringAtSource"] == v && s["invalidAtSource"] == false
}

func (f *fakeDB) invalid(id float64) bool {
	s := f.value(id)
	return s != nil && s["invalidAtSource"] == true
}

func tagDoc(id float64, addr, asdu string) bson.M {
	return bson.M{"_id": id, "tag": "PLC_" + addr, "origin": "supervised", "protocolSourceObjectAddress": addr, "protocolSourceASDU": asdu}
}

func onPort(d bson.M, port float64) bson.M {
	d["protocolSourceCommonAddress"] = port
	return d
}

func newPLC(t *testing.T, port uint16, opts ...server.Option) *server.Server {
	t.Helper()
	s, err := server.New(ams.Addr{NetID: plcNetID, Port: port}, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type served interface {
	Serve(net.Listener) error
	Close() error
}

func serve(t *testing.T, s served) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve(ln)
	t.Cleanup(func() { s.Close() })
	return ln.Addr().String()
}

func routed() server.Option { return server.WithRoute(localNetID, loopback) }

func add(t *testing.T, s *server.Server, name, typ string, data ...byte) {
	t.Helper()
	sym := server.Symbol{Name: name, Type: typ, Writable: true}
	if len(data) > 0 {
		sym.Data = data
	}
	if err := s.AddSymbol(sym); err != nil {
		t.Fatal(err)
	}
}

func le16(v int16) []byte  { return binary.LittleEndian.AppendUint16(nil, uint16(v)) }
func le32(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }

func set(t *testing.T, s *server.Server, name string, data []byte) {
	t.Helper()
	if err := s.SetValue(name, data); err != nil {
		t.Fatal(err)
	}
}

func newDriver(t *testing.T, db *fakeDB, over bson.M) *Connection {
	t.Helper()
	doc := bson.M{"protocolConnectionNumber": 7.0, "name": "PLC", "pollingInterval": 50.0, "timeoutMs": 1000.0,
		"amsNetId": plcNetID.String()}
	for k, v := range over {
		doc[k] = v
	}
	cfg := Normalize(doc)
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	c := NewConnection(cfg, db)
	c.LoadBindings = db.bindings
	if err := c.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Stop)
	return c
}

func startDriver(t *testing.T, db *fakeDB, addr string, over bson.M) *Connection {
	t.Helper()
	doc := bson.M{"ipAddresses": bson.A{addr}}
	for k, v := range over {
		doc[k] = v
	}
	c := newDriver(t, db, doc)
	c.Start()
	return c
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

func stat(c *Connection, key string) any { d, _ := c.StatsDoc(); return d[key] }

func lastError(c *Connection, part string) func() bool {
	return func() bool { return strings.Contains(stat(c, "lastError").(string), part) }
}

// plcWithTypes has a variable of each kind the driver converts.
func plcWithTypes(t *testing.T) *server.Server {
	s := newPLC(t, 851, routed())
	err := s.AddTypes(
		adscodec.DataType{Name: "E_Color", Type: "DINT", Size: 4, DataType: 3,
			Flags: adscodec.TypeFlagDataType | adscodec.TypeFlagEnum,
			Enum:  []adscodec.EnumValue{{Name: "Red", Value: int64(1)}, {Name: "Green", Value: int64(3)}}},
		adscodec.DataType{Name: "T_Level", Type: "INT", Size: 2, DataType: 2, Flags: adscodec.TypeFlagDataType},
		adscodec.DataType{Name: "ST_Sample", Size: 8, DataType: 65, Flags: adscodec.TypeFlagDataType,
			Members: []adscodec.DataType{{Name: "on", Type: "BOOL", Size: 1, DataType: 33, Flags: adscodec.TypeFlagDataItem},
				{Name: "since", Type: "TIME", Size: 4, Offset: 4, DataType: 19, Flags: adscodec.TypeFlagDataItem}}},
		adscodec.DataType{Name: "ARRAY [0..2] OF INT", Type: "INT", Size: 6, DataType: 2, Flags: adscodec.TypeFlagDataType,
			Dimensions: []adscodec.Dimension{{Lower: 0, Length: 3}}},
	)
	if err != nil {
		t.Fatal(err)
	}
	add(t, s, "Main.flag", "BOOL", 1)
	add(t, s, "Main.count", "INT", le16(-7)...)
	add(t, s, "Main.real", "REAL", le32(math.Float32bits(0.1))...)
	add(t, s, "Main.big", "ULINT", binary.LittleEndian.AppendUint64(nil, 1<<60+1)...)
	add(t, s, "Main.name", "STRING(10)", append([]byte("21.5"), make([]byte, 7)...)...)
	add(t, s, "Main.time", "TIME", le32(1500)...)
	add(t, s, "Main.tod", "TIME_OF_DAY", le32(3723000)...)
	add(t, s, "Main.date", "DATE_AND_TIME", le32(86400)...)
	add(t, s, "Main.color", "E_Color", le32(3)...)
	add(t, s, "Main.level", "T_Level", le16(42)...)
	add(t, s, "Main.sample", "ST_Sample", 1, 0, 0, 0, 0xE8, 3, 0, 0)
	add(t, s, "Main.list", "ARRAY [0..2] OF INT", 1, 0, 2, 0, 3, 0)
	if err := s.AddSymbol(server.Symbol{Name: "Main.ptr", Type: "POINTER TO INT", Size: 8}); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTypes(t *testing.T) {
	s := plcWithTypes(t)
	db := newFakeDB(tagDoc(1, "MAIN.FLAG", ""), tagDoc(2, "Main.count", "int"), tagDoc(3, "Main.real", "REAL"),
		tagDoc(4, "Main.big", ""), tagDoc(5, "Main.name", ""), tagDoc(6, "Main.time", "TIME"), tagDoc(7, "Main.tod", "TOD"),
		tagDoc(8, "Main.date", ""), tagDoc(9, "Main.color", ""), tagDoc(10, "Main.level", "INT"),
		tagDoc(11, "Main.sample", ""), tagDoc(12, "Main.list", ""),
		tagDoc(13, "Main.count", ""), // one variable for two tags
	)
	c := startDriver(t, db, serve(t, s), nil)
	eventually(t, "values", func() bool { return db.is(13, -7) && db.value(12) != nil })
	for id, want := range map[float64]struct {
		num  float64
		text string
	}{
		1: {1, "true"}, 2: {-7, "-7"}, 3: {0.1, "0.1"}, 4: {1 << 60, "1152921504606846977"}, 5: {21.5, "21.5"},
		6: {1500, "1.5s"}, 7: {3723000, "01:02:03"}, 8: {86400000, "1970-01-02T00:00:00Z"}, 9: {3, "Green"},
		10: {42, "42"}, 11: {0, `{"on":true,"since":1000}`}, 12: {0, "[1,2,3]"},
	} {
		if !db.is(id, want.num) || !db.text(id, want.text) {
			t.Errorf("tag %v: %v, want %v %q", id, db.value(id), want.num, want.text)
		}
	}
	if v := db.value(11)["valueJsonAtSource"]; v != `{"on":true,"since":1000}` {
		t.Errorf("json %v", v)
	}
	if v := db.value(9); v["asduAtSource"] != "E_Color" || v["causeOfTransmissionAtSource"] != "20" ||
		v["timeTagAtSource"] != nil || v["timeTagAtSourceOk"] != false {
		t.Errorf("%v", v)
	}
	set(t, s, "Main.count", le16(8))
	eventually(t, "change", func() bool { return db.is(2, 8) && db.is(13, 8) })
	if cot := db.value(2)["causeOfTransmissionAtSource"]; cot != "3" {
		t.Errorf("cause %v", cot)
	}
	// unchanged values are not written again
	time.Sleep(200 * time.Millisecond)
	n := db.writes()
	time.Sleep(300 * time.Millisecond)
	if db.writes() != n {
		t.Errorf("%d writes of unchanged values", db.writes()-n)
	}
	if stat(c, "tagsRefused") != 0 || stat(c, "localAmsNetId") != localNetID.String() {
		d, _ := c.StatsDoc()
		t.Error(d)
	}
}

// Thousands of variables, read with several requests.
func TestManyTags(t *testing.T) {
	const n = 2000
	s := newPLC(t, 851, routed())
	docs := []bson.M{}
	for i := range n {
		add(t, s, fmt.Sprintf("Main.v%d", i), "INT", le16(int16(i))...)
		docs = append(docs, tagDoc(float64(i+1), fmt.Sprintf("Main.v%d", i), ""))
	}
	db := newFakeDB(docs...)
	c := startDriver(t, db, serve(t, s), nil)
	all := func(add int) func() bool {
		return func() bool {
			for i := range n {
				if !db.is(float64(i+1), float64(i+add)) {
					return false
				}
			}
			return true
		}
	}
	eventually(t, "all values", all(0))
	for i := range n {
		set(t, s, fmt.Sprintf("Main.v%d", i), le16(int16(i+1)))
	}
	eventually(t, "all changes", all(1))
	// tags removed and added while connected
	db.set(docs[1000:]...)
	if err := c.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	eventually(t, "fewer tags", func() bool { return stat(c, "runtimes").(bson.M)["851"].(bson.M)["tags"] == 1000 })
	db.set(docs...)
	if err := c.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	set(t, s, "Main.v0", le16(100))
	eventually(t, "tags back", func() bool { return db.is(1, 100) })
	if stat(c, "errors") != int64(0) || stat(c, "sessions") != int64(1) {
		d, _ := c.StatsDoc()
		t.Error(d)
	}
}

// sumRelay passes a connection to back and, while told to, spoils the sum
// commands: a server that refuses them, or one that does not answer them.
func sumRelay(t *testing.T, back string, mode *atomic.Int32) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			in, err := l.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", back)
			if err != nil {
				in.Close()
				return
			}
			go func() {
				_, _ = io.Copy(in, out)
				in.Close()
			}()
			go func() {
				defer out.Close()
				for {
					frame := make([]byte, 6) // AMS/TCP header
					if _, err := io.ReadFull(in, frame); err != nil {
						return
					}
					frame = append(frame, make([]byte, binary.LittleEndian.Uint32(frame[2:]))...)
					if _, err := io.ReadFull(in, frame[6:]); err != nil {
						return
					}
					// a read or read-write of an index group 0xF080 to 0xF084
					if len(frame) >= 42 {
						cmd := binary.LittleEndian.Uint16(frame[22:])
						group := binary.LittleEndian.Uint32(frame[38:])
						if (cmd == 2 || cmd == 9) && group >= 0xF080 && group <= 0xF084 {
							switch mode.Load() {
							case sumsRefused:
								binary.LittleEndian.PutUint32(frame[38:], 0xF0FF)
							case sumsSilent:
								continue
							}
						}
					}
					if _, err := out.Write(frame); err != nil {
						return
					}
				}
			}()
		}
	}()
	return l.Addr().String()
}

const (
	sumsRefused = iota + 1
	sumsSilent
)

func TestChangeToSingle(t *testing.T) {
	for name, how := range map[string]int32{"refused": sumsRefused, "silent": sumsSilent} {
		t.Run(name, func(t *testing.T) {
			s := plcWithTypes(t)
			var mode atomic.Int32
			mode.Store(how)
			db := newFakeDB(tagDoc(1, "Main.count", ""), tagDoc(2, "Main.nope", ""), tagDoc(3, "Main.color", ""))
			c := startDriver(t, db, sumRelay(t, serve(t, s), &mode), bson.M{"timeoutMs": 500.0})
			eventually(t, "values", func() bool { return db.is(1, -7) && db.invalid(2) && db.text(3, "Green") })
			if stat(c, "singleRequests") != true || stat(c, "sessions") != int64(2) {
				d, _ := c.StatsDoc()
				t.Error(d)
			}
		})
	}
}

// A device that has answered grouped requests keeps them when one is lost.
func TestSilenceKeepsSumCommands(t *testing.T) {
	s := plcWithTypes(t)
	var mode atomic.Int32
	db := newFakeDB(tagDoc(1, "Main.count", ""))
	c := startDriver(t, db, sumRelay(t, serve(t, s), &mode), bson.M{"timeoutMs": 500.0})
	eventually(t, "values", func() bool { return db.is(1, -7) })
	mode.Store(sumsSilent)
	eventually(t, "timeout", func() bool { return stat(c, "timeouts").(int64) > 0 })
	mode.Store(0)
	eventually(t, "values again", func() bool { return online(c)() && db.is(1, -7) })
	if stat(c, "singleRequests") != false {
		d, _ := c.StatsDoc()
		t.Error(d)
	}
}

func TestSingleRequests(t *testing.T) {
	s := plcWithTypes(t)
	db := newFakeDB(tagDoc(1, "Main.count", ""), tagDoc(2, "Main.nope", ""), tagDoc(3, "Main.color", ""))
	startDriver(t, db, serve(t, s), bson.M{"useSumCommands": false})
	eventually(t, "values", func() bool { return db.is(1, -7) && db.invalid(2) && db.text(3, "Green") })
}

// A tag that cannot be read spoils no other.
func TestRefusedTags(t *testing.T) {
	s := plcWithTypes(t)
	db := newFakeDB(tagDoc(1, "Main.count", ""), tagDoc(2, "Main.nope", ""), tagDoc(3, "Main.count", "REAL"),
		tagDoc(4, "Main.ptr", ""), tagDoc(5, "16#4020:99999", "INT"),
		tagDoc(6, "%MW10", "REAL"), tagDoc(7, "16#4020:0", "")) // skipped: size, no type
	c := startDriver(t, db, serve(t, s), nil)
	eventually(t, "values", func() bool { return db.is(1, -7) && db.invalid(2) && db.invalid(3) && db.invalid(4) && db.invalid(5) })
	eventually(t, "counted", func() bool { return stat(c, "tagsRefused") == 4 })
	reasons := fmt.Sprint(stat(c, "refusedReasons"))
	for _, want := range []string{"no such variable", "has type INT, the tag REAL", "pointer"} {
		if !strings.Contains(reasons, want) {
			t.Errorf("reasons %s: want %s", reasons, want)
		}
	}
	// refused variables stay counted when tags are loaded again
	db.set(db.docs[:6]...)
	if err := c.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	add(t, s, "Main.huge", "STRING(70000)")
	db.set(append(db.docs, tagDoc(8, "Main.huge", ""))...)
	if err := c.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	eventually(t, "too large", func() bool { return db.invalid(8) && stat(c, "tagsRefused") == 5 })
	// a variable that appears is read with the next integrity read
	add(t, s, "Main.nope", "INT", le16(5)...)
	c.requestGI()
	eventually(t, "new variable", func() bool { return db.is(2, 5) })
}

// Direct addresses read the memory, here that of the first variables.
func TestDirectAddress(t *testing.T) {
	s := newPLC(t, 851, routed())
	add(t, s, "Main.a", "INT", le16(11)...)
	sym := tagDoc(1, "Main.a", "")
	db := newFakeDB(sym)
	c := startDriver(t, db, serve(t, s), nil)
	eventually(t, "symbol", func() bool { return db.is(1, 11) })
	db.set(sym, tagDoc(2, "16#4020:0", "INT"), tagDoc(3, "%MW0", "INT"))
	if err := c.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	eventually(t, "direct", func() bool { return db.is(2, 11) && db.is(3, 11) })
}

// One connection serves the runtimes of a router; one that is missing does
// not end the session.
func TestRuntimes(t *testing.T) {
	r, err := server.NewRouter(routed())
	if err != nil {
		t.Fatal(err)
	}
	for port, v := range map[uint16]int16{851: 1, 852: 2} {
		s := newPLC(t, port)
		add(t, s, "Main.v", "INT", le16(v)...)
		if err := r.Add(s); err != nil {
			t.Fatal(err)
		}
	}
	db := newFakeDB(tagDoc(1, "Main.v", ""), onPort(tagDoc(2, "Main.v", ""), 852), onPort(tagDoc(3, "Main.v", ""), 853))
	c := startDriver(t, db, serve(t, r), nil)
	eventually(t, "both", func() bool { return db.is(1, 1) && db.is(2, 2) && db.invalid(3) })
	eventually(t, "missing", lastError(c, "no runtime at AMS port 853"))
	runtimes := stat(c, "runtimes").(bson.M)
	if runtimes["853"].(bson.M)["state"] != "missing" || runtimes["852"].(bson.M)["state"] != "Run" {
		t.Error(runtimes)
	}
	if !online(c)() || stat(c, "sessions") != int64(1) {
		t.Error(c.StatsDoc())
	}
}

// relay passes connections on and can cut them.
type relay struct {
	addr, back string
	mu         sync.Mutex
	ln         net.Listener
	conns      []net.Conn
}

func startRelay(t *testing.T, back string) *relay {
	r := &relay{back: back}
	r.listen(t, "127.0.0.1:0")
	t.Cleanup(r.stop)
	return r
}

func (r *relay) listen(t *testing.T, addr string) {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	r.ln, r.addr = ln, ln.Addr().String()
	r.mu.Unlock()
	go func() {
		for {
			a, err := ln.Accept()
			if err != nil {
				return
			}
			b, err := net.Dial("tcp", r.back)
			if err != nil {
				a.Close()
				continue
			}
			r.mu.Lock()
			r.conns = append(r.conns, a, b)
			r.mu.Unlock()
			go func() { io.Copy(a, b); a.Close() }()
			go func() { io.Copy(b, a); b.Close() }()
		}
	}()
}

func (r *relay) stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ln.Close()
	for _, c := range r.conns {
		c.Close()
	}
	r.conns = nil
}

func TestReconnection(t *testing.T) {
	s := newPLC(t, 851, routed())
	add(t, s, "Main.v", "INT", le16(1)...)
	r := startRelay(t, serve(t, s))
	db := newFakeDB(tagDoc(1, "Main.v", ""))
	c := startDriver(t, db, r.addr, nil)
	eventually(t, "value", func() bool { return db.is(1, 1) })
	r.stop()
	eventually(t, "invalid", func() bool { return db.invalid(1) && !online(c)() })
	eventually(t, "refused", lastError(c, "connection refused"))
	set(t, s, "Main.v", le16(2))
	r.listen(t, r.addr)
	eventually(t, "back", func() bool { return db.is(1, 2) && online(c)() })
}

// The next address is tried when one does not answer.
func TestSecondEndpoint(t *testing.T) {
	s := newPLC(t, 851, routed())
	add(t, s, "Main.v", "INT", le16(1)...)
	db := newFakeDB(tagDoc(1, "Main.v", ""))
	c := startDriver(t, db, "", bson.M{"ipAddresses": bson.A{"127.0.0.1:1", serve(t, s)}})
	eventually(t, "value", func() bool { return db.is(1, 1) && online(c)() })
}

func TestNoRoute(t *testing.T) {
	s := newPLC(t, 851, server.WithRoute(ams.NetID{9, 9, 9, 9, 1, 1}, loopback))
	add(t, s, "Main.v", "INT")
	db := newFakeDB(tagDoc(1, "Main.v", ""))
	c := startDriver(t, db, serve(t, s), nil)
	eventually(t, "route", lastError(c, "add a route on the PLC for NetID 127.0.0.1.1.1 and address 127.0.0.1"))
	eventually(t, "invalid", func() bool { return db.invalid(1) })
	if online(c)() {
		t.Error(c.StatsDoc())
	}
}

// Without amsNetId the PLC is asked for it.
func TestIdentify(t *testing.T) {
	s := newPLC(t, 851, routed())
	add(t, s, "Main.v", "INT", le16(1)...)
	responder, err := discovery.NewResponder(discovery.Info{NetID: plcNetID, Name: "CX-1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go responder.Serve(udp)
	t.Cleanup(func() { responder.Close() })
	_, port, _ := net.SplitHostPort(udp.LocalAddr().String())
	old := discoveryPort
	discoveryPort = port
	db := newFakeDB(tagDoc(1, "Main.v", ""))
	c := startDriver(t, db, serve(t, s), bson.M{"amsNetId": ""})
	t.Cleanup(func() { c.Stop(); discoveryPort = old })
	eventually(t, "value", func() bool { return db.is(1, 1) })
	if stat(c, "amsNetId") != plcNetID.String() {
		t.Error(c.StatsDoc())
	}
}

// symbols makes a program of INT variables with their values, in the order
// given, which is that of their addresses.
func program(names []string, values []int16) server.Program {
	var p server.Program
	for i, n := range names {
		p.Symbols = append(p.Symbols, adscodec.Symbol{Name: n, Type: "INT", Size: 2})
		p.Set = append(p.Set, server.Value{Name: n, Data: le16(values[i])})
	}
	p.Writable = true
	return p
}

// After a change of the program that moves variables, no tag may get the value
// of another one.
func TestProgramChange(t *testing.T) {
	for name, change := range map[string]func(*server.Server, server.Program) (server.Replaced, error){
		"online change": (*server.Server).OnlineChange, "download": (*server.Server).Restart,
	} {
		t.Run(name, func(t *testing.T) {
			s := newPLC(t, 851, routed())
			add(t, s, "Main.a", "INT", le16(1)...)
			add(t, s, "Main.b", "INT", le16(2)...)
			add(t, s, "Main.c", "INT", le16(3)...)
			db := newFakeDB(tagDoc(1, "Main.a", ""), tagDoc(2, "Main.b", ""), tagDoc(3, "Main.c", ""))
			var wrong sync.Map
			c := newDriver(t, db, bson.M{"ipAddresses": bson.A{serve(t, s)}})
			c.pub.sink = sinkFunc(func(ctx context.Context, ops []Op) error {
				for _, op := range ops {
					sdu := op.Set["sourceDataUpdate"].(bson.M)
					if v := sdu["valueAtSource"].(float64); sdu["invalidAtSource"] == false && math.Mod(v, 10) != op.ID.(float64) {
						wrong.Store(op.ID, v)
					}
				}
				return db.Apply(ctx, ops)
			})
			c.Start()
			eventually(t, "values", func() bool { return db.is(1, 1) && db.is(2, 2) && db.is(3, 3) })
			// b is gone and c is where a was
			if _, err := change(s, program([]string{"Main.c", "Main.a"}, []int16{13, 11})); err != nil {
				t.Fatal(err)
			}
			eventually(t, "new values", func() bool { return db.is(1, 11) && db.invalid(2) && db.is(3, 13) })
			wrong.Range(func(id, v any) bool { t.Errorf("tag %v got %v", id, v); return true })
		})
	}
}

type sinkFunc func(context.Context, []Op) error

func (f sinkFunc) Apply(ctx context.Context, ops []Op) error { return f(ctx, ops) }

// What an old binding of a tag has read does not reach it, queued or late.
func TestRebindDropsOldReads(t *testing.T) {
	db := newFakeDB()
	c := NewConnection(Config{AmsPort: 851}, db)
	c.pub.enable(true)
	c.setOnline(true)
	c.SetBindings([]bson.M{tagDoc(1, "Main.a", "")})
	old, _ := c.currentBindings()
	c.pub.put(old[0], "INT", Value{Num: 7}, "3", false, 1) // still queued
	c.SetBindings([]bson.M{onPort(tagDoc(1, "Main.b", ""), 852)})
	cur, _ := c.currentBindings()
	c.pub.drain(t.Context())
	if db.writes() != 0 {
		t.Errorf("queued value of the old binding written: %v", db.value(1))
	}
	c.pub.put(cur[0], "INT", Value{Num: 2}, "20", true, 3)
	c.pub.put(old[0], "INT", Value{Num: 1}, "3", false, 2)
	c.pub.drain(t.Context())
	if !db.is(1, 2) {
		t.Errorf("after the old read finished: %v", db.value(1))
	}
}

func TestMissingRuntime(t *testing.T) {
	r, err := server.NewRouter(routed())
	if err != nil {
		t.Fatal(err)
	}
	s := newPLC(t, 851)
	add(t, s, "Main.v", "INT", le16(1)...)
	if err := r.Add(s); err != nil {
		t.Fatal(err)
	}
	gone := onPort(tagDoc(2, "Main.v", ""), 852)
	db := newFakeDB(tagDoc(1, "Main.v", ""), gone)
	c := newDriver(t, db, bson.M{"ipAddresses": bson.A{serve(t, r)}})
	c.Cfg.KeepProtocolRunningWhileInactive = true
	c.StartStandby()
	eventually(t, "missing", lastError(c, "no runtime"))
	eventually(t, "online", online(c))
	c.Start()
	// the node that was active before may have left it valid
	eventually(t, "invalid once active", func() bool { return db.is(1, 1) && db.invalid(2) })
	// without the runtime that is there, the connection is not connected
	db.set(gone)
	if err := c.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	eventually(t, "offline", func() bool {
		runtimes := stat(c, "runtimes").(bson.M)
		return !online(c)() && len(runtimes) == 1 && runtimes["852"] != nil
	})
	db.set(tagDoc(1, "Main.v", ""))
	if err := c.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	eventually(t, "online again", func() bool {
		return online(c)() && db.is(1, 1) && len(stat(c, "runtimes").(bson.M)) == 1
	})
	if stat(c, "sessions") != int64(1) {
		t.Error(c.StatsDoc())
	}
}

func TestIntegrityBeforePoll(t *testing.T) {
	s := newPLC(t, 851, routed())
	add(t, s, "Main.v", "INT", le16(1)...)
	db := newFakeDB(tagDoc(1, "Main.v", ""))
	c := startDriver(t, db, serve(t, s), bson.M{"pollingInterval": 60000.0, "giInterval": 5.0})
	eventually(t, "active", func() bool { return db.is(1, 1) })
	eventually(t, "integrity read", func() bool { return db.writes() >= 2 })
	if n := stat(c, "giCount").(int64); n != 2 {
		t.Errorf("integrity reads: %d", n)
	}
}

// A name that cannot be sent does not stop the others.
func TestUnsendableName(t *testing.T) {
	for _, grouped := range []bool{true, false} {
		s := newPLC(t, 851, routed())
		add(t, s, "Main.v", "INT", le16(1)...)
		db := newFakeDB(tagDoc(1, "Main.v", ""), tagDoc(2, "Main.x\x00", ""))
		c := startDriver(t, db, serve(t, s), bson.M{"useSumCommands": grouped})
		eventually(t, "values", func() bool { return db.is(1, 1) && db.invalid(2) })
		if stat(c, "tagsRefused") != 1 || stat(c, "sessions") != int64(1) || stat(c, "singleRequests") == grouped {
			t.Error(c.StatsDoc())
		}
	}
}

func TestStandby(t *testing.T) {
	s := newPLC(t, 851, routed())
	add(t, s, "Main.v", "INT", le16(1)...)
	db := newFakeDB(tagDoc(1, "Main.v", ""))
	c := newDriver(t, db, bson.M{"ipAddresses": bson.A{serve(t, s)}})
	c.Cfg.KeepProtocolRunningWhileInactive = true
	startStandby([]*Connection{c})
	eventually(t, "session on standby", online(c))
	time.Sleep(200 * time.Millisecond)
	if db.writes() != 0 {
		t.Fatal("the standby node writes")
	}
	c.Start()
	eventually(t, "active", func() bool { return db.is(1, 1) })
	c.Suspend()
	set(t, s, "Main.v", le16(2))
	n := db.writes()
	time.Sleep(300 * time.Millisecond)
	if db.writes() != n || !online(c)() {
		t.Fatal("suspended: writes, or the session ended")
	}
	c.Start()
	eventually(t, "active again", func() bool { return db.is(1, 2) })
	// without keepProtocolRunningWhileInactive the session ends
	c.Cfg.KeepProtocolRunningWhileInactive = false
	c.Suspend()
	if online(c)() || stat(c, "status") != "stopped" {
		t.Error(c.StatsDoc())
	}
	c.Start()
	eventually(t, "restarted", online(c))
}
