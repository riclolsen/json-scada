/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The points an edge node publishes. The feed follows realtimeData for as long
// as the node is active, whatever the state of the broker; a session takes the
// births and the changes from it.

import (
	"context"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"sparkplugb-go/internal/drv"

	"github.com/otfabric/go-sparkplugb/payload"
	pb "github.com/otfabric/go-sparkplugb/proto"
	"github.com/riclolsen/json-scada/src/go-common/jscommands"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// PointStore is what an edge node needs from the database.
type PointStore interface {
	// Snapshot reads the points to publish.
	Snapshot(ctx context.Context) ([]bson.M, error)
	// Watch calls change for each write of a point, with a nil document for a
	// point that was removed, until ctx ends. It calls opened before the
	// events of a stream, with resumed false when writes may have been missed.
	Watch(ctx context.Context, opened func(resumed bool), change func(id any, doc bson.M))
	// Point reads a point again.
	Point(ctx context.Context, id float64) (bson.M, error)
	// Blocked tells why the operator's blocking refuses a command, or "".
	Blocked(ctx context.Context, command bson.M) string
	// Queue inserts a command in commandsQueue.
	Queue(ctx context.Context, doc bson.M) error
}

// MongoPoints is the realtimeData and commandsQueue collections.
type MongoPoints struct {
	Points, Commands *mongo.Collection
	Cfg              Config
}

// pointFields are the fields of realtimeData an edge node uses.
var pointFields = bson.M{"_id": 1, "tag": 1, "type": 1, "origin": 1, "group1": 1, "description": 1, "isEvent": 1,
	"protocolSourceConnectionNumber": 1, "value": 1, "valueString": 1, "invalid": 1, "substituted": 1,
	"timeTag": 1, "timeTagAtSource": 1, "timeTagAtSourceOk": 1, "sourceDataUpdate.notTopicalAtSource": 1,
	"sourceDataUpdate.blockedAtSource": 1}

// filter selects the points to publish; prefix is that of the fields.
func (m MongoPoints) filter(prefix string) bson.M {
	f := bson.M{prefix + "_id": bson.M{"$gt": 0}, prefix + "protocolSourceConnectionNumber": bson.M{"$ne": m.Cfg.ConnNumber},
		prefix + "type": bson.M{"$in": bson.A{"digital", "analog", "string"}}}
	if len(m.Cfg.PublishGroup1) > 0 {
		f[prefix+"group1"] = bson.M{"$in": m.Cfg.PublishGroup1}
	}
	if !m.Cfg.CommandsEnabled {
		f[prefix+"origin"] = bson.M{"$ne": "command"}
	}
	return f
}

// Snapshot implements PointStore.
func (m MongoPoints) Snapshot(ctx context.Context) ([]bson.M, error) {
	return jsmongo.FindAll(ctx, m.Points, m.filter(""), options.Find().SetProjection(pointFields))
}

// Watch implements PointStore. The writes of the drivers, which only leave a
// value for the data processor, are filtered out in the server.
func (m MongoPoints) Watch(ctx context.Context, opened func(bool), change func(any, bson.M)) {
	selected := m.filter("fullDocument.")
	moved := func(field string) bson.M {
		return bson.M{"updateDescription.updatedFields." + field: bson.M{"$exists": true}}
	}
	s := stream{coll: m.Points, name: m.Cfg.Name + ": realtimeData watch", opened: opened, pipeline: mongo.Pipeline{
		bson.D{{Key: "$match", Value: bson.M{
			"documentKey._id": bson.M{"$nin": bson.A{-1, -2}}, // written all the time by the data processor
			"$or": bson.A{
				bson.M{"operationType": bson.M{"$in": bson.A{"insert", "replace", "delete"}}},
				bson.M{"operationType": "update", "updateDescription.updatedFields.sourceDataUpdate": bson.M{"$exists": false}},
			}}}},
		// also what may take a point out of the selection
		bson.D{{Key: "$match", Value: bson.M{"$or": bson.A{selected,
			bson.M{"operationType": bson.M{"$in": bson.A{"replace", "delete"}}},
			moved("group1"), moved("type"), moved("origin"), moved("protocolSourceConnectionNumber"),
		}}}},
	}}
	s.run(ctx, func(cs *mongo.ChangeStream) {
		var ev struct {
			jsmongo.ChangeEvent `bson:",inline"`
			DocumentKey         struct {
				ID any `bson:"_id"`
			} `bson:"documentKey"`
		}
		if err := cs.Decode(&ev); err != nil {
			jslog.Log(jslog.LevelBasic, "%s: realtimeData event not read: %v", m.Cfg.Name, err)
			return
		}
		var doc bson.M
		if ev.OperationType != "delete" {
			doc = ev.Doc()
		}
		change(ev.DocumentKey.ID, doc)
	})
}

// Point implements PointStore.
func (m MongoPoints) Point(ctx context.Context, id float64) (doc bson.M, err error) {
	err = m.Points.FindOne(ctx, bson.M{"_id": id}).Decode(&doc)
	return doc, err
}

// Blocked implements PointStore.
func (m MongoPoints) Blocked(ctx context.Context, command bson.M) string {
	return jscommands.BlockedReason(ctx, m.Points, command)
}

// Queue implements PointStore.
func (m MongoPoints) Queue(ctx context.Context, doc bson.M) error {
	_, err := m.Commands.InsertOne(ctx, doc)
	return err
}

// Sparkplug qualities (the property Quality).
const (
	qualityBad   = 0
	qualityGood  = 192
	qualityStale = 500
)

// point is a realtimeData point as it is published.
type point struct {
	id      float64
	alias   uint64 // 0: published by name
	name    string
	dt      pb.DataType
	desc    string
	command bool
	event   bool // only its changes count, not its state

	num     float64
	str     string
	quality int32
	at      time.Time
	atOK    bool

	born bool // in the last birth as it is
}

// newPoint reads a point; ok is false for one this edge node does not publish.
func newPoint(cfg Config, doc bson.M) (p point, ok bool) {
	p = point{id: jsmongo.GetDouble(doc, "_id", 0), name: jsmongo.GetString(doc, "tag", ""),
		desc: jsmongo.GetString(doc, "description", ""), command: doc["origin"] == "command",
		num: jsmongo.GetDouble(doc, "value", 0), at: jsmongo.GetTime(doc, "timeTagAtSource"),
		atOK: jsmongo.GetBool(doc, "timeTagAtSourceOk", false)}
	switch jsmongo.GetString(doc, "type", "") {
	case "digital":
		p.dt, p.event = payload.Boolean, jsmongo.GetBool(doc, "isEvent", false)
	case "analog":
		p.dt = payload.Double
	case "string":
		p.dt, p.str = payload.String, jsmongo.GetString(doc, "valueString", "")
	default:
		return p, false
	}
	if p.id <= 0 || p.name == "" || jsmongo.GetDouble(doc, "protocolSourceConnectionNumber", 0) == cfg.ConnNumber ||
		p.command && !cfg.CommandsEnabled ||
		len(cfg.PublishGroup1) > 0 && !slices.Contains(cfg.PublishGroup1, jsmongo.GetString(doc, "group1", "")) ||
		p.name == "bdSeq" || strings.HasPrefix(p.name, "Node Control/") {
		return p, false
	}
	if p.id == math.Trunc(p.id) && p.id < 1<<53 {
		p.alias = uint64(p.id)
	}
	if p.at.IsZero() {
		p.at, p.atOK = jsmongo.GetTime(doc, "timeTag"), false
	}
	p.quality = qualityGood
	if jsmongo.GetBool(doc, "invalid", false) && !p.command {
		p.quality = qualityBad
		sdu := jsmongo.GetDoc(doc, "sourceDataUpdate")
		if !jsmongo.GetBool(doc, "substituted", false) &&
			(jsmongo.GetBool(sdu, "notTopicalAtSource", false) || jsmongo.GetBool(sdu, "blockedAtSource", false)) {
			p.quality = qualityStale
		}
	}
	return p, true
}

// sameMetric tells whether both are one metric for a host that has its birth:
// data and commands of the one are good for the other.
func (p point) sameMetric(o point) bool {
	return p.id == o.id && p.name == o.name && p.dt == o.dt && p.command == o.command
}

func (p point) sameValue(o point) bool {
	return p.num == o.num && p.str == o.str && p.quality == o.quality && p.at.Equal(o.at) && p.atOK == o.atOK
}

func property(set *pb.Payload_PropertySet, key string, dt pb.DataType, v any) {
	if pv, err := payload.NewPropertyValue(dt, v); err == nil {
		set.Keys, set.Values = append(set.Keys, key), append(set.Values, pv)
	}
}

// metric is the point in a birth or in a data message.
func (p point) metric(birth bool) (*pb.Payload_Metric, error) {
	var v any
	switch p.dt {
	case payload.Boolean:
		v = p.num != 0 && !(birth && p.event)
	case payload.String:
		v = p.str
	default:
		if !math.IsNaN(p.num) && !math.IsInf(p.num, 0) {
			v = p.num
		}
	}
	var m *pb.Payload_Metric
	var err error
	switch {
	case p.alias == 0:
		m, err = payload.NewMetric(p.name, p.dt, v)
	case birth:
		m, err = payload.NewMetricWithAlias(p.name, p.alias, p.dt, v)
	default:
		m, err = payload.NewAliasMetric(p.alias, p.dt, v)
	}
	if err != nil {
		return nil, err
	}
	if ms := p.at.UnixMilli(); !p.at.IsZero() && ms > 0 {
		t := uint64(ms)
		m.Timestamp = &t
	}
	set := &pb.Payload_PropertySet{}
	if birth {
		property(set, "description", payload.String, p.desc)
		if p.command {
			property(set, "isCommand", payload.Boolean, true)
		}
	}
	property(set, "good", payload.Boolean, p.quality == qualityGood)
	property(set, "Quality", payload.Int32, p.quality)
	property(set, "timestampGood", payload.Boolean, p.atOK)
	m.Properties = set
	return m, nil
}

// feed is the published points and the changes not sent yet.
type feed struct {
	cfg Config

	mu      sync.Mutex
	points  map[string]*point // by _id as text
	byName  map[string]string // _id by tag name
	loaded  bool
	ready   chan struct{} // closed when loaded
	online  bool          // a session takes the changes
	renewed bool          // the last birth is no longer right
	queue   []point
	last    []point // the queue of the births before the last one
	wake    chan struct{}

	// The metrics of the last birth published, which are those the hosts may
	// command, by name and by alias. Only kept with commandsEnabled.
	names   map[string]point
	aliases map[uint64]point
}

func newFeed(cfg Config) *feed {
	return &feed{cfg: cfg, points: map[string]*point{}, byName: map[string]string{}, ready: make(chan struct{}),
		wake: make(chan struct{}, 1)}
}

func (f *feed) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.points)
}

