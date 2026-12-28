/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// What waits: commands, values, values without a tag and files must not go
// where, or when, they no longer should.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// A command that waits for another one is not sent in a later session.
func TestCommandsStayInTheirSession(t *testing.T) {
	fast(t)
	url, stop := startBroker(t, "127.0.0.1:0", nil)
	m := newMemory()
	m.busy = make(chan struct{})
	c := start(t, connDoc(url, nil), m)
	connected(t, c)

	// The timeTag is ahead, as with another clock, so that it does not tell
	// that the command is older than the session.
	insert := func(topic string) {
		t.Helper()
		d := command(topic, "double", 1)
		d["timeTag"] = bson.NewDateTimeFromTime(time.Now().Add(time.Minute))
		m.inserted <- d
		eventually(t, "command taken", func() bool { return len(m.inserted) == 0 })
	}
	insert("cmd/before/1")
	insert("cmd/before/2")
	time.Sleep(50 * time.Millisecond) // the last one is taken, and then marked
	stop()
	eventually(t, "session lost", func() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.session == nil })
	insert("cmd/outage")
	time.Sleep(50 * time.Millisecond)

	startBroker(t, strings.TrimPrefix(url, "mqtt://"), nil)
	connected(t, c)
	p := newPeer(t, url, "cmd/#")
	insert("cmd/after")
	close(m.busy)
	eventually(t, "all acknowledged", func() bool { m.mu.Lock(); defer m.mu.Unlock(); return len(m.acks) == 4 })
	eventually(t, "the new command", func() bool { return p.last("cmd/after") == "1" })
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, want := range []string{"NAK the connection", "NAK the connection", "NAK no connection", "ACK"} {
		if !strings.HasPrefix(m.acks[i], want) {
			t.Errorf("command %d: %s, want %s", i, m.acks[i], want)
		}
	}
	for _, topic := range []string{"cmd/before/1", "cmd/before/2", "cmd/outage"} {
		if l := p.list(topic); len(l) > 0 {
			t.Errorf("%s was sent in the new session: %v", topic, l)
		}
	}
}

// One given during an outage may also come late from the change stream.
func TestCommandOlderThanTheSession(t *testing.T) {
	fast(t)
	url, _ := startBroker(t, "127.0.0.1:0", nil)
	m := newMemory()
	c := start(t, connDoc(url, nil), m)
	connected(t, c)
	p := newPeer(t, url, "cmd/#")
	d := command("cmd/late", "double", 1)
	d["timeTag"] = bson.NewDateTimeFromTime(time.Now().Add(-5 * time.Second))
	m.inserted <- d
	eventually(t, "refused", func() bool { return strings.HasPrefix(m.lastAck(), "NAK the command was given before") })
	m.inserted <- command("cmd/new", "double", 2)
	eventually(t, "the next one", func() bool { return p.last("cmd/new") == "2" })
	if l := p.list("cmd/late"); len(l) > 0 {
		t.Errorf("sent: %v", l)
	}
}

func tagDoc(id float64, addr string) bson.M {
	return bson.M{"_id": id, "tag": fmt.Sprint("T", id), "protocolSourceObjectAddress": addr}
}

// idle is a connection that is not started, with publishing on.
func idle(m *memory, docs ...bson.M) *Connection {
	c := NewConnection(Normalize(connDoc("mqtt://127.0.0.1:1", nil)), m)
	c.Tags = m
	c.pub.enable(true)
	c.SetBindings(docs)
	return c
}

func num(n float64) Value { return Value{Type: "analog", Num: n, Asdu: "double"} }

// written lists the writes as id=value.
func (m *memory) written() (out []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, op := range m.writes {
		out = append(out, fmt.Sprintf("%v=%v", op.ID, op.Set["sourceDataUpdate"].(bson.M)["valueAtSource"]))
	}
	return out
}

func expect(t *testing.T, m *memory, want ...string) {
	t.Helper()
	if got := m.written(); !slices.Equal(got, want) {
		t.Errorf("written %v, want %v", got, want)
	}
}

