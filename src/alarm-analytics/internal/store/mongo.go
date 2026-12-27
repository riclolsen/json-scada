/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package store

import (
	"context"
	"errors"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"alarm-analytics/internal/chatter"
)

// Collections of the service.
const (
	PoliciesCollection = "alarmPolicies"
	LogCollection      = "suppressionLog"
	alarmsCollection   = "alarmsData"

	// SettingsID is the document of alarmPolicies with the site settings.
	SettingsID = "settings"

	// logDays is how long the log is kept.
	logDays = 90
	// AutoUser is the author of the automatic entries.
	AutoUser = "auto"
	// staleRelease is the age of a release that nobody is finishing.
	staleRelease = 30 * time.Second
)

// Release marks an entry that is being released.
type Release struct {
	ID     bson.ObjectID `bson:"id"` // also the _id of the alarm raised for it
	At     time.Time     `bson:"at"`
	By     string        `bson:"by"`
	Reason string        `bson:"reason"`
}

// Entry is a document of pointSuppressions. The process API of
// server_realtime_auth writes the same documents: keep both in step.
type Entry struct {
	Key           float64 `bson:"_id"`
	Tag           string  `bson:"tag"`
	Description   string  `bson:"description"`
	Type          string  `bson:"type"`
	Group1        string  `bson:"group1"`
	Connection    float64 `bson:"protocolSourceConnectionNumber"`
	CommonAddress any     `bson:"protocolSourceCommonAddress"`
	ObjectAddress any     `bson:"protocolSourceObjectAddress"`

	Level           float64 `bson:"level"`
	ScanMode        string  `bson:"scanMode"`
	IntervalSeconds float64 `bson:"intervalSeconds"`
	// SetAlarmDisabled tells that alarmDisabled was set for this entry and
	// must be cleared at the release.
	SetAlarmDisabled bool `bson:"setAlarmDisabled"`
	// OperatorSet tells that an operator changed alarmDisabled meanwhile: it
	// is no longer touched.
	OperatorSet bool      `bson:"operatorSet"`
	By          string    `bson:"by"`
	Reason      string    `bson:"reason"`
	Policy      string    `bson:"policy"`
	Changes     float64   `bson:"changes"` // in the window, at the detection
	Since       time.Time `bson:"since"`
	Until       time.Time `bson:"until"`
	NeedsReview bool      `bson:"needsReview"`

	Applying  bool     `bson:"applying,omitempty"` // alarmDisabled is about to be set
	Releasing *Release `bson:"releasing,omitempty"`
}

// Auto reports whether the service made the entry.
func (e Entry) Auto() bool { return e.By == AutoUser }

// ErrTaken is returned when another author changed the entry meanwhile.
var ErrTaken = errors.New("the entry was changed by another author")

// ErrNoPoint is returned for a point that no longer exists.
var ErrNoPoint = errors.New("the point does not exist")

// Mongo keeps the documents of the service.
type Mongo struct{ DB *mongo.Database }

func (m Mongo) entries() *mongo.Collection { return m.DB.Collection(jsscan.CollectionName) }
func (m Mongo) points() *mongo.Collection {
	return m.DB.Collection(jsmongo.RealtimeDataCollectionName)
}
func (m Mongo) alarms() *mongo.Collection { return m.DB.Collection(alarmsCollection) }

// EnsureIndexes creates the index that removes old log documents.
func (m Mongo) EnsureIndexes(ctx context.Context) error {
	_, err := m.DB.Collection(LogCollection).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "timeTag", Value: 1}},
			Options: options.Index().SetName("suppressionLogTTLIndex").SetExpireAfterSeconds(logDays * 86400)},
		{Keys: bson.D{{Key: "pointKey", Value: 1}, {Key: "timeTag", Value: -1}},
			Options: options.Index().SetName("suppressionLogPointIndex")},
	})
	return err
}

// Entries returns the suppressed points.
func (m Mongo) Entries(ctx context.Context) ([]Entry, error) {
	cur, err := m.entries().Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	var out []Entry
	return out, cur.All(ctx, &out)
}

// Throttle stores a new entry of level 1.
func (m Mongo) Throttle(ctx context.Context, e Entry) error {
	_, err := m.entries().InsertOne(ctx, e)
	if mongo.IsDuplicateKeyError(err) {
		return ErrTaken
	}
	return err
}

