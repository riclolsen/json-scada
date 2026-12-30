/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The value of a command to the bytes of a variable. A device accepts a write
// that is shorter than the variable, so the length is checked here.

import (
	"math"
	"strings"
	"time"

	"github.com/otfabric/go-ads/adscodec"
)

// noNumber marks a command without a numeric value: a command never defaults
// to zero.
var noNumber = math.NaN()

// underDepth is the most aliases followed to the elementary type.
const underDepth = 16

// commandType is the elementary type a value is written as. enum tells that
// only the declared values are taken.
func commandType(t *adscodec.Types, s adscodec.Symbol) (typ string, enum bool, err error) {
	typ = s.Type
	for range underDepth {
		if elementary(typ) {
			return typ, enum, nil
		}
		d, ok := t.Lookup(typ)
		switch {
		case !ok:
			return "", false, refusef("%s is not a type that a command can write", typ)
		case len(d.Members) > 0 || len(d.Dimensions) > 0:
			return "", false, refusef("%s is a structure or an array: command its members", s.Type)
		}
		enum = enum || d.Flags&adscodec.TypeFlagEnum != 0
		if d.Type == "" {
			break
		}
		typ = d.Type
	}
	return "", false, refusef("%s is not a type that a command can write", s.Type)
}

func isText(typ string) bool {
	t := typeName(typ)
	return strings.HasPrefix(t, "STRING") || strings.HasPrefix(t, "WSTRING")
}

// commandValue is the value of a command as the encoder takes it for a type.
func commandValue(typ string, w command) (any, error) {
	if isText(typ) {
		if w.text == nil {
			return nil, refusal("a text command needs valueString")
		}
		return *w.text, nil
	}
	v := w.number
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, refusal("the command has no valid number in value")
	}
	name := typeName(typ)
	if name == "BOOL" {
		// kconv1 -1 is the logical NOT, not a factor
		if v != 0 && v != 1 {
			return nil, refusal("the value of a BOOL must be 0 or 1")
		}
		return (v == 1) != (w.scale.k1 == -1), nil
	}
	v = w.scale.apply(v)
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, refusal("the scaled value is not a number")
	}
	switch name {
	case "REAL", "LREAL":
		return v, nil
	case "TIME", "LTIME", "TOD", "LTOD":
		// milliseconds, as the tag shows them
		ns := v * float64(time.Millisecond)
		if math.Abs(ns) >= math.MaxInt64 {
			return nil, refusef("%v ms is out of the range of %s", v, typ)
		}
		return time.Duration(math.Round(ns)), nil
	case "DATE", "DT", "LDATE", "LDT":
		if math.Abs(v) >= math.MaxInt64/1e6 {
			return nil, refusef("%v is out of the range of %s", v, typ)
		}
		return time.UnixMilli(int64(math.Round(v))).UTC(), nil
	}
	switch r := math.Round(v); {
	case r < math.MinInt64 || r >= math.MaxUint64:
		return nil, refusef("%v is out of the range of %s", v, typ)
	case r < 0:
		return int64(r), nil
	default:
		return uint64(r), nil
	}
}

// encodeDirect is the bytes of a command to a direct address.
func encodeDirect(asdu string, w command) ([]byte, error) {
	v, err := commandValue(asdu, w)
	if err != nil {
		return nil, err
	}
	b, err := adscodec.EncodeValue(asdu, v)
	if err != nil {
		return nil, refusef("the value does not fit %s: %v", asdu, err)
	}
	if n, err := sizeOf(asdu); err != nil || len(b) != n {
		return nil, refusef("%s: encoded %d bytes, the variable has %d", asdu, len(b), n)
	}
	return b, nil
}

// encodeSymbol checks that a command can write a symbol and makes its bytes.
func encodeSymbol(t *adscodec.Types, s adscodec.Symbol, w command) ([]byte, error) {
	if s.Flags&adscodec.SymbolFlagReadOnly != 0 {
		return nil, refusal("the variable is read only")
	}
	if err := checkSymbol(t, s, w.asdu); err != nil {
		return nil, refusal(err.Error())
	}
	if err := checkSize(s); err != nil {
		return nil, refusal(err.Error())
	}
	typ, enum, err := commandType(t, s)
	if err != nil {
		return nil, err
	}
	v, err := commandValue(typ, w)
	if err != nil {
		return nil, err
	}
	if enum {
		if _, ok := t.EnumName(s.Type, v); !ok {
			return nil, refusef("%v is not a value of the enumeration %s", w.number, s.Type)
		}
	}
	b, err := t.EncodeSymbol(s, v)
	if err != nil {
		return nil, refusef("the value does not fit %s: %v", s.Type, err)
	}
	if uint64(len(b)) != uint64(s.Size) {
		return nil, refusef("%s: encoded %d bytes, the variable has %d", s.Type, len(b), s.Size)
	}
	return b, nil
}
