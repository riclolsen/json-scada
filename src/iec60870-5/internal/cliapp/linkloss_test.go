package cliapp

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"iec60870-5/internal/testmongo"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

// A historian read that fails or times out must not leave the points valid.
func TestInvalidatePointsWhenHistorianReadFails(t *testing.T) {
	_, db := testmongo.DB(t, "json_scada_clilinkloss_test")
	rt := db.Collection(jsmongo.RealtimeDataCollectionName)
	if _, err := rt.InsertOne(context.Background(), bson.M{
		"tag": "CB", "type": "digital", "value": 1.0, "invalid": false, "protocolSourceConnectionNumber": 7,
	}); err != nil {
		t.Fatal(err)
	}
	invalidatePoints(db, 7, time.Nanosecond)
	n, err := rt.CountDocuments(context.Background(), bson.M{"invalid": true, "notTopicalAtSource": true})
	if err != nil || n != 1 {
		t.Fatalf("invalidated %d points (%v), want 1", n, err)
	}
}

func TestLinkLossRecords(t *testing.T) {
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	docs := []bson.M{
		{"tag": "CB", "type": "digital", "value": 1.0, "valueString": "Intermediate [IV][TR]", "historianPeriod": 0.0},
		{"tag": "MW", "type": "analog", "value": 12.5, "valueString": "12.5", "historianPeriod": int32(0)},
		{"tag": "TXT", "type": "string", "value": 0.0, "valueString": "abc"},
		{"tag": "OUT", "type": "digital", "value": 0.0, "historianPeriod": -1.0},
		{"tag": "J", "type": "json", "value": 0.0},
		{"type": "digital"},
	}
	got := linkLossRecords(docs, now)
	if len(got) != 3 {
		t.Fatalf("want 3 records, got %d: %v", len(got), got)
	}
	cb := got[0].(bson.M)
	if cb["tag"] != "CB" || cb["value"] != 1.0 || cb["valueString"] != "Intermediate [IV][TR]" || cb["invalid"] != true || cb["cot"] != "linkLost" || cb["timeTag"] != now {
		t.Errorf("digital record wrong: %v", cb)
	}
	if _, has := got[1].(bson.M)["valueString"]; has || got[1].(bson.M)["value"] != 12.5 {
		t.Errorf("analog record wrong: %v", got[1])
	}
	if got[2].(bson.M)["value"] != "abc" {
		t.Errorf("string record wrong: %v", got[2])
	}
}
