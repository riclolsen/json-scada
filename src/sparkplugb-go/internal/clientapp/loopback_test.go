/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The roles against each other through a broker inside the test.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/otfabric/go-sparkplugb/edge"
	"github.com/otfabric/go-sparkplugb/mqtt"
	"github.com/otfabric/go-sparkplugb/payload"
	pb "github.com/otfabric/go-sparkplugb/proto"

	mochi "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func startBroker(t *testing.T, addr string, tc *tls.Config) (url string, stop func()) {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	a := ln.Addr().String()
	if tc != nil {
		ln = tls.NewListener(ln, tc)
	}
	srv := mochi.New(&mochi.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err := srv.AddHook(new(auth.AllowHook), nil); err != nil {
		t.Fatal(err)
	}
	if err := srv.AddListener(listeners.NewNet("t", ln)); err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve() }()
	stop = sync.OnceFunc(func() { _ = srv.Close() })
	t.Cleanup(stop)
	return "mqtt://" + a, stop
}

// memory is realtimeData, commandsQueue and the bdSeq of the tests.
type memory struct {
	mu     sync.Mutex
	tags   map[string]bson.M // by _id as text
	writes []Op
	nextID float64

	inserted chan bson.M // commands for a host
	acks     []string
	claimed  map[any]bool

	change func(any, bson.M)
	queued []bson.M
	bdSeq  uint64
}

func newMemory(docs ...bson.M) *memory {
	m := &memory{tags: map[string]bson.M{}, nextID: 1000, inserted: make(chan bson.M, 100), claimed: map[any]bool{}, bdSeq: 255}
	for _, d := range docs {
		m.tags[key(d["_id"])] = d
	}
	return m
}

func key(id any) string { return newBinding(bson.M{"_id": id}).key }

func (m *memory) Apply(_ context.Context, ops []Op) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, op := range ops {
		if d := m.tags[key(op.ID)]; d != nil {
			d["sourceDataUpdate"] = op.Set["sourceDataUpdate"]
		}
		m.writes = append(m.writes, op)
	}
	return len(ops), nil
}

func (m *memory) list(sel func(bson.M) bool) (out []bson.M) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range m.tags {
		if sel(d) {
			c := bson.M{}
			for k, v := range d {
				c[k] = v
			}
			out = append(out, c)
		}
	}
	return out
}

func (m *memory) Existing(_ context.Context, addrs []string) ([]bson.M, error) {
	return m.list(func(d bson.M) bool { return slices.Contains(addrs, fieldStr(d, "protocolSourceObjectAddress")) }), nil
}

func (m *memory) NextKey(context.Context, bool) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	return m.nextID
}

func (m *memory) Insert(_ context.Context, doc bson.M) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range m.tags {
		if d["tag"] == doc["tag"] {
			return mongo.WriteException{WriteErrors: mongo.WriteErrors{{Code: 11000, Message: "dup key index: tag_1"}}}
		}
	}
	m.tags[key(doc["_id"])] = doc
	return nil
}

func (m *memory) commandStore() CommandStore { return memCommands{m} }

type memCommands struct{ m *memory }

func (c memCommands) Watch(ctx context.Context, _ float64, f func(bson.M)) {
	for {
		select {
		case <-ctx.Done():
			return
		case d := <-c.m.inserted:
			f(d)
		}
	}
}

func (c memCommands) Claim(_ context.Context, id any) (bool, error) {
	c.m.mu.Lock()
	defer c.m.mu.Unlock()
	was := c.m.claimed[id]
	c.m.claimed[id] = true
	return !was, nil
}

func (c memCommands) Ack(_ context.Context, _ any, ok bool, desc string) error {
	c.m.mu.Lock()
	defer c.m.mu.Unlock()
	r := "NAK "
	if ok {
		r = "ACK "
	}
	c.m.acks = append(c.m.acks, r+desc)
	return nil
}

func (m *memory) lastAck() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.acks) == 0 {
		return ""
	}
	return m.acks[len(m.acks)-1]
}

// points is the PointStore.
type memPoints struct{ m *memory }

func (p memPoints) Snapshot(context.Context) ([]bson.M, error) {
	return p.m.list(func(bson.M) bool { return true }), nil
}

func (p memPoints) Watch(ctx context.Context, opened func(bool), change func(any, bson.M)) {
	p.m.mu.Lock()
	p.m.change = change
	p.m.mu.Unlock()
	opened(false)
	<-ctx.Done()
}