func (f *feed) signal() {
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

// reset forgets everything, when the node becomes active again.
func (f *feed) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.points, f.byName, f.queue = map[string]*point{}, map[string]string{}, nil
	f.renewed, f.online = false, false
	f.names, f.aliases = nil, nil
	if f.loaded {
		f.loaded, f.ready = false, make(chan struct{})
	}
}

func (f *feed) isReady() <-chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ready
}

// load takes a snapshot: the points that are not in it are gone.
func (f *feed) load(docs []bson.M) {
	seen := map[string]bool{}
	for _, d := range docs {
		seen[drv.AnyString(d["_id"])] = true
		f.change(d["_id"], d)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for k := range f.points {
		if !seen[k] {
			f.remove(k)
		}
	}
	if !f.loaded {
		f.loaded = true
		close(f.ready)
	}
	f.signal()
}

// remove drops a point (mu held).
func (f *feed) remove(key string) {
	p := f.points[key]
	if p == nil {
		return
	}
	delete(f.points, key)
	if f.byName[p.name] == key {
		delete(f.byName, p.name)
	}
	f.renewed = f.renewed || p.born
}

// change takes the state of a point, nil when it is gone.
func (f *feed) change(id any, doc bson.M) {
	key := drv.AnyString(id)
	var p point
	ok := false
	if doc != nil {
		p, ok = newPoint(f.cfg, doc)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	defer f.signal()
	if !ok {
		f.remove(key)
		return
	}
	old := f.points[key]
	if old != nil && old.sameMetric(p) {
		p.born = old.born
		f.renewed = f.renewed || p.desc != old.desc
		same := old.sameValue(p)
		*old = p
		if same || !p.born || !f.online {
			return
		}
		f.queue = append(f.queue, p)
		if len(f.queue) > queueMax {
			n := len(f.queue)
			f.queue = latestPoints(f.queue)
			jslog.Log(jslog.LevelBasic, "%s: broker too slow, %d queued values dropped", f.cfg.Name, n-len(f.queue))
		}
		return
	}
	if old != nil && f.byName[old.name] == key {
		delete(f.byName, old.name)
	}
	f.points[key], f.byName[p.name] = &p, key
	f.renewed = true
}

func latestPoints(q []point) []point {
	last := make(map[float64]int, len(q))
	for i, p := range q {
		last[p.id] = i
	}
	out := make([]point, 0, len(last))
	for i, p := range q {
		if last[p.id] == i {
			out = append(out, p)
		}
	}
	return out
}

// birth gives all the points, for a birth; the changes from now on follow it.
func (f *feed) birth() []point {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.last, f.queue, f.online, f.renewed = f.queue, nil, true, false
	out := make([]point, 0, len(f.points))
	for _, p := range f.points {
		p.born = true
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].id < out[j].id })
	return out
}

