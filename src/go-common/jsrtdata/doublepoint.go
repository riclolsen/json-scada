/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package jsrtdata

import (
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

// DoublePointState is the state of a double point a protocol server sends: 0
// intermediate, 1 off, 2 on, 3 faulty, as the source sent it (the point's
// doublePointState, written by the data processor). It is -1 when the value
// decides instead: the point has no such state, or the operator replaced the
// value, so the state the source sent before is not the point's any more. That
// is seen in substituted, or in an off/on state that is not the value's.
func DoublePointState(state *float64, value float64, substituted bool) int {
	if state == nil || substituted {
		return -1
	}
	switch s := int(*state); {
	case s < 0 || s > 3, s == 1 && value != 0, s == 2 && value == 0:
		return -1
	default:
		return s
	}
}

// DoublePointStateOf is DoublePointState of a realtimeData document.
func DoublePointStateOf(doc bson.M) int {
	if doc["doublePointState"] == nil {
		return -1
	}
	state := jsmongo.GetDouble(doc, "doublePointState", -1)
	return DoublePointState(&state, jsmongo.GetDouble(doc, "value", 0), jsmongo.GetBool(doc, "substituted", false))
}
