/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Values: decoding of property values into what a tag publishes, and encoding
// of command values.

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"

	"bacnet-go/internal/drv"

	"github.com/otfabric/go-bacnet"
)

// Names of the BACnet application types, the values of protocolSourceASDU.
const (
	asduNull       = "null"
	asduBoolean    = "boolean"
	asduUnsigned   = "unsigned"
	asduSigned     = "signed"
	asduReal       = "real"
	asduDouble     = "double"
	asduEnumerated = "enumerated"
	asduString     = "characterstring"
	asduBitString  = "bitstring"
	asduDate       = "date"
	asduTime       = "time"
	asduDateTime   = "datetime"
)

// typeInfo is what the driver knows of an object type's present value.
type typeInfo struct {
	asdu    string // type of the present value
	tag     string // json-scada tag type
	auto    bool   // gets tags by default
	command bool   // gets a command tag
	status  bool   // has Status_Flags
	units   bool   // has Units
}

var typeInfos = map[bacnet.ObjectType]typeInfo{
	0:  {asduReal, "analog", true, false, true, true},         // analog-input
	1:  {asduReal, "analog", true, true, true, true},          // analog-output
	2:  {asduReal, "analog", true, true, true, true},          // analog-value
	3:  {asduEnumerated, "digital", true, false, true, false}, // binary-input
	4:  {asduEnumerated, "digital", true, true, true, false},  // binary-output
	5:  {asduEnumerated, "digital", true, true, true, false},  // binary-value
	12: {asduReal, "analog", true, false, true, false},        // loop
	13: {asduUnsigned, "analog", true, false, true, false},    // multi-state-input
	14: {asduUnsigned, "analog", true, true, true, false},     // multi-state-output
	19: {asduUnsigned, "analog", true, true, true, false},     // multi-state-value
	21: {asduEnumerated, "analog", false, false, true, false}, // life-safety-point
	22: {asduEnumerated, "analog", false, false, true, false}, // life-safety-zone
	23: {asduUnsigned, "analog", true, false, true, true},     // accumulator
	24: {asduReal, "analog", true, false, true, true},         // pulse-converter
	28: {asduEnumerated, "analog", false, false, true, false}, // load-control
	30: {asduEnumerated, "analog", false, false, true, false}, // access-door
	39: {asduBitString, "analog", true, false, true, false},   // bitstring-value
	40: {asduString, "string", true, true, true, false},       // characterstring-value
	42: {asduDate, "string", true, false, true, false},        // date-value
	44: {asduDateTime, "string", true, false, true, false},    // datetime-value
	45: {asduSigned, "analog", true, true, true, true},        // integer-value
	46: {asduDouble, "analog", true, true, true, true},        // large-analog-value
	48: {asduUnsigned, "analog", true, true, true, true},      // positive-integer-value
	50: {asduTime, "string", true, false, true, false},        // time-value
	54: {asduReal, "analog", true, true, true, false},         // lighting-output
	55: {asduEnumerated, "analog", true, true, true, false},   // binary-lighting-output
}

func isBinary(t bacnet.ObjectType) bool { return t >= 3 && t <= 5 }

func isMultiState(t bacnet.ObjectType) bool { return t == 13 || t == 14 || t == 19 }

// Value is what a tag publishes.
type Value struct {
	Num         float64
	Str         string
	Invalid     bool
	Blocked     bool // Out_Of_Service
	Substituted bool // overridden locally
	noData      bool // no value was read: the last one is kept
}

// unread is the quality of a value that could not be read.
var unread = Value{Invalid: true, noData: true}

// cleanFloat32 is the float64 with the shortest decimal text of f, so that
// 21.1 is not published as 21.100000381469727.
func cleanFloat32(f float32) float64 {
	d, err := strconv.ParseFloat(strconv.FormatFloat(float64(f), 'g', -1, 32), 64)
	if err != nil {
		return float64(f)
	}
	return d
}

