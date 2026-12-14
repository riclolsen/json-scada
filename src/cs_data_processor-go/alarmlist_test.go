package main

// Mirrors ../cs_data_processor/alarmlist.test.js; the expected values must
// stay identical in both.

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestDigitalAlarmActive(t *testing.T) {
	cases := []struct {
		st   float64
		stOk bool
		v    float64
		want bool
	}{
		{0, true, 0, true},
		{0, true, 1, false},
		{1, true, 1, true},
		{1, true, 0, false},
		{2, true, 1, false},
		{-1, true, 0, false},
		{0, false, 1, false},
	}
	for _, c := range cases {
		if got := digitalAlarmActive(c.st, c.stOk, c.v); got != c.want {
			t.Errorf("digitalAlarmActive(%v, %v, %v) = %v", c.st, c.stOk, c.v, got)
		}
	}
}

func TestDigitalAlarmText(t *testing.T) {
	fd := limitsDoc(t, bson.D{{Key: "eventTextTrue", Value: "TRIP"}, {Key: "eventTextFalse", Value: ""}})
	if got := digitalAlarmText(fd, 1, "ON"); got != "TRIP" {
		t.Errorf("true text = %q", got)
	}
	if got := digitalAlarmText(fd, 0, "OFF"); got != "OFF" {
		t.Errorf("false text = %q", got)
	}
	if got := digitalAlarmText(limitsDoc(t, bson.D{}), 0, "OFF [IV]"); got != "OFF [IV]" {
		t.Errorf("no text = %q", got)
	}
}

var alarmT0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func alarmFd(t *testing.T, typ string) rawDoc {
	return limitsDoc(t, bson.D{
		{Key: "_id", Value: 202.0},
		{Key: "tag", Value: "KAW2~TR1~MW"},
		{Key: "type", Value: typ},
		{Key: "group1", Value: "KAW2"},
		{Key: "group2", Value: "TR1"},
		{Key: "description", Value: "KAW2~TR1~MW"},
		{Key: "priority", Value: 2.0},
	})
}

func TestAlarmDocumentAnalog(t *testing.T) {
	d := alarmDocument(alarmFd(t, "analog"), alarmFields{
		value: 61, valueString: "61 MW", alarmText: "61 MW ⤉ 🚩 HIHI",
		alarmRange: 2, active: true, timeTag: alarmT0,
	})
	keys := []string{
		"tag", "pointKey", "group1", "group2", "description", "type", "priority",
		"value", "valueString", "alarmText", "timeTag", "timeTagAtSource",
		"timeTagAtSourceOk", "active", "ack", "timeTagAck", "ackUser",
		"timeTagNormal", "alarmRange",
	}
	if len(d) != len(keys) {
		t.Fatalf("fields = %d, want %d", len(d), len(keys))
	}
	for i, k := range keys {
		if d[i].Key != k {
			t.Errorf("field %d = %s, want %s", i, d[i].Key, k)
		}
	}
	if v, _ := setField(d, "value"); v != 61.0 {
		t.Errorf("value = %v", v)
	}
	if v, _ := setField(d, "alarmRange"); v != 2.0 {
		t.Errorf("alarmRange = %v", v)
	}
	if v, _ := setField(d, "ack"); v != int32(0) {
		t.Errorf("ack = %v", v)
	}
	if v, _ := setField(d, "timeTagNormal"); v != nil {
		t.Errorf("timeTagNormal = %v", v)
	}
	if v, _ := setField(d, "timeTagAtSource"); v != nil {
		t.Errorf("timeTagAtSource = %v", v)
	}
}

func TestAlarmDocumentDigitalInactive(t *testing.T) {
	d := alarmDocument(alarmFd(t, "digital"), alarmFields{
		value: 1, valueString: "ON", alarmText: "ON", active: false, timeTag: alarmT0,
	})
	if _, ok := setField(d, "alarmRange"); ok {
		t.Error("alarmRange on a digital alarm")
	}
	if v, _ := setField(d, "timeTagNormal"); v != alarmT0 {
		t.Errorf("timeTagNormal = %v", v)
	}
}

