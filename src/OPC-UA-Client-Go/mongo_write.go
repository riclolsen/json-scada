/*
 * OPC-UA Client Protocol driver for {json:scada}, in Go.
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

// Delivery of the writer's batches: acknowledged, in order, and made again
// after a failure without repeating what MongoDB had already applied
// (deviation D46). Also the write that marks a measurement invalid when the
// server reports a bad status and no value.

package main

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsrtdata"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// sequenceField numbers the writes of the driver. It grows across restarts,
// as it starts from the clock.
const sequenceField = "driverSequence"

var writeSequence atomic.Int64

func init() { writeSequence.Store(time.Now().UnixNano()) }

// maxWriteAttempts bounds the retries of a batch that fails for a reason
// waiting will not mend. A lost or unreachable server is retried for as
// long as it takes: the queue is bounded by DataBufferLimit meanwhile.
const maxWriteAttempts = 5

var writeRetryPause = time.Second

// bulkWriter makes one ordered bulk write.
type bulkWriter func(ctx context.Context, models []mongo.WriteModel) error

// sourceDataUpdateOf is the sourceDataUpdate a write sets, nil for any other
// write.
func sourceDataUpdateOf(m mongo.WriteModel) (*mongo.UpdateOneModel, bson.M) {
	u, ok := m.(*mongo.UpdateOneModel)
	if !ok {
		return nil, nil
	}
	update, _ := u.Update.(bson.M)
	set, _ := update["$set"].(bson.M)
	sdu, _ := set["sourceDataUpdate"].(bson.M)
	return u, sdu
}

// stampSequence numbers an update.
func stampSequence(m mongo.WriteModel) {
	if _, sdu := sourceDataUpdateOf(m); sdu != nil {
		sdu[sequenceField] = writeSequence.Add(1)
	}
}

// guardReplay makes each update apply only if the point does not already
// hold it or a later one. Only for writes made again: a first write must not
// depend on what a previous run or the other node left in the document.
func guardReplay(models []mongo.WriteModel) {
	for _, m := range models {
		u, sdu := sourceDataUpdateOf(m)
		if sdu == nil {
			continue
		}
		if filter, ok := u.Filter.(bson.M); ok {
			filter["sourceDataUpdate."+sequenceField] = bson.M{"$not": bson.M{"$gte": sdu[sequenceField]}}
		}
	}
}

// transientWriteError reports a failure that a later attempt can get past.
func transientWriteError(err error) bool {
	if mongo.IsNetworkError(err) || mongo.IsTimeout(err) || errors.Is(err, mongo.ErrClientDisconnected) {
		return true
	}
	var se mongo.ServerError
	if errors.As(err, &se) {
		if se.HasErrorLabel("RetryableWriteError") {
			return true
		}
		// not primary, stepping down, shutting down
		for _, code := range []int{91, 189, 10107, 11600, 11602, 13435, 13436} {
			if se.HasErrorCode(code) {
				return true
			}
		}
	}
	return false
}

// deliver writes the models in order until MongoDB has them, the node stops
// being active or the context ends. A write MongoDB refuses by itself (a
// duplicate tag, an oversized document) is logged and skipped.
func deliver(ctx context.Context, write bulkWriter, models []mongo.WriteModel) {
	failures := 0
	for len(models) > 0 && ctx.Err() == nil {
		if !redundancy.Active() {
			jslog.Log(jslog.LevelNoLog, "MongoDB - %d writes discarded, this node is on standby", len(models))
			return
		}
		err := write(ctx, models)
		if err == nil {
			return
		}
		jslog.Log(jslog.LevelNoLog, "MongoDB - Bulk write error - %v", err)

		var bwe mongo.BulkWriteException
		if errors.As(err, &bwe) && len(bwe.WriteErrors) > 0 {
			// Ordered: everything before the refused write was applied,
			// nothing after it was tried.
			if i := bwe.WriteErrors[0].Index; i >= 0 && i < len(models) {
				models = models[i+1:]
				failures = 0
				continue
			}
		}

		// The outcome is unknown.
		guardReplay(models)
		if !transientWriteError(err) {
			if failures++; failures >= maxWriteAttempts {
				jslog.Log(jslog.LevelNoLog, "MongoDB - %d writes discarded after %d attempts", len(models), failures)
				return
			}
		}
		if !sleepCtx(ctx, writeRetryPause) {
			return
		}
	}
}

// invalidationModel rewrites the last sourceDataUpdate of a point with its
// quality marked invalid, keeping the measurement. Nil when the point has no
// tag or is already invalid. The data processor only sees a sourceDataUpdate
// replaced as a whole, so the stored one is read back first.
func invalidationModel(ctx context.Context, coll *mongo.Collection, ov OPCValue) (mongo.WriteModel, error) {
	filter := jsrtdata.SupervisedFilter(float64(ov.ConnNumber), ov.Address)
	if ov.PointKey != nil {
		filter["_id"] = ov.PointKey
	}
	var doc bson.M
	err := coll.FindOne(ctx, filter, options.FindOne().SetProjection(bson.M{
		"sourceDataUpdate": 1, "value": 1, "valueString": 1, "valueJson": 1,
	})).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return invalidateModel(ov, filter, doc), nil
}

// invalidateModel is invalidationModel once the tag has been read.
func invalidateModel(ov OPCValue, filter, doc bson.M) mongo.WriteModel {
	sdu := bson.M{}
	for k, v := range jsmongo.GetDoc(doc, "sourceDataUpdate") {
		sdu[k] = v
	}
	if invalid, _ := sdu["invalidAtSource"].(bool); invalid {
		return nil
	}
	if _, ok := sdu["valueAtSource"]; !ok {
		sdu["valueAtSource"] = jsmongo.GetDouble(doc, "value", 0)
		sdu["valueStringAtSource"] = jsmongo.GetString(doc, "valueString", "")
		sdu["valueJsonAtSource"] = jsmongo.GetString(doc, "valueJson", "")
	}
	sdu["invalidAtSource"] = true
	sdu["causeOfTransmissionAtSource"] = "3"
	sdu["timeTag"] = bson.NewDateTimeFromTime(ov.ServerTimestamp)
	sdu["timeTagAtSource"] = nil
	sdu["timeTagAtSourceOk"] = false
	m := mongo.NewUpdateOneModel().SetFilter(filter).
		SetUpdate(bson.M{"$set": bson.M{"sourceDataUpdate": sdu}})
	stampSequence(m)
	return m
}
