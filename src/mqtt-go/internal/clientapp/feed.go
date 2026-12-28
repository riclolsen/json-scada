/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The tags published, below publishTopicRoot and as OPC UA PubSub
// (pubsubout.go). The feed follows realtimeData for
// as long as the node is active, whatever the state of the broker; a session
// publishes all the tags when it starts, and then the changes.

import (
	"context"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"mqtt-go/internal/drv"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// PointStore gives the points to publish.
type PointStore interface {
	// Snapshot reads all the points.
	Snapshot(ctx context.Context) ([]bson.M, error)
	// Watch calls change for each write of a point, with a nil document for a
	// point that was removed, until ctx ends. It calls opened before the
	// events of a stream, with resumed false when writes may have been missed.
	Watch(ctx context.Context, opened func(resumed bool), change func(id any, doc bson.M))
}

// MongoPoints is the realtimeData collection.
type MongoPoints struct {
	Coll *mongo.Collection
	Cfg  Config
}

// pointFields are the fields of realtimeData that are published.
var pointFields = bson.M{"_id": 1, "tag": 1, "type": 1, "origin": 1, "description": 1, "group1": 1, "group2": 1, "group3": 1, "ungroupedDescription": 1,
	"isEvent": 1, "protocolSourceConnectionNumber": 1, "value": 1, "valueString": 1, "valueJson": 1, "invalid": 1, "timeTagAtSource": 1}

// filter selects the points to publish; prefix is that of the fields.
func (m MongoPoints) filter(prefix string) bson.M {
	return bson.M{prefix + "_id": bson.M{"$gt": 0}, prefix + "protocolSourceConnectionNumber": bson.M{"$ne": m.Cfg.ConnNumber},
		prefix + "type": bson.M{"$in": bson.A{"digital", "analog", "string"}}, prefix + "origin": bson.M{"$ne": "command"}}
}

// Snapshot implements PointStore.
func (m MongoPoints) Snapshot(ctx context.Context) ([]bson.M, error) {
	return jsmongo.FindAll(ctx, m.Coll, m.filter(""), options.Find().SetProjection(pointFields))
}

// Watch implements PointStore. The writes of the drivers, which only leave a
// value for the data processor, are filtered out in the server.
func (m MongoPoints) Watch(ctx context.Context, opened func(bool), change func(any, bson.M)) {
	moved := func(field string) bson.M {
		return bson.M{"updateDescription.updatedFields." + field: bson.M{"$exists": true}}
	}
	s := stream{coll: m.Coll, name: m.Cfg.Name + ": realtimeData watch", opened: opened, pipeline: mongo.Pipeline{
		bson.D{{Key: "$match", Value: bson.M{
			"documentKey._id": bson.M{"$nin": bson.A{-1, -2}}, // written all the time by the data processor
			"$or": bson.A{
				bson.M{"operationType": bson.M{"$in": bson.A{"insert", "replace", "delete"}}},
				bson.M{"operationType": "update", "updateDescription.updatedFields.sourceDataUpdate": bson.M{"$exists": false}},
			}}}},
		// also what may take a point out of the selection
		bson.D{{Key: "$match", Value: bson.M{"$or": bson.A{m.filter("fullDocument."),
			bson.M{"operationType": bson.M{"$in": bson.A{"replace", "delete"}}},
			moved("type"), moved("origin"), moved("protocolSourceConnectionNumber"),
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

const (
	// tagsSubtopic is where the tags are below the root, by name.
	tagsSubtopic = "@json-scada/tags"
	// maxTopic is the longest topic of MQTT, in bytes.
	maxTopic = 65535
)

// point is a tag as it is published, in two topics.
type point struct {
	id          float64
	topic, text string // by its groups and description: the value
	byTag, full string // by its name: a JSON document

	// for OPC UA PubSub
	inSets        bool // published there
	group, writer string
	tag, desc     string
	kind          string // boolean, double or string
	num           uint64 // bits of the number
	str           string
	bad           bool
	at            int64 // source time in ms, 0 for none
}

// value is the value for OPC UA.
func (p point) value() any {
	switch p.kind {
	case "boolean":
		return p.num != 0
	case "double":
		return math.Float64frombits(p.num)
	}
	return p.str
}

// plain has only what is published below publishTopicRoot.
func (p point) plain() point {
	return point{id: p.id, topic: p.topic, text: p.text, byTag: p.byTag, full: p.full}
}

// topicLevel is a text as one level of a topic.
func topicLevel(s string) string {
	return strings.NewReplacer("/", "|", "+", "^", "#", "@", "\x00", "").Replace(strings.TrimSpace(s))
}

// newPoint reads a point; ok is false for one that is not published.
func newPoint(cfg Config, doc bson.M) (p point, ok bool) {
	p.id = jsmongo.GetDouble(doc, "_id", 0)
	tag := jsmongo.GetString(doc, "tag", "")
	if p.id <= 0 || tag == "" || doc["origin"] == "command" ||
		jsmongo.GetDouble(doc, "protocolSourceConnectionNumber", 0) == cfg.ConnNumber {
		return p, false
	}
	var value any
	kind := ""
	num := jsmongo.GetDouble(doc, "value", 0)
	str := jsmongo.GetString(doc, "valueString", "")
	switch jsmongo.GetString(doc, "type", "") {
	case "digital":
		// the state of a pure event is always false
		kind, value = "boolean", num != 0 && !jsmongo.GetBool(doc, "isEvent", false)
		p.text = strconv.FormatBool(value.(bool))
		if value.(bool) {
			p.num = 1
		}
	case "analog":
		kind, value, p.text = "double", num, drv.JSNumberString(num)
		p.num = math.Float64bits(num)
	case "string":
		kind, value, p.text = "string", str, str
		p.str = str
	default:
		return p, false
	}
	group1 := jsmongo.GetString(doc, "group1", "")
	if cfg.PubSub.Prefix != "" && (len(cfg.PubSub.Group1) == 0 || slices.Contains(cfg.PubSub.Group1, group1)) {
		p.inSets, p.kind, p.tag, p.desc = true, kind, tag, jsmongo.GetString(doc, "description", "")
		p.group, p.writer = pubSubLevel(group1), pubSubLevel(jsmongo.GetString(doc, "group2", ""))
		p.bad = jsmongo.GetBool(doc, "invalid", false)
		if t := jsmongo.GetTime(doc, "timeTagAtSource"); !t.IsZero() {
			p.at = t.UnixMilli()
		}
		p.inSets = len(cfg.PubSub.topic("metadata", p.group, p.writer)) <= maxTopic
	}
	if !p.inSets {
		p = point{id: p.id, text: p.text}
	}
	if cfg.PublishRoot == "" {
		return p, p.inSets
	}

	p.topic, p.byTag = cfg.PublishRoot+"/", cfg.PublishRoot+"/"
	for _, k := range []string{"group1", "group2", "group3"} {
		if l := topicLevel(jsmongo.GetString(doc, k, "")); l != "" {
			p.topic += l + "/"
			if k == "group1" {
				p.byTag += tagsSubtopic + "/" + l + "/"
			}
		}
	}
	if l := topicLevel(jsmongo.GetString(doc, "ungroupedDescription", "")); l != "" {
		p.topic += l
	} else {
		p.topic += topicLevel(tag)
	}
	p.byTag += topicLevel(tag) + "/value"
	if len(p.topic) > maxTopic || len(p.byTag) > maxTopic {
		return p, false
	}

	full := newObject()
	full.SetValueForKey("value", value)
	if str == "" {
		str = p.text
	}
	full.SetValueForKey("valueString", str)
	j := fromBSON(doc["valueJson"])
	if j == nil || j == "" || j == false || j == 0.0 {
		j = value
	}
	text := stringify(j)
	if len(text) > 1 && text[0] == '"' {
		text = text[1 : len(text)-1]
	}
	full.SetValueForKey("valueJson", text)
	full.SetValueForKey("type", kind)
	if t := jsmongo.GetTime(doc, "timeTagAtSource"); !t.IsZero() {
		full.SetValueForKey("timestamp", float64(t.UnixMilli()))
	}
	full.SetValueForKey("good", !jsmongo.GetBool(doc, "invalid", false))
	p.full = stringify(full)
	return p, true
}

// fromBSON is a value of a document as JSON.
func fromBSON(v any) any {
	switch x := v.(type) {
	case nil, bool, string:
		return x
	case bson.D:
		o := newObject()
		for _, e := range x {
			o.SetValueForKey(e.Key, fromBSON(e.Value))
		}
		return o
	case bson.M:
		o := newObject()
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			o.SetValueForKey(k, fromBSON(x[k]))
		}
		return o
	case bson.A:
		l := make([]any, len(x))
		for i, e := range x {
			l[i] = fromBSON(e)
		}
		return l
	case bson.DateTime:
		return x.Time().UTC().Format("2006-01-02T15:04:05.000Z")
	case bson.ObjectID:
		return x.Hex()
	}
	if f := jsmongo.ToFloat(v, math.NaN()); f == f {
		return f
	}
	return drv.AnyString(v)
}

// feed is the published points and the changes not sent yet.
type feed struct {
	cfg Config

	mu     sync.Mutex
	points map[string]point // by _id as text
	topics map[string]int   // how many points have each topic
	loaded bool
	ready  chan struct{} // closed when loaded
	online bool          // a session takes the changes
	queue  []point
	sets   outSets
	wake   chan struct{}
}

func newFeed(cfg Config) *feed {
	f := &feed{cfg: cfg, points: map[string]point{}, topics: map[string]int{}, ready: make(chan struct{}), wake: make(chan struct{}, 1)}
	f.sets = outSets{cfg: cfg.PubSub, name: cfg.Name, feed: f}
	f.sets.reset()
	return f
}

func (f *feed) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.points)
}

// owns tells whether this connection publishes in a topic.
func (f *feed) owns(topic string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.topics[topic] > 0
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
	f.points, f.topics, f.queue, f.online = map[string]point{}, map[string]int{}, nil, false
	f.sets.reset()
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
}

// remove drops a point (mu held).
func (f *feed) remove(key string) {
	p, ok := f.points[key]
	if !ok {
		return
	}
	delete(f.points, key)
	if p.inSets {
		f.sets.remove(key, p)
	}
	f.unown(p)
}

// unown forgets the topics of a point (mu held).
func (f *feed) unown(p point) {
	if f.cfg.PublishRoot == "" {
		return
	}
	for _, t := range []string{p.topic, p.byTag} {
		if f.topics[t]--; f.topics[t] <= 0 {
			delete(f.topics, t)
		}
	}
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
	old, was := f.points[key]
	switch {
	case ok && was && old == p:
		return
	case !ok || !was || old.inSets != p.inSets || old.group != p.group || old.writer != p.writer:
		f.remove(key)
	default: // stays in its data set
		f.unown(old)
	}
	if !ok {
		return
	}
	f.points[key] = p
	if p.inSets {
		f.sets.set(key, p)
	}
	if f.cfg.PublishRoot == "" {
		return
	}
	f.topics[p.topic]++
	f.topics[p.byTag]++
	if !f.online || was && old.plain() == p.plain() {
		return
	}
	f.queue = append(f.queue, p)
	if len(f.queue) > queueMax {
		n := len(f.queue)
		f.queue = latestPoints(f.queue)
		jslog.Log(jslog.LevelBasic, "%s: broker too slow, %d queued values dropped", f.cfg.Name, n-len(f.queue))
	}
	f.signal()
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

// start gives all the points; the changes from now on follow them.
func (f *feed) start() []point {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queue, f.online = nil, true
	out := make([]point, 0, len(f.points))
	for _, p := range f.points {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].id < out[j].id })
	return out
}

// stop ends what start began.
func (f *feed) stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queue, f.online = nil, false
}

// waiting removes the changes that wait.
func (f *feed) waiting() []point {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.queue
	f.queue = nil
	return out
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

// publishPoints publishes all the tags, and then their changes, until the
// session ends.
func (c *Connection) publishPoints(ctx context.Context, s *session) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.feed.isReady():
	}
	defer c.feed.stop()
	for points := c.feed.start(); ; points = c.feed.waiting() {
		for _, p := range points {
			// the retained message is what a client gets when it subscribes
			if err := s.publish(ctx, p.topic, 0, true, []byte(p.text)); err != nil {
				return err
			}
			if err := s.publish(ctx, p.byTag, 0, true, []byte(p.full)); err != nil {
				return err
			}
			c.stat(func(s *Stats) { s.Published++ })
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-c.feed.wake:
		}
	}
}
