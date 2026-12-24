package jsmongo

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func raw(t *testing.T, v any) bson.Raw {
	t.Helper()
	b, err := bson.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The first of two fast writes keeps its own value.
func TestChangeEventDoc(t *testing.T) {
	now := bson.M{"_id": 1.0, "tag": "A", "value": 0.0, "invalid": false, "timeTagAtSource": "t2", "protocolDestinations": bson.A{bson.M{"x": 1}}}
	var ev ChangeEvent
	ev.OperationType = "update"
	ev.FullDocument = raw(t, now)
	ev.UpdateDescription.UpdatedFields = raw(t, bson.M{"value": 1.0, "timeTagAtSource": "t1", "protocolDestinations.0.x": 2})
	d := ev.Doc()
	if d["value"] != 1.0 || d["timeTagAtSource"] != "t1" {
		t.Fatalf("written values not kept: %v", d)
	}
	if d["invalid"] != false || d["tag"] != "A" {
		t.Fatalf("fields not written lost: %v", d)
	}
	if _, ok := d["protocolDestinations.0.x"]; ok {
		t.Fatal("dotted path copied as a field")
	}
	ev.OperationType = "replace"
	if ev.Doc()["value"] != 0.0 {
		t.Fatal("replace must be the full document")
	}
	ev.FullDocument = nil
	if ev.Doc() != nil || ev.DocRaw() != nil {
		t.Fatal("deleted point must give nil")
	}
}
