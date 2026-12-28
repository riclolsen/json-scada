/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Commands of a host or an application: commandsQueue inserts for this
// connection become NCMD and DCMD messages, one at a time in arrival order. A
// command is claimed in MongoDB before anything is done with it, so that it is
// never repeated, not even by another node replaying its insert.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"sparkplugb-go/internal/drv"

	"github.com/otfabric/go-sparkplugb/payload"
	pb "github.com/otfabric/go-sparkplugb/proto"
	"github.com/riclolsen/json-scada/src/go-common/jscommands"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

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
	s := stream{coll: m.Coll, name: m.Name + ": command watch", pipeline: mongo.Pipeline{bson.D{{Key: "$match", Value: bson.D{
		{Key: "operationType", Value: "insert"},
		{Key: "fullDocument.protocolSourceConnectionNumber", Value: connNumber},
	}}}}, lost: func() {
		jslog.Log(jslog.LevelBasic, "%s: commands inserted while the stream was down are not executed", m.Name)
	}}
	s.run(ctx, func(cs *mongo.ChangeStream) {
		var ev struct {
			FullDocument bson.M `bson:"fullDocument"`
		}
		// A replayed insert another node already acknowledged is done.
		if err := cs.Decode(&ev); err == nil && ev.FullDocument != nil && ev.FullDocument["ackTimeTag"] == nil {
			onInsert(ev.FullDocument)
		}
	})
}

// stream follows a change stream, resuming it after an error.
type stream struct {
	coll     *mongo.Collection
	name     string
	pipeline mongo.Pipeline
	// opened is called each time the stream is open, before its events, with
	// resumed false when events may have been missed.
	opened func(resumed bool)
	// lost is called when the events since the last one read are gone.
	lost func()
}

