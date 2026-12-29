/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Data types (protocolSourceASDU): the S7 elementary types, big endian in the
// memory of the PLC.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/otfabric/go-s7comm/wire"

	"s7-go/internal/drv"
)

// Kind is a data type.
type Kind string

// The data types.
const (
	Bool    Kind = "bool"
	Byte    Kind = "byte"
	SInt    Kind = "sint"
	Word    Kind = "word"
	Int     Kind = "int"
	DWord   Kind = "dword"
	DInt    Kind = "dint"
	LWord   Kind = "lword"
	LInt    Kind = "lint"
	Real    Kind = "real"
	LReal   Kind = "lreal"
	BCD16   Kind = "bcd16"
	BCD32   Kind = "bcd32"
	Char    Kind = "char"
	String  Kind = "string"
	WString Kind = "wstring"
	S5Time  Kind = "s5time"
	Time    Kind = "time"
	LTime   Kind = "ltime"
	Date    Kind = "date"
	TOD     Kind = "tod"
	DT      Kind = "dt"
	LDT     Kind = "ldt"
	DTL     Kind = "dtl"
	Counter Kind = "counter"
)

// kindBytes are the bytes of the types of a fixed size.
var kindBytes = map[Kind]int{Bool: 1, Byte: 1, SInt: 1, Word: 2, Int: 2, DWord: 4, DInt: 4, LWord: 8, LInt: 8,
	Real: 4, LReal: 8, BCD16: 2, BCD32: 4, S5Time: 2, Time: 4, LTime: 8, Date: 2, TOD: 4, DT: 8, LDT: 8, DTL: 12, Counter: 2}

// kindAliases are other names of the types.
var kindAliases = map[string]Kind{
	"boolean": Bool, "digital": Bool, "bit": Bool, "usint": Byte, "uint8": Byte, "int8": SInt,
	"uint": Word, "uint16": Word, "int16": Int, "udint": DWord, "uint32": DWord, "int32": DInt,
	"ulint": LWord, "uint64": LWord, "int64": LInt, "float": Real, "float32": Real, "float64": LReal, "double": LReal,
	"time_of_day": TOD, "date_and_time": DT,
}

// widthKinds are the types of an empty protocolSourceASDU, by address width.
var widthKinds = map[byte]Kind{'X': Bool, 'B': Byte, 'W': Word, 'D': DWord, 'L': LWord, 'T': S5Time, 'C': Counter}

// DataType is a type, with the length of the text types.
type DataType struct {
	Kind Kind
	// Len is the declared length in characters of char, string and wstring.
	Len int
}

var reType = regexp.MustCompile(`^([a-z_0-9]+)(?:[\[(](\d+)[\])])?$`)

// ParseType reads a protocolSourceASDU for an address; empty takes the default
// of the width of the address.
func ParseType(s string, a Address) (DataType, error) {
	t := strings.ToLower(strings.Join(strings.Fields(s), ""))
	if t == "" {
		d := DataType{Kind: widthKinds[a.Width]}
		return d, d.check(a)
	}
	m := reType.FindStringSubmatch(t)
	if m == nil {
		return DataType{}, fmt.Errorf("unknown data type %q", s)
	}
	d := DataType{Kind: Kind(m[1])}
	if k, ok := kindAliases[m[1]]; ok {
		d.Kind = k
	}
	limit := 0
	switch d.Kind {
	case Char:
		d.Len, limit = 1, 4096
	case String:
		d.Len, limit = 254, 254
	case WString:
		d.Len, limit = 254, 16382
	default:
		if kindBytes[d.Kind] == 0 {
			return DataType{}, fmt.Errorf("unknown data type %q", s)
		}
	}
	if m[2] != "" {
		if limit == 0 {
			return DataType{}, fmt.Errorf("the data type %s has no length", d.Kind)
		}
		n, err := strconv.Atoi(m[2])
		if err != nil || n < 1 || n > limit {
			return DataType{}, fmt.Errorf("the length of %s must be 1 to %d", d.Kind, limit)
		}
		d.Len = n
	}
	return d, d.check(a)
}

