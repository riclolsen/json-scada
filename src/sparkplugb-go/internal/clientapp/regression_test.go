/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/otfabric/go-sparkplugb/edge"
	"github.com/otfabric/go-sparkplugb/payload"
	pb "github.com/otfabric/go-sparkplugb/proto"
	"github.com/otfabric/go-sparkplugb/topic"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// quietEdge is an edge node without a broker, after its birth.
func quietEdge(t *testing.T) (*edgeSession, *memory) {
	t.Helper()
	m := newMemory(edgePoints()...)
	c := NewConnection(Normalize(edgeDoc("mqtt://b", nil)), m)
	c.Points = memPoints{m}
	m.change = c.feed.change
	docs, _ := c.Points.Snapshot(context.Background())
	c.feed.load(docs)
	c.feed.published(c.feed.birth())
	return &edgeSession{c: c, asked: make(chan struct{}, 1), end: make(chan error, 1)}, m
}

func dcmd(t *testing.T, name string, alias uint64) edge.Command {
	t.Helper()
	m, err := payload.NewMetric(name, payload.Double, 7.0)
	if err != nil {
		t.Fatal(err)
	}
	return edge.Command{Type: topic.DCMD, DeviceID: "D",
		Metrics: []edge.CommandMetric{{Name: name, Alias: alias, HasAlias: alias != 0, Metric: m}}}
}

func TestCommandsAreForTheLastBirth(t *testing.T) {
	s, m := quietEdge(t)
	ctx, c := context.Background(), s.c
	run := func(what string, cmd edgeCommand, want int) {
		t.Helper()
		s.command(ctx, cmd)
		if n := len(m.queuedCommands()); n != want {
			t.Errorf("%s: %d commands queued, not %d", what, n, want)
		}
	}
	now := func(name string, alias uint64) edgeCommand { return c.arrived(dcmd(t, name, alias), time.Now()) }

	run("by name", now("CMD", 0), 1)
	run("by alias", now("", 4), 2)
	m.set(4, bson.M{"description": "described anew"})
	run("another description", now("", 4), 3)

	// the alias goes to another metric, which no host was told of
	waiting := now("", 4)
	m.set(4, bson.M{"tag": "OTHER"})
	run("renamed, by alias", now("", 4), 3)
	run("renamed, by the old name", now("CMD", 0), 3)
	run("renamed, by the new name", now("OTHER", 0), 3)
	m.set(30, bson.M{"tag": "NEW", "type": "analog", "origin": "command", "protocolSourceConnectionNumber": 1.0,
		"protocolSourceObjectAddress": 1.0})
	run("created", now("NEW", 0), 3)

	// a birth that is not sent yet changes nothing
	points := c.feed.birth()
	run("birth not sent", now("OTHER", 0), 3)
	c.feed.published(points)
	run("sent before the birth", waiting, 3)
	run("after the birth", now("", 4), 4)
	if q := m.queuedCommands()[3]; q["tag"] != "OTHER" {
		t.Errorf("%v", q)
	}
	run("created, after the birth", now("NEW", 0), 5)

	m.set(4, bson.M{"type": "digital"})
	run("another type", now("OTHER", 0), 5)
	m.mu.Lock()
	delete(m.tags, key(30.0))
	m.mu.Unlock()
	run("deleted", now("NEW", 0), 5)
	c.feed.offline()
	run("offline", now("OTHER", 0), 5)
}

func TestReceivedCommandKeepsItsAge(t *testing.T) {
	s, m := quietEdge(t)
	at := time.Now().Add(-3 * time.Second)
	s.command(context.Background(), s.c.arrived(dcmd(t, "CMD", 0), at))
	q := m.queuedCommands()
	if len(q) != 1 || q[0]["timeTag"] != bson.NewDateTimeFromTime(at) {
		t.Fatalf("not stamped with its arrival at %v: %v", at, q)
	}
	old := time.Now().Add(-time.Minute)
	s.command(context.Background(), s.c.arrived(dcmd(t, "CMD", 0), old))
	reboot, _ := payload.NewMetric(metricReboot, payload.Boolean, true)
	s.command(context.Background(), s.c.arrived(edge.Command{Type: topic.NCMD,
		Metrics: []edge.CommandMetric{{Name: metricReboot, Metric: reboot}}}, old))
	if len(m.queuedCommands()) != 1 || len(s.end) != 0 {
		t.Error("a command that waited too long was executed")
	}
}

func TestValuesGoOnWithANewDescription(t *testing.T) {
	s, m := quietEdge(t)
	m.set(1, bson.M{"description": "described anew", "value": 2.5})
	if q := s.c.feed.waiting(); len(q) != 1 || q[0].num != 2.5 || !s.c.feed.needsBirth() {
		t.Errorf("%v, birth %v", q, s.c.feed.needsBirth())
	}
}

