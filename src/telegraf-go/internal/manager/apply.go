/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package manager

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"telegraf-go/internal/config"
	"telegraf-go/internal/mapping"
	"telegraf-go/internal/store"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmodel"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// The configuration follows the instance document, so that an edit made
// anywhere reaches the active node. configRequestedRevision asks for the
// stored configuration to be applied; a disabled, moved or deleted connection
// and a changed credential are enforced at once. An edit saved after the
// request waits for the next one, and holds that request back with it, since
// only the latest documents are stored. A takeover or a start loads what is
// stored.
const (
	followPeriod   = 5 * time.Second
	bindingsReload = time.Minute
)

// stored is the configuration in the database.
type stored struct {
	docs             []bson.M
	requested, saved float64
}

func (m *Manager) read(ctx context.Context, db *mongo.Database) (stored, error) {
	var s stored
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var err error
	s.docs, err = jsmongo.FindAll(ctx, db.Collection(jsmongo.ProtocolConnectionsCollectionName), bson.M{
		"protocolDriver":               mapping.DriverName,
		"protocolDriverInstanceNumber": m.instance,
	})
	if err != nil {
		return s, err
	}
	// the revisions last: an edit made during the read counts as saved
	var inst bson.M
	err = db.Collection(jsmongo.ProtocolDriverInstancesCollectionName).
		FindOne(ctx, jsmodel.InstanceFilter(mapping.DriverName, m.instance)).Decode(&inst)
	if err != nil {
		return s, fmt.Errorf("instance %d of %s: %w", m.instance, mapping.DriverName, err)
	}
	s.requested = jsmongo.GetDouble(inst, "configRequestedRevision", 0)
	s.saved = jsmongo.GetDouble(inst, "configSavedRevision", 0)
	return s, nil
}

// follower is the state of the goroutine that owns the configuration.
type follower struct {
	m         *Manager
	db        *mongo.Database
	requested float64 // revision asked for when the set was built
	epoch     uint64  // ownership the collector runs under
	collector *collectors
	deferred  float64         // saved revision that holds a request back
	timeouts  map[int]float64 // point timeouts written, by connection
}

// syncTimeouts gives the points of the connections that collect their
// configured timeout, once for each value of it.
func (f *follower) syncTimeouts(ctx context.Context) {
	for n, c := range f.m.collecting() {
		ms := float64(c.cfg.Options.Limits.StaleAfterMs)
		if f.timeouts[n] == ms {
			continue
		}
		if err := c.store.SyncTimeout(ctx); err != nil {
			if ctx.Err() == nil {
				c.fail(fmt.Errorf("point timeouts not written: %w", err))
			}
			continue
		}
		if f.timeouts == nil {
			f.timeouts = map[int]float64{}
		}
		f.timeouts[n] = ms
	}
}

// apply loads the stored configuration. active loads the points and, unless
// the ownership is new, takes a new generation.
func (f *follower) apply(ctx context.Context, s stored, active, fresh bool) error {
	m := f.m
	next := build(s.docs, m.running.Load(), fresh, func(c config.Connection) *store.Store {
		return store.New(f.db, c)
	})
	next.revision = max(s.requested, s.saved)
	if active {
		old := m.running.Load()
		for n, c := range next.conns {
			if !fresh && old != nil && old.conns[n] != nil && old.conns[n].store == c.store {
				continue
			}
			if err := c.store.Load(ctx); err != nil {
				return fmt.Errorf("points of connection %d not read: %w", n, err)
			}
		}
		if !fresh {
			if err := m.own.acquire(ctx); err != nil {
				return fmt.Errorf("no new generation: %w", err)
			}
		}
	}
	for n, e := range next.invalid {
		jslog.Log(jslog.LevelNoLog, "Config - Connection %d left out: %s", n, e)
	}
	for _, n := range slices.Sorted(maps.Keys(next.conns)) {
		c := next.conns[n]
		jslog.Log(jslog.LevelNoLog, "Config - Connection %d %q: %s", n, c.cfg.Name, c.cfg.Options.Mode)
		if c.cfg.Options.Mode == config.External && !c.cfg.Open() {
			jslog.Log(jslog.LevelNoLog, "Config - Connection %d: the route stays closed without a user name and password", n)
		}
	}
	f.requested = s.requested
	m.publish(next)
	return nil
}

