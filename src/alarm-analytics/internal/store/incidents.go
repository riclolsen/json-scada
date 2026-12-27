/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package store

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"alarm-analytics/internal/scada"
)

// IncidentsCollection holds the alarm incidents. alarmsData is never written.
const IncidentsCollection = "alarmIncidents"

// MaxIncidentAlarms is the most alarms listed in an incident. The others stay
// as rows of the alarm list.
const MaxIncidentAlarms = 5000

// Status of an incident.
const (
	IncidentOpen   = "open"   // new alarms still join
	IncidentClosed = "closed" // no new alarms, except late ones
	IncidentEnded  = "ended"  // every alarm is inactive and acknowledged
	IncidentMerged = "merged" // see mergedInto
)

// Kind of an incident.
const (
	KindEvent        = "event"
	KindReconnection = "reconnection" // changes found after a reconnection
)

// Reason is why a cause is proposed.
type Reason struct {
	Code string  `bson:"code"`
	N    float64 `bson:"n"`
	Of   float64 `bson:"of"`
}

// Cause is a proposed root cause.
type Cause struct {
	PointKey    float64  `bson:"pointKey"`
	Tag         string   `bson:"tag"`
	Description string   `bson:"description"`
	Group1      string   `bson:"group1"`
	Confidence  string   `bson:"confidence"`
	Explains    float64  `bson:"explains"`
	Reasons     []Reason `bson:"reasons"`
}

// Station counts the alarms of an incident in a group1, so that a user
// restricted to some stations gets their own numbers.
type Station struct {
	Group1     string  `bson:"group1"`
	Protection float64 `bson:"protection"`
	Breakers   float64 `bson:"breakers"`
	Limits     float64 `bson:"limits"`
	Others     float64 `bson:"others"`
}

// Incident is a document of alarmIncidents. server_realtime_auth reads it and
// writes only removed and alarmIds, to take an alarm out.
type Incident struct {
	ID               bson.ObjectID   `bson:"_id"`
	Status           string          `bson:"status"`
	Kind             string          `bson:"kind"`
	Title            string          `bson:"title"`
	Connection       string          `bson:"connection"` // of a reconnection
	Group1List       []string        `bson:"group1List"`
	Stations         []Station       `bson:"stations"`
	TimeBegin        time.Time       `bson:"timeBegin"`
	TimeLast         time.Time       `bson:"timeLast"`
	AlarmCount       float64         `bson:"alarmCount"`
	AlarmIDs         []bson.ObjectID `bson:"alarmIds"`
	HighestPriority  float64         `bson:"highestPriority"`
	Causes           []Cause         `bson:"causes"`
	ProtectionPoints []float64       `bson:"protectionPoints"`
	BreakerPoints    []float64       `bson:"breakerPoints"`
	MayHoldOthers    bool            `bson:"mayHoldOthers"`
	MergedInto       *bson.ObjectID  `bson:"mergedInto"`
	EngineVersion    string          `bson:"engineVersion"`
	Removed          []bson.ObjectID `bson:"removed,omitempty"`
}

func (m Mongo) incidents() *mongo.Collection { return m.DB.Collection(IncidentsCollection) }

// notDone selects the incidents that the viewers show.
var notDone = bson.M{"$in": bson.A{IncidentOpen, IncidentClosed}}

// pending selects the alarms that keep an incident from ending.
var pending = bson.A{bson.M{"active": true}, bson.M{"ack": 0}}

// EnsureIncidentIndexes creates the indexes of alarmIncidents (also in
// mongo_seed/b_create-db.js).
func (m Mongo) EnsureIncidentIndexes(ctx context.Context) error {
	_, err := m.incidents().Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "status", Value: 1}, {Key: "timeBegin", Value: -1}},
			Options: options.Index().SetName("alarmIncidentsStatusIndex")},
		{Keys: bson.D{{Key: "timeBegin", Value: -1}}, Options: options.Index().SetName("alarmIncidentsTimeIndex")},
	})
	return err
}