func TestMetricsWithOneAddress(t *testing.T) {
	fast(t)
	url, _ := startBroker(t, "127.0.0.1:0", nil)
	m := newMemory()
	h := start(t, hostDoc(url, nil), m)
	n := foreignNode(t, url)
	ctx := context.Background()
	member, _ := payload.NewMetric("rpm", payload.Double, 1.0)
	inst, err := payload.NewTemplateInstance("D", "Motor", []*pb.Payload_Metric{member}, nil)
	if err != nil {
		t.Fatal(err)
	}
	zero, _ := payload.NewMetric("rpm", payload.Double, 0.0)
	def, err := payload.NewTemplateDefinition("Motor", "1", []*pb.Payload_Metric{zero}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := n.PublishBirth(ctx, []*pb.Payload_Metric{def, inst}); err != nil {
		t.Fatal(err)
	}
	const p = "spBv1.0/F/N/D/"
	eventually(t, "member of the edge node", func() bool { return m.value(p+"rpm") == 1.0 })

	if err := n.PublishDeviceBirth(ctx, "D", []*pb.Payload_Metric{
		metric(t, "Motor/Speed", 1, payload.Double, 10.0), metric(t, "Motor|Speed", 2, payload.Double, 20.0),
		metric(t, "A/B", 3, payload.Double, 30.0), metric(t, "rpm", 4, payload.Double, 40.0),
	}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the others", func() bool { return m.value(p+"A|B") == 30.0 })
	eventually(t, "shared by the edge node and a device", func() bool { return m.value(p+"rpm") == "invalid" })
	var data []*pb.Payload_Metric
	for alias, v := range map[uint64]float64{1: 11, 2: 21, 3: 31, 4: 41} {
		x, _ := payload.NewAliasMetric(alias, payload.Double, v)
		data = append(data, x)
	}
	if err := n.PublishDeviceData(ctx, "D", data); err != nil {
		t.Fatal(err)
	}
	eventually(t, "data", func() bool { return m.value(p+"A|B") == 31.0 })
	if s := m.source(p + "Motor|Speed"); s != nil {
		t.Errorf("two metrics in one tag: %v", s)
	}
	if v := m.value(p + "rpm"); v != "invalid" {
		t.Errorf("rpm: %v", v)
	}
	// nor a command to the address of the device metric and the template member
	m.inserted <- command(p+"rpm", "", 1)
	eventually(t, "command to a shared address", func() bool {
		return strings.HasPrefix(m.lastAck(), "NAK a metric of the edge node and one of a device")
	})
	if d, _ := h.StatsDoc(); !strings.Contains(d["lastError"].(string), p+"Motor|Speed") {
		t.Errorf("not reported: %v", d["lastError"])
	}

	// a command must name the metric as the birth does
	m.inserted <- command(p+"Motor|Speed", "", 1)
	eventually(t, "ambiguous command", func() bool { return strings.HasPrefix(m.lastAck(), "NAK two metrics") })
	m.inserted <- command(p+"Motor/Speed", "", 1)
	eventually(t, "exact command", func() bool { return strings.HasPrefix(m.lastAck(), "ACK") })
}

func TestDeviceCalledNodeControl(t *testing.T) {
	fast(t)
	url, _ := startBroker(t, "127.0.0.1:0", nil)
	m := newMemory()
	start(t, hostDoc(url, nil), m)
	n := foreignNode(t, url)
	ctx := context.Background()
	if err := n.PublishBirth(ctx, []*pb.Payload_Metric{metric(t, "x", 1, payload.Double, 1.0)}); err != nil {
		t.Fatal(err)
	}
	if err := n.PublishDeviceBirth(ctx, nodeControl, []*pb.Payload_Metric{
		metric(t, "Reboot", 2, payload.Boolean, false),
	}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the device", func() bool { return m.value("spBv1.0/F/N/Node Control/Reboot") != nil })
	for _, name := range []string{"Reboot", "Rebirth"} {
		m.inserted <- command("spBv1.0/F/N/Node Control/"+name, "", 1)
		eventually(t, name, func() bool { return strings.HasPrefix(m.lastAck(), "NAK the address is also") })
	}
	m.inserted <- command("spBv1.0/F/DCMD/N/Node Control/Reboot", "", 1)
	eventually(t, "explicit DCMD", func() bool { return strings.HasPrefix(m.lastAck(), "ACK") })

	if err := Normalize(edgeDoc(url, bson.M{"deviceId": nodeControl})).Validate(); err == nil {
		t.Error("an edge node with a device called Node Control")
	}
}

func TestChangesThatWaitAcrossABirth(t *testing.T) {
	s, m := quietEdge(t)
	f := s.c.feed
	m.set(1, bson.M{"value": 2.0})
	first := f.waiting()
	m.set(1, bson.M{"value": 3.0})
	if len(first) != 1 || first[0].num != 2 {
		t.Fatalf("%v", first)
	}
	// the birth keeps what still waited, to be sent before it
	f.birth()
	m.set(1, bson.M{"value": 4.0})
	if q := f.ended(); len(q) != 1 || q[0].num != 3 {
		t.Errorf("before the birth: %v", q)
	}
	if q := f.waiting(); len(q) != 1 || q[0].num != 4 {
		t.Errorf("after the birth: %v", q)
	}
}

func TestNoSessionBeforeTheTagsAreLoaded(t *testing.T) {
	fast(t)
	url, _ := startBroker(t, "127.0.0.1:0", nil)
	em, m := newMemory(edgePoints()...), newMemory()
	c := NewConnection(Normalize(hostDoc(url, nil)), m)
	c.Tags = m
	fail := make(chan bool)
	c.LoadOwnNodes = func(ctx context.Context) (map[string]bool, error) {
		select {
		case bad := <-fail:
			if bad {
				return nil, errors.New("no database")
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return map[string]bool{"G/N": true}, nil
	}
	c.LoadBindings = func(context.Context, bool) ([]bson.M, error) { return nil, nil }
	c.Start()
	defer c.Stop()
	fail <- true
	fail <- true
	// it is in the third load now
	if d, on := c.StatsDoc(); on || d["sessions"] != int64(0) || d["lastError"] != "no database" {
		t.Errorf("connected without the edge nodes of this system: %v", d)
	}
	fail <- false
	eventually(t, "connected", func() bool { _, on := c.StatsDoc(); return on })
	e := start(t, edgeDoc(url, bson.M{"primaryHostId": "H"}), em)
	eventually(t, "births", func() bool { return e.stats.births(e) > 0 })
	time.Sleep(500 * time.Millisecond)
	if l := m.list(func(bson.M) bool { return true }); len(l) != 0 {
		t.Errorf("tags of an own edge node: %v", l)
	}
}
