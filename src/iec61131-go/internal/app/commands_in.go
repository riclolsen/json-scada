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
	"iec61131-go/internal/project"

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
	if r := baseRefusal(f, cfg, res); r != "" {
		return decision{reason: r}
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

// baseRefusal checks what every command needs: not expired, commands
// enabled, PLC in run with a project running, no SBO.
func baseRefusal(f jscommands.Fields, cfg Config, res *engine.Resource) string {
	switch {
	case f.Expired(jscommands.DefaultExpiry):
		return ReasonExpired
	case !cfg.CommandsEnabled, !cfg.Enabled:
		return ReasonDisabled
	case cfg.RunMode != ModeRun:
		return ReasonStopped
	case res == nil:
		return ReasonNotRunning
	case f.UseSBO:
		return ReasonSBO
	}
	return ""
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

// refuse cancels a command with reason, counting it and writing a
// (throttled) cmd.rejected security event.
func (c *Connection) refuse(ctx context.Context, doc bson.M, f jscommands.Fields, reason string) {
	user := jsmongo.GetString(doc, "originatorUserName", "")
	ip := jsmongo.GetString(doc, "originatorIpAddress", "")
	c.cmdRejected.Add(1)
	c.logf(jslog.LevelBasic, "command to %q refused: %s [%s %s]", f.Address, reason, user, ip)
	if err := jscommands.Cancel(ctx, c.env.DB.Collection(jsmongo.CommandsQueueCollectionName), f.ID, reason); err != nil {
		c.logf(jslog.LevelBasic, "command cancel write: %v", err)
	}
	if ok, n := c.rejThrottle.Allow(f.Address+"|"+reason, time.Now()); ok {
		c.env.SecEvents.Emit(c.origin, jssecevents.Event{Kind: "cmd.rejected", Category: "control", Severity: "notice",
			Action: "rejected", Source: "driver", Protocol: "iec61131", Role: "server", ObjectRef: f.Address,
			Tag: jsmongo.GetString(doc, "tag", ""), Value: fmt.Sprint(f.Value), Detail: reason, Count: n,
			Fields: bson.M{"originatorUserName": user, "originatorIpAddress": ip}})
	}
}

// commandBy is the writer recorded with the values a command sets.
func commandBy(doc bson.M) string {
	by := "user:" + jsmongo.GetString(doc, "originatorUserName", "")
	if ip := jsmongo.GetString(doc, "originatorIpAddress", ""); ip != "" {
		by += "@" + ip
	}
	return by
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

	if strings.HasPrefix(strings.TrimSpace(f.Address), project.MethodAddressPrefix) {
		c.handleMethod(ctx, doc, f, cfg, res)
		return
	}
	d := validate(f, doc, cfg, res, setpoints)
	if d.reason != "" {
		c.refuse(ctx, doc, f, d.reason)
		return
	}

	before := res.Scans()
	by := commandBy(doc)
	if err := res.Write(d.path, d.value, by); err != nil {
		c.cmdRejected.Add(1)
		c.logf(jslog.LevelBasic, "command to %q failed: %v [%s %s]", d.path, err, user, ip)
		_ = jscommands.Ack(ctx, cmdColl, f.ID, false, err.Error())
		return
	}
	// the writes stay in arrival order; the acknowledgement waits aside
	go c.confirmWrite(ctx, res, d, f, by, before, user, ip)
}

// Results of a written command that no scan confirmed.
const (
	ResultNoScanRedeployed = "written, but the project was redeployed before a scan ran"
	ResultNoScanStopped    = "written, but the PLC stopped before a scan ran"
	ResultNoScanTimeout    = "written, but no scan ran in time"
)

// confirmWrite acknowledges a written command once a scan has run with the
// new value, negatively when none did (stopped, redeployed or too slow),
// then ends a pulse.
func (c *Connection) confirmWrite(ctx context.Context, res *engine.Resource, d decision, f jscommands.Fields, by string, before uint64, user, ip string) {
	cmdColl := c.env.DB.Collection(jsmongo.CommandsQueueCollectionName)
	scan := time.Duration(res.Stats().TargetMs * float64(time.Millisecond))
	deadline := time.Now().Add(2*scan + 2*time.Second)
	same := func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.res == res
	}
	ok, result := false, ResultNoScanTimeout
	for ctx.Err() == nil {
		if res.Scans() > before+1 {
			ok, result = true, fmt.Sprintf("applied at scan %d", res.Scans())
			break
		}
		if !same() {
			result = ResultNoScanRedeployed
			break
		}
		if !c.running() {
			result = ResultNoScanStopped
			break
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if ctx.Err() != nil {
		return
	}
	if ok {
		c.cmdApplied.Add(1)
		c.logf(jslog.LevelDetailed, "command %s := %v %s [%s %s]", d.path, d.value, result, user, ip)
	} else {
		c.cmdRejected.Add(1)
		c.logf(jslog.LevelBasic, "command %s := %v %s [%s %s]", d.path, d.value, result, user, ip)
	}
	actx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := jscommands.Ack(actx, cmdColl, f.ID, ok, result); err != nil {
		c.logf(jslog.LevelBasic, "command ack write: %v", err)
	}
	cancel()
	if d.pulse <= 0 {
		return
	}
	t := time.NewTimer(max(d.pulse, 2*scan))
	defer t.Stop()
	select {
	case <-ctx.Done():
		return
	case <-t.C:
	}
	if same() {
		if err := res.Write(d.path, false, by); err != nil {
			c.logf(jslog.LevelBasic, "pulse reset of %q: %v", d.path, err)
		}
	}
}
