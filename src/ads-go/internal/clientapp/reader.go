/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Reading: one poller for each AMS port of a session. Symbols are read by
// handle and never by a stored index group and offset: after a change of the
// program an old address can belong to another variable, while an old handle
// is refused.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/otfabric/go-ads/adscodec"
	"github.com/otfabric/go-ads/client"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
)

const (
	// sumItems and sumBytes are the most variables and bytes of one request.
	sumItems = 500
	sumBytes = 64 * 1024
	// missingRetry is how often an AMS port without a runtime is asked again.
	missingRetry = 30 * time.Second
)

// item is a variable of the PLC, read once for all its tags.
type item struct {
	addr    Address
	size    int // of a direct address: the largest of its tags
	tags    []*binding
	handle  *client.Handle
	sym     adscodec.Symbol
	refused string // why the PLC does not let read it
	badName bool   // the name cannot be sent: refused for good

	watch     *watch    // its subscription, or nil: it is polled
	retryAt   time.Time // of a refused subscription
	composite bool      // a structure or an array: always polled
	reread    bool      // samples were lost
}

// runtime polls the variables of one AMS port.
type runtime struct {
	s    *session
	c    *Connection
	port uint16
	d    *client.Device

	version uint64 // of the bindings the items are of
	synced  bool
	items   map[string]*item
	order   []*item

	types    *adscodec.Types // elementary only until a variable needs more
	full     bool            // types is the table of the device
	noTypes  bool            // the device did not give its table
	state    string
	problems map[string]string // of the refused tags, by binding key

	inbox       inbox
	noSubscribe time.Time // no subscriptions before
	rereadAll   bool      // samples were lost
	needGI      bool

	watchAt       time.Time // of the next check of state and revision
	stateSub      *client.Subscription
	noStateSub    bool
	noRevision    bool // the device has no symbol version
	revision      client.Revision
	revisionKnown bool

	tagsDone   bool           // the automatic tags of this program are made
	tagsRetry  atomic.Bool    // their creation failed
	background sync.WaitGroup // the creation of tags
	identified bool
	polled     bool // the variables have been read once

	retire <-chan struct{} // closed when no tag is of this port any more
}

func (s *session) newRuntime(port uint16) *runtime {
	return &runtime{s: s, c: s.c, port: port, d: s.device(port), items: map[string]*item{}, problems: map[string]string{},
		inbox: inbox{signal: make(chan struct{}, 1)}}
}

// run polls until the session ends. The error is why it must end.
func (r *runtime) run(ctx context.Context) error {
	var lastGI time.Time
	var seen uint64
	missing := false
	defer r.background.Wait()
	for ctx.Err() == nil {
		gen, wake := r.c.signal()
		gi := gen != seen || time.Since(lastGI) >= r.c.Cfg.GiInterval
		seen = gen
		start := time.Now()

		select {
		case <-r.retire:
			r.release(ctx, true)
			return nil
		default:
		}
		err := r.cycle(ctx, gi)
		wait := r.c.Cfg.PollingInterval
		switch {
		case err == nil:
			missing = false
			r.s.up.Store(true)
			if !r.identified {
				r.identified = true
				if r.c.identify(ctx, r.s, r.port, r.d) {
					return r.unanswered("the device information", func(m *mute) { m.info = true })
				}
			}
			r.c.health()
			if gi {
				lastGI = start
				r.c.stat(func(s *Stats) { s.GiCount++ })
			}
			if err := r.autoTags(ctx); err != nil {
				return err
			}
		case returnCode(err) == adscodec.CodeTargetPortNotFound:
			// This runtime is not there; the others of the router may be.
			text := fmt.Sprintf("no runtime at AMS port %d", r.port)
			if !missing {
				missing = true
				jslog.Log(jslog.LevelBasic, "%s: %s", r.c.Cfg.Name, text)
				r.c.countError(err, text)
			}
			// each time: a node that became active or a new tag has to know
			r.lost(ctx, gi)
			r.c.health()
			wait = missingRetry
			if gi {
				lastGI = start
			}
		case returnCode(err) == adscodec.CodeBusy || returnCode(err) == adscodec.CodeNotReady:
			r.c.countError(err, err.Error()) // the next poll tries again
		default:
			return err
		}

		elapsed := time.Since(start)
		r.c.stat(func(s *Stats) {
			s.PollMs = elapsed.Milliseconds()
			if elapsed > r.c.Cfg.PollingInterval {
				s.Overruns++
			}
		})
		pause := wait - elapsed
		if err == nil || missing {
			// the integrity read is not kept waiting by a longer interval
			pause = min(pause, time.Until(lastGI.Add(r.c.Cfg.GiInterval)))
		}
		if err == nil && !r.watchAt.IsZero() {
			pause = min(pause, time.Until(r.watchAt))
		}
		r.pause(ctx, wake, max(0, pause))
	}
	return nil
}

