/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The tags published as OPC UA PubSub (OPC 10000-14). Each group1 is a writer
// group and each group2 in it a writer, with a data set whose fields are the
// tags. The feed keeps the data sets; a session publishes their metadata, all
// the fields, and then the ones that changed in each publishing interval.

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"strings"
	"time"

	"mqtt-go/internal/uadp"

	"github.com/gopcua/opcua/ua"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
)

// PubSubConfig is how the tags are published as OPC UA PubSub.
type PubSubConfig struct {
	Prefix    string // of the topics, nothing is published when empty
	UADP      bool   // else JSON
	Publisher string // PublisherId
	Interval  time.Duration
	KeyFrame  time.Duration // between messages with all the fields
	Group1    []string      // to publish, all when empty
}

// topic is a standard topic: prefix/encoding/type/publisher/levels.
func (p PubSubConfig) topic(kind string, levels ...string) string {
	enc := "json"
	if p.UADP {
		enc = "uadp"
	}
	return strings.Join(append([]string{p.Prefix, enc, kind, p.Publisher}, levels...), "/")
}

const (
	stateDisabled    = 0 // of PubSubState
	stateOperational = 2
	stateError       = 3

	// maxWriterID is the last DataSetWriterId given: the standard reserves those
	// above.
	maxWriterID = 0x7fff
	maxFields   = 0xffff

	// uncertainLast is Uncertain_LastUsableValue, the status of an invalid tag.
	uncertainLast = ua.StatusCode(0x40900000)
)

// outMessage is a message to publish.
type outMessage struct {
	topic   string
	payload []byte
	retain  bool
	values  int64
}

// outSet is the data set of a writer.
type outSet struct {
	group, writer string
	id            uint16
	points        map[string]point // by _id as text
	changed       map[string]bool
	rebuild       bool // the metadata must be made again
	order         []point
	index         map[string]int // in order, by _id as text
	version       uint32
	seq           uint32
	keyAt         time.Time // of the last key frame, zero for none in the session
}

// outSets are the data sets published. The lock of the feed guards them.
type outSets struct {
	cfg     PubSubConfig
	name    string // of the connection
	feed    *feed
	sets    map[[2]string]*outSet
	ids     map[uint16]bool
	gone    map[string]bool // topics of metadata to clear
	floor   uint32          // last version of the data sets forgotten
	seq     uint16          // of the announcements
	dropped bool            // told that there are too many data sets
}

// reset forgets the data sets, except to clear the metadata of those that do
// not come back (mu held).
func (o *outSets) reset() {
	if o.gone == nil {
		o.gone = map[string]bool{}
	}
	for _, s := range o.sets {
		o.floor = max(o.floor, s.version)
		o.gone[o.cfg.topic("metadata", s.group, s.writer)] = true
	}
	o.sets, o.ids = map[[2]string]*outSet{}, map[uint16]bool{}
}