// SaveIncident writes an incident. The alarms that an operator removed stay
// out, even when the removal happens at the same time. in.Removed adds to those
// of the document.
func (m Mongo) SaveIncident(ctx context.Context, in Incident) error {
	if len(in.AlarmIDs) > MaxIncidentAlarms {
		in.AlarmIDs = in.AlarmIDs[:MaxIncidentAlarms]
	}
	raw, err := bson.Marshal(in)
	if err != nil {
		return err
	}
	var doc bson.M
	if err := bson.Unmarshal(raw, &doc); err != nil {
		return err
	}
	delete(doc, "_id")
	delete(doc, "removed")
	set := bson.M{}
	for k, v := range doc {
		set[k] = bson.M{"$literal": v} // a name can start with $
	}
	removed := bson.M{"$ifNull": bson.A{"$removed", bson.A{}}}
	if len(in.Removed) > 0 {
		removed = bson.M{"$setUnion": bson.A{removed, bson.M{"$literal": in.Removed}}}
		set["removed"] = removed
	}
	set["alarmIds"] = bson.M{"$filter": bson.M{"input": bson.M{"$literal": orEmpty(in.AlarmIDs)},
		"cond": bson.M{"$not": bson.A{bson.M{"$in": bson.A{"$$this", removed}}}}}}
	_, err = m.incidents().UpdateOne(ctx, bson.M{"_id": in.ID}, mongo.Pipeline{
		{{Key: "$set", Value: set}},
		{{Key: "$set", Value: bson.M{"alarmCount": bson.M{"$toDouble": bson.M{"$size": "$alarmIds"}}}}},
	}, options.UpdateOne().SetUpsert(true))
	return err
}

// MergeIncident marks an incident whose alarms are now in another one.
func (m Mongo) MergeIncident(ctx context.Context, id, into bson.ObjectID) error {
	_, err := m.incidents().UpdateOne(ctx, bson.M{"_id": id},
		bson.M{"$set": bson.M{"status": IncidentMerged, "mergedInto": into}})
	return err
}

// RecentIncidents returns the incidents that began after a time and were not
// merged, the oldest first.
func (m Mongo) RecentIncidents(ctx context.Context, after time.Time) ([]Incident, error) {
	cur, err := m.incidents().Find(ctx, bson.M{"timeBegin": bson.M{"$gte": after}, "status": bson.M{"$ne": IncidentMerged}},
		options.Find().SetSort(bson.D{{Key: "timeBegin", Value: 1}, {Key: "_id", Value: 1}}))
	if err != nil {
		return nil, err
	}
	var out []Incident
	return out, cur.All(ctx, &out)
}

// RemovedAlarms returns the alarms that operators took out of the incidents
// that began after a time.
func (m Mongo) RemovedAlarms(ctx context.Context, after time.Time) ([]bson.ObjectID, error) {
	return m.removed(ctx, bson.M{"timeBegin": bson.M{"$gte": after}, "removed.0": bson.M{"$exists": true}})
}

// RemovedFrom returns the alarms that operators took out of some incidents.
func (m Mongo) RemovedFrom(ctx context.Context, incidents []bson.ObjectID) ([]bson.ObjectID, error) {
	return m.removed(ctx, bson.M{"_id": bson.M{"$in": incidents}})
}

func (m Mongo) removed(ctx context.Context, filter bson.M) ([]bson.ObjectID, error) {
	cur, err := m.incidents().Find(ctx, filter,
		options.Find().SetProjection(bson.M{"removed": 1}))
	if err != nil {
		return nil, err
	}
	var docs []Incident
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	var out []bson.ObjectID
	for _, d := range docs {
		out = append(out, d.Removed...)
	}
	return out, nil
}

// EndIncidents ends the incidents whose alarms are all inactive and
// acknowledged, and returns how many are left. witness holds for each incident
// an alarm that was not: the members are only read when that one changed.
// open tells the incidents that still take alarms.
func (m Mongo) EndIncidents(ctx context.Context, witness map[bson.ObjectID]bson.ObjectID, open func(bson.ObjectID) bool) (int, error) {
	type header struct {
		ID     bson.ObjectID `bson:"_id"`
		Status string        `bson:"status"`
	}
	idOnly := bson.M{"_id": 1}
	cur, err := m.incidents().Find(ctx, bson.M{"status": notDone}, options.Find().SetProjection(bson.M{"status": 1}))
	if err != nil {
		return 0, err
	}
	var all []header
	if err := cur.All(ctx, &all); err != nil {
		return 0, err
	}
	known := map[bson.ObjectID]bool{}
	ids := []bson.ObjectID{}
	for _, h := range all {
		known[h.ID] = true
		if w, ok := witness[h.ID]; ok {
			ids = append(ids, w)
		}
	}
	for id := range witness {
		if !known[id] {
			delete(witness, id)
		}
	}
	still := map[bson.ObjectID]bool{}
	if len(ids) > 0 {
		cur, err := m.alarms().Find(ctx, bson.M{"_id": bson.M{"$in": ids}, "$or": pending}, options.Find().SetProjection(idOnly))
		if err != nil {
			return 0, err
		}
		var rows []header
		if err := cur.All(ctx, &rows); err != nil {
			return 0, err
		}
		for _, r := range rows {
			still[r.ID] = true
		}
	}
	left := 0
	for _, h := range all {
		status := h.Status
		if !open(h.ID) {
			status = IncidentClosed // also one left open by a service that stopped
			if w, ok := witness[h.ID]; !ok || !still[w] {
				ended, err := m.ended(ctx, h.ID, witness)
				if err != nil {
					return left, err
				}
				if ended {
					status = IncidentEnded
				}
			}
		}
		if status != h.Status {
			if _, err := m.incidents().UpdateOne(ctx, bson.M{"_id": h.ID, "status": h.Status},
				bson.M{"$set": bson.M{"status": status}}); err != nil {
				return left, err
			}
		}
		if status != IncidentEnded {
			left++
		}
	}
	return left, nil
}

