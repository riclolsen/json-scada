/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Security events of the BBMD registration, of answers nobody asked for and
// of writes by other hosts.

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/otfabric/go-bacnet"
	"github.com/otfabric/go-bacnet/client"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// eventLog keeps the events a writer got.
type eventLog struct {
	w   *jssecevents.Writer
	all []jssecevents.Event
}

func (l *eventLog) of(kind string) (out []jssecevents.Event) {
	for {
		select {
		case e := <-l.w.C():
			l.all = append(l.all, e)
			continue
		default:
		}
		break
	}
	for _, e := range l.all {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func rawSocket(t *testing.T) *net.UDPConn {
	t.Helper()
	s, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func localAddr(t *testing.T, c *Connection) *net.UDPAddr {
	t.Helper()
	var addr string
	eventually(t, "the socket", func() bool {
		d, _ := c.StatsDoc()
		addr, _ = d["localAddress"].(string)
		return addr != ""
	})
	a, err := net.ResolveUDPAddr("udp4", addr)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestWritesByOthers(t *testing.T) {
	t.Parallel()
	dev := startDevice(t, 20, "127.0.0.1:0")
	db := newFakeDB()
	c, w := startDriver(t, db, bson.M{"ipAddresses": bson.A{dev.addr}})
	log := &eventLog{w: w}
	ao := bacnet.ObjectIdentifier{Type: bacnet.ObjectTypeAnalogOutput, Instance: 1}
	eventually(t, "the device", func() bool { return len(c.deviceList()) == 1 && c.deviceList()[0].online.Load() })
	d := c.deviceList()[0]

	// slot waits until the driver knows the value at a priority
	slot := func(p int, want string) {
		t.Helper()
		eventually(t, "the priority array", func() bool {
			d.requestGI()
			d.mu.Lock()
			defer d.mu.Unlock()
			s := d.prios[ao]
			return s != nil && s.known && !s.written() && s.slots[p-1] == want
		})
	}
	other, err := client.New(client.WithLocalAddr("127.0.0.1:0"))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	target, _ := c.Cfg.Static[0].Target()
	foreign := func(p uint8, v bacnet.ApplicationValue) {
		t.Helper()
		if err := other.WriteProperty(context.Background(), target, ao,
			bacnet.PropertyReference{Identifier: bacnet.PropertyPresentValue}, v, &p); err != nil {
			t.Fatal(err)
		}
	}

	// the driver's own commands and releases are not reported
	slot(8, "null")
	for i, x := range []struct {
		addr, asdu string
		value      float64
		prio       int
		want       string
	}{{"AO:1", "real", 40, 8, "40"}, {"AO:1", "real", 41, 8, "41"}, {"AO:1@5", "real", 50, 5, "50"}, {"AO:1@5", "null", 0, 5, "null"}} {
		if ok, desc := command(t, c, db, string(rune('a'+i)), 20, x.addr, x.asdu, x.value); !ok {
			t.Fatal(desc)
		}
		slot(x.prio, x.want)
	}
	// nor is a lower priority, or the one the device itself writes
	foreign(12, bacnet.RealValue(1))
	slot(12, "1")
	foreign(6, bacnet.RealValue(2))
	slot(6, "2")
	if a, b := log.of(KindCmdOverwritten), log.of(KindCmdForeignWrite); len(a)+len(b) != 0 {
		t.Fatalf("events without a foreign write: %v %v", a, b)
	}

	foreign(3, bacnet.RealValue(99.5))
	slot(3, "99.5")
	ev := log.of(KindCmdForeignWrite)
	if len(ev) != 1 || ev[0].Previous != "null" || ev[0].Value != "99.5" || ev[0].Fields["priority"] != 3 ||
		ev[0].Tag != "BMS;20;analog-output:1" || ev[0].PeerAddress != dev.addr {
		t.Errorf("write at a higher priority: %+v", ev)
	}
	foreign(8, bacnet.RealValue(77))
	slot(8, "77")
	ev = log.of(KindCmdOverwritten)
	if len(ev) != 1 || ev[0].Previous != "41" || ev[0].Value != "77" || ev[0].Fields["priority"] != 8 {
		t.Errorf("command replaced: %+v", ev)
	}
}

func TestPriorityChecksOff(t *testing.T) {
	t.Parallel()
	dev := startDevice(t, 21, "127.0.0.1:0")
	db := newFakeDB()
	c, _ := startDriver(t, db, bson.M{"ipAddresses": bson.A{dev.addr}, "priorityCheckInterval": 0.0})
	eventually(t, "a value", func() bool { return db.value("BMS;21;analog-output:1")["invalidAtSource"] == false })
	if ok, desc := command(t, c, db, "x", 21, "AO:1", "real", 5.0); !ok {
		t.Fatal(desc)
	}
	d := c.deviceList()[0]
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.prios) != 0 {
		t.Error("priority arrays were read")
	}
}

// TestInactiveNodeForgetsPriorities: the commands of the active node must not
// look like those of others to a standby node, or to it once active.
func TestInactiveNodeForgetsPriorities(t *testing.T) {
	c := NewConnection(Normalize(bson.M{}), newFakeDB())
	d := newDevice(c, nil, 1, client.Target{}, "")
	d.priorityOf(bacnet.ObjectIdentifier{Type: 1, Instance: 1}).known = true
	c.Active = func() bool { return false }
	if err := d.checkPriorities(context.Background(), false); err != nil || len(d.prios) != 0 {
		t.Errorf("%v, %d arrays kept", err, len(d.prios))
	}
}

func TestUnsolicitedResponses(t *testing.T) {
	t.Parallel()
	dev := startDevice(t, 22, "127.0.0.1:0")
	db := newFakeDB()
	c, w := startDriver(t, db, bson.M{"ipAddresses": bson.A{dev.addr}, "pollingInterval": 60000.0})
	log := &eventLog{w: w}
	eventually(t, "the subscriptions", func() bool { d, _ := c.StatsDoc(); return d["covSubscriptions"] == int64(5) })
	to, s := localAddr(t, c), rawSocket(t)
	send := func(n int) {
		for i := range n {
			// Original-Unicast-NPDU with a SimpleACK of WriteProperty
			_, _ = s.WriteToUDP([]byte{0x81, 0x0a, 0x00, 0x09, 0x01, 0x00, 0x20, byte(i), 0x0f}, to)
			time.Sleep(time.Millisecond)
		}
	}
	count := func() int { c.sec.mu.Lock(); defer c.sec.mu.Unlock(); return c.sec.unsolicited }
	send(unsolicitedMax)
	eventually(t, "the answers", func() bool { return count() >= unsolicitedMax })
	if e := log.of(KindProtoUnsolicited); len(e) != 0 {
		t.Errorf("a few late answers were reported: %+v", e)
	}
	send(30)
	eventually(t, "the event", func() bool { return len(log.of(KindProtoUnsolicited)) == 1 })
}

func TestBBMDEvents(t *testing.T) {
	t.Parallel()
	bbmd := rawSocket(t)
	go func() { // refuses every registration
		buf := make([]byte, 1500)
		for {
			n, from, err := bbmd.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if n >= 4 && buf[1] == 0x05 {
				_, _ = bbmd.WriteToUDP([]byte{0x81, 0x00, 0x00, 0x06, 0x00, 0x30}, from)
			}
		}
	}()
	addr := bbmd.LocalAddr().String()
	c, w := startDriver(t, newFakeDB(), bson.M{"bbmdAddress": addr})
	log := &eventLog{w: w}
	eventually(t, "the refused registration", func() bool { return len(log.of(KindBBMDFailed)) == 1 })
	if e := log.of(KindBBMDFailed)[0]; e.PeerAddress != addr || e.PeerIP != "127.0.0.1" || e.Value == "" || e.Error == "" {
		t.Errorf("event: %+v", e)
	}
	// a Forwarded-NPDU (an I-Am) from a host that is not the BBMD
	fake := rawSocket(t)
	_, _ = fake.WriteToUDP([]byte{0x81, 0x04, 0x00, 0x18, 127, 0, 0, 1, 0xba, 0xc0, 0x01, 0x00,
		0x10, 0x00, 0xc4, 0x02, 0x00, 0x00, 0x05, 0x22, 0x01, 0xe0, 0x91, 0x03}, localAddr(t, c))
	eventually(t, "the impostor", func() bool {
		e := log.of(KindProtoPeerMismatch)
		return len(e) == 1 && e[0].PeerAddress == fake.LocalAddr().String()
	})
}

// TestBBMDRegistrationStates uses the diagnostics as go-bacnet writes them:
// check them when the library is updated.
func TestBBMDRegistrationStates(t *testing.T) {
	c := NewConnection(Normalize(bson.M{"bbmdAddress": "10.0.0.1"}), newFakeDB())
	w := jssecevents.NewWriter(64)
	c.SetSecurity(w, jssecevents.Origin{}, nil)
	diag := func(msg string, f map[string]any) {
		c.secDiagnostic(client.Diagnostic{Kind: "foreign_device", Message: msg, Fields: f})
	}
	recovered := func() { diag("foreign-device registration recovered", map[string]any{"attempts": 2}) }
	diag("foreign-device renewal failed; registration still valid", map[string]any{"failure": "timeout", "error": "x", "valid_for": "30s"})
	recovered()
	diag("local Original-Broadcast-NPDU ignored (foreign device)", map[string]any{"from": "10.0.0.7:47808"})
	diag("BVLC-Result with no pending registration", map[string]any{"code": 0, "from": "10.0.0.1:47808"})
	if k := kinds(w); len(k) != 0 {
		t.Errorf("normal conditions reported: %v", k)
	}
	diag("foreign-device registration expired; broadcasts unavailable", nil)
	diag("foreign-device registration failed; broadcasts unavailable", map[string]any{"failure": "timeout", "error": "x"})
	diag("foreign-device registration failed; broadcasts unavailable", map[string]any{"failure": "timeout", "error": "x"})
	recovered()
	recovered()
	if k := kinds(w); len(k) != 3 || k[KindBBMDLost] != 1 || k[KindBBMDFailed] != 1 || k[KindBBMDRestored] != 1 {
		t.Errorf("events: %v", k)
	}
}
