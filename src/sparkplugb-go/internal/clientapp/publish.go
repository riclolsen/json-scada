/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Publishing: values are queued in order and written to realtimeData in
// batches by one goroutine per connection.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"sparkplugb-go/internal/drv"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsrtdata"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Causes of transmission (IEC 60870-5 numbers, as in the other drivers).
const (
	cotSpontaneous = "3"
	cotInterrogate = "20"
)

const (
	batchWait = 100 * time.Millisecond
	batchMax  = 1000
	// batchBytes is the most text of one batch: big values go in several.
	batchBytes = 16 << 20
	// queueMax is the queue length past which only the latest value of each
	// tag is kept (the database is down or too slow).
	queueMax = 100000
)

// Op is one realtimeData update.
type Op struct {
	ID   any
	Set  bson.M
	size int
}

// Sink receives the updates, in order: a tag may be more than once in a call.
// n is how many of them are settled, written or refused for good.
type Sink interface {
	Apply(ctx context.Context, ops []Op) (n int, err error)
}

// MongoSink is the realtimeData collection.
type MongoSink struct{ Coll *mongo.Collection }

// Apply implements Sink.
func (m MongoSink) Apply(ctx context.Context, ops []Op) (int, error) {
	models := make([]mongo.WriteModel, len(ops))
	for i, op := range ops {
		models[i] = mongo.NewUpdateOneModel().SetFilter(bson.M{"_id": op.ID}).SetUpdate(bson.M{"$set": op.Set})
	}
	_, err := m.Coll.BulkWrite(ctx, models, options.BulkWrite().SetOrdered(true))
	if err == nil {
		return len(ops), nil
	}
	var bwe mongo.BulkWriteException
	if errors.As(err, &bwe) && len(bwe.WriteErrors) > 0 {
		// this update is refused, not undelivered: go on after it
		return min(bwe.WriteErrors[0].Index+1, len(ops)), err
	}
	return 0, err
}

// binding is one supervised tag.
type binding struct {
	ID    any
	Tag   string
	Addr  string
	Type  string // realtimeData type, the asduAtSource
	key   string // the _id as text
	saved Value  // the last value received by an earlier run
}

type lastValue struct {
	b  *binding
	v  Value
	at time.Time // when it was received
}

type publisher struct {
	name       string
	originator string
	sink       Sink

	mu    sync.Mutex
	on    bool
	last  map[string]*lastValue // by binding key
	queue []Op
	wake  chan struct{}

	// gate holds the updates of the suppressed points, by _id (scangate.go).
	gate jsscan.Gate[string, Op]
	// returned are the points whose scan is on again with no value held.
	returned []string
}

func newPublisher(cfg Config, sink Sink) *publisher {
	p := &publisher{name: cfg.Name, originator: App.Name + "|" + drv.JSNumberString(cfg.ConnNumber), sink: sink,
		last: map[string]*lastValue{}, wake: make(chan struct{}, 1)}
	p.gate.Returned = func(k string, sent bool) { // called by Flush, with mu held
		if !sent {
			p.returned = append(p.returned, k)
		}
	}
	return p
}

// enable turns publishing on or off. Turning it off drops what is queued.
func (p *publisher) enable(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if on && !p.on {
		p.last = map[string]*lastValue{}
	}
	if !on {
		p.dropHeld()
		p.queue = nil
	}
	p.on = on
}

// put queues a value received at. An invalid value that says nothing is
// queued only when the tag is not invalid already.
func (p *publisher) put(b *binding, v Value, cot, message string, at time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.on {
		return
	}
	l := p.last[b.key]
	if v.Historical {
		if !v.noData {
			p.push(p.op(b, v, cot, message))
		}
		return
	}
	lost := v.noData
	if lost {
		prev := b.saved
		if l != nil {
			prev = l.v
		}
		v.Num, v.Str, v.JSON = prev.Num, prev.Str, prev.JSON
		v.Invalid = true
		if message == "" && l != nil && l.v.Invalid {
			l.at = at
			return
		}
	}
	p.last[b.key] = &lastValue{b: b, v: v, at: at}
	op := p.op(b, v, cot, message)
	if lost {
		// at once, and what was held must not make the point valid again
		p.gate.Drop(func(k string) bool { return k == b.key })
	} else if !p.gate.Pass(b.key, v.Num, op) {
		return
	}
	p.push(op)
}

// seenSince reports whether a value of the tag was received at or after t.
func (p *publisher) seenSince(b *binding, t time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	l := p.last[b.key]
	return l != nil && !l.at.Before(t)
}

