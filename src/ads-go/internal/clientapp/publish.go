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
	"sync"
	"sync/atomic"
	"time"

	"ads-go/internal/drv"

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
	// queueMax is the queue length past which only the latest value of each
	// tag is kept (the database is down or too slow).
	queueMax = 100000
)

// Op is one realtimeData update.
type Op struct {
	ID  any
	Set bson.M
	key string // of the binding that read it
}

// Sink receives the updates. The ids of one call are all different.
type Sink interface {
	Apply(ctx context.Context, ops []Op) error
}

// MongoSink is the realtimeData collection.
type MongoSink struct{ Coll *mongo.Collection }

// Apply implements Sink.
func (m MongoSink) Apply(ctx context.Context, ops []Op) error {
	models := make([]mongo.WriteModel, len(ops))
	for i, op := range ops {
		models[i] = mongo.NewUpdateOneModel().SetFilter(bson.M{"_id": op.ID}).SetUpdate(bson.M{"$set": op.Set})
	}
	_, err := m.Coll.BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false))
	return err
}

type lastValue struct {
	v    Value
	asdu string
	seq  uint64
	set  bool
}

type publisher struct {
	name       string
	originator string
	sink       Sink

	mu   sync.Mutex
	on   bool
	last map[string]*lastValue // by binding key
	// live has the _id of each current binding, by key; nil before the first.
	live  map[string]string
	queue []Op
	wake  chan struct{}

	// gate holds the updates of the suppressed points, by _id (scangate.go).
	gate jsscan.Gate[string, Op]
	// rebind is called when the scan of a point is on again.
	rebind   func()
	returned atomic.Bool
}

func newPublisher(cfg Config, sink Sink) *publisher {
	p := &publisher{name: cfg.Name, originator: App.Name + "|" + drv.JSNumberString(cfg.ConnNumber), sink: sink,
		last: map[string]*lastValue{}, wake: make(chan struct{}, 1), rebind: func() {}}
	p.gate.Returned = func(string, bool) { p.returned.Store(true) }
	return p
}

// enable turns publishing on or off (a connection kept running on the
// inactive node does not write). Turning it on forgets the last values.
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

func (p *publisher) enabled() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.on
}

// put queues a value acquired at seq when it differs from the last one, or
// always with force. A value older than the last one is dropped.
func (p *publisher) put(b *binding, asdu string, v Value, cot string, force bool, seq uint64) {
	p.putAt(b, asdu, v, cot, force, seq, time.Time{})
}

// putAt is put with the time of the value at the source, when known.
func (p *publisher) putAt(b *binding, asdu string, v Value, cot string, force bool, seq uint64, at time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.on || p.obsolete(b.key) {
		return // a read of a binding that is no more says nothing of the tag
	}
	l := p.last[b.key]
	if l == nil {
		l = &lastValue{}
		p.last[b.key] = l
	}
	if l.set && seq < l.seq {
		return
	}
	lost := v.noData
	if lost {
		v = Value{Num: l.v.Num, Str: l.v.Str, JSON: l.v.JSON, Invalid: true, NotTopical: v.NotTopical}
	}
	if l.set && l.v == v && l.asdu == asdu && !force {
		l.seq = seq
		return
	}
	l.v, l.asdu, l.seq, l.set = v, asdu, seq, true
	sdu := jsrtdata.SourceDataUpdate{
		ValueAtSource:               v.Num,
		ValueStringAtSource:         v.Str,
		AsduAtSource:                asdu,
		CauseOfTransmissionAtSource: cot,
		TimeTag:                     jsmongo.Now(),
		InvalidAtSource:             v.Invalid,
		NotTopicalAtSource:          v.NotTopical,
		Extra:                       bson.M{"transientAtSource": false, "originator": p.originator},
	}
	if v.JSON != "" {
		sdu.Extra["valueJsonAtSource"] = v.JSON
	}
	if !at.IsZero() {
		sdu.TimeTagAtSource, sdu.TimeTagAtSourceOk = at, true
	}
	op, key := Op{ID: b.ID, Set: bson.M{"sourceDataUpdate": sdu.BSON()}, key: b.key}, drv.AnyString(b.ID)
	if lost {
		// at once, and what was held must not make the point valid again
		p.gate.Drop(func(k string) bool { return k == key })
	} else if !p.gate.Pass(key, v.Num, op) {
		return
	}
	p.push(op)
}

// push queues an update (mu held).
func (p *publisher) push(op Op) {
	if p.obsolete(op.key) {
		return // held back by the suppression until its binding was gone
	}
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

// obsolete reports a key that is of no current binding (mu held).
func (p *publisher) obsolete(key string) bool {
	_, ok := p.live[key]
	return p.live != nil && !ok
}

// bind makes keep the current bindings: what the others have read, and is not
// yet written, is dropped.
func (p *publisher) bind(keep map[string]*binding) {
	p.mu.Lock()
	defer p.mu.Unlock()
	gone := map[string]bool{}
	for k, id := range p.live {
		if keep[k] == nil {
			gone[id] = true
		}
	}
	p.live = make(map[string]string, len(keep))
	for k, b := range keep {
		p.live[k] = drv.AnyString(b.ID)
	}
	if len(gone) > 0 {
		p.gate.Drop(func(id string) bool { return gone[id] })
	}
	p.queue = p.current(p.queue)
	for k := range p.last {
		if keep[k] == nil {
			delete(p.last, k)
		}
	}
}

// current is the updates of current bindings (mu held).
func (p *publisher) current(q []Op) []Op {
	out := make([]Op, 0, len(q))
	for _, op := range q {
		if !p.obsolete(op.key) {
			out = append(out, op)
		}
	}
	return out
}

func latestOnly(q []Op) []Op {
	idx := make(map[any]int, len(q))
	for i, op := range q {
		idx[drv.AnyString(op.ID)] = i
	}
	out := make([]Op, 0, len(idx))
	for i, op := range q {
		if idx[drv.AnyString(op.ID)] == i {
			out = append(out, op)
		}
	}
	return out
}

// take removes the next batch: up to batchMax updates of different tags.
func (p *publisher) take() []Op {
	p.mu.Lock()
	defer p.mu.Unlock()
	seen := map[string]bool{}
	n := 0
	for ; n < len(p.queue) && n < batchMax; n++ {
		id := drv.AnyString(p.queue[n].ID)
		if seen[id] {
			break
		}
		seen[id] = true
	}
	ops := p.queue[:n:n]
	p.queue = p.queue[n:]
	return ops
}

// drain writes what is queued. It reports false when the database failed; the
// batch is then back in the queue.
func (p *publisher) drain(ctx context.Context) bool {
	for {
		ops := p.take()
		if len(ops) == 0 {
			return true
		}
		wctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		err := p.sink.Apply(wctx, ops)
		cancel()
		if err == nil {
			continue
		}
		var bwe mongo.BulkWriteException
		if errors.As(err, &bwe) && len(bwe.WriteErrors) > 0 {
			// these updates are refused, not undelivered: sending them again does not help
			jslog.Log(jslog.LevelBasic, "%s: %d of %d updates refused: %v", p.name, len(bwe.WriteErrors), len(ops), bwe.WriteErrors[0].Message)
			continue
		}
		jslog.Log(jslog.LevelBasic, "%s: realtimeData write error, will retry: %v", p.name, err)
		p.mu.Lock()
		if p.on {
			p.queue = append(p.current(ops), p.queue...)
		}
		p.mu.Unlock()
		return false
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
			if p.returned.Swap(false) {
				p.rebind()
			}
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