// check refuses a type the address cannot hold.
func (d DataType) check(a Address) error {
	refuse := func(why string) error { return fmt.Errorf("data type %s at %s: %s", d, a, why) }
	switch {
	case a.Width == 'T' && d.Kind != S5Time, a.Width == 'C' && d.Kind != Counter:
		return refuse("a timer is an s5time and a counter a counter")
	case a.element():
		return nil
	// The library refuses the whole read request for one address that ends
	// past the end, which would end the session.
	case a.Start+d.Size()-1 > wire.MaxS7AnyByteOffset:
		return refuse(fmt.Sprintf("ends past the last byte address %d", wire.MaxS7AnyByteOffset))
	case d.Kind == Bool && a.Width != 'X':
		return refuse("a bool needs a bit address, as in DB1.DBX10.3 or M10.2")
	case d.Kind != Bool && a.Width == 'X' && a.Bit != 0:
		return refuse("only a bool may start at that bit")
	}
	if n := map[byte]int{'W': 2, 'D': 4, 'L': 8}[a.Width]; n != 0 && d.Size() != n {
		return refuse(fmt.Sprintf("the type has %d bytes and the address %d", d.Size(), n))
	}
	return nil
}

func (d DataType) String() string {
	if d.Len > 0 {
		return fmt.Sprintf("%s[%d]", d.Kind, d.Len)
	}
	return string(d.Kind)
}

// Size is the bytes the type takes.
func (d DataType) Size() int {
	switch d.Kind {
	case Char:
		return d.Len
	case String:
		return 2 + d.Len
	case WString:
		return 4 + 2*d.Len
	}
	return kindBytes[d.Kind]
}

// isText reports a type commanded with valueString.
func (d DataType) isText() bool { return d.Kind == Char || d.Kind == String || d.Kind == WString }

// Value is an acquired value.
type Value struct {
	Num float64
	Str string
	// Invalid marks a value that cannot be trusted.
	Invalid bool
	// noData is set when nothing was read: the last value stays, invalid.
	noData bool
}

// unread invalidates a tag that could not be read.
var unread = Value{Invalid: true, noData: true}

func numValue(f float64) Value {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return Value{Str: drv.JSNumberString(f), Invalid: true}
	}
	return Value{Num: f, Str: drv.JSNumberString(f)}
}

func textValue(s string) Value {
	v := Value{Str: s}
	if f, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		v.Num = f
	}
	return v
}

// badValue is a content the type does not allow, shown in hexadecimal.
func badValue(raw []byte) Value { return Value{Str: fmt.Sprintf("0x%X", raw), Invalid: true} }

// timeValue is a date: milliseconds since 1970, the text as the PLC has it.
// The PLC keeps no time zone: the date is taken as UTC.
func timeValue(t time.Time) Value {
	return Value{Num: float64(t.UnixMilli()), Str: t.Format("2006-01-02T15:04:05.000")}
}

// fromBCD reads n decimal digits.
func fromBCD(raw uint32, digits int) (float64, bool) {
	var f float64
	for i := digits - 1; i >= 0; i-- {
		d := raw >> (4 * i) & 0xF
		if d > 9 {
			return 0, false
		}
		f = f*10 + float64(d)
	}
	return f, true
}

func toBCD(n uint32) (raw uint32) {
	for shift := 0; n > 0; shift += 4 {
		raw |= n % 10 << shift
		n /= 10
	}
	return raw
}

// float32Value avoids the digits a float32 does not have (0.1 and not
// 0.10000000149).
func float32Value(f float32) float64 {
	v, err := strconv.ParseFloat(strconv.FormatFloat(float64(f), 'g', -1, 32), 64)
	if err != nil {
		return float64(f)
	}
	return v
}