func (p *publisher) op(b *binding, v Value, cot, message string) Op {
	origin := p.originator
	if message != "" {
		origin += "|" + message
	}
	extra := bson.M{"transientAtSource": false, "originator": origin, "valueJsonAtSource": v.JSON}
	if v.Historical { // for the historian, not for the live value
		extra["isHistorical"] = true
	}
	if v.Transient {
		extra["isNotForHistorical"] = true
	}
	sdu := jsrtdata.SourceDataUpdate{
		ValueAtSource:               v.Num,
		ValueStringAtSource:         v.Str,
		AsduAtSource:                b.Type,
		CauseOfTransmissionAtSource: cot,
		TimeTag:                     jsmongo.Now(),
		InvalidAtSource:             v.Invalid,
		Extra:                       extra,
	}.BSON()
	if !v.Time.IsZero() {
		sdu["timeTagAtSource"], sdu["timeTagAtSourceOk"] = bson.NewDateTimeFromTime(v.Time), v.TimeOK
	}
	return Op{ID: b.ID, Set: bson.M{"sourceDataUpdate": sdu}, size: len(v.Str) + len(v.JSON)}
}

// push queues an update (mu held).
func (p *publisher) push(op Op) {
	p.queue = append(p.queue, op)
	if len(p.queue) > queueMax {
		n := len(p.queue)
		p.queue = latestOnly(p.queue)
		jslog.Log(jslog.LevelBasic, "%s: database too slow, %d queued values dropped", p.name, n-len(p.queue))
	}
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// forget drops the last values of the tags not in keep.
func (p *publisher) forget(keep map[string]bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for k := range p.last {
		if !keep[k] {
			delete(p.last, k)
		}
	}
}

// latestOnly keeps the latest live value of each tag. The historical ones go,
// they must not take the place of a live one.
func latestOnly(q []Op) []Op {
	historical := func(op Op) bool {
		sdu, _ := op.Set["sourceDataUpdate"].(bson.M)
		return sdu["isHistorical"] == true
	}
	idx := make(map[string]int, len(q))
	for i, op := range q {
		if !historical(op) {
			idx[drv.AnyString(op.ID)] = i
		}
	}
	out := make([]Op, 0, len(idx))
	for i, op := range q {
		if n, ok := idx[drv.AnyString(op.ID)]; ok && n == i {
			out = append(out, op)
		}
	}
	return out
}

// take removes the next batch.
func (p *publisher) take() []Op {
	p.mu.Lock()
	defer p.mu.Unlock()
	n, size := 0, 0
	for ; n < len(p.queue) && n < batchMax; n++ {
		size += p.queue[n].size
		if n > 0 && size > batchBytes {
			break
		}
	}
	ops := p.queue[:n:n]
	p.queue = p.queue[n:]
	return ops
}

// drain writes what is queued. It reports false when the database failed; what
// was not written is then back in the queue.
func (p *publisher) drain(ctx context.Context) bool {
	for {
		ops := p.take()
		if len(ops) == 0 {
			return true
		}
		for len(ops) > 0 {
			wctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			n, err := p.sink.Apply(wctx, ops)
			cancel()
			ops = ops[n:]
			if err == nil {
				break
			}
			if n > 0 {
				jslog.Log(jslog.LevelBasic, "%s: update refused: %v", p.name, err)
				continue
			}
			jslog.Log(jslog.LevelBasic, "%s: realtimeData write error, will retry: %v", p.name, err)
			p.mu.Lock()
			if p.on {
				p.queue = append(ops, p.queue...)
			}
			p.mu.Unlock()
			return false
		}
	}
}

// run writes the queue until ctx ends, then once more within a short time.
func (p *publisher) run(ctx context.Context) {
	held := time.NewTicker(jsscan.FlushPeriod)
	defer held.Stop()
	for {
		select {
		case <-ctx.Done():
			fctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			p.drain(fctx)
			cancel()
			return
		case now := <-held.C:
			p.flushHeld(now)
			continue
		case <-p.wake:
		}
		wait := batchWait
		for sleepCtx(ctx, wait) {
			if p.drain(ctx) {
				break
			}
			wait = 2 * time.Second
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// underPath reports whether an address is below a path: Node1 is not Node10.
func underPath(addr, path string) bool {
	return strings.HasPrefix(addr, path) && len(addr) > len(path) && addr[len(path)] == '/'
}
