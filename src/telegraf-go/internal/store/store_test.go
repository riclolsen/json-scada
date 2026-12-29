package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"telegraf-go/internal/catalog"
	"telegraf-go/internal/config"
	"telegraf-go/internal/mapping"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// database is a new database on the server of JS_TG_TEST_MONGO, with the
// unique index on tag names. It is dropped at the end.
func database(t *testing.T) *mongo.Database {
	t.Helper()
	uri := os.Getenv("JS_TG_TEST_MONGO")
	if uri == "" {
		t.Skip("JS_TG_TEST_MONGO is not set")
	}
	cli, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	db := cli.Database(fmt.Sprintf("tg_test_%d", time.Now().UnixNano()))
	t.Cleanup(func() {
		_ = db.Drop(context.Background())
		_ = cli.Disconnect(context.Background())
	})
	_, err = db.Collection("realtimeData").Indexes().CreateOne(context.Background(),
		mongo.IndexModel{Keys: bson.M{"tag": 1}, Options: options.Index().SetUnique(true)})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func conn(number int, limits config.Limits) config.Connection {
	if limits.MaxPoints == 0 {
		limits = config.Limits{MaxPoints: 10, MaxNewPointsPerMinute: 10, StaleAfterMs: 60000}
	}
	return config.Connection{Number: number, Name: "C", AutoCreateTags: true, Options: config.Options{
		Mapping: config.Mapping{Namespace: "N"}, Limits: limits,
	}}
}

func sample(address string, value float64, at time.Time) mapping.Sample {
	return mapping.Sample{
		Address: address, Tag: "N~" + address, Type: catalog.Analog,
		Value: value, ValueString: "v", Time: at.Truncate(time.Millisecond).UTC(),
	}
}

func stored(t *testing.T, db *mongo.Database, address string) bson.M {
	t.Helper()
	var d bson.M
	err := db.Collection("realtimeData").FindOne(context.Background(),
		bson.M{"protocolSourceObjectAddress": address, "origin": "supervised"},
		options.FindOne().SetProjection(bson.M{"_id": 1, "sourceDataUpdate": 1, "invalid": 1, "value": 1})).Decode(&d)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func valueOf(t *testing.T, db *mongo.Database, address string) any {
	t.Helper()
	sdu, _ := stored(t, db, address)["sourceDataUpdate"].(bson.D)
	for _, e := range sdu {
		if e.Key == "valueAtSource" {
			return e.Value
		}
	}
	return nil
}

func TestWhichSampleWins(t *testing.T) {
	db := database(t)
	s := New(db, conn(5, config.Limits{}))
	ctx := context.Background()
	now := time.Now()
	write := func(value float64, at time.Time, generation float64) (Counts, error) {
		return s.Write(ctx, []mapping.Sample{sample("a", value, at)}, generation, time.Now())
	}
	check := func(step string, got Counts, err error, want Counts, wantErr error, value float64) {
		t.Helper()
		if !errors.Is(err, wantErr) || got != want {
			t.Errorf("%s: %+v %v", step, got, err)
		}
		if v := valueOf(t, db, "a"); v != value {
			t.Errorf("%s: value %v, want %v", step, v, value)
		}
	}

	n, err := write(1, now, 100)
	check("first", n, err, Counts{Written: 1}, nil, 1)
	n, err = write(1, now, 100)
	check("again", n, err, Counts{Replays: 1}, nil, 1)
	n, err = write(0, now.Add(-time.Second), 100)
	check("older", n, err, Counts{Late: 1}, nil, 1)
	n, err = write(2, now.Add(time.Second), 100)
	check("newer", n, err, Counts{Written: 1}, nil, 2)
	n, err = write(3, now, 200)
	check("new owner, older time", n, err, Counts{Written: 1}, nil, 3)
	n, err = write(4, now.Add(time.Hour), 100)
	check("former owner", n, err, Counts{}, ErrNotOwner, 3)

	if d := stored(t, db, "a"); d["_id"] != 5000000.0 || d["invalid"] != true {
		t.Errorf("point %v", d)
	}
}

func TestQuotasAndCollisions(t *testing.T) {
	db := database(t)
	ctx := context.Background()
	coll := db.Collection("realtimeData")
	_, err := coll.InsertMany(ctx, []any{
		bson.M{"_id": 1.0, "tag": "N~taken", "origin": "supervised", "type": "analog",
			"protocolSourceConnectionNumber": 9, "protocolSourceCommonAddress": "", "protocolSourceObjectAddress": "z"},
		bson.M{"_id": 2.0, "tag": "cmd", "origin": "command", "type": "analog",
			"protocolSourceConnectionNumber": 5, "protocolSourceCommonAddress": "", "protocolSourceObjectAddress": "command"},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := New(db, conn(5, config.Limits{MaxPoints: 2, MaxNewPointsPerMinute: 10, StaleAfterMs: 60000}))
	if err := s.Load(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	n, err := s.Write(ctx, []mapping.Sample{
		sample("taken", 1, now), sample("command", 1, now),
		sample("a", 1, now), sample("b", 1, now), sample("c", 1, now),
	}, 1, now)
	if err != nil || n != (Counts{Written: 2, Refused: 2, OverQuota: 1}) {
		t.Fatalf("%+v %v", n, err)
	}
	// a point of another type does not take the value
	digital := sample("a", 1, now.Add(time.Second))
	digital.Type = catalog.Digital
	if n, err = s.Write(ctx, []mapping.Sample{digital}, 1, now); err != nil || n != (Counts{TypeMismatch: 1}) {
		t.Errorf("type: %+v %v", n, err)
	}
	// a point removed by an operator is found missing, then created again
	if _, err := coll.DeleteOne(ctx, bson.M{"protocolSourceObjectAddress": "a"}); err != nil {
		t.Fatal(err)
	}
	if n, err = s.Write(ctx, []mapping.Sample{sample("a", 2, now.Add(2*time.Second))}, 1, now); err != nil || n.Unbound != 1 {
		t.Errorf("removed: %+v %v", n, err)
	}
	if n, err = s.Write(ctx, []mapping.Sample{sample("a", 3, now.Add(3*time.Second))}, 1, now); err != nil || n.Written != 1 {
		t.Errorf("again: %+v %v", n, err)
	}
}

// Two nodes that create the same point must end with one.
func TestSameTagTwice(t *testing.T) {
	db := database(t)
	ctx := context.Background()
	a, b := New(db, conn(5, config.Limits{})), New(db, conn(5, config.Limits{}))
	now := time.Now()
	v := []mapping.Sample{sample("a", 1, now)}
	// b looked for the point before a created it
	var n Counts
	if _, err := a.Write(ctx, v, 1, now); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := b.create(ctx, v[0], &n); err != nil || !ok {
		t.Fatalf("%v %v %+v", ok, err, n)
	}
	count, err := db.Collection("realtimeData").CountDocuments(ctx, bson.M{})
	if err != nil || count != 1 {
		t.Errorf("%d points, %v", count, err)
	}
}

func TestSuppressedValueArrivesLater(t *testing.T) {
	db := database(t)
	s := New(db, conn(5, config.Limits{}))
	ctx := context.Background()
	now := time.Now()
	write := func(value float64, at time.Time) Counts {
		n, err := s.Write(ctx, []mapping.Sample{sample("a", value, at)}, 1, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	write(1, now)
	s.Suppress(time.Now(), []bson.M{{
		"_id": 5000000.0, "protocolSourceConnectionNumber": 5, "scanMode": "throttled",
		"intervalSeconds": 1.0, "until": time.Now().Add(time.Hour),
	}})
	write(2, now.Add(time.Second))
	if n := write(3, now.Add(2*time.Second)); n.Held != 1 {
		t.Fatalf("%+v", n)
	}
	time.Sleep(1100 * time.Millisecond)
	if err := s.Flush(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if v := valueOf(t, db, "a"); v != 3.0 {
		t.Errorf("value %v", v)
	}
}
