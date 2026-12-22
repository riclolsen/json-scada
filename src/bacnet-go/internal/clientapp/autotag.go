/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Automatic tag creation from a device's object list: a supervised tag for the
// present value of each object of the wanted types and, for the types that can
// be written, a command tag. Existing tags (same connection, device and
// address) are left alone.

import (
	"context"
	"fmt"
	"maps"
	"time"

	"bacnet-go/internal/drv"

	"github.com/otfabric/go-bacnet"
	"github.com/otfabric/go-bacnet/service"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jstags"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// ExistingTag is a tag the connection already has.
type ExistingTag struct {
	ID                  any
	CommandOfSupervised float64
}

// TagStore is what auto creation needs from realtimeData.
type TagStore interface {
	// Existing returns the tags of a device keyed by tagKey, and their names.
	Existing(ctx context.Context, dev uint32) (map[string]ExistingTag, map[string]bool, error)
	NextKey(ctx context.Context) float64
	Insert(ctx context.Context, doc bson.M) error
	// SetCommandOf links a supervised tag to its command tag.
	SetCommandOf(ctx context.Context, id any, cmdID float64) error
}

// tagKey identifies a tag of a device by address and whether it is a command.
func tagKey(addr string, command bool) string { return fmt.Sprintf("%s|%v", addr, command) }

// MongoTags is the realtimeData collection; keys come from the connection's
// _id range.
type MongoTags struct {
	Coll       *mongo.Collection
	ConnNumber float64
	Keys       *jstags.KeyAllocator
}

// Existing implements TagStore.
func (m MongoTags) Existing(ctx context.Context, dev uint32) (map[string]ExistingTag, map[string]bool, error) {
	docs, err := jsmongo.FindAll(ctx, m.Coll, bson.M{"protocolSourceConnectionNumber": m.ConnNumber,
		"protocolSourceCommonAddress": jsmongo.AddrMatch(int(dev))})
	if err != nil {
		return nil, nil, err
	}
	byKey, names := existingTags(docs)
	return byKey, names, nil
}

func existingTags(docs []bson.M) (map[string]ExistingTag, map[string]bool) {
	byKey, names := map[string]ExistingTag{}, map[string]bool{}
	for _, d := range docs {
		names[jsmongo.GetString(d, "tag", "")] = true
		if a, err := ParseAddress(fieldStr(d, "protocolSourceObjectAddress")); err == nil {
			byKey[tagKey(a.Key(), jsmongo.GetString(d, "origin", "") == "command")] = ExistingTag{
				ID: d["_id"], CommandOfSupervised: jsmongo.GetDouble(d, "commandOfSupervised", 0)}
		}
	}
	return byKey, names
}

// NextKey implements TagStore.
func (m MongoTags) NextKey(ctx context.Context) float64 {
	return m.Keys.Next(ctx, m.Coll, int(m.ConnNumber))
}

// Insert implements TagStore.
func (m MongoTags) Insert(ctx context.Context, doc bson.M) error {
	_, err := m.Coll.InsertOne(ctx, doc)
	return err
}

// SetCommandOf implements TagStore.
func (m MongoTags) SetCommandOf(ctx context.Context, id any, cmdID float64) error {
	_, err := m.Coll.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"commandOfSupervised": cmdID}})
	return err
}

// foundObject is what the device says of one object.
type foundObject struct {
	addr        Address
	name        string
	description string
	unit        string
	active      string
	inactive    string
}

