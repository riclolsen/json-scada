/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Commands: commandsQueue inserts for this connection become S7 write
// requests, one at a time in arrival order. A command is claimed in MongoDB
// before anything is done with it, so that it is never repeated, not even by
// another node replaying its insert; the value is read back and the command
// document acknowledged.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"s7-go/internal/drv"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/model"
	"github.com/otfabric/go-s7comm/wire"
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

func (c *Connection) ack(doc bson.M, ok bool, desc string) {
	if c.Commands == nil {
		return
	}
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

// Revoke ends the node's term: commands received in it are not sent, even if
// the node becomes active again before they are.
func (c *Connection) Revoke() { c.owner.Revoke() }

// HandleCommand executes one commandsQueue document.
func (c *Connection) HandleCommand(ctx context.Context, doc bson.M) {
	term := c.owner.Term()
	if !c.Cfg.CommandsEnabled {
		c.log.Info("command ignored, commands are disabled for this connection")
		return
	}
	owns := func() bool { return term.Err() == nil && (c.Active == nil || c.Active()) }
	if !owns() {
		c.log.Info("command ignored, this node is not the active one")
		return
	}
	if !c.claim(ctx, doc) {
		return
	}
	err := c.execute(ctx, doc, owns)
	var r refusal
	switch {
	case err == nil:
		c.ack(doc, true, "OK")
		return
	case errors.As(err, &r):
		if r.kind != "" {
			c.secCommandRefused(doc, r.kind, r.desc, nil)
		}
	default:
		c.countError(err)
		c.secCommandRefused(doc, "", "", err)
		if !isAnswer(err) {
			c.poke() // the link may be down: find out now
		}
	}
	c.ack(doc, false, errText(err))
}

// claim reports whether the command is this process's to execute. When that
// cannot be told, the command is left alone, without an acknowledgement that
// could overwrite another node's.
func (c *Connection) claim(ctx context.Context, doc bson.M) bool {
	if c.Commands == nil {
		return true
	}
	cctx, cancel := context.WithTimeout(ctx, jscommands.WriteTimeout)
	defer cancel()
	ok, err := c.Commands.Claim(cctx, doc["_id"])
	switch {
	case err != nil:
		jslog.Log(jslog.LevelBasic, "%s: command %s not executed, it could not be claimed: %v", c.Cfg.Name, fieldStr(doc, "tag"), err)
		return false
	case !ok:
		c.log.Info("command ignored, it was already taken: " + fieldStr(doc, "tag"))
	}
	return ok
}

// write is a command ready to be sent.
type write struct {
	addr  Address
	typ   DataType
	on    bool   // of a bool
	start int    // of raw
	raw   []byte // of the other types
}

// prepare checks a command and makes its bytes.
func (c *Connection) prepare(doc bson.M) (write, error) {
	var w write
	var err error
	if w.addr, err = ParseAddress(fieldStr(doc, "protocolSourceObjectAddress")); err != nil {
		return w, refusal{KindCmdObjectUnknown, err.Error()}
	}
	if w.typ, err = ParseType(fieldStr(doc, "protocolSourceASDU"), w.addr); err != nil {
		return w, refusal{KindCmdRejected, err.Error()}
	}
	if w.addr.element() {
		return w, refusal{KindCmdRejected, "timers and counters are read-only"}
	}
	w.start = w.addr.Start
	if w.typ.isText() {
		s, ok := doc["valueString"].(string)
		if !ok {
			return w, refusal{KindCmdRejected, "a text command needs valueString"}
		}
		offset, raw, err := w.typ.EncodeText(s)
		if err != nil {
			return w, refusal{KindCmdRejected, err.Error()}
		}
		w.start, w.raw = w.start+offset, raw
		return w, nil
	}
	v, ok := drv.CommandNumber(doc["value"])
	if !ok {
		return w, refusal{KindCmdRejected, fmt.Sprintf("invalid command value %q", fieldStr(doc, "value"))}
	}
	k := c.commandScale(doc)
	if w.typ.Kind == Bool {
		if v != 0 && v != 1 {
			return w, refusal{KindCmdRejected, "the value of a bool must be 0 or 1"}
		}
		w.on = (v == 1) != (k.k1 == -1)
		return w, nil
	}
	if k.k1 != 0 {
		v = (v - k.k2) / k.k1
	}
	if w.raw, err = w.typ.Encode(v); err != nil {
		return w, refusal{KindCmdRejected, err.Error()}
	}
	return w, nil
}

// commandScale is the conversion of the command tag (or, unknown here, of the
// command document): the value sent is (value - kconv2) / kconv1.
func (c *Connection) commandScale(doc bson.M) scale {
	if doc["pointKey"] != nil {
		c.mu.Lock()
		k, ok := c.scales[drv.AnyString(doc["pointKey"])]
		c.mu.Unlock()
		if ok {
			return k
		}
	}
	return scale{finite(drv.Num(doc, "kconv1", 1), 1), finite(drv.Num(doc, "kconv2", 0), 0)}
}

// execute writes one command and publishes the value read back.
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
	w, err := c.prepare(doc)
	if err != nil {
		return err
	}
	cl, _ := c.session()
	if cl == nil {
		return refusal{desc: "no connection to the PLC"}
	}
	// ready is checked right before the write: a wait for the reads in
	// progress takes time.
	ready := func() error {
		now, _ := c.session()
		switch {
		case !owns():
			return refusal{desc: "this node is no longer the active one"}
		case !time.Now().Before(deadline):
			return refusal{desc: "command expired"}
		case now != cl:
			return refusal{desc: "no connection to the PLC"}
		}
		return ctx.Err()
	}
	value := math.NaN()
	if !w.typ.isText() {
		value, _ = drv.CommandNumber(doc["value"])
	}
	c.secCommand(doc, value)
	if err := c.send(ctx, cl, w, ready); err != nil {
		return err
	}
	c.stat(func(s *Stats) { s.Writes++ })
	c.readBack(ctx, cl, w)
	return nil
}

