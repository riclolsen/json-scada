/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Notifications: the variables that the PLC sends by itself when they change.
// The handlers of the library only put what arrives into the inbox of the
// runtime; its poller takes it from there, so that the items and the types
// have one goroutine only. A tag that cannot be subscribed is polled.

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"ads-go/internal/drv"

	"github.com/otfabric/go-ads/adscodec"
	"github.com/otfabric/go-ads/client"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
)

const (
	// maxNotified is the largest value subscribed; larger ones are polled.
	maxNotified = 1024
	// subscribeWorkers is how many subscriptions are asked for at a time.
	subscribeWorkers = 16
	// subscribeRetry is when a refused subscription is asked for again.
	subscribeRetry = 10 * time.Minute
	// inboxMax is the most samples waiting for the poller.
	inboxMax = 100000
	// sourceTimeSkew is how far the clock of the PLC may be from ours for the
	// time of a sample to be taken.
	sourceTimeSkew = 10 * time.Second
)

// watch is one subscription.
type watch struct {
	it  *item
	sub *client.Subscription
	// seen is set by the first sample, which tells when the PLC looked and
	// not when the value changed.
	seen bool
}

// event is what a subscription brought: a sample of w, or a state.
type event struct {
	w     *watch
	data  []byte
	at    time.Time
	lost  uint64
	seq   uint64 // the order of the arrival, among the reads
	state adscodec.State
}

// inbox takes the events of the handlers.
type inbox struct {
	mu      sync.Mutex
	list    []event
	dropped uint64
	signal  chan struct{} // capacity 1
}

func (r *runtime) post(e event) {
	in := &r.inbox
	in.mu.Lock()
	e.seq = r.c.seq.Add(1)
	if len(in.list) >= inboxMax {
		in.list = in.list[1:]
		in.dropped++
	}
	in.list = append(in.list, e)
	in.mu.Unlock()
	select {
	case in.signal <- struct{}{}:
	default:
	}
}

func (r *runtime) takeEvents() ([]event, uint64) {
	in := &r.inbox
	in.mu.Lock()
	defer in.mu.Unlock()
	list, dropped := in.list, in.dropped
	in.list, in.dropped = nil, 0
	return list, dropped
}

// drain publishes what has arrived. It reports whether the runtime has to do
// something now: its state changed, or a subscription ended.
func (r *runtime) drain(ctx context.Context) (now bool) {
	list, dropped := r.takeEvents()
	if dropped > 0 {
		r.c.stat(func(s *Stats) { s.SamplesLost += int64(dropped) })
		r.rereadAll = true
	}
	samples := 0
	for _, e := range list {
		if e.w == nil {
			now = r.setState(e.state) || now
			continue
		}
		it := e.w.it
		if it.watch != e.w {
			continue // of a subscription that is no more
		}
		if len(e.data) == 0 || len(e.data) != int(it.sym.Size) {
			// The PLC ended the subscription: the variable is gone or moved.
			r.drop(ctx, it)
			r.checkSoon()
			now = true
			continue
		}
		samples++
		if e.lost > 0 {
			r.c.stat(func(s *Stats) { s.SamplesLost += int64(e.lost) })
			it.reread = true
		}
		var at time.Time
		if e.w.seen && r.running() && !e.at.IsZero() && time.Since(e.at).Abs() <= sourceTimeSkew {
			at = e.at
		}
		e.w.seen = true
		if r.running() {
			r.publish(it, e.data, false, e.seq, at)
		}
	}
	if samples > 0 {
		r.c.stat(func(s *Stats) { s.Samples += int64(samples) })
	}
	return now
}

// ended forgets the subscriptions that the library ended by itself.
func (r *runtime) ended() {
	for _, it := range r.order {
		if it.watch == nil {
			continue
		}
		select {
		case <-it.watch.sub.Done():
			jslog.Log(jslog.LevelDetailed, "%s: %s: subscription ended: %v", r.c.Cfg.Name, it.addr, it.watch.sub.Err())
			it.watch = nil
			it.retryAt = time.Now().Add(time.Minute)
		default:
		}
	}
}

