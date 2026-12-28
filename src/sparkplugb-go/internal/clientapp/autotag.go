/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Automatic creation of the supervised tags for the metrics received. The
// tags are created on a goroutine of their own, since the messages must not
// wait for the database; the latest value of each one waits for its tag.

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	"sparkplugb-go/internal/drv"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jstags"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// TagPrefix starts the names of the tags created.
const TagPrefix = "SPB"

// TagStore is what the creation of tags needs from realtimeData.
type TagStore interface {
	// Existing returns the supervised tags of the connection with one of the
	// addresses.
	Existing(ctx context.Context, addrs []string) ([]bson.M, error)
	// NextKey is a free _id; with again, one was refused as used.
	NextKey(ctx context.Context, again bool) float64
	Insert(ctx context.Context, doc bson.M) error
}

// MongoTags is the realtimeData collection; keys come from the connection's
// _id range.
type MongoTags struct {
	Coll       *mongo.Collection
	ConnNumber float64
	Keys       *jstags.KeyAllocator
}

// bindingFields are the fields of realtimeData that a binding needs.
var bindingFields = bson.M{"_id": 1, "tag": 1, "type": 1, "protocolSourceObjectAddress": 1}

// Existing implements TagStore.
func (m MongoTags) Existing(ctx context.Context, addrs []string) ([]bson.M, error) {
	return jsmongo.FindAll(ctx, m.Coll, bson.M{
		"protocolSourceConnectionNumber": m.ConnNumber,
		"protocolSourceObjectAddress":    bson.M{"$in": addrs},
		"origin":                         bson.M{"$ne": "command"},
	}, options.Find().SetProjection(bindingFields))
}

// NextKey implements TagStore.
func (m MongoTags) NextKey(ctx context.Context, again bool) float64 {
	if again {
		m.Keys.Reset()
	}
	return m.Keys.Next(ctx, m.Coll, int(m.ConnNumber))
}

// Insert implements TagStore.
func (m MongoTags) Insert(ctx context.Context, doc bson.M) error {
	_, err := m.Coll.InsertOne(ctx, doc)
	return err
}

// newTag is a tag to be created, with the latest value for it.
type newTag struct {
	cat          Catalog
	v            Value
	cot, message string
	at           time.Time
}

// createBatch is how many tags are created before the tags are free for a
// reload.
const createBatch = 200

// wantTag asks for a tag for a metric without one (mu held).
func (c *Connection) wantTag(i item, v Value, cot, message string, at time.Time, birth bool) {
	if !c.Cfg.AutoCreateTags || c.Tags == nil || strings.Contains(i.addr, "/Node Control|") {
		return
	}
	t := c.pending[i.addr]
	if t == nil {
		t = &newTag{cat: catalogOf(i.m, i.dt)}
		c.pending[i.addr] = t
		c.order = append(c.order, i.addr)
	} else {
		if birth {
			t.cat = catalogOf(i.m, i.dt)
		}
		if v.Historical && !t.v.Historical {
			return
		}
	}
	t.v, t.cot, t.message, t.at = v, cot, message, at
	select {
	case c.newTags <- struct{}{}:
	default:
	}
}

// createTags creates the tags asked for until ctx ends.
func (c *Connection) createTags(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.newTags:
		}
		created := 0
		for {
			n, left, err := c.createSome(ctx)
			created += n
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				jslog.Log(jslog.LevelBasic, "%s: tag creation error, will retry: %v", c.Cfg.Name, err)
				if !sleepCtx(ctx, 5*time.Second) {
					return
				}
				continue
			}
			if !left {
				break
			}
		}
		if created > 0 {
			jslog.Log(jslog.LevelBasic, "%s: auto-created %d tags", c.Cfg.Name, created)
		}
	}
}

