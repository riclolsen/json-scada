/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package commands moves commands in both directions: Watch delivers the
// commandsQueue inserts addressed to the PLC connections (setpoint writes),
// and Outbound queues commands the PLC programs issue to the command tags
// of other drivers.
package commands

import (
	"context"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jscommands"
	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// RetryPause is the wait before a broken change stream is reopened.
var RetryPause = 5 * time.Second

// Pipeline is the insert-only pipeline restricted to the given connections.
func Pipeline(connNumbers []int) mongo.Pipeline {
	nums := bson.A{}
	for _, n := range connNumbers {
		nums = append(nums, n, float64(n))
	}
	p := jscommands.InsertOnlyPipeline()
	return append(p, bson.D{{Key: "$match", Value: bson.D{
		{Key: "fullDocument.protocolSourceConnectionNumber", Value: bson.D{{Key: "$in", Value: nums}}},
	}}})
}

// Watch delivers every command inserted for one of the connections to its
// handler, in arrival order, until ctx ends. The stream starts from now and
// is reopened from now after an error: a command queued meanwhile has
// expired by the time the stream is back, as in the other Go drivers.
func Watch(ctx context.Context, coll *mongo.Collection, handlers map[int]func(bson.M)) {
	conns := make([]int, 0, len(handlers))
	for n := range handlers {
		conns = append(conns, n)
	}
	for ctx.Err() == nil {
		cs, err := coll.Watch(ctx, Pipeline(conns), options.ChangeStream().SetFullDocument(options.Default))
		if err != nil {
			jslog.Log(jslog.LevelBasic, "Commands - change stream error: %v", err)
			sleep(ctx, RetryPause)
			continue
		}
		jslog.Log(jslog.LevelDetailed, "Commands - watching commandsQueue for connections %v", conns)
		for cs.Next(ctx) {
			var ev struct {
				FullDocument bson.M `bson:"fullDocument"`
			}
			if err := cs.Decode(&ev); err != nil || ev.FullDocument == nil {
				continue
			}
			f := jscommands.FieldsFromDoc(ev.FullDocument)
			if h := handlers[f.ConnNumber]; h != nil {
				h(ev.FullDocument)
			}
		}
		if err := cs.Err(); err != nil && ctx.Err() == nil {
			jslog.Log(jslog.LevelBasic, "Commands - change stream ended: %v", err)
		}
		_ = cs.Close(context.Background())
		sleep(ctx, RetryPause)
	}
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