func (p memPoints) Point(_ context.Context, id float64) (bson.M, error) {
	l := p.m.list(func(d bson.M) bool { return d["_id"] == id })
	if len(l) == 0 {
		return nil, mongo.ErrNoDocuments
	}
	return l[0], nil
}

func (p memPoints) Blocked(_ context.Context, d bson.M) string {
	if d["commandBlocked"] == true {
		return "blocked"
	}
	return ""
}

func (p memPoints) Queue(_ context.Context, doc bson.M) error {
	p.m.mu.Lock()
	defer p.m.mu.Unlock()
	p.m.queued = append(p.m.queued, doc)
	return nil
}

func (m *memory) Load() (uint64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bdSeq, nil
}

func (m *memory) Store(v uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bdSeq = v
	return nil
}

// set changes a point of an edge node.
func (m *memory) set(id float64, fields bson.M) {
	m.mu.Lock()
	d := m.tags[key(id)]
	if d == nil {
		d = bson.M{"_id": id}
	}
	n := bson.M{}
	for k, v := range d {
		n[k] = v
	}
	for k, v := range fields {
		n[k] = v
	}
	m.tags[key(id)] = n
	f := m.change
	m.mu.Unlock()
	f(id, n)
}

func (m *memory) queuedCommands() []bson.M {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]bson.M{}, m.queued...)
}

// source is the sourceDataUpdate of the tag of an address.
func (m *memory) source(addr string) bson.M {
	for _, d := range m.list(func(d bson.M) bool { return d["protocolSourceObjectAddress"] == addr }) {
		s, _ := d["sourceDataUpdate"].(bson.M)
		return s
	}
	return nil
}

func (m *memory) value(addr string) any {
	s := m.source(addr)
	if s == nil {
		return nil
	}
	if s["invalidAtSource"] == true {
		return "invalid"
	}
	if s["asduAtSource"] == "string" {
		return s["valueStringAtSource"]
	}
	return s["valueAtSource"]
}

func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatalf("timeout: %s", what)
}

func fast(t *testing.T) {
	old := []time.Duration{birthGrace, birthEvery, askedBirthEvery, hostWait, backoffMin, backoffMax, loadRetry}
	loadRetry = 100 * time.Millisecond
	birthGrace, birthEvery, askedBirthEvery = 1500*time.Millisecond, 300*time.Millisecond, 50*time.Millisecond
	hostWait, backoffMin, backoffMax = 1500*time.Millisecond, 100*time.Millisecond, 300*time.Millisecond
	t.Cleanup(func() {
		birthGrace, birthEvery, askedBirthEvery = old[0], old[1], old[2]
		hostWait, backoffMin, backoffMax, loadRetry = old[3], old[4], old[5], old[6]
	})
}

func start(t *testing.T, doc bson.M, m *memory) *Connection {
	t.Helper()
	cfg := Normalize(doc)
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	c := NewConnection(cfg, m)
	if cfg.Role == RoleEdgeNode {
		c.Points, c.BdSeq = memPoints{m}, m
	} else {
		c.Commands, c.Tags = m.commandStore(), m
		c.LoadBindings = func(context.Context, bool) ([]bson.M, error) {
			return m.list(func(d bson.M) bool { return d["origin"] != "command" }), nil
		}
	}
	c.Start()
	t.Cleanup(c.Stop)
	return c
}

func edgeDoc(url string, more bson.M) bson.M {
	d := bson.M{"name": "EDGE", "protocolConnectionNumber": 71.0, "endpointURLs": bson.A{url}, "sparkplugRole": "EDGE_NODE",
		"groupId": "G", "edgeNodeId": "N", "deviceId": "D", "commandsEnabled": true, "clientId": "edge"}
	for k, v := range more {
		d[k] = v
	}
	return d
}

func hostDoc(url string, more bson.M) bson.M {
	d := bson.M{"name": "HOST", "protocolConnectionNumber": 72.0, "endpointURLs": bson.A{url}, "sparkplugRole": "PRIMARY_HOST",
		"scadaHostId": "H", "autoCreateTags": true, "commandsEnabled": true, "clientId": "host"}
	for k, v := range more {
		d[k] = v
	}
	return d
}

var sourceTime = time.UnixMilli(1750000000123)