// pubSubLevel is a name as a level of a standard topic. No two names give the
// same level: / + and # are written | ^ and @, as in the other topics, and what
// would be taken for something else as % and its code.
func pubSubLevel(s string) string {
	switch s {
	case "":
		return "-"
	case "-":
		return "%2D"
	}
	var b strings.Builder
	for i, r := range s {
		switch {
		case r == '/':
			b.WriteByte('|')
		case r == '+':
			b.WriteByte('^')
		case r == '#':
			b.WriteByte('@')
		case r == '|' || r == '^' || r == '@' || r == '%' || r < 0x20 || r == 0x7f || r == '$' && i == 0:
			fmt.Fprintf(&b, "%%%02X", r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// set takes the state of a point that is published (mu held).
func (o *outSets) set(key string, p point) {
	k := [2]string{p.group, p.writer}
	s := o.sets[k]
	if s == nil {
		if len(o.sets) >= maxWriterID {
			if !o.dropped {
				o.dropped = true
				jslog.Log(jslog.LevelNoLog, "%s: more than %d data sets, the others are not published", o.name, maxWriterID)
			}
			return
		}
		s = &outSet{group: p.group, writer: p.writer, version: o.floor, points: map[string]point{}, changed: map[string]bool{}, rebuild: true}
		o.sets[k] = s
	}
	old, was := s.points[key]
	s.points[key] = p
	if !was || old.tag != p.tag || old.desc != p.desc || old.kind != p.kind {
		s.rebuild = true
	}
	s.changed[key] = true
}

// remove takes a point out (mu held).
func (o *outSets) remove(key string, p point) {
	k := [2]string{p.group, p.writer}
	s := o.sets[k]
	if s == nil {
		return
	}
	delete(s.points, key)
	delete(s.changed, key)
	s.rebuild = true
	if len(s.points) == 0 {
		o.floor = max(o.floor, s.version)
		delete(o.sets, k)
		delete(o.ids, s.id)
		o.gone[o.cfg.topic("metadata", s.group, s.writer)] = true
	}
}

// restart is for a new session: the metadata and all the fields go again.
func (o *outSets) restart() {
	o.feed.mu.Lock()
	defer o.feed.mu.Unlock()
	for _, s := range o.sets {
		s.keyAt = time.Time{}
	}
}

// due lists the data sets with something to publish, and gives a writer to the
// new ones.
func (o *outSets) due(now time.Time) (keys [][2]string, gone []string) {
	o.feed.mu.Lock()
	defer o.feed.mu.Unlock()
	if !o.feed.loaded {
		return nil, nil
	}
	var fresh []*outSet
	for k, s := range o.sets {
		if s.rebuild || len(s.changed) > 0 || now.Sub(s.keyAt) >= o.cfg.KeyFrame {
			keys = append(keys, k)
		}
		delete(o.gone, o.cfg.topic("metadata", s.group, s.writer))
		if s.id == 0 {
			fresh = append(fresh, s)
		}
	}
	slices.SortFunc(keys, func(a, b [2]string) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) })
	// The number comes from the name, so that it is the same in the other node
	// and after a restart, except for the few that would have the same one.
	slices.SortFunc(fresh, func(a, b *outSet) int {
		return cmp.Or(cmp.Compare(a.group, b.group), cmp.Compare(a.writer, b.writer))
	})
	for _, s := range fresh {
		h := fnv.New32a()
		_, _ = h.Write([]byte(s.group + "/" + s.writer))
		id := uint16(h.Sum32()%maxWriterID) + 1
		for o.ids[id] {
			id = id%maxWriterID + 1
		}
		s.id = id
		o.ids[id] = true
	}
	for t := range o.gone {
		gone = append(gone, t)
	}
	o.gone = map[string]bool{}
	return keys, gone
}

// own tells whether a message is one of those this connection publishes. The
// metadata of a data set that is no longer there, which a broker keeps, is
// cleared.
func (o *outSets) own(topic string, payload []byte) bool {
	if o.cfg.Prefix == "" {
		return false
	}
	for _, kind := range []string{"data", "metadata", "status"} {
		rest, mine := strings.CutPrefix(topic, o.cfg.topic(kind))
		if !mine || rest != "" && rest[0] != '/' {
			continue
		}
		if kind == "metadata" && len(payload) > 0 {
			o.feed.mu.Lock()
			if len(o.gone) < 2*maxWriterID {
				o.gone[topic] = true // unless due finds its data set
			}
			o.feed.mu.Unlock()
		}
		return true
	}
	return false
}

// versionTime is a time as VersionTime: seconds since 2000.
func versionTime(t time.Time) uint32 { return uint32(t.Unix() - 946684800) }

// build makes what there is to publish of a data set.
func (o *outSets) build(k [2]string, now time.Time) (out []outMessage, err error) {
	o.feed.mu.Lock()
	defer o.feed.mu.Unlock()
	s := o.sets[k]
	// Without a writer it replaced, after due, the one that was to be published:
	// the next due gives it one.
	if s == nil || s.id == 0 {
		return nil, nil
	}
	if s.rebuild {
		s.rebuild, s.keyAt = false, time.Time{}
		s.version = max(versionTime(now), s.version+1)
		s.order, s.index = s.order[:0:0], map[string]int{}
		keys := make([]string, 0, len(s.points))
		for key := range s.points {
			keys = append(keys, key)
		}
		slices.SortFunc(keys, func(a, b string) int { return cmp.Compare(s.points[a].id, s.points[b].id) })
		if len(keys) > maxFields {
			jslog.Log(jslog.LevelNoLog, "%s: the data set %s/%s has more than %d tags, the others are not published", o.name, s.group, s.writer, maxFields)
			keys = keys[:maxFields]
		}
		for i, key := range keys {
			s.order = append(s.order, s.points[key])
			s.index[key] = i
		}
	}
	if s.keyAt.IsZero() {
		p, err := o.metaData(s, now)
		if err != nil {
			return nil, err
		}
		out = append(out, outMessage{topic: o.cfg.topic("metadata", s.group, s.writer), payload: p, retain: true})
	}
	var changed []int
	for key := range s.changed {
		if i, ok := s.index[key]; ok {
			s.order[i] = s.points[key]
			changed = append(changed, i)
		}
	}
	s.changed = map[string]bool{}
	frame := uadp.DeltaFrame
	// the index of each field makes a delta frame with most of them the longer
	if now.Sub(s.keyAt) >= o.cfg.KeyFrame || 4*len(changed) > 3*len(s.order) {
		frame, changed, s.keyAt = uadp.KeyFrame, make([]int, len(s.order)), now
		for i := range changed {
			changed[i] = i
		}
	}
	if len(changed) == 0 {
		return out, nil
	}
	slices.Sort(changed)
	p, err := o.data(s, frame, changed, now)
	s.seq++
	return append(out, outMessage{topic: o.cfg.topic("data", s.group, s.writer), payload: p, values: int64(len(changed))}), err
}

func (o *outSets) data(s *outSet, frame uadp.Frame, list []int, now time.Time) ([]byte, error) {
	if o.cfg.UADP {
		fields := make([]uadp.Field, len(list))
		for i, n := range list {
			p := s.order[n]
			v, err := ua.NewVariant(p.value())
			if err != nil {
				return nil, err
			}
			d := &ua.DataValue{Value: v}
			if p.bad {
				d.Status = uncertainLast
			}
			if p.at != 0 {
				d.SourceTimestamp = time.UnixMilli(p.at)
			}
			d.UpdateMask()
			fields[i] = uadp.Field{Index: n, Value: d}
		}
		return uadp.EncodeDataSet(o.cfg.Publisher, s.id, uint16(s.seq), frame, now, s.version, s.version, fields)
	}
	payload := newObject()
	for _, n := range list {
		p := s.order[n]
		v := p.value()
		if f, ok := v.(float64); ok {
			switch {
			case math.IsNaN(f):
				v = "NaN"
			case math.IsInf(f, 1):
				v = "Infinity"
			case math.IsInf(f, -1):
				v = "-Infinity"
			}
		}
		d := object("Value", v)
		if p.bad {
			d.SetValueForKey("Status", object("Code", float64(uncertainLast), "Symbol", "UncertainLastUsableValue"))
		}
		if p.at != 0 {
			d.SetValueForKey("SourceTimestamp", uaTime(time.UnixMilli(p.at)))
		}
		payload.SetValueForKey(p.tag, d)
	}
	kind := "ua-keyframe"
	if frame == uadp.DeltaFrame {
		kind = "ua-deltaframe"
	}
	m := o.header("ua-data")
	m.SetValueForKey("WriterGroupName", s.group)
	m.SetValueForKey("Messages", []any{object(
		"DataSetWriterId", float64(s.id), "DataSetWriterName", s.writer, "SequenceNumber", float64(s.seq),
		"MetaDataVersion", object("MajorVersion", float64(s.version), "MinorVersion", float64(s.version)),
		"Timestamp", uaTime(now), "MessageType", kind, "Payload", payload)})
	return []byte(stringify(m)), nil
}

// object makes an Object of keys and values.
func object(kv ...any) *Object {
	o := newObject()
	for i := 0; i < len(kv); i += 2 {
		o.SetValueForKey(kv[i].(string), kv[i+1])
	}
	return o
}

func guidText(b []byte) string {
	h := hex.EncodeToString(b[:16])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// header starts a JSON NetworkMessage.
func (o *outSets) header(kind string) *Object {
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	id[6], id[8] = id[6]&0x0f|0x40, id[8]&0x3f|0x80
	return object("MessageId", guidText(id), "MessageType", kind, "PublisherId", o.cfg.Publisher)
}

// uaKinds are the built-in types of the kinds of points.
var uaKinds = map[string]ua.TypeID{"boolean": ua.TypeIDBoolean, "double": ua.TypeIDDouble, "string": ua.TypeIDString}

func (o *outSets) metaData(s *outSet, now time.Time) ([]byte, error) {
	name := s.group + "/" + s.writer
	fieldID := func(p point) string { // the same as long as the tag has its name
		h := sha1.Sum([]byte("json-scada/" + o.cfg.Publisher + "/" + p.tag))
		h[6], h[8] = h[6]&0x0f|0x50, h[8]&0x3f|0x80
		return guidText(h[:])
	}
	if o.cfg.UADP {
		m := &ua.DataSetMetaDataType{Name: name, Description: ua.NewLocalizedText(""), DataSetClassID: ua.NewGUID(guidText(make([]byte, 16))),
			ConfigurationVersion: &ua.ConfigurationVersionDataType{MajorVersion: s.version, MinorVersion: s.version}}
		for _, p := range s.order {
			t := uaKinds[p.kind]
			m.Fields = append(m.Fields, &ua.FieldMetaData{Name: p.tag, Description: ua.NewLocalizedText(p.desc), BuiltInType: uint8(t),
				DataType: ua.NewNumericNodeID(0, uint32(t)), ValueRank: -1, DataSetFieldID: ua.NewGUID(fieldID(p))})
		}
		o.seq++
		return uadp.EncodeMetaData(o.cfg.Publisher, o.seq-1, s.id, m)
	}
	fields := make([]any, len(s.order))
	for i, p := range s.order {
		t := float64(uaKinds[p.kind])
		fields[i] = object("Name", p.tag, "Description", object("Text", p.desc), "BuiltInType", t,
			"DataType", fmt.Sprintf("i=%v", t), "ValueRank", -1.0, "DataSetFieldId", fieldID(p))
	}
	m := o.header("ua-metadata")
	for _, kv := range [][2]any{{"DataSetWriterId", float64(s.id)}, {"WriterGroupName", s.group}, {"DataSetWriterName", s.writer}, {"Timestamp", uaTime(now)},
		{"MetaData", object("Name", name, "Fields", fields,
			"ConfigurationVersion", object("MajorVersion", float64(s.version), "MinorVersion", float64(s.version)))}} {
		m.SetValueForKey(kv[0].(string), kv[1])
	}
	return []byte(stringify(m)), nil
}

// status is the message with the state of the publisher.
func (o *outSets) status(state uint32) []byte {
	if o.cfg.UADP {
		o.feed.mu.Lock()
		defer o.feed.mu.Unlock()
		o.seq++
		b, _ := uadp.EncodeStatus(o.cfg.Publisher, o.seq-1, state)
		return b
	}
	m := o.header("ua-status")
	m.SetValueForKey("IsCyclic", false)
	m.SetValueForKey("Status", float64(state))
	return []byte(stringify(m))
}

// publishSets publishes the data sets until the session ends.
func (c *Connection) publishSets(ctx context.Context, s *session) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.feed.isReady():
	}
	o := &c.feed.sets
	status := o.cfg.topic("status")
	defer func() {
		// the broker sends the Error of the will only for a session it loses
		if !s.over() {
			sctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = s.publish(sctx, status, 1, true, o.status(stateDisabled))
			cancel()
		}
	}()
	if err := s.publish(ctx, status, 1, true, o.status(stateOperational)); err != nil {
		return err
	}
	o.restart()
	t := time.NewTicker(o.cfg.Interval)
	defer t.Stop()
	for {
		now := time.Now()
		keys, gone := o.due(now)
		for _, topic := range gone {
			if err := s.publish(ctx, topic, 1, true, nil); err != nil {
				return err
			}
		}
		for _, k := range keys {
			list, err := o.build(k, now)
			if err != nil {
				c.messageError("pubsubout|"+k[0]+"/"+k[1], fmt.Errorf("data set %s/%s not published: %w", k[0], k[1], err))
				continue
			}
			for _, m := range list {
				qos := byte(0)
				if m.retain {
					qos = 1
				}
				if err := s.publish(ctx, m.topic, qos, m.retain, m.payload); err != nil {
					return err
				}
				c.stat(func(s *Stats) { s.Published += m.values })
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.ended:
			return errEnded
		case <-t.C:
		}
	}
}

// validate reports a configuration that cannot be used.
func (p PubSubConfig) validate() error {
	var errs []error
	if p.Prefix == "" {
		return nil
	}
	if strings.ContainsAny(p.Prefix, "+#") || strings.HasPrefix(p.Prefix, "$") {
		errs = append(errs, fmt.Errorf("pubSubTopicPrefix %q must not contain + or #, nor start with $", p.Prefix))
	}
	if p.Publisher == "" {
		errs = append(errs, errors.New("pubSubTopicPrefix needs a pubSubPublisherId, unique in the broker"))
	} else if strings.ContainsAny(p.Publisher, "/+#") || strings.HasPrefix(p.Publisher, "$") ||
		strings.ContainsFunc(p.Publisher, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		errs = append(errs, fmt.Errorf("pubSubPublisherId %q must not contain /, + or #, nor start with $", p.Publisher))
	}
	return errors.Join(errs...)
}
