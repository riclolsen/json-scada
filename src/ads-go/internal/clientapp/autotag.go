/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Automatic tags from the symbol table of a runtime: a supervised tag for each
// elementary variable and member that the filters name and, on request, a
// command tag for those that can be written. Tags that exist are left alone,
// and no tag is ever removed.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"ads-go/internal/drv"

	"github.com/otfabric/go-ads/adscodec"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jstags"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const (
	// maxAutoTags is the most tags of a connection that creation goes up to.
	maxAutoTags = 20000
	// maxArray is the largest array expanded without a filter that names it.
	maxArray = 100
	// maxDepth of members in members.
	maxDepth = 32
	// maxNameTries bounds the names tried for a tag.
	maxNameTries = 50
)

// TagStore is what auto creation needs from realtimeData.
type TagStore interface {
	// Existing returns the tags of the connection.
	Existing(ctx context.Context) ([]bson.M, error)
	NextKey(ctx context.Context) float64
	Insert(ctx context.Context, doc bson.M) error
	// SetCommandOf links a supervised tag to its command tag.
	SetCommandOf(ctx context.Context, id any, cmdID float64) error
}

// MongoTags is the realtimeData collection; keys come from the connection's
// _id range.
type MongoTags struct {
	Coll       *mongo.Collection
	ConnNumber float64
	Keys       *jstags.KeyAllocator
}

