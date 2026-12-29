/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The driver against in-process go-bacnet devices on loopback UDP ports.

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/otfabric/go-bacnet"
	"github.com/otfabric/go-bacnet/apdu"
	"github.com/otfabric/go-bacnet/client"
	"github.com/otfabric/go-bacnet/server"
	"github.com/otfabric/go-bacnet/server/object"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"

	"go.mongodb.org/mongo-driver/v2/bson"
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

func (f *fakeDB) Existing(_ context.Context, dev uint32) (map[string]ExistingTag, map[string]bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var docs []bson.M
	for _, d := range f.tags {
		if d["protocolSourceCommonAddress"] == float64(dev) {
			docs = append(docs, d)
		}
	}
	a, b := existingTags(docs)
	return a, b, nil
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

func (f *fakeDB) SetCommandOf(_ context.Context, id any, cmd float64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tags[id.(float64)]["commandOfSupervised"] = cmd
	return nil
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

func (f *fakeDB) value(tag string) bson.M {
	d := f.byTag(tag)
	if d == nil {
		return bson.M{}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if v := f.sets[d["_id"]]; v != nil {
		return v
	}
	return bson.M{}
}

type testDevice struct {
	srv    *server.Server
	dev    *object.Device
	points map[string]*object.Point
	addr   string
}

func startDevice(t *testing.T, inst uint32, addr string, opts ...server.Option) *testDevice {
	t.Helper()
	dev, err := object.NewDevice(object.DeviceConfig{Instance: inst, Name: fmt.Sprintf("AHU-%d", inst), VendorID: 999, VendorName: "Acme",
		ModelName: "AC-1", FirmwareRevision: "1.2", SerialNumber: "SN1"})
	if err != nil {
		t.Fatal(err)
	}
	td := &testDevice{dev: dev, points: map[string]*object.Point{}}
	add := func(key string, p *object.Point, err error) {
		t.Helper()
		if err == nil {
			err = dev.Add(p)
		}
		if err != nil {
			t.Fatal(err)
		}
		td.points[key] = p
	}
	p, err := object.NewAnalogInput(object.PointConfig{Instance: 1, Name: "Supply temp", Description: "Supply air", Units: 62, Value: 21.1})
	add("AI", p, err)
	p, err = object.NewAnalogOutput(object.PointConfig{Instance: 1, Name: "Valve", Units: 98, Value: 10})
	add("AO", p, err)
	p, err = object.NewBinaryInput(object.PointConfig{Instance: 1, Name: "Fan", Active: true, ActiveText: "Running", InactiveText: "Stopped"})
	add("BI", p, err)
	p, err = object.NewBinaryOutput(object.PointConfig{Instance: 1, Name: "Fan cmd"})
	add("BO", p, err)
	p, err = object.NewMultiStateValue(object.PointConfig{Instance: 1, Name: "Mode", NumberOfStates: 3, State: 2,
		StateText: []string{"Off", "Auto", "Hand"}, Commandable: true})
	add("MSV", p, err)
	td.srv, err = server.New(dev, append([]server.Option{server.WithLocalAddr(addr)}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = td.srv.Close() })
	td.addr = td.srv.Local().String()
	return td
}

func startDriver(t *testing.T, db *fakeDB, over bson.M) (*Connection, *jssecevents.Writer) {
	t.Helper()
	doc := bson.M{"protocolConnectionNumber": 7.0, "name": "BMS", "ipAddressLocalBind": "127.0.0.1:0", "autoCreateTags": true,
		"pollingInterval": 100.0, "timeoutMs": 200.0, "maxRetries": 1.0}
	for k, v := range over {
		doc[k] = v
	}
	c := NewConnection(Normalize(doc), db)
	c.Commands, c.Tags, c.LoadBindings = db, db, db.bindings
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
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if f() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func command(t *testing.T, c *Connection, db *fakeDB, id string, inst float64, addr, asdu string, value any) (bool, string) {
	t.Helper()
	c.HandleCommand(context.Background(), bson.M{"_id": id, "tag": "t", "protocolSourceCommonAddress": inst,
		"protocolSourceObjectAddress": addr, "protocolSourceASDU": asdu, "value": value, "timeTag": time.Now()})
	eventually(t, "the ack of "+id, func() bool {
		db.mu.Lock()
		defer db.mu.Unlock()
		_, ok := db.acks[id]
		return ok
	})
	db.mu.Lock()
	defer db.mu.Unlock()
	return db.ackOK[id], db.acks[id]
}

func kinds(w *jssecevents.Writer) map[string]int {
	out := map[string]int{}
	for {
		select {
		case e := <-w.C():
			out[e.Kind]++
		default:
			return out
		}
	}
}

func TestLoopback(t *testing.T) {
	t.Parallel()
	dev := startDevice(t, 1001, "127.0.0.1:0")
	db := newFakeDB()
	// polling is slow, so that a quick change can only come from a notification
	c, w := startDriver(t, db, bson.M{"ipAddresses": bson.A{dev.addr}, "pollingInterval": 60000.0})

	eventually(t, "the first values", func() bool {
		return db.value("BMS;1001;multi-state-value:1")["valueStringAtSource"] == "Auto"
	})
	if v := db.value("BMS;1001;analog-input:1"); v["valueAtSource"] != 21.1 || v["invalidAtSource"] != false || v["causeOfTransmissionAtSource"] != "20" {
		t.Errorf("AI = %v", v)
	}
	ai := db.byTag("BMS;1001;analog-input:1")
	if ai["unit"] != "°C" || ai["type"] != "analog" || ai["group2"] != "AHU-1001" || ai["ungroupedDescription"] != "Supply temp" || ai["notes"] != "Supply air" {
		t.Errorf("AI tag: %v", ai)
	}
	if bi := db.byTag("BMS;1001;binary-input:1"); bi["type"] != "digital" || bi["stateTextTrue"] != "Running" || bi["stateTextFalse"] != "Stopped" {
		t.Errorf("BI tag: %v", bi)
	}
	if db.byTag("BMS;1001;analog-input:1;cmd") != nil || db.byTag("BMS;1001;device:1001") != nil {
		t.Error("a tag that should not exist was created")
	}
	sup, cmd := db.byTag("BMS;1001;analog-output:1"), db.byTag("BMS;1001;analog-output:1;cmd")
	if cmd == nil || cmd["origin"] != "command" || cmd["supervisedOfCommand"] != sup["_id"] || sup["commandOfSupervised"] != cmd["_id"] {
		t.Errorf("command link: %v / %v", sup, cmd)
	}
	if n := len(db.tags); n != 8 {
		t.Errorf("%d tags created, want 8", n)
	}

	eventually(t, "the subscriptions", func() bool { d, _ := c.StatsDoc(); return d["covSubscriptions"] == int64(5) })
	if err := dev.points["AI"].SetPresentValue(bacnet.RealValue(25.5)); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the notified value", func() bool { return db.value("BMS;1001;analog-input:1")["valueAtSource"] == 25.5 })

	if ok, desc := command(t, c, db, "c1", 1001, "analog-output:1", "real", 55.5); !ok {
		t.Fatalf("command refused: %s", desc)
	}
	eventually(t, "the commanded value", func() bool { return db.value("BMS;1001;analog-output:1")["valueAtSource"] == 55.5 })
	if v := dev.points["AO"].PresentValue(); v.Real != 55.5 {
		t.Errorf("device value %v", v)
	}
	// a higher priority, then released: the default priority's command shows again
	if ok, desc := command(t, c, db, "c2", 1001, "AO:1@5", "real", 70.0); !ok {
		t.Fatal(desc)
	}
	eventually(t, "the higher priority value", func() bool { return db.value("BMS;1001;analog-output:1")["valueAtSource"] == 70.0 })
	if ok, desc := command(t, c, db, "c3", 1001, "AO:1@5", "null", 0.0); !ok {
		t.Fatal(desc)
	}
	eventually(t, "the released value", func() bool { return db.value("BMS;1001;analog-output:1")["valueAtSource"] == 55.5 })

	for id, x := range map[string]struct {
		inst       float64
		addr, asdu string
		value      any
	}{
		"r1": {1001, "analog-input:1", "real", 1.0},        // not writable
		"r2": {1001, "analog-output:99", "real", 1.0},      // no such object
		"r3": {1001, "binary-output:1", "enumerated", 2.0}, // out of range
		"r4": {1001, "multi-state-value:1", "", 1.5},       // not an integer
		"r5": {5555, "analog-output:1", "real", 1.0},       // no such device
		"r6": {1001, "garbage", "real", 1.0},
	} {
		if ok, _ := command(t, c, db, id, x.inst, x.addr, x.asdu, x.value); ok {
			t.Errorf("command %s accepted", id)
		}
	}
	c.HandleCommand(context.Background(), bson.M{"_id": "old", "protocolSourceCommonAddress": 1001.0,
		"protocolSourceObjectAddress": "AO:1", "value": 1.0, "timeTag": time.Now().Add(-time.Minute)})
	if db.acks["old"] != "command expired" {
		t.Errorf("expired command: %q", db.acks["old"])
	}

	id := c.PeerIdentity()
	if id == nil || !strings.Contains(fmt.Sprint(id["devices"]), "Acme") {
		t.Errorf("identity: %v", id)
	}
	if k := kinds(w); k[KindPeerIdentified] != 1 || k[KindCmdRejected] != 3 || k[KindCmdObjectUnknown] != 2 || k[KindCmdStaleTime] != 1 {
		t.Errorf("security events: %v", k)
	}

	// the device goes and comes back
	_ = dev.srv.Close()
	for _, d := range c.deviceList() {
		d.requestGI()
	}
	eventually(t, "invalid values", func() bool {
		v := db.value("BMS;1001;analog-input:1")
		return v["invalidAtSource"] == true && v["valueAtSource"] == 25.5
	})
	if st, online := c.StatsDoc(); online || st["status"] != "disconnected" {
		t.Errorf("stats while offline: %v", st)
	}
	if ok, desc := command(t, c, db, "off", 1001, "analog-output:1", "real", 1.0); ok || !strings.Contains(desc, "offline") {
		t.Errorf("command to an offline device: %v %s", ok, desc)
	}
	startDevice(t, 1001, dev.addr)
	eventually(t, "the values of the restarted device", func() bool {
		v := db.value("BMS;1001;analog-input:1")
		return v["invalidAtSource"] == false && v["valueAtSource"] == 21.1
	})
	if len(db.tags) != 8 {
		t.Errorf("%d tags after the restart, want 8", len(db.tags))
	}
}

// refuse answers a service as a device without it would, by an error.
func refuse(services ...uint8) server.Option {
	return server.WithAuthorizer(func(_ context.Context, r server.Request) error {
		for _, s := range services {
			if r.Service == s {
				return &bacnet.RejectError{Reason: bacnet.RejectReasonUnrecognizedService}
			}
		}
		return nil
	})
}

func TestDeviceWithoutRPMAndCOV(t *testing.T) {
	t.Parallel()
	dev := startDevice(t, 5, "127.0.0.1:0", refuse(apdu.ServiceReadPropertyMultiple, apdu.ServiceSubscribeCOV))
	db := newFakeDB()
	c, _ := startDriver(t, db, bson.M{"ipAddresses": bson.A{dev.addr}})
	eventually(t, "the first values", func() bool {
		return db.value("BMS;5;multi-state-value:1")["valueStringAtSource"] == "Auto"
	})
	if err := dev.points["AI"].SetPresentValue(bacnet.RealValue(30)); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the polled value", func() bool { return db.value("BMS;5;analog-input:1")["valueAtSource"] == 30.0 })
	if st, _ := c.StatsDoc(); st["covSubscriptions"] != int64(0) || st["covNotifications"] != int64(0) {
		t.Errorf("stats: %v", st)
	}
}

// stall answers ReadPropertyMultiple too late for the driver while drop says so,
// which the driver sees as a request without an answer.
func stall(drop func() bool) server.Option {
	return server.WithAuthorizer(func(_ context.Context, r server.Request) error {
		if r.Service == apdu.ServiceReadPropertyMultiple && drop() {
			time.Sleep(600 * time.Millisecond) // the driver waits 2 x 200 ms
		}
		return nil
	})
}

// One unanswered ReadPropertyMultiple, as when the device is away for a moment,
// must not turn it into a device read one property at a time.
func TestOneLostRPMKeepsRPM(t *testing.T) {
	t.Parallel()
	var drop atomic.Bool
	var served atomic.Int32
	dev := startDevice(t, 8, "127.0.0.1:0", stall(func() bool {
		if drop.CompareAndSwap(true, false) {
			return true
		}
		served.Add(1)
		return false
	}))
	db := newFakeDB()
	startDriver(t, db, bson.M{"ipAddresses": bson.A{dev.addr}, "useCov": false})
	eventually(t, "the first values", func() bool { return db.value("BMS;8;analog-input:1")["valueAtSource"] != nil })
	drop.Store(true)
	eventually(t, "the lost request", func() bool { return !drop.Load() })
	before := served.Load()
	eventually(t, "more ReadPropertyMultiple requests", func() bool { return served.Load() >= before+5 })
}

// A device that drops every ReadPropertyMultiple is still read, one property at
// a time.
func TestDeviceDroppingRPM(t *testing.T) {
	t.Parallel()
	dev := startDevice(t, 9, "127.0.0.1:0", stall(func() bool { return true }))
	db := newFakeDB()
	startDriver(t, db, bson.M{"ipAddresses": bson.A{dev.addr}, "useCov": false})
	eventually(t, "the values", func() bool { return db.value("BMS;9;multi-state-value:1")["valueStringAtSource"] == "Auto" })
}

func TestManualTagsStatusAndMissing(t *testing.T) {
	t.Parallel()
	dev := startDevice(t, 6, "127.0.0.1:0")
	db := newFakeDB()
	tag := func(id float64, name string, inst any, addr string) {
		db.tags[id] = bson.M{"_id": id, "tag": name, "origin": "supervised", "protocolSourceCommonAddress": inst, "protocolSourceObjectAddress": addr}
	}
	tag(1, "text", 6.0, "MSV:1/state-text[3]")
	tag(2, "name", "6", "device:6/object-name")
	tag(3, "prio", 6.0, "AO:1/priority-array")
	tag(4, "missing", 6.0, "AI:77")
	tag(5, "nodev", 99.0, "AI:1")
	tag(6, "ai", 6.0, "AI:1")
	tag(7, "bad", 6.0, "nonsense")
	_, w := startDriver(t, db, bson.M{"ipAddresses": bson.A{dev.addr}, "autoCreateTags": false})
	eventually(t, "the values", func() bool {
		return db.value("text")["valueStringAtSource"] == "Hand" && db.value("name")["valueStringAtSource"] == "AHU-6" &&
			db.value("missing")["invalidAtSource"] == true && db.value("nodev")["invalidAtSource"] == true
	})
	if s := db.value("prio")["valueStringAtSource"]; s != "[null"+strings.Repeat(",null", 15)+"]" {
		t.Errorf("priority array: %v", s)
	}
	if len(db.value("bad")) != 0 || len(db.tags) != 7 {
		t.Error("unparsable tag published, or tags created")
	}
	if err := dev.points["AI"].WriteProperty(context.Background(), object.Write{Property: bacnet.PropertyReference{Identifier: bacnet.PropertyOutOfService}, Value: bacnet.BoolValue(true)}); err != nil {
		t.Fatal(err)
	} else {
		eventually(t, "the out-of-service quality", func() bool { return db.value("ai")["blockedAtSource"] == true })
	}
	if k := kinds(w); k[KindAccessObjectNonexistent] != 1 {
		t.Errorf("security events: %v", k)
	}
}

func TestAnotherDeviceAtTheAddress(t *testing.T) {
	t.Parallel()
	dev := startDevice(t, 10, "127.0.0.1:0")
	db := newFakeDB()
	c, w := startDriver(t, db, bson.M{"ipAddresses": bson.A{dev.addr}})
	eventually(t, "device 10", func() bool { return db.value("BMS;10;analog-input:1")["invalidAtSource"] == false })
	_ = dev.srv.Close()
	for _, d := range c.deviceList() {
		d.requestGI()
	}
	eventually(t, "invalid values", func() bool { return db.value("BMS;10;analog-input:1")["invalidAtSource"] == true })
	startDevice(t, 11, dev.addr)
	eventually(t, "device 11", func() bool { return db.value("BMS;11;analog-input:1")["invalidAtSource"] == false })
	if l := c.deviceList(); len(l) != 1 || l[0].inst != 11 {
		t.Errorf("devices: %d", len(l))
	}
	if db.value("BMS;10;analog-input:1")["invalidAtSource"] != true {
		t.Error("the tags of the replaced device are valid")
	}
	if k := kinds(w); k[KindPeerIdentityChanged] != 1 {
		t.Errorf("security events: %v", k)
	}
}

func TestSuspendedConnectionDoesNotPublish(t *testing.T) {
	t.Parallel()
	dev := startDevice(t, 12, "127.0.0.1:0")
	db := newFakeDB()
	c, _ := startDriver(t, db, bson.M{"ipAddresses": bson.A{dev.addr}})
	c.Stop()
	c.Cfg.KeepProtocolRunningWhileInactive = true // of the driver instance
	c.Start()
	eventually(t, "the first value", func() bool { return db.value("BMS;12;analog-input:1")["valueAtSource"] == 21.1 })
	c.Suspend()
	_ = dev.points["AI"].SetPresentValue(bacnet.RealValue(1))
	time.Sleep(400 * time.Millisecond)
	if v := db.value("BMS;12;analog-input:1")["valueAtSource"]; v != 21.1 {
		t.Errorf("an inactive node published %v", v)
	}
	c.Start()
	eventually(t, "the value after the activation", func() bool { return db.value("BMS;12;analog-input:1")["valueAtSource"] == 1.0 })
}

func TestReadOnlyConnectionCannotWrite(t *testing.T) {
	t.Parallel()
	dev := startDevice(t, 13, "127.0.0.1:0")
	cfg := Normalize(bson.M{"commandsEnabled": false, "ipAddressLocalBind": "127.0.0.1:0", "ipAddresses": bson.A{dev.addr}})
	c := NewConnection(cfg, newFakeDB())
	cl, err := c.open()
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	tg, _ := cfg.Static[0].Target()
	err = cl.WriteProperty(context.Background(), tg, bacnet.ObjectIdentifier{Type: 1, Instance: 1},
		bacnet.PropertyReference{Identifier: bacnet.PropertyPresentValue}, bacnet.RealValue(1), nil)
	if err == nil || !strings.Contains(err.Error(), client.ErrServiceNotAllowed.Error()) {
		t.Errorf("write on a read-only connection: %v", err)
	}
}
