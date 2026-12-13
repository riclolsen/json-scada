/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package commands

import (
	"context"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"iec61131-go/internal/engine"
	"iec61131-go/internal/project"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Feedback variable suffixes a program may declare (BOOL) for a command output.
const (
	SuffixDelivered = "__Delivered"
	SuffixAck       = "__Ack"
	SuffixFailed    = "__Failed"
)

// FeedbackTimeout is how long the outcome of an issued command is followed.
var FeedbackTimeout = 30 * time.Second

// FeedbackPoll is how often a pending command document is read back.
var FeedbackPoll = 500 * time.Millisecond

// QueueSize bounds the commands waiting to be inserted.
const QueueSize = 256

var targetProjection = bson.M{
	"_id": 1, "tag": 1, "type": 1, "origin": 1, "commandBlocked": 1,
	"protocolSourceConnectionNumber": 1, "protocolSourceCommonAddress": 1, "protocolSourceObjectAddress": 1,
	"protocolSourceASDU": 1, "protocolSourceCommandDuration": 1, "protocolSourceCommandUseSBO": 1,
}

type target struct {
	spec  project.CommandOutput
	doc   bson.M // the command tag; nil when not found or not a command tag
	prev  any
	seen  bool
	last  time.Time
	issue string // why the target cannot be commanded, "" when it can
	// gen counts the commands issued; only the latest one drives the
	// feedback. Shared by the targets of the same output across reloads.
	gen *atomic.Uint64
}

type job struct {
	t     *target
	value float64
	str   string
}

// OutStats are the counters of issued commands.
type OutStats struct {
	Issued, Refused, Dropped, Acked, Failed uint64
}

// Outbound issues the commands of a connection's commandOutputs.
type Outbound struct {
	Cmd        *mongo.Collection
	RT         *mongo.Collection
	Originator string // IEC61131|<conn>
	// Allowed gates every issue: allowPlcCommands, active node, run mode.
	Allowed func() bool
	// Write sets a feedback variable; HasVar says whether the program declares it.
	Write  func(path string, v any) error
	HasVar func(name string) bool

	mu      sync.Mutex
	targets []*target
	queue   chan job
	stats   struct{ issued, refused, dropped, acked, failed atomic.Uint64 }
}

// Stats returns the counters.
func (o *Outbound) Stats() OutStats {
	return OutStats{o.stats.issued.Load(), o.stats.refused.Load(), o.stats.dropped.Load(), o.stats.acked.Load(), o.stats.failed.Load()}
}

// SetTargets resolves the command tags of specs. Unresolved targets are kept
// (and logged) so a tag created later is picked up by the next reload.
func (o *Outbound) SetTargets(ctx context.Context, specs []project.CommandOutput) {
	names := make([]string, 0, len(specs))
	for _, s := range specs {
		names = append(names, s.CommandTag)
	}
	docs := map[string]bson.M{}
	lookupFailed := false
	if len(names) > 0 {
		fctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		cur, err := o.RT.Find(fctx, bson.M{"tag": bson.M{"$in": names}}, options.Find().SetProjection(targetProjection))
		if err == nil {
			for cur.Next(fctx) {
				var d bson.M
				if cur.Decode(&d) == nil {
					docs[jsmongo.GetString(d, "tag", "")] = d
				}
			}
			err = cur.Err()
			cur.Close(fctx)
		}
		cancel()
		if err != nil {
			// keep what the targets resolved to; the next reload retries
			lookupFailed = true
			jslog.Log(jslog.LevelBasic, "%s: command outputs - tag lookup error: %v", o.Originator, err)
		}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	old := map[string]*target{}
	for _, t := range o.targets {
		old[t.spec.Variable+"|"+t.spec.CommandTag] = t
	}
	var ts []*target
	for _, s := range specs {
		t := &target{spec: s, gen: new(atomic.Uint64)}
		prev, had := old[s.Variable+"|"+s.CommandTag]
		if had {
			t.prev, t.seen, t.last, t.gen = prev.prev, prev.seen, prev.last, prev.gen
		}
		if lookupFailed && had {
			t.doc, t.issue = prev.doc, prev.issue
			ts = append(ts, t)
			continue
		}
		d := docs[s.CommandTag]
		switch {
		case d == nil:
			t.issue = "command tag not found"
		case jsmongo.GetString(d, "origin", "") != "command":
			t.issue = "tag is not a command tag (origin must be \"command\")"
		default:
			t.doc = d
		}
		if t.issue != "" {
			jslog.Log(jslog.LevelBasic, "%s: command output %s -> %s: %s", o.Originator, s.Variable, s.CommandTag, t.issue)
		}
		ts = append(ts, t)
	}
	o.targets = ts
}

// OnScan looks at every command output variable after a scan and queues the
// commands their edges or changes call for. It runs on the scan goroutine,
// so it never blocks: a full queue drops the command (counted).
func (o *Outbound) OnScan(read func(path string) (any, bool)) {
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now()
	for _, t := range o.targets {
		v, ok := read(t.spec.Variable)
		if !ok {
			continue
		}
		fire := false
		if t.seen {
			switch t.spec.Mode {
			case project.ModeChange:
				fire = !sameValue(v, t.prev)
			default: // rising edge
				fire = truthy(v) && !truthy(t.prev)
			}
		}
		t.prev, t.seen = v, true
		if !fire {
			continue
		}
		if t.doc == nil || (o.Allowed != nil && !o.Allowed()) {
			o.stats.refused.Add(1)
			continue
		}
		if t.spec.MinIntervalMs > 0 && !t.last.IsZero() && now.Sub(t.last) < time.Duration(t.spec.MinIntervalMs*float64(time.Millisecond)) {
			o.stats.refused.Add(1)
			continue
		}
		j := job{t: t}
		switch {
		case t.spec.Value != nil:
			j.value = *t.spec.Value
		case t.spec.Mode == project.ModeChange:
			p := engine.Publish(v)
			j.value, j.str = p.Value, p.ValueString
		default:
			j.value = 1
		}
		if j.str == "" {
			j.str = strconv.FormatFloat(j.value, 'g', -1, 64)
		}
		select {
		case o.queue <- j:
			t.last = now
		default:
			o.stats.dropped.Add(1)
		}
	}
}

// Run inserts the queued commands and follows their outcome until ctx ends.
func (o *Outbound) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case j := <-o.queue:
			o.issue(ctx, j)
		}
	}
}

