/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package store writes the samples of one TELEGRAF connection into
// realtimeData. It binds addresses to points, creates the missing ones and
// writes only values newer than those stored.
package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"telegraf-go/internal/catalog"
	"telegraf-go/internal/config"
	"telegraf-go/internal/mapping"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsrtdata"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"
	"github.com/riclolsen/json-scada/src/go-common/jstags"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

// ErrNotOwner tells that a newer ownership generation has written a point.
var ErrNotOwner = errors.New("a newer owner has written this connection")

const (
	// Deadline bounds the database work of one batch.
	Deadline = 3 * time.Second
	// chunkSize is the largest bulk write.
	chunkSize = 500
	// maxAddress is the longest address a tag is created for: the tag name,
	// made of it, is indexed.
	maxAddress = 900
	// maxLogged bounds the refused addresses that are reported.
	maxLogged = 1000
)

// Counts tell what happened to the samples.
type Counts struct {
	Written      int64 // fields written
	Held         int64 // suppressed, kept by the gate
	Replays      int64 // already stored
	Late         int64 // older than the stored value
	Unbound      int64 // no point, and none was created
	Refused      int64 // the point cannot take the value
	OverQuota    int64 // creation refused by maxPoints or the creation rate
	TypeMismatch int64
}

func (c *Counts) add(o Counts) {
	c.Written += o.Written
	c.Held += o.Held
	c.Replays += o.Replays
	c.Late += o.Late
	c.Unbound += o.Unbound
	c.Refused += o.Refused
	c.OverQuota += o.OverQuota
	c.TypeMismatch += o.TypeMismatch
}

type point struct {
	id  float64
	typ string
}

type write struct {
	point
	sample mapping.Sample
}

// Store writes the points of one connection. Its methods may be called from
// several goroutines; writes are serialized.
type Store struct {
	cfg   config.Connection
	coll  *mongo.Collection
	conns *mongo.Collection
	keys  jstags.KeyAllocator

	mu      sync.Mutex // serializes the writes and guards what follows
	points  map[string]point
	refused map[string]string // addresses that cannot be used, by reason
	created []time.Time       // creations of the last minute
	logged  map[string]bool   // refusals already logged

	// apart from mu: the statistics are read on the redundancy cycle, which a
	// slow database must not delay
	statsMu sync.Mutex
	total   Counts
	bound   atomic.Int64

	gate jsscan.Gate[float64, write]
	// unwritten are the held values the gate has released that are not
	// confirmed yet, by point. Their batches were acknowledged, so they are
	// kept until a write succeeds. Guarded by mu.
	unwritten map[float64]write
	waiting   atomic.Int64 // len(unwritten)
}

// New returns the store of a connection on the realtimeData collection of db.
func New(db *mongo.Database, cfg config.Connection) *Store {
	return &Store{
		cfg: cfg,
		coll: db.Collection(jsmongo.RealtimeDataCollectionName,
			options.Collection().SetWriteConcern(writeconcern.Majority())),
		conns:     db.Collection(jsmongo.ProtocolConnectionsCollectionName),
		points:    map[string]point{},
		refused:   map[string]string{},
		logged:    map[string]bool{},
		unwritten: map[float64]write{},
	}
}

// Totals are the counts since the start.
func (s *Store) Totals() Counts {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	return s.total
}

// Points is the number of points bound.
func (s *Store) Points() int { return int(s.bound.Load()) }

// account records the outcome of a write (mu held).
func (s *Store) account(n Counts) {
	s.bound.Store(int64(len(s.points)))
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	s.total.add(n)
}

var bindingFields = bson.M{"_id": 1, "type": 1, "origin": 1, "protocolSourceObjectAddress": 1}

func (s *Store) bindingFilter() bson.M {
	return bson.M{
		"protocolSourceConnectionNumber": s.cfg.Number,
		"protocolSourceCommonAddress":    "",
	}
}

// Load reads the bindings of the connection again.
func (s *Store) Load(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	docs, err := jsmongo.FindAll(ctx, s.coll, s.bindingFilter(), options.Find().SetProjection(bindingFields))
	if err != nil {
		return err
	}
	s.points, s.refused = map[string]point{}, map[string]string{}
	s.bind(docs)
	s.bound.Store(int64(len(s.points)))
	return nil
}

