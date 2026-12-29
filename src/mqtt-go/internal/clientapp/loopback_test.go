/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The driver against a broker inside the test.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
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

	paho "github.com/eclipse/paho.mqtt.golang"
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
	stop = sync.OnceFunc(func() {
		// Close of this broker may lock itself when a client leaves at the same
		// time (Clients.GetByListener), so the clients go before.
		_ = ln.Close()
		for end := time.Now().Add(5 * time.Second); srv.Clients.Len() > 0 && time.Now().Before(end); time.Sleep(time.Millisecond) {
			for _, cl := range srv.Clients.GetAll() {
				cl.Stop(errors.New("broker stopped"))
			}
		}
		_ = srv.Close()
	})
	t.Cleanup(stop)
	return "mqtt://" + a, stop
}

// memory is realtimeData, commandsQueue and the files of the tests.
type memory struct {
	mu     sync.Mutex
	tags   map[string]bson.M // by _id as text
	writes []Op
	nextID float64

	inserted chan bson.M // commands
	acks     []string
	claimed  map[any]bool
	busy     chan struct{} // Claim waits for it, when set
	down     bool          // Apply fails

	change func(any, bson.M)
	files  map[string]string
}

func newMemory(docs ...bson.M) *memory {
	m := &memory{tags: map[string]bson.M{}, nextID: 1000, inserted: make(chan bson.M, 100), claimed: map[any]bool{}, files: map[string]string{}}
	for _, d := range docs {
		m.tags[key(d["_id"])] = d
	}
	return m
}

func key(id any) string { return newBinding(bson.M{"_id": id}).key }

func (m *memory) Apply(_ context.Context, ops []Op) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.down {
		return 0, errors.New("the database is down")
	}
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
	if c.m.busy != nil {
		<-c.m.busy
	}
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

// set changes a published point.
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

// Save implements FileStore.
func (m *memory) Save(_ context.Context, name string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[name] = string(data)
	return nil
}

func (m *memory) file(name string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.files[name]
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
	old := []time.Duration{backoffMin, backoffMax, loadRetry}
	backoffMin, backoffMax, loadRetry = 100*time.Millisecond, 300*time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { backoffMin, backoffMax, loadRetry = old[0], old[1], old[2] })
}

func start(t *testing.T, doc bson.M, m *memory) *Connection {
	t.Helper()
	cfg := Normalize(doc)
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	c := NewConnection(cfg, m)
	c.Points, c.Files, c.Commands, c.Tags = memPoints{m}, m, memCommands{m}, m
	c.LoadBindings = func(context.Context) ([]bson.M, error) {
		return m.list(func(d bson.M) bool { return d["protocolSourceConnectionNumber"] == cfg.ConnNumber }), nil
	}
	c.Start()
	t.Cleanup(c.Stop)
	return c
}

func connDoc(url string, more bson.M) bson.M {
	d := bson.M{"name": "MQTT", "protocolConnectionNumber": 37.0, "endpointURLs": bson.A{url}, "autoCreateTags": true,
		"commandsEnabled": true, "clientId": "driver"}
	for k, v := range more {
		d[k] = v
	}
	return d
}

// peer is another client of the broker, with what it received.
type peer struct {
	paho.Client
	mu  sync.Mutex
	got map[string][]paho.Message
}

func newPeer(t *testing.T, url string, filters ...string) *peer {
	t.Helper()
	p := &peer{got: map[string][]paho.Message{}}
	o := paho.NewClientOptions().AddBroker(strings.Replace(url, "mqtt://", "tcp://", 1)).SetClientID("peer").SetAutoReconnect(false)
	p.Client = paho.NewClient(o)
	if k := p.Connect(); !k.WaitTimeout(10*time.Second) || k.Error() != nil {
		t.Fatal(k.Error())
	}
	t.Cleanup(func() { p.Disconnect(10) })
	for _, f := range filters {
		k := p.Subscribe(f, 2, func(_ paho.Client, m paho.Message) {
			p.mu.Lock()
			p.got[m.Topic()] = append(p.got[m.Topic()], m)
			p.mu.Unlock()
		})
		if !k.WaitTimeout(10*time.Second) || k.Error() != nil {
			t.Fatal(k.Error())
		}
	}
	return p
}

func (p *peer) send(t *testing.T, topic, payload string) {
	t.Helper()
	if k := p.Publish(topic, 1, false, payload); !k.WaitTimeout(10*time.Second) || k.Error() != nil {
		t.Fatal(k.Error())
	}
}