// send writes to the PLC, between the requests of the poll.
func (c *Connection) send(ctx context.Context, cl *client.Client, w write, ready func() error) error {
	c.io.Lock()
	defer c.io.Unlock()
	if err := ready(); err != nil {
		return err
	}
	a := w.addr
	if w.typ.Kind == Bool {
		return cl.WriteBit(ctx, model.BitAddress{Area: a.Area, DBNumber: a.DB, ByteOffset: a.Start, BitOffset: a.Bit}, w.on)
	}
	// The library splits a larger write into several requests, and a failure
	// of a later one would leave the PLC half written.
	if pdu := cl.ConnectionInfo().PDUSize; len(w.raw) > maxWrite(pdu) {
		return refusal{KindCmdRejected, fmt.Sprintf("the value has %d bytes, one write request takes %d with the PDU of %d bytes", len(w.raw), maxWrite(pdu), pdu)}
	}
	if w.typ.Kind == String || w.typ.Kind == WString {
		// the text must fit the length the PLC declares, or it would
		// overwrite what follows
		r, err := cl.ReadArea(ctx, model.Address{Area: a.Area, DBNumber: a.DB, Start: a.Start, Size: w.start - a.Start})
		if err == nil {
			err = r.Err()
		}
		if err != nil {
			return fmt.Errorf("the length of the string could not be read: %w", err)
		}
		limit, n := int(r.Data[0]), len(w.raw)-1
		if w.typ.Kind == WString {
			limit, n = int(r.Data[0])<<8|int(r.Data[1]), (len(w.raw)-2)/2
		}
		if n > limit {
			return refusal{KindCmdRejected, fmt.Sprintf("the text has %d characters, the string in the PLC takes %d", n, limit)}
		}
		if err := ready(); err != nil {
			return err
		}
	}
	return cl.WriteArea(ctx, model.Address{Area: a.Area, DBNumber: a.DB, Start: w.start, Size: len(w.raw)}, w.raw)
}

// maxWrite is the most data one write request carries, as the library splits
// it.
func maxWrite(pdu int) int { return (pdu - wire.WriteVarRequestOverhead) &^ 1 }

// readBack publishes the tags on what a command wrote. A failure is left to
// the next poll.
func (c *Connection) readBack(ctx context.Context, cl *client.Client, w write) {
	from, to := w.addr.Start, w.addr.Start+w.typ.Size()
	var tags []*binding
	for _, b := range c.currentBindings() {
		a := b.Addr
		if a.Area == w.addr.Area && a.DB == w.addr.DB && a.Start < to && a.Start+b.span() > from && len(tags) < readItems {
			tags = append(tags, b)
		}
	}
	if len(tags) == 0 {
		return
	}
	p := &poller{c: c, cl: cl, pdu: cl.ConnectionInfo().PDUSize}
	blocks := planReads(tags, 0, p.maxData(), nil)
	res, seq, err := p.request(ctx, blocks)
	if err != nil {
		return
	}
	for i, b := range blocks {
		if !res[i].OK() {
			continue
		}
		for _, t := range b.tags {
			c.pub.put(t, t.Type.Decode(b.raw(t, res[i].Data), t.Addr.Bit), cotSpontaneous, false, seq)
		}
	}
}
