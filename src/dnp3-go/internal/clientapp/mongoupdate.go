/*
 * DNP3 Client Protocol driver for {json:scada}, in Go.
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

// Draining the value queue into realtimeData. Port of processMongo().

package clientapp

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"dnp3-go/internal/dnp3util"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsrtdata"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// A device's timestamp is discarded when it is before 2001-09-09 or more than
// maxFutureSkew ahead of this machine's clock: a guard against a device
// reporting a wild time (an unset clock reads 1970, a corrupt one anything).
// The C++ driver's upper bound was the fixed date 2033-05-18, which would have
// discarded every legitimate time from then on; it is relative now (D33).
const (
	minSaneTimeMs = 1000000000000
	maxFutureSkew = 366 * 24 * time.Hour
	// Bound each MongoDB call independently of the size of an integrity scan.
	mongoBatchSize = 5000
)

func sanitizeTime(ms int64, now time.Time) int64 {
	if ms < minSaneTimeMs || ms > now.Add(maxFutureSkew).UnixMilli() {
		return 0
	}
	return ms
}

// mongoUpdateLoop drains the queue into realtimeData for the life of the
// process, reconnecting on failure.
func (e *Engine) mongoUpdateLoop(ctx context.Context) {
	jslog.Log(jslog.LevelBasic, "processMongo thread started")

	for ctx.Err() == nil {
		cli, err := jsmongo.Connect(e.cfg)
		if err != nil {
			jslog.Log(jslog.LevelNoLog, "Exception Mongo: %v", err)
			sleepCtx(ctx, 3*time.Second)
			continue
		}
		db := cli.Database(e.cfg.MongoDatabaseName)
		jslog.Log(jslog.LevelDetailed, "processMongo: Connected to MongoDB")

		e.drainLoop(ctx, db)

		_ = cli.Disconnect(context.Background())
		sleepCtx(ctx, 3*time.Second)
	}
}

// drainLoop writes batches until MongoDB fails or the context ends.
func (e *Engine) drainLoop(ctx context.Context, db *mongo.Database) {
	rtd := db.Collection(jsmongo.RealtimeDataCollectionName)

	for ctx.Err() == nil {
		batch, squashed := e.queue.Drain()
		if len(batch) == 0 {
			// Only a closed queue drains empty.
			return
		}
		if e.standby() {
			// Values a session pushed while stopping, or a batch requeued
			// before this node lost the active role: the active node owns
			// these tags now, and its values are newer.
			jslog.Log(jslog.LevelDetailed,
				"processMongo: %d value(s) discarded, this node is on standby", len(batch))
			continue
		}
		if squashed > 0 {
			// The queue was over its threshold, so this many event values were
			// folded into the entry already held for their point. The points
			// themselves are all still here; their intermediate values are not.
			jslog.Log(jslog.LevelBasic,
				"processMongo: %d event value(s) coalesced under load; %d values in this batch",
				squashed, len(batch))
		}
		// A batch that could not be written goes back on the queue rather than
		// being dropped: it holds events, and the auto-created tags of points
		// seen for the first time. The part that was sent is marked, so that
		// what MongoDB did apply is not replayed (skipApplied).
		if !jsmongo.IsLive(db) {
			jslog.Log(jslog.LevelDetailed, "processMongo: MongoDB connection lost, reconnecting...")
			e.queue.Requeue(batch)
			return
		}
		for written := 0; written < len(batch); {
			if e.standby() {
				break
			}
			chunk := nextChunk(batch[written:])
			var err error
			if chunk[0].Invalidate {
				err = e.invalidatePoints(ctx, rtd, chunk[0].ConnNumber)
			} else {
				err = e.writeBatch(ctx, rtd, chunk)
			}
			if err != nil {
				jslog.Log(jslog.LevelNoLog, "Exception Mongo: %v", err)
				for i := range chunk {
					chunk[i].Retry = true
				}
				e.queue.Requeue(batch[written:])
				return
			}
			written += len(chunk)
		}
	}
}

// nextChunk is what the next write takes from the head of a batch: one
// invalidation alone, or the values before the next one, up to mongoBatchSize.
func nextChunk(batch []Dnp3Value) []Dnp3Value {
	if batch[0].Invalidate {
		return batch[:1]
	}
	n := min(len(batch), mongoBatchSize)
	if i := slices.IndexFunc(batch[:n], func(v Dnp3Value) bool { return v.Invalidate }); i >= 0 {
		n = i
	}
	return batch[:n]
}

// repeatedRetries lists the points with more than one value in a batch that is
// being written again. Only these need checking: writing a point's single value
// twice changes nothing, but replaying a sequence such as 1, 0 over its own
// result repeats both changes.
func repeatedRetries(batch []Dnp3Value) []valueKey {
	count := map[valueKey]int{}
	var keys []valueKey
	for _, v := range batch {
		if !v.Retry {
			continue
		}
		k := keyOf(v)
		count[k]++
		if count[k] == 2 {
			keys = append(keys, k)
		}
	}
	return keys
}

// dropApplied removes, for each point, the values up to the one realtimeData
// holds (applied: its driverSequence). The writes of a point are applied in
// order, so those before it were applied too.
func dropApplied(batch []Dnp3Value, applied map[valueKey]int64) []Dnp3Value {
	last := map[valueKey]int{}
	for i, v := range batch {
		if seq, ok := applied[keyOf(v)]; ok && v.Retry && v.Seq == seq {
			last[keyOf(v)] = i
		}
	}
	if len(last) == 0 {
		return batch
	}
	var out []Dnp3Value
	for i, v := range batch {
		if at, ok := last[keyOf(v)]; !ok || i > at {
			out = append(out, v)
		}
	}
	return out
}

// skipApplied drops from a batch being written again what the failed attempt
// did apply.
func skipApplied(ctx context.Context, rtd *mongo.Collection, batch []Dnp3Value) ([]Dnp3Value, error) {
	applied := map[valueKey]int64{}
	for _, k := range repeatedRetries(batch) {
		var doc struct {
			SourceDataUpdate struct {
				Seq int64 `bson:"driverSequence"`
			} `bson:"sourceDataUpdate"`
		}
		tctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := rtd.FindOne(tctx, pointFilter(k),
			options.FindOne().SetProjection(bson.M{"sourceDataUpdate.driverSequence": 1})).Decode(&doc)
		cancel()
		if errors.Is(err, mongo.ErrNoDocuments) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("checking what was written: %w", err)
		}
		applied[k] = doc.SourceDataUpdate.Seq
	}
	return dropApplied(batch, applied), nil
}

// pointFilter selects the tag of a point. It is served by the standard
// realtimeData index on (protocolSourceConnectionNumber,
// protocolSourceCommonAddress, protocolSourceObjectAddress). Without it every
// update is a collection scan and a large batch cannot finish; see the timeout
// hint in writeBatch.
func pointFilter(k valueKey) bson.M {
	return bson.M{
		"protocolSourceConnectionNumber": k.conn,
		"protocolSourceCommonAddress":    k.baseGroup,
		"protocolSourceObjectAddress":    k.address,
	}
}

// writeBatch inserts any newly discovered tags and then applies one
// sourceDataUpdate per value.
//
// The inserts go first so that the updates that follow find the documents they
// were created for, which is the ordering the C++ driver relies on too.
func (e *Engine) writeBatch(ctx context.Context, rtd *mongo.Collection, batch []Dnp3Value) error {
	var (
		inserts []any
		created []newTag
		writes  []mongo.WriteModel
	)
	// Points already written in this batch, so the bulk write can be ordered
	// only when it has to be.
	seen := make(map[valueKey]bool, len(batch))
	hasDuplicates := false

	batch, err := skipApplied(ctx, rtd, batch)
	if err != nil {
		return err
	}

	for _, iv := range batch {
		if math.IsNaN(iv.Value) || math.IsInf(iv.Value, 0) || iv.Value > 1e100 || iv.Value < -1e100 {
			jslog.Log(jslog.LevelDetailed, "Mongo: Skipping invalid value addr=%d val=%v",
				iv.Address, iv.Value)
			continue
		}

		conn := e.connByNumber(iv.ConnNumber)
		if conn != nil {
			for _, t := range autoCreateFor(ctx, conn, rtd, iv) {
				inserts = append(inserts, t.doc)
				created = append(created, t)
			}
		}

		// The server time is this process's own clock and is written as is;
		// only a device's time is checked for sanity.
		serverTime := iv.ServerTimestamp
		sourceTime := int64(0)
		if iv.HasSourceTimestamp {
			sourceTime = sanitizeTime(iv.SourceTimestamp, time.Now())
		}

		jslog.Log(jslog.LevelDetailed, "Mongo: Writing conn=%d addr=%d group=%d val=%v",
			iv.ConnNumber, iv.Address, iv.BaseGroup, iv.Value)

		key := keyOf(iv)
		if seen[key] {
			hasDuplicates = true
		}
		seen[key] = true

		filter := pointFilter(key)
		extra := bson.M{
			"carryAtSource":     iv.Quality.Carry(),
			"transientAtSource": iv.Quality.Transient,
			"originator":        ProtocolDriverName + "|" + strconv.Itoa(iv.ConnNumber),
			"driverSequence":    iv.Seq,
		}
		// the double-bit state as received (DNP3 and IEC number
		// the four states alike: 0 intermediate, 1 off, 2 on, 3 indeterminate)
		if iv.BaseGroup == dnp3util.GroupDoubleBinaryInput {
			if st, err := strconv.Atoi(iv.ValueString); err == nil && st >= 0 && st <= 3 {
				extra["doublePointAtSource"] = st
			}
		}
		update := jsrtdata.SourceDataUpdate{
			ValueAtSource:               iv.Value,
			ValueStringAtSource:         iv.ValueString,
			AsduAtSource:                strconv.Itoa(iv.Group) + " " + strconv.Itoa(iv.Variation),
			CauseOfTransmissionAtSource: strconv.Itoa(iv.COT),
			TimeTagAtSource:             bson.DateTime(sourceTime),
			TimeTagAtSourceOk:           iv.TimeTagOk && sourceTime != 0,
			TimeTag:                     bson.DateTime(serverTime),
			NotTopicalAtSource:          iv.Quality.NotTopical(),
			InvalidAtSource:             iv.Quality.Invalid(),
			OverflowAtSource:            iv.Quality.Overflow(),
			BlockedAtSource:             iv.Quality.Blocked(),
			SubstitutedAtSource:         iv.Quality.Substituted(),
			Extra:                       extra,
		}.SetDoc()

		writes = append(writes, mongo.NewUpdateOneModel().SetFilter(filter).SetUpdate(update))
	}

	if len(inserts) > 0 {
		tctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		_, err := rtd.InsertMany(tctx, inserts, options.InsertMany().SetOrdered(false))
		cancel()
		if err := settleInserts(ctx, rtd, created, err); err != nil {
			return err
		}
	}
	if len(writes) > 0 {
		tctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		// Ordering is only needed when the batch carries more than one value
		// for a point, which after the queue's coalescing means an event
		// sequence. Unordered execution would then leave which value survives
		// in the document up to the server; ordered execution is sequential
		// and much slower, so it is used only when it buys something.
		_, err := rtd.BulkWrite(tctx, writes, options.BulkWrite().SetOrdered(hasDuplicates))
		cancel()
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) && len(writes) > 500 {
				jslog.Log(jslog.LevelNoLog,
					"processMongo: a bulk write of %d values timed out. Check that realtimeData "+
						"carries the index on (protocolSourceConnectionNumber, "+
						"protocolSourceCommonAddress, protocolSourceObjectAddress); without it "+
						"every update scans the collection.", len(writes))
			}
			return err
		}
	}
	return nil
}

// settleInserts decides, after the tag inserts of a batch, which of the new
// addresses really have a tag now.
//
// autoCreateFor marks an address as created when it builds the document, so
// the same point is not built twice in one batch. A document the server did
// not take must be unmarked, or the point never gets a tag until the driver
// restarts. A failure of the whole call (the server unreachable, a timeout)
// unmarks every document and is returned, so the batch is retried. A failed
// document is one of two things: a duplicate key because the tag exists —
// another node created it, which is fine — or anything else, a key collision
// included. Which one is settled by looking for the point itself.
func settleInserts(ctx context.Context, rtd *mongo.Collection, created []newTag, err error) error {
	if err == nil {
		return nil
	}
	var bwe mongo.BulkWriteException
	if !errors.As(err, &bwe) || bwe.WriteConcernError != nil || len(bwe.WriteErrors) == 0 {
		for _, t := range created {
			t.unmark()
		}
		return fmt.Errorf("inserting new tags: %w", err)
	}
	for _, we := range bwe.WriteErrors {
		if we.Index < 0 || we.Index >= len(created) {
			continue
		}
		t := created[we.Index]
		if tagExists(ctx, rtd, t) {
			continue
		}
		jslog.Log(jslog.LevelBasic, "%s - Tag for group %d address %d not created: %v",
			t.conn.Name, t.key[0], t.key[1], we.Message)
		t.unmark()
	}
	return nil
}

// tagExists reports whether the point a new tag was for already has one.
func tagExists(ctx context.Context, rtd *mongo.Collection, t newTag) bool {
	tctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	n, err := rtd.CountDocuments(tctx, bson.M{
		"protocolSourceConnectionNumber": t.conn.ProtocolConnectionNumber,
		"protocolSourceCommonAddress":    t.key[0],
		"protocolSourceObjectAddress":    t.key[1],
	})
	return err == nil && n > 0
}

// invalidatePoints marks the supervised points of a connection invalid after
// its link drops. Port of the ChannelListener::OnStateChange handler.
func (e *Engine) invalidatePoints(ctx context.Context, rtd *mongo.Collection, connNumber int) error {
	tctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	_, err := rtd.UpdateMany(tctx,
		bson.M{"protocolSourceConnectionNumber": connNumber, "origin": "supervised", "substituted": bson.M{"$ne": true}},
		bson.M{"$set": bson.M{"invalid": true, "timeTag": jsmongo.Now()}})
	if err != nil {
		return fmt.Errorf("invalidating the points of connection %d: %w", connNumber, err)
	}
	// the operator's value of a substituted point stays valid; the loss is kept
	// in its source data, restored when the substitution ends
	_, err = rtd.UpdateMany(tctx,
		bson.M{"protocolSourceConnectionNumber": connNumber, "origin": "supervised", "substituted": true, "sourceDataUpdate": bson.M{"$type": "object"}},
		bson.M{"$set": bson.M{"sourceDataUpdate.invalidAtSource": true}})
	if err != nil {
		return fmt.Errorf("invalidating the substituted points of connection %d: %w", connNumber, err)
	}
	return nil
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