func (s stream) run(ctx context.Context, event func(cs *mongo.ChangeStream)) {
	var token bson.Raw
	for ctx.Err() == nil {
		// MaxAwaitTime bounds each empty getMore, so the post-batch token is
		// saved while idle.
		opts := options.ChangeStream().SetFullDocument(options.UpdateLookup).SetMaxAwaitTime(time.Second)
		if len(token) > 0 {
			opts.SetResumeAfter(token)
		}
		cs, err := s.coll.Watch(ctx, s.pipeline, opts)
		if err == nil {
			if s.opened != nil {
				s.opened(len(token) > 0)
			}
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
				event(cs)
				save()
			}
			err = cs.Err()
			_ = cs.Close(context.Background())
		}
		if err != nil && ctx.Err() == nil {
			jslog.Log(jslog.LevelBasic, "%s error: %v", s.name, err)
			if resumeTokenLost(err) {
				token = nil
				if s.lost != nil {
					s.lost()
				}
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

func (c *Connection) ack(doc bson.M, ok bool, desc string) {
	ctx, cancel := context.WithTimeout(context.Background(), jscommands.WriteTimeout)
	defer cancel()
	if err := c.Commands.Ack(ctx, doc["_id"], ok, desc); err != nil {
		jslog.Log(jslog.LevelBasic, "%s: command ack update failed: %v", c.Cfg.Name, err)
		return
	}
	res := "NAK"
	if ok {
		res = "ACK"
	}
	jslog.Log(jslog.LevelBasic, "%s: command %s -> %s (%s)", c.Cfg.Name, fieldStr(doc, "tag"), res, desc)
}

// refusal is a command not sent; kind is its security event, if any.
type refusal struct{ kind, desc string }

func (r refusal) Error() string { return r.desc }

// sentResult is the resultDescription of a command that was sent.
const sentResult = "Sent. Sparkplug B has no confirmation of commands"

// HandleCommand executes one commandsQueue document.
func (c *Connection) HandleCommand(ctx context.Context, doc bson.M) {
	term := c.owner.Term()
	owns := func() bool { return term.Err() == nil && (c.Active == nil || c.Active()) }
	if !owns() {
		c.log.Info("command ignored, this node is not the active one")
		return
	}
	cctx, cancel := context.WithTimeout(ctx, jscommands.WriteTimeout)
	ok, err := c.Commands.Claim(cctx, doc["_id"])
	cancel()
	if err != nil {
		// left alone, without an acknowledgement that could overwrite another
		// node's
		jslog.Log(jslog.LevelBasic, "%s: command %s not executed, it could not be claimed: %v", c.Cfg.Name, fieldStr(doc, "tag"), err)
		return
	}
	if !ok {
		c.log.Info("command ignored, it was already taken: " + fieldStr(doc, "tag"))
		return
	}
	err = c.execute(ctx, doc, owns)
	var r refusal
	switch {
	case err == nil:
		c.stat(func(s *Stats) { s.Commands++ })
		c.ack(doc, true, sentResult)
		return
	case errors.As(err, &r):
		if r.kind != "" {
			c.secCommandRefused(doc, r.kind, r.desc)
		}
	default:
		c.countError(err)
	}
	c.ack(doc, false, err.Error())
}

// execute sends one command.
func (c *Connection) execute(ctx context.Context, doc bson.M, owns func() bool) error {
	ts := jsmongo.GetTime(doc, "timeTag")
	if ts.IsZero() {
		return refusal{KindCmdRejected, "command without a valid timeTag"}
	}
	deadline := drv.CommandDeadline(ts, time.Now())
	if !time.Now().Before(deadline) {
		c.secCommandStale(doc, ts)
		return refusal{desc: "command expired"}
	}
	addr, err := ParseCommandAddress(fieldStr(doc, "protocolSourceObjectAddress"))
	if err != nil {
		return refusal{KindCmdObjectUnknown, err.Error()}
	}
	asked, err := ParseDataType(fieldStr(doc, "protocolSourceASDU"))
	if err != nil {
		return refusal{KindCmdRejected, err.Error()}
	}
	c.mu.Lock()
	r := c.session
	c.mu.Unlock()
	if r == nil {
		return refusal{desc: "no connection to the broker"}
	}
	if addr.Device == "" && r.namesControlDevice(fieldStr(doc, "protocolSourceObjectAddress"), addr) {
		return refusal{KindCmdObjectUnknown, "the address is also that of a device called " + nodeControl +
			": use the form with NCMD or DCMD"}
	}
	name, dt, err := r.find(addr)
	switch {
	case addr.Device == "" && addr.Metric == "Node Control/Rebirth":
		// also for an edge node whose birth was not seen
		name, dt = addr.Metric, payload.Boolean
	case errors.Is(err, errNoMetric):
		return refusal{KindCmdObjectUnknown, err.Error()}
	case err != nil:
		return refusal{desc: err.Error()}
	case asked != payload.Unknown:
		dt = asked
	}
	num, hasNum := drv.CommandNumber(doc["value"])
	v, err := commandValue(dt, num, hasNum, doc["valueString"])
	if err != nil {
		return refusal{KindCmdRejected, err.Error()}
	}
	m, err := payload.NewMetric(name, dt, v)
	if err != nil {
		return refusal{KindCmdRejected, err.Error()}
	}
	c.secCommand(doc, num, hasNum && tagType(dt) != "string")
	switch {
	case !owns():
		return refusal{desc: "this node is no longer the active one"}
	case !time.Now().Before(deadline):
		return refusal{desc: "command expired"}
	}
	sctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	metrics := []*pb.Payload_Metric{m}
	if addr.Device == "" {
		err = r.st.SendNodeCommand(sctx, addr.Group, addr.Node, metrics)
	} else {
		err = r.st.SendDeviceCommand(sctx, addr.Group, addr.Node, addr.Device, metrics)
	}
	if err != nil {
		return fmt.Errorf("the command was not sent: %w", err)
	}
	return nil
}
