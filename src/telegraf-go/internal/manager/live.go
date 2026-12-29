/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package manager

import (
	"errors"
	"reflect"
	"sync"
	"time"

	"telegraf-go/internal/config"
	"telegraf-go/internal/store"

	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// tally is what a connection did, kept over configuration changes.
type tally struct {
	mu           sync.Mutex
	lastMetric   time.Time
	lastWrite    time.Time
	lastError    string
	lastSender   string
	received     int64 // metrics
	rejected     int64 // fields that gave no sample
	coalesced    int64
	expired      int64
	authFailures int64
	latency      time.Duration
	lastReport   time.Time // of an error telegraf told
}

// connection is one connection as configured now. It does not change; a new
// configuration makes a new one with the same tally.
type connection struct {
	cfg   config.Connection
	store *store.Store
	*tally
}

func (c *connection) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if text := err.Error(); text != c.lastError {
		c.lastError = text
		jslog.Log(jslog.LevelNoLog, "Connection %d: %s", c.cfg.Number, text)
	}
}

// reported takes an error from the log of the telegraf of the connection,
// where it was written already.
func (c *connection) reported(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastError, c.lastReport = text, time.Now()
}

// set is the configuration in force. It is replaced, never changed.
type set struct {
	conns    map[int]*connection
	invalid  map[int]string // connections left out, by number
	listener *config.Listener
	revision float64 // configuration revision applied
}

// unitKey is the unit whose telegraf works for a connection.
func unitKey(c config.Connection) int {
	if c.Options.Own() {
		return c.Number
	}
	return 0
}

// runs says whether a connection is in the set and in the telegraf of a unit.
func (s *set) runs(number, unit int) bool {
	c := s.conns[number]
	return c != nil && c.cfg.Options.Child() && unitKey(c.cfg) == unit
}

// build makes the set of the connection documents. A connection that did not
// change keeps its store unless fresh.
func build(docs []bson.M, old *set, fresh bool, newStore func(config.Connection) *store.Store) *set {
	conns, listener, errs := config.ParseInstance(docs)
	s := &set{conns: map[int]*connection{}, invalid: map[int]string{}, listener: listener}
	for _, c := range conns {
		x := &connection{cfg: c}
		var before *connection
		if old != nil {
			before = old.conns[c.Number]
		}
		switch {
		case before == nil:
			x.tally = &tally{}
		case !fresh && reflect.DeepEqual(before.cfg, c):
			x.tally, x.store = before.tally, before.store
		default:
			x.tally = before.tally
		}
		if x.store == nil {
			x.store = newStore(c)
		}
		s.conns[c.Number] = x
	}
	for _, d := range docs {
		n, ok := config.Number(d["protocolConnectionNumber"])
		if enabled, _ := d["enabled"].(bool); !enabled || !ok || s.conns[n] != nil {
			continue
		}
		_, err := config.ParseConnection(d)
		if err == nil { // left out because of the others
			err = errors.Join(errs...)
		}
		s.invalid[n] = err.Error()
	}
	return s
}

// revoke takes from a set what the stored documents no longer allow, whether
// or not the change was applied: a connection that was disabled, deleted or
// moved leaves it, and a changed credential closes its route. Other pending
// changes stay pending. It returns nil when nothing is revoked.
func revoke(s *set, docs []bson.M) *set {
	byNumber := map[int]bson.M{}
	for _, d := range docs {
		if n, ok := config.Number(d["protocolConnectionNumber"]); ok {
			byNumber[n] = d
		}
	}
	out := *s
	out.conns = map[int]*connection{}
	changed := false
	for n, c := range s.conns {
		d := byNumber[n]
		if enabled, _ := d["enabled"].(bool); !enabled {
			jslog.Log(jslog.LevelNoLog, "Connection %d: disabled, moved or deleted, closing it", n)
			changed = true
			continue
		}
		user, _ := d["username"].(string)
		password, _ := d["password"].(string)
		if c.cfg.Options.Mode == config.External && c.cfg.Open() &&
			(user != c.cfg.Username || password != c.cfg.Password) {
			jslog.Log(jslog.LevelNoLog, "Connection %d: credential changed, closing the route until the configuration is applied", n)
			closed := *c
			closed.cfg.Username, closed.cfg.Password = "", ""
			c, changed = &closed, true
		}
		out.conns[n] = c
	}
	if !changed {
		return nil
	}
	return &out
}