// bind takes the documents found for the connection (mu held). A supervised
// point wins over a command that shares its address; two supervised points
// with one address are both refused.
func (s *Store) bind(docs []bson.M) {
	seen := map[string]int{}
	other := map[string]bool{}
	for _, d := range docs {
		addr := jsmongo.GetString(d, "protocolSourceObjectAddress", "")
		if addr == "" {
			continue
		}
		id := jsmongo.GetDouble(d, "_id", 0)
		if jsmongo.GetString(d, "origin", "") != "supervised" || id <= 0 {
			other[addr] = true
			continue
		}
		seen[addr]++
		s.points[addr] = point{id: id, typ: jsmongo.GetString(d, "type", "")}
	}
	for addr, n := range seen {
		if n > 1 {
			delete(s.points, addr)
			s.refuse(addr, "two points have this address")
		}
	}
	for addr := range other {
		if seen[addr] == 0 {
			s.refuse(addr, "the address belongs to a command or calculated point")
		}
	}
}

// refuse remembers an address that cannot be used until the next Load (mu held).
func (s *Store) refuse(addr, reason string) {
	if _, ok := s.refused[addr]; ok {
		return
	}
	s.refused[addr] = reason
	if s.logged[addr] || len(s.logged) >= maxLogged {
		return
	}
	s.logged[addr] = true
	jslog.Log(jslog.LevelNoLog, "Connection %d: address %q refused: %s", s.cfg.Number, addr, reason)
}

// resolve gives the points of the samples, creating those that are missing and
// allowed (mu held). An error means the batch must be sent again.
func (s *Store) resolve(ctx context.Context, samples []mapping.Sample, n *Counts) ([]write, error) {
	var missing []string
	for _, v := range samples {
		if _, ok := s.points[v.Address]; !ok && s.refused[v.Address] == "" {
			missing = append(missing, v.Address)
		}
	}
	if len(missing) > 0 {
		// created by an operator or by the other node since the last Load
		f := s.bindingFilter()
		f["protocolSourceObjectAddress"] = bson.M{"$in": missing}
		docs, err := jsmongo.FindAll(ctx, s.coll, f, options.Find().SetProjection(bindingFields))
		if err != nil {
			return nil, err
		}
		s.bind(docs)
	}
	creating := s.cfg.AutoCreateTags
	if creating && slices.ContainsFunc(missing, func(a string) bool {
		_, ok := s.points[a]
		return !ok && s.refused[a] == ""
	}) {
		var err error
		if creating, err = s.configured(ctx); err != nil {
			return nil, err
		}
	}
	out := make([]write, 0, len(samples))
	for _, v := range samples {
		if s.refused[v.Address] != "" {
			n.Refused++
			continue
		}
		p, ok := s.points[v.Address]
		if !ok && !creating {
			n.Unbound++
			continue
		}
		if !ok {
			var err error
			if p, ok, err = s.create(ctx, v, n); err != nil {
				return nil, err
			} else if !ok {
				continue
			}
		}
		if p.typ != v.Type {
			n.TypeMismatch++
			continue
		}
		out = append(out, write{p, v})
	}
	return out, nil
}

