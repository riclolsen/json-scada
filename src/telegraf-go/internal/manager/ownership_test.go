package manager

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"telegraf-go/internal/child"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// instances is a database of its own on the server of JS_TG_TEST_MONGO, with
// one instance owned by the node "a".
func instances(t *testing.T) *mongo.Database {
	t.Helper()
	uri := os.Getenv("JS_TG_TEST_MONGO")
	if uri == "" {
		t.Skip("JS_TG_TEST_MONGO is not set")
	}
	cli, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	db := cli.Database(fmt.Sprintf("tg_own_%d", time.Now().UnixNano()))
	t.Cleanup(func() {
		_ = db.Drop(context.Background())
		_ = cli.Disconnect(context.Background())
	})
	_, err = db.Collection("protocolDriverInstances").InsertOne(context.Background(), bson.M{
		"protocolDriver": "TELEGRAF", "protocolDriverInstanceNumber": 1, "enabled": true, "activeNodeName": "a"})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func setField(t *testing.T, db *mongo.Database, field string, value any) {
	t.Helper()
	_, err := db.Collection("protocolDriverInstances").UpdateOne(context.Background(), bson.M{},
		bson.M{"$set": bson.M{field: value}})
	if err != nil {
		t.Fatal(err)
	}
}

// acquired takes the ownership and gives its context.
func acquired(t *testing.T, o *ownership) context.Context {
	t.Helper()
	if err := o.acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
	if o.held() == 0 {
		t.Fatal("nothing held")
	}
	ctx, _ := o.period()
	return ctx
}

func forced(t *testing.T, o *ownership, ctx context.Context) {
	t.Helper()
	if o.held() != 0 || ctx.Err() == nil || !errors.Is(context.Cause(ctx), child.ErrForce) {
		t.Errorf("held %d, cause %v", o.held(), context.Cause(ctx))
	}
}

func TestGenerationGrows(t *testing.T) {
	db := instances(t)
	ctx := context.Background()
	a := newOwnership(db, "a", 1)
	acquired(t, a)
	first := a.held()
	if d := int64(first) - time.Now().UnixMilli(); d < -60000 || d > 60000 {
		t.Errorf("generation %d is not the server time", first)
	}
	_, epoch := a.period()
	if err := a.acquire(ctx); err != nil || a.held() <= first {
		t.Errorf("second %d after %d, %v", a.held(), first, err)
	}
	if _, again := a.period(); again != epoch {
		t.Error("a new generation started a new period")
	}
	// a stored value ahead of the clock, as after a restore
	ahead := float64(time.Now().Add(time.Hour).UnixMilli())
	setField(t, db, "ownershipGeneration", ahead)
	b := newOwnership(db, "a", 1)
	acquired(t, b)
	if b.held() != uint64(ahead)+1 {
		t.Errorf("%d after %f", b.held(), ahead)
	}
	a.release(nil, "")
	b.release(nil, "")

	// only the active node of an enabled instance
	if err := newOwnership(db, "other", 1).acquire(ctx); err == nil {
		t.Error("a standby node took a generation")
	}
	setField(t, db, "enabled", false)
	if err := a.acquire(ctx); err == nil {
		t.Error("a generation of a disabled instance")
	}
}

func TestConfirm(t *testing.T) {
	db := instances(t)
	ctx := context.Background()
	o := newOwnership(db, "a", 1)

	owned := acquired(t, o)
	o.confirm(ctx)
	if o.held() == 0 || owned.Err() != nil {
		t.Fatal("lost while unchanged")
	}
	setField(t, db, "activeNodeName", "b")
	o.confirm(ctx)
	forced(t, o, owned)

	// another node is active no more: no hold off
	setField(t, db, "activeNodeName", "a")
	owned = acquired(t, o)
	setField(t, db, "enabled", false)
	o.confirm(ctx)
	forced(t, o, owned)

	// a second process with the same node name
	setField(t, db, "enabled", true)
	owned = acquired(t, o)
	twin := newOwnership(db, "a", 1)
	acquired(t, twin)
	o.confirm(ctx)
	forced(t, o, owned)
	if err := o.acquire(ctx); err != nil || o.held() != 0 {
		t.Errorf("took it back at once: %v", err)
	}
	twin.confirm(ctx)
	if twin.held() == 0 {
		t.Error("the other process lost it too")
	}
	twin.release(nil, "")
}

func TestExpiry(t *testing.T) {
	db := instances(t)
	o := newOwnership(db, "a", 1)
	owned := acquired(t, o)
	o.mu.Lock()
	o.confirmed = time.Now().Add(-confirmLimit)
	o.mu.Unlock()
	if o.held() != 0 {
		t.Error("held without a confirmation")
	}
	o.expire()
	forced(t, o, owned)
}
