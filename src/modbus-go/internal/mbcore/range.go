/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package mbcore

import (
	"fmt"
	"math"
)

// CheckWritable refuses a number a register type cannot hold. Encode wraps
// 64-bit integers, saturates BCD and turns a large float32 into infinity, which
// serves a read value but must not operate equipment.
func CheckWritable(t ValueType, x float64) error {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return &RangeError{fmt.Sprintf("value %s is not finite", JSNumberString(x))}
	}
	n := JSRound(x)
	ok := true
	switch t {
	case TypeUint16, TypeBitstring16:
		ok = n >= 0 && n <= math.MaxUint16
	case TypeInt16:
		ok = n >= math.MinInt16 && n <= math.MaxInt16
	case TypeUint32:
		ok = n >= 0 && n <= math.MaxUint32
	case TypeInt32:
		ok = n >= math.MinInt32 && n <= math.MaxInt32
	case TypeUint64:
		ok = n >= 0 && n < 1<<64
	case TypeInt64:
		ok = n >= -(1<<63) && n < 1<<63
	case TypeBcd16:
		ok = n >= 0 && n <= 9999
	case TypeBcd32:
		ok = n >= 0 && n <= 99999999
	case TypeFloat32:
		ok = math.Abs(x) <= math.MaxFloat32
	}
	if !ok {
		return &RangeError{fmt.Sprintf("value %s out of range for %s", JSNumberString(x), t)}
	}
	return nil
}