// ended looks for a member that is active or not acknowledged, and keeps it.
func (m Mongo) ended(ctx context.Context, id bson.ObjectID, witness map[bson.ObjectID]bson.ObjectID) (bool, error) {
	var in struct {
		AlarmIDs []bson.ObjectID `bson:"alarmIds"`
	}
	err := m.incidents().FindOne(ctx, bson.M{"_id": id},
		options.FindOne().SetProjection(bson.M{"alarmIds": 1})).Decode(&in)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return false, err
	}
	var row struct {
		ID bson.ObjectID `bson:"_id"`
	}
	err = m.alarms().FindOne(ctx, bson.M{"_id": bson.M{"$in": orEmpty(in.AlarmIDs)}, "$or": pending},
		options.FindOne().SetProjection(bson.M{"_id": 1})).Decode(&row)
	if errors.Is(err, mongo.ErrNoDocuments) {
		delete(witness, id)
		return true, nil
	}
	if err == nil {
		witness[id] = row.ID
	}
	return false, err
}

func orEmpty(ids []bson.ObjectID) []bson.ObjectID {
	if ids == nil {
		return []bson.ObjectID{}
	}
	return ids
}

// DeleteOldIncidents removes the ended incidents older than the retention of
// the alarms.
func (m Mongo) DeleteOldIncidents(ctx context.Context, now time.Time) error {
	var set bson.M
	err := m.DB.Collection("systemSettings").FindOne(ctx, bson.M{"key": "global"},
		options.FindOne().SetProjection(bson.M{"alarmsRetentionDays": 1})).Decode(&set)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return err
	}
	days := jsmongo.GetDouble(set, "alarmsRetentionDays", 60)
	if !(days >= 1) { // the rules of the data processor
		days = 60
	}
	_, err = m.incidents().DeleteMany(ctx, bson.M{"status": bson.M{"$in": bson.A{IncidentEnded, IncidentMerged}},
		"timeBegin": bson.M{"$lt": now.AddDate(0, 0, -int(min(days, 36500)))}})
	return err
}

// Alarm is an alarmsData document, with the fields the correlator reads.
type Alarm struct {
	ID       bson.ObjectID `bson:"_id"`
	Key      any           `bson:"pointKey"`
	Tag      string        `bson:"tag"`
	Time     time.Time     `bson:"timeTag"`
	Source   any           `bson:"timeTagAtSource"`
	SourceOK any           `bson:"timeTagAtSourceOk"`
	Active   bool          `bson:"active"`
	Normal   any           `bson:"timeTagNormal"`
	Value    any           `bson:"value"`
}

var alarmFields = bson.M{"pointKey": 1, "tag": 1, "timeTag": 1, "timeTagAtSource": 1, "timeTagAtSourceOk": 1,
	"active": 1, "timeTagNormal": 1, "value": 1}

// Alarms calls f with the alarms written from a time, in order, until f
// returns false.
func (m Mongo) Alarms(ctx context.Context, from time.Time, f func(Alarm) bool) error {
	cur, err := m.alarms().Find(ctx, bson.M{"timeTag": bson.M{"$gte": from}},
		options.Find().SetProjection(alarmFields).SetSort(bson.D{{Key: "timeTag", Value: 1}}).SetBatchSize(2000))
	if err != nil {
		return err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var a Alarm
		if err := cur.Decode(&a); err != nil {
			continue // not written by the processor
		}
		if !f(a) {
			return nil
		}
	}
	return cur.Err()
}

// CountAlarms counts the alarms of a period in the index, without reading them.
func (m Mongo) CountAlarms(ctx context.Context, from, to time.Time) (int, error) {
	n, err := m.alarms().CountDocuments(ctx, bson.M{"timeTag": bson.M{"$gte": from, "$lt": to}})
	return int(n), err
}

