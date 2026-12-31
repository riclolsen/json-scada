/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The commandsQueue collection: watching, claiming and acknowledging, as in
// s7-go.

import (
	"context"
	"errors"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jscommands"
	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// CommandStore is where commands come from and where their outcome goes.
type CommandStore interface {
	// Watch calls onInsert for each command inserted for the connection until
	// ctx ends, re-establishing the watch after an error.
	Watch(ctx context.Context, connNumber float64, onInsert func(doc bson.M))
	// Claim takes the command for this process, atomically. It is false when
	// the command was already taken, acknowledged or cancelled.
	Claim(ctx context.Context, id any) (bool, error)
	// Ack records the outcome: delivered, ack, ackTimeTag, resultDescription.
	Ack(ctx context.Context, id any, ok bool, resultDescription string) error
}

// MongoCommands is the commandsQueue collection.
type MongoCommands struct {
	Coll *mongo.Collection
	Name string // connection name, for log lines
}

// Watch implements CommandStore with a change stream on inserts. The resume
// token is kept across reconnections, so a command inserted during a MongoDB
// outage is still delivered (and refused if it expired meanwhile).
func (m MongoCommands) Watch(ctx context.Context, connNumber float64, onInsert func(doc bson.M)) {
	pipeline := mongo.Pipeline{bson.D{{Key: "$match", Value: bson.D{
		{Key: "operationType", Value: "insert"},
		{Key: "fullDocument.protocolSourceConnectionNumber", Value: connNumber},
	}}}}
	var token bson.Raw
	for ctx.Err() == nil {
		// MaxAwaitTime bounds each empty getMore, so the post-batch token is
		// saved while idle.
		opts := options.ChangeStream().SetFullDocument(options.UpdateLookup).SetMaxAwaitTime(time.Second)
		if len(token) > 0 {
			opts.SetResumeAfter(token)
		}
		cs, err := m.Coll.Watch(ctx, pipeline, opts)
		if err == nil {
			save := func() {
				if t := cs.ResumeToken(); len(t) > 0 {
					token = t
				}
			}
			save()
			for ctx.Err() == nil {
				if !cs.TryNext(ctx) {
					if cs.Err() != nil || cs.ID() == 0 {
						break
					}
					save()
					continue
				}
				var ev struct {
					FullDocument bson.M `bson:"fullDocument"`
				}
				// A replayed insert another node already acknowledged is done.
				if err := cs.Decode(&ev); err == nil && ev.FullDocument != nil && ev.FullDocument["ackTimeTag"] == nil {
					onInsert(ev.FullDocument)
				}
				save()
			}
			err = cs.Err()
			_ = cs.Close(context.Background())
		}
		if err != nil && ctx.Err() == nil {
			jslog.Log(jslog.LevelBasic, "%s: command watch error: %v", m.Name, err)
			if resumeTokenLost(err) {
				jslog.Log(jslog.LevelBasic, "%s: the command stream cannot resume, commands inserted meanwhile are not executed", m.Name)
				token = nil
			}
		}
		if !sleepCtx(ctx, 5*time.Second) {
			return
		}
	}
}

// resumeTokenLost reports an error after which the change stream cannot resume
// from its token (ChangeStreamHistoryLost, ChangeStreamFatalError), as opposed
// to a failure to reach MongoDB.
func resumeTokenLost(err error) bool {
	var se mongo.ServerError
	return errors.As(err, &se) && (se.HasErrorCode(286) || se.HasErrorCode(280) ||
		se.HasErrorLabel("NonResumableChangeStreamError"))
}

// Claim implements CommandStore: it marks the command delivered, if no one
// has. A command claimed by a process that ended before its acknowledgement
// stays delivered with no outcome, and is not executed again.
func (m MongoCommands) Claim(ctx context.Context, id any) (bool, error) {
	res, err := m.Coll.UpdateOne(ctx, bson.M{
		"_id":          id,
		"delivered":    bson.M{"$ne": true},
		"ackTimeTag":   nil, // null or missing
		"cancelReason": nil,
	}, bson.M{"$set": bson.M{"delivered": true}})
	if err != nil {
		return false, err
	}
	return res.ModifiedCount == 1, nil
}

// Ack implements CommandStore.
func (m MongoCommands) Ack(ctx context.Context, id any, ok bool, desc string) error {
	return jscommands.Ack(ctx, m.Coll, id, ok, desc)
}
