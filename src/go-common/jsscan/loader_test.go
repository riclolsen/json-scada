/*
 * Shared {json:scada} driver support library, in Go.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

package jsscan

import (
	"context"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// A writer that stopped before it increased the revision is noticed too, and
// entries that did not change are not applied again.
func TestLoaderWithoutRevision(t *testing.T) {
	uri := os.Getenv("JS_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("JS_TEST_MONGO_URI is not set")
	}
	ctx := context.Background()
	cli, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	db := cli.Database("jsscan_test_" + bson.NewObjectID().Hex())
	defer func() { _ = db.Drop(ctx); _ = cli.Disconnect(ctx) }()

	applied, entries := 0, 0
	l := &Loader{Connections: []int{1}, Apply: func(_ time.Time, docs []bson.M) { applied, entries = applied+1, len(docs) }}
	inst := bson.M{}
	expect := func(what string, wantApplied, wantEntries int) {
		t.Helper()
		l.Tick(db, inst, true)
		if applied != wantApplied || entries != wantEntries {
			t.Fatalf("%s: applied %d times, %d entries; want %d and %d", what, applied, entries, wantApplied, wantEntries)
		}
	}
	aMinuteLater := func() { l.readAt = l.readAt.Add(-recheckPeriod) }

	expect("start", 0, 0)
	coll := db.Collection(CollectionName)
	for _, id := range []float64{8, 7} {
		if _, err := coll.InsertOne(ctx, bson.M{"_id": id, "protocolSourceConnectionNumber": 1.0, "scanMode": ModeOff,
			"until": time.Now().Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	expect("not yet", 0, 0)
	aMinuteLater()
	expect("written without a revision", 1, 2)
	aMinuteLater()
	expect("the same entries", 1, 2)
	inst[RevisionField] = 1.0
	expect("new revision", 2, 2)
	if _, err := coll.DeleteOne(ctx, bson.M{"_id": 7.0}); err != nil {
		t.Fatal(err)
	}
	expect("not yet", 2, 2)
	aMinuteLater()
	expect("released without a revision", 3, 1)
}
