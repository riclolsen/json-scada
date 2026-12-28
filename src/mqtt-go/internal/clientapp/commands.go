/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Commands: commandsQueue inserts for this connection become messages in the
// topic of the command tag, one at a time in arrival order. A
// command is claimed in MongoDB before anything is done with it, so that it is
// never repeated, not even by another node replaying its insert.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"mqtt-go/internal/drv"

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
const sentResult = "Published. MQTT does not tell whether a device received it"

// arrivedCommand is a command with what the connection was when it arrived. It
// is only sent in that session: one that waited must not go to a later one.
type arrivedCommand struct {
	doc  bson.M
	at   time.Time
	s    *session // nil without one
	term context.Context
}

func (c *Connection) arrived(doc bson.M) arrivedCommand {
	c.mu.Lock()
	defer c.mu.Unlock()
	return arrivedCommand{doc: doc, at: time.Now(), s: c.session, term: c.owner.Term()}
}

// commandsWaiting is how many commands may wait for the ones before them.
const commandsWaiting = 1000

// runCommands executes the commands inserted until ctx ends, one at a time. They
// are taken from the change stream apart, to know when each one arrived.
func (c *Connection) runCommands(ctx context.Context) {
	queue := make(chan arrivedCommand, commandsWaiting)
	var wg sync.WaitGroup
	defer wg.Wait()
	wg.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case a := <-queue:
				c.handleCommand(ctx, a)
			}
		}
	})
	c.Commands.Watch(ctx, c.Cfg.ConnNumber, func(doc bson.M) {
		select {
		case <-ctx.Done():
		case queue <- c.arrived(doc):
		}
	})
}

// handleCommand executes one commandsQueue document.
func (c *Connection) handleCommand(ctx context.Context, a arrivedCommand) {
	doc := a.doc
	owns := func() bool { return a.term.Err() == nil && (c.Active == nil || c.Active()) }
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
	err = c.execute(ctx, a, owns)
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
func (c *Connection) execute(ctx context.Context, a arrivedCommand, owns func() bool) error {
	doc, s := a.doc, a.s
	ts := jsmongo.GetTime(doc, "timeTag")
	if ts.IsZero() {
		return refusal{KindCmdRejected, "command without a valid timeTag"}
	}
	deadline := drv.CommandDeadline(ts, a.at)
	if !time.Now().Before(deadline) {
		c.secCommandStale(doc, ts)
		return refusal{desc: "command expired"}
	}
	topic := fieldStr(doc, "protocolSourceObjectAddress")
	switch {
	case strings.TrimSpace(topic) == "":
		return refusal{KindCmdObjectUnknown, "the command has no topic (protocolSourceObjectAddress)"}
	case strings.ContainsAny(topic, "+#\x00") || len(topic) > maxTopic:
		return refusal{KindCmdObjectUnknown, "not a topic to publish to: " + topic}
	case strings.HasPrefix(topic, sparkplugNamespace):
		return refusal{KindCmdObjectUnknown, "a Sparkplug B address: use the driver SPARKPLUG-B"}
	}
	text, num, numeric, err := commandPayload(doc)
	if err != nil {
		return refusal{KindCmdRejected, err.Error()}
	}
	switch {
	case s == nil:
		return refusal{desc: "no connection to the broker"}
	case s.over():
		return refusal{desc: "the connection to the broker was lost"}
	case ts.Before(s.since):
		// the change stream may bring it late
		return refusal{desc: "the command was given before the connection to the broker"}
	}
	c.secCommand(doc, num, numeric)
	switch {
	case !owns():
		return refusal{desc: "this node is no longer the active one"}
	case !time.Now().Before(deadline):
		return refusal{desc: "command expired"}
	}
	sctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	qos, _ := drv.CommandNumber(doc["protocolSourceCommandDuration"])
	if qos = math.Trunc(qos); qos != 1 && qos != 2 {
		qos = 0
	}
	retain := drv.Bool(doc, "protocolSourceCommandUseSBO", false)
	if err := s.publish(sctx, topic, byte(qos), retain, []byte(text)); err != nil {
		return fmt.Errorf("the broker did not take the command: %w", err)
	}
	return nil
}

// integers are the ranges of the integer types of protocolSourceASDU. A value
// out of its range is limited to it.
var integers = map[string][2]float64{
	"int8": {math.MinInt8, math.MaxInt8}, "int16": {math.MinInt16, math.MaxInt16}, "int32": {math.MinInt32, math.MaxInt32},
	"int": {-1 << 53, 1 << 53}, "int64": {-1 << 53, 1 << 53},
	"uint8": {0, math.MaxUint8}, "uint16": {0, math.MaxUint16}, "uint32": {0, math.MaxUint32}, "uint64": {0, 1 << 53},
	"datetime": {0, 1 << 53},
}

// commandPayload is the payload of a command, as text, by its
// protocolSourceASDU. num is its value when it is numeric.
func commandPayload(doc bson.M) (text string, num float64, numeric bool, err error) {
	asdu := strings.ToLower(strings.TrimSpace(fieldStr(doc, "protocolSourceASDU")))
	num, ok := drv.CommandNumber(doc["value"])
	if asdu == "string" || asdu == "text" {
		if s, isStr := doc["valueString"].(string); isStr && s != "" {
			return s, 0, false, nil
		}
		if doc["value"] == nil {
			return "", 0, false, errors.New("the command has no value")
		}
		return fieldStr(doc, "value"), 0, false, nil
	}
	limits, integer := integers[asdu]
	switch {
	case asdu == "":
		return "", 0, false, errors.New("the command has no type (protocolSourceASDU), such as double, boolean or string")
	case !integer && asdu != "float" && asdu != "double" && asdu != "boolean":
		return "", 0, false, fmt.Errorf("unknown type %q (protocolSourceASDU)", asdu)
	case !ok:
		return "", 0, false, errors.New("the command has no numeric value")
	case asdu == "boolean":
		return strconv.FormatBool(num != 0), num, true, nil
	case asdu == "datetime":
		num = math.Abs(num)
	}
	if integer {
		num = min(max(math.Trunc(num), limits[0]), limits[1])
	}
	return drv.JSNumberString(num), num, true, nil
}
