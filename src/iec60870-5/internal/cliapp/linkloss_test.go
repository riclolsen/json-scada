package cliapp

import (
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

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
