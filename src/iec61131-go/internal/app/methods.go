/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"iec61131-go/internal/engine"
	"iec61131-go/internal/project"

	"github.com/riclolsen/json-scada/src/go-common/jscommands"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Refusal reasons of method commands.
const (
	ReasonUnknownMethod  = "unknown method"
	ReasonMethodBusy     = "method busy"
	ReasonMethodNotReset = "method not reset (done or error still TRUE)"
)

// Results of method commands (resultDescription; a timeout or error is a
// negative acknowledgement).
const (
	ResultMethodTimeout    = "timeout"
	ResultMethodRedeployed = "project redeployed"
	ResultMethodStopped    = "PLC stopped"
)

// methodPoll is how often a running method's done and error are read.
var methodPoll = 10 * time.Millisecond

func findMethod(p *project.Project, name string) *project.Method {
	for i := range p.Methods {
		if strings.EqualFold(p.Methods[i].Name, name) {
			return &p.Methods[i]
		}
	}
	return nil
}

// methodArgs turns a command into argument writes: valueString holding a
// JSON object sets the arguments it names; otherwise the command value (or
// valueString, for a STRING) sets the first argument.
func methodArgs(m *project.Method, f jscommands.Fields, doc bson.M, a *engine.Analysis) ([]string, []any, string) {
	var paths []string
	var vals []any
	set := func(arg string, raw any) string {
		v, ok := a.Var(arg)
		if !ok {
			return ReasonUnknownMethod
		}
		val, err := engine.CoerceKind(v.Kind, v.Bits, raw)
		if errors.Is(err, engine.ErrClamped) {
			return fmt.Sprintf("%s: %s: out of range", ReasonBadValue, arg)
		}
		if err != nil {
			return fmt.Sprintf("%s: %s: %v", ReasonBadValue, arg, err)
		}
		paths, vals = append(paths, v.Name), append(vals, val)
		return ""
	}
	_, hasString := doc["valueString"]
	if js := strings.TrimSpace(f.ValueString); hasString && strings.HasPrefix(js, "{") {
		var obj map[string]any
		if err := json.Unmarshal([]byte(js), &obj); err != nil {
			return nil, nil, ReasonBadValue + ": arguments are not a JSON object"
		}
		for k, raw := range obj {
			arg := ""
			for _, x := range m.Args {
				if strings.EqualFold(x, k) {
					arg = x
				}
			}
			if arg == "" {
				return nil, nil, fmt.Sprintf("%s: unknown argument %q", ReasonBadValue, k)
			}
			if r := set(arg, raw); r != "" {
				return nil, nil, r
			}
		}
		return paths, vals, ""
	}
	if len(m.Args) == 0 {
		return nil, nil, ""
	}
	var raw any = f.Value
	if v, ok := a.Var(m.Args[0]); ok && v.Kind == engine.KindString && hasString {
		raw = f.ValueString
	}
	if r := set(m.Args[0], raw); r != "" {
		return nil, nil, r
	}
	return paths, vals, ""
}

func readBool(res *engine.Resource, name string) bool {
	if name == "" {
		return false
	}
	v, _ := res.Read(name)
	b, _ := v.(bool)
	return b
}