func TestQueuedValuesOfMovedTags(t *testing.T) {
	m := newMemory()
	c := idle(m, tagDoc(1, "a"), tagDoc(2, "b"), tagDoc(3, "c"))
	c.put("a", num(10))
	c.put("b", num(20))
	c.put("c", num(30))
	c.SetBindings([]bson.M{tagDoc(1, "a"), tagDoc(2, "b2")}) // 2 moved, 3 is gone
	c.put("b2", num(21))
	c.put("b", num(22)) // no tag there
	c.pub.drain(context.Background())
	expect(t, m, "1=10", "2=21")

	c.SetBindings([]bson.M{tagDoc(1, "a"), tagDoc(2, "b")}) // and back
	c.put("b", num(23))
	c.pub.drain(context.Background())
	if w := m.written(); w[len(w)-1] != "2=23" {
		t.Errorf("not written after it moved back: %v", w)
	}
	if c.pub.bytes != 0 {
		t.Errorf("%d bytes counted in an empty queue", c.pub.bytes)
	}
}

func TestHeldValuesOfMovedTags(t *testing.T) {
	m := newMemory()
	c := idle(m, tagDoc(1, "a"), tagDoc(2, "b"), tagDoc(3, "c"))
	now := time.Now()
	until := now.Add(time.Hour)
	c.pub.gate.Set(now, map[string]jsscan.Entry{key(1.0): {Interval: time.Hour, Until: until},
		key(2.0): {Interval: time.Hour, Until: until}, key(3.0): {Off: true, Until: until}})
	for i := range 2 {
		c.put("a", num(10+float64(i)))
		c.put("b", num(20+float64(i)))
		c.put("c", num(30+float64(i)))
	}
	c.pub.drain(context.Background())
	expect(t, m, "1=10", "2=20")
	c.SetBindings([]bson.M{tagDoc(1, "a"), tagDoc(2, "b2"), tagDoc(3, "c2")})
	c.pub.gate.Set(now, nil) // the suppression ends: what is held goes on
	c.pub.flushHeld(now.Add(2 * time.Hour))
	c.pub.drain(context.Background())
	expect(t, m, "1=10", "2=20", "1=11")
}

// The tags may be changed while the database cannot be reached: they are read
// again before what waited is written.
func TestMovedTagsAfterAFailure(t *testing.T) {
	m := newMemory()
	c := idle(m, tagDoc(1, "a"), tagDoc(2, "b"))
	loadErr := errors.New("down")
	c.LoadBindings = func(context.Context) ([]bson.M, error) {
		return []bson.M{tagDoc(1, "a"), tagDoc(2, "b2")}, loadErr
	}
	m.down = true
	c.put("a", num(10))
	c.put("b", num(20))
	ctx := context.Background()
	if c.pub.write(ctx) {
		t.Fatal("the write did not fail")
	}
	m.down = false
	if c.pub.write(ctx) {
		t.Fatal("written without reading the tags")
	}
	expect(t, m)
	loadErr = nil
	if !c.pub.write(ctx) {
		t.Fatal("the write failed")
	}
	expect(t, m, "1=10")
}

// A tag found by the creation of tags at a new address, before the reload, is
// bound to both.
func TestMovedTagBoundTwice(t *testing.T) {
	m := newMemory()
	c := idle(m, tagDoc(1, "a"))
	m.tags[key(1.0)] = tagDoc(1, "a2")
	c.put("a2", num(2))
	if n, _, err := c.createSome(context.Background()); n != 0 || err != nil {
		t.Fatal(n, err)
	}
	c.put("a", num(1))
	c.SetBindings([]bson.M{tagDoc(1, "a2")})
	c.pub.drain(context.Background())
	expect(t, m, "1=2")
}

func TestValueQueueBytes(t *testing.T) {
	m := newMemory()
	var docs []bson.M
	for i := range 60 {
		docs = append(docs, tagDoc(float64(i), fmt.Sprint("a", i)))
	}
	c := idle(m, docs...)
	long := strings.Repeat("x", 6<<20) // shared, it takes no memory
	for i := range 60 {
		c.put(fmt.Sprint("a", i), Value{Num: float64(i), Str: long})
	}
	if c.pub.bytes > queueMaxBytes {
		t.Errorf("%d bytes wait", c.pub.bytes)
	}
	sum := 0
	for _, op := range c.pub.queue {
		sum += op.size
	}
	if sum != c.pub.bytes || len(c.pub.queue) < 10 {
		t.Errorf("%d bytes counted, %d wait in %d values", c.pub.bytes, sum, len(c.pub.queue))
	}
	if last := c.pub.queue[len(c.pub.queue)-1]; last.ID != 59.0 {
		t.Errorf("the newest value was dropped, the last one is %v", last.ID)
	}
}

