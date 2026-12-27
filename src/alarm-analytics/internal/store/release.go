/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	beepPointKey = -1.0
	// lowestPriorityThatBeeps is the one of cs_data_processor.
	lowestPriorityThatBeeps = 1.0

	releaseAttempts = 5
)

// settle is how long a state must last before the service raises its alarm.
// The processor writes the value and the alarm of a change separately: an
// alarm that is not there yet must not be raised twice.
var settle = 500 * time.Millisecond

// Release ends an entry: alarms work again, and a point in alarm raises it.
// An entry whose end was moved since e was read is not released (ErrTaken).
// The steps can be repeated, so a release that was interrupted is finished by
// calling Release again. The same steps are in server_realtime_auth
// (point-suppression.js).
func (m Mongo) Release(ctx context.Context, e Entry, by, reason string) (raised bool, err error) {
	if e.Releasing == nil {
		e.Releasing = &Release{ID: bson.NewObjectID(), At: time.Now(), By: by, Reason: reason}
		res, err := m.entries().UpdateOne(ctx, bson.M{"_id": e.Key, "by": e.By, "until": e.Until, "releasing": nil},
			bson.M{"$set": bson.M{"releasing": e.Releasing}})
		if err != nil {
			return false, err
		}
		if res.MatchedCount == 0 {
			return false, ErrTaken
		}
		// what an operator changed until now
		if err := m.entries().FindOne(ctx, bson.M{"_id": e.Key}).Decode(&e); err != nil {
			return false, err
		}
	} else if time.Since(e.Releasing.At) < staleRelease {
		return false, ErrTaken // being released by somebody
	}
	if e.SetAlarmDisabled {
		if _, err := m.points().UpdateOne(ctx, bson.M{"_id": e.Key, "alarmDisabled": true},
			bson.M{"$set": bson.M{"alarmDisabled": false}}); err != nil {
			return false, err
		}
		if raised, err = m.Recheck(ctx, e); err != nil {
			return false, err
		}
	}
	_, err = m.entries().DeleteOne(ctx, bson.M{"_id": e.Key, "releasing.id": e.Releasing.ID})
	return raised, err
}

// Recheck raises the alarm that a released point missed while it was shelved.
func (m Mongo) Recheck(ctx context.Context, e Entry) (raised bool, err error) {
	if e.Type == "analog" {
		return false, m.rangeCheck(ctx, e.Key)
	}
	return m.raiseDigital(ctx, e.Key, e.Releasing.ID)
}

// missedAlarm reports whether the digital point is in its alarm state
// without an active alarm in the list. known is the alarm in the list.
func (m Mongo) missedAlarm(ctx context.Context, key float64) (point, known bson.M, err error) {
	err = m.points().FindOne(ctx, bson.M{"_id": key}, options.FindOne().SetProjection(bson.M{"sourceDataUpdate": 0})).Decode(&point)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	value, state := jsmongo.GetDouble(point, "value", 0), jsmongo.GetDouble(point, "alarmState", -1)
	if jsmongo.GetString(point, "type", "") != "digital" || jsmongo.GetBool(point, "alarmDisabled", false) ||
		(state != 0 && state != 1) || value != state || (jsmongo.GetBool(point, "isEvent", false) && value == 0) {
		return nil, nil, nil
	}
	err = m.alarms().FindOne(ctx, bson.M{"pointKey": key, "active": true},
		options.FindOne().SetSort(bson.M{"timeTag": -1})).Decode(&known)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return point, nil, nil
	}
	return point, known, err
}

// raiseDigital inserts the alarm of a digital point that stayed in its alarm
// state, as cs_data_processor would have. id is the _id of the alarm, so that
// a repeated call inserts it once.
func (m Mongo) raiseDigital(ctx context.Context, key float64, id bson.ObjectID) (bool, error) {
	for range releaseAttempts {
		point, known, err := m.missedAlarm(ctx, key)
		if point == nil || err != nil {
			return false, err
		}
		value := jsmongo.GetDouble(point, "value", 0)
		if known != nil {
			// raised before the shelving, and never ended: only the state
			// of the point was cleared meanwhile
			if jsmongo.GetInt(known, "ack", 1) == 0 && !jsmongo.GetBool(point, "alarmed", false) {
				_, err = m.points().UpdateOne(ctx, bson.M{"_id": key, "value": value, "alarmed": bson.M{"$ne": true}},
					bson.M{"$set": bson.M{"alarmed": true}})
			}
			return known["_id"] == id, err
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(settle):
		}
		if again, known, err := m.missedAlarm(ctx, key); err != nil {
			return false, err
		} else if again == nil || known != nil || jsmongo.GetDouble(again, "value", 0) != value {
			continue
		}

		now := time.Now()
		res, err := m.points().UpdateOne(ctx, bson.M{"_id": key, "value": value, "alarmDisabled": bson.M{"$ne": true}},
			bson.M{"$set": bson.M{"alarmed": true, "timeTagAlarm": now}})
		if err != nil {
			return false, err
		}
		if res.MatchedCount == 0 {
			continue // it changed: the processor takes care
		}
		doc := alarmDocument(point, value, now)
		up, err := m.alarms().UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$setOnInsert": doc}, options.UpdateOne().SetUpsert(true))
		if err != nil {
			return false, err
		}
		if up.UpsertedCount > 0 {
			if err := m.beep(ctx, point, now); err != nil {
				return true, err
			}
		}
		return true, m.EndIfNormal(ctx, key, id)
	}
	return false, nil
}

