/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The values of the points listed in pointSuppressions (written by the
// alarm-analytics service or by an operator) leave the driver at most once per
// interval, and a point with its scan off is left out of the reads. See
// go-common/jsscan.

import (
	"math"
	"sync/atomic"
	"time"

	"modbus-go/internal/drv"
	"modbus-go/internal/mbcore"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ScanGate limits the points of one connection, known by their _id as a string.
// The drivers read their points again and again, so it holds no value: what was
// not written now is offered again after a later read.
type ScanGate struct {
	connection int
	gate       jsscan.Gate[string, struct{}]
	changed    atomic.Bool
}

// NewScanGate returns the gate of a connection.
func NewScanGate(connection float64) *ScanGate {
	g := &ScanGate{connection: int(connection)}
	g.gate.Returned = func(string, bool) { g.changed.Store(true) }
	return g
}

// Apply takes the points of the connection from the documents of the instance.
func (g *ScanGate) Apply(now time.Time, docs []bson.M) {
	entries := map[string]jsscan.Entry{}
	for _, d := range docs {
		en, ok := jsscan.EntryOf(d)
		if ok && jsmongo.GetInt(d, "protocolSourceConnectionNumber", 0) == g.connection {
			entries[drv.AnyString(d["_id"])] = en
		}
	}
	g.gate.Set(now, entries)
	g.changed.Store(true)
}

// Changed ends the entries that are over and reports, once, that the points
// with their scan off may be others. To be called before every poll cycle.
func (g *ScanGate) Changed(now time.Time) bool {
	g.gate.Flush(now, func(struct{}) {})
	return g.changed.Swap(false)
}

// Off reports whether the scan of a point is off.
func (g *ScanGate) Off(now time.Time, key string) bool { return g.gate.Off(now, key) }

// Has reports whether a point is suppressed.
func (g *ScanGate) Has(key string) bool { return g.gate.Has(key) }

// Pass reports whether a value read now is to be written. When not, the value
// of a later read is to be offered.
func (g *ScanGate) Pass(now time.Time, key string, value float64) bool {
	return g.gate.Poll(now, key, value)
}

// Reset lets the next value of the points that match pass at once: they were
// written as invalid.
func (g *ScanGate) Reset(match func(key string) bool) { g.gate.Drop(match) }

// AddStats adds the applied revision and the traffic of the points to the
// stats of the connection.
func (g *ScanGate) AddStats(st bson.M, l *jsscan.Loader) {
	jsscan.StatsOf(st, &g.gate, l, g.connection, func(string) int { return g.connection },
		func(k string) bson.M { return jsscan.KeyName(drv.JSNumber(k, true)) })
}

// number is the value as ScanGate counts its changes.
func number(v mbcore.Value, invalid bool) float64 {
	if invalid || v.Kind == mbcore.KindString {
		return math.NaN()
	}
	return v.Float()
}

// Scan implements ManagedConnection.
func (c *Connection) Scan() *ScanGate { return c.scan }

// limited reports whether a block has a point that is suppressed or whose last
// value was not written.
func (c *Connection) limited(b *Block) bool {
	if b.owed != nil {
		return true
	}
	for _, s := range b.Slices {
		if c.scan.Has(s.B.key) {
			return true
		}
	}
	return false
}

// fresh reports whether the data of a slice is not that of the last read.
func (b *Block) fresh(s Slice, raw []byte) bool {
	if len(b.lastRaw) != len(raw) {
		return true
	}
	if mbcore.IsBitArea(b.Area) {
		return bitOf(raw, s.RelStart) != bitOf(b.lastRaw, s.RelStart)
	}
	if s.B.Bit >= 0 {
		diff := registerWord(raw, s.RelStart, s.B.Asdu.Perm) ^ registerWord(b.lastRaw, s.RelStart, s.B.Asdu.Perm)
		return diff>>s.B.Bit&1 == 1
	}
	from, to := min(2*s.RelStart, len(raw)), min(2*(s.RelStart+s.B.Span), len(raw))
	return !bytesEqual(raw[from:to], b.lastRaw[from:to])
}

func bitOf(raw []byte, i int) int {
	if i>>3 >= len(raw) {
		return 0
	}
	return int(raw[i>>3]>>(i&7)) & 1
}