// follow runs until ctx ends.
func (f *follower) follow(ctx context.Context) {
	m := f.m
	tick := time.NewTicker(followPeriod)
	defer tick.Stop()
	flush := time.NewTicker(jsscan.FlushPeriod)
	defer flush.Stop()
	reload := time.NewTicker(bindingsReload)
	defer reload.Stop()

	stop := func() {
		if f.collector != nil {
			f.collector.stop()
			f.collector = nil
		}
		f.epoch = 0
		f.timeouts = nil
	}
	// session brings the collector in step with the ownership
	session := func() {
		owned, epoch := m.own.period()
		if epoch != f.epoch {
			stop()
		}
		if epoch == 0 || epoch == f.epoch {
			return
		}
		s, err := m.read(ctx, f.db)
		if err == nil {
			err = f.apply(ctx, s, true, true)
		}
		if err != nil {
			jslog.Log(jslog.LevelNoLog, "Configuration not loaded: %v", err)
			return // tried again at the next tick
		}
		f.epoch = epoch
		m.readyEpoch.Store(epoch)
		f.collector = f.m.startCollectors(owned)
		f.collector.update(m.running.Load(), false)
	}

	for {
		select {
		case <-ctx.Done():
			// the child is stopped while its last batches are still taken
			stop()
			return
		case <-m.own.changed:
			session()
		case <-tick.C:
			session()
			f.changes(ctx)
			if f.epoch != 0 && m.own.held() != 0 {
				f.syncTimeouts(ctx)
			}
		case <-flush.C:
			if g := m.own.held(); g != 0 && f.epoch != 0 {
				for _, c := range m.collecting() {
					if err := c.store.Flush(ctx, float64(g)); err != nil {
						c.fail(fmt.Errorf("held values not written: %w", err))
					}
				}
			}
		case <-reload.C:
			if f.epoch != 0 {
				for _, c := range m.collecting() {
					if err := c.store.Load(ctx); err != nil && ctx.Err() == nil {
						c.fail(fmt.Errorf("points not read: %w", err))
					}
				}
				if f.collector != nil && m.secretsChanged() {
					f.collector.update(m.running.Load(), true)
				}
			}
		}
	}
}

// changes applies what was asked for and enforces what was revoked.
func (f *follower) changes(ctx context.Context) {
	m := f.m
	s, err := m.read(ctx, f.db)
	if err != nil {
		if ctx.Err() == nil {
			jslog.Log(jslog.LevelDetailed, "Configuration not read: %v", err)
		}
		return
	}
	active := f.epoch != 0
	if s.requested != f.requested && s.saved > s.requested {
		if s.saved != f.deferred {
			f.deferred = s.saved
			jslog.Log(jslog.LevelNoLog, "Config - Revision %v not applied: changes were saved after it (revision %v), apply again",
				s.requested, s.saved)
		}
	} else if s.requested != f.requested {
		jslog.Log(jslog.LevelNoLog, "Config - Applying revision %v", s.requested)
		if err := f.apply(ctx, s, active, false); err != nil {
			m.setCandidateError(err.Error())
			jslog.Log(jslog.LevelNoLog, "Config - Not applied: %v", err)
			return
		}
		if f.collector != nil {
			f.collector.update(m.running.Load(), true)
		}
		return
	}
	if next := revoke(m.running.Load(), s.docs); next != nil {
		m.publish(next)
		if f.collector != nil {
			f.collector.update(next, false)
		}
	}
	m.retryListener()
}
