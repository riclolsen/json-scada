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
// update rate. Under overload the intermediate states are skipped in
// realtimeData only; SOE, alarms and the historian still get every value.
//
// Per point order: a point's entry leaves the map when its batch is taken,
// and each writer writes one batch at a time, so a newer update is always
// written after the older one. A failed batch is merged back under any newer
// pending update of the same point and retried.

package main

import (
	"context"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// rtPending is the coalescing buffer of one realtimeData writer.
type rtPending struct {
	mu     sync.Mutex
	m      map[string]*rtUpdate
	order  []string // keys in arrival order of their first pending update
	notify chan struct{}
}

func newRtPending() *rtPending {
	return &rtPending{m: map[string]*rtUpdate{}, notify: make(chan struct{}, 1)}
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

// put adds an update, coalescing it with a pending one of the same point.
func (pd *rtPending) put(u *rtUpdate) {
	k := idKey(u.id)
	pd.mu.Lock()
	if cur, ok := pd.m[k]; ok {
		mergeRt(cur, u)
		pd.mu.Unlock()
		M.Inc(CntRtCoalesced, 1)
		return
	}
	pd.m[k] = u
	pd.order = append(pd.order, k)
	pd.mu.Unlock()
	select {
	case pd.notify <- struct{}{}:
	default:
	}
}

// putBack returns a batch whose write failed, under any newer pending
// update; the batch is older, so its points go first.
func (pd *rtPending) putBack(batch []*rtUpdate) {
	pd.mu.Lock()
	defer pd.mu.Unlock()
	order := make([]string, 0, len(batch)+len(pd.order))
	retried := make(map[string]bool, len(batch))
	for _, u := range batch {
		k := idKey(u.id)
		if newer, ok := pd.m[k]; ok {
			mergeRt(u, newer)
		}
		pd.m[k] = u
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

// take removes up to max pending updates, oldest first.
func (pd *rtPending) take(max int) []*rtUpdate {
	pd.mu.Lock()
	defer pd.mu.Unlock()
	n := len(pd.order)
	if max > 0 && n > max {
		n = max
	}
	batch := make([]*rtUpdate, 0, n)
	for _, k := range pd.order[:n] {
		batch = append(batch, pd.m[k])
		delete(pd.m, k)
	}
	pd.order = append(pd.order[:0], pd.order[n:]...)
	return batch
}

// rtCoalescingWriter writes one coalescing buffer: after the first update
// of a quiet period it lingers like the FIFO writer, then drains the buffer
// in batches of at most RtWriteMaxBatch.
func (p *Processor) rtCoalescingWriter(ctx context.Context, pd *rtPending) {
	for {
		select {
		case <-ctx.Done():
			if b := pd.take(0); len(b) > 0 {
				p.flushRtBatch(context.Background(), b)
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
