/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The state and the program of a runtime. A runtime that is not in Run has
// values that are not current. A download or an online change closes all the
// handles and subscriptions: they are opened again, so that a tag never gets
// the value of another variable.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/otfabric/go-ads/adscodec"
	"github.com/otfabric/go-ads/client"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
)

// watchPeriod is how often the state and the revision are asked; tests change it.
var watchPeriod = 10 * time.Second

// running reports a runtime whose values are current. Before the state is
// known it counts as running.
func (r *runtime) running() bool {
	return r.state == "" || r.state == adscodec.StateRun.String()
}

// setState takes a state of the runtime and reports a change.
func (r *runtime) setState(st adscodec.State) bool {
	s := st.String()
	if s == r.state {
		return false
	}
	prev, was := r.state, r.running()
	r.state = s
	jslog.Log(jslog.LevelBasic, "%s: AMS port %d is in state %s", r.c.Cfg.Name, r.port, s)
	switch {
	case was && !r.running():
		r.notTopical()
	case !was && r.running():
		r.needGI = true
	}
	if prev != "" && was != r.running() {
		r.c.secState(r.s.e, r.port, s, prev)
	}
	r.report()
	return true
}

// notTopical publishes every tag of the runtime as not current.
func (r *runtime) notTopical() {
	seq := r.c.seq.Add(1)
	for _, it := range r.order {
		for _, b := range it.tags {
			r.c.pub.put(b, b.Asdu, stopped, cotSpontaneous, true, seq)
		}
	}
}

// checkSoon has the revision asked with the next poll.
func (r *runtime) checkSoon() { r.watchAt = time.Time{} }

// check asks the state and the revision when they are due, and the state
// with force.
func (r *runtime) check(ctx context.Context, force bool) error {
	due := !time.Now().Before(r.watchAt)
	if !due && !force {
		return nil
	}
	st, err := r.d.State(ctx)
	if err != nil {
		if returnCode(err) != 0 {
			r.s.answered.Store(true)
		}
		return err
	}
	r.s.answered.Store(true)
	r.setState(st.ADS)
	if r.stateSub == nil && !r.noStateSub && !r.c.muteOf(r.s.e).state && r.c.Cfg.Notifications && r.polled {
		sub, err := r.d.SubscribeState(ctx, func(s client.StateSample) {
			if !s.Unknown {
				r.post(event{state: s.State.ADS})
			}
		})
		switch {
		case err == nil:
			r.stateSub = sub
		case isTimeout(err):
			return r.unanswered("the subscription of the state", func(m *mute) { m.state = true })
		default:
			r.noStateSub = true // asked every watchPeriod only
		}
	}
	if !due {
		return nil
	}
	// The revision has to be known before handles are opened. Without
	// variables by name nothing waits for it, and a device can be slow to
	// answer: it is asked after the first poll.
	if !r.polled && !slices.ContainsFunc(r.order, func(it *item) bool { return !it.addr.Direct() }) {
		return nil
	}
	r.watchAt = time.Now().Add(watchPeriod)
	return r.checkRevision(ctx)
}

// errMute ends a session after a request that a device left unanswered: some
// answer nothing more on the connection. The next one does not send it.
var errMute = errors.New("a request was not answered")

// mute are the optional requests that the device of an endpoint does not
// answer.
type mute struct{ state, revision, info bool }

func (c *Connection) muteOf(e Endpoint) mute {
	c.sumMu.Lock()
	defer c.sumMu.Unlock()
	return c.mutes[e]
}

func (r *runtime) unanswered(what string, f func(*mute)) error {
	jslog.Log(jslog.LevelBasic, "%s: AMS port %d: %s is not answered, it is not asked again", r.c.Cfg.Name, r.port, what)
	r.c.sumMu.Lock()
	m := r.c.mutes[r.s.e]
	f(&m)
	r.c.mutes[r.s.e] = m
	r.c.sumMu.Unlock()
	return errMute
}

func (r *runtime) checkRevision(ctx context.Context) error {
	if r.c.muteOf(r.s.e).revision {
		r.noRevision = true
	}
	if r.noRevision {
		return nil
	}
	rev, err := r.d.Revision(ctx)
	switch code := returnCode(err); {
	case err == nil:
	case errors.Is(err, client.ErrProgramChanged):
		r.checkSoon() // it changed while it was asked
		return nil
	case code == adscodec.CodeServiceNotSupported || code == adscodec.CodeInvalidIndexGroup || code == adscodec.CodeInvalidAccess:
		r.noRevision = true
		jslog.Log(jslog.LevelBasic, "%s: AMS port %d has no symbol version: a change of the program is seen by its handles only", r.c.Cfg.Name, r.port)
		return nil
	case code != 0:
		return nil // asked again later
	case isTimeout(err) && !r.revisionKnown:
		// a change of the program is then seen by the handles only
		return r.unanswered("the symbol version", func(m *mute) { m.revision = true })
	default:
		return fmt.Errorf("reading the revision: %w", err)
	}
	before, known := r.revision, r.revisionKnown
	r.revision, r.revisionKnown = rev, true
	if known && rev != before {
		r.programChanged(ctx, before, rev)
	}
	return nil
}

// programChanged forgets all that is of the program that is no more.
func (r *runtime) programChanged(ctx context.Context, before, now client.Revision) {
	jslog.Log(jslog.LevelBasic, "%s: AMS port %d: the program of the PLC changed", r.c.Cfg.Name, r.port)
	r.c.stat(func(s *Stats) { s.ProgramChanges++ })
	r.c.secProgramChanged(r.s.e, r.port, before.String(), now.String())
	r.release(ctx, false)
	for _, it := range r.order {
		if !it.badName {
			it.refused = ""
		}
		it.retryAt, it.composite = time.Time{}, false
	}
	r.types, r.full, r.noTypes = nil, false, false
	r.noSubscribe = time.Time{}
	r.needGI, r.tagsDone = true, false
}
