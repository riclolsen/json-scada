/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package manager

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"maps"
	"os"
	"slices"
	"sync/atomic"
	"time"

	"telegraf-go/internal/child"
	"telegraf-go/internal/config"
	"telegraf-go/internal/gateway"
	"telegraf-go/internal/render"
	"telegraf-go/internal/secrets"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
)

// startupWindow is how soon the end of a new child counts as a failure of its
// configuration.
const startupWindow = 10 * time.Second

// collector keeps the child that collects for the managed connections, from a
// goroutine of its own: stopping a child takes time.
type collector struct {
	m       *Manager
	updates chan update // holds the latest only
	restore chan *run
	cancel  context.CancelCauseFunc
	done    chan struct{}
}

type update struct {
	set   *set
	retry bool // start again a child that was given up
}

// plan is what a child runs: the connections, the configuration rendered for
// them and the secrets it refers to.
type plan struct {
	conns   []config.Connection
	file    []byte
	secrets map[int]secret // by connection number
}

// secret is what of a connection comes from the host: its values by the
// environment variable, what is removed from logs, and of an SNMP input the
// agent.
type secret struct {
	env    map[string]string
	redact []string
	snmp   *secrets.SNMPAgent
}

func (p plan) same(q plan) bool {
	return bytes.Equal(p.file, q.file) && maps.EqualFunc(p.secrets, q.secrets,
		func(a, b secret) bool { return maps.Equal(a.env, b.env) })
}

// env is the environment of the secrets of the plan and what to redact.
func (p plan) env(conns []config.Connection) (env, redact []string) {
	for _, c := range conns {
		if s, ok := p.secrets[c.Number]; ok {
			for _, name := range slices.Sorted(maps.Keys(s.env)) {
				env = append(env, name+"="+s.env[name])
			}
			redact = append(redact, s.redact...)
		}
	}
	return env, redact
}

// agents are the SNMP agents of the plan, which the renderer needs.
func (p plan) agents() map[int]secrets.SNMPAgent {
	out := map[int]secrets.SNMPAgent{}
	for n, s := range p.secrets {
		if s.snmp != nil {
			out[n] = *s.snmp
		}
	}
	return out
}

// run is one child configuration being run.
type run struct {
	plan
	previous *plan // to go back to if this one fails at once
	cancel   context.CancelCauseFunc
	done     chan struct{}
	gaveUp   atomic.Bool
}

func (m *Manager) startCollector(owned context.Context) *collector {
	ctx, cancel := context.WithCancelCause(owned)
	c := &collector{m: m, updates: make(chan update, 1), restore: make(chan *run, 1),
		cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(c.done)
		c.loop(ctx)
	}()
	return c
}

// stop ends the child, letting it send what it holds while its batches are
// still taken, and waits.
func (c *collector) stop() {
	c.cancel(nil)
	<-c.done
}

// update gives the collector the set to run. It does not block.
func (c *collector) update(s *set, retry bool) {
	select {
	case old := <-c.updates:
		retry = retry || old.retry
	default:
	}
	c.updates <- update{s, retry}
}

func (c *collector) loop(ctx context.Context) {
	var current *run
	end := func() {
		if current != nil {
			current.cancel(nil)
			<-current.done
			current = nil
		}
		c.m.childUp.Store(false)
	}
	defer end()
	for {
		select {
		case <-ctx.Done():
			return
		case u := <-c.updates:
			next := c.candidate(ctx, u.set)
			if ctx.Err() != nil {
				return
			}
			if current != nil && next.same(current.plan) && !(u.retry && current.gaveUp.Load()) {
				c.m.setCandidateError("")
				continue // the input of the child did not change
			}
			if len(next.conns) == 0 {
				end()
				c.m.setCandidateError("")
				continue
			}
			if len(next.conns) > 1 {
				if err := c.m.check(ctx, next, next.conns); err != nil {
					c.m.setCandidateError(err.Error())
					continue // the running child stays
				}
			}
			var previous *plan
			if current != nil && !current.gaveUp.Load() {
				previous = &current.plan
			}
			end()
			c.m.setCandidateError("")
			current = c.start(ctx, next, previous)
		case failed := <-c.restore:
			if failed != current {
				continue
			}
			end()
			// what was revoked meanwhile stays out
			live := c.m.running.Load()
			previous := *failed.previous
			previous.conns = slices.DeleteFunc(slices.Clone(previous.conns), func(x config.Connection) bool {
				return live.conns[x.Number] == nil
			})
			if len(previous.conns) == 0 {
				continue
			}
			file, err := render.Config(previous.conns, c.m.address, previous.agents())
			if err != nil {
				c.m.setCandidateError(err.Error())
				continue
			}
			previous.file = file
			c.m.setCandidateError("the new configuration ended at startup, the previous one was restored")
			current = c.start(ctx, previous, nil)
		}
	}
}

