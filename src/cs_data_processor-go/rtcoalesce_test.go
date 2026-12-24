package main

import (
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func rtU(id float64, set bson.D, add bson.D) *rtUpdate {
	return &rtUpdate{id: doubleRawValue(id), set: set, addToSet: add}
}

func setVal(u *rtUpdate, key string) any {
	for _, e := range u.set {
		if e.Key == key {
			return e.Value
		}
	}
	return nil
}

// A newer update overwrites the fields it sets, keeps the older ones it
// does not set, accumulates $addToSet and carries the newest source time.
func TestRtPendingCoalesces(t *testing.T) {
	pd := newRtPending()
	t1 := time.Unix(100, 0)
	t2 := time.Unix(200, 0)
	a := rtU(1, bson.D{{Key: "value", Value: 1.0}, {Key: "timeTagAlarm", Value: "A"}}, bson.D{{Key: "beepGroup1List", Value: "G1"}})
	a.sourceTime, a.hasSource = t1, true
	b := rtU(1, bson.D{{Key: "value", Value: 2.0}, {Key: "updatesCnt", Value: 7.0}}, bson.D{{Key: "beepGroup1List", Value: "G2"}})
	b.sourceTime, b.hasSource = t2, true
	pd.put(a)
	pd.put(rtU(2, bson.D{{Key: "value", Value: 9.0}}, nil))
	pd.put(b)

	if pd.len() != 2 {
		t.Fatalf("pending points = %d, want 2", pd.len())
	}
	batch := pd.take(0)
	if len(batch) != 2 || batch[0].id.Double() != 1 || batch[1].id.Double() != 2 {
		t.Fatal("take must return the points in arrival order")
	}
	u := batch[0]
	if setVal(u, "value") != 2.0 || setVal(u, "updatesCnt") != 7.0 || setVal(u, "timeTagAlarm") != "A" {
		t.Errorf("merged $set = %v", u.set)
	}
	if adds := rtAddModels(u); len(adds) != 2 {
		t.Errorf("$addToSet documents = %v, want both groups", adds)
	}
	if !u.sourceTime.Equal(t2) {
		t.Error("latency must be measured from the newest value")
	}
	if pd.len() != 0 {
		t.Error("take(0) must drain the buffer")
	}
}

// take honours the batch limit and keeps the rest in order.
func TestRtPendingTakeLimit(t *testing.T) {
	pd := newRtPending()
	for i := 1; i <= 5; i++ {
		pd.put(rtU(float64(i), bson.D{{Key: "value", Value: float64(i)}}, nil))
	}
	first := pd.take(2)
	rest := pd.take(0)
	if len(first) != 2 || first[0].id.Double() != 1 || first[1].id.Double() != 2 {
		t.Fatal("first batch")
	}
	if len(rest) != 3 || rest[0].id.Double() != 3 || rest[2].id.Double() != 5 {
		t.Fatal("remaining batch")
	}
}

// A failed batch goes back under the newer pending update of its point.
func TestRtPendingPutBack(t *testing.T) {
	pd := newRtPending()
	pd.put(rtU(1, bson.D{{Key: "value", Value: 1.0}, {Key: "historianLastValue", Value: 1.0}}, nil))
	pd.put(rtU(3, bson.D{{Key: "value", Value: 3.0}}, nil))
	failed := pd.take(0)
	pd.put(rtU(2, bson.D{{Key: "value", Value: 5.0}}, nil)) // new point during the failed write
	pd.put(rtU(1, bson.D{{Key: "value", Value: 2.0}}, nil)) // arrived during the failed write
	pd.putBack(failed)

	batch := pd.take(0)
	if len(batch) != 3 || batch[0].id.Double() != 1 || batch[1].id.Double() != 3 || batch[2].id.Double() != 2 {
		t.Fatal("retried points must go first, then the new ones")
	}
	if setVal(batch[0], "value") != 2.0 {
		t.Error("the newer value must win over the retried one")
	}
	if setVal(batch[0], "historianLastValue") != 1.0 {
		t.Error("fields only the retried update set must be kept")
	}
}

// With coalescing (the default) emitRt routes each point to one writer
// shard and never drops: repeated updates of a point collapse into one.
func TestEmitRtCoalesces(t *testing.T) {
	processActive.Store(true)
	p := NewProcessor(Config{Workers: 1, ChangeQueueSize: 64, WriteQueueSize: 4,
		Instance: 1, RtWriters: 3, RtCoalesce: true})
	if p.rtPend == nil {
		t.Fatal("coalescing buffers not created")
	}
	// many more updates than WriteQueueSize: a FIFO writer would drop
	for i := 0; i < 100; i++ {
		for id := 1; id <= 10; id++ {
			p.emitRt(rtU(float64(id), bson.D{{Key: "value", Value: float64(i)}}, nil))
		}
	}
	if n := p.rtQueued(); n != 10 {
		t.Fatalf("pending updates = %d, want one per point (10)", n)
	}
	got := map[float64]float64{}
	for _, pd := range p.rtPend {
		for _, u := range pd.take(0) {
			if _, dup := got[u.id.Double()]; dup {
				t.Fatalf("point %v pending in two shards", u.id.Double())
			}
			got[u.id.Double()] = setVal(u, "value").(float64)
		}
	}
	for id := 1; id <= 10; id++ {
		if got[float64(id)] != 99 {
			t.Errorf("point %d pending value %v, want the latest (99)", id, got[float64(id)])
		}
	}
}

// State changes of a point are written one by one, in order; updates that
// keep the state merge into the last one.
func TestRtPendingKeepsStates(t *testing.T) {
	pd := newRtPending()
	state := func(v float64) *rtUpdate {
		u := rtU(1, bson.D{{Key: "value", Value: v}}, nil)
		u.separate = true
		return u
	}
	pd.put(state(0))
	pd.put(state(1))
	pd.put(rtU(1, bson.D{{Key: "updatesCnt", Value: 3.0}}, nil)) // same state
	pd.put(state(0))
	pd.put(rtU(2, bson.D{{Key: "value", Value: 9.0}}, nil))

	first := pd.take(0)
	if len(first) != 2 || setVal(first[0], "value") != 0.0 {
		t.Fatalf("first batch: one update per point, got %d", len(first))
	}
	// the write failed: the batch goes back ahead of the newer states
	pd.putBack(first)
	var got []any
	for b := pd.take(0); len(b) > 0; b = pd.take(0) {
		for _, u := range b {
			if u.id.Double() == 1 {
				got = append(got, setVal(u, "value"))
				if setVal(u, "value") == 1.0 && setVal(u, "updatesCnt") != 3.0 {
					t.Error("an update keeping the state must merge into it")
				}
			}
		}
	}
	if len(got) != 3 || got[0] != 0.0 || got[1] != 1.0 || got[2] != 0.0 {
		t.Errorf("states written = %v, want [0 1 0]", got)
	}
	for i := 0; i < 2*rtMaxStates; i++ {
		pd.put(state(float64(i)))
	}
	if n := len(pd.m[idKey(doubleRawValue(1))]); n != rtMaxStates {
		t.Errorf("pending states = %d, want the bound %d", n, rtMaxStates)
	}
}

// Points are keyed by type and value: ObjectIds by their value, and a
// number does not collide with the same digits as a string.
func TestRtPendingPointKeys(t *testing.T) {
	oid := bson.NewObjectID()
	oidRaw := func() bson.RawValue {
		_, b, _ := bson.MarshalValue(oid)
		return bson.RawValue{Type: bson.TypeObjectID, Value: b}
	}
	strRaw := func(s string) bson.RawValue {
		_, b, _ := bson.MarshalValue(s)
		return bson.RawValue{Type: bson.TypeString, Value: b}
	}
	if idKey(doubleRawValue(1)) == idKey(strRaw("1")) {
		t.Error("number and string ids collide")
	}
	pd := newRtPending()
	pd.put(&rtUpdate{id: oidRaw(), set: bson.D{{Key: "value", Value: 1.0}}})
	pd.put(&rtUpdate{id: oidRaw(), set: bson.D{{Key: "value", Value: 2.0}}})
	b := pd.take(0)
	if len(b) != 1 || setVal(b[0], "value") != 2.0 {
		t.Errorf("ObjectId point not coalesced: %d pending", len(b))
	}
}