// pause waits for the next poll, publishing what the subscriptions bring.
func (r *runtime) pause(ctx context.Context, wake <-chan struct{}, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	for {
		select {
		case <-r.retire:
		case <-ctx.Done():
		case <-wake:
		case <-t.C:
		case <-r.inbox.signal:
			if !r.drain(ctx) {
				continue
			}
		}
		return
	}
}

// release closes the subscriptions and the handles; with all, also the
// subscription of the state, of a poller that ends while the session goes on.
func (r *runtime) release(ctx context.Context, all bool) {
	r.unsubscribeAll(ctx)
	if all {
		r.unsubscribeState(ctx)
	}
	var closing []*client.Handle
	for _, it := range r.items {
		if it.handle != nil {
			closing = append(closing, it.handle)
			it.handle = nil
		}
	}
	for part := range slices.Chunk(closing, sumItems) {
		_, _ = r.d.SumClose(ctx, part)
	}
}

func (r *runtime) unsubscribeState(ctx context.Context) {
	if r.stateSub != nil {
		_ = r.stateSub.Unsubscribe(ctx)
		r.stateSub = nil
	}
}

// lost forgets the handles of a runtime that is gone and invalidates its tags.
func (r *runtime) lost(ctx context.Context, gi bool) {
	seq := r.c.seq.Add(1)
	for _, it := range r.order {
		r.drop(ctx, it)
		it.retryAt, it.composite = time.Time{}, false
		if !it.badName {
			it.refused = ""
		}
		for _, b := range it.tags {
			r.c.pub.put(b, b.Asdu, unread, causeOf(gi), gi, seq)
		}
	}
	r.unsubscribeState(ctx)
	r.takeEvents()
	r.types, r.full, r.noTypes, r.state = nil, false, false, "missing"
	r.revisionKnown, r.noRevision, r.tagsDone, r.watchAt = false, false, false, time.Time{}
	r.report()
}

// cycle reads the variables once; with gi it publishes them all.
func (r *runtime) cycle(ctx context.Context, gi bool) error {
	if err := r.sync(ctx); err != nil {
		return err
	}
	// The state is the first exchange of a session, and the sign of life of a
	// runtime without variables. The revision is taken before the handles, so
	// that a change in between is not missed.
	if err := r.check(ctx, gi || r.state == "" || r.state == "missing" || len(r.order) == 0); err != nil {
		return err
	}
	r.ended()
	r.drain(ctx)
	if !r.running() {
		if gi {
			r.notTopical()
		}
		r.report()
		return nil
	}
	if r.needGI {
		gi, r.needGI = true, false
	}
	if gi {
		r.types, r.full, r.noTypes = nil, false, false
		for _, it := range r.order {
			if it.badName {
				r.refuse(it, it.refused)
			} else {
				it.refused = "" // refused variables are tried again
			}
		}
	}
	if err := r.open(ctx); err != nil {
		return err
	}
	// What is subscribed is read with the integrity reads only, once its first
	// sample has come: a device can take a subscription and send nothing.
	polled := r.order
	if !gi && !r.rereadAll {
		polled = nil
		for _, it := range r.order {
			if it.watch == nil || !it.watch.seen || it.reread {
				polled = append(polled, it)
			}
		}
	}
	r.rereadAll = false
	for _, it := range polled {
		it.reread = false
	}
	stale, err := r.read(ctx, polled, gi)
	if err != nil {
		return err
	}
	if len(stale) > 0 {
		r.checkSoon()
		// The program changed: open them, read the types again and read once more.
		if r.full {
			r.types, r.full = nil, false
		}
		if err := r.open(ctx); err != nil {
			return err
		}
		if _, err := r.read(ctx, stale, gi); err != nil {
			return err
		}
	}
	if err := r.subscribe(ctx); err != nil {
		return err
	}
	if !r.polled {
		// What a device may leave unanswered is asked before the connection is
		// online, and so before it takes commands.
		r.polled = true
		r.watchAt = time.Time{}
		if err := r.check(ctx, false); err != nil {
			return err
		}
	}
	r.report()
	return nil
}

