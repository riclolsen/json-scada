/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Messages of topicsPubSub: OPC UA PubSub (OPC 10000-14) in JSON or UADP, with
// the metadata that names the fields and tells their types.

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"mqtt-go/internal/uadp"

	"github.com/gopcua/opcua/ua"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
)

// Limits of the metadata kept, which anyone allowed to publish may send.
const (
	metaMax      = 10000
	metaMaxBytes = 64 << 20
)

// metaData describes the data set of a writer.
type metaData struct {
	topic  string // where it came from: an empty message there clears it
	major  uint32
	fields []uadp.FieldType
	byName map[string]int
	size   int
}

// pubSubIn is what is kept between messages. It belongs to the goroutine of
// receive.
type pubSubIn struct {
	meta   map[string]*metaData // by publisher and writer
	bytes  int
	chunks uadp.Chunks
}

func newPubSubIn() *pubSubIn { return &pubSubIn{meta: map[string]*metaData{}} }

func writerKey(publisher, writer string) string { return publisher + "\x00" + writer }

func (p *pubSubIn) learn(publisher, writer string, m *metaData) error {
	key := writerKey(publisher, writer)
	old := p.meta[key]
	if old != nil {
		p.bytes -= old.size
		delete(p.meta, key)
	}
	if len(p.meta) >= metaMax || p.bytes+m.size > metaMaxBytes {
		return errors.New("too much OPC UA PubSub metadata, some is ignored")
	}
	m.byName = make(map[string]int, len(m.fields))
	for i, f := range m.fields {
		m.byName[f.Name] = i
	}
	p.meta[key] = m
	p.bytes += m.size
	return nil
}

// forget drops the metadata that came from a topic.
func (p *pubSubIn) forget(topic string) {
	for key, m := range p.meta {
		if m.topic == topic {
			p.bytes -= m.size
			delete(p.meta, key)
		}
	}
}

// handlePubSub takes the values of a message of topicsPubSub.
func (c *Connection) handlePubSub(topic string, payload []byte, now time.Time) {
	if len(payload) == 0 {
		c.pubsub.forget(topic) // a retained message that was cleared
		return
	}
	var err error
	if uadp.Is(payload) {
		err = c.handleUADP(topic, payload, now)
	} else {
		err = c.handleUAJSON(topic, parsePayload(payload), len(payload), now)
	}
	if err != nil {
		c.messageError("pubsub|"+topic, fmt.Errorf("OPC UA PubSub message of %s: %w", topic, err))
	}
}

