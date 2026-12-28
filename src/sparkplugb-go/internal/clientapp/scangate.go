/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The values of the points listed in pointSuppressions (written by the
// alarm-analytics service or by an operator) leave the driver at most once per
// interval, or not at all while the scan of the point is off. Sparkplug cannot
// ask an edge node to send less, so they are held here. See go-common/jsscan.

import (
	"time"

	"sparkplugb-go/internal/drv"

	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// applySuppressions takes the points of the connection from the documents of
// the instance.
func (c *Connection) applySuppressions(now time.Time, docs []bson.M) {
	entries := map[string]jsscan.Entry{}
	for _, d := range docs {
		en, ok := jsscan.EntryOf(d)
		if ok && jsmongo.GetDouble(d, "protocolSourceConnectionNumber", 0) == c.Cfg.ConnNumber {
			entries[drv.AnyString(d["_id"])] = en
		}
	}
	c.pub.gate.Set(now, entries)
}

// flushHeld queues the values whose interval ended.
func (p *publisher) flushHeld(now time.Time) {
	if p.gate.Len() == 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock() // before the locks of the gate, as in put
	p.gate.Flush(now, func(op Op) {
		op.Set["sourceDataUpdate"].(bson.M)["timeTag"] = jsmongo.Now()
		p.push(op)
	})
	// A point marked as not scanned gets its last value back: the edge node
	// sends nothing until it changes.
	for _, k := range p.returned {
		if l := p.last[k]; l != nil {
			p.push(p.op(l.b, l.v, cotInterrogate, ""))
		}
	}
	p.returned = nil
}

// dropHeld forgets the values held: they are older than what the points get
// next.
func (p *publisher) dropHeld() { p.gate.Drop(func(string) bool { return true }) }

// addScanStats adds the applied revision and the traffic of the points to the
// stats of the connection.
func (c *Connection) addScanStats(st bson.M, l *jsscan.Loader) {
	n := int(c.Cfg.ConnNumber)
	jsscan.StatsOf(st, &c.pub.gate, l, n, func(string) int { return n },
		func(k string) bson.M { return jsscan.KeyName(drv.JSNumber(k, true)) })
}
