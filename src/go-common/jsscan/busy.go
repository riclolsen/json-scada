/*
 * Shared {json:scada} driver support library, in Go.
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

package jsscan

import (
	"cmp"
	"math"
	"slices"
	"sync"
	"time"
)

const (
	// busyPeriod is the time the writes of a point are counted over.
	busyPeriod = time.Minute
	// busyTop is how many points of a connection are reported.
	busyTop = 10
	// busyMin is the fewest writes in busyPeriod to be reported.
	busyMin = 6
)

// Busy is the traffic of one of the busiest points in the last full minute.
// Many writes with few changes are values sent again without need: a
// deadband or a slower scan solves that.
type Busy[K comparable] struct {
	Point   K
	Writes  int
	Changes int
}

type busyPoint struct {
	writes, changes int
	last            float64
}

// meter counts the values that leave the driver, per point.
type meter[K comparable] struct {
	mu     sync.Mutex
	points map[K]*busyPoint
	since  time.Time
	top    map[int][]Busy[K] // by connection
}

func (m *meter[K]) add(k K, value float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.points[k]
	if p == nil {
		if m.points == nil {
			m.points = map[K]*busyPoint{}
		}
		p = &busyPoint{last: math.NaN()}
		m.points[k] = p
	}
	p.writes++
	// NaN is no measurement: it neither is a change nor makes the next one
	if !math.IsNaN(value) && p.last != value {
		if !math.IsNaN(p.last) {
			p.changes++
		}
		p.last = value
	}
}

// busiest are the busiest points of a connection in the last full minute.
func (m *meter[K]) busiest(now time.Time, connection int, of func(K) int) []Busy[K] {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.since.IsZero() {
		m.since = now
	}
	if passed := now.Sub(m.since); passed >= busyPeriod {
		m.top = map[int][]Busy[K]{}
		for k, p := range m.points {
			writes := int(float64(p.writes) * float64(busyPeriod) / float64(passed))
			if writes >= busyMin {
				c := of(k)
				m.top[c] = append(m.top[c], Busy[K]{k, writes,
					int(float64(p.changes) * float64(busyPeriod) / float64(passed))})
			}
			p.writes, p.changes = 0, 0
		}
		for c, l := range m.top {
			slices.SortFunc(l, func(a, b Busy[K]) int { return cmp.Compare(b.Writes, a.Writes) })
			m.top[c] = slices.Clone(l[:min(len(l), busyTop)])
		}
		m.since = now
	}
	return m.top[connection]
}