// Existing implements TagStore.
func (m MongoTags) Existing(ctx context.Context) ([]bson.M, error) {
	return jsmongo.FindAll(ctx, m.Coll, bson.M{"protocolSourceConnectionNumber": m.ConnNumber})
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

// variable is an elementary variable of the PLC.
type variable struct {
	name, typ, comment, unit string
	// base is the elementary type under typ, an alias or an enumeration.
	base     string
	readOnly bool
}

// topicFilter selects symbols by their path, on whole segments and without
// case: "*" stands for one segment.
type topicFilter [][]string

func newTopicFilter(topics []string) (f topicFilter) {
	for _, t := range topics {
		if t = strings.Trim(strings.TrimSpace(t), "."); t != "" {
			f = append(f, strings.Split(strings.ToUpper(t), "."))
		}
	}
	return f
}

// segments are those of a symbol name: a variable, a member or an element.
func segments(name string) []string {
	return strings.Split(strings.ToUpper(strings.TrimPrefix(name, ".")), ".")
}

func segmentIs(pattern, s string) bool {
	if pattern == "*" || pattern == s {
		return true
	}
	// "aTemp" also names the elements "aTemp[3]"
	base, _, indexed := strings.Cut(s, "[")
	return indexed && pattern == base
}

// match reports the filter entry that the path and the name have in common:
// takes, when the name is under it; names, when the entry says the name itself
// or a part of it; under, when parts of the name can still be taken.
func (f topicFilter) match(name string) (takes, names, under bool) {
	if len(f) == 0 {
		return true, false, true
	}
	path := segments(name)
	for _, p := range f {
		n := min(len(p), len(path))
		ok, element := true, false
		for i := range n {
			if segmentIs(p[i], path[i]) {
				continue
			}
			// "aTemp[3]" is under the array "aTemp"
			if base, _, indexed := strings.Cut(p[i], "["); indexed && i == len(path)-1 && base == path[i] {
				element = true
				continue
			}
			ok = false
		}
		if !ok {
			continue
		}
		under = true
		takes = takes || !element && len(p) <= len(path)
		names = names || element || len(p) >= len(path)
	}
	return takes, names, under
}

// expand gives the elementary variables of a symbol, until add says to stop.
func expand(t *adscodec.Types, s adscodec.Symbol, f topicFilter, depth int, add func(variable) bool) bool {
	takes, names, under := f.match(s.Name)
	upper := strings.ToUpper(s.Type)
	if !under || depth > maxDepth ||
		s.Flags&(adscodec.SymbolFlagReference|adscodec.SymbolFlagInterfacePointer) != 0 ||
		strings.HasPrefix(upper, "POINTER TO") || strings.HasPrefix(upper, "REFERENCE TO") {
		return true
	}
	typ := leafType(t, s)
	if typ != "" {
		if !takes {
			return true
		}
		v := variable{name: s.Name, typ: s.Type, base: typ, comment: s.Comment, readOnly: s.Flags&adscodec.SymbolFlagReadOnly != 0}
		if v.typ == "" {
			v.typ = typ
		}
		for _, a := range s.Attributes {
			if strings.EqualFold(a.Name, "unit") {
				v.unit = a.Value
			}
		}
		return add(v)
	}
	if !names && elements(t, s) > maxArray {
		return true
	}
	// one at a time: a large array is left as soon as add has enough
	for child := range t.Children(s) {
		if !expand(t, child, f, depth+1, add) {
			return false
		}
	}
	return true
}

// elements is the length of an array, under whatever name its type has, and
// 0 for what is none.
func elements(t *adscodec.Types, s adscodec.Symbol) int {
	typ, ok := t.Composed(adscodec.DataType{Type: s.Type})
	if !ok || len(typ.Dimensions) == 0 {
		return 0
	}
	n := 1
	for _, d := range typ.Dimensions {
		n = min(n*min(int(d.Length), maxAutoTags), maxAutoTags)
	}
	return n
}

// leafType is the elementary type of a variable, "" for one that has parts or
// a type the driver does not read.
func leafType(t *adscodec.Types, s adscodec.Symbol) string {
	if elementary(s.Type) {
		return typeName(s.Type)
	}
	if strings.HasPrefix(strings.ToUpper(s.Type), "ARRAY") {
		return ""
	}
	// an alias, a subrange or an enumeration
	if under, err := t.TypeText(adscodec.DataType{Type: s.Type, DataType: s.DataType, Size: s.Size}); err == nil && elementary(under) {
		return typeName(under)
	}
	for range t.Children(s) {
		return ""
	}
	return adsTypes[s.DataType]
}

// skipped are the parts of the symbol table that are of the PLC itself.
func skipped(name string) bool {
	first := segments(name)[0]
	return first == "TWINCAT_SYSTEMINFOVARLIST" || first == "CONSTANTS"
}

// autoTags creates the missing tags, once for each program of the runtime.
// The symbol table is read by the poller; the tags are inserted beside it.
func (r *runtime) autoTags(ctx context.Context) error {
	c := r.c
	if r.tagsRetry.Swap(false) {
		r.tagsDone = false
	}
	// taken before the check: a demotion from here on stops the pass
	term := c.owner.Term()
	if !c.Cfg.AutoCreateTags || c.Tags == nil || r.tagsDone || !r.running() || !c.pub.enabled() {
		return nil // on a redundant pair only the active node creates tags
	}
	symbols, err := r.d.Symbols(ctx)
	var types *adscodec.Types
	if err == nil {
		t, terr := r.d.Types(ctx)
		if err = terr; err == nil {
			types = t.Table()
		}
	}
	if err != nil {
		if returnCode(err) == 0 && ctx.Err() == nil && isTimeout(err) {
			return fmt.Errorf("reading the symbol table: %w", err)
		}
		r.tagsDone = true
		c.countError(err, "no tags created, the symbol table cannot be read: "+err.Error())
		jslog.Log(jslog.LevelBasic, "%s: AMS port %d: no tags created: %v", c.Cfg.Name, r.port, err)
		return nil
	}
	r.tagsDone = true
	filter := newTopicFilter(c.Cfg.Topics)
	var found []variable
	for _, s := range symbols {
		if skipped(s.Name) {
			continue
		}
		if !expand(types, s, filter, 0, func(v variable) bool {
			found = append(found, v)
			return len(found) <= maxAutoTags
		}) {
			break
		}
	}
	r.background.Go(func() {
		n, err := c.storeTags(ctx, term, r.port, found)
		if n > 0 {
			jslog.Log(jslog.LevelBasic, "%s: AMS port %d: created %d tags of %d variables", c.Cfg.Name, r.port, n, len(found))
			if e := c.Reload(ctx); e != nil {
				jslog.Log(jslog.LevelBasic, "%s: bindings load error: %v", c.Cfg.Name, e)
			}
		}
		if err != nil && ctx.Err() == nil { // the database, or no longer active: try again
			jslog.Log(jslog.LevelBasic, "%s: tag creation error: %v", c.Cfg.Name, err)
			r.tagsRetry.Store(true)
		}
	})
	return nil
}

type existingTag struct {
	id        any
	commandOf float64
}

func tagKey(port uint16, name string, command bool) string {
	return fmt.Sprintf("%d|%s|%v", port, strings.ToUpper(name), command)
}

// errDemoted ends a pass of a node that stopped being the active one.
var errDemoted = errors.New("this node is no longer the active one")

// storeTags inserts the tags that do not exist and returns how many. Only the
// node active in term writes.
func (c *Connection) storeTags(ctx, term context.Context, port uint16, found []variable) (created int, err error) {
	c.tagMu.Lock()
	defer c.tagMu.Unlock()
	ctx, abandon := context.WithCancel(ctx)
	defer abandon()
	defer context.AfterFunc(term, abandon)()
	owns := func() error {
		if term.Err() != nil || c.Active != nil && !c.Active() {
			return errDemoted
		}
		return ctx.Err()
	}
	ectx, cancel := context.WithTimeout(ctx, 30*time.Second)
	docs, err := c.Tags.Existing(ectx)
	cancel()
	if err != nil {
		return 0, err
	}
	existing, names := map[string]existingTag{}, map[string]bool{}
	for _, d := range docs {
		names[jsmongo.GetString(d, "tag", "")] = true
		p, err := parseAmsPort(fieldStr(d, "protocolSourceCommonAddress"), c.Cfg.AmsPort)
		if err != nil {
			continue
		}
		key := tagKey(p, fieldStr(d, "protocolSourceObjectAddress"), jsmongo.GetString(d, "origin", "") == "command")
		existing[key] = existingTag{d["_id"], jsmongo.GetDouble(d, "commandOfSupervised", 0)}
	}
	total := len(docs)
	full := func() bool { return total >= maxAutoTags }
	insert := func(v variable, name string, command bool, link any) (float64, error) {
		tag := name
		ictx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		for n := 2; n < maxNameTries; n++ {
			for names[tag] {
				tag = name + "~" + strconv.Itoa(n)
				n++
			}
			id := c.Tags.NextKey(ictx)
			doc := c.tagDoc(port, v, tag, id, command)
			if command {
				doc["supervisedOfCommand"] = link
			}
			if err := owns(); err != nil {
				return 0, err
			}
			err := c.Tags.Insert(ictx, doc)
			names[tag] = true
			if err == nil {
				created++
				total++
				return id, nil
			}
			if !mongo.IsDuplicateKeyError(err) {
				return 0, err
			}
		}
		return 0, fmt.Errorf("no free tag name for %s", name)
	}
	for i, v := range found {
		if err := owns(); err != nil {
			return created, err
		}
		name := c.Cfg.Name + "." + strings.TrimPrefix(v.name, ".")
		sup, hasSup := existing[tagKey(port, v.name, false)]
		cmd, hasCmd := existing[tagKey(port, v.name, true)]
		wantCmd := c.Cfg.AutoCreateCommandTags && !v.readOnly && !hasCmd
		if (!hasSup || wantCmd) && full() {
			c.tooManyTags(found[i:])
			break
		}
		if !hasSup {
			id, err := insert(v, name, false, nil)
			if err != nil {
				return created, err
			}
			sup.id = id
		}
		if !c.Cfg.AutoCreateCommandTags || v.readOnly {
			continue
		}
		if !hasCmd {
			if full() {
				c.tooManyTags(found[i:])
				break
			}
			id, err := insert(v, name+";cmd", true, sup.id)
			if err != nil {
				return created, err
			}
			cmd.id = id
		}
		if id := drv.ToNum(cmd.id, true, 0); sup.commandOf == 0 && id != 0 {
			if err := owns(); err != nil {
				return created, err
			}
			if err := c.Tags.SetCommandOf(ctx, sup.id, id); err != nil {
				return created, err
			}
		}
	}
	return created, nil
}

// tooManyTags says where the variables left without a tag are, to choose
// filters.
func (c *Connection) tooManyTags(left []variable) {
	count := map[string]int{}
	for _, v := range left {
		count[segments(v.name)[0]]++
	}
	var list []string
	for _, k := range slices.Sorted(maps.Keys(count)) {
		list = append(list, fmt.Sprintf("%s: %d", k, count[k]))
	}
	text := fmt.Sprintf("no more automatic tags, the connection has %d: select variables with topics", maxAutoTags)
	c.stat(func(s *Stats) { s.LastError = text })
	jslog.Log(jslog.LevelNoLog, "%s: %s (without a tag: %s)", c.Cfg.Name, text, strings.Join(list, ", "))
}

// tagDoc is the realtimeData document of an automatic tag.
func (c *Connection) tagDoc(port uint16, v variable, tag string, id float64, command bool) bson.M {
	cfg := &c.Cfg
	tagType := "analog"
	switch t := cmp.Or(v.base, typeName(v.typ)); {
	case t == "BOOL" || t == "BIT":
		tagType = "digital"
	case strings.HasPrefix(t, "STRING") || strings.HasPrefix(t, "WSTRING"):
		tagType = "string"
	}
	path := strings.Split(strings.TrimPrefix(v.name, "."), ".")
	description := v.comment
	if description == "" {
		description = v.name
	}
	origin := "supervised"
	if command {
		origin = "command"
		description += " - Command"
	}
	off, on := "", ""
	if tagType == "digital" {
		off, on = "FALSE", "TRUE"
	}
	doc := jstags.BaseDoc()
	maps.Copy(doc, bson.M{
		"_id":                            id,
		"tag":                            tag,
		"type":                           tagType,
		"origin":                         origin,
		"description":                    description,
		"ungroupedDescription":           description,
		"group1":                         cfg.Name,
		"group2":                         path[0],
		"group3":                         strings.Join(path[:len(path)-1], "."),
		"unit":                           v.unit,
		"protocolSourceConnectionNumber": cfg.ConnNumber,
		"protocolSourceCommonAddress":    float64(port),
		"protocolSourceObjectAddress":    v.name,
		"protocolSourceASDU":             v.typ,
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
		// seconds; unchanged values are written every giInterval
		"invalidDetectTimeout": max(60, 2.5*cfg.GiInterval.Seconds()),
		"protocolDestinations": bson.A{},
		"timeTag":              jsmongo.Now(),
	})
	if command {
		doc["invalidDetectTimeout"] = 0.0
	}
	return doc
}