func (p *peer) list(topic string) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []string
	for _, m := range p.got[topic] {
		out = append(out, string(m.Payload()))
	}
	return out
}

func (p *peer) last(topic string) string {
	if l := p.list(topic); len(l) > 0 {
		return l[len(l)-1]
	}
	return ""
}

func connected(t *testing.T, c *Connection) {
	t.Helper()
	eventually(t, "connected", func() bool { _, on := c.StatsDoc(); return on })
}

func command(addr, asdu string, value float64) bson.M {
	return bson.M{"_id": bson.NewObjectID(), "tag": "T", "timeTag": bson.NewDateTimeFromTime(time.Now()), "value": value,
		"protocolSourceObjectAddress": addr, "protocolSourceASDU": asdu}
}

func TestReceive(t *testing.T) {
	fast(t)
	url, _ := startBroker(t, "127.0.0.1:0", nil)
	m := newMemory(bson.M{"_id": 1.0, "tag": "MINE", "type": "analog", "protocolSourceConnectionNumber": 37.0,
		"protocolSourceObjectAddress": "plain/known"})
	c := start(t, connDoc(url, bson.M{
		"topics":        bson.A{"plain/#", "json/+/$.a.b", "json/+/$.list[*].v", "opc/#", "#"},
		"topicsAsFiles": bson.A{"cam/+"},
		"topicsScripted": bson.A{bson.M{"topic": "scr/#", "script": `
			shared.n = (shared.n || 0) + 1;
			const o = JSON.parse(shared.payload);
			shared.dataArray.push({id: "t", value: o.t * 2, qualityOk: true, timestamp: 1750000000123});
			shared.dataArray.push({id: "len", value: shared.payloadBytes.length, qualityOk: false});
			shared.dataArray.push({id: "n", value: shared.n}, {id: "s", value: "x", type: "string"}, {value: 1});`}},
	}), m)
	connected(t, c)
	p := newPeer(t, url)
	p.send(t, "plain/known", "12.5")
	p.send(t, "plain/text", "hello")
	p.send(t, "plain/obj", `{"b":1,"a":[1,2]}`)
	p.send(t, "json/x", `{"a":{"b":true},"list":[{"v":1},{"v":2}]}`)
	p.send(t, "cam/1", "\xff\xd8old")
	p.send(t, "cam/1", "\xff\xd8new")
	p.send(t, "scr/a", `{"t":21}`)
	p.send(t, "scr/a", `{"t":22}`)
	p.send(t, "spBv1.0/G/NBIRTH/N", "1")
	p.send(t, "opc/w", `{"MessageType":"ua-data","PublisherId":"P","Messages":[{"DataSetWriterId":7,"Timestamp":"2025-06-15T15:06:40.123Z",
		"Payload":{"T":{"Value":{"Type":10,"Body":3.5}},"B":{"Value":true,"StatusCode":{"Code":2147483648}}}}]}`)
	p.send(t, "other", "last")

	eventually(t, "last message", func() bool { return m.source("other") != nil })
	eventually(t, "file", func() bool { return m.file("cam/1") == "\xff\xd8new" })
	eventually(t, "scripts", func() bool { return m.value("scr/a/n") == 2.0 })
	if v := m.value("plain/known"); v != 12.5 {
		t.Errorf("known tag: %v", v)
	}
	if s := m.source("plain/text"); s["valueStringAtSource"] != "hello" || s["causeOfTransmissionAtSource"] != "3" || s["timeTagAtSourceOk"] != false {
		t.Errorf("text: %v", s)
	}
	if s := m.source("plain/obj"); s["valueJsonAtSource"] != `{"b":1,"a":[1,2]}` {
		t.Errorf("object: %v", s)
	}
	if s := m.source("scr/a/t"); s["valueAtSource"] != 44.0 || s["timeTagAtSourceOk"] != true ||
		s["timeTagAtSource"] != bson.NewDateTimeFromTime(time.UnixMilli(1750000000123)) || s["asduAtSource"] != "scripted" {
		t.Errorf("script: %v", s)
	}
	if v := m.value("scr/a/len"); v != "invalid" {
		t.Errorf("script quality: %v", v)
	}
	if s := m.source("opc/w/P/7/T"); s["valueAtSource"] != 3.5 || s["timeTagAtSourceOk"] != true || s["invalidAtSource"] != false {
		t.Errorf("ua-data: %v", s)
	}
	if v := m.value("opc/w/P/7/B"); v != "invalid" {
		t.Errorf("ua-data status: %v", v)
	}
	found := map[string]bool{}
	for _, d := range m.list(func(bson.M) bool { return true }) {
		a := fieldStr(d, "protocolSourceObjectAddress")
		found[a] = true
		if strings.HasPrefix(a, "spBv1.0") || strings.HasPrefix(a, "cam/") || a == "scr/a" {
			t.Errorf("tag created for %s", a)
		}
	}
	paths := 0
	for a := range found {
		if strings.HasPrefix(a, "json/x/") {
			paths++
		}
	}
	if paths < 2 {
		t.Errorf("JSONPath tags: %v", found)
	}
	docs := m.list(func(d bson.M) bool { return d["protocolSourceObjectAddress"] == "plain/text" })
	if d := docs[0]; d["tag"] != "MQTT:37:plain/text" || d["type"] != "string" || d["group2"] != "plain" {
		t.Errorf("created tag: %v", d)
	}
	st, _ := c.StatsDoc()
	if st["files"].(int64) < 1 || st["errors"] != int64(0) {
		t.Errorf("stats: %v", st)
	}
}

