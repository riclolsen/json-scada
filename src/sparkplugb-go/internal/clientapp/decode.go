/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Decoding of the metrics into tag values, and encoding of command values.

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"sparkplugb-go/internal/drv"

	"github.com/otfabric/go-sparkplugb/payload"
	pb "github.com/otfabric/go-sparkplugb/proto"
)

// maxValueSize is the most text one value may have, so that an update stays
// under the document size limit of MongoDB.
const maxValueSize = 7 << 20

// Value is one value of a tag.
type Value struct {
	Num  float64
	Str  string
	JSON string

	Invalid bool
	// noData is an invalid value that says nothing: the tag keeps its last one.
	noData bool

	Time   time.Time // of the source, zero when unknown
	TimeOK bool
	// Historical is a stored value, for the historian and not for the live
	// value; Transient one that the historian must not keep.
	Historical, Transient bool
}

// tagType is the realtimeData type for a Sparkplug datatype.
func tagType(dt pb.DataType) string {
	switch dt {
	case payload.Boolean:
		return "digital"
	case payload.Int8, payload.Int16, payload.Int32, payload.Int64, payload.UInt8, payload.UInt16, payload.UInt32,
		payload.UInt64, payload.Float, payload.Double, payload.DateTime:
		return "analog"
	case payload.String, payload.Text, payload.UUID, payload.Bytes, payload.File:
		return "string"
	}
	return "json"
}

// decode reads a metric whose datatype is dt. received is the time for a metric
// without one of its own.
func decode(m *pb.Payload_Metric, dt pb.DataType, received time.Time) Value {
	v := Value{Time: received, Historical: m.GetIsHistorical(), Transient: m.GetIsTransient()}
	if m.Timestamp != nil {
		v.Time, v.TimeOK = time.UnixMilli(int64(m.GetTimestamp())), true
	}
	props := properties(m.GetProperties())
	if b, ok := props["timestampGood"].(bool); ok {
		v.TimeOK = b
	}
	if b, ok := props["good"].(bool); ok {
		v.Invalid = !b
	}
	for _, k := range []string{"quality", "Quality"} {
		if q, ok := number(props[k]); ok {
			v.Invalid = q != float64(payload.QualityGood)
		}
	}
	v.setTo(m, dt, props)
	if len(v.JSON) > maxValueSize {
		v.JSON = ""
	}
	if len(v.Str) > maxValueSize {
		v.Str, v.noData = "", true
	}
	if v.noData {
		v.Invalid = true
	}
	return v
}

func (v *Value) setTo(m *pb.Payload_Metric, dt pb.DataType, props map[string]any) {
	if m.GetIsNull() || m.Value == nil {
		v.noData = true
		return
	}
	if m.GetDatatype() != uint32(dt) { // left out of data messages
		c := &pb.Payload_Metric{Name: m.Name, Alias: m.Alias, Value: m.Value, IsNull: m.IsNull}
		t := uint32(dt)
		c.Datatype = &t
		m = c
	}
	raw, err := payload.GetValue(m)
	if err != nil || raw == nil {
		v.noData = true
		return
	}
	var shown any // the value in the JSON of the metric
	switch x := raw.(type) {
	case bool:
		if x {
			v.Num = 1
		}
		v.Str, shown = strconv.FormatBool(x), x
	case time.Time:
		v.Num, v.Str = float64(x.UnixMilli()), isoTime(x)
		shown = x.UnixMilli()
	case string:
		if f := drv.JSNumberFromString(x); strings.TrimSpace(x) != "" && !math.IsNaN(f) && !math.IsInf(f, 0) {
			v.Num = f
		}
		v.Str, shown = x, x
	case []byte:
		if dt == payload.Bytes || dt == payload.File {
			v.Str = base64.StdEncoding.EncodeToString(x)
			shown = v.Str
			break
		}
		v.Str = jsonText(numbers(x))
		shown = numbers(x)
	case *pb.Payload_DataSet:
		columns, _, rows, err := payload.GetDataSetValues(m)
		if err != nil {
			v.noData = true
			return
		}
		list := make([]map[string]any, len(rows))
		for i, r := range rows {
			list[i] = map[string]any{}
			for j, cell := range r {
				list[i][columns[j]] = jsonValue(cell)
			}
		}
		v.Str, shown = jsonText(list), list
	case *pb.Payload_Template: // its members are decoded one by one
		v.noData = true
		return
	default:
		f, ok := number(raw)
		if !ok {
			v.Str, shown = jsonText(jsonValue(raw)), jsonValue(raw)
			break
		}
		if math.IsNaN(f) || math.IsInf(f, 0) {
			v.noData = true
			return
		}
		v.Num, v.Str, shown = f, drv.JSNumberString(f), raw
		switch raw.(type) {
		case int64, uint64: // all the digits, a double may not hold them
			v.Str = fmt.Sprint(raw)
		}
	}
	if len(v.Str) > maxValueSize {
		return
	}
	doc := map[string]any{"type": dt.String(), "value": shown}
	if m.GetName() != "" {
		doc["name"] = m.GetName()
	}
	if m.Alias != nil {
		doc["alias"] = m.GetAlias()
	}
	if v.TimeOK {
		doc["timestamp"] = v.Time.UnixMilli()
	}
	if len(props) > 0 {
		doc["properties"] = props
	}
	v.JSON = jsonText(doc)
}

func isoTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

func numbers(b []byte) []int {
	out := make([]int, len(b))
	for i, x := range b {
		out[i] = int(x)
	}
	return out
}