// Init prepares the queue; call before OnScan or Run.
func (o *Outbound) Init() {
	if o.queue == nil {
		o.queue = make(chan job, QueueSize)
	}
}

func (o *Outbound) feedback(t *target, suffix string, v bool) {
	name := t.spec.Variable + suffix
	if strings.ContainsAny(t.spec.Variable, ".[") || o.HasVar == nil || o.Write == nil || !o.HasVar(name) {
		return
	}
	_ = o.Write(name, v)
}

func (o *Outbound) issue(ctx context.Context, j job) {
	// the node may have lost the active role, left run mode or had
	// allowPlcCommands disabled since the command was queued
	if o.Allowed != nil && !o.Allowed() {
		o.stats.refused.Add(1)
		return
	}
	d := j.t.doc
	if jsmongo.GetBool(d, "commandBlocked", false) {
		o.stats.refused.Add(1)
		jslog.Log(jslog.LevelBasic, "%s: command to %s refused: command blocked", o.Originator, jsmongo.GetString(d, "tag", ""))
		o.feedback(j.t, SuffixFailed, true)
		return
	}
	doc := bson.M{
		"protocolSourceConnectionNumber": jsmongo.GetDouble(d, "protocolSourceConnectionNumber", 0),
		"protocolSourceCommandDuration":  jsmongo.GetDouble(d, "protocolSourceCommandDuration", 0),
		"protocolSourceCommandUseSBO":    jsmongo.GetBool(d, "protocolSourceCommandUseSBO", false),
		"pointKey":                       d["_id"],
		"tag":                            jsmongo.GetString(d, "tag", ""),
		"timeTag":                        time.Now(),
		"value":                          j.value,
		"valueString":                    j.str,
		"originatorUserName":             o.Originator,
		"originatorIpAddress":            hostName(),
	}
	// numeric addressing is stored as doubles, other addressing as given,
	// the way the HMI queues commands
	for _, k := range []string{"protocolSourceCommonAddress", "protocolSourceObjectAddress", "protocolSourceASDU"} {
		doc[k] = addressing(d[k])
	}
	ictx, cancel := context.WithTimeout(ctx, 5*time.Second)
	res, err := o.Cmd.InsertOne(ictx, doc)
	cancel()
	if err != nil {
		o.stats.failed.Add(1)
		jslog.Log(jslog.LevelBasic, "%s: command to %s not queued: %v", o.Originator, doc["tag"], err)
		o.feedback(j.t, SuffixFailed, true)
		return
	}
	o.stats.issued.Add(1)
	jslog.Log(jslog.LevelDetailed, "%s: command queued to %s value %s", o.Originator, doc["tag"], j.str)
	gen := j.t.gen.Add(1)
	o.feedback(j.t, SuffixDelivered, false)
	o.feedback(j.t, SuffixAck, false)
	o.feedback(j.t, SuffixFailed, false)
	// follow the outcome aside, so the next command is not held behind it
	go o.follow(ctx, j.t, gen, res.InsertedID, doc["tag"])
}

