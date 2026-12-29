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
	"strings"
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

// retryPeriod is how often a child that was given up and a connection that
// could not be included are tried again, as the cause may have passed. The
// tests shorten it.
var retryPeriod = time.Minute

// collector keeps the child of a unit, from a goroutine of its own: stopping a
// child takes time.
type collector struct {
	m       *Manager
	u       *unit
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
	// bound are the connections the batches of the child are mapped and stored
	// with: those the file was made of, whatever is configured meanwhile.
	bound map[int]*connection
	// incomplete tells that a managed connection of the set was left out
	incomplete bool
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
	inForce  atomic.Pointer[map[int]*connection] // plan.bound, for the listener
}

// use puts the connections of a plan in force for a run.
func (c *collector) use(r *run, bound map[int]*connection) {
	r.inForce.Store(&bound)
	c.u.child.Store(&bound)
	c.m.changes.Add(1)
}

func (m *Manager) startCollector(owned context.Context, u *unit) *collector {
	ctx, cancel := context.WithCancelCause(owned)
	c := &collector{m: m, u: u, updates: make(chan update, 1), restore: make(chan *run, 1),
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
	// what current runs, with the latest mapping of its input; the run itself
	// is read by its supervisor and is not changed
	var latest plan
	var wanted *set     // the latest set given
	var incomplete bool // a part of wanted failed and does not run
	var restored bool   // current is the configuration before wanted
	end := func() {
		if current != nil {
			current.cancel(nil)
			<-current.done
			current = nil
		}
		c.u.child.Store(nil)
		c.m.changes.Add(1)
		c.u.childUp.Store(false)
	}
	defer end()
	// take runs a plan of wanted. again starts a child that was given up.
	take := func(next plan, again bool) {
		incomplete, restored = next.incomplete, false
		if current != nil && next.same(current.plan) && !(again && current.gaveUp.Load()) {
			// the same input, possibly mapped differently
			latest = next
			c.use(current, next.bound)
			c.u.setCandidateError("")
			return
		}
		if len(next.conns) == 0 {
			end()
			c.u.setCandidateError("")
			return
		}
		if len(next.conns) > 1 {
			if err := c.m.check(ctx, next, next.conns); err != nil {
				c.u.setCandidateError(err.Error())
				incomplete = true
				return // the running child stays
			}
		}
		var previous *plan
		if current != nil && !current.gaveUp.Load() {
			p := latest
			previous = &p
		}
		end()
		c.u.setCandidateError("")
		current, latest = c.start(ctx, next, previous), next
	}
	retry := time.NewTicker(retryPeriod)
	defer retry.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case u := <-c.updates:
			wanted = u.set
			next := c.candidate(ctx, wanted, plan{})
			if ctx.Err() != nil {
				return
			}
			take(next, u.retry)
		case <-retry.C:
			running := current != nil && !current.gaveUp.Load()
			known := plan{}
			if running {
				known = latest
				// a configuration that ended at startup is not tried over
				// the restored one: every try would interrupt it
				if restored || !incomplete {
					continue
				}
			} else if current == nil && !incomplete {
				continue
			}
			next := c.candidate(ctx, wanted, known)
			if ctx.Err() != nil {
				return
			}
			// what runs is not stopped for an error met while retrying
			if running && slices.ContainsFunc(current.conns, func(x config.Connection) bool {
				return wanted.runs(x.Number, c.u.key) && next.bound[x.Number] == nil
			}) {
				continue
			}
			take(next, true)
		case failed := <-c.restore:
			if failed != current {
				continue
			}
			end()
			incomplete = true // unless the previous configuration runs
			// what was revoked or became external meanwhile stays out
			live := c.m.running.Load()
			previous := *failed.previous
			previous.conns = slices.DeleteFunc(slices.Clone(previous.conns), func(x config.Connection) bool {
				return !live.runs(x.Number, c.u.key)
			})
			if len(previous.conns) == 0 {
				continue
			}
			if c.u.key == 0 { // the file of a single connection stays
				file, err := render.Config(previous.conns, c.u.address, previous.agents())
				if err != nil {
					c.u.setCandidateError(err.Error())
					continue
				}
				previous.file = file
			}
			previous.bound = maps.Clone(previous.bound)
			maps.DeleteFunc(previous.bound, func(n int, _ *connection) bool { return !live.runs(n, c.u.key) })
			c.u.setCandidateError("the new configuration ended at startup, the previous one was restored")
			current, latest = c.start(ctx, previous, nil), previous
			restored = true
		}
	}
}