func edgePoints() []bson.M {
	at := bson.NewDateTimeFromTime(sourceTime)
	return []bson.M{
		{"_id": 1.0, "tag": "A/B", "type": "analog", "origin": "supervised", "description": "Analog", "value": 1.5, "timeTagAtSource": at,
			"timeTagAtSourceOk": true, "protocolSourceConnectionNumber": 1.0},
		{"_id": 2.0, "tag": "DIG", "type": "digital", "origin": "supervised", "value": 1.0, "protocolSourceConnectionNumber": 1.0},
		{"_id": 3.0, "tag": "STR", "type": "string", "origin": "supervised", "value": 0.0, "valueString": "abc", "invalid": true,
			"protocolSourceConnectionNumber": 1.0},
		{"_id": 4.0, "tag": "CMD", "type": "analog", "origin": "command", "value": 0.0, "protocolSourceConnectionNumber": 1.0,
			"protocolSourceObjectAddress": "ns=2;s=SP", "protocolSourceCommonAddress": "x", "kconv1": 2.0, "kconv2": 1.0},
		{"_id": 5.0, "tag": "BLK", "type": "digital", "origin": "command", "value": 0.0, "protocolSourceConnectionNumber": 1.0,
			"protocolSourceObjectAddress": 10.0, "commandBlocked": true},
		{"_id": 6.0, "tag": "MINE", "type": "analog", "origin": "supervised", "value": 9.0, "protocolSourceConnectionNumber": 71.0},
		{"_id": 7.0, "tag": "EVT", "type": "digital", "isEvent": true, "origin": "supervised", "value": 1.0, "protocolSourceConnectionNumber": 1.0},
	}
}

func command(addr, asdu string, value float64) bson.M {
	return bson.M{"_id": bson.NewObjectID(), "tag": "T", "timeTag": bson.NewDateTimeFromTime(time.Now()), "value": value,
		"protocolSourceObjectAddress": addr, "protocolSourceASDU": asdu}
}

func TestEdgeNodeToPrimaryHost(t *testing.T) {
	fast(t)
	url, _ := startBroker(t, "127.0.0.1:0", nil)
	em, hm := newMemory(edgePoints()...), newMemory()
	host := start(t, hostDoc(url, nil), hm)
	e := start(t, edgeDoc(url, bson.M{"primaryHostId": "H"}), em)

	const p = "spBv1.0/G/N/D/"
	eventually(t, "values", func() bool {
		return hm.value(p+"A|B") == 1.5 && hm.value(p+"STR") == "invalid" && hm.value(p+"DIG") == 1.0
	})
	s := hm.source(p + "A|B")
	if s["timeTagAtSource"] != bson.NewDateTimeFromTime(sourceTime) || s["timeTagAtSourceOk"] != true {
		t.Errorf("source time: %v", s)
	}
	if s["causeOfTransmissionAtSource"] != "20" {
		t.Errorf("cause: %v", s)
	}
	if hm.value(p+"EVT") != 0.0 {
		t.Errorf("event in a birth: %v", hm.value(p+"EVT"))
	}
	if hm.source(p+"MINE") != nil {
		t.Error("a tag of the connection itself was published")
	}
	doc := hm.list(func(d bson.M) bool { return d["protocolSourceObjectAddress"] == p+"A|B" })[0]
	if doc["tag"] != "SPB:72:G/N/D/A|B" || doc["type"] != "analog" || doc["description"] != "Analog" || doc["protocolSourceASDU"] != "double" {
		t.Errorf("created tag: %v", doc)
	}

	// changes, in order and each of them
	hm.mu.Lock()
	n := len(hm.writes)
	hm.mu.Unlock()
	for i := range 50 {
		em.set(1, bson.M{"value": float64(i)})
	}
	em.set(7, bson.M{"value": 0.0})
	em.set(7, bson.M{"value": 1.0})
	eventually(t, "changes", func() bool { return hm.value(p+"A|B") == 49.0 && hm.value(p+"EVT") == 1.0 })
	hm.mu.Lock()
	var got []float64
	id := doc["_id"]
	for _, w := range hm.writes[n:] {
		if w.ID == id {
			got = append(got, w.Set["sourceDataUpdate"].(bson.M)["valueAtSource"].(float64))
		}
	}
	hm.mu.Unlock()
	if len(got) != 50 || !slices.IsSorted(got) {
		t.Errorf("changes received: %v", got)
	}

	// a tag added later
	em.set(20, bson.M{"tag": "NEW", "type": "analog", "origin": "supervised", "value": 5.0, "protocolSourceConnectionNumber": 1.0})
	eventually(t, "new tag", func() bool { return hm.value(p+"NEW") == 5.0 })
	// and one removed
	em.change(20.0, nil)
	eventually(t, "removed tag", func() bool { return hm.value(p+"NEW") == "invalid" })

	// commands
	hm.inserted <- command(p+"CMD", "", 7)
	eventually(t, "command", func() bool { return len(em.queuedCommands()) == 1 })
	q := em.queuedCommands()[0]
	if q["value"] != 15.0 || q["pointKey"] != 4.0 || q["protocolSourceObjectAddress"] != "ns=2;s=SP" || q["protocolSourceConnectionNumber"] != 1.0 {
		t.Errorf("queued command: %v", q)
	}
	eventually(t, "ack", func() bool { return hm.lastAck() == "ACK "+sentResult })
	hm.inserted <- command(p+"BLK", "boolean", 1)
	hm.inserted <- command(p+"DIG", "", 1)
	hm.inserted <- command(p+"NOPE", "", 1)
	eventually(t, "unknown metric", func() bool { return strings.HasPrefix(hm.lastAck(), "NAK") })
	old := command(p+"CMD", "", 7)
	old["timeTag"] = bson.NewDateTimeFromTime(time.Now().Add(-time.Hour))
	hm.inserted <- old
	eventually(t, "expired", func() bool { return hm.lastAck() == "NAK command expired" })
	if n := len(em.queuedCommands()); n != 1 {
		t.Errorf("%d commands queued", n)
	}

	// a rebirth asked for by a command
	births := e.stats.births(e)
	hm.inserted <- command("spBv1.0/G/N/Node Control/Rebirth", "", 1)
	eventually(t, "rebirth", func() bool { return e.stats.births(e) > births })

	// the edge node stops
	e.Stop()
	eventually(t, "death", func() bool { return hm.value(p+"A|B") == "invalid" })
	if hm.source(p + "A|B")["valueAtSource"] != 49.0 {
		t.Error("the last value was lost")
	}
	em.mu.Lock()
	if em.bdSeq != 0 {
		t.Errorf("bdSeq %d", em.bdSeq)
	}
	em.mu.Unlock()
	e.Start()
	eventually(t, "again", func() bool { return hm.value(p+"A|B") == 49.0 })
	// no primary host, no edge node
	host.Stop()
	eventually(t, "waiting", func() bool { d, _ := e.StatsDoc(); return d["status"] == statusWaiting })
}