// notifiable reports a variable that is subscribed rather than polled.
func (it *item) notifiable(now time.Time) bool {
	return it.watch == nil && it.handle != nil && it.refused == "" && !it.composite &&
		it.sym.Size <= maxNotified && !now.Before(it.retryAt)
}

// firstID orders the variables by the lowest _id of their tags, as text of
// equal length or as number.
func (it *item) firstID() string {
	first := ""
	for _, b := range it.tags {
		id := drv.AnyString(b.ID)
		if first == "" || cmpID(id, first) < 0 {
			first = id
		}
	}
	return first
}

func cmpID(a, b string) int {
	return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b))
}

// subscribe subscribes the variables that are not yet, up to the limit, and
// reads them once more, because the first sample can be missed.
func (r *runtime) subscribe(ctx context.Context) error {
	cfg := &r.c.Cfg
	now := time.Now()
	if !cfg.Notifications || now.Before(r.noSubscribe) {
		return nil
	}
	room := cfg.MaxNotifications
	var list []*item
	for _, it := range r.order {
		if it.watch != nil {
			room--
		} else if it.notifiable(now) {
			list = append(list, it)
		}
	}
	if room <= 0 || len(list) == 0 {
		return nil
	}
	slices.SortFunc(list, func(a, b *item) int { return cmpID(a.firstID(), b.firstID()) })
	list = list[:min(room, len(list))]

	watches := make([]*watch, len(list))
	errs := make([]error, len(list))
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(subscribeWorkers, len(list)) {
		wg.Go(func() {
			for i := range next {
				w := &watch{it: list[i]}
				w.sub, errs[i] = list[i].handle.Subscribe(ctx, client.SubscribeRequest{
					Cycle: cfg.NotificationCycle, MaxDelay: cfg.NotificationMaxDelay, QueueSamples: 64,
				}, func(s client.Sample) { r.post(event{w: w, data: s.Data, at: s.Time, lost: s.Lost}) })
				watches[i] = w
			}
		})
	}
	for i := range list {
		next <- i
	}
	close(next)
	wg.Wait()

	var done []*item
	var failed error
	for i, it := range list {
		switch err := errs[i]; {
		case err == nil:
			it.watch = watches[i]
			done = append(done, it)
		case returnCode(err) == adscodec.CodeNoMemory || returnCode(err) == adscodec.CodeNoMoreHandles || errors.Is(err, client.ErrLimit):
			// no more for this runtime, for a while
			if !now.Before(r.noSubscribe) {
				jslog.Log(jslog.LevelBasic, "%s: AMS port %d: no more subscriptions, the rest is polled: %v", cfg.Name, r.port, err)
			}
			r.noSubscribe = now.Add(subscribeRetry)
			r.c.countError(err, "subscriptions refused: "+err.Error())
		case returnCode(err) != 0:
			it.retryAt = now.Add(subscribeRetry)
			jslog.Log(jslog.LevelDetailed, "%s: %s is polled, the subscription was refused: %v", cfg.Name, it.addr, err)
		default:
			failed = err
		}
	}
	if failed != nil {
		return r.groupError("subscribing", failed)
	}
	stale, err := r.read(ctx, done, false)
	if err != nil {
		return err
	}
	if len(stale) > 0 {
		r.checkSoon()
	}
	return nil
}

// unsubscribeAll ends all subscriptions of the runtime.
func (r *runtime) unsubscribeAll(ctx context.Context) {
	var subs []*client.Subscription
	for _, it := range r.items {
		if it.watch != nil {
			subs = append(subs, it.watch.sub)
			it.watch = nil
		}
	}
	for part := range slices.Chunk(subs, sumItems) {
		_, _ = r.d.SumUnsubscribe(ctx, part)
	}
}
