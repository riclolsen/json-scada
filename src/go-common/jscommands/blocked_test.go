package jscommands

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestBlockedByOperator(t *testing.T) {
	cases := []struct {
		blocked    bool
		annotation string
		want       bool
	}{
		{false, "", false},
		{true, "", true},
		{false, "maintenance", true},
		{false, "   ", false},
		{true, "work on bay 2", true},
	}
	for _, c := range cases {
		if got := BlockedByOperator(c.blocked, c.annotation); got != c.want {
			t.Errorf("BlockedByOperator(%v, %q) = %v, want %v", c.blocked, c.annotation, got, c.want)
		}
	}
}

// Needs a disposable MongoDB named by JS_TEST_MONGO_URI.
func TestBlockedReason(t *testing.T) {
	uri := os.Getenv("JS_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("JS_TEST_MONGO_URI not set")
	}
	cli, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	db := cli.Database(fmt.Sprintf("jscommands_test_%d", time.Now().UnixNano()))
	defer func() { _ = db.Drop(ctx); _ = cli.Disconnect(ctx) }()
	rt := db.Collection("realtimeData")
	point := func(id float64, blocked, annotation any, sup float64) bson.M {
		return bson.M{"_id": id, "commandBlocked": blocked, "annotation": annotation, "supervisedOfCommand": sup}
	}
	if _, err := rt.InsertMany(ctx, []any{
		point(1, false, "", 0), point(2, true, "", 0), point(3, false, "tagged out", 0), point(4, nil, nil, 0),
		point(11, false, "", 1), point(12, false, "", 2), point(13, false, "", 3), point(14, false, "", 4),
		point(15, false, "", 99), point(16, true, "", 1), point(17, false, "local work", 1),
	}); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[float64]string{
		11: "", 12: ReasonBlockedSupervised, 13: ReasonBlockedSupervised, 14: "",
		15: "", // no such supervised point
		16: ReasonBlocked, 17: ReasonBlocked, 1: "",
	} {
		if got := BlockedReasonOfPoint(ctx, rt, id); got != want {
			t.Errorf("point %v: %q, want %q", id, got, want)
		}
	}
	if got := BlockedReasonOfPoint(ctx, rt, 1000.0); got == "" {
		t.Error("a command point that no longer exists was allowed")
	}
	// a database that does not answer refuses (fail safe)
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if got := BlockedReasonOfPoint(gone, rt, 11.0); got != ReasonBlockUnreadable {
		t.Errorf("unreadable: %q", got)
	}
}