// NewestAlarms returns the time of the n-th newest alarm after a time, or that
// time when there are fewer.
func (m Mongo) NewestAlarms(ctx context.Context, after time.Time, n int) (time.Time, error) {
	var a Alarm
	err := m.alarms().FindOne(ctx, bson.M{"timeTag": bson.M{"$gte": after}}, options.FindOne().
		SetSort(bson.D{{Key: "timeTag", Value: -1}}).SetSkip(int64(n)).SetProjection(bson.M{"timeTag": 1})).Decode(&a)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return after, nil
	}
	return a.Time, err
}

// linkTag is the communication status tag of a connection, which the data
// processor keeps.
var linkTag = regexp.MustCompile(`^_System\.Conn\.(.+)\.Status$`)

// notWord are the characters that the data processor replaces in it.
var notWord = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// LinkOf returns the connection name in a status tag, "" for any other tag.
func LinkOf(tag string) string {
	if m := linkTag.FindStringSubmatch(tag); m != nil {
		return m[1]
	}
	return ""
}

// LinkName is the name of a connection as its status tag has it.
func LinkName(name string) string {
	if s := notWord.ReplaceAllString(strings.TrimSpace(name), "_"); s != "" {
		return s
	}
	return "_"
}

// LinkTag is the status tag of a connection.
func LinkTag(name string) string { return "_System.Conn." + LinkName(name) + ".Status" }

// LinkState is what the status tag of a connection tells.
type LinkState struct {
	Up    bool
	Since time.Time
}

// LinkStates reads status tags. Those that do not exist or are invalid are left
// out.
func (m Mongo) LinkStates(ctx context.Context, tags []string) (map[string]LinkState, error) {
	docs, err := jsmongo.FindAll(ctx, m.points(), bson.M{"tag": bson.M{"$in": tags}},
		options.Find().SetProjection(bson.M{"tag": 1, "value": 1, "invalid": 1, "timeTag": 1, "timeTagAlarm": 1}))
	if err != nil {
		return nil, err
	}
	out := map[string]LinkState{}
	for _, d := range docs {
		since := jsmongo.GetTime(d, "timeTag")
		if since.IsZero() || jsmongo.GetBool(d, "invalid", false) {
			continue
		}
		out[jsmongo.GetString(d, "tag", "")] = LinkState{jsmongo.GetDouble(d, "value", 0) != 0, since}
	}
	return out, nil
}

// ConnectionNames returns the names of the connections by number.
func (m Mongo) ConnectionNames(ctx context.Context) (map[int]string, error) {
	docs, err := jsmongo.FindAll(ctx, m.DB.Collection(jsmongo.ProtocolConnectionsCollectionName), bson.M{},
		options.Find().SetProjection(bson.M{"name": 1, "protocolConnectionNumber": 1}))
	if err != nil {
		return nil, err
	}
	out := make(map[int]string, len(docs))
	for _, d := range docs {
		out[jsmongo.GetInt(d, "protocolConnectionNumber", 0)] = jsmongo.GetString(d, "name", "")
	}
	return out, nil
}

// AlarmPoints reads points by their keys. The IDs are left empty.
func (m Mongo) AlarmPoints(ctx context.Context, keys []float64) (map[float64]*scada.Point, error) {
	docs, err := jsmongo.FindAll(ctx, m.points(), bson.M{"_id": bson.M{"$in": keys}}, options.Find().SetProjection(bson.M{
		"tag": 1, "description": 1, "group1": 1, "group2": 1, "group3": 1, "type": 1, "unit": 1, "priority": 1,
		"alarmState": 1, "isEvent": 1, "stateTextTrue": 1, "commandOfSupervised": 1, "protocolSourceConnectionNumber": 1}))
	if err != nil {
		return nil, err
	}
	out := make(map[float64]*scada.Point, len(docs))
	for _, d := range docs {
		out[jsmongo.GetDouble(d, "_id", 0)] = &scada.Point{Tag: jsmongo.GetString(d, "tag", ""),
			Description: jsmongo.GetString(d, "description", ""), Group1: jsmongo.GetString(d, "group1", ""),
			Group2: jsmongo.GetString(d, "group2", ""), Group3: jsmongo.GetString(d, "group3", ""),
			Digital: jsmongo.GetString(d, "type", "") == "digital", Unit: jsmongo.GetString(d, "unit", ""),
			Priority: jsmongo.GetInt(d, "priority", 0), AlarmState: jsmongo.GetInt(d, "alarmState", -1),
			IsEvent: jsmongo.GetBool(d, "isEvent", false), StateOn: jsmongo.GetString(d, "stateTextTrue", ""),
			HasCommand: jsmongo.GetDouble(d, "commandOfSupervised", 0) != 0,
			Connection: jsmongo.GetInt(d, "protocolSourceConnectionNumber", 0)}
	}
	return out, nil
}
