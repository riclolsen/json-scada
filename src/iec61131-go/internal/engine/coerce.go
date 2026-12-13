/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// ErrClamped reports an integer conversion that had to clamp to the
// variable's range; the clamped value is still returned.
var ErrClamped = errors.New("value clamped to the integer range")

// Coerce converts a value read from MongoDB (or a command) to what a scalar
// variable of v's type holds in the tag store: bool, int64, float64 or
// string. Integers round half away from zero and clamp to their declared
// width (the clamped value comes with ErrClamped). TIME is milliseconds.
func Coerce(v *Var, x any) (any, error) {
	return CoerceKind(v.Kind, v.Bits, x)
}

// CoerceKind is Coerce for a kind and integer width.
func CoerceKind(k Kind, bits int, x any) (any, error) {
	switch k {
	case KindBool:
		switch t := x.(type) {
		case bool:
			return t, nil
		case string:
			s := strings.TrimSpace(strings.ToLower(t))
			switch s {
			case "true", "on", "1":
				return true, nil
			case "false", "off", "0", "":
				return false, nil
			}
			f, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return false, fmt.Errorf("not a boolean: %q", t)
			}
			return f != 0, nil
		}
		f, ok := toFloat(x)
		if !ok {
			return false, fmt.Errorf("not a boolean: %v", x)
		}
		return f != 0 && !math.IsNaN(f), nil
	case KindInt, KindTime:
		var f float64
		if s, isStr := x.(string); isStr {
			p, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
			if err != nil {
				return int64(0), fmt.Errorf("not a number: %q", s)
			}
			f = p
		} else if b, isBool := x.(bool); isBool {
			if b {
				f = 1
			}
		} else {
			var ok bool
			if f, ok = toFloat(x); !ok {
				return int64(0), fmt.Errorf("not a number: %v", x)
			}
		}
		if math.IsNaN(f) {
			return int64(0), fmt.Errorf("not a number: NaN")
		}
		r := math.Round(f)
		lo, hi := intRange(k, bits)
		switch {
		case r < lo:
			return int64(lo), ErrClamped
		case hi >= math.MaxInt64 && r >= hi:
			// float64(MaxInt64) is 2^63, which int64 cannot hold
			return int64(math.MaxInt64), ErrClamped
		case r > hi:
			return int64(hi), ErrClamped
		}
		return int64(r), nil
	case KindReal:
		if s, isStr := x.(string); isStr {
			f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
			if err != nil {
				return float64(0), fmt.Errorf("not a number: %q", s)
			}
			return f, nil
		}
		if b, isBool := x.(bool); isBool {
			if b {
				return float64(1), nil
			}
			return float64(0), nil
		}
		f, ok := toFloat(x)
		if !ok {
			return float64(0), fmt.Errorf("not a number: %v", x)
		}
		return f, nil
	case KindString:
		switch t := x.(type) {
		case string:
			return t, nil
		case nil:
			return "", nil
		case bool:
			return strconv.FormatBool(t), nil
		case time.Time:
			return t.Format(time.RFC3339Nano), nil
		}
		if f, ok := toFloat(x); ok {
			return strconv.FormatFloat(f, 'g', -1, 64), nil
		}
		b, err := json.Marshal(x)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
	return nil, fmt.Errorf("variables of this type cannot be bound")
}

func intRange(k Kind, bits int) (float64, float64) {
	if k == KindTime || bits <= 0 || bits >= 64 {
		return math.MinInt64, math.MaxInt64
	}
	// signedness is not known from the width alone; the IEC unsigned types
	// are rare in SCADA logic, so clamp to the signed range of the width
	half := math.Ldexp(1, bits-1)
	return -half, half - 1
}

func toFloat(x any) (float64, bool) {
	switch t := x.(type) {
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case int:
		return float64(t), true
	case int8:
		return float64(t), true
	case int16:
		return float64(t), true
	case int32:
		return float64(t), true
	case int64:
		return float64(t), true
	case uint:
		return float64(t), true
	case uint8:
		return float64(t), true
	case uint16:
		return float64(t), true
	case uint32:
		return float64(t), true
	case uint64:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	}
	return 0, false
}

// Published is a runtime value in the form realtimeData stores: the number
// (BOOL as 0/1, TIME in ms), its string form, and the JSON of a composite.
type Published struct {
	Value       float64
	ValueString string
	JSON        string // non-empty for a struct or array value
	IsBool      bool
}

// Publish renders a plain runtime value (from WriteOutputs or Read).
func Publish(x any) Published {
	switch t := x.(type) {
	case bool:
		if t {
			return Published{Value: 1, ValueString: "true", IsBool: true}
		}
		return Published{Value: 0, ValueString: "false", IsBool: true}
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		if err != nil {
			f = 0
		}
		return Published{Value: f, ValueString: t}
	case map[string]any, []any:
		b, _ := json.Marshal(t)
		return Published{ValueString: string(b), JSON: string(b)}
	}
	if f, ok := toFloat(x); ok {
		return Published{Value: f, ValueString: strconv.FormatFloat(f, 'g', -1, 64)}
	}
	b, _ := json.Marshal(x)
	return Published{ValueString: string(b), JSON: string(b)}
}