// configured says whether the connection is still stored and enabled. The
// server deletes a connection before its points, and the driver learns of it
// seconds later: without this it would create the points again.
func (s *Store) configured(ctx context.Context) (bool, error) {
	err := s.conns.FindOne(ctx, bson.M{
		"protocolDriver": mapping.DriverName, "protocolConnectionNumber": s.cfg.Number, "enabled": true,
	}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	return err == nil, err
}

// create inserts the point of a sample (mu held).
func (s *Store) create(ctx context.Context, v mapping.Sample, n *Counts) (point, bool, error) {
	if len(v.Address) > maxAddress {
		s.refuse(v.Address, "the address is too long")
		n.Refused++
		return point{}, false, nil
	}
	now := time.Now()
	for len(s.created) > 0 && now.Sub(s.created[0]) >= time.Minute {
		s.created = s.created[1:]
	}
	if len(s.points) >= s.cfg.Options.Limits.MaxPoints ||
		len(s.created) >= s.cfg.Options.Limits.MaxNewPointsPerMinute {
		n.OverQuota++
		return point{}, false, nil
	}

	for range 5 {
		id := s.keys.Next(ctx, s.coll, s.cfg.Number)
		if id >= s.keys.Top(s.cfg.Number) {
			s.refuse(v.Address, "the _id range of the connection is exhausted")
			n.Refused++
			return point{}, false, nil
		}
		_, err := s.coll.InsertOne(ctx, s.document(v, id))
		if err == nil {
			p := point{id: id, typ: v.Type}
			s.points[v.Address] = p
			s.created = append(s.created, now)
			return p, true, nil
		}
		// the lookup behind a key may have failed: read the range again
		s.keys.Reset()
		if !mongo.IsDuplicateKeyError(err) {
			return point{}, false, err
		}
		// either the key or the tag name is taken
		var d bson.M
		err = s.coll.FindOne(ctx, bson.M{"tag": v.Tag}, options.FindOne().SetProjection(bson.M{
			"_id": 1, "type": 1, "origin": 1, "protocolSourceConnectionNumber": 1,
			"protocolSourceCommonAddress": 1, "protocolSourceObjectAddress": 1,
		})).Decode(&d)
		switch {
		case errors.Is(err, mongo.ErrNoDocuments):
			continue // the key was taken
		case err != nil:
			return point{}, false, err
		}
		if !s.isBinding(d, v.Address) {
			s.refuse(v.Address, fmt.Sprintf("the tag name %q is used by another point", v.Tag))
			n.Refused++
			return point{}, false, nil
		}
		p := point{id: jsmongo.GetDouble(d, "_id", 0), typ: jsmongo.GetString(d, "type", "")}
		s.points[v.Address] = p
		return p, true, nil
	}
	return point{}, false, fmt.Errorf("no free key for %q", v.Address)
}

func (s *Store) isBinding(d bson.M, addr string) bool {
	return jsmongo.GetString(d, "origin", "") == "supervised" &&
		jsmongo.GetDouble(d, "protocolSourceConnectionNumber", 0) == float64(s.cfg.Number) &&
		jsmongo.GetString(d, "protocolSourceCommonAddress", "?") == "" &&
		jsmongo.GetString(d, "protocolSourceObjectAddress", "") == addr
}

// document is a new point. It starts invalid; the first sample is written by
// an update, which the data processors follow.
func (s *Store) document(v mapping.Sample, id float64) bson.M {
	m := s.cfg.Options.Mapping
	groups := [3]string{DefaultGroup1(s.cfg.Number), s.cfg.Name, ""}
	if len(m.Groups) > 0 {
		groups = [3]string{}
		copy(groups[:], m.Groups)
	}
	off, on, alarm := "", "", -1.0
	if v.Type == catalog.Digital {
		off, on = "false", "true"
		if v.Field.StateTextFalse != "" {
			off = v.Field.StateTextFalse
		}
		if v.Field.StateTextTrue != "" {
			on = v.Field.StateTextTrue
		}
	}
	if v.Field.AlarmState != nil {
		alarm = float64(*v.Field.AlarmState)
	}
	// The data processors take any change of a digital as news. A point that
	// alarms when false starts true, so that a good first sample raises nothing
	// and a bad one does.
	initial, initialText := 0.0, ""
	if v.Type == catalog.Digital && alarm == 0 {
		initial, initialText = 1, on
	}
	doc := jstags.BaseDoc()
	for k, value := range map[string]any{
		"_id":                            id,
		"tag":                            v.Tag,
		"type":                           v.Type,
		"origin":                         "supervised",
		"description":                    groups[0] + "~" + groups[1] + "~" + v.Address,
		"ungroupedDescription":           v.Address,
		"group1":                         groups[0],
		"group2":                         groups[1],
		"group3":                         groups[2],
		"unit":                           v.Field.Unit,
		"commissioningRemarks":           "Auto created by the " + mapping.DriverName + " driver - " + time.Now().UTC().Format(time.RFC3339),
		"priority":                       3.0,
		"protocolSourceConnectionNumber": float64(s.cfg.Number),
		"protocolSourceCommonAddress":    "",
		"protocolSourceObjectAddress":    v.Address,
		"protocolSourceASDU":             v.Type,
		"protocolSourceCommandDuration":  0.0,
		"protocolSourceCommandUseSBO":    false,
		"alarmState":                     alarm,
		"stateTextFalse":                 off,
		"stateTextTrue":                  on,
		"eventTextFalse":                 off,
		"eventTextTrue":                  on,
		"value":                          initial,
		"valueString":                    initialText,
		"valueJson":                      nil,
		"commandOfSupervised":            0.0,
		"supervisedOfCommand":            0.0,
		"invalid":                        true,
		"invalidDetectTimeout":           s.timeout(),
		autoTimeout:                      s.timeout(),
		"protocolDestinations":           bson.A{},
		"timeTag":                        jsmongo.Now(),
	} {
		doc[k] = value
	}
	return doc
}

// DefaultGroup1 is group1 of the points of a connection without groups.
func DefaultGroup1(connection int) string {
	return fmt.Sprintf("%s:%d", mapping.DriverName, connection)
}

// Write stores the samples of a batch under an ownership generation. It
// returns once every sample has its final disposition; after an error the
// batch must be sent again.
func (s *Store) Write(ctx context.Context, samples []mapping.Sample, generation float64, received time.Time) (Counts, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, Deadline)
	defer cancel()

	var n Counts
	writes, err := s.resolve(ctx, samples, &n)
	if err != nil {
		return n, err
	}
	now := time.Now()
	passed := writes[:0]
	for _, w := range writes {
		value := w.sample.Value
		if w.typ == catalog.String {
			value = math.NaN()
		}
		if s.gate.Offer(now, w.id, value, w) {
			passed = append(passed, w)
		} else {
			n.Held++
		}
	}
	err = s.commit(ctx, passed, generation, received, &n)
	if err == nil {
		// what was just written replaces an older value still to be written
		for _, w := range passed {
			if old, ok := s.unwritten[w.id]; ok && !old.sample.Time.After(w.sample.Time) {
				delete(s.unwritten, w.id)
			}
		}
		s.waiting.Store(int64(len(s.unwritten)))
	}
	s.account(n)
	return n, err
}