// candidate is the plan of the managed connections of a set that telegraf
// accepts; the others are reported and left out.
func (c *collector) candidate(ctx context.Context, s *set) plan {
	none := plan{}
	var managed []*connection
	for _, x := range s.conns {
		if x.cfg.Options.Mode == config.Managed {
			managed = append(managed, x)
		}
	}
	if len(managed) == 0 {
		return none
	}
	slices.SortFunc(managed, func(a, b *connection) int { return cmp.Compare(a.cfg.Number, b.cfg.Number) })
	if err := c.m.locate(); err != nil {
		// the external connections work without a telegraf here
		for _, x := range managed {
			x.fail(err)
		}
		return none
	}
	next := plan{secrets: map[int]secret{}}
	resolve := c.m.secretResolver(true)
	for _, x := range managed {
		one := []config.Connection{x.cfg}
		sec, needed, err := resolve(x.cfg)
		if needed && err == nil {
			next.secrets[x.cfg.Number] = sec
		}
		var file []byte
		if err == nil {
			file, err = render.Config(one, c.m.address, next.agents())
		}
		if err == nil {
			err = c.m.check(ctx, plan{file: file, secrets: next.secrets}, one)
		}
		if err != nil {
			if ctx.Err() != nil {
				return none
			}
			delete(next.secrets, x.cfg.Number)
			x.fail(err)
			continue
		}
		next.conns = append(next.conns, x.cfg)
	}
	if len(next.conns) == 0 {
		return none
	}
	file, err := render.Config(next.conns, c.m.address, next.agents())
	if err != nil {
		c.m.setCandidateError(err.Error())
		return none
	}
	next.file = file
	return next
}

// check has telegraf validate the configuration of the connections of a plan.
func (m *Manager) check(ctx context.Context, p plan, conns []config.Connection) error {
	files, err := child.WriteConfig(m.stateDir, p.file)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(files.Dir) }()
	env, redact := p.env(conns)
	for _, c := range conns {
		env = append(env, render.TokenEnv(c.Number)+"="+rand.Text())
	}
	if err := child.Check(ctx, m.binary, files.Config, env); err != nil {
		return errors.New("configuration refused: " + child.Redactor(redact).Replace(err.Error()))
	}
	return nil
}

// failures reports an error on the connections of a run.
func (c *collector) failures(r *run, err error) {
	live := c.m.running.Load()
	for _, x := range r.conns {
		if y := live.conns[x.Number]; y != nil {
			y.fail(err)
		}
	}
}

// start runs a child until it is cancelled or given up.
func (c *collector) start(ctx context.Context, p plan, previous *plan) *run {
	ctx, cancel := context.WithCancelCause(ctx)
	r := &run{plan: p, previous: previous, cancel: cancel, done: make(chan struct{})}
	conns, file := p.conns, p.file
	m := c.m
	begun := time.Now()
	sup := child.Supervisor{
		Binary:   m.binary,
		StateDir: m.stateDir,
		Prepare: func() (child.Launch, error) {
			l := child.Launch{Config: file}
			l.Env, l.Secret = p.env(conns)
			var routes []gateway.Route
			for _, x := range conns {
				token := rand.Text()
				l.Env = append(l.Env, render.TokenEnv(x.Number)+"="+token)
				l.Secret = append(l.Secret, token)
				routes = append(routes, gateway.Route{Connection: x, Token: token, Ingest: m.ingest(x.Number)})
			}
			m.loopback.SetRoutes(routes)
			return l, nil
		},
		Log: func(line string) { jslog.Log(jslog.LevelNoLog, "telegraf: %s", line) },
		State: func(running bool, restarts int, err error) {
			m.childUp.Store(running)
			m.restarts.Store(int64(restarts))
			if running || err == nil {
				return
			}
			c.failures(r, err)
			if r.previous != nil && restarts == 0 && time.Since(begun) < startupWindow {
				select {
				case c.restore <- r:
				default:
				}
			}
		},
	}
	go func() {
		defer close(r.done)
		defer cancel(nil)
		err := sup.Run(ctx)
		m.childUp.Store(false)
		m.loopback.SetRoutes(nil)
		if err != nil && !errors.Is(err, context.Canceled) {
			r.gaveUp.Store(true)
			c.failures(r, err)
		}
	}()
	return r
}
