/*
 * IEC 60870-5-103 client driver for {json:scada} - COMTRADE writer
 * {json:scada} - Copyright (c) 2020 - 2026 - Ricardo L. Olsen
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

package files

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/riclolsen/go-iecp5/cs103"
)

// analogNames are the actual channels of IEC 103: name, phase, unit.
var analogNames = map[byte][3]string{
	cs103.ChannelIL1:  {"IL1", "A", "A"},
	cs103.ChannelIL2:  {"IL2", "B", "A"},
	cs103.ChannelIL3:  {"IL3", "C", "A"},
	cs103.ChannelIN:   {"IN", "N", "A"},
	cs103.ChannelVL1E: {"VL1E", "A", "V"},
	cs103.ChannelVL2E: {"VL2E", "B", "V"},
	cs103.ChannelVL3E: {"VL3E", "C", "V"},
	cs103.ChannelVEN:  {"VEN", "N", "V"},
}

// digital is a binary signal of a recording and its changes.
type digital struct {
	fun, inf byte
	tags     []cs103.DisturbanceTag
}

// recordingStart is when the first sample was taken. The device sends it
// without a date, which comes from the time in the list of recordings.
func recordingStart(d *cs103.Disturbance, listed time.Time) time.Time {
	if listed.IsZero() || d.Time.IsZero() {
		if d.Time.IsZero() {
			return listed
		}
		return d.Time
	}
	t := d.Time.UTC()
	best := listed
	for day := -1; day <= 1; day++ {
		l := listed.UTC().AddDate(0, 0, day)
		c := time.Date(l.Year(), l.Month(), l.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
		// two times of one recording are close, or the one with a date counts
		if off := c.Sub(listed).Abs(); off < 10*time.Minute && (best == listed || off < best.Sub(listed).Abs()) {
			best = c
		}
	}
	return best
}

// comtrade writes a recording as a COMTRADE 2013 single file (.cff) with
// binary data. Values are scaled to primary quantities; times are in UTC.
func comtrade(station string, addr byte, d *cs103.Disturbance, listed time.Time) []byte {
	samples := d.Samples
	for _, c := range d.Channels {
		samples = max(samples, len(c.Values))
	}

	var digitals []*digital
	for _, t := range d.Tags {
		i := slices.IndexFunc(digitals, func(x *digital) bool { return x.fun == t.Fun && x.inf == t.Inf })
		if i < 0 {
			i = len(digitals)
			digitals = append(digitals, &digital{fun: t.Fun, inf: t.Inf})
		}
		digitals[i].tags = append(digitals[i].tags, t)
	}
	slices.SortFunc(digitals, func(a, b *digital) int {
		return (int(a.fun)<<8 | int(a.inf)) - (int(b.fun)<<8 | int(b.inf))
	})
	for _, x := range digitals {
		slices.SortStableFunc(x.tags, func(a, b cs103.DisturbanceTag) int { return int(a.Position) - int(b.Position) })
	}

	num := func(v float64) string { return strconv.FormatFloat(v, 'g', 7, 64) }
	var b bytes.Buffer
	line := func(f ...string) { b.WriteString(strings.Join(f, ",") + "\r\n") }
	clean := strings.NewReplacer(",", " ", "\r", " ", "\n", " ")

	b.WriteString("--- file type: CFG ---\r\n")
	line(clean.Replace(station), fmt.Sprintf("IEC103-%d", addr), "2013")
	line(strconv.Itoa(len(d.Channels)+len(digitals)), fmt.Sprintf("%dA", len(d.Channels)), fmt.Sprintf("%dD", len(digitals)))
	for i, c := range d.Channels {
		n, ok := analogNames[c.Channel]
		if !ok {
			n = [3]string{fmt.Sprintf("ACC%d", c.Channel)}
		}
		// Factor gives primary quantities when the rated values are usable
		primary, secondary, side := float64(c.RatedPrimary), float64(c.RatedSecondary), "P"
		if !(primary > 0 && secondary > 0) {
			primary, secondary, side = 1, 1, "S"
		}
		line(strconv.Itoa(i+1), n[0], n[1], "", n[2], num(c.Factor()), "0", "0", "-32767", "32767",
			num(primary), num(secondary), side)
	}
	for i, x := range digitals {
		line(strconv.Itoa(i+1), fmt.Sprintf("FUN%d INF%d", x.fun, x.inf), "", "", "0")
	}
	line("") // the line frequency is not transmitted
	rate := 0.0
	if d.Interval > 0 {
		rate = float64(time.Second) / float64(d.Interval)
	}
	line("1")
	line(num(rate), strconv.Itoa(samples))
	const stamp = "02/01/2006,15:04:05.000000"
	start := recordingStart(d, listed)
	trigger := start
	if end := start.Add(time.Duration(samples) * d.Interval); listed.After(start) && !listed.After(end) {
		trigger = listed
	}
	line(start.UTC().Format(stamp))
	line(trigger.UTC().Format(stamp))
	line("BINARY")
	line("1")
	line("0", "0")
	line("F", "3") // time quality unknown, no leap second information

	groups := (len(digitals) + 15) / 16
	fmt.Fprintf(&b, "--- file type: INF ---\r\n--- file type: HDR ---\r\n")
	fmt.Fprintf(&b, "IEC 60870-5-103 device %d, function type %d, fault number %d, grid fault %d\r\n",
		addr, d.Fun, d.FaultNumber, d.GridFaults)
	fmt.Fprintf(&b, "--- file type: DAT BINARY: %d ---\r\n", samples*(8+2*len(d.Channels)+2*groups))

	state := make([]bool, len(digitals))
	next := make([]int, len(digitals))
	for i, x := range digitals {
		// before its first change a signal had the other state
		state[i] = x.tags[0].Position > 0 && x.tags[0].State != cs103.DPIOn
	}
	row := make([]byte, 0, 8+2*len(d.Channels)+2*groups)
	for s := range samples {
		row = binary.LittleEndian.AppendUint32(row[:0], uint32(s+1))
		row = binary.LittleEndian.AppendUint32(row, uint32(int64(s)*d.Interval.Microseconds()))
		for _, c := range d.Channels {
			v := int16(-32768) // COMTRADE for a missing value
			if s < len(c.Values) {
				v = max(c.Values[s], -32767)
			}
			row = binary.LittleEndian.AppendUint16(row, uint16(v))
		}
		words := make([]uint16, groups)
		for i, x := range digitals {
			for ; next[i] < len(x.tags) && int(x.tags[next[i]].Position) <= s; next[i]++ {
				state[i] = x.tags[next[i]].State == cs103.DPIOn
			}
			if state[i] {
				words[i/16] |= 1 << (i % 16)
			}
		}
		for _, w := range words {
			row = binary.LittleEndian.AppendUint16(row, w)
		}
		b.Write(row)
	}
	return b.Bytes()
}