// Shelve stores the entry with level 2 and stops the alarms of the point. The
// entry is written first: whatever happens later, alarmDisabled never stays
// set without an entry that says so. isNew inserts the entry.
func (m Mongo) Shelve(ctx context.Context, e Entry, isNew bool) (Entry, error) {
	var point struct {
		AlarmDisabled bool `bson:"alarmDisabled"`
	}
	err := m.points().FindOne(ctx, bson.M{"_id": e.Key},
		options.FindOne().SetProjection(bson.M{"alarmDisabled": 1})).Decode(&point)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return e, ErrNoPoint
	}
	if err != nil {
		return e, err
	}
	e.SetAlarmDisabled, e.Applying = !point.AlarmDisabled, !point.AlarmDisabled
	if isNew {
		if err := m.Throttle(ctx, e); err != nil {
			return e, err
		}
	} else {
		set := bson.M{"level": e.Level, "intervalSeconds": e.IntervalSeconds, "until": e.Until,
			"setAlarmDisabled": e.SetAlarmDisabled}
		if e.Applying {
			set["applying"] = true
		}
		res, err := m.entries().UpdateOne(ctx, bson.M{"_id": e.Key, "by": AutoUser,
			"operatorSet": bson.M{"$ne": true}, "releasing": nil}, bson.M{"$set": set})
		if err != nil {
			return e, err
		}
		if res.MatchedCount == 0 {
			return e, ErrTaken
		}
	}
	if e.Applying {
		return e, m.FinishShelve(ctx, &e)
	}
	return e, nil
}

// FinishShelve sets alarmDisabled for an entry that already says so. Both
// documents are written in one transaction: a release or an operator that comes
// between would otherwise leave the alarms disabled without an entry. ErrTaken
// tells that the entry no longer asks for it.
func (m Mongo) FinishShelve(ctx context.Context, e *Entry) error {
	session, err := m.DB.Client().StartSession()
	if err != nil {
		return err
	}
	defer session.EndSession(ctx)
	_, err = session.WithTransaction(ctx, func(ctx context.Context) (any, error) {
		res, err := m.entries().UpdateOne(ctx, bson.M{"_id": e.Key, "setAlarmDisabled": true, "releasing": nil},
			bson.M{"$unset": bson.M{"applying": ""}})
		if err != nil {
			return nil, err
		}
		if res.MatchedCount == 0 {
			return nil, ErrTaken
		}
		return m.points().UpdateOne(ctx, bson.M{"_id": e.Key, "alarmDisabled": bson.M{"$ne": true}},
			bson.M{"$set": bson.M{"alarmDisabled": true}})
	})
	if err == nil {
		e.Applying = false
	}
	return err
}

// Renew moves the end of the automatic entries.
func (m Mongo) Renew(ctx context.Context, keys []float64, until time.Time) error {
	_, err := m.entries().UpdateMany(ctx, bson.M{"_id": bson.M{"$in": keys}, "by": AutoUser},
		bson.M{"$set": bson.M{"until": until}})
	return err
}

// MarkReview marks an entry that lasts too long.
func (m Mongo) MarkReview(ctx context.Context, key float64) error {
	_, err := m.entries().UpdateOne(ctx, bson.M{"_id": key}, bson.M{"$set": bson.M{"needsReview": true}})
	return err
}

// Instance is a driver instance.
type Instance struct {
	Driver string
	Number int
}

