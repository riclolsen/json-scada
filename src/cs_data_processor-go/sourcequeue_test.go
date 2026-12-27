package main

import (
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func mustRaw(t *testing.T, d bson.D) bson.Raw {
	t.Helper()
	b, err := bson.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The overlay replaces the fields of the pending $set only while the stored
// document is older than it, keeping the field order and adding new fields.
func TestPointOverlayApply(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	doc := mustRaw(t, bson.D{
		{Key: "_id", Value: 10.0},
		{Key: "tag", Value: "A"},
		{Key: "value", Value: 1.0},
		{Key: "alarmed", Value: false},
		{Key: "timeTag", Value: t0},
	})
	id := rawDoc{raw: doc}.idValue()

	var o pointOverlay
	if got := o.apply(doc); !bytesEqual(got, doc) {
		t.Fatal("no entry: document must be returned unchanged")
	}

	t1 := t0.Add(time.Second)
	o.record(id, t1, bson.D{
		{Key: "value", Value: 2.0},
		{Key: "alarmed", Value: true},
		{Key: "timeTag", Value: t1},
		{Key: "updatesCnt", Value: 5.0},
	})
	got := rawDoc{raw: o.apply(doc)}
	if v, _ := got.num("value"); v != 2 {
		t.Errorf("value = %v, want 2", v)
	}
	if !got.truthy("alarmed") {
		t.Error("alarmed not overlaid")
	}
	if v, _ := got.num("updatesCnt"); v != 5 {
		t.Errorf("updatesCnt = %v, want 5 (added field)", v)
	}
	if got.str("tag") != "A" {
		t.Error("untouched field lost")
	}
	elems, _ := got.raw.Elements()
	if elems[0].Key() != "_id" || elems[2].Key() != "value" {
		t.Error("field order not kept")
	}

	// the stored document already has our write (same timeTag): no overlay
	current := mustRaw(t, bson.D{
		{Key: "_id", Value: 10.0},
		{Key: "value", Value: 3.0},
		{Key: "alarmed", Value: false}, // e.g. acknowledged meanwhile
		{Key: "timeTag", Value: t1},
	})
	if v, _ := (rawDoc{raw: o.apply(current)}).num("value"); v != 3 {
		t.Errorf("up to date document overlaid: value = %v, want 3", v)
	}

	// a later update keeps the fields only an earlier pending one set
	t2 := t1.Add(time.Second)
	o.record(id, t2, bson.D{{Key: "value", Value: 4.0}, {Key: "timeTag", Value: t2}})
	got = rawDoc{raw: o.apply(current)}
	if v, _ := got.num("value"); v != 4 {
		t.Errorf("value = %v, want 4", v)
	}
	if v, _ := got.num("updatesCnt"); v != 5 {
		t.Errorf("updatesCnt = %v, want 5 (kept from the earlier update)", v)
	}
}

func bytesEqual(a, b []byte) bool { return string(a) == string(b) }

// A queued value becomes the update event handleChange expects.
func TestQueuedEventRaw(t *testing.T) {
	p := NewProcessor(Config{WriteQueueSize: 8, ChangeQueueSize: 8, Workers: 1})
	fd := mustRaw(t, bson.D{{Key: "_id", Value: 7.0}, {Key: "type", Value: "analog"}})
	sdu := mustRaw(t, bson.D{{Key: "valueAtSource", Value: 4.5}})
	root := rawDoc{raw: p.queuedEventRaw(changeEvent{queued: true, fd: fd, sdu: sdu})}
	if root.str("operationType") != "update" {
		t.Error("operationType")
	}
	if v, _ := root.doc("fullDocument").num("_id"); v != 7 {
		t.Error("fullDocument")
	}
	if v, _ := root.doc("updateDescription").doc("updatedFields").doc("sourceDataUpdate").num("valueAtSource"); v != 4.5 {
		t.Error("sourceDataUpdate")
	}
}

// The batch lookup mode takes the point key from documentKey and the source
// update from updatedFields; other events are skipped.
func TestLookupItemFrom(t *testing.T) {
	ev := mustRaw(t, bson.D{
		{Key: "_id", Value: bson.D{{Key: "_data", Value: "x"}}},
		{Key: "operationType", Value: "update"},
		{Key: "documentKey", Value: bson.D{{Key: "_id", Value: 42.0}}},
		{Key: "updateDescription", Value: bson.D{{Key: "updatedFields", Value: bson.D{
			{Key: "sourceDataUpdate", Value: bson.D{{Key: "valueAtSource", Value: 7.0}}},
		}}}},
	})
	it, ok := lookupItemFrom(ev, time.Now(), hrNow())
	if !ok || it.id.Double() != 42 {
		t.Fatalf("item = %+v %v", it, ok)
	}
	if v := it.sdu.Lookup("valueAtSource").Double(); v != 7 {
		t.Errorf("valueAtSource = %v, want 7", v)
	}
	noSdu := mustRaw(t, bson.D{
		{Key: "operationType", Value: "update"},
		{Key: "documentKey", Value: bson.D{{Key: "_id", Value: 42.0}}},
		{Key: "updateDescription", Value: bson.D{{Key: "updatedFields", Value: bson.D{{Key: "value", Value: 1.0}}}}},
	})
	if _, ok := lookupItemFrom(noSdu, time.Now(), hrNow()); ok {
		t.Error("event without sourceDataUpdate accepted")
	}
}

// Two updates of a point in the same millisecond: the stored document has
// the first one, so updatesCnt (not the equal time tags) decides that the
// second is still pending.
func TestPointOverlaySameMillisecond(t *testing.T) {
	tt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	stored := mustRaw(t, bson.D{
		{Key: "_id", Value: 10.0},
		{Key: "value", Value: 1.0},
		{Key: "updatesCnt", Value: 5.0},
		{Key: "timeTag", Value: tt},
	})
	id := rawDoc{raw: stored}.idValue()
	var o pointOverlay
	o.record(id, tt, bson.D{{Key: "value", Value: 2.0}, {Key: "updatesCnt", Value: 6.0}, {Key: "timeTag", Value: tt}})
	if v, _ := (rawDoc{raw: o.apply(stored)}).num("value"); v != 2 {
		t.Errorf("value = %v, want the pending 2", v)
	}
	written := mustRaw(t, bson.D{
		{Key: "_id", Value: 10.0},
		{Key: "value", Value: 3.0},
		{Key: "updatesCnt", Value: 6.0},
		{Key: "timeTag", Value: tt},
	})
	if v, _ := (rawDoc{raw: o.apply(written)}).num("value"); v != 3 {
		t.Errorf("value = %v, want the stored 3 (update already written)", v)
	}
}

// Entries without a point key or a source update document are skipped (same
// cases as "queue entry validation" in ../cs_data_processor/sourcequeue.test.js).
func TestQueueItemFromValidation(t *testing.T) {
	cases := []struct {
		doc  bson.D
		want bool
	}{
		{bson.D{{Key: "pointKey", Value: 1.0}, {Key: "sourceDataUpdate", Value: bson.D{{Key: "valueAtSource", Value: 1.0}}}}, true},
		{bson.D{{Key: "sourceDataUpdate", Value: bson.D{{Key: "valueAtSource", Value: 1.0}}}}, false},
		{bson.D{{Key: "pointKey", Value: 1.0}}, false},
		{bson.D{{Key: "pointKey", Value: 1.0}, {Key: "sourceDataUpdate", Value: 5.0}}, false},
		{bson.D{{Key: "pointKey", Value: 1.0}, {Key: "sourceDataUpdate", Value: bson.A{}}}, false},
	}
	for i, c := range cases {
		raw, err := bson.Marshal(c.doc)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := queueItemFrom(raw, time.Now(), hrNow()); ok != c.want {
			t.Errorf("case %d: got %v, want %v", i, ok, c.want)
		}
	}
}

// Nothing written to a dropped collection is laid over the restored one.
func TestClearedOverlay(t *testing.T) {
	var o pointOverlay
	restored, err := bson.Marshal(bson.D{{Key: "_id", Value: 1.0},
		{Key: "value", Value: 0.0}, {Key: "updatesCnt", Value: 0.0}})
	if err != nil {
		t.Fatal(err)
	}
	value := func() float64 {
		return bson.Raw(o.apply(restored)).Lookup("value").Double()
	}
	o.record(bson.Raw(restored).Lookup("_id"), time.Now(),
		bson.D{{Key: "value", Value: 50.0}, {Key: "updatesCnt", Value: 3.0}})
	if v := value(); v != 50 {
		t.Fatalf("overlaid value = %v, want 50", v)
	}
	o.clear()
	if v := value(); v != 0 {
		t.Errorf("value after clear = %v, want 0", v)
	}
}