// noMetaData counts a data set that cannot be read before its metadata comes.
func (c *Connection) noMetaData(topic, publisher, writer string) {
	c.stat(func(s *Stats) { s.NoMetaData++ })
	if ok, _ := c.errs.Allow("meta|"+topic+writer, time.Now()); ok {
		jslog.Log(jslog.LevelBasic, "%s: values of %s ignored: no metadata of its version received from the publisher %s for the writer %s",
			c.Cfg.Name, topic, publisher, writer)
	}
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

// --- UADP -------------------------------------------------------------------

func (c *Connection) handleUADP(topic string, payload []byte, now time.Time) error {
	m, err := uadp.Decode(payload)
	if err != nil {
		return err
	}
	if m.Chunk != nil {
		if done, err := c.pubsub.chunks.Add(topic, m); !done || err != nil {
			return err
		}
	}
	publisher := orUnknown(m.Publisher)
	if m.Meta != nil {
		d := &m.Meta.Data
		n := &metaData{topic: topic, fields: uadp.Types(d), size: len(payload)}
		if d.ConfigurationVersion != nil {
			n.major = d.ConfigurationVersion.MajorVersion
		}
		return c.pubsub.learn(publisher, strconv.Itoa(int(m.Meta.Writer)), n)
	}
	var errs []error
	for i := range m.Sets {
		errs = append(errs, c.uadpSet(topic, publisher, m, &m.Sets[i], now))
	}
	return errors.Join(errs...)
}

func (c *Connection) uadpSet(topic, publisher string, m *uadp.Message, s *uadp.DataSet, now time.Time) error {
	if s.Empty() {
		return nil
	}
	writer := "unknown"
	if s.Writer != 0 {
		writer = strconv.Itoa(int(s.Writer))
	}
	meta := c.pubsub.meta[writerKey(publisher, writer)]
	if meta != nil && s.HasMajor && s.Major != meta.major {
		meta = nil // it describes another version of the data set
	}
	if meta == nil && (!c.Cfg.FieldPositions || s.Encoding == uadp.RawData) {
		c.noMetaData(topic, publisher, writer)
		return nil
	}
	var types []uadp.FieldType
	if meta != nil {
		types = meta.fields
	}
	fields, err := s.Fields(types)
	if err != nil {
		return err
	}
	at, atOK := now, false
	for _, t := range []time.Time{s.Timestamp, m.Timestamp} {
		if !t.IsZero() {
			at, atOK = t, true
			break
		}
	}
	base := topic + "/" + publisher + "/" + writer + "/"
	for _, f := range fields {
		name, kind := strconv.Itoa(f.Index+1), uadp.FieldType{Rank: -1}
		if f.Index < len(types) {
			kind = types[f.Index]
		} else if meta != nil {
			return fmt.Errorf("field %d is not in the metadata, which has %d", f.Index+1, len(types))
		}
		if !c.Cfg.FieldPositions && kind.Name != "" {
			name = kind.Name
		}
		v := uaDataValue(f.Value, kind)
		v.Invalid = v.Invalid || uadp.Severity(s.Status) > 0
		if v.Time.IsZero() {
			v.Time, v.TimeOK = at, atOK
		}
		c.put(base+name, v)
	}
	return nil
}

// uaDataValue is a binary value as that of a tag.
func uaDataValue(d *ua.DataValue, kind uadp.FieldType) Value {
	v := Value{Asdu: uaAsdu, Invalid: uadp.Severity(d.Status) > 0}
	for _, t := range []time.Time{d.SourceTimestamp, d.ServerTimestamp} {
		if !t.IsZero() {
			v.Time, v.TimeOK = t, true
			break
		}
	}
	var x any
	if d.Value != nil {
		x = d.Value.Value()
		if s, ok := x.(ua.StatusCode); ok && ua.TypeID(kind.BuiltIn) != ua.TypeIDStatusCode && uadp.Severity(s) == 2 {
			x = nil // a bad status in place of the value
		}
	}
	v.setUA(uaJSON(x), kind.BuiltIn, kind.Rank)
	switch n := x.(type) { // all the digits
	case int64:
		v.Str = strconv.FormatInt(n, 10)
		v.JSON = v.Str
	case uint64:
		v.Str = strconv.FormatUint(n, 10)
		v.JSON = v.Str
	}
	return v
}

// setUA is setJSON for a value whose built-in type may be known. Without a value
// the type of the tag is that of the field; when it is not known either no tag
// is created.
func (v *Value) setUA(j any, builtIn byte, rank int32) {
	if f, ok := j.(float64); ok && (math.IsNaN(f) || math.IsInf(f, 0)) {
		j = nil
	}
	v.setJSON(j)
	if j != nil {
		return
	}
	v.Invalid = true
	switch t := ua.TypeID(builtIn); {
	case t == 0:
		v.Type = ""
	case rank != -1:
		v.Type = "json"
	case t == ua.TypeIDBoolean:
		v.Type = "digital"
	case t <= ua.TypeIDDouble, t == ua.TypeIDStatusCode:
		v.Type = "analog"
	case t <= ua.TypeIDExpandedNodeID, t == ua.TypeIDQualifiedName, t == ua.TypeIDLocalizedText:
		v.Type = "string"
	}
}

func uaTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

// uaJSON is a value of a Variant as JSON.
func uaJSON(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case bool, string, float64:
		return x
	case int8:
		return float64(x)
	case uint8:
		return float64(x)
	case int16:
		return float64(x)
	case uint16:
		return float64(x)
	case int32:
		return float64(x)
	case uint32:
		return float64(x)
	case int64:
		return float64(x)
	case uint64:
		return float64(x)
	case float32:
		// the shortest decimal of it, not that of its nearest double
		f, _ := strconv.ParseFloat(strconv.FormatFloat(float64(x), 'g', -1, 32), 64)
		return f
	case ua.StatusCode:
		return float64(uint32(x))
	case time.Time:
		return uaTime(x)
	case []byte:
		return base64.StdEncoding.EncodeToString(x)
	case ua.XMLElement:
		return string(x)
	case *ua.Variant:
		if x == nil {
			return nil
		}
		return uaJSON(x.Value())
	case *ua.DataValue:
		if x == nil || x.Value == nil {
			return nil
		}
		return uaJSON(x.Value.Value())
	case *ua.LocalizedText:
		return x.Text
	case *ua.QualifiedName:
		return x.Name
	case *ua.ExtensionObject:
		if x.Value == nil {
			o := newObject()
			o.SetValueForKey("TypeId", fmt.Sprint(x.TypeID))
			o.SetValueForKey("Body", base64.StdEncoding.EncodeToString(x.Body()))
			return o
		}
		return viaJSON(x.Value)
	case ua.ByteArray:
		return uaList(x)
	case fmt.Stringer: // NodeId, Guid
		return x.String()
	case []bool:
		return uaList(x)
	case []int8:
		return uaList(x)
	case []int16:
		return uaList(x)
	case []uint16:
		return uaList(x)
	case []int32:
		return uaList(x)
	case []uint32:
		return uaList(x)
	case []int64:
		return uaList(x)
	case []uint64:
		return uaList(x)
	case []float32:
		return uaList(x)
	case []float64:
		return uaList(x)
	case []string:
		return uaList(x)
	case []time.Time:
		return uaList(x)
	case [][]byte:
		return uaList(x)
	case []*ua.Variant:
		return uaList(x)
	case []*ua.LocalizedText:
		return uaList(x)
	case []ua.StatusCode:
		return uaList(x)
	case []*ua.ExtensionObject:
		return uaList(x)
	}
	return viaJSON(v)
}