// report puts the counts of the runtime into the statistics.
func (r *runtime) report() {
	st := runtimeStats{State: r.state, RevisionSupported: !r.noRevision}
	if r.revisionKnown {
		st.Revision = r.revision.String()
	}
	for _, it := range r.order {
		if it.watch != nil {
			st.Subscribed++
		} else if it.refused == "" {
			st.Polled++
		}
		for _, b := range it.tags {
			st.Tags++
			p := r.problems[b.key]
			if p == "" {
				p = it.refused
			}
			if p != "" {
				st.Refused++
				if len(st.Reasons) < 20 {
					st.Reasons = append(st.Reasons, b.Tag+": "+p)
				}
			}
		}
	}
	r.c.statsMu.Lock()
	r.c.runtimes[r.port] = st
	r.c.statsMu.Unlock()
}

// sync makes the items of the tags of this port, keeping the open handles.
func (r *runtime) sync(ctx context.Context) error {
	list, version := r.c.currentBindings()
	if r.synced && version == r.version {
		return nil
	}
	old := r.items
	r.items, r.order = map[string]*item{}, nil
	for _, b := range list {
		if b.Port != r.port {
			continue
		}
		id := b.Addr.id()
		it := r.items[id]
		if it == nil {
			if it = old[id]; it != nil {
				it.tags, it.size = nil, 0
				delete(old, id)
			} else {
				it = &item{addr: b.Addr}
			}
			r.items[id] = it
			r.order = append(r.order, it)
		}
		it.tags = append(it.tags, b)
		it.size = max(it.size, b.size)
	}
	r.synced, r.version = true, version
	r.problems = map[string]string{}

	var closing []*client.Handle
	for _, it := range old {
		if it.watch != nil {
			_ = it.watch.sub.Unsubscribe(ctx)
			it.watch = nil
		}
		if it.handle != nil {
			closing = append(closing, it.handle)
		}
	}
	for part := range slices.Chunk(closing, sumItems) {
		if _, err := r.d.SumClose(ctx, part); err != nil && returnCode(err) == 0 {
			return err
		}
	}
	return nil
}

// open gets the handles of the symbols that have none, and the table of types
// when a variable needs it.
func (r *runtime) open(ctx context.Context) error {
	var need []*item
	for _, it := range r.order {
		if !it.addr.Direct() && it.handle == nil && it.refused == "" {
			need = append(need, it)
		}
	}
	for part := range slices.Chunk(need, sumItems) {
		err := r.openItems(ctx, part)
		if !unsendable(err) {
			if err != nil {
				return r.groupError("opening variables", err)
			}
			continue
		}
		// One name stops the whole request before it is sent: find it.
		for _, it := range part {
			switch err := r.openItems(ctx, []*item{it}); {
			case unsendable(err):
				it.badName = true
				r.refuse(it, "the name cannot be sent to the PLC: "+err.Error())
			case err != nil:
				return r.groupError("opening variables", err)
			}
		}
	}
	return r.loadTypes(ctx)
}

// unsendable reports a name that the code page of the PLC cannot hold.
func unsendable(err error) bool {
	return errors.Is(err, client.ErrNotSent) &&
		(errors.Is(err, adscodec.ErrValue) || errors.Is(err, adscodec.ErrUnsupportedType))
}

// openItems opens the variables of one request.
func (r *runtime) openItems(ctx context.Context, part []*item) error {
	names := make([]string, len(part))
	for i, it := range part {
		names[i] = it.addr.Name
	}
	res, err := r.d.SumOpen(ctx, names)
	if err != nil {
		return err
	}
	r.grouped()
	for i, o := range res {
		it := part[i]
		switch {
		case o.Err == nil:
			it.handle, it.sym = o.Handle, o.Handle.Symbol()
			if err := checkSize(it.sym); err != nil {
				r.drop(ctx, it)
				r.refuse(it, err.Error())
			}
		case returnCode(o.Err) == adscodec.CodeBusy || returnCode(o.Err) == adscodec.CodeNotReady:
			// the next poll tries again
		default:
			r.c.secReadRefused(r.s.e, it, returnCode(o.Err))
			r.refuse(it, itemText(o.Err))
		}
	}
	return nil
}