func TestAlarmOpModels(t *testing.T) {
	key := doubleRawValue(5)
	if m := (alarmOp{pointKey: key, now: alarmT0}).models(); len(m) != 0 {
		t.Errorf("no change: %d models", len(m))
	}
	doc := bson.D{{Key: "tag", Value: "x"}}
	m := (alarmOp{pointKey: key, deactivate: true, doc: doc, now: alarmT0}).models()
	if len(m) != 2 {
		t.Fatalf("models = %d, want 2", len(m))
	}
	if _, ok := m[0].(*mongo.UpdateManyModel); !ok {
		t.Errorf("first model %T, want an update", m[0])
	}
	insert := m[1].(*mongo.UpdateOneModel)
	id, _ := setField(insert.Filter.(bson.D), "_id")
	if insert.Upsert == nil || !*insert.Upsert || id.(bson.ObjectID).IsZero() ||
		!reflect.DeepEqual(insert.Update, bson.D{{Key: "$setOnInsert", Value: doc}}) {
		t.Fatalf("expected an insert-only upsert: %+v", insert)
	}
	exclude, _ := setField(m[0].(*mongo.UpdateManyModel).Filter.(bson.D), "_id")
	if !reflect.DeepEqual(exclude, bson.D{{Key: "$ne", Value: id}}) {
		t.Fatalf("own alarm not protected: %v", exclude)
	}
	m = (alarmOp{pointKey: key, doc: doc, now: alarmT0}).models()
	if _, ok := m[0].(*mongo.UpdateOneModel); !ok || len(m) != 1 {
		t.Errorf("insert only: %v", m)
	}
	m = (alarmOp{pointKey: key, deactivate: true, now: alarmT0}).models()
	if len(m) != 1 || len(m[0].(*mongo.UpdateManyModel).Filter.(bson.D)) != 2 {
		t.Errorf("deactivation only: %v", m)
	}
}

func TestAlarmBackpressure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		p := NewProcessor(Config{WriteQueueSize: 1, ChangeQueueSize: 1})
		p.alarmDone = ctx.Done()
		first := alarmOp{pointKey: doubleRawValue(1), deactivate: true, now: alarmT0}
		second := first
		second.now = alarmT0.Add(time.Second)
		p.emitAlarm(first)
		go p.emitAlarm(second)
		synctest.Wait()
		if !(<-p.alarmCh).now.Equal(first.now) {
			t.Fatal("first alarm displaced")
		}
		synctest.Wait()
		if len(p.alarmCh) != 1 || !(<-p.alarmCh).now.Equal(second.now) {
			t.Fatal("second alarm dropped")
		}
		p.emitAlarm(first)
		go p.emitAlarm(second)
		p.SubmitWait(ctx, changeEvent{recvAt: first.now})
		result := make(chan bool, 1)
		go func() { result <- p.SubmitWait(ctx, changeEvent{recvAt: second.now}) }()
		synctest.Wait()
		if len(result) != 0 {
			t.Fatal("reader did not wait")
		}
		cancel()
		if <-result || !(<-p.changeCh).recvAt.Equal(first.now) {
			t.Fatal("cancelled handoff displaced the queued change")
		}
	})
}

func TestAlarmWriterRetry(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p := NewProcessor(Config{WriteQueueSize: 3})
	for _, key := range []float64{1, 2, 1} {
		p.emitAlarm(alarmOp{pointKey: doubleRawValue(key), deactivate: true,
			doc: bson.D{{Key: "pointKey", Value: key}}, now: alarmT0})
	}
	var calls [][]mongo.WriteModel
	p.writeAlarms(ctx, func(batch []mongo.WriteModel) error {
		calls = append(calls, batch)
		switch len(calls) {
		case 1:
			return errors.New("lost reply")
		case 3:
			cancel()
		}
		return nil
	})
	if len(calls[0]) != 4 || !reflect.DeepEqual(calls[0], calls[1]) || len(calls[2]) != 2 {
		t.Fatalf("expected retry of same batch before next occurrence: %v", calls)
	}
	if reflect.DeepEqual(calls[0][1], calls[2][1]) {
		t.Fatal("new occurrence reused the old identity")
	}
}