// Decode reads the value of a tag from its bytes (d.Size() of them).
func (d DataType) Decode(raw []byte, bit int) Value {
	if len(raw) < d.Size() {
		return unread
	}
	be := binary.BigEndian
	switch d.Kind {
	case Bool:
		if raw[0]>>bit&1 == 1 {
			return Value{Num: 1, Str: "true"}
		}
		return Value{Str: "false"}
	case Byte:
		return numValue(float64(raw[0]))
	case SInt:
		return numValue(float64(int8(raw[0])))
	case Word:
		return numValue(float64(be.Uint16(raw)))
	case Int:
		return numValue(float64(int16(be.Uint16(raw))))
	case DWord:
		return numValue(float64(be.Uint32(raw)))
	case DInt, Time:
		return numValue(float64(int32(be.Uint32(raw))))
	case LWord:
		n := be.Uint64(raw) // the text keeps the digits a float64 loses
		return Value{Num: float64(n), Str: strconv.FormatUint(n, 10)}
	case LInt, LTime:
		n := int64(be.Uint64(raw))
		return Value{Num: float64(n), Str: strconv.FormatInt(n, 10)}
	case Real:
		return numValue(float32Value(math.Float32frombits(be.Uint32(raw))))
	case LReal:
		return numValue(math.Float64frombits(be.Uint64(raw)))
	case BCD16, BCD32:
		n, digits := uint32(be.Uint16(raw)), 3
		if d.Kind == BCD32 {
			n, digits = be.Uint32(raw), 7
		}
		f, ok := fromBCD(n, digits)
		if !ok {
			return badValue(raw[:d.Size()])
		}
		if f != 0 && n>>(4*digits)&8 != 0 {
			f = -f
		}
		return numValue(f)
	case Counter:
		f, ok := fromBCD(uint32(be.Uint16(raw)), 3)
		if !ok {
			return badValue(raw[:2])
		}
		return numValue(f)
	case S5Time:
		n := uint32(be.Uint16(raw))
		f, ok := fromBCD(n, 3)
		if !ok {
			return badValue(raw[:2])
		}
		return numValue(f * math.Pow10(int(n>>12&3)+1))
	case TOD:
		ms := be.Uint32(raw)
		if ms >= 86400000 {
			return badValue(raw[:4])
		}
		return Value{Num: float64(ms), Str: time.UnixMilli(int64(ms)).UTC().Format("15:04:05.000")}
	case Date:
		return timeValue(time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(be.Uint16(raw))))
	case DT:
		return decodeDT(raw[:8])
	case LDT:
		return timeValue(time.Unix(0, int64(be.Uint64(raw))).UTC())
	case DTL: // raw[4] is the weekday
		return dateValue(raw[:12], int(be.Uint16(raw)), int(raw[2]), int(raw[3]), int(raw[5]), int(raw[6]), int(raw[7]),
			int(be.Uint32(raw[8:])))
	case Char:
		return textValue(latin1(raw[:d.Len]))
	case String:
		// the maximum and the present length, then the characters
		n := int(raw[1])
		if n > d.Len || n > int(raw[0]) {
			return badValue(raw[:2])
		}
		return textValue(latin1(raw[2 : 2+n]))
	case WString:
		n := int(be.Uint16(raw[2:]))
		if n > d.Len || n > int(be.Uint16(raw)) {
			return badValue(raw[:4])
		}
		u := make([]uint16, n)
		for i := range u {
			u[i] = be.Uint16(raw[4+2*i:])
		}
		return textValue(string(utf16.Decode(u)))
	}
	return unread
}

// decodeDT reads a DATE_AND_TIME: year, month, day, hour, minute, second and
// milliseconds in BCD, then the weekday in the last four bits.
func decodeDT(raw []byte) Value {
	var f [7]int
	for i := range f {
		v, ok := fromBCD(uint32(raw[i]), 2)
		if !ok {
			return badValue(raw)
		}
		f[i] = int(v)
	}
	if raw[7]>>4 > 9 {
		return badValue(raw)
	}
	year := 1900 + f[0]
	if f[0] < 90 {
		year += 100
	}
	return dateValue(raw, year, f[1], f[2], f[3], f[4], f[5], (f[6]*10+int(raw[7]>>4))*int(time.Millisecond))
}

func dateValue(raw []byte, year, month, day, h, m, s, ns int) Value {
	t := time.Date(year, time.Month(month), day, h, m, s, ns, time.UTC)
	if t.Month() != time.Month(month) || t.Day() != day || t.Hour() != h || t.Minute() != m || t.Second() != s {
		return badValue(raw) // time.Date normalizes what is out of range
	}
	return timeValue(t)
}

func latin1(b []byte) string {
	r := make([]rune, 0, len(b))
	for _, c := range b {
		if c == 0 {
			break
		}
		r = append(r, rune(c))
	}
	return string(r)
}

func latin1Bytes(s string, limit int) ([]byte, error) {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 0xFF || r == 0 {
			return nil, fmt.Errorf("the character %q does not exist in this data type", r)
		}
		out = append(out, byte(r))
	}
	if len(out) > limit {
		return nil, fmt.Errorf("the text has %d characters, the tag takes %d", len(out), limit)
	}
	return out, nil
}