func (*Stats) births(c *Connection) int64 {
	d, _ := c.StatsDoc()
	return d["births"].(int64)
}

func TestNodeLevelMetricsAndApplication(t *testing.T) {
	fast(t)
	url, stop := startBroker(t, "127.0.0.1:0", nil)
	em, am := newMemory(edgePoints()...), newMemory()
	e := start(t, edgeDoc(url, bson.M{"deviceId": "", "commandsEnabled": false}), em)
	// the application comes after the births: it asks for them, since it knows
	// a tag of the edge node
	eventually(t, "births", func() bool { return e.stats.births(e) == 1 })
	am.tags["1"] = bson.M{"_id": 1.0, "tag": "X", "type": "analog", "protocolSourceObjectAddress": "spBv1.0/G/N/A|B"}
	am.tags["2"] = bson.M{"_id": 2.0, "tag": "Y", "type": "analog", "protocolSourceObjectAddress": "spBv1.0/G/GONE/A",
		"sourceDataUpdate": bson.M{"valueAtSource": 3.0}}
	a := start(t, hostDoc(url, bson.M{"sparkplugRole": "", "scadaHostId": "", "clientId": "app", "autoCreateTags": false}), am)
	if a.Cfg.Role != RoleApplication {
		t.Fatal(a.Cfg.Role)
	}
	eventually(t, "value", func() bool { return am.value("spBv1.0/G/N/A|B") == 1.5 })
	eventually(t, "tag without an edge node", func() bool { return am.value("spBv1.0/G/GONE/A") == "invalid" })
	if am.source("spBv1.0/G/GONE/A")["valueAtSource"] != 3.0 {
		t.Error("the value of an earlier run was lost")
	}
	if len(am.list(func(bson.M) bool { return true })) != 2 {
		t.Error("tags were created")
	}
	// commands are disabled at the edge node
	am.inserted <- command("spBv1.0/G/N/DIG", "", 1)
	eventually(t, "sent", func() bool { return strings.HasPrefix(am.lastAck(), "ACK") })
	am.inserted <- command("spBv1.0/G/N/DIG", "", 0.5)
	eventually(t, "wrong value", func() bool { return strings.HasPrefix(am.lastAck(), "NAK") })
	if len(em.queuedCommands()) != 0 {
		t.Error("a command was queued")
	}
	// the broker goes away
	stop()
	eventually(t, "broker lost", func() bool { return am.value("spBv1.0/G/N/A|B") == "invalid" })
}

