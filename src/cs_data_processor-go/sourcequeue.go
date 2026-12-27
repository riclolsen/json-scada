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

// EXPERIMENTAL consumer of the append-only source data queue.
//
// Drivers in queue mode insert {timeTag, pointKey, sourceDataUpdate} into the
// collection sourceDataQueue (TTL expired) instead of updating realtimeData. The insert
// events carry the queued document, so the stream needs no updateLookup; the
// point documents of a whole cursor batch are fetched with one $in query.
// Each queued value is then turned into the same change event an update of
// realtimeData.sourceDataUpdate would have produced, so handleChange runs
// unchanged.
//
// A batch lookup can read a point before this process's previous write to it
// landed (the realtimeData writer lingers and batches). The worker therefore
// overlays the last $set it emitted for the point whenever that $set has a
// newer timeTag than the fetched document.
//
// The stream and its lookups use a client of their own: see ackWrites.

package main

import (
	"bytes"
	"context"
	"math"
	"sort"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// SourceDataQueueCollectionName is the append-only queue written by drivers.
const SourceDataQueueCollectionName = "sourceDataQueue"

// overlayEntry is the last realtimeData $set emitted for a point.
type overlayEntry struct {
	timeTagMs int64
	set       bson.D
	// updatesCnt of the $set: only the processor increments it, once per
	// update, so it tells exactly whether a stored document has the update
	// (time tags of two updates can fall in the same millisecond)
	cnt    float64
	hasCnt bool
	at     time.Time // when recorded, see overlayMaxAge
}

// overlayMaxAge is how long a recorded $set may be ahead of the stored
// document. Writes land in far less; past it the document is taken as it is
// (e.g. replaced or restored by another program, with a lower updatesCnt).
const overlayMaxAge = time.Minute

// pointOverlay holds the overlay entries by point key.
type pointOverlay struct{ m sync.Map }

// clear forgets every entry: the collection was replaced, what was written to
// the old one says nothing about its documents.
func (o *pointOverlay) clear() { o.m.Clear() }

func idKey(v bson.RawValue) string {
	return string(append([]byte{byte(v.Type)}, v.Value...))
}

// record stores the $set emitted for a point, over the earlier ones: a field
// only an earlier update set (e.g. historianLastValue) stays in the overlay.
// A point is always handled by the same worker, so there is no concurrent
// record of one key.
func (o *pointOverlay) record(id bson.RawValue, timeTag time.Time, set bson.D) {
	k := idKey(id)
	if v, ok := o.m.Load(k); ok {
		prev := v.(*overlayEntry).set
		merged := make(bson.D, len(prev), len(prev)+len(set))
		copy(merged, prev)
		for _, e := range set {
			replaced := false
			for i := range merged {
				if merged[i].Key == e.Key {
					merged[i].Value = e.Value
					replaced = true
					break
				}
			}
			if !replaced {
				merged = append(merged, e)
			}
		}
		set = merged
	} else {
		// a copy: the writer merges later updates into the caller's slice
		set = append(bson.D(nil), set...)
	}
	e := &overlayEntry{timeTagMs: timeTag.UnixMilli(), set: set, at: time.Now()}
	for _, el := range set {
		if el.Key == "updatesCnt" {
			if f, ok := el.Value.(float64); ok && !math.IsNaN(f) {
				e.cnt, e.hasCnt = f, true
			}
		}
	}
	o.m.Store(k, e)
}

// apply returns the point document with the pending $set merged in, when the
// document does not reflect it yet.
func (o *pointOverlay) apply(doc bson.Raw) bson.Raw {
	fd := rawDoc{raw: doc}
	v, ok := o.m.Load(idKey(fd.idValue()))
	if !ok {
		return doc
	}
	e := v.(*overlayEntry)
	if time.Since(e.at) > overlayMaxAge {
		return doc
	}
	if cnt, ok := fd.num("updatesCnt"); ok && e.hasCnt && !math.IsNaN(cnt) {
		if cnt >= e.cnt {
			return doc // our write (or a newer one) is already there
		}
	} else if tt, ok := fd.timeOf("timeTag"); ok && tt.UnixMilli() >= e.timeTagMs {
		return doc // our write (or a newer one) is already there
	}
	M.Inc(CntQueueOverlays, 1)
	set := make(map[string]any, len(e.set))
	for _, el := range e.set {
		set[el.Key] = el.Value
	}
	elems, err := doc.Elements()
	if err != nil {
		return doc
	}
	out := make(bson.D, 0, len(elems)+len(set))
	for _, el := range elems {
		k := el.Key()
		if nv, ok := set[k]; ok {
			out = append(out, bson.E{Key: k, Value: nv})
			delete(set, k)
		} else {
			out = append(out, bson.E{Key: k, Value: el.Value()})
		}
	}
	for _, el := range e.set {
		if _, ok := set[el.Key]; ok {
			out = append(out, bson.E{Key: el.Key, Value: el.Value})
		}
	}
	merged, err := bson.Marshal(out)
	if err != nil {
		return doc
	}
	return merged
}

// queuedEventRaw builds the change event handleChange expects from a queued
// value and its (overlaid) point document.
func (p *Processor) queuedEventRaw(ev changeEvent) bson.Raw {
	fd := p.overlay.apply(ev.fd)
	raw, err := bson.Marshal(bson.D{
		{Key: "operationType", Value: "update"},
		{Key: "fullDocument", Value: fd},
		{Key: "updateDescription", Value: bson.D{
			{Key: "updatedFields", Value: bson.D{{Key: "sourceDataUpdate", Value: ev.sdu}}},
		}},
	})
	if err != nil {
		return nil
	}
	return raw
}

// queuedItem is one queued value on its way to the point lookup.
type queuedItem struct {
	token  bson.Raw // batch lookup only, for interrupted handoffs
	id     bson.RawValue
	sdu    bson.Raw
	recvAt time.Time
	recvHr hrTime
}

// submitQueued resolves the point documents of a batch with one $in query
// and returns the number handled in order, including known skips.
func submitQueued(ctx context.Context, rt *mongo.Collection, proc *Processor, batch []queuedItem) int {
	if len(batch) == 0 {
		return 0
	}
	start := hrNow()
	ids := make([]any, 0, len(batch))
	seen := make(map[string]bool, len(batch))
	for _, it := range batch {
		k := idKey(it.id)
		if !seen[k] {
			seen[k] = true
			ids = append(ids, it.id)
		}
	}
	// a failed lookup is retried: the values are already taken from the
	// queue (or the change stream token moves past them), so giving up
	// would lose them
	var docs map[string]bson.Raw
	for {
		var err error
		if docs, err = lookupPoints(ctx, rt, ids); err == nil {
			break
		}
		if ctx.Err() != nil {
			return 0
		}
		M.Inc(CntErrors, 1)
		Log(LogLevelMin, "Source queue - Error on lookup! %v", err)
		sleepCtx(ctx, time.Second)
	}
	M.Stage(StageQueueLookup).ObserveHrSince(start)
	for i, it := range batch {
		fd, ok := docs[idKey(it.id)]
		if !ok {
			M.Inc(CntQueueUnknownPoint, 1)
			continue
		}
		if _, err := fd.LookupErr("value"); err != nil {
			continue // as the fullDocument.value filter of the change stream
		}
		// waits for room instead of dropping: the queue or change stream
		// keeps the values, so waiting only adds lag, dropping loses the
		// point's latest value
		if !proc.SubmitWait(ctx, changeEvent{queued: true, fd: fd, sdu: it.sdu, recvAt: it.recvAt, recvHr: it.recvHr}) {
			return i
		}
	}
	return len(batch)
}

// lookupPoints reads the point documents of ids, keyed by idKey.
func lookupPoints(ctx context.Context, rt *mongo.Collection, ids []any) (map[string]bson.Raw, error) {
	cur, err := rt.Find(ctx, bson.D{{Key: "_id", Value: bson.D{{Key: "$in", Value: ids}}}})
	if err != nil {
		return nil, err
	}
	defer cur.Close(context.Background())
	docs := make(map[string]bson.Raw, len(ids))
	for cur.Next(ctx) {
		d := bson.Raw(bytes.Clone(cur.Current))
		docs[idKey(rawDoc{raw: d}.idValue())] = d
	}
	return docs, cur.Err()
}

// queueItemFrom extracts a queued value from a queue document.
func queueItemFrom(doc bson.Raw, recvAt time.Time, recvHr hrTime) (queuedItem, bool) {
	id, err1 := doc.LookupErr("pointKey")
	sdu, err2 := doc.LookupErr("sourceDataUpdate")
	if err1 != nil || err2 != nil || sdu.Type != bson.TypeEmbeddedDocument {
		return queuedItem{}, false
	}
	return queuedItem{
		id:     bson.RawValue{Type: id.Type, Value: bytes.Clone(id.Value)},
		sdu:    bson.Raw(bytes.Clone(sdu.Value)),
		recvAt: recvAt,
		recvHr: recvHr,
	}, true
}

// queueClient connects the dedicated client of the queue consumer. The
// shared pool also carries the realtimeData writes (unacknowledged by
// default) and the server runs the operations of one connection in order,
// so a lookup sent on a connection that just carried a large unacknowledged
// batch would wait for it.
func queueClient(ctx context.Context, cfg Config) (*mongo.Client, *mongo.Database, bool) {
	client, err := mongo.Connect(cfg.mongoClientOptions())
	if err != nil || !pingMongo(client, 10*time.Second) {
		Log(LogLevelMin, "Source queue - Error connecting! %v", err)
		if client != nil {
			client.Disconnect(context.Background())
		}
		sleepCtx(ctx, 5*time.Second)
		return nil, nil, false
	}
	return client, client.Database(cfg.MongoDatabaseName), true
}

// queueExists reports whether sourceDataQueue exists (the driver creates it).
func queueExists(ctx context.Context, db *mongo.Database) (bool, error) {
	names, err := db.ListCollectionNames(ctx, bson.D{{Key: "name", Value: SourceDataQueueCollectionName}})
	return len(names) > 0, err
}

// runSourceQueue waits for sourceDataQueue to exist (a regular collection
// with a TTL index on timeTag), then polls it until ctx is done, as the
// Node.js processor: no oplog to scan, and lower latency than a change
// stream of the inserts in the measurements.
func runSourceQueue(ctx context.Context, cfg Config, proc *Processor) {
	// read from when reading started, not from when the queue appeared:
	// values the driver inserts while this waits for the collection are new
	// (same as the Node.js processor, which polls before the queue exists)
	since := time.Now()
	for ctx.Err() == nil {
		client, db, ok := queueClient(ctx, cfg)
		if !ok {
			continue
		}
		exists, err := queueExists(ctx, db)
		client.Disconnect(context.Background())
		if err != nil {
			Log(LogLevelMin, "Source queue - Error reading the collection list! %v", err)
			sleepCtx(ctx, 5*time.Second)
			continue
		}
		if !exists {
			sleepCtx(ctx, 2*time.Second)
			continue
		}
		runSourceQueuePoller(ctx, cfg, proc, since)
		return
	}
}

// runSourceQueuePoller polls sourceDataQueue by its timeTag. Each poll reads
// everything newer than the watermark minus a lag window, so values
// committed late (another driver, a slow batch) are still seen; the window's
// _ids are remembered to skip the ones already handed over. A value older
// than the watermark of the previous polls (committed late, so handed over
// after newer values) is counted as queueLate; one committed later than the
// whole window is not seen at all.
func runSourceQueuePoller(ctx context.Context, cfg Config, proc *Processor, since time.Time) {
	wm := since // like a change stream: values queued before reading started are skipped
	seen := map[bson.ObjectID]time.Time{}
	for ctx.Err() == nil {
		client, db, ok := queueClient(ctx, cfg)
		if !ok {
			continue
		}
		rt := db.Collection(RealtimeDataCollectionName)
		q := db.Collection(SourceDataQueueCollectionName)
		Log(LogLevelMin, "Source queue - Polling %s every %v, window %v", SourceDataQueueCollectionName, cfg.QueuePollPeriod, cfg.QueuePollLag)

		type polled struct {
			tt  time.Time
			oid bson.ObjectID
			it  queuedItem
		}
		var rows []polled
		failed := false
		for ctx.Err() == nil && !failed {
			start := time.Now()
			from := wm.Add(-cfg.QueuePollLag)
			cur, err := q.Find(ctx, bson.D{{Key: "timeTag", Value: bson.D{{Key: "$gt", Value: from}}}})
			if err != nil {
				if ctx.Err() == nil {
					M.Inc(CntErrors, 1)
					Log(LogLevelMin, "Source queue - Error polling! %v", err)
				}
				failed = true
				break
			}
			rows = rows[:0]
			recvAt, recvHr := time.Now(), hrNow()
			for cur.Next(ctx) {
				oid, ok := cur.Current.Lookup("_id").ObjectIDOK()
				if !ok {
					continue
				}
				if _, dup := seen[oid]; dup {
					continue
				}
				tt, ok := cur.Current.Lookup("timeTag").TimeOK()
				if !ok {
					continue
				}
				it, ok := queueItemFrom(cur.Current, recvAt, recvHr)
				if !ok {
					continue
				}
				seen[oid] = tt
				rows = append(rows, polled{tt: tt, oid: oid, it: it})
			}
			if err := cur.Err(); err != nil && ctx.Err() == nil {
				Log(LogLevelMin, "Source queue - Error polling! %v", err)
				failed = true
			}
			cur.Close(context.Background())

			// acquisition order: time tag, then the driver's ObjectId
			// (its counter grows with every value of one driver process)
			sort.Slice(rows, func(a, b int) bool {
				if !rows[a].tt.Equal(rows[b].tt) {
					return rows[a].tt.Before(rows[b].tt)
				}
				return bytes.Compare(rows[a].oid[:], rows[b].oid[:]) < 0
			})
			batch := make([]queuedItem, 0, len(rows))
			prevWm := wm
			for _, r := range rows {
				M.Inc(CntChangesReceived, 1)
				if r.tt.Before(prevWm) {
					M.Inc(CntQueueLate, 1)
				}
				if r.tt.After(wm) {
					wm = r.tt
				}
				batch = append(batch, r.it)
				if len(batch) >= int(cfg.CSBatchSize) {
					submitQueued(ctx, rt, proc, batch)
					batch = batch[:0]
				}
			}
			submitQueued(ctx, rt, proc, batch)

			cutoff := wm.Add(-2 * cfg.QueuePollLag)
			for oid, tt := range seen {
				if tt.Before(cutoff) {
					delete(seen, oid)
				}
			}
			if d := cfg.QueuePollPeriod - time.Since(start); d > 0 {
				sleepCtx(ctx, d)
			}
		}
		client.Disconnect(context.Background())
		sleepCtx(ctx, 2*time.Second)
	}
}
