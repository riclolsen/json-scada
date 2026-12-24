/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

// Quality of a point as its source sent it, kept in realtimeData for the
// protocol servers (port in ../cs_data_processor/sourcequality.js, change
// both together).
//
// realtimeData.invalid is a summary: it is true for an invalid, not topical,
// overflowed or transient value and for a lost link. A server that forwards
// the point to another control centre needs to know which one it was, and
// the four states of a double point, which value and transient cannot tell
// apart.

package main

import (
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// noDoublePoint is the state of a point whose source did not send a double
// point.
const noDoublePoint = -1

// sourceQuality is the quality of one update. doublePoint is 0 intermediate,
// 1 off, 2 on, 3 faulty, in the sense of the point's value (kconv1 = -1
// swaps off and on), or noDoublePoint.
type sourceQuality struct {
	invalid, notTopical, substituted, blocked bool
	doublePoint                               int
}

// sourceQualityOf reads the source quality of the update sdu of the point fd.
// valueOk is false when the update has no usable value.
func sourceQualityOf(fd, sdu rawDoc, valueOk bool) sourceQuality {
	bit := func(key string) bool {
		b, ok := sdu.boolStrict(key)
		return ok && b
	}
	return sourceQuality{
		invalid:     bit("invalidAtSource") || !valueOk,
		notTopical:  bit("notTopicalAtSource"),
		substituted: bit("substitutedAtSource"),
		blocked:     bit("blockedAtSource"),
		doublePoint: doublePointStateOf(fd, sdu),
	}
}

func doublePointStateOf(fd, sdu rawDoc) int {
	if fd.str("type") != "digital" {
		return noDoublePoint
	}
	// a driver whose valueAtSource is already 0/1 (DNP3, IEC 61850)
	v, ok := sdu.num("doublePointAtSource")
	if !ok && strings.HasPrefix(sdu.str("asduAtSource"), "M_DP_") {
		// IEC 60870-5: valueAtSource is the state
		v, ok = sdu.num("valueAtSource")
	}
	if !ok || (v != 0 && v != 1 && v != 2 && v != 3) {
		return noDoublePoint
	}
	state := int(v)
	if k, ok := fd.num("kconv1"); ok && k == -1 && (state == 1 || state == 2) {
		state = 3 - state
	}
	return state
}

// changed reports whether the source quality differs from the one stored in
// the point. A point written before these fields existed counts as good, and
// its double point state is written with its next change.
func (q sourceQuality) changed(fd rawDoc) bool {
	stored := func(key string) bool {
		b, ok := fd.boolStrict(key)
		return ok && b
	}
	if q.invalid != stored("invalidAtSource") ||
		q.notTopical != stored("notTopicalAtSource") ||
		q.substituted != stored("substitutedAtSource") ||
		q.blocked != stored("blockedAtSource") {
		return true
	}
	old, ok := fd.num("doublePointState")
	return ok && float64(q.doublePoint) != old
}

// fields are the fields to write in the point. doublePointState is left out
// of a point that never had one.
func (q sourceQuality) fields(fd rawDoc) bson.D {
	d := bson.D{
		{Key: "invalidAtSource", Value: q.invalid},
		{Key: "notTopicalAtSource", Value: q.notTopical},
		{Key: "substitutedAtSource", Value: q.substituted},
		{Key: "blockedAtSource", Value: q.blocked},
	}
	if q.doublePoint != noDoublePoint {
		d = append(d, bson.E{Key: "doublePointState", Value: float64(q.doublePoint)})
	} else if fd.has("doublePointState") && !fd.isNull("doublePointState") {
		d = append(d, bson.E{Key: "doublePointState", Value: nil})
	}
	return d
}
