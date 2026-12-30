/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Values: the types of the PLC to the value of a tag. The decoding itself is
// that of the library.

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/otfabric/go-ads/adscodec"
)

const (
	// maxSize is the largest symbol read.
	maxSize = 64 * 1024
	// maxJSON is the largest JSON value of a structure or array.
	maxJSON = 64 * 1024
)

// Value is an acquired value.
type Value struct {
	Num float64
	Str string
	// JSON is the value of a structure or an array.
	JSON string
	// Invalid marks a value that cannot be trusted.
	Invalid bool
	// NotTopical marks a value of a runtime that is not in Run.
	NotTopical bool
	// noData is set when nothing was read: the last value stays, invalid.
	noData bool
}

// unread invalidates a tag that could not be read.
var unread = Value{Invalid: true, noData: true}

// stopped invalidates a tag of a runtime that is not in Run.
var stopped = Value{Invalid: true, NotTopical: true, noData: true}

// adsTypes are the elementary types by ADS data type number, for a symbol
// whose type the table of types would name.
var adsTypes = map[uint32]string{2: "INT", 3: "DINT", 4: "REAL", 5: "LREAL", 16: "SINT", 17: "USINT",
	18: "UINT", 19: "UDINT", 20: "LINT", 21: "ULINT", 33: "BOOL"}

// adsReal is the ADS data type number of REAL.
const adsReal = 4

// typeSynonyms are the long names of types.
var typeSynonyms = map[string]string{"TIME_OF_DAY": "TOD", "DATE_AND_TIME": "DT", "LTIME_OF_DAY": "LTOD", "LDATE_AND_TIME": "LDT"}

func typeName(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if t := typeSynonyms[s]; t != "" {
		return t
	}
	return s
}

// elementary reports a type that needs no table of types.
func elementary(typ string) bool {
	_, err := adscodec.SizeOf(typ)
	return err == nil
}

// checkSymbol refuses a symbol that a tag of the type asdu cannot have. The
// type of a tag is a check, not a conversion: another one in the PLC means
// that the program changed or the tag is wrong.
func checkSymbol(t *adscodec.Types, s adscodec.Symbol, asdu string) error {
	upper := strings.ToUpper(s.Type)
	if s.Flags&(adscodec.SymbolFlagReference|adscodec.SymbolFlagInterfacePointer) != 0 ||
		strings.HasPrefix(upper, "POINTER TO") || strings.HasPrefix(upper, "REFERENCE TO") {
		return fmt.Errorf("%s is a pointer or a reference", s.Type)
	}
	if asdu == "" || typeName(asdu) == typeName(s.Type) {
		return nil
	}
	// the type under an alias
	if under, err := t.TypeText(adscodec.DataType{Type: s.Type, DataType: s.DataType, Size: s.Size}); err == nil && typeName(asdu) == typeName(under) {
		return nil
	}
	return fmt.Errorf("the PLC has type %s, the tag %s", s.Type, asdu)
}

// checkSize refuses a variable that is not read at all.
func checkSize(s adscodec.Symbol) error {
	if s.Size == 0 || s.Size > maxSize {
		return fmt.Errorf("size of %d bytes: select members of the variable", s.Size)
	}
	return nil
}

// decodeSymbol reads the value of a symbol from its bytes.
func decodeSymbol(t *adscodec.Types, s adscodec.Symbol, raw []byte) Value {
	typ := s.Type
	v, err := t.DecodeSymbol(s, raw)
	if b, unknown := v.([]byte); err != nil || unknown && b != nil {
		// A type that the table does not have: an enumeration or an alias
		// still says its elementary type.
		name := adsTypes[s.DataType]
		if name == "" {
			return badValue(raw)
		}
		typ = name
		if v, err = adscodec.DecodeValue(name, raw); err != nil {
			return badValue(raw)
		}
	}
	out := toValue(typ, s.DataType == adsReal, v)
	switch v.(type) {
	case int64, uint64:
		if name, ok := t.EnumName(s.Type, v); ok && !out.Invalid {
			out.Str = name
		}
	}
	return out
}

// decodeDirect reads the value of a direct address of an elementary type.
func decodeDirect(typ string, raw []byte) Value {
	v, err := adscodec.DecodeValue(typ, raw)
	if err != nil {
		return badValue(raw)
	}
	return toValue(typ, typeName(typ) == "REAL", v)
}

// badValue is a content the type does not allow, shown in hexadecimal.
func badValue(raw []byte) Value {
	return Value{Str: hex.EncodeToString(raw[:min(len(raw), 64)]), Invalid: true}
}

func toValue(typ string, real32 bool, v any) Value {
	switch x := v.(type) {
	case bool:
		if x {
			return Value{Num: 1, Str: "true"}
		}
		return Value{Str: "false"}
	case int64:
		return Value{Num: float64(x), Str: strconv.FormatInt(x, 10)}
	case uint64:
		// an LTIME too long for a time.Duration comes as nanoseconds
		if strings.HasPrefix(typeName(typ), "LTIME") {
			return Value{Num: float64(x) / 1e6, Str: strconv.FormatUint(x, 10) + "ns"}
		}
		return Value{Num: float64(x), Str: strconv.FormatUint(x, 10)}
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return unread
		}
		if real32 { // no digits that a float32 does not have (0.1, not 0.10000000149)
			x, _ = strconv.ParseFloat(strconv.FormatFloat(x, 'g', -1, 32), 64)
		}
		return Value{Num: x, Str: strconv.FormatFloat(x, 'g', -1, 64)}
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			f = 0
		}
		return Value{Num: f, Str: x}
	case time.Duration:
		ms := float64(x) / float64(time.Millisecond)
		if name := typeName(typ); name == "TOD" || name == "LTOD" {
			return Value{Num: ms, Str: time.Time{}.Add(x).Format("15:04:05.999999999")}
		}
		return Value{Num: ms, Str: x.String()}
	case time.Time:
		// The PLC keeps no time zone: the date is taken as UTC.
		return Value{Num: float64(x.UnixMilli()), Str: x.UTC().Format(time.RFC3339Nano)}
	case map[string]any, []any:
		s, err := jsonText(x)
		if err != nil {
			return Value{Str: err.Error(), Invalid: true}
		}
		return Value{Str: s, JSON: s}
	}
	return Value{Str: fmt.Sprint(v), Invalid: true}
}

// jsonText is the JSON of a structure or an array: times as in toValue.
func jsonText(v any) (string, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(jsonValue(v)); err != nil {
		return "", err // NaN or infinity
	}
	if b.Len() > maxJSON {
		return "", errors.New("value too large: select members of the variable")
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}

func jsonValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = jsonValue(e)
		}
	case []any:
		for i, e := range x {
			x[i] = jsonValue(e)
		}
	case []byte:
		return hex.EncodeToString(x)
	case time.Duration:
		return float64(x) / float64(time.Millisecond)
	case time.Time:
		return x.UTC().Format(time.RFC3339Nano)
	}
	return v
}

// sizeOf is the size of an elementary type.
func sizeOf(typ string) (int, error) { return adscodec.SizeOf(typ) }