// createTags creates the missing tags of the device's objects: when a session
// starts, then when Database_Revision changes. An error is a lost device.
func (d *device) createTags(ctx context.Context) error {
	if d.c.Tags == nil || !d.c.pub.enabled() {
		return nil // on a redundant pair only the active node creates tags
	}
	rev := bacnet.PropertyReference{Identifier: bacnet.PropertyDatabaseRevision}
	res, err := d.read(ctx, []service.ReadAccessSpecification{{Object: d.object(), Properties: []bacnet.PropertyReference{rev}}})
	if err != nil {
		return err
	}
	r := res[readKey(d.object(), rev)]
	if d.tagsDone && r.err == nil && r.v.Unsigned == d.revision {
		return nil
	}
	objects, err := d.cl.ReadObjectList(ctx, d.getTarget(), d.object(), 0)
	if err != nil {
		d.c.countError(err)
		if linkError(err) && !d.alive(ctx) {
			return err
		}
		jslog.Log(jslog.LevelBasic, "%s: device %d: object list not read, no tags created: %v", d.c.Cfg.Name, d.inst, err)
		d.tagsDone = true
		return nil
	}
	var wanted []bacnet.ObjectIdentifier
	for _, o := range objects {
		if d.c.Cfg.wantsType(o.Type) {
			wanted = append(wanted, o)
		}
	}
	found := make([]foundObject, 0, len(wanted))
	for len(wanted) > 0 {
		chunk := wanted[:min(readChunk/2, len(wanted))]
		wanted = wanted[len(chunk):]
		l, err := d.describe(ctx, chunk)
		if err != nil {
			return err
		}
		found = append(found, l...)
	}
	n, err := d.storeTags(ctx, found)
	if n > 0 {
		jslog.Log(jslog.LevelBasic, "%s: device %d: auto-created %d tags of %d objects", d.c.Cfg.Name, d.inst, n, len(found))
		if e := d.c.Reload(ctx); e != nil {
			jslog.Log(jslog.LevelBasic, "%s: bindings load error: %v", d.c.Cfg.Name, e)
		}
	}
	d.tagsDone = true
	if err != nil { // the database: try again on the next integrity cycle
		jslog.Log(jslog.LevelBasic, "%s: device %d: tag creation error: %v", d.c.Cfg.Name, d.inst, err)
		d.revision = ^uint64(0)
		return ctx.Err()
	}
	d.revision = r.v.Unsigned
	return nil
}

// describe reads the names, units and state texts of objects.
func (d *device) describe(ctx context.Context, objects []bacnet.ObjectIdentifier) ([]foundObject, error) {
	specs := make([]service.ReadAccessSpecification, 0, len(objects))
	for _, o := range objects {
		s := service.ReadAccessSpecification{Object: o, Properties: []bacnet.PropertyReference{
			{Identifier: bacnet.PropertyObjectName}, {Identifier: bacnet.PropertyDescription}}}
		if typeInfos[o.Type].units {
			s.Properties = append(s.Properties, bacnet.PropertyReference{Identifier: bacnet.PropertyUnits})
		}
		if isBinary(o.Type) {
			s.Properties = append(s.Properties, bacnet.PropertyReference{Identifier: bacnet.PropertyActiveText},
				bacnet.PropertyReference{Identifier: bacnet.PropertyInactiveText})
		}
		specs = append(specs, s)
	}
	res, err := d.read(ctx, specs)
	if err != nil {
		return nil, err
	}
	out := make([]foundObject, 0, len(objects))
	for _, o := range objects {
		get := func(p bacnet.PropertyIdentifier) (bacnet.ApplicationValue, bool) {
			r, ok := res[readKey(o, bacnet.PropertyReference{Identifier: p})]
			return r.v, ok && r.err == nil
		}
		str := func(p bacnet.PropertyIdentifier) string {
			v, ok := get(p)
			if !ok || v.Kind != bacnet.ValueCharacterString {
				return ""
			}
			return printable(text(v.Character))
		}
		f := foundObject{addr: Address{Object: o, Property: bacnet.PropertyPresentValue, Index: -1},
			name: str(bacnet.PropertyObjectName), description: str(bacnet.PropertyDescription),
			active: str(bacnet.PropertyActiveText), inactive: str(bacnet.PropertyInactiveText)}
		if v, ok := get(bacnet.PropertyUnits); ok && v.Kind == bacnet.ValueEnumerated {
			f.unit = unitName(v.Enumerated)
		}
		if f.name == "" {
			f.name = f.addr.Key()
		}
		out = append(out, f)
	}
	return out, nil
}

// storeTags inserts the tags that do not exist and returns how many.
func (d *device) storeTags(ctx context.Context, found []foundObject) (created int, err error) {
	c := d.c
	c.tagMu.Lock()
	defer c.tagMu.Unlock()
	ectx, cancel := context.WithTimeout(ctx, 30*time.Second)
	existing, names, err := c.Tags.Existing(ectx, d.inst)
	cancel()
	if err != nil {
		return 0, err
	}
	for _, f := range found {
		if err := d.storeTag(ctx, f, existing, names, &created); err != nil {
			return created, err
		}
	}
	return created, nil
}

