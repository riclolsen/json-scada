/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"iec61131-go/internal/engine"

	"github.com/riclolsen/json-scada/src/go-common/jscommands"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Refusal reasons written to cancelReason.
const (
	ReasonExpired     = "expired"
	ReasonDisabled    = "commands disabled"
	ReasonStopped     = "PLC in STOP"
	ReasonNotRunning  = "PLC not running"
	ReasonNotWritable = "unknown or read-only variable"
	ReasonSBO         = "SBO not supported"
	ReasonBadValue    = "invalid value"
)

// commandLoop applies the commands of this connection one at a time, in
// arrival order.
func (c *Connection) commandLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case doc := <-c.cmdCh:
			c.handleCommand(ctx, doc)
		}
	}
}

// decision is the outcome of validating a command.
type decision struct {
	reason string // non-empty: refused (cancelReason)
	path   string
	value  any
	pulse  time.Duration
}

// validate checks a command in order: expiry, connection, run state,
// variable, value. It does not look at the redundancy role (the caller
// ignores commands on the standby node, which must not write cancels).
func validate(f jscommands.Fields, doc bson.M, cfg Config, res *engine.Resource, setpoints map[string]bool) decision {
	if f.Expired(jscommands.DefaultExpiry) {
		return decision{reason: ReasonExpired}
	}
	if !cfg.CommandsEnabled {
		return decision{reason: ReasonDisabled}
	}
	if cfg.RunMode != ModeRun {
		return decision{reason: ReasonStopped}
	}
	if res == nil {
		return decision{reason: ReasonNotRunning}
	}
	if f.UseSBO {
		return decision{reason: ReasonSBO}
	}
	path := strings.TrimSpace(f.Address)
	role, v, ok := res.RoleOf(path)
	if !ok || role != engine.RoleSetpoint || !setpoints[strings.ToLower(v.Name)] {
		return decision{reason: ReasonNotWritable}
	}
	// the value of the member addressed: a scalar root is the variable itself
	kind, bits := v.Kind, v.Bits
	if !strings.EqualFold(path, v.Name) {
		cur, ok := res.Read(path)
		if !ok {
			return decision{reason: ReasonNotWritable}
		}
		kind, bits = kindOfValue(cur), 0
	}
	var raw any = f.Value
	if kind == engine.KindString {
		raw = f.ValueString
		if _, has := doc["valueString"]; !has {
			raw = f.Value
		}
	}
	val, err := engine.CoerceKind(kind, bits, raw)
	if err != nil && !errors.Is(err, engine.ErrClamped) {
		return decision{reason: ReasonBadValue + ": " + err.Error()}
	}
	if errors.Is(err, engine.ErrClamped) {
		return decision{reason: ReasonBadValue + ": out of range"}
	}
	d := decision{path: path, value: val}
	if kind == engine.KindBool && f.Duration > 0 && val == true {
		d.pulse = time.Duration(f.Duration) * time.Millisecond
	}
	return d
}

func kindOfValue(x any) engine.Kind {
	switch x.(type) {
	case bool:
		return engine.KindBool
	case int64, int, int32:
		return engine.KindInt
	case float64, float32:
		return engine.KindReal
	case string:
		return engine.KindString
	}
	return engine.KindOther
}

func (c *Connection) handleCommand(ctx context.Context, doc bson.M) {
	if !c.env.Active() {
		return // the active node answers it
	}
	f := jscommands.FieldsFromDoc(doc)
	cmdColl := c.env.DB.Collection(jsmongo.CommandsQueueCollectionName)
	c.mu.Lock()
	res, setpoints := c.res, c.setpoints
	c.mu.Unlock()
	cfg := c.Config()
	user := jsmongo.GetString(doc, "originatorUserName", "")
	ip := jsmongo.GetString(doc, "originatorIpAddress", "")

	d := validate(f, doc, cfg, res, setpoints)
	if d.reason != "" {
		c.cmdRejected.Add(1)
		c.logf(jslog.LevelBasic, "command to %q refused: %s [%s %s]", f.Address, d.reason, user, ip)
		if err := jscommands.Cancel(ctx, cmdColl, f.ID, d.reason); err != nil {
			c.logf(jslog.LevelBasic, "command cancel write: %v", err)
		}
		if ok, n := c.rejThrottle.Allow(f.Address+"|"+d.reason, time.Now()); ok {
			c.env.SecEvents.Emit(c.origin, jssecevents.Event{Kind: "cmd.rejected", Category: "control", Severity: "notice",
				Action: "rejected", Source: "driver", Protocol: "iec61131", Role: "server", ObjectRef: f.Address,
				Tag: jsmongo.GetString(doc, "tag", ""), Value: fmt.Sprint(f.Value), Detail: d.reason, Count: n,
				Fields: bson.M{"originatorUserName": user, "originatorIpAddress": ip}})
		}
		return
	}

	before := res.Scans()
	by := "user:" + user
	if ip != "" {
		by += "@" + ip
	}
	if err := res.Write(d.path, d.value, by); err != nil {
		c.cmdRejected.Add(1)
		c.logf(jslog.LevelBasic, "command to %q failed: %v [%s %s]", d.path, err, user, ip)
		_ = jscommands.Ack(ctx, cmdColl, f.ID, false, err.Error())
		return
	}
	// acknowledge once a scan has run with the new value
	scan := time.Duration(res.Stats().TargetMs * float64(time.Millisecond))
	deadline := time.Now().Add(2*scan + 2*time.Second)
	for res.Scans() <= before+1 && time.Now().Before(deadline) && ctx.Err() == nil {
		time.Sleep(5 * time.Millisecond)
	}
	after := res.Scans()
	c.cmdApplied.Add(1)
	c.logf(jslog.LevelDetailed, "command %s := %v applied at scan %d [%s %s]", d.path, d.value, after, user, ip)
	if err := jscommands.Ack(ctx, cmdColl, f.ID, true, fmt.Sprintf("applied at scan %d", after)); err != nil {
		c.logf(jslog.LevelBasic, "command ack write: %v", err)
	}
	if d.pulse > 0 {
		pulse := max(d.pulse, 2*scan)
		go func() {
			t := time.NewTimer(pulse)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			c.mu.Lock()
			same := c.res == res
			c.mu.Unlock()
			if same {
				if err := res.Write(d.path, false, by); err != nil {
					c.logf(jslog.LevelBasic, "pulse reset of %q: %v", d.path, err)
				}
			}
		}()
	}
}
