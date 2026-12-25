package main

import (
	"context"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// A batch ends before a point repeats, so that each change gets its report.
func TestBatchEndsBeforeAPointRepeats(t *testing.T) {
	a, b := &MappedPoint{}, &MappedPoint{}
	updateQueue.mu.Lock()
	updateQueue.items = nil
	updateQueue.mu.Unlock()
	for _, u := range []PointUpdate{{Point: b}, {Point: a, Value: 0}, {Point: a, Value: 1}} {
		enqueueUpdate(u)
	}
	var got []int
	first := PointUpdate{Point: a, Value: 1}
	for ok := true; ok; first, ok = dequeueUpdate() {
		got = append(got, len(takeBatch(first)))
	}
	// (a, b) then (a) then (a)
	if len(got) != 3 || got[0] != 2 || got[1] != 1 || got[2] != 1 {
		t.Fatalf("batch sizes %v, want [2 1 1]", got)
	}
}

// Trying again an insertion that was committed queues no second command.
func TestInsertCommandRetry(t *testing.T) {
	uri := os.Getenv("JS_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("JS_TEST_MONGO_URI not set")
	}
	cli, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	defer cli.Disconnect(ctx)
	db := cli.Database("json_scada_61850srv_test")
	defer db.Drop(ctx)
	coll := db.Collection("commandsQueue")
	doc := bson.M{"value": 1.0}
	for range 2 {
		if err := insertCommand(ctx, coll, doc); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := coll.CountDocuments(ctx, bson.M{}); err != nil || n != 1 {
		t.Fatalf("%d commands (%v), want 1", n, err)
	}
}