// EndIfNormal ends the alarm raised at a release when the point left its
// alarm state while it was being inserted.
func (m Mongo) EndIfNormal(ctx context.Context, key float64, id bson.ObjectID) error {
	var point bson.M
	err := m.points().FindOne(ctx, bson.M{"_id": key},
		options.FindOne().SetProjection(bson.M{"value": 1, "alarmState": 1})).Decode(&point)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return err
	}
	if point != nil && jsmongo.GetDouble(point, "value", 0) == jsmongo.GetDouble(point, "alarmState", -1) {
		return nil
	}
	_, err = m.alarms().UpdateOne(ctx, bson.M{"_id": id, "active": true},
		bson.M{"$set": bson.M{"active": false, "timeTagNormal": time.Now()}})
	return err
}

// alarmDocument has the fields of alarmsData as cs_data_processor writes them
// (alarmlist.go).
func alarmDocument(p bson.M, value float64, now time.Time) bson.D {
	textField := "eventTextFalse"
	if value != 0 {
		textField = "eventTextTrue"
	}
	valueString := jsmongo.GetString(p, "valueString", "")
	text := jsmongo.GetString(p, textField, "")
	if strings.TrimSpace(text) == "" {
		text = valueString
	}
	d := bson.D{}
	for _, k := range []string{"tag", "_id", "group1", "group2", "description", "type", "priority"} {
		name := k
		if k == "_id" {
			name = "pointKey"
		}
		d = append(d, bson.E{Key: name, Value: p[k]})
	}
	return append(d,
		bson.E{Key: "value", Value: value},
		bson.E{Key: "valueString", Value: valueString},
		bson.E{Key: "alarmText", Value: text},
		bson.E{Key: "timeTag", Value: now},
		bson.E{Key: "timeTagAtSource", Value: p["timeTagAtSource"]},
		bson.E{Key: "timeTagAtSourceOk", Value: p["timeTagAtSourceOk"]},
		bson.E{Key: "active", Value: true},
		bson.E{Key: "ack", Value: int32(0)},
		bson.E{Key: "timeTagAck", Value: nil},
		bson.E{Key: "ackUser", Value: nil},
		bson.E{Key: "timeTagNormal", Value: nil})
}

// beep starts the alarm sound, as cs_data_processor does for a new alarm.
func (m Mongo) beep(ctx context.Context, p bson.M, now time.Time) error {
	priority := jsmongo.GetDouble(p, "priority", 0)
	if priority > lowestPriorityThatBeeps {
		return nil
	}
	set := bson.M{"value": 1.0, "valueString": "Beep Active", "timeTag": now}
	if priority == 0 {
		set["beepType"] = 2.0
	}
	_, err := m.points().UpdateOne(ctx, bson.M{"_id": beepPointKey},
		bson.M{"$set": set, "$addToSet": bson.M{"beepGroup1List": p["group1"]}})
	return err
}

// rangeCheck hands the last source update of an analog point to the processor
// again, which then checks the limits. As requestRangeCheck of
// server_realtime_auth (source-resend.js).
func (m Mongo) rangeCheck(ctx context.Context, key float64) error {
	// experimental source queue: the drivers do not keep sourceDataUpdate in
	// the point, the stored one can be old
	err := m.DB.Collection("sourceDataQueue").FindOne(ctx, bson.M{}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if err == nil {
		return nil
	} else if !errors.Is(err, mongo.ErrNoDocuments) {
		return err
	}
	for range releaseAttempts {
		var p bson.M
		err := m.points().FindOne(ctx, bson.M{"_id": key}, options.FindOne().SetProjection(bson.M{
			"sourceDataUpdate": 1, "invalid": 1, "notTopicalAtSource": 1, "substituted": 1})).Decode(&p)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil
		}
		if err != nil {
			return err
		}
		source := jsmongo.GetDoc(p, "sourceDataUpdate")
		if source["timeTag"] == nil || jsmongo.GetBool(p, "substituted", false) || jsmongo.GetBool(source, "isHistorical", false) {
			return nil
		}
		next := bson.M{}
		for k, v := range source {
			next[k] = v
		}
		if jsmongo.GetBool(p, "invalid", false) {
			next["invalidAtSource"] = true
		}
		if jsmongo.GetBool(p, "notTopicalAtSource", false) {
			next["notTopicalAtSource"] = true
		}
		next["rangeCheck"] = float64(time.Now().UnixMilli())
		res, err := m.points().UpdateOne(ctx, bson.M{"_id": key, "sourceDataUpdate.timeTag": source["timeTag"],
			"substituted": bson.M{"$ne": true}, "invalid": p["invalid"]}, bson.M{"$set": bson.M{"sourceDataUpdate": next}})
		if err != nil || res.MatchedCount > 0 {
			return err
		}
	}
	return nil // the source updates the point faster than this: its own values are checked
}