// follow polls the outcome of an inserted command and sets the feedback
// variables while it is still the latest command of its target.
func (o *Outbound) follow(ctx context.Context, t *target, gen uint64, id any, tag any) {
	fb := func(suffix string, v bool) {
		if t.gen.Load() == gen {
			o.feedback(t, suffix, v)
		}
	}
	deadline := time.Now().Add(FeedbackTimeout)
	for time.Now().Before(deadline) {
		sleep(ctx, FeedbackPoll)
		if ctx.Err() != nil {
			return
		}
		var got bson.M
		fctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := o.Cmd.FindOne(fctx, bson.M{"_id": id}).Decode(&got)
		cancel()
		if err != nil {
			continue
		}
		if reason := jsmongo.GetString(got, "cancelReason", ""); reason != "" {
			o.stats.failed.Add(1)
			fb(SuffixFailed, true)
			jslog.Log(jslog.LevelDetailed, "%s: command to %s cancelled: %s", o.Originator, tag, reason)
			return
		}
		if jsmongo.GetBool(got, "delivered", false) {
			fb(SuffixDelivered, true)
		}
		if _, has := got["ack"]; has {
			if jsmongo.GetBool(got, "ack", false) {
				o.stats.acked.Add(1)
				fb(SuffixAck, true)
			} else {
				o.stats.failed.Add(1)
				fb(SuffixFailed, true)
			}
			return
		}
	}
	o.stats.failed.Add(1)
	fb(SuffixFailed, true)
	jslog.Log(jslog.LevelDetailed, "%s: command to %s: no outcome in %v", o.Originator, tag, FeedbackTimeout)
}

func addressing(v any) any {
	switch t := v.(type) {
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(t), 64); err == nil && strings.TrimSpace(t) != "" {
			return f
		}
		return t
	case int32:
		return float64(t)
	case int64:
		return float64(t)
	case nil:
		return ""
	}
	return v
}

func truthy(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case nil:
		return false
	case string:
		return t != "" && t != "0" && !strings.EqualFold(t, "false")
	}
	p := engine.Publish(v)
	return p.Value != 0 && !math.IsNaN(p.Value)
}

func sameValue(a, b any) bool {
	pa, pb := engine.Publish(a), engine.Publish(b)
	return pa.ValueString == pb.ValueString
}

var hostOnce sync.Once
var host string

func hostName() string {
	hostOnce.Do(func() { host, _ = os.Hostname() })
	return host
}