// maxExact is the largest integer a command value (a float64) keeps.
const maxExact = 1 << 53

// intRanges are the values the integer types take in a command.
var intRanges = map[Kind][2]float64{Byte: {0, math.MaxUint8}, SInt: {math.MinInt8, math.MaxInt8}, Word: {0, math.MaxUint16},
	Int: {math.MinInt16, math.MaxInt16}, DWord: {0, math.MaxUint32}, DInt: {math.MinInt32, math.MaxInt32},
	LWord: {0, maxExact}, LInt: {-maxExact, maxExact}, LTime: {-maxExact, maxExact}, Time: {math.MinInt32, math.MaxInt32},
	BCD16: {-999, 999}, BCD32: {-9999999, 9999999}, S5Time: {0, 9990000}}

// Encode makes the bytes of a numeric command. Integers are rounded to the
// nearest one; a value outside the range of the type is refused.
func (d DataType) Encode(f float64) ([]byte, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, errors.New("the value is not a number")
	}
	be := binary.BigEndian
	switch d.Kind {
	case Real:
		if math.IsInf(float64(float32(f)), 0) {
			return nil, fmt.Errorf("value %s out of range for %s", drv.JSNumberString(f), d)
		}
		return be.AppendUint32(nil, math.Float32bits(float32(f))), nil
	case LReal:
		return be.AppendUint64(nil, math.Float64bits(f)), nil
	}
	r, ok := intRanges[d.Kind]
	if !ok {
		return nil, fmt.Errorf("the data type %s cannot be commanded", d)
	}
	n := math.Round(f)
	if n < r[0] || n > r[1] {
		return nil, fmt.Errorf("value %s out of range for %s (%s to %s)", drv.JSNumberString(f), d,
			drv.JSNumberString(r[0]), drv.JSNumberString(r[1]))
	}
	switch d.Kind {
	case S5Time: // three digits and a time base of 10 ms, 100 ms, 1 s or 10 s
		base := 0
		ticks := math.Round(n / 10)
		for ticks > 999 {
			base++
			ticks = math.Round(n / math.Pow10(base+1))
		}
		return be.AppendUint16(nil, uint16(uint32(base)<<12|toBCD(uint32(ticks)))), nil
	case BCD16:
		raw := toBCD(uint32(math.Abs(n)))
		if n < 0 {
			raw |= 0xF000
		}
		return be.AppendUint16(nil, uint16(raw)), nil
	case BCD32:
		raw := toBCD(uint32(math.Abs(n)))
		if n < 0 {
			raw |= 0xF0000000
		}
		return be.AppendUint32(nil, raw), nil
	}
	switch d.Size() {
	case 1:
		return []byte{byte(int64(n))}, nil
	case 2:
		return be.AppendUint16(nil, uint16(int64(n))), nil
	case 4:
		return be.AppendUint32(nil, uint32(int64(n))), nil
	}
	return be.AppendUint64(nil, uint64(int64(n))), nil
}

// EncodeText makes the bytes of a text command and where they go, from the
// start of the tag. A string keeps the maximum length the PLC has in it: only
// the present length and the characters are written.
func (d DataType) EncodeText(s string) (offset int, raw []byte, err error) {
	switch d.Kind {
	case Char:
		b, err := latin1Bytes(s, d.Len)
		if err != nil {
			return 0, nil, err
		}
		for len(b) < d.Len {
			b = append(b, ' ')
		}
		return 0, b, nil
	case String:
		b, err := latin1Bytes(s, d.Len)
		if err != nil {
			return 0, nil, err
		}
		return 1, append([]byte{byte(len(b))}, b...), nil
	case WString:
		u := utf16.Encode([]rune(s))
		if len(u) > d.Len {
			return 0, nil, fmt.Errorf("the text has %d characters, the tag takes %d", len(u), d.Len)
		}
		raw = binary.BigEndian.AppendUint16(nil, uint16(len(u)))
		for _, c := range u {
			raw = binary.BigEndian.AppendUint16(raw, c)
		}
		return 2, raw, nil
	}
	return 0, nil, fmt.Errorf("the data type %s is not a text", d)
}