// filter matches the point of a write only when the sample is newer than what
// is stored.
func (s *Store) filter(w write, generation float64) bson.M {
	return bson.M{
		"_id":                            w.id,
		"protocolSourceConnectionNumber": s.cfg.Number,
		"protocolSourceCommonAddress":    "",
		"protocolSourceObjectAddress":    w.sample.Address,
		"origin":                         "supervised",
		"$or": bson.A{
			bson.M{"sourceDataUpdate.ownerGeneration": bson.M{"$exists": false}},
			bson.M{"sourceDataUpdate.ownerGeneration": bson.M{"$lt": generation}},
			bson.M{
				"sourceDataUpdate.ownerGeneration":  generation,
				"sourceDataUpdate.collectorTimeTag": bson.M{"$lt": w.sample.Time},
			},
		},
	}
}

// commit writes in bulk and classifies what did not match (mu held).
func (s *Store) commit(ctx context.Context, writes []write, generation float64, received time.Time, n *Counts) error {
	for len(writes) > 0 {
		chunk := writes[:min(len(writes), chunkSize)]
		writes = writes[len(chunk):]
		models := make([]mongo.WriteModel, len(chunk))
		for i, w := range chunk {
			models[i] = jsrtdata.UpdateOne(s.filter(w, generation),
				w.sample.SourceDataUpdate(s.cfg.Number, generation, received))
		}
		res, err := s.coll.BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false))
		if err != nil {
			return err
		}
		n.Written += res.MatchedCount
		if res.MatchedCount < int64(len(chunk)) {
			if err := s.classify(ctx, chunk, generation, int64(len(chunk))-res.MatchedCount, n); err != nil {
				return err
			}
		}
	}
	return nil
}

