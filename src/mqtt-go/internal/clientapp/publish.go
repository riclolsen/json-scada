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

	"mqtt-go/internal/drv"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsrtdata"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// cotSpontaneous is the cause of transmission of the values (IEC 60870-5
// number, as in the other drivers).
const cotSpontaneous = "3"

const (
	batchWait = 100 * time.Millisecond
	batchMax  = 1000
	// batchBytes is the most text of one batch: big values go in several.
	batchBytes = 16 << 20
	// queueMax is the queue length past which only the latest value of each
	// tag is kept (the database is down or too slow).
	queueMax = 100000
	// queueMaxBytes is the same for the text of the queued values. When those
	// are still too much the oldest ones are dropped.
	queueMaxBytes = 256 << 20
	// maxValue is the longest value stored, with its JSON. The point keeps it
	// twice, and a MongoDB document has at most 16 MiB.
	maxValue = 7 << 20
)

// Value is a value received for a tag.
type Value struct {
	Type    string // type of the tag created for it
	Num     float64
	Str     string
	JSON    string
	Asdu    string // asduAtSource
	Cot     string // causeOfTransmissionAtSource, spontaneous when empty
	Time    time.Time
	TimeOK  bool // Time is of the source
	Invalid bool
}

func (v Value) size() int { return len(v.Str) + len(v.JSON) }

// Op is one realtimeData update.
type Op struct {
	ID   any
	Set  bson.M
	b    *binding
	size int
}

// Sink receives the updates, in order: a tag may be more than once in a call.
// n is how many of them are settled, written or refused for good.
type Sink interface {
	Apply(ctx context.Context, ops []Op) (n int, err error)
}

// MongoSink is the realtimeData collection.
type MongoSink struct{ Coll *mongo.Collection }

// Apply implements Sink. The filter is only the _id, which MongoDB updates about
// four times faster: the values of a tag that moved are dropped before
// (binding.gone).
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
	ID   any
	Tag  string
	Addr string
	key  string // the _id as text
	// gone is set when the tag has another address, or was removed.
	gone atomic.Bool
}

type lastValue struct {
	b *binding
	v Value
}

type publisher struct {
	name       string
	originator string
	sink       Sink
	// refresh reads the tags again. Used after a failure to write: they may
	// have changed while the database could not be reached.
	refresh func(ctx context.Context) error
	failed  bool // the last write failed (of the goroutine of run)

	mu    sync.Mutex
	on    bool
	last  map[string]*lastValue // by binding key
	queue []Op
	bytes int // text of queue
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
		p.queue, p.bytes = nil, 0
	}
	p.on = on
}

// put queues a value.
func (p *publisher) put(b *binding, v Value) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.on {
		return
	}
	p.last[b.key] = &lastValue{b: b, v: v}
	if op := p.op(b, v); p.gate.Pass(b.key, v.Num, op) {
		p.push(op)
	}
}

func (p *publisher) op(b *binding, v Value) Op {
	cot := v.Cot
	if cot == "" {
		cot = cotSpontaneous
	}
	sdu := jsrtdata.SourceDataUpdate{
		ValueAtSource:               v.Num,
		ValueStringAtSource:         v.Str,
		AsduAtSource:                v.Asdu,
		CauseOfTransmissionAtSource: cot,
		TimeTag:                     jsmongo.Now(),
		InvalidAtSource:             v.Invalid,
		Extra:                       bson.M{"transientAtSource": false, "originator": p.originator, "valueJsonAtSource": v.JSON},
	}.BSON()
	if !v.Time.IsZero() {
		sdu["timeTagAtSource"], sdu["timeTagAtSourceOk"] = bson.NewDateTimeFromTime(v.Time), v.TimeOK
	}
	return Op{ID: b.ID, Set: bson.M{"sourceDataUpdate": sdu}, b: b, size: v.size()}
}

// push queues an update (mu held).
func (p *publisher) push(op Op) {
	if op.b.gone.Load() {
		return // it was held since before
	}
	p.queue = append(p.queue, op)
	p.bytes += op.size
	if len(p.queue) > queueMax || p.bytes > queueMaxBytes {
		p.trim()
	}
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// trim shortens the queue (mu held). The newest value always stays.
func (p *publisher) trim() {
	n := len(p.queue)
	p.queue, p.bytes = latestOnly(p.queue), 0
	for _, op := range p.queue {
		p.bytes += op.size
	}
	if p.bytes > queueMaxBytes/2 { // half, not to come here with each value
		i := 0
		for ; i < len(p.queue)-1 && p.bytes > queueMaxBytes/2; i++ {
			p.bytes -= p.queue[i].size
		}
		p.queue = append([]Op{}, p.queue[i:]...)
	}
	jslog.Log(jslog.LevelBasic, "%s: database too slow, %d queued values dropped", p.name, n-len(p.queue))
}

// forget drops the last values of the tags that are gone.
func (p *publisher) forget() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for k, l := range p.last {
		if l.b.gone.Load() {
			delete(p.last, k)
		}
	}
}

// latestOnly keeps the latest value of each tag.
func latestOnly(q []Op) []Op {
	idx := make(map[string]int, len(q))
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

// take removes the next batch, without the values of the tags that are gone.
func (p *publisher) take() (ops []Op) {
	p.mu.Lock()
	defer p.mu.Unlock()
	n, size := 0, 0
	for ; n < len(p.queue) && len(ops) < batchMax; n++ {
		op := p.queue[n]
		if !op.b.gone.Load() {
			if len(ops) > 0 && size+op.size > batchBytes {
				break
			}
			size += op.size
			ops = append(ops, op)
		}
		p.bytes -= op.size
	}
	p.queue = p.queue[n:]
	return ops
}

// write writes what is queued. After a failure the tags are read again first.
func (p *publisher) write(ctx context.Context) bool {
	if p.failed && p.refresh != nil {
		if err := p.refresh(ctx); err != nil {
			jslog.Log(jslog.LevelDetailed, "%s: tags not read, will retry: %v", p.name, err)
			return false
		}
	}
	p.failed = !p.drain(ctx)
	return !p.failed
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
				for _, op := range ops {
					p.bytes += op.size
				}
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
			p.write(fctx)
			cancel()
			return
		case now := <-held.C:
			p.flushHeld(now)
			continue
		case <-p.wake:
		}
		wait := batchWait
		for sleepCtx(ctx, wait) {
			if p.write(ctx) {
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
