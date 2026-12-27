/*
 * Shared {json:scada} driver support library, in Go.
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

package jsscan

import (
	"context"
	"errors"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	// markTimes is how many cycles in a row the points with the scan off are
	// checked after a change of the entries: a value that was already on its
	// way when the scan went off can arrive after the first mark.
	markTimes = 3

	// sourceQueueCollection holds the values in the experimental queue mode.
	sourceQueueCollection = "sourceDataQueue"
)

// mark shows the points with the scan off as invalid, not topical and
// blocked. A point already marked (restart, takeover) is not written again.
func (l *Loader) mark(db *mongo.Database) {
	if l.marks == 0 {
		return
	}
	l.marks--
	if len(l.off) == 0 {
		l.marks = 0
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
	defer cancel()
	n, err := markOff(ctx, db, l.off)
	if err != nil {
		l.marks++ // again in the next cycle
		jslog.Log(jslog.LevelBasic, "Suppressed points - Error marking the points with the scan off: %v", err)
	} else if n > 0 {
		jslog.Log(jslog.LevelBasic, "Suppressed points - Scan off: %d points marked", n)
	}
}

func markOff(ctx context.Context, db *mongo.Database, ids []any) (int, error) {
	points := db.Collection(jsmongo.RealtimeDataCollectionName)
	cur, err := points.Find(ctx, bson.M{"_id": bson.M{"$in": ids}, "$or": bson.A{
		bson.M{"invalid": bson.M{"$ne": true}, "substituted": bson.M{"$ne": true}},
		bson.M{"blockedAtSource": bson.M{"$ne": true}, "substituted": bson.M{"$ne": true}},
		bson.M{"substituted": true, "sourceDataUpdate.blockedAtSource": false},
	}}, options.Find().SetProjection(bson.M{"sourceDataUpdate": 1, "substituted": 1}))
	if err != nil {
		return 0, err
	}
	var docs []bson.M
	if err := cur.All(ctx, &docs); err != nil || len(docs) == 0 {
		return 0, err
	}
	// with the queue the update kept in the point can be an old one
	err = db.Collection(sourceQueueCollection).FindOne(ctx, bson.M{}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return 0, err
	}
	queued := err == nil
	now := time.Now()
	models := make([]mongo.WriteModel, 0, len(docs))
	for _, d := range docs {
		if f, u := markUpdate(d, queued, now); u != nil {
			models = append(models, mongo.NewUpdateOneModel().SetFilter(f).SetUpdate(bson.M{"$set": u}))
		}
	}
	if len(models) == 0 {
		return 0, nil
	}
	res, err := points.BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false))
	if err != nil {
		return 0, err
	}
	return int(res.MatchedCount), nil
}

// markUpdate is the update that marks a point. It hands the last source update
// to the data processor again (rangeCheck: not a new event), with the quality
// of a point that is not scanned, so that the historian and the other
// listeners get it too. The whole sourceDataUpdate is replaced, since the
// processors do not see an update of its fields.
func markUpdate(d bson.M, queued bool, now time.Time) (filter, set bson.M) {
	filter, set = bson.M{"_id": d["_id"]}, bson.M{}
	substituted := jsmongo.GetBool(d, "substituted", false)
	if !substituted {
		// a protection event in the OFF state is not changed by the processor
		set["invalid"], set["notTopicalAtSource"], set["blockedAtSource"], set["timeTag"] = true, true, true, now
		filter["substituted"] = bson.M{"$ne": true}
	}
	if source := jsmongo.GetDoc(d, "sourceDataUpdate"); !queued && source["timeTag"] != nil && !jsmongo.GetBool(source, "isHistorical", false) {
		next := bson.M{}
		for k, v := range source {
			next[k] = v
		}
		next["invalidAtSource"], next["notTopicalAtSource"], next["blockedAtSource"] = true, true, true
		next["timeTag"] = now
		next["rangeCheck"] = float64(now.UnixMilli())
		set["sourceDataUpdate"] = next
		filter["sourceDataUpdate.timeTag"] = source["timeTag"] // never over a newer one
	}
	if len(set) == 0 {
		return nil, nil
	}
	return filter, set
}