// published takes the points of a birth that was sent: from now on commands
// are for them.
func (f *feed) published(points []point) {
	if !f.cfg.CommandsEnabled {
		return
	}
	names, aliases := make(map[string]point, len(points)), make(map[uint64]point, len(points))
	for _, p := range points {
		names[p.name] = p
		if p.alias != 0 {
			aliases[p.alias] = p
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.names, f.aliases = names, aliases
}

// offline ends what birth began.
func (f *feed) offline() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queue, f.online = nil, false
	f.names, f.aliases = nil, nil
	for _, p := range f.points {
		p.born = false
	}
}

// waiting removes the changes that wait.
func (f *feed) waiting() []point {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.queue
	f.queue = nil
	return out
}

// ended removes the changes that still waited at the last call of birth.
func (f *feed) ended() []point {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.last
	f.last = nil
	return out
}

func (f *feed) needsBirth() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.renewed
}

// find gives a point as the last birth has it, by its name or by its alias. It
// may have changed since.
func (f *feed) find(name string, alias uint64) (p point, ok bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name == "" {
		p, ok = f.aliases[alias]
	} else {
		p, ok = f.names[name]
	}
	return p, ok
}

// watchPoints keeps the feed until ctx ends.
func (c *Connection) watchPoints(ctx context.Context) {
	c.Points.Watch(ctx, func(resumed bool) {
		if resumed {
			return
		}
		for ctx.Err() == nil {
			rctx, cancel := context.WithTimeout(ctx, 60*time.Second)
			docs, err := c.Points.Snapshot(rctx)
			cancel()
			if err == nil {
				c.feed.load(docs)
				jslog.Log(jslog.LevelBasic, "%s: %d tags to publish", c.Cfg.Name, c.feed.count())
				return
			}
			jslog.Log(jslog.LevelBasic, "%s: tags load error, will retry: %v", c.Cfg.Name, err)
			sleepCtx(ctx, 5*time.Second)
		}
	}, c.feed.change)
}