func (c *Connection) createSome(ctx context.Context) (created int, left bool, err error) {
	c.loadMu.Lock() // a reload must not miss a tag created while it reads
	defer c.loadMu.Unlock()
	c.mu.Lock()
	addrs := append([]string{}, c.order[:min(createBatch, len(c.order))]...)
	c.mu.Unlock()
	if len(addrs) == 0 {
		return 0, false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	docs, err := c.Tags.Existing(ctx, addrs)
	if err != nil {
		return 0, true, err
	}
	exists := map[string][]bson.M{}
	for _, d := range docs {
		a := fieldStr(d, "protocolSourceObjectAddress")
		exists[a] = append(exists[a], d)
	}
	for _, addr := range addrs {
		c.mu.Lock()
		bound := len(c.bindings[addr]) > 0 // by a reload meanwhile
		cat := c.pending[addr].cat
		c.mu.Unlock()
		list := exists[addr]
		if !bound && len(list) == 0 {
			doc, err := c.insertTag(ctx, addr, cat)
			if err != nil {
				return created, true, err
			}
			created++
			list = []bson.M{doc}
		}
		c.mu.Lock()
		if !bound {
			for _, d := range list {
				c.bind(newBinding(d))
			}
		}
		t := c.pending[addr]
		delete(c.pending, addr)
		c.order = c.order[1:]
		for _, b := range c.bindings[addr] {
			c.pub.put(b, t.v, t.cot, t.message, t.at)
		}
		left = len(c.order) > 0
		c.mu.Unlock()
	}
	return created, left, nil
}

// insertTag inserts the tag of an address, with a "~N" suffix when its name is
// used by a tag of another address.
func (c *Connection) insertTag(ctx context.Context, addr string, cat Catalog) (bson.M, error) {
	name := TagPrefix + ":" + drv.JSNumberString(c.Cfg.ConnNumber) + ":" + strings.TrimPrefix(addr, namespace+"/")
	tag, again := name, false
	n := 2
	var err error
	for range 50 {
		doc := c.tagDoc(addr, cat, tag, c.Tags.NextKey(ctx, again))
		if err = c.Tags.Insert(ctx, doc); err == nil {
			return doc, nil
		}
		if !mongo.IsDuplicateKeyError(err) {
			return nil, err
		}
		if strings.Contains(err.Error(), "_id_") {
			again = true // the other node of a redundant pair took the key
			continue
		}
		again = false
		tag = fmt.Sprintf("%s~%d", name, n)
		n++
	}
	return nil, fmt.Errorf("no free name for %s: %w", name, err)
}

// tagDoc is the realtimeData document of a tag created.
func (c *Connection) tagDoc(addr string, cat Catalog, tag string, id float64) bson.M {
	or := func(s, def string) string {
		if s != "" {
			return s
		}
		return def
	}
	p := strings.Split(strings.TrimPrefix(addr, namespace+"/"), "/")
	last := p[len(p)-1]
	group1, group2 := or(cat.Group1, c.Cfg.Name), or(cat.Group2, p[0])
	group3 := or(cat.Group3, strings.Join(p[1:len(p)-1], "/"))
	ungrouped := or(cat.Ungrouped, last)
	off, on, unit := "", "", cat.Unit
	switch cat.Type {
	case "digital":
		off, on = "false", "true"
	case "analog":
		unit = or(unit, "units")
	}
	doc := jstags.BaseDoc()
	maps.Copy(doc, bson.M{
		"_id":                            id,
		"tag":                            tag,
		"type":                           cat.Type,
		"origin":                         "supervised",
		"description":                    or(cat.Description, group1+"~"+group2+"/"+group3+"~"+ungrouped),
		"ungroupedDescription":           ungrouped,
		"group1":                         group1,
		"group2":                         group2,
		"group3":                         group3,
		"unit":                           unit,
		"commissioningRemarks":           "Auto created by the " + App.Name + " driver - " + time.Now().UTC().Format(time.RFC3339),
		"priority":                       3.0,
		"protocolSourceConnectionNumber": c.Cfg.ConnNumber,
		"protocolSourceCommonAddress":    namespace,
		"protocolSourceObjectAddress":    addr,
		"protocolSourceASDU":             cat.Asdu,
		"protocolSourceCommandDuration":  0.0,
		"protocolSourceCommandUseSBO":    false,
		"alarmState":                     -1.0,
		"stateTextFalse":                 off,
		"stateTextTrue":                  on,
		"eventTextFalse":                 off,
		"eventTextTrue":                  on,
		"value":                          0.0,
		"valueString":                    "",
		"valueJson":                      nil,
		"commandOfSupervised":            0.0,
		"supervisedOfCommand":            0.0,
		"invalid":                        true,
		"invalidDetectTimeout":           60000.0,
		"protocolDestinations":           bson.A{},
		"timeTag":                        jsmongo.Now(),
	})
	return doc
}