func uaList[T any](l []T) any {
	out := make([]any, len(l))
	for i, e := range l {
		out[i] = uaJSON(e)
	}
	return out
}

// viaJSON is any other value, as the encoder of Go writes it.
func viaJSON(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	j, _ := parseJSON(b)
	return j
}

// --- JSON -------------------------------------------------------------------

func (c *Connection) handleUAJSON(topic string, payload any, size int, now time.Time) error {
	network, _ := payload.(*Object)
	list, _ := payload.([]any)
	switch {
	case network == nil && list == nil:
		return errors.New("neither UADP nor JSON")
	case network == nil: // no NetworkMessage header
		network = newObject()
	case network.vals["MessageType"] == "ua-metadata":
		return c.learnJSON(topic, network, size)
	case network.vals["MessageType"] == "ua-data" || network.vals["Messages"] != nil:
		if one, _ := network.vals["Messages"].(*Object); one != nil {
			list = []any{one}
		} else {
			list, _ = network.vals["Messages"].([]any)
		}
	default:
		if t, _ := network.vals["MessageType"].(string); strings.HasPrefix(t, "ua-") && network.vals["Payload"] == nil {
			return nil // status, connection and so on, or a keep-alive
		}
		list = []any{network} // one data set message, without the header
		network = newObject()
	}
	for _, m := range list {
		if set, _ := m.(*Object); set != nil {
			c.jsonSet(topic, network, set, now)
		}
	}
	return nil
}

func firstName(names ...any) string {
	for _, v := range names {
		if s := uaName(v); s != "unknown" {
			return s
		}
	}
	return "unknown"
}

