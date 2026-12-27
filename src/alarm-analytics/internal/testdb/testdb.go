/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package testdb gives the tests databases of their own. Each one has a new
// random name and is dropped at the end: nothing else in the server is read
// or written.
package testdb

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Mongo returns a new database in the server of JS_TEST_MONGO_URI, and skips
// the test without one.
func Mongo(t *testing.T) *mongo.Database {
	uri := os.Getenv("JS_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("JS_TEST_MONGO_URI is not set")
	}
	cli, err := mongo.Connect(options.Client().ApplyURI(uri).SetBSONOptions(&options.BSONOptions{DefaultDocumentM: true}))
	if err != nil {
		t.Fatal(err)
	}
	db := cli.Database("jsalarm_test_" + bson.NewObjectID().Hex())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = db.Drop(ctx)
		_ = cli.Disconnect(ctx)
	})
	return db
}

// Postgres creates a database with the historian tables in the TimescaleDB
// server of JS_TEST_PG_URI, and points the PG* environment variables to it.
// It skips the test without a server.
func Postgres(t *testing.T) *pgx.Conn {
	uri := os.Getenv("JS_TEST_PG_URI")
	if uri == "" {
		t.Skip("JS_TEST_PG_URI is not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	name := "jsalarm_test_" + bson.NewObjectID().Hex()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	cfg := admin.Config().Copy()
	cfg.Database = name
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = conn.Close(ctx)
		if _, err := admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
		_ = admin.Close(ctx)
	})
	// as sql/create_tables.sql
	if _, err := conn.Exec(ctx, `CREATE EXTENSION IF NOT EXISTS timescaledb;
		CREATE TABLE hist (tag text not null, time_tag TIMESTAMPTZ(3), value float not null, value_json jsonb,
			time_tag_at_source TIMESTAMPTZ(3), flags bit(8) not null, PRIMARY KEY (tag, time_tag));
		CREATE INDEX ind_timetag ON hist (time_tag);
		CREATE TABLE realtime_data (tag text not null, time_tag TIMESTAMPTZ(3) not null, json_data jsonb, PRIMARY KEY (tag))`); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"PGHOST": cfg.Host, "PGPORT": fmt.Sprint(cfg.Port), "PGDATABASE": name,
		"PGUSER": cfg.User, "PGPASSWORD": cfg.Password} {
		t.Setenv(k, v)
	}
	return conn
}
