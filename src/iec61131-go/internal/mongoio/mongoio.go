/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package mongoio is the field I/O of a PLC resource: a nautilus io.Driver
// that reads the bound realtimeData tags at the start of every scan (one
// batched find, no change streams) and publishes the outputs that changed
// as sourceDataUpdate documents for the data processor.
package mongoio

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"iec61131-go/internal/engine"
	"iec61131-go/internal/project"

	"github.com/riclolsen/json-scada/src/go-common/jsrtdata"

	nio "github.com/joyautomation/nautilus/io"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ChunkSize is the largest $in list of one find; longer lists are split
// into chunks read in parallel.
var ChunkSize = 1000

// InputBinding is one input variable and the tag it reads.
type InputBinding struct {
	Variable        string // declared spelling (the tag-store name)
	Tag             string
	ID              any // realtimeData _id; nil when the tag was not found
	Field           string
	Kind            engine.Kind
	Bits            int
	QualityVariable string
}

// OutputBinding is one published variable path and its tag.
type OutputBinding struct {
	ID      any
	Tag     string
	Path    string // as configured (protocolSourceObjectAddress)
	Root    string // declared spelling of the root variable
	TagType string // realtimeData type: digital, analog, string, json
}

// Counters are the driver's own statistics.
type Counters struct {
	Reads, ReadErrors, Writes, WriteErrors, Published, Clamps uint64
	InputsBad, InputsUnresolved                               int
}

type lastPub struct {
	value   float64
	str     string
	json    string // valueJsonAtSource, when hasJSON
	hasJSON bool
	invalid bool
	at      time.Time
}

// Driver implements io.Driver, io.InputsReadier and io.QualityReporter.
type Driver struct {
	Coll        *mongo.Collection
	ConnNumber  int
	Originator  string
	ReadTimeout time.Duration
	MaxAge      time.Duration // 0: inputs never go stale
	MinInterval time.Duration // analog output publish rate limit; 0: none
	// Publishing gates output writes (the active node and run mode).
	Publishing func() bool
	// Faulted reports a logic fault: outputs are published invalid while it holds.
	Faulted func() bool
	// Reader reads a variable path from the running resource (member and
	// element paths of composite outputs).
	Reader func(path string) (any, bool)
	// Now is the clock (tests).
	Now func() time.Time

	// pubMu serializes the publications (scan, rate limit, fault, refresh)
	// from building the updates to recording them, so an older value can
	// never land after a newer one.
	pubMu sync.Mutex
	// want asks the runtime for every output on the next scan (outputs
	// newly bound, forgotten or whose write failed).
	want atomic.Bool

	mu       sync.RWMutex
	inputs   []InputBinding
	byID     map[string][]int
	ids      []any
	outputs  map[string][]OutputBinding // lower-case root → bindings
	quality  map[string]nio.Quality
	last     map[string]lastPub // output key → last published
	pending  map[string]pendingPub
	ready    atomic.Bool
	counters Counters
}

type pendingPub struct {
	b   OutputBinding
	val any
}

// IDKey is the map key of a realtimeData _id.
func IDKey(id any) string {
	switch t := id.(type) {
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int32:
		return strconv.FormatInt(int64(t), 10)
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	case bson.ObjectID:
		return t.Hex()
	case string:
		return "s:" + t
	}
	return fmt.Sprint(id)
}

func (d *Driver) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// SetBindings swaps the bindings (between scans; safe while running).
func (d *Driver) SetBindings(inputs []InputBinding, outputs []OutputBinding) {
	byID := map[string][]int{}
	var ids []any
	for i, in := range inputs {
		if in.ID == nil {
			continue
		}
		k := IDKey(in.ID)
		if _, seen := byID[k]; !seen {
			ids = append(ids, in.ID)
		}
		byID[k] = append(byID[k], i)
	}
	outs := map[string][]OutputBinding{}
	for _, o := range outputs {
		k := strings.ToLower(o.Root)
		outs[k] = append(outs[k], o)
	}
	d.mu.Lock()
	d.inputs, d.byID, d.ids, d.outputs = inputs, byID, ids, outs
	if d.last == nil {
		d.last = map[string]lastPub{}
	}
	for _, o := range outputs {
		if _, published := d.last[IDKey(o.ID)]; !published {
			d.want.Store(true) // a new tag: publish its current value
			break
		}
	}
	d.mu.Unlock()
}