func TestPublish(t *testing.T) {
	fast(t)
	url, stop := startBroker(t, "127.0.0.1:0", nil)
	at := bson.NewDateTimeFromTime(time.UnixMilli(1750000000123))
	m := newMemory(
		bson.M{"_id": 1.0, "tag": "A/1", "type": "analog", "origin": "supervised", "group1": "KA W", "group2": "b+c", "ungroupedDescription": "Volts #1",
			"value": 1.5, "timeTagAtSource": at, "protocolSourceConnectionNumber": 1.0},
		bson.M{"_id": 2.0, "tag": "D", "type": "digital", "origin": "supervised", "value": 1.0, "invalid": true, "protocolSourceConnectionNumber": 1.0},
		bson.M{"_id": 3.0, "tag": "S", "type": "string", "origin": "supervised", "valueString": "abc", "protocolSourceConnectionNumber": 1.0},
		bson.M{"_id": 4.0, "tag": "CMD", "type": "analog", "origin": "command", "protocolSourceConnectionNumber": 1.0},
		bson.M{"_id": 5.0, "tag": "MINE", "type": "analog", "origin": "supervised", "protocolSourceConnectionNumber": 37.0},
	)
	c := start(t, connDoc(url, bson.M{"publishTopicRoot": "root/x/", "topics": bson.A{"#"}}), m)
	connected(t, c)
	const byTag = "root/x/@json-scada/tags/KA W/A|1/value"
	// a client that comes later gets the values, which are retained
	eventually(t, "snapshot", func() bool { d, _ := c.StatsDoc(); return d["published"] == int64(3) })
	p := newPeer(t, url, "root/#")
	eventually(t, "retained", func() bool { return p.last("root/x/S/value") != "" && p.last(byTag) != "" && p.last("root/x/D") != "" })
	want := `{"value":1.5,"valueString":"1.5","valueJson":"1.5","type":"double","timestamp":1750000000123,"good":true}`
	if got := p.last(byTag); got != want {
		t.Errorf("by tag:\n%s\n%s", got, want)
	}
	if got := p.last("root/x/KA W/b^c/Volts @1"); got != "1.5" {
		t.Errorf("by groups: %q", got)
	}
	if got := p.last("root/x/D/value"); got != `{"value":true,"valueString":"true","valueJson":"true","type":"boolean","good":false}` {
		t.Errorf("digital: %s", got)
	}
	for i := range 50 {
		m.set(1, bson.M{"value": float64(i)})
	}
	eventually(t, "changes", func() bool { return p.last("root/x/KA W/b^c/Volts @1") == "49" })
	if n := len(p.list("root/x/KA W/b^c/Volts @1")); n != 51 {
		t.Errorf("%d messages for 50 changes", n)
	}
	n := len(p.list("root/x/D"))
	m.set(2, bson.M{"other": 1}) // nothing that is published
	m.set(3, bson.M{"valueString": "def"})
	eventually(t, "string", func() bool { return p.last("root/x/S") == "def" })
	if len(p.list("root/x/D")) != n {
		t.Error("published without a change")
	}
	for _, d := range m.list(func(bson.M) bool { return true }) {
		if strings.HasPrefix(fieldStr(d, "protocolSourceObjectAddress"), "root/") {
			t.Errorf("tag created for what the driver publishes: %v", d["tag"])
		}
	}

	// a broker without the retained messages gets all the values again
	p.Disconnect(10)
	stop()
	m.set(2, bson.M{"value": 0.0}) // while there is no connection
	startBroker(t, strings.TrimPrefix(url, "mqtt://"), nil)
	p = newPeer(t, url, "root/#")
	eventually(t, "snapshot of the new session", func() bool {
		return p.last("root/x/S") == "def" && p.last("root/x/D") == "false" && p.last("root/x/KA W/b^c/Volts @1") == "49"
	})
}