// candidate is the plan of the connections of a set in this unit that telegraf
// accepts; the others are reported and left out. What did not change since
// known, a plan that runs, is not checked again.
func (c *collector) candidate(ctx context.Context, s *set, known plan) plan {
	var managed []*connection
	for _, x := range s.conns {
		if s.runs(x.cfg.Number, c.u.key) {
			managed = append(managed, x)
		}
	}
	if len(managed) == 0 {
		return plan{}
	}
	slices.SortFunc(managed, func(a, b *connection) int { return cmp.Compare(a.cfg.Number, b.cfg.Number) })
	if err := c.m.locate(); err != nil {
		// the external connections work without a telegraf here
		for _, x := range managed {
			x.fail(err)
		}
		return plan{incomplete: true}
	}
	next := plan{secrets: map[int]secret{}, bound: map[int]*connection{}}
	load := c.m.secretsFile(true)
	var single []byte
	for _, x := range managed {
		one := []config.Connection{x.cfg}
		file, sec, err := c.m.one(ctx, x.cfg, c.u.address, load)
		if err == nil && len(sec.env) > 0 {
			next.secrets[x.cfg.Number] = sec
		}
		single = file
		same := known.bound[x.cfg.Number] == x && maps.Equal(known.secrets[x.cfg.Number].env, sec.env)
		if err == nil && !same {
			err = c.m.check(ctx, plan{file: file, secrets: next.secrets}, one)
		}
		if err != nil {
			if ctx.Err() != nil {
				return plan{}
			}
			next.incomplete = true
			delete(next.secrets, x.cfg.Number)
			x.fail(err)
			continue
		}
		next.conns = append(next.conns, x.cfg)
		next.bound[x.cfg.Number] = x
	}
	if len(next.conns) == 0 {
		return plan{incomplete: true}
	}
	if c.u.key != 0 {
		next.file = single
		return next
	}
	file, err := render.Config(next.conns, c.u.address, next.agents())
	if err != nil {
		c.u.setCandidateError(err.Error())
		return plan{incomplete: true}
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
		if live.runs(x.Number, c.u.key) {
			live.conns[x.Number].fail(err)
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
	c.use(r, p.bound)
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
				route := gateway.Route{Connection: x, Token: token}
				if x.Options.Mode == config.Output {
					route.Export = m.export(x, &r.inForce)
				} else {
					route.Ingest = m.ingestChild(c.u.key, x.Number, &r.inForce)
				}
				routes = append(routes, route)
			}
			c.u.loopback.SetRoutes(routes)
			return l, nil
		},
		Log: func(line string) {
			if c.u.key == 0 {
				jslog.Log(jslog.LevelNoLog, "telegraf: %s", line)
				return
			}
			jslog.Log(jslog.LevelNoLog, "telegraf of connection %d: %s", c.u.key, line)
			// the errors of this process can only be of its connection
			if _, text, ok := strings.Cut(line, " E! "); ok {
				if x := (*r.inForce.Load())[c.u.key]; x != nil {
					x.reported(text)
				}
			}
		},
		State: func(running bool, restarts int, err error) {
			c.u.childUp.Store(running)
			c.u.restarts.Store(int64(restarts))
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
		c.u.childUp.Store(false)
		c.u.loopback.SetRoutes(nil)
		if err != nil && !errors.Is(err, context.Canceled) {
			r.gaveUp.Store(true)
			c.failures(r, err)
		}
	}()
	return r
}
