/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

// Latest-value coalescing realtimeData writer, the default
// (JS_CSDATAPROC_RT_COALESCE=false selects the bounded FIFO writer).
//
// realtimeData holds the latest state of each point, so an update still
// waiting to be written can absorb the next update of the same point: its
// $set fields are overwritten by the newer ones (fields only the older one
// set are kept) and $addToSet values accumulate. The pending updates of a
// writer are a map keyed by point instead of a bounded FIFO, so nothing is
// ever dropped and memory is bounded by the number of points, not by the
// update rate. Under overload intermediate analog values are skipped in
// realtimeData only; SOE, alarms and the historian still get every value.
//
// A state change of a digital point (rtUpdate.separate) is not merged: the
// protocol servers must see each state, so it waits behind the pending update
// of the point, up to rtMaxStates of them. A batch takes at most one update
// per point.
//
// Per point order: a point's oldest update is taken first and each writer
// writes one batch at a time, so a newer update is always written after the
// older one. A failed batch is put back ahead of the newer pending updates
// (merged with the next one unless that is a state change) and retried.

package main

import (
	"context"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// rtMaxStates bounds the pending updates of one point (a chattering input
// under overload); further states are merged into the last one.
const rtMaxStates = 32

// rtPending is the coalescing buffer of one realtimeData writer.
type rtPending struct {
	mu     sync.Mutex
	m      map[string][]*rtUpdate // oldest first, never empty
	order  []string               // keys in arrival order of their first pending update
	notify chan struct{}
}

func newRtPending() *rtPending {
	return &rtPending{m: map[string][]*rtUpdate{}, notify: make(chan struct{}, 1)}
}

func (pd *rtPending) len() int {
	pd.mu.Lock()
	defer pd.mu.Unlock()
	return len(pd.m)
}

// mergeRt applies the newer update src over dst.
func mergeRt(dst, src *rtUpdate) {
	for _, e := range src.set {
		replaced := false
		for i := range dst.set {
			if dst.set[i].Key == e.Key {
				dst.set[i].Value = e.Value
				replaced = true
				break
			}
		}
		if !replaced {
			dst.set = append(dst.set, e)
		}
	}
	if len(src.addToSet) > 0 {
		dst.moreAdds = append(dst.moreAdds, src.addToSet)
	}
	dst.moreAdds = append(dst.moreAdds, src.moreAdds...)
	// latency is measured for the value actually written: the newest one
	dst.sourceTime, dst.hasSource = src.sourceTime, src.hasSource
	// dst.enqueuedAt stays the oldest: the linger the point really waited
}

// put adds an update, coalescing it with a pending one of the same point
// unless it is a state change.
func (pd *rtPending) put(u *rtUpdate) {
	k := idKey(u.id)
	pd.mu.Lock()
	if chain, ok := pd.m[k]; ok {
		if u.separate && len(chain) < rtMaxStates {
			pd.m[k] = append(chain, u)
			pd.mu.Unlock()
			return
		}
		mergeRt(chain[len(chain)-1], u)
		pd.mu.Unlock()
		M.Inc(CntRtCoalesced, 1)
		return
	}
	pd.m[k] = []*rtUpdate{u}
	pd.order = append(pd.order, k)
	pd.mu.Unlock()
	select {
	case pd.notify <- struct{}{}:
	default:
	}
}

// putBack returns a batch whose write failed, ahead of the newer pending
// updates; the batch is older, so its points go first.
func (pd *rtPending) putBack(batch []*rtUpdate) {
	pd.mu.Lock()
	defer pd.mu.Unlock()
	order := make([]string, 0, len(batch)+len(pd.order))
	retried := make(map[string]bool, len(batch))
	for _, u := range batch {
		k := idKey(u.id)
		newer := pd.m[k]
		if len(newer) > 0 && !newer[0].separate {
			mergeRt(u, newer[0])
			newer = newer[1:]
		}
		pd.m[k] = append([]*rtUpdate{u}, newer...)
		order = append(order, k)
		retried[k] = true
	}
	for _, k := range pd.order {
		if !retried[k] {
			order = append(order, k)
		}
	}
	pd.order = order
}

// take removes the oldest update of up to max points, oldest first.
func (pd *rtPending) take(max int) []*rtUpdate {
	pd.mu.Lock()
	defer pd.mu.Unlock()
	n := len(pd.order)
	if max > 0 && n > max {
		n = max
	}
	batch := make([]*rtUpdate, 0, n)
	var more []string // points with further states, taken after the others
	for _, k := range pd.order[:n] {
		chain := pd.m[k]
		batch = append(batch, chain[0])
		if len(chain) == 1 {
			delete(pd.m, k)
		} else {
			pd.m[k] = chain[1:]
			more = append(more, k)
		}
	}
	pd.order = append(append(pd.order[:0], pd.order[n:]...), more...)
	return batch
}

// rtCoalescingWriter writes one coalescing buffer: after the first update
// of a quiet period it lingers like the FIFO writer, then drains the buffer
// in batches of at most RtWriteMaxBatch.
func (p *Processor) rtCoalescingWriter(ctx context.Context, pd *rtPending) {
	for {
		select {
		case <-ctx.Done():
			for b := pd.take(0); len(b) > 0; b = pd.take(0) {
				if !p.flushRtBatch(context.Background(), b) {
					break
				}
			}
			return
		case <-pd.notify:
		}
		if p.cfg.RtWriteLinger > 0 && pd.len() < p.cfg.RtWriteMaxBatch {
			sleepCtx(ctx, p.cfg.RtWriteLinger)
		}
		for ctx.Err() == nil {
			batch := pd.take(p.cfg.RtWriteMaxBatch)
			if len(batch) == 0 {
				break
			}
			if !p.flushRtBatch(ctx, batch) {
				pd.putBack(batch)
				sleepCtx(ctx, 500*time.Millisecond)
			}
		}
	}
}

// rtAddModels lists the $addToSet documents of an update.
func rtAddModels(u *rtUpdate) []bson.D {
	adds := make([]bson.D, 0, 1+len(u.moreAdds))
	if len(u.addToSet) > 0 {
		adds = append(adds, u.addToSet)
	}
	return append(adds, u.moreAdds...)
}