// The value that waited for a tag goes before the ones received after a reload
// found the tag.
func TestPendingValueOrder(t *testing.T) {
	m := newMemory(tagDoc(1, "a"))
	c := idle(m)
	c.put("a", num(1))
	c.put("b", num(5))
	c.SetBindings([]bson.M{tagDoc(1, "a")})
	c.put("a", num(2))
	c.put("b", num(6))
	if n, left, err := c.createSome(context.Background()); n != 1 || left || err != nil {
		t.Fatal(n, left, err)
	}
	c.pub.drain(context.Background())
	expect(t, m, "1=1", "1=2", "1001=6")
	if len(c.pending) != 0 || len(c.order) != 0 || c.pendingBytes != 0 {
		t.Errorf("left: %v %v %d", c.pending, c.order, c.pendingBytes)
	}

	// waits again after the tag is removed
	c.put("c", num(1))
	c.SetBindings([]bson.M{tagDoc(9, "c")})
	c.SetBindings(nil)
	c.put("c", num(2))
	if !slices.Equal(c.order, []string{"c"}) {
		t.Errorf("order: %v", c.order)
	}
}

func TestFileQueueLimits(t *testing.T) {
	q := func() *fileQueue { return &fileQueue{data: map[string][]byte{}, wake: make(chan struct{}, 1)} }
	check := func(f *fileQueue, n int) {
		t.Helper()
		sum := 0
		for _, d := range f.data {
			sum += len(d)
		}
		if len(f.order) != n || len(f.data) != n || f.bytes != sum {
			t.Errorf("%d in order, %d files, want %d; %d bytes counted, want %d", len(f.order), len(f.data), n, f.bytes, sum)
		}
	}
	f, dropped := q(), 0
	for i := range filesMax + 5 {
		dropped += f.put(fmt.Sprint(i), []byte("x"), true)
	}
	check(f, filesMax)
	if dropped != 5 || f.data["4"] != nil || f.data["5"] == nil || f.data[fmt.Sprint(filesMax+4)] == nil {
		t.Errorf("%d dropped, not the oldest", dropped)
	}
	if n := f.put("again", []byte("x"), false); n != 1 || f.data["again"] != nil {
		t.Error("one put back took the place of a newer one")
	}

	f = q()
	part := make([]byte, filesMaxBytes/4)
	for _, n := range []string{"a", "b", "c", "d"} {
		if f.put(n, part, true) != 0 {
			t.Errorf("%s: dropped within the limit", n)
		}
	}
	if n := f.put("a", make([]byte, len(part)+1), true); n != 1 || f.data["a"] == nil || f.data["b"] != nil {
		t.Errorf("replaced with a longer one: %d dropped", n)
	}
	check(f, 3)
	if n := f.put("huge", make([]byte, filesMaxBytes+1), true); n != 3 || f.data["huge"] == nil {
		t.Errorf("too long: %d dropped", n)
	}
	check(f, 1)
	f.take()
	check(f, 0)
}

// downFiles is a store that never works.
type downFiles struct{}

func (downFiles) Save(ctx context.Context, _ string, _ []byte) error { return errors.New("down") }

func TestFilesDroppedOnStop(t *testing.T) {
	fast(t)
	url, _ := startBroker(t, "127.0.0.1:0", nil)
	m := newMemory()
	cfg := Normalize(connDoc(url, bson.M{"topicsAsFiles": bson.A{"cam/#"}}))
	c := NewConnection(cfg, m)
	c.Files = downFiles{}
	c.Start()
	t.Cleanup(c.Stop)
	connected(t, c)
	p := newPeer(t, url)
	for i := range 3 {
		p.send(t, fmt.Sprint("cam/", i), "old")
	}
	eventually(t, "files wait", func() bool {
		c.files.mu.Lock()
		defer c.files.mu.Unlock()
		return len(c.files.data) == 3
	})
	c.Stop()
	if len(c.files.data) != 0 || len(c.files.order) != 0 || c.files.bytes != 0 {
		t.Errorf("%d files left for the next start", len(c.files.data))
	}
}

func TestFilesDroppedAreCounted(t *testing.T) {
	c := idle(newMemory())
	c.putFile("a", make([]byte, filesMaxBytes), true)
	c.putFile("b", []byte("x"), true)
	if d, _ := c.StatsDoc(); d["filesDropped"] != int64(1) || d["errors"] != int64(1) {
		t.Errorf("stats: %v", d)
	}
}
