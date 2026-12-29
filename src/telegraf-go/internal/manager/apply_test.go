package manager

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"telegraf-go/internal/config"
	"telegraf-go/internal/gateway"
	"telegraf-go/internal/mapping"
	"telegraf-go/internal/store"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func namespaced(namespace string) bson.M {
	d := managedDoc(5)
	d["protocolDriver"], d["protocolDriverInstanceNumber"], d["autoCreateTags"] = "TELEGRAF", 1, true
	d["options"] = strings.Replace(d["options"].(string), `"N"`, `"`+namespace+`"`, 1)
	return d
}

func manager(db *mongo.Database) *Manager {
	m := &Manager{instance: 1, own: newOwnership(db, "a", 1)}
	m.outside = gateway.New(true, m.ready)
	return m
}

func TestApplyWaitsForUnrequestedEdits(t *testing.T) {
	db := instances(t)
	ctx := context.Background()
	conns := db.Collection("protocolConnections")
	if _, err := conns.InsertOne(ctx, namespaced("OLD")); err != nil {
		t.Fatal(err)
	}
	m := manager(db)
	f := &follower{m: m, db: db}
	first, err := m.read(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.apply(ctx, first, false, false); err != nil {
		t.Fatal(err)
	}
	namespace := func() string { return m.running.Load().conns[5].cfg.Options.Mapping.Namespace }

	// revision 1 asked for, another edit saved before it was read
	if _, err := conns.ReplaceOne(ctx, bson.M{}, namespaced("NEW")); err != nil {
		t.Fatal(err)
	}
	setField(t, db, "configRequestedRevision", 1.0)
	setField(t, db, "configSavedRevision", 2.0)
	f.changes(ctx)
	if namespace() != "OLD" || m.running.Load().revision != 0 {
		t.Fatalf("applied %s, revision %v", namespace(), m.running.Load().revision)
	}
	setField(t, db, "configRequestedRevision", 2.0)
	f.changes(ctx)
	if namespace() != "NEW" || m.running.Load().revision != 2 {
		t.Errorf("not applied: %s, revision %v", namespace(), m.running.Load().revision)
	}
}

// Batches of a child keep the mapping it was started with until it is replaced.
func TestChildBatchesKeepTheirMapping(t *testing.T) {
	db := instances(t)
	ctx := context.Background()
	if _, err := db.Collection("protocolConnections").InsertOne(ctx, namespaced("OLD")); err != nil {
		t.Fatal(err)
	}
	m := manager(db)
	newStore := func(c config.Connection) *store.Store { return store.New(db, c) }
	old := build([]bson.M{namespaced("OLD")}, nil, true, newStore)
	m.publish(build([]bson.M{namespaced("NEW")}, old, false, newStore))
	var bound atomic.Pointer[map[int]*connection]
	bound.Store(&old.conns)
	m.child.Store(&old.conns)
	acquired(t, m.own)
	_, epoch := m.own.period()
	m.readyEpoch.Store(epoch)
	defer m.own.release(nil, "")

	batch := []mapping.Metric{{Name: "mem", Tags: map[string]string{config.RouteTag: "5"}, Fields: map[string]any{"used_percent": json.Number("1.5")}, Timestamp: time.Now().UnixMilli()}}
	if err := m.ingestChild(0, 5, &bound)(ctx, "local", batch); err != nil {
		t.Fatal(err)
	}
	var d bson.M
	if err := db.Collection("realtimeData").FindOne(ctx, bson.M{}).Decode(&d); err != nil {
		t.Fatal(err)
	}
	if tag, _ := d["tag"].(string); !strings.HasPrefix(tag, "OLD~") {
		t.Errorf("stored as %v", d["tag"])
	}
	if got := m.collecting()[5]; got != old.conns[5] {
		t.Error("the statistics and flushes do not follow the child")
	}

	// once it is external, only its agent may feed it
	external := with(externalDoc(5), "ipAddressLocalBind", "127.0.0.1:0")
	m.running.Store(build([]bson.M{external}, old, false, newStore))
	if err := m.ingestChild(0, 5, &bound)(ctx, "local", batch); !errors.Is(err, gateway.ErrGone) {
		t.Errorf("the child still feeds an external connection: %v", err)
	}
}