func TestOwnEdgeNodesAndTopics(t *testing.T) {
	fast(t)
	url, _ := startBroker(t, "127.0.0.1:0", nil)
	em := newMemory(edgePoints()...)
	start(t, edgeDoc(url, nil), em)
	start(t, edgeDoc(url, bson.M{"edgeNodeId": "N2", "clientId": "e2"}), newMemory(edgePoints()...))
	m := newMemory()
	cfg := Normalize(hostDoc(url, bson.M{"clientId": "h2", "topics": bson.A{"spBv1.0/G/+/N2/#", "$SYS/#"}}))
	if cfg.Validate() != nil || len(cfg.Topics) != 1 {
		t.Fatalf("topics: %v %v", cfg.Topics, cfg.Validate())
	}
	start(t, hostDoc(url, bson.M{"clientId": "h2", "topics": bson.A{"spBv1.0/G/+/N2/#", "$SYS/#"}}), m)
	eventually(t, "filtered", func() bool { return m.value("spBv1.0/G/N2/D/A|B") == 1.5 })
	time.Sleep(300 * time.Millisecond)
	if l := m.list(func(d bson.M) bool {
		return !strings.HasPrefix(fieldStr(d, "protocolSourceObjectAddress"), "spBv1.0/G/N2/")
	}); len(l) > 0 {
		t.Errorf("tags of other edge nodes: %v", l)
	}

	own := newMemory()
	c := NewConnection(Normalize(hostDoc(url, bson.M{"clientId": "h3", "scadaHostId": "H3"})), own)
	c.Tags = own
	c.LoadOwnNodes = func(context.Context) (map[string]bool, error) { return map[string]bool{"G/N2": true}, nil }
	c.LoadBindings = func(context.Context, bool) ([]bson.M, error) { return nil, nil }
	c.Start()
	defer c.Stop()
	eventually(t, "connected", func() bool { _, on := c.StatsDoc(); return on })
	// an edge node never seen is discovered by its next message
	em.set(2, bson.M{"value": 0.0})
	eventually(t, "the other one", func() bool { return own.value("spBv1.0/G/N/D/A|B") == 1.5 })
	if own.source("spBv1.0/G/N2/D/A|B") != nil {
		t.Error("an own edge node was received")
	}
}

// foreignNode is an edge node of another make.
func foreignNode(t *testing.T, url string) *edge.Node {
	t.Helper()
	e, _, err := ParseEndpoint(url, false)
	if err != nil {
		t.Fatal(err)
	}
	n, err := edge.New(mqtt.NewPahoTransport(), edge.Config{GroupID: "F", EdgeNodeID: "N", BrokerURL: e.URL, ClientID: "foreign"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := n.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = n.Close(context.Background()) })
	return n
}