// loadTypes reads the table of types of the device when an open variable has
// a type that is not elementary.
func (r *runtime) loadTypes(ctx context.Context) error {
	if r.types == nil {
		t, err := adscodec.NewTypes(nil, adscodec.TypeLimits{})
		if err != nil {
			return err
		}
		r.types = t
	}
	if r.full || r.noTypes || !slices.ContainsFunc(r.order, func(it *item) bool {
		return it.handle != nil && !elementary(it.sym.Type)
	}) {
		return nil
	}
	t, err := r.d.Types(ctx)
	if err != nil {
		if returnCode(err) == 0 && !errors.Is(err, client.ErrStaleTypes) && !errors.Is(err, client.ErrProgramChanged) &&
			!errors.Is(err, client.ErrLimit) && !errors.Is(err, client.ErrInvalidAnswer) {
			return fmt.Errorf("reading the types: %w", err)
		}
		// Elementary types, enumerations and aliases are still read.
		r.noTypes = true
		r.c.countError(err, "the types of the PLC cannot be read: "+err.Error())
		jslog.Log(jslog.LevelBasic, "%s: AMS port %d: the types cannot be read: %v", r.c.Cfg.Name, r.port, err)
		return nil
	}
	r.types, r.full = t.Table(), true
	return nil
}

// refuse marks a variable that cannot be read.
func (r *runtime) refuse(it *item, why string) {
	it.refused = why
	seq := r.c.seq.Add(1)
	for _, b := range it.tags {
		r.problem(b, why)
		r.c.pub.put(b, b.Asdu, unread, cotSpontaneous, false, seq)
	}
}

// problem records why a tag is refused, and logs it once.
func (r *runtime) problem(b *binding, why string) {
	if r.problems[b.key] != why {
		r.problems[b.key] = why
		jslog.Log(jslog.LevelBasic, "%s: tag %s (%s) cannot be read: %s", r.c.Cfg.Name, b.Tag, b.Addr, why)
	}
}

// read reads the open and the direct items, and publishes their tags. It
// returns those whose handle is of a program that is no more.
func (r *runtime) read(ctx context.Context, items []*item, gi bool) (stale []*item, err error) {
	var symbols, direct []*item
	for _, it := range items {
		switch {
		case it.refused != "":
		case it.addr.Direct():
			direct = append(direct, it)
		case it.handle != nil:
			symbols = append(symbols, it)
		}
	}
	// A state received meanwhile can say that the runtime left Run: what it
	// answers then is not current, and everything is read again when it is back.
	for _, part := range batches(symbols, func(it *item) int { return int(it.sym.Size) }) {
		if !r.running() {
			return stale, nil
		}
		// draining the inbox after an earlier part can have dropped a handle
		part = slices.DeleteFunc(slices.Clone(part), func(it *item) bool { return it.handle == nil })
		if len(part) == 0 {
			continue
		}
		handles := make([]*client.Handle, len(part))
		for i, it := range part {
			handles[i] = it.handle
		}
		seq := r.request()
		res, err := r.d.SumReadHandles(ctx, handles)
		r.drain(ctx) // what came before the answer is older than it
		if err != nil {
			if !isStale(err) {
				return nil, r.groupError("reading", err)
			}
			for _, it := range part {
				r.drop(ctx, it)
			}
			stale = append(stale, part...)
			continue
		}
		r.grouped()
		if !r.running() {
			return stale, nil
		}
		for i, v := range res {
			it := part[i]
			switch {
			case isStale(v.Err()) || v.Err() == nil && len(v.Data) != int(it.sym.Size):
				r.drop(ctx, it)
				stale = append(stale, it)
				r.invalid(it, gi, seq) // valid again when the second read succeeds
			case v.Err() != nil:
				r.failed(it, v.Code, gi, seq)
			default:
				r.publish(it, v.Data, gi, seq, time.Time{})
			}
		}
	}
	for _, part := range batches(direct, func(it *item) int { return it.size }) {
		if !r.running() {
			return stale, nil
		}
		reqs := make([]adscodec.ReadRequest, len(part))
		for i, it := range part {
			reqs[i] = adscodec.ReadRequest{Group: it.addr.Group, Offset: it.addr.Offset, Length: uint32(it.size)}
		}
		seq := r.request()
		res, err := r.d.SumRead(ctx, reqs)
		r.drain(ctx)
		if err != nil {
			return nil, r.groupError("reading", err)
		}
		r.grouped()
		if !r.running() {
			return stale, nil
		}
		for i, v := range res {
			if v.Err() != nil {
				r.failed(part[i], v.Code, gi, seq)
			} else {
				r.publish(part[i], v.Data, gi, seq, time.Time{})
			}
		}
	}
	return stale, nil
}