// handleMethod starts a method: refused unless the PLC runs the project,
// the method is idle and reset, and the arguments fit their types; then the
// arguments and execute are written in one update and the outcome is
// followed in its own goroutine, so other commands are not held up.
func (c *Connection) handleMethod(ctx context.Context, doc bson.M, f jscommands.Fields, cfg Config, res *engine.Resource) {
	name := strings.TrimPrefix(strings.TrimSpace(f.Address), project.MethodAddressPrefix)
	reason := baseRefusal(f, cfg, res)
	var m *project.Method
	var paths []string
	var vals []any
	if reason == "" {
		if m = findMethod(res.Analysis().Project, name); m == nil {
			reason = ReasonUnknownMethod
		}
	}
	if reason == "" {
		paths, vals, reason = methodArgs(m, f, doc, res.Analysis())
	}
	key := strings.ToLower(name)
	if reason == "" {
		c.mu.Lock()
		switch {
		case c.methodBusy[key], readBool(res, m.Execute), readBool(res, m.Busy):
			reason = ReasonMethodBusy
		case readBool(res, m.Done), readBool(res, m.Error):
			reason = ReasonMethodNotReset
		default:
			if c.methodBusy == nil {
				c.methodBusy = map[string]bool{}
			}
			c.methodBusy[key] = true
		}
		c.mu.Unlock()
	}
	if reason != "" {
		c.refuse(ctx, doc, f, reason)
		return
	}
	exec, _ := res.Analysis().Var(m.Execute)
	by := commandBy(doc)
	if err := res.WriteAll(append(paths, exec.Name), append(vals, true), by); err != nil {
		// the writes are not atomic: execute may be set although an
		// argument failed, and nothing would reset it
		_ = res.Write(exec.Name, false, by)
		c.endMethod(key)
		c.cmdRejected.Add(1)
		c.logf(jslog.LevelBasic, "method %s failed to start: %v", m.Name, err)
		_ = jscommands.Ack(ctx, c.env.DB.Collection(jsmongo.CommandsQueueCollectionName), f.ID, false, err.Error())
		return
	}
	c.logf(jslog.LevelDetailed, "method %s started %v [%s]", m.Name, vals, by)
	go c.followMethod(ctx, res, *m, exec.Name, f, by, res.Scans())
}

func (c *Connection) endMethod(key string) {
	c.mu.Lock()
	delete(c.methodBusy, key)
	c.mu.Unlock()
}

// followMethod waits for the method's outcome, acknowledges the command and
// resets execute. Without a done variable the method is a one-shot: it is
// acknowledged once a scan has run with execute set.
func (c *Connection) followMethod(ctx context.Context, res *engine.Resource, m project.Method, exec string,
	f jscommands.Fields, by string, startScan uint64) {
	key := strings.ToLower(m.Name)
	defer c.endMethod(key)
	cmdColl := c.env.DB.Collection(jsmongo.CommandsQueueCollectionName)
	scan := time.Duration(res.Stats().TargetMs * float64(time.Millisecond))
	timeout := time.Duration(m.TimeoutMs * float64(time.Millisecond))
	if m.Done == "" {
		timeout = min(timeout, 2*scan+2*time.Second)
	}
	deadline := time.Now().Add(timeout)

	ok, result := false, ResultMethodTimeout
	for ctx.Err() == nil {
		c.mu.Lock()
		same := c.res == res
		c.mu.Unlock()
		if !same {
			result = ResultMethodRedeployed
			break
		}
		if !c.running() {
			result = ResultMethodStopped
			break
		}
		if res.Scans() > startScan+1 { // a scan has seen execute
			if m.Done == "" {
				ok, result = true, fmt.Sprintf("executed at scan %d", res.Scans())
				break
			}
			if readBool(res, m.Error) {
				result = "error"
				if m.ErrorID != "" {
					if v, found := res.Read(m.ErrorID); found {
						result = fmt.Sprintf("error %v", v)
					}
				}
				break
			}
			if readBool(res, m.Done) {
				ok, result = true, fmt.Sprintf("done at scan %d", res.Scans())
				break
			}
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(methodPoll)
	}
	if ctx.Err() != nil {
		return
	}
	c.mu.Lock()
	same := c.res == res
	c.mu.Unlock()
	if same {
		if err := res.Write(exec, false, by); err != nil {
			c.logf(jslog.LevelBasic, "method %s: execute reset: %v", m.Name, err)
		}
	}
	if ok {
		c.cmdApplied.Add(1)
	} else {
		c.cmdRejected.Add(1)
	}
	c.logf(jslog.LevelDetailed, "method %s: %s [%s]", m.Name, result, by)
	actx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := jscommands.Ack(actx, cmdColl, f.ID, ok, result); err != nil {
		c.logf(jslog.LevelBasic, "method %s: ack write: %v", m.Name, err)
	}
}