// OutputsWanted implements io.OutputsRequester: true once after outputs
// were bound, forgotten or failed to write, so the next scan hands every
// output, changed or not.
func (d *Driver) OutputsWanted() bool {
	return d.want.Swap(false)
}

// Inputs returns the current input bindings.
func (d *Driver) Inputs() []InputBinding {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.inputs
}

// Counters returns a copy of the statistics.
func (d *Driver) Counters() Counters {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.counters
}

// InputsReady holds the first scan until the first successful read. The
// runtime asks before it scans, so a not-ready driver tries a read itself.
func (d *Driver) InputsReady() bool {
	if !d.ready.Load() {
		_, _ = d.ReadInputs()
	}
	return d.ready.Load()
}

// Quality reports the inputs that are not Good.
func (d *Driver) Quality() map[string]nio.Quality {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.quality
}

var inputProjection = bson.M{"value": 1, "valueString": 1, "valueJson": 1, "invalid": 1, "transient": 1, "alarmed": 1, "timeTag": 1, "type": 1}

// ReadInputs reads every bound tag with one find per chunk of ids.
func (d *Driver) ReadInputs() (nio.Values, error) {
	d.mu.RLock()
	inputs, ids := d.inputs, d.ids
	d.mu.RUnlock()

	docs := make(map[string]bson.M, len(ids))
	if len(ids) > 0 {
		timeout := d.ReadTimeout
		if timeout <= 0 {
			timeout = 2 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		var mu sync.Mutex
		var wg sync.WaitGroup
		var firstErr error
		for start := 0; start < len(ids); start += ChunkSize {
			end := min(start+ChunkSize, len(ids))
			wg.Add(1)
			go func(chunk []any) {
				defer wg.Done()
				res, err := d.find(ctx, chunk)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					if firstErr == nil {
						firstErr = err
					}
					return
				}
				for k, v := range res {
					docs[k] = v
				}
			}(ids[start:end])
		}
		wg.Wait()
		if firstErr != nil {
			d.mu.Lock()
			d.counters.ReadErrors++
			d.mu.Unlock()
			return nil, firstErr
		}
	}

	now := d.now()
	vals := make(nio.Values, len(inputs)*2)
	quality := map[string]nio.Quality{}
	clamps := uint64(0)
	bad, unresolved := 0, 0
	for _, in := range inputs {
		q := nio.Good
		var doc bson.M
		if in.ID == nil {
			q = nio.NotConnected
			unresolved++
		} else if doc = docs[IDKey(in.ID)]; doc == nil {
			q = nio.NotConnected
			unresolved++
		}
		if doc != nil {
			raw := fieldValue(doc, in.Field)
			v, err := engine.CoerceKind(in.Kind, in.Bits, raw)
			if errors.Is(err, engine.ErrClamped) {
				clamps++
				err = nil
			}
			if err == nil {
				vals[in.Variable] = v
			} else {
				q = nio.Bad
			}
			if in.Field == project.FieldValue || in.Field == project.FieldValueString || in.Field == project.FieldValueJSON {
				if b, _ := doc["invalid"].(bool); b {
					q = nio.Bad
				} else if d.MaxAge > 0 {
					if tt, ok := doc["timeTag"].(bson.DateTime); ok && now.Sub(tt.Time()) > d.MaxAge {
						q = nio.Stale
					}
				}
			}
		}
		if q != nio.Good {
			quality[in.Variable] = q
			bad++
		}
		if in.QualityVariable != "" {
			vals[in.QualityVariable] = q != nio.Good
		}
	}
	d.mu.Lock()
	d.quality = quality
	d.counters.Reads++
	d.counters.Clamps += clamps
	d.counters.InputsBad = bad
	d.counters.InputsUnresolved = unresolved
	d.mu.Unlock()
	d.ready.Store(true)
	return vals, nil
}

func (d *Driver) find(ctx context.Context, ids []any) (map[string]bson.M, error) {
	cur, err := d.Coll.Find(ctx, bson.M{"_id": bson.M{"$in": ids}}, options.Find().SetProjection(inputProjection))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := make(map[string]bson.M, len(ids))
	for cur.Next(ctx) {
		var doc bson.M
		if err := cur.Decode(&doc); err != nil {
			return nil, err
		}
		out[IDKey(doc["_id"])] = doc
	}
	return out, cur.Err()
}