func TestCommands(t *testing.T) {
	fast(t)
	url, stop := startBroker(t, "127.0.0.1:0", nil)
	m := newMemory()
	c := start(t, connDoc(url, nil), m)
	connected(t, c)
	p := newPeer(t, url, "cmd/#")
	acks := 0
	run := func(d bson.M) string {
		t.Helper()
		m.inserted <- d
		acks++
		eventually(t, "acknowledgement", func() bool { m.mu.Lock(); defer m.mu.Unlock(); return len(m.acks) == acks })
		return m.lastAck()
	}
	d := command("cmd/a", "double", 1.5)
	d["protocolSourceCommandDuration"], d["protocolSourceCommandUseSBO"] = 2.0, true
	if a := run(d); a != "ACK "+sentResult {
		t.Error(a)
	}
	eventually(t, "command", func() bool { return p.last("cmd/a") == "1.5" })
	if q := p.got["cmd/a"][0].Qos(); q != 2 {
		t.Errorf("QoS %d", q)
	}
	run(command("cmd/b", "boolean", 1))
	eventually(t, "boolean", func() bool { return p.last("cmd/b") == "true" })
	// the retained one is given to a client that comes later, the other is not
	p.Disconnect(10)
	p = newPeer(t, url, "cmd/#")
	eventually(t, "retained command", func() bool { return p.last("cmd/a") == "1.5" })
	if p.last("cmd/b") != "" {
		t.Error("a command without retain was retained")
	}

	for name, d := range map[string]bson.M{
		"no type": command("cmd/a", "", 1), "unknown type": command("cmd/a", "blob", 1), "wildcard": command("cmd/#", "double", 1),
		"no topic": command("", "double", 1), "sparkplug": command("spBv1.0/G/NCMD/N", "double", 1),
	} {
		if a := run(d); !strings.HasPrefix(a, "NAK ") {
			t.Errorf("%s: %s", name, a)
		}
	}
	old := command("cmd/a", "double", 9)
	old["timeTag"] = bson.NewDateTimeFromTime(time.Now().Add(-time.Hour))
	if a := run(old); a != "NAK command expired" {
		t.Error(a)
	}
	p.Disconnect(10)
	stop()
	eventually(t, "disconnected", func() bool { _, on := c.StatsDoc(); return !on })
	if a := run(command("cmd/a", "double", 8)); a != "NAK no connection to the broker" {
		t.Error(a)
	}
	// and it is not sent afterwards
	startBroker(t, strings.TrimPrefix(url, "mqtt://"), nil)
	p = newPeer(t, url, "cmd/#")
	connected(t, c)
	run(command("cmd/z", "int8", 300))
	eventually(t, "later command", func() bool { return p.last("cmd/z") == "127" })
	if l := p.list("cmd/a"); len(l) != 0 {
		t.Errorf("refused command sent: %v", l)
	}
}

func TestNextBroker(t *testing.T) {
	fast(t)
	dead, stop := startBroker(t, "127.0.0.1:0", nil)
	stop()
	url, _ := startBroker(t, "127.0.0.1:0", nil)
	c := start(t, connDoc(url, bson.M{"endpointURLs": bson.A{dead, url}}), newMemory())
	connected(t, c)
	if d, _ := c.StatsDoc(); d["address"] != strings.Replace(url, "mqtt", "tcp", 1) {
		t.Errorf("address %v", d["address"])
	}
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

	good := start(t, connDoc(url, bson.M{"useSecurity": true, "rootCertFilePath": ca}), newMemory())
	eventually(t, "TLS", func() bool { return up(good) })
	good.Stop()
	bad := start(t, connDoc(url, bson.M{"useSecurity": true}), newMemory())
	eventually(t, "refused", func() bool { d, _ := bad.StatsDoc(); return strings.Contains(d["lastError"].(string), "certificate") })
	bad.Stop()
	any := start(t, connDoc(url, bson.M{"useSecurity": true, "chainValidation": false}), newMemory())
	eventually(t, "no validation", func() bool { return up(any) })
}
