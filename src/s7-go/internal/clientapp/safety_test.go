/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Command safety, address bounds and the instance settings.

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/otfabric/go-s7comm/wire"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// A command the library would split into several requests is refused before
// anything is written: a later part could fail and leave the PLC half written.
func TestCommandOfOneRequestOnly(t *testing.T) {
	t.Parallel()
	plc := startPLC(t)
	db := newFakeDB()
	c, _ := startDriver(t, db, bson.M{"ipAddresses": bson.A{plc.addr}, "maxPduSize": 240.0})
	eventually(t, "the session", online(c))
	cl, _ := c.session()
	limit := maxWrite(cl.ConnectionInfo().PDUSize)
	empty := strings.Repeat("\x00", 200)
	before := plc.read(t, 2, 750, 200)
	if before != empty {
		t.Fatalf("% X", before)
	}
	for asdu, n := range map[string]int{"char[400]": 400, "string[254]": 254, "wstring[200]": 200} {
		ok, desc := command(t, c, db, bson.M{"protocolSourceObjectAddress": "DB2.DBB750", "protocolSourceASDU": asdu,
			"valueString": strings.Repeat("A", n)})
		if ok || !strings.Contains(desc, "one write request takes") {
			t.Errorf("%s: %v %q", asdu, ok, desc)
		}
		if plc.read(t, 2, 750, 200) != empty {
			t.Fatalf("%s: written", asdu)
		}
	}
	// the largest that fits is written
	ok, desc := command(t, c, db, bson.M{"protocolSourceObjectAddress": "DB2.DBB0",
		"protocolSourceASDU": "char[" + itoa(limit) + "]", "valueString": strings.Repeat("B", limit)})
	if !ok || plc.read(t, 2, 0, limit) != strings.Repeat("B", limit) {
		t.Errorf("%v %q", ok, desc)
	}
}

// A replayed insert, on this node or on another one after a failover, is not
// executed again.
func TestCommandExecutedOnce(t *testing.T) {
	t.Parallel()
	plc := startPLC(t)
	db := newFakeDB()
	over := bson.M{"ipAddresses": bson.A{plc.addr}, "pollingInterval": 60000.0}
	a, _ := startDriver(t, db, over)
	b, _ := startDriver(t, db, over)
	eventually(t, "the sessions", func() bool { return online(a)() && online(b)() })
	doc := bson.M{"_id": bson.NewObjectID(), "tag": "CMD", "timeTag": bson.NewDateTimeFromTime(time.Now()),
		"protocolSourceObjectAddress": "DB1.DBW0", "value": 7.0}
	a.HandleCommand(context.Background(), doc)
	if got := plc.read(t, 1, 0, 2); got != "\x00\x07" {
		t.Fatalf("% X", got)
	}
	plc.write(t, 1, 0, 0, 1) // the PLC moves on
	b.HandleCommand(context.Background(), doc)
	a.HandleCommand(context.Background(), doc)
	if got := plc.read(t, 1, 0, 2); got != "\x00\x01" {
		t.Errorf("executed again: % X", got)
	}
	db.mu.Lock()
	defer db.mu.Unlock()
	if !db.ackOK[doc["_id"]] || db.acks[doc["_id"]] != "OK" {
		t.Errorf("the outcome was overwritten: %q", db.acks[doc["_id"]])
	}
}

func TestCommandNotClaimed(t *testing.T) {
	t.Parallel()
	plc := startPLC(t)
	db := newFakeDB()
	db.claimErr = errors.New("no primary")
	c, _ := startDriver(t, db, bson.M{"ipAddresses": bson.A{plc.addr}})
	eventually(t, "the session", online(c))
	ok, desc := command(t, c, db, bson.M{"protocolSourceObjectAddress": "DB1.DBW0", "value": 7.0})
	if ok || desc != "" || plc.read(t, 1, 0, 2) != "\x00\x00" {
		t.Errorf("%v %q", ok, desc)
	}
}

