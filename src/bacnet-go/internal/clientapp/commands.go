/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Commands: commandsQueue inserts for this connection become WriteProperty
// requests, one at a time per device in arrival order; the value is read back
// and the command document acknowledged.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"bacnet-go/internal/drv"

	"github.com/otfabric/go-bacnet"
	"github.com/otfabric/go-bacnet/service"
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
	// Ack records the outcome: delivered, ack, ackTimeTag, resultDescription.
	Ack(ctx context.Context, id any, ok bool, resultDescription string) error
}

// MongoCommands is the commandsQueue collection.
type MongoCommands struct {
	Coll *mongo.Collection
	Name string // connection name, for log lines
}

// Watch implements CommandStore with a change stream on inserts.
func (m MongoCommands) Watch(ctx context.Context, connNumber float64, onInsert func(doc bson.M)) {
	pipeline := mongo.Pipeline{bson.D{{Key: "$match", Value: bson.D{
		{Key: "operationType", Value: "insert"},
		{Key: "fullDocument.protocolSourceConnectionNumber", Value: connNumber},
	}}}}
	for ctx.Err() == nil {
		cs, err := m.Coll.Watch(ctx, pipeline, options.ChangeStream().SetFullDocument(options.UpdateLookup))
		if err != nil {
			if ctx.Err() == nil {
				jslog.Log(jslog.LevelBasic, "%s: command watch failed: %v", m.Name, err)
			}
		} else {
			for cs.Next(ctx) {
				var ev struct {
					FullDocument bson.M `bson:"fullDocument"`
				}
				if err := cs.Decode(&ev); err == nil && ev.FullDocument != nil {
					onInsert(ev.FullDocument)
				}
			}
			if err := cs.Err(); err != nil && ctx.Err() == nil {
				jslog.Log(jslog.LevelBasic, "%s: command stream error: %v", m.Name, err)
			}
			_ = cs.Close(context.Background())
		}
		if !sleepCtx(ctx, 5*time.Second) {
			return
		}
	}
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

// admissible checks what may change while a command waits.
func (c *Connection) admissible(doc bson.M) error {
	if ts := jsmongo.GetTime(doc, "timeTag"); !ts.IsZero() && time.Since(ts) > jscommands.DefaultExpiry {
		c.secCommandStale(doc, ts)
		return refusal{desc: "command expired"}
	}
	return nil
}

// HandleCommand queues one commandsQueue document at its device.
func (c *Connection) HandleCommand(_ context.Context, doc bson.M) {
	if !c.Cfg.CommandsEnabled {
		c.log.Info("command ignored, commands are disabled for this connection")
		return
	}
	if c.Active != nil && !c.Active() {
		c.log.Info("command ignored, this node is not the active one")
		return
	}
	if err := c.admissible(doc); err != nil {
		c.ack(doc, false, err.Error())
		return
	}
	inst, err := deviceInstance(doc)
	if err != nil {
		c.secCommandRefused(doc, KindCmdObjectUnknown, err.Error(), nil)
		c.ack(doc, false, err.Error())
		return
	}
	c.mu.Lock()
	d := c.devices[inst]
	c.mu.Unlock()
	if d == nil {
		c.ack(doc, false, fmt.Sprintf("device %d not found", inst))
		return
	}
	select {
	case d.cmds <- doc:
	default:
		c.ack(doc, false, "too many commands waiting")
	}
}

// runCommands executes the device's commands until ctx ends; the ones still
// waiting then are refused.
func (d *device) runCommands(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			for {
				select {
				case doc := <-d.cmds:
					d.c.ack(doc, false, "connection stopped")
				default:
					return
				}
			}
		case doc := <-d.cmds:
			err := d.execute(ctx, doc)
			if err == nil {
				d.c.ack(doc, true, "OK")
				continue
			}
			var r refusal
			if errors.As(err, &r) {
				if r.kind != "" {
					d.c.secCommandRefused(doc, r.kind, r.desc, nil)
				}
			} else {
				d.c.countError(err)
				d.c.secCommandRefused(doc, "", "", err)
			}
			d.c.ack(doc, false, errText(err))
		}
	}
}