func metric(t *testing.T, name string, alias uint64, dt pb.DataType, v any) *pb.Payload_Metric {
	t.Helper()
	m, err := payload.NewMetricWithAlias(name, alias, dt, v)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestForeignEdgeNode(t *testing.T) {
	fast(t)
	url, _ := startBroker(t, "127.0.0.1:0", nil)
	m := newMemory()
	start(t, hostDoc(url, nil), m)
	n := foreignNode(t, url)
	ctx := context.Background()
	def, err := payload.NewTemplateDefinition("Motor", "1", []*pb.Payload_Metric{metric(t, "rpm", 1, payload.Int32, int32(0))}, nil)
	if err != nil {
		t.Fatal(err)
	}
	def.Alias = nil
	if err := n.PublishBirth(ctx, []*pb.Payload_Metric{def}); err != nil {
		t.Fatal(err)
	}
	member, _ := payload.NewMetric("rpm", payload.Int32, int32(-5))
	inst, err := payload.NewTemplateInstance("M1", "Motor", []*pb.Payload_Metric{member}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ds, err := payload.NewDataSet("DS", []string{"a"}, []pb.DataType{payload.Int32}, [][]any{{int32(4)}})
	if err != nil {
		t.Fatal(err)
	}
	if err := n.PublishDeviceBirth(ctx, "D", []*pb.Payload_Metric{
		metric(t, "u64", 1, payload.UInt64, uint64(18446744073709551615)),
		metric(t, "i8", 2, payload.Int8, int8(-3)),
		metric(t, "null", 3, payload.Double, nil),
		metric(t, "when", 4, payload.DateTime, sourceTime),
		inst, ds,
	}); err != nil {
		t.Fatal(err)
	}
	const p = "spBv1.0/F/N/D/"
	eventually(t, "birth", func() bool { return m.value(p+"i8") == -3.0 && m.value(p+"M1/rpm") == -5.0 })
	if s := m.source(p + "u64"); s["valueStringAtSource"] != "18446744073709551615" {
		t.Errorf("u64: %v", s)
	}
	if m.value(p+"null") != "invalid" || m.value(p+"when") != float64(sourceTime.UnixMilli()) {
		t.Errorf("null %v, date %v", m.value(p+"null"), m.value(p+"when"))
	}
	eventually(t, "data set", func() bool { return m.source(p+"DS") != nil })
	if s := m.source(p + "DS"); s["valueStringAtSource"] != `[{"a":4}]` {
		t.Errorf("data set: %v", s)
	}

	// by alias only, and an historical value
	live, _ := payload.NewAliasMetric(2, payload.Int8, int8(9))
	live.Datatype = nil
	yes := true
	hist, _ := payload.NewAliasMetric(2, payload.Int8, int8(1))
	hist.IsHistorical = &yes
	if err := n.PublishDeviceData(ctx, "D", []*pb.Payload_Metric{live, hist}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "historical", func() bool {
		s := m.source(p + "i8")
		return s["valueAtSource"] == 1.0 && s["isHistorical"] == true
	})
	m.mu.Lock()
	seen := false
	for _, w := range m.writes {
		s := w.Set["sourceDataUpdate"].(bson.M)
		seen = seen || s["valueAtSource"] == 9.0 && s["isHistorical"] == nil && s["causeOfTransmissionAtSource"] == "3"
	}
	m.mu.Unlock()
	if !seen {
		t.Error("the live value was not written")
	}
	// the death of the device alone
	if err := n.PublishDeviceDeath(ctx, "D"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "DDEATH", func() bool { return m.value(p+"u64") == "invalid" })
}

func TestNextBrokerWithoutPrimaryHost(t *testing.T) {
	fast(t)
	url1, _ := startBroker(t, "127.0.0.1:0", nil)
	url2, _ := startBroker(t, "127.0.0.1:0", nil)
	hm := newMemory()
	h := start(t, hostDoc(url2, nil), hm)
	e := start(t, edgeDoc(url1, bson.M{"endpointURLs": bson.A{url1, url2}, "primaryHostId": "H"}), newMemory(edgePoints()...))
	eventually(t, "second broker", func() bool { return hm.value("spBv1.0/G/N/D/A|B") == 1.5 })
	// back to the first one by a command, and here again
	births := e.stats.births(e)
	hm.inserted <- command("spBv1.0/G/N/Node Control/Next Server", "", 1)
	eventually(t, "left", func() bool { return hm.value("spBv1.0/G/N/D/A|B") == "invalid" })
	eventually(t, "back", func() bool { return e.stats.births(e) > births && hm.value("spBv1.0/G/N/D/A|B") == 1.5 })
	h.Stop()
	eventually(t, "host offline", func() bool { d, _ := e.StatsDoc(); return d["status"] == statusWaiting })
}

func TestTLS(t *testing.T) {
	fast(t)
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "b"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	url, _ := startBroker(t, "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: k}}})
	up := func(c *Connection) bool { d, on := c.StatsDoc(); return on && d["status"] == statusConnected }

	good := start(t, hostDoc(url, bson.M{"useSecurity": true, "rootCertFilePath": ca}), newMemory())
	eventually(t, "TLS", func() bool { return up(good) })
	good.Stop()
	bad := start(t, hostDoc(url, bson.M{"useSecurity": true}), newMemory())
	eventually(t, "refused", func() bool { d, _ := bad.StatsDoc(); return strings.Contains(d["lastError"].(string), "certificate") })
	bad.Stop()
	any := start(t, hostDoc(url, bson.M{"useSecurity": true, "chainValidation": false}), newMemory())
	eventually(t, "no validation", func() bool { return up(any) })
}
