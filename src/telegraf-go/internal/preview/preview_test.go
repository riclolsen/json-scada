package preview

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"telegraf-go/internal/config"
	"telegraf-go/internal/mapping"
	"telegraf-go/internal/store"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// A preview reads only, and tells what each field would meet.
func TestBuild(t *testing.T) {
	uri := os.Getenv("JS_TG_TEST_MONGO")
	if uri == "" {
		t.Skip("JS_TG_TEST_MONGO is not set")
	}
	ctx := context.Background()
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	db := client.Database(fmt.Sprintf("tg_preview_%d", time.Now().UnixNano()))
	defer func() { _ = db.Drop(ctx); _ = client.Disconnect(ctx) }()
	coll := db.Collection("realtimeData")
	_, err = coll.InsertMany(ctx, []any{
		bson.M{"_id": 1.0, "tag": "bound", "type": "analog", "origin": "supervised", "protocolSourceConnectionNumber": 7.0,
			"protocolSourceCommonAddress": "", "protocolSourceObjectAddress": "m/a"},
		bson.M{"_id": 2.0, "tag": "gone", "type": "analog", "origin": "supervised", "protocolSourceConnectionNumber": 7.0,
			"protocolSourceCommonAddress": "", "protocolSourceObjectAddress": "m/old"},
		bson.M{"_id": 3.0, "tag": "N~m~b", "type": "analog", "origin": "supervised"},
	})
	if err != nil {
		t.Fatal(err)
	}
	all := func() string {
		cur, err := coll.Find(ctx, bson.M{}, options.Find().SetSort(bson.M{"_id": 1}))
		if err != nil {
			t.Fatal(err)
		}
		var docs []bson.M
		if err := cur.All(ctx, &docs); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(docs)
		return string(b)
	}
	before := all()

	o, err := config.ParseOptions(`{"version":1,"mode":"external","mapping":{"namespace":"N","rules":[{"measurement":"m","identityTags":[],"fields":{"a":{},"b":{},"c":{}}}]},"limits":{}}`)
	if err != nil {
		t.Fatal(err)
	}
	c := config.Connection{Number: 7, Name: "draft", Options: o, AutoCreateTags: true}
	now := time.Now()
	res, err := Build(ctx, store.New(db, c), c, []mapping.Metric{{Name: "m", Tags: map[string]string{}, Timestamp: now.UnixMilli(),
		Fields: map[string]any{"a": json.Number("1"), "b": json.Number("2"), "c": "text", "d": true}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range res.Rows {
		got[r.Field] = r.Outcome + " " + r.Tag
	}
	want := map[string]string{"a": "existing bound", "b": "conflict N~m~b", "c": "new N~m~c", "d": "ignored "}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, want %q", k, got[k], v)
		}
	}
	if res.Rows[0].Outcome != store.Conflict || res.UnseenCount != 1 || res.Unseen[0] != "m/old" {
		t.Errorf("%+v", res)
	}
	if after := all(); after != before {
		t.Errorf("the preview changed the points:\n%s", after)
	}
}

func TestTrim(t *testing.T) {
	r := Result{}
	for range 200 {
		r.Rows = append(r.Rows, Row{Value: string(make([]byte, 2000))})
	}
	r.trim()
	b, _ := json.Marshal(r)
	if !r.Truncated || len(r.Rows) > MaxRows || len(b) > MaxBytes {
		t.Errorf("%d rows, %d bytes", len(r.Rows), len(b))
	}
}