// fieldValue picks the bound field of a realtimeData document; a json
// value is rendered as its JSON text.
func fieldValue(doc bson.M, field string) any {
	v := doc[field]
	switch field {
	case project.FieldValueJSON:
		if v == nil {
			return ""
		}
		if s, ok := v.(string); ok {
			return s
		}
		j, err := bson.MarshalExtJSON(bson.M{"v": v}, false, false)
		if err != nil {
			return ""
		}
		s := string(j)
		return strings.TrimSuffix(strings.TrimPrefix(s, `{"v":`), "}")
	case project.FieldInvalid, project.FieldTransient, project.FieldAlarmed:
		b, _ := v.(bool)
		return b
	}
	if dt, ok := v.(bson.DateTime); ok {
		return float64(dt)
	}
	return v
}

// WriteOutputs publishes the outputs that changed since they were last
// written. The map is reused by the runtime and is not kept.
func (d *Driver) WriteOutputs(v nio.Values) error {
	if d.Publishing != nil && !d.Publishing() {
		return nil
	}
	d.pubMu.Lock()
	defer d.pubMu.Unlock()
	invalid := d.Faulted != nil && d.Faulted()
	d.mu.RLock()
	outs := d.outputs
	d.mu.RUnlock()

	now := d.now()
	var models []mongo.WriteModel
	var keys []string
	var pubs []lastPub
	d.mu.Lock()
	for root, val := range v {
		for _, b := range outs[strings.ToLower(root)] {
			x := val
			if !strings.EqualFold(b.Path, b.Root) {
				var ok bool
				if x, ok = d.memberValue(val, b); !ok {
					continue
				}
			}
			m, k, lp, ok := d.model(b, x, invalid, now, false)
			if !ok {
				continue
			}
			models, keys, pubs = append(models, m), append(keys, k), append(pubs, lp)
		}
	}
	d.mu.Unlock()
	return d.flush(models, keys, pubs)
}

// memberValue extracts a member path's value: from the runtime when a
// Reader is set (exact IEC semantics), else from a struct's plain map.
func (d *Driver) memberValue(root any, b OutputBinding) (any, bool) {
	if d.Reader != nil {
		return d.Reader(b.Path)
	}
	m, ok := root.(map[string]any)
	if !ok {
		return nil, false
	}
	rest := b.Path[len(b.Root):]
	if !strings.HasPrefix(rest, ".") || strings.ContainsAny(rest[1:], ".[") {
		return nil, false
	}
	for k, x := range m {
		if strings.EqualFold(k, rest[1:]) {
			return x, true
		}
	}
	return nil, false
}

// model builds the update of one output unless it is unchanged (or, for an
// analog, rate limited: then it is kept pending). Callers hold d.mu.
func (d *Driver) model(b OutputBinding, val any, invalid bool, now time.Time, force bool) (mongo.WriteModel, string, lastPub, bool) {
	p := engine.Publish(val)
	key := IDKey(b.ID)
	lp := lastPub{value: p.Value, str: p.ValueString, invalid: invalid, at: now}
	prev, had := d.last[key]
	if had && !force && prev.invalid == invalid && prev.str == p.ValueString && (prev.value == p.Value || (math.IsNaN(prev.value) && math.IsNaN(p.Value))) {
		delete(d.pending, key) // back to the published value: drop a held one
		return nil, "", lastPub{}, false
	}
	if had && !force && d.MinInterval > 0 && b.TagType == "analog" && prev.invalid == invalid && now.Sub(prev.at) < d.MinInterval {
		if d.pending == nil {
			d.pending = map[string]pendingPub{}
		}
		d.pending[key] = pendingPub{b: b, val: val}
		return nil, "", lastPub{}, false
	}
	delete(d.pending, key)
	u := jsrtdata.SourceDataUpdate{
		ValueAtSource:       p.Value,
		ValueStringAtSource: p.ValueString,
		TimeTag:             now,
		InvalidAtSource:     invalid,
		Extra: bson.M{
			"originator":        d.Originator,
			"transientAtSource": false,
		},
	}
	if p.JSON != "" || b.TagType == "json" {
		j := p.JSON
		if j == "" {
			j = p.ValueString
		}
		u.Extra["valueJsonAtSource"] = j
		lp.json, lp.hasJSON = j, true
	}
	return jsrtdata.UpdateOne(bson.M{"_id": b.ID}, u), key, lp, true
}