func (c *Connection) jsonSet(topic string, network, set *Object, now time.Time) {
	fields, _ := set.vals["Payload"].(*Object)
	if fields == nil {
		for _, k := range []string{"MessageType", "SequenceNumber", "DataSetWriterId", "DataSetWriterName"} {
			if _, header := set.vals[k]; header {
				return // a keep-alive
			}
		}
		fields, set = set, newObject() // only the fields
	}
	at, atOK := jsDate(set.vals["Timestamp"])
	if !atOK {
		at = now
	}
	publisher := firstName(network.vals["PublisherId"], set.vals["PublisherId"])
	writer := firstName(set.vals["DataSetWriterId"], set.vals["DataSetWriterName"])
	base := topic + "/" + publisher + "/" + writer + "/"
	meta := c.pubsub.meta[writerKey(publisher, writer)]
	if v, _ := set.vals["MetaDataVersion"].(*Object); v != nil && meta != nil && uint32(num0(v.vals["MajorVersion"])) != meta.major {
		meta = nil // it describes another version of the data set
	}
	bad := uaBad(set.vals["Status"])
	for _, name := range fields.keys {
		kind := uadp.FieldType{Rank: -1}
		if meta != nil {
			if i, ok := meta.byName[name]; ok {
				kind = meta.fields[i]
			}
		}
		field := fields.vals[name]
		value, t, fieldBad := uaField(field)
		v := Value{Asdu: uaAsdu, Time: at, TimeOK: atOK, Invalid: bad || fieldBad}
		if !t.IsZero() {
			v.Time, v.TimeOK = t, true
		}
		if o, _ := field.(*Object); o != nil {
			if n := uaType(o); n != 0 {
				kind.BuiltIn = n
			}
		}
		if o, _ := value.(*Object); o != nil && len(o.keys) <= 2 && uaBad(o) && ua.TypeID(kind.BuiltIn) != ua.TypeIDStatusCode {
			value = nil // a bad status in place of the value
		}
		digits := ""
		if s, isText := value.(string); isText {
			// 64-bit integers, and what is not a number, are written as text
			switch ua.TypeID(kind.BuiltIn) {
			case ua.TypeIDInt64, ua.TypeIDUint64:
				if n, err := strconv.ParseFloat(s, 64); err == nil {
					value, digits = n, s
				}
			case ua.TypeIDFloat, ua.TypeIDDouble:
				if n, err := strconv.ParseFloat(s, 64); err == nil {
					value = n
				}
			}
		}
		v.setUA(value, kind.BuiltIn, kind.Rank)
		if digits != "" {
			v.Str = digits
		}
		v.JSON = stringify(field)
		c.put(base+name, v)
	}
}

// uaType is the built-in type in a Variant, 0 without one. It was in Type, beside
// a Body, before version 1.05.
func uaType(o *Object) byte {
	n := num0(o.vals["UaType"])
	if n == 0 && o.vals["Body"] != nil {
		n = num0(o.vals["Type"])
	}
	if v, _ := o.vals["Value"].(*Object); n == 0 && v != nil && v.vals["Body"] != nil {
		n = num0(v.vals["Type"])
	}
	if n > 25 {
		return 0
	}
	return byte(n)
}

// learnJSON keeps the metadata of a ua-metadata message.
func (c *Connection) learnJSON(topic string, o *Object, size int) error {
	m, _ := o.vals["MetaData"].(*Object)
	writer := uaName(o.vals["DataSetWriterId"])
	if m == nil || writer == "unknown" {
		return errors.New("metadata without MetaData or DataSetWriterId")
	}
	n := &metaData{topic: topic, size: size}
	if v, _ := m.vals["ConfigurationVersion"].(*Object); v != nil {
		n.major = uint32(num0(v.vals["MajorVersion"]))
	}
	list, _ := m.vals["Fields"].([]any)
	for _, e := range list {
		f, _ := e.(*Object)
		if f == nil {
			f = newObject()
		}
		t := uadp.FieldType{BuiltIn: byte(num0(f.vals["BuiltInType"])), Rank: -1, MaxString: uint32(num0(f.vals["MaxStringLength"]))}
		t.Name, _ = f.vals["Name"].(string)
		if r, ok := f.vals["ValueRank"].(float64); ok && math.Abs(r) < 100 {
			t.Rank = int32(r)
		}
		n.fields = append(n.fields, t)
	}
	return c.pubsub.learn(uaName(o.vals["PublisherId"]), writer, n)
}

// num0 is a number of a message, 0 when it is not an unsigned integer.
func num0(v any) float64 {
	f, _ := v.(float64)
	if f < 0 || f > math.MaxUint32 || f != math.Trunc(f) {
		return 0
	}
	return f
}
