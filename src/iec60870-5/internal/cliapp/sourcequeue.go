/*
 * IEC 60870-5-101/104 protocol drivers for {json:scada} - source data queue
 * {json:scada} - Copyright (c) 2020 - 2026 - Ricardo L. Olsen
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

// EXPERIMENTAL append-only source data queue.
//
// Instead of a $set of realtimeData.sourceDataUpdate (one update of a ~2 KB
// document, rewritten again by cs_data_processor right after, plus an
// updateLookup per change event), each acquired value of a known point is
// inserted as {timeTag, pointKey, sourceDataUpdate} into the collection
// sourceDataQueue (expired by a TTL index), which cs_data_processor (Go or
// Node.js) polls: no realtimeData write conflicts and no per-event lookups. Values of points not (yet) in the address map keep
// using the realtimeData update path.

package cliapp

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"iec60870-5/internal/conv"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

// SourceDataQueueCollectionName is the append-only queue of raw values.
const SourceDataQueueCollectionName = "sourceDataQueue"

// sourceDataQueueTTL is how long queued values are kept (TTL index on
// timeTag). A capped collection was measured to serialize inserts at ~9k/s;
// a regular collection took 30k/s on the same server.
const sourceDataQueueTTL = 3600

// pointMapRetry is the shortest interval between address map reloads caused
// by values of unmapped addresses.
const pointMapRetry = 10 * time.Second

// EnableSourceQueue switches the writer to the source data queue.
func (e *Engine) EnableSourceQueue() {
	e.sourceQueue = true
}

// ensureSourceDataQueue creates the queue collection when missing, with a
// TTL index on timeTag. An existing collection is kept as it is.
func ensureSourceDataQueue(db *mongo.Database) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err := db.CreateCollection(ctx, SourceDataQueueCollectionName)
	var ce mongo.CommandError
	if err != nil && !(errors.As(err, &ce) && ce.Code == 48) { // 48 = NamespaceExists
		jslog.Log(jslog.LevelBasic, "%s", "Mongo - Error creating "+SourceDataQueueCollectionName+": "+err.Error())
	}
	_, err = db.Collection(SourceDataQueueCollectionName).Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "timeTag", Value: 1}},
		Options: options.Index().SetExpireAfterSeconds(sourceDataQueueTTL),
	})
	if err != nil {
		jslog.Log(jslog.LevelBasic, "%s", "Mongo - Error creating "+SourceDataQueueCollectionName+" TTL index: "+err.Error())
	}
}

// loadPointKeys (re)loads the {CA, IOA} -> _id map of every connection.
// Writer goroutine only.
func (e *Engine) loadPointKeys(colRt *mongo.Collection) {
	e.pointsLoadedAt = time.Now()
	for _, c := range e.Conns {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		cur, err := colRt.Find(ctx,
			bson.M{"protocolSourceConnectionNumber": c.Cfg.ProtocolConnectionNumber},
			options.Find().SetProjection(bson.M{
				"_id":                         1,
				"protocolSourceCommonAddress": 1,
				"protocolSourceObjectAddress": 1,
			}))
		if err != nil {
			cancel()
			jslog.Log(jslog.LevelBasic, "%s", c.Cfg.Name+" - Error loading point keys: "+err.Error())
			continue
		}
		m := map[[2]int]interface{}{}
		for cur.Next(ctx) {
			var doc bson.M
			if cur.Decode(&doc) == nil {
				ca := int(jsmongo.GetU32(doc, "protocolSourceCommonAddress", 0))
				ioa := int(jsmongo.GetU32(doc, "protocolSourceObjectAddress", 0))
				m[[2]int{ca, ioa}] = doc["_id"]
			}
		}
		cur.Close(ctx)
		cancel()
		c.pointKeys = m
		jslog.Log(jslog.LevelBasic, "%s - Source data queue: %d point keys.", c.Cfg.Name, len(m))
	}
}

// splitQueued separates the values of mapped points, returned as queue
// documents, from the rest, which keep the realtimeData update path.
func (e *Engine) splitQueued(colRt *mongo.Collection, vals []conv.IecValue) ([]interface{}, []conv.IecValue) {
	queued := make([]interface{}, 0, len(vals))
	rest := vals[:0:0]
	missed := false
	for _, iv := range vals {
		c := e.FindConn(iv.ConnNumber)
		var id interface{}
		ok := false
		if c != nil && c.pointKeys != nil {
			id, ok = c.pointKeys[[2]int{iv.CommonAddress, iv.Address}]
		}
		if !ok {
			missed = true
			rest = append(rest, iv)
			continue
		}
		sdu := e.sourceDataUpdateDoc(iv)["$set"].(bson.M)["sourceDataUpdate"]
		queued = append(queued, bson.D{
			{Key: "timeTag", Value: iv.ServerTimestamp}, // TTL
			{Key: "pointKey", Value: id},
			{Key: "sourceDataUpdate", Value: sdu},
		})
	}
	if missed && time.Since(e.pointsLoadedAt) > pointMapRetry {
		// new tags (autoCreateTags or configuration) are picked up here;
		// the values that missed still go through the update path
		e.loadPointKeys(colRt)
	}
	return queued, rest
}
