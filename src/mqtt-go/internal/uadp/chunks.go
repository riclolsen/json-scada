/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package uadp

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

// Limits of the messages that wait for their chunks.
const (
	maxPartial      = 100
	maxPartialBytes = 64 << 20
)

type partial struct {
	key   string
	seq   uint16
	total uint32
	size  uint32
	parts map[uint32][]byte // by offset
}

// Chunks puts together the messages that come in chunks. A writer has one at a
// time: a chunk of another one drops what is left of it.
type Chunks struct {
	list  []*partial // the oldest first
	bytes int
}

func (c *Chunks) drop(i int) {
	c.bytes -= int(c.list[i].size)
	c.list = slices.Delete(c.list, i, i+1)
}

// Add takes the chunk of m, which came from source. When it is the last one that
// was missing the message is complete, and done is true.
func (c *Chunks) Add(source string, m *Message) (done bool, err error) {
	defer guard(&err)
	k := m.Chunk
	if k.total == 0 || k.total > maxPartialBytes || len(k.data) == 0 || uint64(k.offset)+uint64(len(k.data)) > uint64(k.total) {
		return false, fmt.Errorf("invalid UADP chunk: %d bytes at %d of %d", len(k.data), k.offset, k.total)
	}
	key := fmt.Sprintf("%s\x00%s\x00%d\x00%d", source, m.Publisher, k.kind, k.writer)
	i := slices.IndexFunc(c.list, func(p *partial) bool { return p.key == key })
	if i >= 0 && (c.list[i].seq != k.seq || c.list[i].total != k.total) {
		c.drop(i)
		i = -1
	}
	if i < 0 {
		c.list = append(c.list, &partial{key: key, seq: k.seq, total: k.total, parts: map[uint32][]byte{}})
		i = len(c.list) - 1
	}
	p := c.list[i]
	if _, again := p.parts[k.offset]; again {
		return false, nil
	}
	p.parts[k.offset] = k.data
	p.size += uint32(len(k.data))
	c.bytes += len(k.data)
	if p.size < p.total {
		for len(c.list) > 1 && (len(c.list) > maxPartial || c.bytes > maxPartialBytes) {
			c.drop(0)
		}
		return false, nil
	}
	c.drop(i)
	whole := make([]byte, 0, p.total)
	for _, at := range slices.Sorted(maps.Keys(p.parts)) {
		if int(at) != len(whole) {
			return false, errors.New("UADP chunks that overlap")
		}
		whole = append(whole, p.parts[at]...)
	}
	m.Chunk = nil
	var writers []uint16
	if k.writer != 0 {
		writers = []uint16{k.writer}
	}
	return true, m.payload(k.kind, writers, whole)
}