// classify tells why some writes of a chunk matched nothing.
func (s *Store) classify(ctx context.Context, chunk []write, generation float64, missed int64, n *Counts) error {
	ids := make([]float64, len(chunk))
	for i, w := range chunk {
		ids[i] = w.id
	}
	docs, err := jsmongo.FindAll(ctx, s.coll, bson.M{"_id": bson.M{"$in": ids}}, options.Find().SetProjection(bson.M{
		"origin": 1, "protocolSourceConnectionNumber": 1, "protocolSourceCommonAddress": 1,
		"protocolSourceObjectAddress": 1, "sourceDataUpdate.ownerGeneration": 1,
		"sourceDataUpdate.collectorTimeTag": 1,
	}))
	if err != nil {
		return err
	}
	byID := map[float64]bson.M{}
	for _, d := range docs {
		byID[jsmongo.GetDouble(d, "_id", 0)] = d
	}
	var unbound, late int64
	notOwner := false
	for _, w := range chunk {
		d := byID[w.id]
		if d == nil || !s.isBinding(d, w.sample.Address) {
			// removed or moved: look for it again at the next sample
			delete(s.points, w.sample.Address)
			unbound++
			continue
		}
		sdu := jsmongo.GetDoc(d, "sourceDataUpdate")
		switch g := jsmongo.GetDouble(sdu, "ownerGeneration", 0); {
		case g > generation:
			notOwner = true
		case g == generation && jsmongo.GetTime(sdu, "collectorTimeTag").After(w.sample.Time):
			late++
		}
	}
	if notOwner {
		return ErrNotOwner
	}
	n.Unbound += unbound
	n.Late += late
	n.Replays += max(0, missed-unbound-late)
	return nil
}

// Suppress takes the suppressed points of the connection from the documents of
// pointSuppressions.
func (s *Store) Suppress(now time.Time, docs []bson.M) {
	entries := map[float64]jsscan.Entry{}
	for _, d := range docs {
		e, ok := jsscan.EntryOf(d)
		if ok && jsmongo.GetDouble(d, "protocolSourceConnectionNumber", 0) == float64(s.cfg.Number) {
			entries[jsmongo.ToFloat(d["_id"], 0)] = e
		}
	}
	s.gate.Set(now, entries)
}

// Flush writes the held values whose interval ended. A value that could not be
// written is tried again at the next call; a newer owner makes it obsolete.
func (s *Store) Flush(ctx context.Context, generation float64) error {
	if s.gate.Len() == 0 && s.waiting.Load() == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gate.Flush(time.Now(), func(w write) { s.unwritten[w.id] = w })
	s.waiting.Store(int64(len(s.unwritten)))
	if len(s.unwritten) == 0 {
		return nil
	}
	due := slices.Collect(maps.Values(s.unwritten))
	ctx, cancel := context.WithTimeout(ctx, Deadline)
	defer cancel()
	var n Counts
	err := s.commit(ctx, due, generation, time.Now(), &n)
	if err == nil || errors.Is(err, ErrNotOwner) {
		clear(s.unwritten)
		s.waiting.Store(0)
	}
	s.account(n)
	return err
}

// autoTimeout is the field of a point that holds the invalidity timeout the
// driver gave it, which tells it from one an operator changed.
const autoTimeout = "telegrafAutoTimeout"

// timeout is the invalidity timeout of the points, in seconds.
func (s *Store) timeout() float64 {
	return math.Ceil(float64(s.cfg.Options.Limits.StaleAfterMs) / 1000)
}

// SyncTimeout gives the existing points the configured timeout. Points whose
// timeout an operator changed keep it.
func (s *Store) SyncTimeout(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	f := s.bindingFilter()
	f["origin"] = "supervised"
	f[autoTimeout] = bson.M{"$exists": true, "$ne": s.timeout()}
	f["$expr"] = bson.M{"$eq": bson.A{"$invalidDetectTimeout", "$" + autoTimeout}}
	_, err := s.coll.UpdateMany(ctx, f, bson.M{"$set": bson.M{
		"invalidDetectTimeout": s.timeout(), autoTimeout: s.timeout(),
	}})
	return err
}

// ScanStats adds the state of the scan suppression to the statistics.
func (s *Store) ScanStats(st bson.M, l *jsscan.Loader) {
	n := s.cfg.Number
	jsscan.StatsOf(st, &s.gate, l, n, func(float64) int { return n },
		func(k float64) bson.M { return jsscan.KeyName(k) })
}
