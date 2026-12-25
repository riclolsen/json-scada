/*
 * IEC 60870-5-101/103/104 protocol drivers for {json:scada} - ack tests
 * {json:scada} - Copyright (c) 2020 - 2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 */

package cliapp

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"iec60870-5/internal/conv"
	"iec60870-5/internal/model"
	"iec60870-5/internal/testmongo"

	"github.com/riclolsen/go-iecp5/asdu"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

func cmdAck(ack, term bool, ca, ioa int, typ asdu.TypeID) conv.IecCmdAck {
	return conv.IecCmdAck{Ack: ack, Term: term, ConnNumber: 1, CommonAddress: ca, ObjectAddress: ioa,
		TypeID: int(typ), AckTimeTag: time.Now()}
}

// TestMatchAck checks the correlation of confirmations with the commands
// sent: oldest first, per common address, object address and type, never a
// command not sent or too old, and a termination closing a confirmed one.
func TestMatchAck(t *testing.T) {
	c := &Conn{}
	c.AddPending("a", 2, 100, int(asdu.C_SC_NA_1))
	c.AddPending("b", 2, 100, int(asdu.C_SC_NA_1))
	c.AddPending("other-ca", 3, 100, int(asdu.C_SC_NA_1))
	c.AddPending("setpoint", 2, 100, int(asdu.C_SE_NC_1))
	failed := c.AddPending("not-sent", 2, 200, int(asdu.C_SC_NA_1))
	c.RemovePending(failed)

	steps := []struct {
		ack    conv.IecCmdAck
		wantID interface{}
		wantOK bool
	}{
		{cmdAck(true, false, 2, 100, asdu.C_SC_NA_1), "a", true},        // oldest first
		{cmdAck(true, true, 2, 100, asdu.C_SC_NA_1), "a", true},         // closes "a" (actTerm)
		{cmdAck(false, false, 2, 100, asdu.C_SC_NA_1), "b", true},       // then "b"
		{cmdAck(true, true, 2, 100, asdu.C_SC_NA_1), nil, false},        // nothing left
		{cmdAck(true, false, 2, 100, asdu.C_SE_NC_1), "setpoint", true}, // by type
		{cmdAck(true, false, 3, 100, asdu.C_SC_NA_1), "other-ca", true}, // by common address
		{cmdAck(true, false, 2, 200, asdu.C_SC_NA_1), nil, false},       // never sent
		{cmdAck(true, false, 2, 100, asdu.C_SC_NA_1), nil, false},       // late duplicate
	}
	for i, s := range steps {
		id, ok := c.matchAck(s.ack)
		if id != s.wantID || ok != s.wantOK {
			t.Fatalf("step %d: got (%v, %v), want (%v, %v)", i, id, ok, s.wantID, s.wantOK)
		}
	}

	// IEC 103: the confirmation has no command type
	c.AddPending("gc", 1, 160*65536+145*256, 20)
	if id, ok := c.matchAck(cmdAck(true, false, 1, 160*65536+145*256, 0)); id != "gc" || !ok {
		t.Fatalf("103 confirmation: got (%v, %v)", id, ok)
	}

	// too old
	c.AddPending("old", 5, 1, int(asdu.C_SC_NA_1))
	c.mu.Lock()
	c.pending[len(c.pending)-1].at = time.Now().Add(-AckWindow - time.Second)
	c.mu.Unlock()
	if id, ok := c.matchAck(cmdAck(true, false, 5, 1, asdu.C_SC_NA_1)); ok {
		t.Fatalf("expired command matched: %v", id)
	}

	// a lost connection forgets everything
	c.AddPending("lost", 6, 1, int(asdu.C_SC_NA_1))
	c.ConnectionLost()
	if _, ok := c.matchAck(cmdAck(true, false, 6, 1, asdu.C_SC_NA_1)); ok {
		t.Fatal("command of a lost connection matched")
	}
}

