/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package cliapp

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

// The first key must be free whatever keys the connection has.
func TestFirstAutoKeyIsFree(t *testing.T) {
	uri := os.Getenv("JS_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("JS_TEST_MONGO_URI is not set")
	}
	cli, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	db := cli.Database(fmt.Sprintf("js_keys_%d", time.Now().UnixNano()))
	t.Cleanup(func() {
		_ = db.Drop(context.Background())
		_ = cli.Disconnect(context.Background())
	})
	coll := db.Collection("realtimeData")
	for _, c := range []struct {
		taken []float64
		want  float64
	}{
		{nil, 3000000},
		{[]float64{3000000}, 3000001}, // only the first key of the range
		{[]float64{3000000, 3000007}, 3000008},
	} {
		if _, err := coll.DeleteMany(t.Context(), bson.M{}); err != nil {
			t.Fatal(err)
		}
		// the neighbours belong to other connections
		for _, id := range append([]float64{2999999, 4000000}, c.taken...) {
			if _, err := coll.InsertOne(t.Context(), bson.M{"_id": id}); err != nil {
				t.Fatal(err)
			}
		}
		srv := &Conn{}
		srv.Cfg.ProtocolConnectionNumber = 3
		if got := GetNextAutoKey(srv, coll); got != c.want {
			t.Errorf("taken %v: %v, want %v", c.taken, got, c.want)
		}
	}
}