func (d *device) storeTag(ctx context.Context, f foundObject, existing map[string]ExistingTag, names map[string]bool, created *int) error {
	store := d.c.Tags
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	key := f.addr.Key()
	name := fmt.Sprintf("%s;%d;%s", d.c.Cfg.Name, d.inst, key)
	sup, hasSup := existing[tagKey(key, false)]
	if !hasSup {
		id, err := insertUnique(ctx, store, names, name, func(tag string, id float64) bson.M { return d.tagDoc(f, tag, id, false) })
		if err != nil {
			return err
		}
		sup.ID = id
		*created++
	}
	if !d.c.Cfg.AutoCreateCommandTags || !typeInfos[f.addr.Object.Type].command {
		return nil
	}
	cmd, hasCmd := existing[tagKey(key, true)]
	if !hasCmd {
		id, err := insertUnique(ctx, store, names, name+";cmd", func(tag string, id float64) bson.M {
			doc := d.tagDoc(f, tag, id, true)
			doc["supervisedOfCommand"] = sup.ID
			return doc
		})
		if err != nil {
			return err
		}
		cmd.ID = id
		*created++
	}
	if id := drv.ToNum(cmd.ID, true, 0); sup.CommandOfSupervised == 0 && id != 0 {
		return store.SetCommandOf(ctx, sup.ID, id)
	}
	return nil
}

// maxNameTries bounds the names insertUnique tries.
const maxNameTries = 50

// insertUnique inserts the document doc(tag, id) under the next key, with a
// "~N" suffix when the name is taken by a tag of any connection.
func insertUnique(ctx context.Context, store TagStore, names map[string]bool, name string, doc func(tag string, id float64) bson.M) (float64, error) {
	tag := name
	for n := 2; n < maxNameTries; n++ {
		for names[tag] {
			tag = fmt.Sprintf("%s~%d", name, n)
			n++
		}
		id := store.NextKey(ctx)
		err := store.Insert(ctx, doc(tag, id))
		names[tag] = true
		if !mongo.IsDuplicateKeyError(err) {
			return id, err
		}
		jslog.Log(jslog.LevelDetailed, "tag name %s is in use, trying another", tag)
	}
	return 0, fmt.Errorf("no free tag name for %s", name)
}

// tagDoc is the realtimeData document of an auto-created tag.
func (d *device) tagDoc(f foundObject, tag string, id float64, command bool) bson.M {
	cfg := d.c.Cfg
	info := typeInfos[f.addr.Object.Type]
	tagType := info.tag
	if tagType == "" {
		tagType = "analog"
	}
	description := cfg.Name + "~" + d.label() + "~" + f.name
	origin := "supervised"
	if command {
		origin = "command"
		description += "-Command"
	}
	off, on := "", ""
	if tagType == "digital" {
		off, on = "FALSE", "TRUE"
		if f.active != "" && f.inactive != "" {
			off, on = f.inactive, f.active
		}
	}
	doc := jstags.BaseDoc()
	maps.Copy(doc, bson.M{
		"_id":                            id,
		"tag":                            tag,
		"type":                           tagType,
		"origin":                         origin,
		"description":                    description,
		"ungroupedDescription":           f.name,
		"group1":                         cfg.Name,
		"group2":                         d.label(),
		"group3":                         typeName(f.addr.Object.Type),
		"notes":                          f.description,
		"unit":                           f.unit,
		"protocolSourceConnectionNumber": cfg.ConnNumber,
		"protocolSourceCommonAddress":    float64(d.inst),
		"protocolSourceObjectAddress":    f.addr.Key(),
		"protocolSourceASDU":             info.asdu,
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
		"invalid":                        !command,
		"invalidDetectTimeout":           max(60000.0, 2.5*cfg.GiInterval.Seconds()), // seconds; unchanged values are written every giInterval
		"protocolDestinations":           bson.A{},
		"timeTag":                        jsmongo.Now(),
	})
	if command {
		doc["invalidDetectTimeout"] = 0.0
	}
	return doc
}