// Bump tells the drivers that their entries changed.
func (m Mongo) Bump(ctx context.Context, instances map[Instance]bool) error {
	var errs []error
	for i := range instances {
		_, err := m.DB.Collection(jsmongo.ProtocolDriverInstancesCollectionName).UpdateOne(ctx,
			bson.M{"protocolDriver": i.Driver, "protocolDriverInstanceNumber": i.Number},
			bson.M{"$inc": bson.M{jsscan.RevisionField: 1.0}})
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// Connection is what the service needs of a protocol connection.
type Connection struct {
	Name     string
	Instance Instance
	Gate     bool // the driver throttles the suppressed points
	Stats    time.Time
	Traffic  map[float64]jsscan.Count // by point key
}

// Connections reads the protocol connections with the traffic that the gates
// counted.
func (m Mongo) Connections(ctx context.Context) (map[int]Connection, error) {
	docs, err := jsmongo.FindAll(ctx, m.DB.Collection(jsmongo.ProtocolConnectionsCollectionName), bson.M{},
		options.Find().SetProjection(bson.M{"name": 1, "protocolDriver": 1, "protocolDriverInstanceNumber": 1,
			"protocolConnectionNumber": 1, "stats.timeTag": 1, "stats." + jsscan.StatsRevisionField: 1,
			"stats." + jsscan.StatsPointsField: 1}))
	if err != nil {
		return nil, err
	}
	out := make(map[int]Connection, len(docs))
	for _, d := range docs {
		st := jsmongo.GetDoc(d, "stats")
		c := Connection{Name: jsmongo.GetString(d, "name", ""), Stats: jsmongo.GetTime(st, "timeTag"),
			Instance: Instance{jsmongo.GetString(d, "protocolDriver", ""), jsmongo.GetInt(d, "protocolDriverInstanceNumber", 1)},
			Traffic:  map[float64]jsscan.Count{}}
		_, c.Gate = st[jsscan.StatsRevisionField]
		for _, p := range jsmongo.GetDocArray(st, jsscan.StatsPointsField) {
			c.Traffic[jsmongo.GetDouble(p, "pointKey", 0)] = jsscan.Count{
				Changes: int64(jsmongo.GetDouble(p, "changes", 0)), Discarded: int64(jsmongo.GetDouble(p, "discarded", 0)),
				Since: jsmongo.GetTime(p, "since")}
		}
		out[jsmongo.GetInt(d, "protocolConnectionNumber", 0)] = c
	}
	return out, nil
}

// ConnectionSize counts the points of a connection.
func (m Mongo) ConnectionSize(ctx context.Context, connection int) (int, error) {
	n, err := m.points().CountDocuments(ctx, bson.M{"protocolSourceConnectionNumber": connection})
	return int(n), err
}

// InputTags returns the points that soft-PLC projects and CIM-EMS bindings
// read.
func (m Mongo) InputTags(ctx context.Context) (map[string]bool, error) {
	out := map[string]bool{}
	for _, q := range []struct{ collection, field string }{
		{"iec61131Projects", "inputs.tag"}, {"iec61131Projects", "deployed.inputs.tag"},
		{"cimMeasurementBindings", "tag"},
	} {
		var tags []string
		if err := m.DB.Collection(q.collection).Distinct(ctx, q.field,
			bson.M{q.field: bson.M{"$type": "string"}}).Decode(&tags); err != nil {
			return nil, err
		}
		for _, t := range tags {
			out[t] = true
		}
	}
	return out, nil
}

// LogAction writes one action to the log.
func (m Mongo) LogAction(ctx context.Context, doc bson.M) error {
	_, err := m.DB.Collection(LogCollection).InsertOne(ctx, doc)
	return err
}

// Settings are the site settings and the policies.
type Settings struct {
	Site          chatter.Config
	Policies      chatter.Policies
	ProtectedTags []string
}

// Settings reads alarmPolicies.
func (m Mongo) Settings(ctx context.Context) (Settings, error) {
	docs, err := jsmongo.FindAll(ctx, m.DB.Collection(PoliciesCollection), bson.M{},
		options.Find().SetSort(bson.D{{Key: "order", Value: 1}, {Key: "name", Value: 1}}))
	if err != nil {
		return Settings{}, err
	}
	return ParseSettings(docs), nil
}

// ParseSettings reads the documents of alarmPolicies, in their order. Values
// out of range are brought back into it.
func ParseSettings(docs []bson.M) Settings {
	s := Settings{Site: chatter.DefaultConfig()}
	for _, d := range docs {
		if d["_id"] == SettingsID {
			s.ProtectedTags = jsmongo.GetStringArray(d, "protectedTags")
			s.Site.ProtectForwarded = jsmongo.GetBool(d, "protectForwarded", false)
			s.Site.BudgetShare = clamp(jsmongo.GetDouble(d, "budgetPercent", 2), 0, 100) / 100
			s.Site.BudgetPoints = int(clamp(jsmongo.GetDouble(d, "budgetPoints", 5), 0, 1e6))
		}
	}
	for _, d := range docs {
		if d["_id"] == SettingsID || !jsmongo.GetBool(d, "enabled", false) {
			continue
		}
		p := chatter.Policy{Config: s.Site}
		c := &p.Config
		c.Policy = jsmongo.GetString(d, "name", "")
		switch mode := chatter.Mode(jsmongo.GetString(d, "mode", "")); mode {
		case chatter.Off, chatter.Enforce:
			c.Mode = mode
		default:
			c.Mode = chatter.Observe
		}
		if jsmongo.GetInt(d, "maxLevel", 2) < 2 {
			c.MaxLevel = chatter.Throttled
		}
		ch := jsmongo.GetDoc(d, "chatter")
		c.Rule.Digital = int(clamp(jsmongo.GetDouble(ch, "changes", 5), 2, 1e6))
		c.Rule.Analog = int(clamp(jsmongo.GetDouble(ch, "analogChanges", 60), 2, 1e6))
		c.AnalogQuiet = max(1, c.Rule.Analog/3)
		c.Rule.Window = seconds(clamp(jsmongo.GetDouble(ch, "windowSeconds", 60), 20, 600))
		c.Quiet = seconds(60 * clamp(jsmongo.GetDouble(ch, "quietMinutes", 10), 1, 1440))
		c.Throttle = seconds(clamp(jsmongo.GetDouble(d, "throttleSeconds", 10), 1, 60))

		m := jsmongo.GetDoc(d, "match")
		p.Match.Group1 = jsmongo.GetStringArray(m, "group1")
		p.Match.Tags = jsmongo.GetStringArray(m, "tags")
		p.Match.PriorityMin = jsmongo.GetInt(m, "priorityMin", 0)
		if types := jsmongo.GetStringArray(m, "types"); len(types) == 1 {
			digital := types[0] == "digital"
			p.Match.Digital = &digital
		}
		if a, ok := m["connections"].(bson.A); ok {
			for _, x := range a {
				p.Match.Connections = append(p.Match.Connections, int(jsmongo.ToFloat(x, -1)))
			}
		}
		s.Policies = append(s.Policies, p)
	}
	return s
}

func seconds(x float64) time.Duration { return time.Duration(x * float64(time.Second)) }

func clamp(x, low, high float64) float64 {
	if !(x >= low) { // also NaN
		return low
	}
	return min(x, high)
}