// jsonValue makes a decoded value fit for JSON, which has no NaN and no bytes.
func jsonValue(x any) any {
	switch v := x.(type) {
	case time.Time:
		return isoTime(v)
	case float32:
		return jsonValue(float64(v))
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil
		}
	case []float32:
		out := make([]any, len(v))
		for i, f := range v {
			out[i] = jsonValue(f)
		}
		return out
	case []float64:
		out := make([]any, len(v))
		for i, f := range v {
			out[i] = jsonValue(f)
		}
		return out
	case []time.Time:
		out := make([]any, len(v))
		for i, t := range v {
			out[i] = isoTime(t)
		}
		return out
	case []uint8:
		return numbers(v)
	}
	return x
}

func jsonText(x any) string {
	b, err := json.Marshal(x)
	if err != nil {
		return ""
	}
	return string(b)
}

// number is a numeric value of any Go type.
func number(x any) (float64, bool) {
	switch v := x.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int8:
		return float64(v), true
	case int16:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint8:
		return float64(v), true
	case uint16:
		return float64(v), true
	case uint32:
		return float64(v), true
	case uint64:
		return float64(v), true
	}
	return 0, false
}

// properties are the scalar properties of a metric, by name.
func properties(p *pb.Payload_PropertySet) map[string]any {
	out := map[string]any{}
	for i, k := range p.GetKeys() {
		if i >= len(p.GetValues()) {
			break
		}
		x, err := payload.GetPropertyValue(p.GetValues()[i])
		if err != nil || x == nil {
			continue
		}
		switch x.(type) {
		case *pb.Payload_PropertySet, *pb.Payload_PropertySetList:
			continue
		}
		out[k] = jsonValue(x)
	}
	return out
}

// Catalog is what a birth says of a metric, for the tag created for it.
type Catalog struct {
	Type, Asdu             string
	Description, Ungrouped string
	Group1, Group2, Group3 string
	Unit                   string
}

func catalogOf(m *pb.Payload_Metric, dt pb.DataType) Catalog {
	props := properties(m.GetProperties())
	str := func(k string) string { s, _ := props[k].(string); return strings.TrimSpace(s) }
	c := Catalog{Type: tagType(dt), Asdu: strings.ToLower(dt.String()), Description: str("description"),
		Ungrouped: str("ungroupedDescription"), Group1: str("group1"), Group2: str("group2"), Group3: str("group3"),
		Unit: str("engUnit")}
	if c.Description == "" {
		c.Description = strings.TrimSpace(m.GetMetadata().GetDescription())
	}
	return c
}

// ParseDataType reads the protocolSourceASDU of a command. An empty one is
// Unknown: the birth of the metric tells the type.
func ParseDataType(s string) (pb.DataType, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "":
		return payload.Unknown, nil
	case "int":
		return payload.Int64, nil
	case "bool", "digital":
		return payload.Boolean, nil
	}
	for n, name := range pb.DataType_name {
		if strings.ToLower(name) == s && n != 0 {
			return pb.DataType(n), nil
		}
	}
	return payload.Unknown, fmt.Errorf("unknown datatype %q", s)
}

// commandValue makes the Go value of a command for a datatype. An integer that
// is out of range, or a number with a fraction for an integer, is refused.
func commandValue(dt pb.DataType, num float64, hasNum bool, text any) (any, error) {
	switch dt {
	case payload.String, payload.Text, payload.UUID:
		s, ok := text.(string)
		if !ok {
			return nil, fmt.Errorf("a %s command needs valueString", dt)
		}
		return s, nil
	}
	if !hasNum {
		return nil, fmt.Errorf("the command has no valid value")
	}
	integer := func(lo, hi float64) error {
		if num != math.Trunc(num) {
			return fmt.Errorf("%s is not a value of the integer datatype %s", drv.JSNumberString(num), dt)
		}
		if num < lo || num > hi {
			return fmt.Errorf("%s is out of the range of %s", drv.JSNumberString(num), dt)
		}
		return nil
	}
	// the largest doubles that an int64 and a uint64 hold
	const maxI64, maxU64 = 9223372036854774784, 18446744073709549568
	switch dt {
	case payload.Boolean:
		if num != 0 && num != 1 {
			return nil, fmt.Errorf("the value of a Boolean must be 0 or 1")
		}
		return num == 1, nil
	case payload.Int8:
		return int8(num), integer(math.MinInt8, math.MaxInt8)
	case payload.Int16:
		return int16(num), integer(math.MinInt16, math.MaxInt16)
	case payload.Int32:
		return int32(num), integer(math.MinInt32, math.MaxInt32)
	case payload.Int64:
		return int64(num), integer(math.MinInt64, maxI64)
	case payload.UInt8:
		return uint8(num), integer(0, math.MaxUint8)
	case payload.UInt16:
		return uint16(num), integer(0, math.MaxUint16)
	case payload.UInt32:
		return uint32(num), integer(0, math.MaxUint32)
	case payload.UInt64:
		return uint64(num), integer(0, maxU64)
	case payload.Float:
		if math.Abs(num) > math.MaxFloat32 {
			return nil, fmt.Errorf("%s is out of the range of Float", drv.JSNumberString(num))
		}
		return float32(num), nil
	case payload.Double:
		return num, nil
	case payload.DateTime:
		return time.UnixMilli(int64(num)), integer(0, 253402300799999)
	}
	return nil, fmt.Errorf("commands of datatype %s are not supported", dt)
}