// A tag that ends past the last address is left out; the others are read.
func TestAddressPastTheEnd(t *testing.T) {
	t.Parallel()
	last := wire.MaxS7AnyByteOffset
	for addr, asdu := range map[string]string{"DB1.DBW" + itoa(last): "", "DB1.DBD" + itoa(last-2): "",
		"MB" + itoa(last-1): "string[2]"} {
		if _, err := newBinding(tagDoc(1, addr, asdu)); err == nil {
			t.Errorf("%s %s accepted", addr, asdu)
		}
	}
	for _, addr := range []string{"DB1.DBW" + itoa(last-1), "DB1.DBB" + itoa(last), "DB1.DBX" + itoa(last) + ".7", "T65535"} {
		if _, err := newBinding(tagDoc(1, addr, "")); err != nil {
			t.Error(err)
		}
	}
	plc := startPLC(t)
	db := newFakeDB(tagDoc(1, "DB1.DBW0", ""), tagDoc(2, "DB1.DBW"+itoa(last), ""))
	c, _ := startDriver(t, db, bson.M{"ipAddresses": bson.A{plc.addr}})
	eventually(t, "the good tag", func() bool { return db.is(1, 0) })
	time.Sleep(200 * time.Millisecond) // some polls more
	if !online(c)() || !db.is(1, 0) || db.value(2) != nil {
		t.Errorf("%v %v", db.value(1), db.value(2))
	}
}

func TestKeepRunningIsAnInstanceSetting(t *testing.T) {
	t.Parallel()
	c := Normalize(bson.M{"keepProtocolRunningWhileInactive": true}) // not a connection key
	if c.KeepProtocolRunningWhileInactive {
		t.Error("read from the connection")
	}
	c.applyInstance(bson.M{"keepProtocolRunningWhileInactive": true})
	if !c.KeepProtocolRunningWhileInactive {
		t.Error("not read from the instance")
	}
	c.applyInstance(nil)
	if c.KeepProtocolRunningWhileInactive {
		t.Error("on without an instance document")
	}
}

// Claim on a real MongoDB; set S7_TEST_MONGO to the URI of a throwaway one.
func TestMongoClaim(t *testing.T) {
	uri := os.Getenv("S7_TEST_MONGO")
	if uri == "" {
		t.Skip("S7_TEST_MONGO not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cli, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cli.Disconnect(context.Background()) }()
	coll := cli.Database("s7_claim_test_" + bson.NewObjectID().Hex()).Collection("commandsQueue")
	defer func() { _ = coll.Database().Drop(context.Background()) }()
	m := MongoCommands{Coll: coll}
	insert := func(extra bson.M) any {
		id := bson.NewObjectID()
		doc := bson.M{"_id": id}
		for k, v := range extra {
			doc[k] = v
		}
		if _, err := coll.InsertOne(ctx, doc); err != nil {
			t.Fatal(err)
		}
		return id
	}
	for name, doc := range map[string]bson.M{"new": {}, "undelivered": {"delivered": false}} {
		id := insert(doc)
		var wg sync.WaitGroup
		var mu sync.Mutex
		taken := 0
		for range 8 {
			wg.Go(func() {
				ok, err := m.Claim(ctx, id)
				if err != nil {
					t.Error(err)
				}
				if ok {
					mu.Lock()
					taken++
					mu.Unlock()
				}
			})
		}
		wg.Wait()
		if taken != 1 {
			t.Errorf("%s: taken %d times", name, taken)
		}
	}
	for name, doc := range map[string]bson.M{"delivered": {"delivered": true}, "acknowledged": {"ackTimeTag": time.Now()},
		"cancelled": {"cancelReason": "expired"}} {
		if ok, err := m.Claim(ctx, insert(doc)); ok || err != nil {
			t.Errorf("%s: %v %v", name, ok, err)
		}
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