// republish is the update that writes a published value again, with its
// JSON (the data processor clears valueJson when it is missing).
func (d *Driver) republish(b OutputBinding, prev lastPub, invalid bool, now time.Time) mongo.WriteModel {
	u := jsrtdata.SourceDataUpdate{
		ValueAtSource: prev.value, ValueStringAtSource: prev.str, TimeTag: now, InvalidAtSource: invalid,
		Extra: bson.M{"originator": d.Originator, "transientAtSource": false},
	}
	if prev.hasJSON {
		u.Extra["valueJsonAtSource"] = prev.json
	}
	return jsrtdata.UpdateOne(bson.M{"_id": b.ID}, u)
}

func (d *Driver) flush(models []mongo.WriteModel, keys []string, pubs []lastPub) error {
	if len(models) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := d.Coll.BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false))
	d.mu.Lock()
	defer d.mu.Unlock()
	d.counters.Writes++
	if err != nil {
		d.counters.WriteErrors++
		d.want.Store(true) // not recorded: the next scan sends them again
		return err
	}
	for i, k := range keys {
		d.last[k] = pubs[i]
	}
	d.counters.Published += uint64(len(models))
	return nil
}

// FlushPending publishes the rate-limited analog outputs whose interval
// elapsed (the trailing edge, so the latest value is never lost).
func (d *Driver) FlushPending() error {
	if d.Publishing != nil && !d.Publishing() {
		return nil
	}
	d.pubMu.Lock()
	defer d.pubMu.Unlock()
	invalid := d.Faulted != nil && d.Faulted()
	now := d.now()
	var models []mongo.WriteModel
	var keys []string
	var pubs []lastPub
	d.mu.Lock()
	for k, p := range d.pending {
		if prev, ok := d.last[k]; ok && now.Sub(prev.at) < d.MinInterval {
			continue
		}
		delete(d.pending, k)
		m, key, lp, ok := d.model(p.b, p.val, invalid, now, true)
		if ok {
			models, keys, pubs = append(models, m), append(keys, key), append(pubs, lp)
		}
	}
	d.mu.Unlock()
	return d.flush(models, keys, pubs)
}

// SetInvalid republishes every output already published with the given
// invalid flag (on a fault, a stop or a shutdown, and when it clears).
func (d *Driver) SetInvalid(invalid bool) error {
	d.pubMu.Lock()
	defer d.pubMu.Unlock()
	now := d.now()
	var models []mongo.WriteModel
	var keys []string
	var pubs []lastPub
	d.mu.Lock()
	for _, bs := range d.outputs {
		for _, b := range bs {
			k := IDKey(b.ID)
			prev, ok := d.last[k]
			if !ok || prev.invalid == invalid {
				continue
			}
			lp := prev
			lp.invalid, lp.at = invalid, now
			models, keys, pubs = append(models, d.republish(b, prev, invalid, now)), append(keys, k), append(pubs, lp)
		}
	}
	d.mu.Unlock()
	return d.flush(models, keys, pubs)
}

// RefreshStale republishes, unchanged, the outputs last published more
// than maxAge ago, so a steady output does not expire in the data
// processor (invalidDetectTimeout). Rate-limited outputs waiting in
// pending are left to FlushPending.
func (d *Driver) RefreshStale(maxAge time.Duration) error {
	if maxAge <= 0 || (d.Publishing != nil && !d.Publishing()) {
		return nil
	}
	d.pubMu.Lock()
	defer d.pubMu.Unlock()
	now := d.now()
	var models []mongo.WriteModel
	var keys []string
	var pubs []lastPub
	done := map[string]bool{}
	d.mu.Lock()
	for _, bs := range d.outputs {
		for _, b := range bs {
			k := IDKey(b.ID)
			prev, ok := d.last[k]
			if !ok || done[k] || now.Sub(prev.at) < maxAge {
				continue
			}
			if _, pend := d.pending[k]; pend {
				continue
			}
			done[k] = true
			lp := prev
			lp.at = now
			models, keys, pubs = append(models, d.republish(b, prev, prev.invalid, now)), append(keys, k), append(pubs, lp)
		}
	}
	d.mu.Unlock()
	return d.flush(models, keys, pubs)
}

// Forget drops the record of what was published, so the next write sends
// every output (after a takeover, the other node may have written them).
func (d *Driver) Forget() {
	d.mu.Lock()
	d.last = map[string]lastPub{}
	d.pending = nil
	d.mu.Unlock()
	d.want.Store(true)
}
