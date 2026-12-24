/*
 * DNP3 Outstation Server Protocol driver for {json:scada}, in Go.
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

// A realtimeData document into an outstation database update. Port of
// ConvertValue().

package serverapp

import (
	"math"
	"time"

	"dnp3-go/internal/dnp3util"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsrtdata"

	dnp3 "github.com/dscsystems/go-dnp3"
	"github.com/dscsystems/go-dnp3/outstation"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// timestampFor derives the DNP3 timestamp of a measurement.
//
// The source timestamp is preferred; without one the server's own is used and
// the reading is marked unsynchronised. The C++ server marks that case INVALID,
// but dnp3.TimestampInvalid discards the time entirely, and a measurement with
// no time at all is worse for a master than one honestly labelled unsynchronised
// (deviation D15).
func timestampFor(doc bson.M, dest Destination, connHoursShift float64) dnp3.Timestamp {
	shift := time.Duration((dest.HoursShift + connHoursShift) * float64(time.Hour))

	if ms := jsmongo.GetDateMs(doc, "timeTagAtSource", 0); ms != 0 {
		t := time.UnixMilli(ms).Add(shift)
		if jsmongo.GetBool(doc, "timeTagAtSourceOk", false) {
			return dnp3.Now(t)
		}
		return dnp3.Unsynchronized(t)
	}

	ms := jsmongo.GetDateMs(doc, "timeTag", 0)
	if ms == 0 {
		ms = time.Now().UnixMilli()
	}
	return dnp3.Unsynchronized(time.UnixMilli(ms).Add(shift))
}

// tagQuality reads the quality flags of a tag.
func tagQuality(doc bson.M) dnp3util.TagQuality {
	return dnp3util.TagQuality{
		Invalid:     jsmongo.GetBool(doc, "invalid", false),
		Transient:   jsmongo.GetBool(doc, "transient", false),
		Substituted: jsmongo.GetBool(doc, "substituted", false),
		Overflow:    jsmongo.GetBool(doc, "overflow", false),
	}
}

// sourceFlags gives the flags a master gets: the quality the source sent, kept
// in the point by the data processor (invalidAtSource, notTopicalAtSource,
// substitutedAtSource, blockedAtSource, doublePointState), plus what JSON-SCADA
// itself knows. IEC to DNP3: IV clears ONLINE, NT sets COMM_LOST, SB from the
// source sets REMOTE_FORCED and a substitution here LOCAL_FORCED, OV sets the
// over-range bit. DNP3 has no blocked flag. A point marked invalid for no
// reason the source gave (link lost, stale) gets COMM_LOST. A point without
// these fields, and a value substituted by the operator, get the flags of the
// tag itself: ok is false for them.
func sourceFlags(doc bson.M, countsTransient bool, overflowBit dnp3.Flags) (f dnp3.Flags, dpState int, ok bool) {
	dpState = jsrtdata.DoublePointStateOf(doc)
	if _, has := doc["invalidAtSource"]; !has || jsmongo.GetBool(doc, "substituted", false) {
		return tagQuality(doc).Flags(countsTransient, overflowBit), dpState, false
	}
	iv := jsmongo.GetBool(doc, "invalidAtSource", false)
	nt := jsmongo.GetBool(doc, "notTopicalAtSource", false)
	ov := jsmongo.GetBool(doc, "overflow", false)
	explained := iv || nt || ov || jsmongo.GetBool(doc, "transient", false) || dpState == 0 || dpState == 3
	if jsmongo.GetBool(doc, "invalid", false) && !explained {
		nt = true
	}
	if !iv {
		f |= dnp3.Online
	}
	if nt {
		f |= dnp3.CommLost
	}
	if jsmongo.GetBool(doc, "substitutedAtSource", false) {
		f |= dnp3.RemoteForced
	}
	if ov && overflowBit != 0 {
		f |= overflowBit
	}
	return f, dpState, true
}

// scaled applies the destination's conversion factors.
func scaled(v float64, dest Destination) float64 {
	if dest.KConv1 != 1.0 || dest.KConv2 != 0.0 {
		return v*dest.KConv1 + dest.KConv2
	}
	return v
}

// ApplyValue writes one tag to one destination of the outstation database.
//
// It is called inside Session.Update, so every destination touched by one
// change event lands in a single atomic update and a master cannot read a torn
// set.
func ApplyValue(db *outstation.Database, doc bson.M, dest Destination, conn *Connection) {
	if !dest.ValidAddress() {
		return // reported at load by reportInvalidAddresses
	}
	ts := timestampFor(doc, dest, conn.HoursShift)
	q := tagQuality(doc)
	flags := func(countsTransient bool, overflowBit dnp3.Flags) dnp3.Flags {
		f, _, _ := sourceFlags(doc, countsTransient, overflowBit)
		return f
	}
	_, dpState, fromSource := sourceFlags(doc, false, 0)
	index := uint16(dest.ObjectAddress)
	fam := familyOf(dest.CommonAddress)

	logIt := func(value any) {
		jslog.Log(jslog.LevelDetailed, "Updating tag: %s %s Address: %d Group: %d Value: %v",
			jsmongo.FormatID(jsmongo.GetDouble(doc, "_id", 0)),
			jsmongo.GetString(doc, "tag", ""),
			dest.ObjectAddress, dest.CommonAddress, value)
	}

	switch fam {
	case famBinary:
		v := boolValue(doc, dest)
		f := flags(true, 0)
		if fromSource && (dpState == 0 || dpState == 3) {
			f &^= dnp3.Online // a single bit cannot carry intermediate or faulty
		}
		db.UpdateBinary(index, dnp3.Binary{
			Value: v, Flags: f, Time: ts,
		})
		logIt(v)

	case famDoubleBit:
		v := boolValue(doc, dest)
		state := dnp3.DoubleBitDeterminedOff
		switch {
		case q.Transient && v:
			state = dnp3.DoubleBitIndeterminate
		case q.Transient:
			state = dnp3.DoubleBitIntermediate
		case v:
			state = dnp3.DoubleBitDeterminedOn
		}
		if fromSource && dpState >= 0 {
			// the state as the source sent it (DNP3 numbers it as IEC)
			st := dpState
			if dest.KConv1 == -1.0 && (st == 1 || st == 2) {
				st = 3 - st
			}
			state = dnp3.DoubleBit(st)
		}
		// parity: a double-bit point expresses movement in its value, so the
		// transient flag does not make it comm-lost.
		db.UpdateDoubleBit(index, dnp3.DoubleBitBinary{
			Value: state, Flags: flags(false, 0), Time: ts,
		})
		logIt(v)

	case famCounter:
		v := scaled(jsmongo.GetDouble(doc, "value", 0), dest)
		c, clamped := counterValue(v)
		db.UpdateCounter(index, dnp3.Counter{
			Value: c, Flags: counterFlags(flags(true, dnp3.Rollover), clamped), Time: ts,
		})
		logIt(v)

	case famFrozenCounter:
		// The C++ server falls through into the counter branch here, writing a
		// frozen counter into the counter array. The Go database keeps the two
		// families apart, so the point is written where it was sized
		// (deviation D16).
		v := scaled(jsmongo.GetDouble(doc, "value", 0), dest)
		c, clamped := counterValue(v)
		db.UpdateFrozenCounter(index, dnp3.FrozenCounter{
			Value: c, Flags: counterFlags(flags(true, dnp3.Rollover), clamped), Time: ts,
		})
		logIt(v)

	case famBinaryOutputStatus:
		v := boolValue(doc, dest)
		db.UpdateBinaryOutputStatus(index, dnp3.BinaryOutputStatus{
			Value: v, Flags: flags(true, 0), Time: ts,
		})
		logIt(v)

	case famAnalogOutputStatus:
		v := scaled(jsmongo.GetDouble(doc, "value", 0), dest)
		db.UpdateAnalogOutputStatus(index, dnp3.AnalogOutputStatus{
			Value: v, Flags: flags(true, dnp3.OverRange), Time: ts,
		})
		logIt(v)

	case famOctetString, famTimeAndInterval:
		// Not distributed. The C++ server has both branches commented out, and
		// go-dnp3's database has no time-and-interval family at all
		// (gap F1, deviation D6). Reported once per point at load, not here,
		// so a fast-changing tag cannot flood the log.

	default: // famAnalog
		v := scaled(jsmongo.GetDouble(doc, "value", 0), dest)
		db.UpdateAnalog(index, dnp3.Analog{
			Value: v, Flags: flags(true, dnp3.OverRange), Time: ts,
		})
		logIt(v)
	}
}

// counterValue converts a tag value to the 32-bit unsigned count a counter
// carries. A value that does not fit — negative, NaN, or past 2^32-1 — is
// clamped rather than converted: a plain conversion wraps (-1 would become
// 4294967295, 2^32+5 would become 5), which a master would read as a real
// count. clamped says the value was not representable.
func counterValue(v float64) (uint32, bool) {
	switch {
	case math.IsNaN(v):
		return 0, true
	case v < 0:
		return 0, true
	case v > math.MaxUint32:
		return math.MaxUint32, true
	}
	return uint32(v), false
}

// counterFlags adds DISCONTINUITY to a clamped counter: its value can no longer
// be compared with the previous one, which is what the flag says.
func counterFlags(f dnp3.Flags, clamped bool) dnp3.Flags {
	if clamped {
		f |= dnp3.Discontinuity
	}
	return f
}

// boolValue reads a digital tag's value, inverted when the destination asks
// for it.
func boolValue(doc bson.M, dest Destination) bool {
	v := jsmongo.GetBool(doc, "value", false)
	if dest.KConv1 == -1.0 {
		return !v
	}
	return v
}