// execute writes one command and publishes the value read back.
func (d *device) execute(ctx context.Context, doc bson.M) error {
	c := d.c
	if c.Active != nil && !c.Active() {
		return refusal{desc: "this node is no longer the active one"}
	}
	if err := c.admissible(doc); err != nil {
		return err
	}
	if !d.online.Load() {
		return refusal{desc: fmt.Sprintf("device %d offline", d.inst)}
	}
	a, err := ParseAddress(fieldStr(doc, "protocolSourceObjectAddress"))
	if err != nil {
		return refusal{KindCmdObjectUnknown, err.Error()}
	}
	asdu, err := commandAsdu(a, fieldStr(doc, "protocolSourceASDU"))
	if err != nil {
		return refusal{KindCmdRejected, err.Error()}
	}
	num := drv.ToNum(doc["value"], doc["value"] != nil, math.NaN())
	str, hasStr := doc["valueString"].(string)
	if a.PresentValue() && isBinary(a.Object.Type) && asdu == asduEnumerated && num != 0 && num != 1 {
		return refusal{KindCmdRejected, "the value of a binary object must be 0 or 1"}
	}
	v, err := encode(asdu, num, str, hasStr)
	if err != nil {
		return refusal{KindCmdRejected, err.Error()}
	}
	var prio *uint8
	if a.PresentValue() {
		p := a.Priority
		if p == 0 {
			p = c.Cfg.CommandPriority
		}
		if p > 0 {
			u := uint8(p)
			prio = &u
		} else if asdu == asduNull {
			return refusal{KindCmdRejected, "releasing a command needs a priority"}
		}
	}
	c.secCommand(doc, num, asdu != asduString && asdu != asduNull)
	written := func(error) {}
	if a.PresentValue() {
		written = d.writeStarts(a.Object, prio, asdu == asduNull)
	}
	err = d.cl.WriteProperty(ctx, d.getTarget(), a.Object, a.Ref(), v, prio)
	written(err)
	if err != nil {
		return err
	}
	c.stat(func(s *Stats) { s.Writes++ })
	d.readBack(ctx, a)
	return nil
}

// readBack publishes the value the device has after a command.
func (d *device) readBack(ctx context.Context, a Address) {
	var targets []*binding
	for _, b := range d.c.deviceBindings(d.inst) {
		if b.Addr.Key() == a.Key() {
			targets = append(targets, b)
		}
	}
	if len(targets) == 0 {
		return
	}
	spec := service.ReadAccessSpecification{Object: a.Object, Properties: []bacnet.PropertyReference{a.Ref()}}
	if a.PresentValue() && typeInfos[a.Object.Type].status {
		spec.Properties = append(spec.Properties, bacnet.PropertyReference{Identifier: bacnet.PropertyStatusFlags})
	}
	seq := d.c.nextSeq()
	res := map[string]result{}
	for _, p := range spec.Properties {
		v, err := d.cl.ReadProperty(ctx, d.getTarget(), a.Object, p)
		if err != nil && p.Identifier == a.Property {
			return // the next poll or notification brings the value
		}
		res[readKey(a.Object, p)] = result{v: v, err: err}
	}
	for _, b := range targets {
		d.publishRead(b, res, cotSpontaneous, false, seq)
	}
}

// errText is the result description of a failed command.
func errText(err error) string {
	var er *bacnet.ErrorResponse
	var re *bacnet.RejectError
	var ab *bacnet.AbortError
	var ou *bacnet.OutcomeUnknownError
	switch {
	case errors.As(err, &er):
		return fmt.Sprintf("device error: %s, %s", bacnet.ErrorClassName(er.Class), bacnet.ErrorCodeName(er.Code))
	case errors.As(err, &re):
		return "rejected by the device: " + bacnet.RejectReasonName(re.Reason)
	case errors.As(err, &ab):
		return "aborted by the device: " + bacnet.AbortReasonName(ab.Reason)
	case errors.As(err, &ou):
		return "no confirmation from the device, the command may have been executed"
	}
	return err.Error()
}
