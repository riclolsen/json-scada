/*
 * IEC 60870-5-101/103/104 protocol drivers for {json:scada} - source data
 * queue tests (EXPERIMENTAL queue mode), against a throwaway MongoDB (skips
 * without one).
 */

package cliapp

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"iec60870-5/internal/conv"
	"iec60870-5/internal/model"
	"iec60870-5/internal/testmongo"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

// queuedValues reads the valueAtSource of point 1 from the queue in
// acquisition order (time tag, then _id) and counts the queue documents.
func queuedValues(t *testing.T, ctx context.Context, q *mongo.Collection) (vals []float64, docs int) {
	t.Helper()
	cur, err := q.Find(ctx, bson.M{"pointKey": 1.0},
		options.Find().SetSort(bson.D{{Key: "timeTag", Value: 1}, {Key: "_id", Value: 1}}))
	if err != nil {
		t.Fatal(err)
	}
	var all []struct {
		SDU struct {
			ValueAtSource float64 `bson:"valueAtSource"`
		} `bson:"sourceDataUpdate"`
	}
	if err := cur.All(ctx, &all); err != nil {
		t.Fatal(err)
	}
	for _, d := range all {
		vals = append(vals, d.SDU.ValueAtSource)
	}
	return vals, len(all)
}

func TestSourceQueueWriter(t *testing.T) {
	jslog.SetLevel(0)
	uri, db := testmongo.DB(t, "json_scada_cliqueue_test")
	rt := db.Collection(jsmongo.RealtimeDataCollectionName)
	ctx := context.Background()
	_ = db.Collection(SourceDataQueueCollectionName).Drop(ctx)
	_, _ = rt.DeleteMany(ctx, bson.M{})

	seed := func(id float64, ioa int) {
		t.Helper()
		if _, err := rt.InsertOne(ctx, bson.M{
			"_id": id, "tag": "T" + jsmongo.FormatID(id), "type": "analog", "origin": "supervised",
			"protocolSourceConnectionNumber": float64(testConn),
			"protocolSourceCommonAddress":    float64(testCA),
			"protocolSourceObjectAddress":    float64(ioa),
		}); err != nil {
			t.Fatalf("seed: %s", err)
		}
	}
	seed(1, testIOA) // known when the writer loads the address map

	e := New(jsconfig.Config{MongoConnectionString: uri, MongoDatabaseName: db.Name()},
		"IEC60870-5-104", 1, func() bool { return true })
	e.Conns = []*Conn{{Cfg: model.ConnCfg{Name: "T", ProtocolConnectionNumber: testConn}}}
	e.EnableSourceQueue()
	go e.RunMongoWriter()

	// mapped point: every value goes to the queue, in acquisition order
	const n = 50
	for i := 0; i < n; i++ {
		e.EnqueueValues([]conv.IecValue{testValue(float64(i))})
	}
	q := db.Collection(SourceDataQueueCollectionName)
	deadline := time.Now().Add(30 * time.Second)
	var got []float64
	var docs int
	for {
		got, docs = queuedValues(t, ctx, q)
		if len(got) >= n {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("queued values: %d, want %d", len(got), n)
		}
		time.Sleep(20 * time.Millisecond)
	}
	for i, v := range got {
		if v != float64(i) {
			t.Fatalf("queued value %d is %v, want %d (order lost)", i, v, i)
		}
	}
	if docs != n {
		t.Errorf("%d values in %d documents, want one per document", n, docs)
	}

	specs, err := db.ListCollectionSpecifications(ctx, bson.M{"name": SourceDataQueueCollectionName})
	if err != nil || len(specs) != 1 || specs[0].Type != "collection" {
		t.Fatalf("queue collection type: %+v %v, want collection", specs, err)
	}

	// a queued point keeps realtimeData untouched
	var p1 bson.M
	if err := rt.FindOne(ctx, bson.M{"_id": 1.0}).Decode(&p1); err != nil {
		t.Fatal(err)
	}
	if _, ok := p1["sourceDataUpdate"]; ok {
		t.Error("queued point got realtimeData.sourceDataUpdate")
	}

	// a tag created after the map was loaded is not mapped yet: its value
	// takes the realtimeData update path
	seed(2, testIOA+1)
	v := testValue(77)
	v.Address = testIOA + 1
	e.EnqueueValues([]conv.IecValue{v})
	deadline = time.Now().Add(30 * time.Second)
	for {
		var doc struct {
			SDU *struct {
				ValueAtSource float64 `bson:"valueAtSource"`
			} `bson:"sourceDataUpdate"`
		}
		if rt.FindOne(ctx, bson.M{"_id": 2.0}).Decode(&doc) == nil && doc.SDU != nil && doc.SDU.ValueAtSource == 77 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("unmapped value not written to realtimeData")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
