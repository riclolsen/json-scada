/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

import (
	"sort"

	"github.com/otfabric/go-s7comm/model"
)

// block is one read: a range of an area and the tags in it. Its start and size
// are in bytes, or in elements for timers and counters.
type block struct {
	area        model.Area
	db          int
	start, size int
	tags        []*binding
}

func (b *block) address() model.Address {
	return model.Address{Area: b.area, DBNumber: b.db, Start: b.start, Size: b.size}
}

// unit is the bytes of one element of the block.
func (b *block) unit() int {
	if b.area == model.AreaTimer || b.area == model.AreaCounter {
		return 2
	}
	return 1
}

// span is the size of a tag in the units of its area.
func (b *binding) span() int {
	if b.Addr.element() {
		return 1
	}
	return b.Type.Size()
}

// planReads joins tags of the same area and data block into one read when at
// most gap units lie between them and the read stays within maxBytes. The tags
// in alone get a read of their own.
func planReads(tags []*binding, gap, maxBytes int, alone map[string]bool) []*block {
	l := append([]*binding(nil), tags...)
	sort.SliceStable(l, func(i, j int) bool {
		a, b := l[i].Addr, l[j].Addr
		if a.Area != b.Area {
			return a.Area < b.Area
		}
		if a.DB != b.DB {
			return a.DB < b.DB
		}
		return a.Start < b.Start
	})
	var out []*block
	var cur *block // the one that may still grow
	for _, t := range l {
		a, n := t.Addr, t.span()
		if cur != nil && !alone[t.key] && cur.area == a.Area && cur.db == a.DB && a.Start <= cur.start+cur.size+gap {
			size := max(cur.start+cur.size, a.Start+n) - cur.start
			if size*cur.unit() <= maxBytes || size == cur.size {
				cur.size = size
				cur.tags = append(cur.tags, t)
				continue
			}
		}
		b := &block{area: a.Area, db: a.DB, start: a.Start, size: n, tags: []*binding{t}}
		out = append(out, b)
		if !alone[t.key] {
			cur = b
		}
	}
	return out
}

// raw is the part of the data of the block that belongs to one of its tags,
// nil when the answer was too short for it.
func (b *block) raw(t *binding, data []byte) []byte {
	from := (t.Addr.Start - b.start) * b.unit()
	to := from + t.span()*b.unit()
	if to > len(data) {
		return nil
	}
	return data[from:to]
}