// Decode converts a property value. stateText, when given, names the states
// (1-based) of a multi-state present value.
func Decode(v bacnet.ApplicationValue, stateText []string) Value {
	num := func(f float64) Value {
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return Value{Str: drv.JSNumberString(f), Invalid: true}
		}
		return Value{Num: f, Str: drv.JSNumberString(f)}
	}
	switch v.Kind {
	case bacnet.ValueNull:
		return Value{Str: "null"}
	case bacnet.ValueBoolean:
		if v.Boolean {
			return Value{Num: 1, Str: "true"}
		}
		return Value{Str: "false"}
	case bacnet.ValueUnsigned:
		r := num(float64(v.Unsigned))
		if v.Unsigned >= 1 && v.Unsigned <= uint64(len(stateText)) && stateText[v.Unsigned-1] != "" {
			r.Str = stateText[v.Unsigned-1]
		}
		return r
	case bacnet.ValueSigned:
		return num(float64(v.Signed))
	case bacnet.ValueReal:
		return num(cleanFloat32(v.Real))
	case bacnet.ValueDouble:
		return num(v.Double)
	case bacnet.ValueEnumerated:
		return num(float64(v.Enumerated))
	case bacnet.ValueBitString:
		s := bitText(v.BitString)
		var n float64
		for i, b := range s {
			if b == '1' && i < 53 {
				n += math.Ldexp(1, i)
			}
		}
		return Value{Num: n, Str: s}
	case bacnet.ValueCharacterString:
		s := text(v.Character)
		if f, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return Value{Num: f, Str: s}
		}
		return Value{Str: s}
	case bacnet.ValueConstructed:
		if dt, err := bacnet.DecodeDateTime(v); err == nil && len(v.Elements) == 2 {
			return Value{Str: dateText(dt.Date) + " " + timeText(dt.Time)}
		}
		b, err := json.Marshal(jsonValue(v))
		if err != nil {
			return unread
		}
		return Value{Str: string(b)}
	}
	return Value{Str: fmt.Sprint(jsonValue(v))}
}

// jsonValue is the JSON form of a property value.
func jsonValue(v bacnet.ApplicationValue) any {
	switch v.Kind {
	case bacnet.ValueNull:
		return nil
	case bacnet.ValueBoolean:
		return v.Boolean
	case bacnet.ValueUnsigned:
		return v.Unsigned
	case bacnet.ValueSigned:
		return v.Signed
	case bacnet.ValueReal, bacnet.ValueDouble:
		f := v.Double
		if v.Kind == bacnet.ValueReal {
			f = cleanFloat32(v.Real)
		}
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return drv.JSNumberString(f)
		}
		return f
	case bacnet.ValueEnumerated:
		return v.Enumerated
	case bacnet.ValueBitString:
		return bitText(v.BitString)
	case bacnet.ValueCharacterString:
		return text(v.Character)
	case bacnet.ValueDate:
		return dateText(v.Date)
	case bacnet.ValueTime:
		return timeText(v.Time)
	case bacnet.ValueObjectID:
		return fmt.Sprintf("%s:%d", typeName(v.ObjectID.Type), v.ObjectID.Instance)
	case bacnet.ValueConstructed:
		out := make([]any, 0, len(v.Elements))
		for _, el := range v.Elements {
			out = append(out, jsonValue(el.Value))
		}
		return out
	}
	return hex.EncodeToString(v.OctetString)
}

// bitText is a bit string as "0100", bit 0 first.
func bitText(b bacnet.BitString) string {
	n := max(len(b.Bytes)*8-int(b.UnusedBits), 0)
	out := make([]byte, n)
	for i := range out {
		out[i] = '0' + (b.Bytes[i/8]>>(7-i%8))&1
	}
	return string(out)
}

func text(c bacnet.CharacterString) string {
	s, err := c.Text()
	if err != nil {
		s = c.Value
	}
	if !utf8.ValidString(s) { // MongoDB refuses it
		s = strings.ToValidUTF8(s, "\uFFFD")
	}
	return strings.TrimRight(s, "\x00")
}

func dateText(d bacnet.Date) string {
	f := func(v uint8, width int) string {
		if v == 0xFF {
			return strings.Repeat("*", width)
		}
		return fmt.Sprintf("%0*d", width, v)
	}
	y := "****"
	if d.Year != 0xFF {
		y = strconv.Itoa(1900 + int(d.Year))
	}
	return y + "-" + f(d.Month, 2) + "-" + f(d.Day, 2)
}

