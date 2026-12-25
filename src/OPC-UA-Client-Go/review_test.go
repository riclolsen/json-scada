package main

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/gopcua/opcua/id"
	"github.com/gopcua/opcua/ua"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestCommandValueMustBeUnambiguous(t *testing.T) {
	refused := []struct {
		asdu  string
		value any
	}{
		{"boolean", nil}, {"boolean", math.NaN()}, {"boolean", 2.0}, {"boolean", "1"},
		{"double", math.NaN()}, {"double", math.Inf(1)}, {"float", 1e300},
		{"int32", nil}, {"datetime", "x"},
	}
	for _, c := range refused {
		doc := bson.M{}
		if c.value != nil {
			doc["value"] = c.value
		}
		if _, _, reason := commandValue(c.asdu, doc); reason == "" {
			t.Errorf("%s %v was accepted", c.asdu, c.value)
		}
	}
	for _, value := range []any{0.0, 1.0, int32(1), int64(0), true} {
		if _, _, reason := commandValue("Boolean", bson.M{"value": value}); reason != "" {
			t.Errorf("boolean %v refused: %s", value, reason)
		}
	}
	if _, _, reason := commandValue("string", bson.M{"value": 0.0}); reason == "" {
		t.Error("a string command without a string was accepted")
	}
	if _, s, reason := commandValue("string", bson.M{"valueString": ""}); reason != "" || s != "" {
		t.Error("an explicit empty string was refused")
	}
}

func TestOwnershipDoesNotComeBack(t *testing.T) {
	defer redundancy.ForceActive(false)
	redundancy.ForceActive(true)
	term := commandOwner.Term()
	if !stillOwned(term) {
		t.Fatal("a fresh term is owned")
	}
	redundancy.ForceActive(false)
	commandOwner.Revoke()
	redundancy.ForceActive(true)
	if stillOwned(term) {
		t.Error("the command survived a failover and back")
	}
}

func TestMethodArgumentsKeepIntegersAndRejectMalformed(t *testing.T) {
	for _, types := range [][]uint32{{id.UInt64}, nil} {
		args, err := typedMethodArguments(`[9007199254740993]`, types)
		if err != nil {
			t.Fatal(err)
		}
		if got := args[0].Value(); got != uint64(9007199254740993) && got != int64(9007199254740993) {
			t.Errorf("integer changed to %v (%T)", got, got)
		}
	}
	for _, bad := range []string{`[1,]`, `[1] x`, `[null]`, `[[1]]`, `[99999999999999999999]`} {
		if _, err := typedMethodArguments(bad, nil); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}

func TestBadStatusWithoutValueInvalidates(t *testing.T) {
	for dataQueue.Len() > 0 {
		dequeueValue()
	}
	conn := connectionFromDoc(bson.M{"protocolConnectionNumber": 81, "name": "PLC1"})
	handle := conn.NewHandle(&monItem{NodeID: "ns=1;s=Tag"})
	handleNotification(conn, &ua.MonitoredItemNotification{ClientHandle: handle,
		Value: &ua.DataValue{EncodingMask: ua.DataValueStatusCode, Status: ua.StatusBadNoCommunication}},
		map[uint32]bool{})
	ov, ok := dequeueValue()
	if !ok || !ov.InvalidOnly {
		t.Fatalf("no invalidation queued: %+v", ov)
	}

	ov.ServerTimestamp = time.Now()
	m := invalidateModel(ov, bson.M{}, bson.M{"sourceDataUpdate": bson.M{
		"valueAtSource": 42.5, "invalidAtSource": false}})
	_, sdu := sourceDataUpdateOf(m)
	if sdu["valueAtSource"] != 42.5 || sdu["invalidAtSource"] != true || sdu[sequenceField] == nil {
		t.Errorf("unexpected update: %v", sdu)
	}
}

func TestDeliverKeepsOrderAndGuardsReplays(t *testing.T) {
	defer redundancy.ForceActive(false)
	redundancy.ForceActive(true)
	pause := writeRetryPause
	writeRetryPause = time.Millisecond
	defer func() { writeRetryPause = pause }()

	var models []mongo.WriteModel
	for i := range 3 {
		m := updateModel(OPCValue{Address: "a", Value: float64(i), Quality: true})
		stampSequence(m)
		models = append(models, m)
	}
	guarded := func(m mongo.WriteModel) bool {
		u, _ := sourceDataUpdateOf(m)
		_, ok := u.Filter.(bson.M)["sourceDataUpdate."+sequenceField]
		return ok
	}

	calls := 0
	deliver(context.Background(), func(_ context.Context, got []mongo.WriteModel) error {
		calls++
		switch calls {
		case 1:
			if guarded(got[0]) {
				t.Error("a first write is unconditional")
			}
			return mongo.ErrClientDisconnected
		case 2:
			if len(got) != 3 || !guarded(got[2]) {
				t.Error("the batch is made again whole, guarded")
			}
			return mongo.BulkWriteException{WriteErrors: []mongo.BulkWriteError{
				{WriteError: mongo.WriteError{Index: 1, Code: 11000}}}}
		}
		if len(got) != 1 || got[0] != models[2] {
			t.Error("only what follows the refused write remains")
		}
		return nil
	}, models)
	if calls != 3 {
		t.Errorf("calls = %d", calls)
	}

	calls = 0
	deliver(context.Background(), func(context.Context, []mongo.WriteModel) error {
		calls++
		return errors.New("permanent")
	}, models)
	if calls != maxWriteAttempts {
		t.Errorf("a permanent failure was tried %d times", calls)
	}
}