// TestWriteAckByID checks that a correlated confirmation is written on its
// own commandsQueue entry only.
func TestWriteAckByID(t *testing.T) {
	_, db := testmongo.DB(t, "json_scada_cliack_test")
	col := db.Collection(jsmongo.CommandsQueueCollectionName)
	ctx := context.Background()
	res, err := col.InsertMany(ctx, []interface{}{
		bson.M{"name": "first", "protocolSourceConnectionNumber": 1.0},
		bson.M{"name": "second", "protocolSourceConnectionNumber": 1.0},
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{ackQ: make(chan conv.IecCmdAck, 10)}
	c := &Conn{Cfg: model.ConnCfg{ProtocolConnectionNumber: 1}}
	e.Conns = []*Conn{c}
	c.AddPending(res.InsertedIDs[0], 2, 100, int(asdu.C_SC_NA_1))
	c.AddPending(res.InsertedIDs[1], 2, 100, int(asdu.C_SC_NA_1))

	e.EnqueueAcks([]conv.IecCmdAck{cmdAck(false, false, 2, 100, asdu.C_SC_NA_1)})
	e.carryAcks = append(e.carryAcks, <-e.ackQ)
	if !e.flushAcks(col) {
		t.Fatal("ack not written")
	}

	want := map[string]interface{}{"first": false, "second": nil}
	cur, err := col.Find(ctx, bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	var got []bson.M
	if err := cur.All(ctx, &got); err != nil {
		t.Fatal(err)
	}
	for _, d := range got {
		name := d["name"].(string)
		if d["ack"] != want[name] {
			t.Errorf("%s: ack %v, want %v", name, d["ack"], want[name])
		}
	}
}

// TestPointRounds checks that a point is updated at most once per bulk write
// and in acquisition order.
func TestPointRounds(t *testing.T) {
	v := func(ca, ioa int, val float64) conv.IecValue {
		return conv.IecValue{ConnNumber: 1, CommonAddress: ca, Address: ioa, Value: val}
	}
	rounds := pointRounds([]conv.IecValue{v(1, 1, 1), v(1, 2, 1), v(1, 1, 2), v(2, 1, 1), v(1, 1, 3)})
	if len(rounds) != 3 || len(rounds[0]) != 3 || len(rounds[1]) != 1 || len(rounds[2]) != 1 {
		t.Fatalf("rounds %v", rounds)
	}
	if rounds[1][0].Value != 2 || rounds[2][0].Value != 3 {
		t.Fatalf("order lost: %v", rounds)
	}
}

// TestTakeSelectedValue checks that a select confirmation releases the
// execute of its own value only, and that a refused select drops it.
func TestTakeSelectedValue(t *testing.T) {
	exec := conv.BuildInfoObj(int(asdu.C_SE_NC_1), 500, 1.5, false, 0, conv.Quality{}, nil, 1, 0, false)
	c := &Conn{}
	c.SetLastSelected(exec, 1)
	if !c.SelectPending() {
		t.Fatal("select not pending")
	}
	if c.TakeSelected(conv.SelectConfirm{Ca: 1, Ioa: 500, Type: asdu.C_SE_NC_1, Value: 2.5}) != nil {
		t.Fatal("confirmation of another value took the execute")
	}
	if c.TakeSelected(conv.SelectConfirm{Ca: 1, Ioa: 500, Type: asdu.C_SE_NC_1, Value: 1.5}) != exec {
		t.Fatal("matching confirmation did not take the execute")
	}
	c.SetLastSelected(exec, 1)
	c.DropSelected(conv.SelectConfirm{Ca: 1, Ioa: 500, Type: asdu.C_SE_NC_1, Value: 1.5})
	if c.SelectPending() {
		t.Fatal("refused select still pending")
	}
}

// TestWriteActTerm checks that a termination is recorded as actTerm, and that
// one without a confirmation also decides the ack.
func TestWriteActTerm(t *testing.T) {
	_, db := testmongo.DB(t, "json_scada_cliterm_test")
	col := db.Collection(jsmongo.CommandsQueueCollectionName)
	ctx := context.Background()
	res, err := col.InsertMany(ctx, []interface{}{
		bson.M{"name": "confirmed"},
		bson.M{"name": "unconfirmed"},
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{ackQ: make(chan conv.IecCmdAck, 10)}
	c := &Conn{Cfg: model.ConnCfg{ProtocolConnectionNumber: 1}}
	e.Conns = []*Conn{c}
	c.AddPending(res.InsertedIDs[0], 2, 100, int(asdu.C_SC_NA_1))
	c.AddPending(res.InsertedIDs[1], 2, 101, int(asdu.C_SC_NA_1))

	e.EnqueueAcks([]conv.IecCmdAck{
		cmdAck(true, false, 2, 100, asdu.C_SC_NA_1), // ACT_CON +
		cmdAck(true, true, 2, 100, asdu.C_SC_NA_1),  // ACT_TERM +
		cmdAck(false, true, 2, 101, asdu.C_SC_NA_1), // ACT_TERM - without ACT_CON
	})
	for i := 0; i < 3; i++ {
		e.carryAcks = append(e.carryAcks, <-e.ackQ)
	}
	if !e.flushAcks(col) {
		t.Fatal("acks not written")
	}
	want := map[string][2]interface{}{"confirmed": {true, true}, "unconfirmed": {false, false}}
	cur, err := col.Find(ctx, bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	var got []bson.M
	if err := cur.All(ctx, &got); err != nil {
		t.Fatal(err)
	}
	for _, d := range got {
		w := want[d["name"].(string)]
		if d["ack"] != w[0] || d["actTerm"] != w[1] {
			t.Errorf("%s: ack %v actTerm %v, want %v %v", d["name"], d["ack"], d["actTerm"], w[0], w[1])
		}
	}
}

// TestMatchSelectOnly checks that a select sent alone is closed by its select
// confirmation only, and an execute's confirmation never closes it.
func TestMatchSelectOnly(t *testing.T) {
	sel := func(ack bool) conv.IecCmdAck {
		a := cmdAck(ack, false, 2, 100, asdu.C_SC_NA_1)
		a.Select = true
		return a
	}
	c := &Conn{}
	c.AddPendingSelect("select", 2, 100, int(asdu.C_SC_NA_1))
	c.AddPending("execute", 2, 100, int(asdu.C_SC_NA_1))
	if id, ok := c.matchAck(cmdAck(true, false, 2, 100, asdu.C_SC_NA_1)); id != "execute" || !ok {
		t.Fatalf("execute confirmation: got (%v, %v)", id, ok)
	}
	if id, ok := c.matchAck(sel(true)); id != "select" || !ok {
		t.Fatalf("select confirmation: got (%v, %v)", id, ok)
	}
	if id, ok := c.matchAck(sel(true)); ok {
		t.Fatalf("duplicate select confirmation matched %v", id)
	}
	// the execute's termination still finds the execute
	if id, ok := c.matchAck(cmdAck(true, true, 2, 100, asdu.C_SC_NA_1)); id != "execute" || !ok {
		t.Fatalf("termination: got (%v, %v)", id, ok)
	}
	// a negative select confirmation also refuses a client select-before-operate command
	c.AddPending("sbo", 2, 100, int(asdu.C_SC_NA_1))
	if id, ok := c.matchAck(sel(false)); id != "sbo" || !ok {
		t.Fatalf("negative select of an SBO command: got (%v, %v)", id, ok)
	}
	// a positive one never confirms it (its execute does)
	c.AddPending("sbo2", 2, 100, int(asdu.C_SC_NA_1))
	if id, ok := c.matchAck(sel(true)); ok {
		t.Fatalf("positive select confirmed an SBO command: %v", id)
	}
}
