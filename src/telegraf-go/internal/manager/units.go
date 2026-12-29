/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package manager

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"telegraf-go/internal/config"
	"telegraf-go/internal/gateway"
	"telegraf-go/internal/tagfeed"
)

// reportLife is how long an error that telegraf told counts for the state of
// an output, which has no answer of its own.
const reportLife = time.Minute

// unit is one telegraf process. The inputs of the catalog, which cannot end
// it, share the one with the key 0. Any other plugin may refuse to start or
// end the process, so its connection has a unit of its own, by its number.
type unit struct {
	key       int
	child     atomic.Pointer[map[int]*connection] // what the child collects with
	childUp   atomic.Bool
	restarts  atomic.Int64
	candidate atomic.Pointer[string] // why the latest configuration does not run

	loopback *gateway.Gateway
	address  string // of the loopback listener
	close    func()
}

// unitOf gives the unit with a key, or nil.
func (m *Manager) unitOf(key int) *unit {
	if key == 0 {
		return &m.unit
	}
	m.units.Lock()
	defer m.units.Unlock()
	return m.singles[key]
}

func (m *Manager) allUnits() []*unit {
	m.units.Lock()
	defer m.units.Unlock()
	return append(slices.Collect(maps.Values(m.singles)), &m.unit)
}

// openUnit makes the unit of a connection.
func (m *Manager) openUnit(key int) (*unit, error) {
	u := &unit{key: key}
	var err error
	if u.close, err = m.listenLoopback(u); err != nil {
		return nil, err
	}
	m.units.Lock()
	defer m.units.Unlock()
	if m.singles == nil {
		m.singles = map[int]*unit{}
	}
	m.singles[key] = u
	return u, nil
}

func (m *Manager) closeUnit(u *unit) {
	if u.key == 0 {
		return
	}
	m.units.Lock()
	delete(m.singles, u.key)
	m.units.Unlock()
	u.close()
}

// pluginOf is the plugin of a connection with a telegraf of its own.
func pluginOf(c config.Connection) (kind, name string) {
	if c.Options.Mode == config.Output {
		return "outputs", c.Options.Output.Plugin
	}
	return "inputs", c.Options.Input.Plugin
}

// export gives one run of telegraf the values of the tags of an output
// connection, all of them first.
func (m *Manager) export(c config.Connection, bound *atomic.Pointer[map[int]*connection]) func(context.Context) ([]byte, func(), error) {
	source := *c.Options.Source
	feed := tagfeed.New(m.db, source)
	var one sync.Mutex // telegraf may ask again while a slow reading goes on
	return func(ctx context.Context) ([]byte, func(), error) {
		one.Lock()
		defer one.Unlock()
		if m.own.held() == 0 || !m.running.Load().runs(c.Number, unitKey(c)) {
			return nil, nil, gateway.ErrUnavailable
		}
		x := (*bound.Load())[c.Number]
		if x == nil {
			return nil, nil, gateway.ErrGone
		}
		// another selection does not need another telegraf
		if now := *x.cfg.Options.Source; !reflect.DeepEqual(now, source) {
			source, feed = now, tagfeed.New(m.db, now)
		}
		begun := time.Now()
		body, count, commit, err := feed.Read(ctx, begun)
		if err != nil {
			x.fail(err)
			return nil, nil, err
		}
		return body, func() {
			commit()
			x.mu.Lock()
			defer x.mu.Unlock()
			x.received += int64(count)
			x.lastMetric, x.latency = time.Now(), time.Since(begun)
			if time.Since(x.lastReport) > reportLife {
				x.lastError = ""
			}
		}, nil
	}
}

// collectors are the running units of one ownership.
type collectors struct {
	m     *Manager
	owned context.Context
	list  map[int]*collector
}

func (m *Manager) startCollectors(owned context.Context) *collectors {
	return &collectors{m: m, owned: owned, list: map[int]*collector{0: m.startCollector(owned, &m.unit)}}
}

// update gives every unit the set to run, and opens those it needs. A unit
// without a connection left only ends its child.
func (cs *collectors) update(s *set, retry bool) {
	for n, x := range s.conns {
		key := unitKey(x.cfg)
		if !s.runs(n, key) || cs.list[key] != nil {
			continue
		}
		u, err := cs.m.openUnit(key)
		if err != nil {
			x.fail(err)
			continue
		}
		cs.list[key] = cs.m.startCollector(cs.owned, u)
	}
	for _, c := range cs.list {
		c.update(s, retry)
	}
}

// stop ends all children, letting them send what they hold, and waits.
func (cs *collectors) stop() {
	for _, c := range cs.list {
		c.cancel(nil)
	}
	for _, c := range cs.list {
		<-c.done
		cs.m.closeUnit(c.u)
	}
}