func timeText(t bacnet.Time) string {
	f := func(v uint8) string {
		if v == 0xFF {
			return "**"
		}
		return fmt.Sprintf("%02d", v)
	}
	return f(t.Hour) + ":" + f(t.Minute) + ":" + f(t.Second) + "." + f(t.Hundredths)
}

// stringList reads an array of character strings (one element comes back as
// the string itself).
func stringList(v bacnet.ApplicationValue) []string {
	if v.Kind == bacnet.ValueCharacterString {
		return []string{text(v.Character)}
	}
	var out []string
	for _, el := range v.Elements {
		if el.Value.Kind == bacnet.ValueCharacterString {
			out = append(out, text(el.Value.Character))
		}
	}
	return out
}

// applyStatus adds Status_Flags {in-alarm, fault, overridden, out-of-service}.
func (v Value) applyStatus(flags bacnet.ApplicationValue) Value {
	if flags.Kind != bacnet.ValueBitString {
		return v
	}
	s := bitText(flags.BitString) + "0000"
	if s[1] == '1' {
		v.Invalid = true
	}
	v.Substituted = s[2] == '1'
	v.Blocked = s[3] == '1'
	return v
}

// commandAsdu is the type a command is written with: the tag's, or the type
// of the object's present value. "" when unknown.
func commandAsdu(a Address, asdu string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(asdu))
	switch s {
	case "", "auto":
		if a.PresentValue() {
			if s := typeInfos[a.Object.Type].asdu; s != "" {
				return s, nil
			}
		}
		return "", fmt.Errorf("the type of %s is not known: set protocolSourceASDU", a.Key())
	case asduNull, asduBoolean, asduUnsigned, asduSigned, asduReal, asduDouble, asduEnumerated, asduString:
		return s, nil
	case "string":
		return asduString, nil
	case "integer":
		return asduSigned, nil
	}
	return "", fmt.Errorf("type %q cannot be written", asdu)
}

// encode builds the value to write.
func encode(asdu string, num float64, str string, hasStr bool) (bacnet.ApplicationValue, error) {
	bad := func(why string) (bacnet.ApplicationValue, error) {
		return bacnet.ApplicationValue{}, fmt.Errorf("invalid value for type %s: %s", asdu, why)
	}
	switch asdu {
	case asduNull:
		return bacnet.NullValue(), nil
	case asduString:
		if !hasStr {
			return bad("valueString is missing")
		}
		return bacnet.ApplicationValue{Kind: bacnet.ValueCharacterString, Character: bacnet.CharacterString{Encoding: bacnet.CharacterEncodingUTF8, Value: str}}, nil
	}
	if math.IsNaN(num) || math.IsInf(num, 0) {
		return bad("not a number")
	}
	switch asdu {
	case asduBoolean:
		return bacnet.BoolValue(num != 0), nil
	case asduReal:
		f := float32(num)
		if math.IsInf(float64(f), 0) {
			return bad("out of range")
		}
		return bacnet.RealValue(f), nil
	case asduDouble:
		return bacnet.DoubleValue(num), nil
	}
	if num != math.Trunc(num) {
		return bad(drv.JSNumberString(num) + " is not an integer")
	}
	n, _ := big.NewFloat(num).Int(nil)
	switch asdu {
	case asduUnsigned:
		if !n.IsUint64() || n.Uint64() > math.MaxUint32 {
			return bad("out of range")
		}
		return bacnet.UnsignedValue(n.Uint64()), nil
	case asduEnumerated:
		if !n.IsUint64() || n.Uint64() > math.MaxUint32 {
			return bad("out of range")
		}
		return bacnet.EnumValue(uint32(n.Uint64())), nil
	case asduSigned:
		if !n.IsInt64() || n.Int64() > math.MaxInt32 || n.Int64() < math.MinInt32 {
			return bad("out of range")
		}
		return bacnet.SignedValue(n.Int64()), nil
	}
	return bad("not supported")
}