// request counts a read request and gives the order of its values.
func (r *runtime) request() uint64 {
	r.c.stat(func(s *Stats) { s.Reads++ })
	return r.c.seq.Add(1)
}

// drop releases a subscription and a handle that are of no use.
func (r *runtime) drop(ctx context.Context, it *item) {
	if it.watch != nil {
		_ = it.watch.sub.Unsubscribe(ctx)
		it.watch = nil
	}
	if it.handle != nil {
		_ = it.handle.Close(ctx)
		it.handle = nil
	}
}

// isStale reports a handle of a program that is no more.
func isStale(err error) bool {
	code := returnCode(err)
	return code == adscodec.CodeSymbolVersionInvalid || code == adscodec.CodeSymbolNotFound || code == adscodec.CodeSymbolNotActive
}

// failed takes the code of a variable that was not read.
func (r *runtime) failed(it *item, code adscodec.ReturnCode, gi bool, seq uint64) {
	switch code {
	case adscodec.CodeBusy, adscodec.CodeNotReady:
		r.invalid(it, gi, seq)
		return
	}
	r.c.countError(code, fmt.Sprintf("%s: %v", it.addr, code))
	r.c.secReadRefused(r.s.e, it, code)
	r.refuse(it, code.Error())
}

func (r *runtime) invalid(it *item, gi bool, seq uint64) {
	cot := causeOf(gi)
	for _, b := range it.tags {
		r.c.pub.put(b, b.Asdu, unread, cot, gi, seq)
	}
}

func causeOf(gi bool) string {
	if gi {
		return cotInterrogate
	}
	return cotSpontaneous
}

// publish decodes the bytes of a variable for each of its tags; at is the
// time of the PLC, when known.
func (r *runtime) publish(it *item, raw []byte, gi bool, seq uint64, at time.Time) {
	cot := causeOf(gi)
	var v Value
	if !it.addr.Direct() {
		v = decodeSymbol(r.types, it.sym, raw)
		it.composite = v.JSON != ""
	}
	for _, b := range it.tags {
		asdu, val := b.Asdu, v
		if it.addr.Direct() {
			val = decodeDirect(b.Asdu, raw[:min(b.size, len(raw))])
		} else {
			if err := checkSymbol(r.types, it.sym, b.Asdu); err != nil {
				r.problem(b, err.Error())
				r.c.pub.put(b, asdu, unread, cot, gi, seq)
				continue
			}
			asdu = it.sym.Type
		}
		delete(r.problems, b.key)
		r.c.pub.putAt(b, asdu, val, cot, gi, seq, at)
	}
}

// batches splits items into the requests that read them.
func batches(items []*item, size func(*item) int) (out [][]*item) {
	start, bytes := 0, 0
	for i, it := range items {
		n := size(it)
		if i > start && (i-start == sumItems || bytes+n > sumBytes) {
			out = append(out, items[start:i])
			start, bytes = i, 0
		}
		bytes += n
	}
	if start < len(items) {
		out = append(out, items[start:])
	}
	return out
}

// itemText says why a variable could not be opened.
func itemText(err error) string {
	// Without ErrNoHandle the device knows the name but does not describe the
	// variable, so that its type and size are not known.
	if !errors.Is(err, client.ErrNoHandle) {
		return "the PLC does not describe the variable: " + err.Error()
	}
	switch returnCode(err) {
	case adscodec.CodeSymbolNotFound:
		return "the PLC has no such variable"
	case adscodec.CodeAccessDenied:
		return "access denied by the PLC"
	}
	return err.Error()
}
