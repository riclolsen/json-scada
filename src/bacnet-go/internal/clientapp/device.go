/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Device: the reads, subscriptions and tags of one BACnet device.

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/otfabric/go-bacnet"
	"github.com/otfabric/go-bacnet/client"
	"github.com/otfabric/go-bacnet/service"
	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const (
	commandQueueSize = 256
	readChunk        = 64 // objects per read request group
	keepAlive        = 10 * time.Second
	covRetry         = 10 * time.Minute // for a subscription the device refused
	covMaxTimeouts   = 3
	subscribeSlice   = 2 * time.Second // subscribing time between two polls
	closeWait        = 3 * time.Second
)

// errOtherDevice reports that the address answers as another device.
var errOtherDevice = errors.New("another device answers at the address")

type device struct {
	c    *Connection
	cl   *client.Client
	inst uint32

	online      atomic.Bool
	gi          atomic.Bool
	prioWritten atomic.Bool // a command was written: read its priority array
	wake        chan struct{}
	cmds        chan bson.M

	mu        sync.Mutex
	target    client.Target
	static    string // its ipAddresses entry
	name      string
	subs      map[bacnet.ObjectIdentifier]*covSub
	stateText map[bacnet.ObjectIdentifier][]string
	prios     map[bacnet.ObjectIdentifier]*priorityState

	// used by the device goroutine only
	noRPM       bool
	skip        map[string]bool // reads that got no answer, until the next integrity cycle
	covOff      bool
	covTimeouts int
	covRefused  map[bacnet.ObjectIdentifier]time.Time
	tagsDone    bool
	revision    uint64
	lastGI      time.Time
	lastAnswer  time.Time
}

// covSub is one change-of-value subscription.
type covSub struct {
	sub    client.Subscription
	active atomic.Bool
	stale  atomic.Bool // notifications were lost: read the object once
}

func newDevice(c *Connection, cl *client.Client, inst uint32, t client.Target, static string) *device {
	return &device{c: c, cl: cl, inst: inst, target: t, static: static, wake: make(chan struct{}, 1),
		cmds: make(chan bson.M, commandQueueSize), subs: map[bacnet.ObjectIdentifier]*covSub{},
		stateText: map[bacnet.ObjectIdentifier][]string{}, prios: map[bacnet.ObjectIdentifier]*priorityState{}}
}

func (d *device) object() bacnet.ObjectIdentifier {
	return bacnet.ObjectIdentifier{Type: bacnet.ObjectTypeDevice, Instance: d.inst}
}

func (d *device) getTarget() client.Target {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.target
}

func (d *device) staticText() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.static
}

// label is the device's name, "device <n>" without one.
func (d *device) label() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.name != "" {
		return d.name
	}
	return fmt.Sprintf("device %d", d.inst)
}

func (d *device) poke() {
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

// requestGI asks for an integrity cycle now.
func (d *device) requestGI() {
	d.gi.Store(true)
	d.poke()
}

func (d *device) activeSubs() (n int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, s := range d.subs {
		if s.active.Load() {
			n++
		}
	}
	return n
}

// observed handles another sighting of the device: a new address is used when
// the device is offline, and reported as a duplicate instance when it is not.
func (d *device) observed(t client.Target, static string) {
	d.mu.Lock()
	old := d.target
	same := old.Endpoint.Equal(t.Endpoint) && (old.Address.Equal(t.Address) ||
		old.Address.Scope() != bacnet.AddressRemoteStation && t.Address.Scope() != bacnet.AddressRemoteStation)
	moved := !same && !d.online.Load()
	if moved {
		d.target, d.static = t, static
	}
	d.mu.Unlock()
	switch {
	case moved:
		jslog.Log(jslog.LevelBasic, "%s: device %d moved from %s to %s", d.c.Cfg.Name, d.inst, targetText(old), targetText(t))
		d.c.secAddressChanged(d, old, t)
		d.poke()
	case same && !d.online.Load():
		d.poke() // it answered: try it now
	case !same:
		d.c.secDuplicate(d.inst, targetText(old), targetText(t))
	}
}

// run keeps the device's session, with a back-off while it does not answer.
func (d *device) run(ctx context.Context) {
	backoff := backoffMin
	first := true
	for ctx.Err() == nil {
		up, err := d.session(ctx)
		d.online.Store(false)
		d.closeSubs(ctx.Err() != nil)
		if ctx.Err() != nil {
			return
		}
		d.c.updateStatus()
		d.invalidate()
		if errors.Is(err, errOtherDevice) {
			jslog.Log(jslog.LevelBasic, "%s: device %d: %v", d.c.Cfg.Name, d.inst, err)
			d.c.secOtherDevice(d)
			d.c.removeDevice(d)
			d.c.deviceLost()
			return
		}
		if up || first {
			jslog.Log(jslog.LevelBasic, "%s: device %d (%s) offline: %v", d.c.Cfg.Name, d.inst, targetText(d.getTarget()), err)
		}
		first = false
		if up {
			d.c.deviceLost()
			backoff = backoffMin
		}
		t := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
		case <-d.wake:
		case <-t.C:
		}
		t.Stop()
		backoff = min(backoff*2, backoffMax)
	}
}

// invalidate publishes every tag of the device as invalid.
func (d *device) invalidate() {
	seq := d.c.nextSeq()
	for _, b := range d.c.deviceBindings(d.inst) {
		d.c.pub.put(b, unread, cotSpontaneous, false, seq)
	}
}

// session identifies the device, creates its tags and keeps them updated
// until the device stops answering. up is false when it never answered.
func (d *device) session(ctx context.Context) (up bool, err error) {
	d.noRPM, d.covOff, d.covTimeouts, d.tagsDone = false, false, 0, false
	d.skip, d.covRefused = map[string]bool{}, map[bacnet.ObjectIdentifier]time.Time{}
	d.resetPriorities() // a restarted device has lost them
	id, err := d.identify(ctx)
	if err != nil {
		return false, err
	}
	d.online.Store(true)
	d.c.updateStatus()
	jslog.Log(jslog.LevelBasic, "%s: device %d online at %s: %s", d.c.Cfg.Name, d.inst, targetText(d.getTarget()), id.summary())
	d.c.secIdentified(d, id)

	d.gi.Store(true)
	var nextPoll, nextPrio time.Time
	for {
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		giDue := time.Since(d.lastGI) >= d.c.Cfg.GiInterval
		if d.c.Cfg.AutoCreateTags && (!d.tagsDone || giDue) {
			if err := d.createTags(ctx); err != nil {
				return true, err
			}
		}
		gi := d.gi.Swap(false) || giDue
		if gi || !time.Now().Before(nextPoll) {
			start := time.Now()
			if err := d.cycle(ctx, gi); err != nil {
				return true, err
			}
			if gi {
				d.lastGI = start
				d.c.stat(func(s *Stats) { s.GiCount++ })
			}
			nextPoll = start.Add(d.c.Cfg.PollingInterval)
		}
		next := nextPoll
		if every := d.c.Cfg.PriorityCheckInterval; every > 0 {
			all := gi || !time.Now().Before(nextPrio)
			if all {
				nextPrio = time.Now().Add(every)
			}
			if d.prioWritten.Swap(false) || all {
				if err := d.checkPriorities(ctx, !all); err != nil {
					return true, err
				}
			}
			if nextPrio.Before(next) {
				next = nextPrio
			}
		}
		more, err := d.syncSubs(ctx)
		if err != nil {
			return true, err
		}
		if more {
			continue
		}
		t := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
		case <-d.wake:
		case <-t.C:
		}
		t.Stop()
	}
}

// --- reading ----------------------------------------------------------------

func readKey(o bacnet.ObjectIdentifier, r bacnet.PropertyReference) string {
	a := Address{Object: o, Property: r.Identifier, Index: -1}
	if r.ArrayIndex != nil {
		a.Index = int64(*r.ArrayIndex)
	}
	return a.Key()
}

// alive reports whether the device answers a plain read.
func (d *device) alive(ctx context.Context) bool {
	_, err := d.cl.ReadProperty(ctx, d.getTarget(), d.object(), bacnet.PropertyReference{Identifier: bacnet.PropertyObjectIdentifier})
	if err == nil || isAnswer(err) {
		d.lastAnswer = time.Now()
		return true
	}
	return false
}

// result is one property read.
type result struct {
	v   bacnet.ApplicationValue
	err error
}

// read reads properties with ReadPropertyMultiple, or one by one from a device
// that does not serve it. The error is not nil only when the device does not
// answer; what one property failed with is in its result.
func (d *device) read(ctx context.Context, specs []service.ReadAccessSpecification) (map[string]result, error) {
	out := map[string]result{}
	wanted := make([]service.ReadAccessSpecification, 0, len(specs))
	for _, s := range specs {
		props := make([]bacnet.PropertyReference, 0, len(s.Properties))
		for _, p := range s.Properties {
			if k := readKey(s.Object, p); d.skip[k] {
				out[k] = result{err: bacnet.ErrTimeout}
			} else {
				props = append(props, p)
			}
		}
		if len(props) > 0 {
			wanted = append(wanted, service.ReadAccessSpecification{Object: s.Object, Properties: props})
		}
	}
	if len(wanted) == 0 {
		return out, nil
	}
	d.c.stat(func(s *Stats) { s.Reads++ })
	if !d.noRPM {
		rpm := func() ([]service.ReadAccessResult, error) {
			return d.cl.ReadPropertyMultipleBatched(ctx, d.getTarget(), wanted, client.RPMBatchOptions{MaxBatches: 4096})
		}
		res, err := rpm()
		// Some devices drop a request they cannot serve. One lost answer is not
		// enough to tell: the device may have been away for a moment. So it is
		// asked once more, while it answers a plain read.
		if err != nil && ctx.Err() == nil && linkError(err) {
			d.c.countError(err)
			if !d.alive(ctx) {
				return nil, err
			}
			res, err = rpm()
		}
		if err == nil {
			d.lastAnswer = time.Now()
			for _, r := range res {
				for _, p := range r.Properties {
					out[readKey(r.Object, p.Property)] = result{v: p.Value, err: p.Err}
				}
			}
			return out, nil
		}
		if ctx.Err() != nil {
			return nil, err
		}
		d.c.countError(err)
		var rej *bacnet.RejectError
		switch {
		case errors.As(err, &rej):
			d.noRPM = true
		case linkError(err):
			if !d.alive(ctx) {
				return nil, err
			}
			d.noRPM = true
		}
		if d.noRPM {
			jslog.Log(jslog.LevelBasic, "%s: device %d does not serve ReadPropertyMultiple (%v), reading one property at a time", d.c.Cfg.Name, d.inst, err)
		}
	}
	for _, s := range wanted {
		for _, p := range s.Properties {
			v, err := d.cl.ReadProperty(ctx, d.getTarget(), s.Object, p)
			if err != nil {
				if ctx.Err() != nil {
					return nil, err
				}
				if linkError(err) {
					d.c.countError(err)
					if !d.alive(ctx) {
						return nil, err
					}
					d.skip[readKey(s.Object, p)] = true
				}
			} else {
				d.lastAnswer = time.Now()
			}
			out[readKey(s.Object, p)] = result{v: v, err: err}
		}
	}
	return out, nil
}

func (d *device) sub(o bacnet.ObjectIdentifier) *covSub {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.subs[o]
}

// cycle reads the tags that no active subscription keeps updated, or all of
// them on an integrity cycle, and publishes the changes (all, with gi).
func (d *device) cycle(ctx context.Context, gi bool) error {
	bindings := d.c.deviceBindings(d.inst)
	if gi {
		d.skip = map[string]bool{}
		if err := d.loadStateTexts(ctx, bindings); err != nil {
			return err
		}
	}
	polled := map[bacnet.ObjectIdentifier]bool{} // decided once per object
	byObject := map[bacnet.ObjectIdentifier][]*binding{}
	var order []bacnet.ObjectIdentifier
	for _, b := range bindings {
		o := b.Addr.Object
		if !gi && b.Addr.PresentValue() {
			poll, known := polled[o]
			if !known {
				s := d.sub(o)
				poll = s == nil || !s.active.Load() || s.stale.Swap(false)
				polled[o] = poll
			}
			if !poll {
				continue
			}
		}
		if byObject[o] == nil {
			order = append(order, o)
		}
		byObject[o] = append(byObject[o], b)
	}
	for len(order) > 0 {
		chunk := order[:min(readChunk, len(order))]
		order = order[len(chunk):]
		specs := make([]service.ReadAccessSpecification, 0, len(chunk))
		for _, o := range chunk {
			spec := service.ReadAccessSpecification{Object: o}
			seen := map[string]bool{}
			add := func(r bacnet.PropertyReference) {
				if k := readKey(o, r); !seen[k] {
					seen[k] = true
					spec.Properties = append(spec.Properties, r)
				}
			}
			for _, b := range byObject[o] {
				add(b.Addr.Ref())
				if b.Addr.PresentValue() && typeInfos[o.Type].status {
					add(bacnet.PropertyReference{Identifier: bacnet.PropertyStatusFlags})
				}
			}
			specs = append(specs, spec)
		}
		seq := d.c.nextSeq()
		res, err := d.read(ctx, specs)
		if err != nil {
			return err
		}
		cot := cotSpontaneous
		if gi {
			cot = cotInterrogate
		}
		for _, o := range chunk {
			for _, b := range byObject[o] {
				d.publishRead(b, res, cot, gi, seq)
			}
		}
	}
	if time.Since(d.lastAnswer) >= keepAlive && !d.alive(ctx) {
		return fmt.Errorf("no answer to the keep-alive read: %w", bacnet.ErrTimeout)
	}
	return nil
}

func (d *device) publishRead(b *binding, res map[string]result, cot string, force bool, seq uint64) {
	r, ok := res[b.Addr.Key()]
	if !ok {
		r.err = fmt.Errorf("%w: the property is not in the answer", bacnet.ErrProtocolViolation)
	}
	if r.err != nil {
		if !linkError(r.err) {
			d.c.stat(func(s *Stats) { s.Exceptions++ })
			d.c.secReadRefused(d, b, r.err)
		}
		d.c.log.Info(fmt.Sprintf("device %d %s (%s): %v", d.inst, b.Addr.Key(), b.Tag, r.err))
		d.c.pub.put(b, unread, cot, force, seq)
		return
	}
	v := Decode(r.v, d.states(b.Addr))
	if b.Addr.PresentValue() {
		st := res[readKey(b.Addr.Object, bacnet.PropertyReference{Identifier: bacnet.PropertyStatusFlags})]
		if st.err == nil {
			v = v.applyStatus(st.v)
		}
	}
	d.c.pub.put(b, v, cot, force, seq)
}

// states are the state names of a multi-state present value.
func (d *device) states(a Address) []string {
	if !a.PresentValue() || !isMultiState(a.Object.Type) {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.stateText[a.Object]
}

// loadStateTexts reads the State_Text of the multi-state objects with tags.
func (d *device) loadStateTexts(ctx context.Context, bindings []*binding) error {
	var specs []service.ReadAccessSpecification
	d.mu.Lock()
	seen := map[bacnet.ObjectIdentifier]bool{}
	for _, b := range bindings {
		o := b.Addr.Object
		if _, known := d.stateText[o]; known || seen[o] || !b.Addr.PresentValue() || !isMultiState(o.Type) {
			continue
		}
		seen[o] = true
		specs = append(specs, service.ReadAccessSpecification{Object: o,
			Properties: []bacnet.PropertyReference{{Identifier: bacnet.PropertyStateText}}})
	}
	d.mu.Unlock()
	for len(specs) > 0 {
		chunk := specs[:min(readChunk, len(specs))]
		specs = specs[len(chunk):]
		res, err := d.read(ctx, chunk)
		if err != nil {
			return err
		}
		d.mu.Lock()
		for _, s := range chunk {
			r := res[readKey(s.Object, s.Properties[0])]
			if !linkError(r.err) { // optional property: an error means no texts
				d.stateText[s.Object] = stringList(r.v)
			}
		}
		d.mu.Unlock()
	}
	return nil
}

// --- change of value --------------------------------------------------------

// syncSubs subscribes to the objects whose present value has tags and drops
// the other subscriptions. more tells it stopped to let the device be polled.
func (d *device) syncSubs(ctx context.Context) (more bool, err error) {
	wanted := map[bacnet.ObjectIdentifier]bool{}
	var order []bacnet.ObjectIdentifier
	if d.c.Cfg.UseCOV && !d.covOff {
		for _, b := range d.c.deviceBindings(d.inst) {
			o := b.Addr.Object
			if b.Addr.PresentValue() && typeInfos[o.Type].status && !wanted[o] {
				wanted[o] = true
				order = append(order, o)
			}
		}
	}
	d.mu.Lock()
	for o, s := range d.subs {
		if !wanted[o] {
			delete(d.subs, o)
			go func() { _ = s.sub.Close() }()
		}
	}
	d.mu.Unlock()
	start := time.Now()
	for _, o := range order {
		if d.sub(o) != nil || time.Now().Before(d.covRefused[o]) {
			continue
		}
		if time.Since(start) > subscribeSlice {
			return true, nil
		}
		sub, err := d.cl.SubscribeCOV(ctx, d.getTarget(), o, client.COVOptions{Lifetime: d.c.Cfg.COVLifetime,
			IssueConfirmed: d.c.Cfg.COVConfirmed, BufferSize: 64})
		if err == nil {
			d.covTimeouts = 0
			d.lastAnswer = time.Now()
			s := &covSub{sub: sub}
			s.active.Store(true)
			d.mu.Lock()
			d.subs[o] = s
			d.mu.Unlock()
			go d.watchSub(o, s)
			continue
		}
		if ctx.Err() != nil {
			return false, err
		}
		d.covRefused[o] = time.Now().Add(covRetry)
		var rej *bacnet.RejectError
		switch {
		case errors.As(err, &rej):
			d.covOff = true
		case linkError(err):
			d.c.countError(err)
			if !d.alive(ctx) {
				return false, err
			}
			d.covTimeouts++
			d.covOff = d.covTimeouts >= covMaxTimeouts
		}
		d.c.log.Info(fmt.Sprintf("device %d %s:%d is polled, change-of-value subscription refused: %v", d.inst, typeName(o.Type), o.Instance, err))
		if d.covOff {
			jslog.Log(jslog.LevelBasic, "%s: device %d does not serve change-of-value subscriptions (%v), polling it", d.c.Cfg.Name, d.inst, err)
			return false, nil
		}
	}
	return false, nil
}

// watchSub publishes the notifications of a subscription until it ends.
func (d *device) watchSub(o bacnet.ObjectIdentifier, s *covSub) {
	for ev := range s.sub.Events() {
		if ev.Gap {
			s.stale.Store(true)
		}
		if ev.Notification != nil {
			d.notified(o, ev.Notification)
			continue
		}
		switch ev.State {
		case client.SubscriptionActive:
			s.active.Store(true)
		case client.SubscriptionDegraded, client.SubscriptionExpired:
			if s.active.Swap(false) {
				d.c.log.Info(fmt.Sprintf("device %d %s:%d is polled, subscription not renewed: %v", d.inst, typeName(o.Type), o.Instance, ev.Err))
			}
		}
	}
	s.active.Store(false)
	d.mu.Lock()
	if d.subs[o] == s {
		delete(d.subs, o)
	}
	d.mu.Unlock()
}

func (d *device) notified(o bacnet.ObjectIdentifier, n *service.COVNotification) {
	if !d.online.Load() {
		return
	}
	seq := d.c.nextSeq()
	d.c.stat(func(s *Stats) { s.COVNotifs++ })
	var pv, flags *bacnet.ApplicationValue
	for i := range n.Values {
		switch n.Values[i].Property.Identifier {
		case bacnet.PropertyPresentValue:
			pv = &n.Values[i].Value
		case bacnet.PropertyStatusFlags:
			flags = &n.Values[i].Value
		}
	}
	if pv == nil {
		return
	}
	for _, b := range d.c.presentBindings(d.inst, o) {
		v := Decode(*pv, d.states(b.Addr))
		if flags != nil {
			v = v.applyStatus(*flags)
		}
		d.c.pub.put(b, v, cotSpontaneous, false, seq)
	}
}

// closeSubs ends the subscriptions; with cancel it waits a short time for the
// device to confirm the cancellations.
func (d *device) closeSubs(cancel bool) {
	d.mu.Lock()
	subs := d.subs
	d.subs = map[bacnet.ObjectIdentifier]*covSub{}
	d.mu.Unlock()
	if len(subs) == 0 {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		var wg sync.WaitGroup
		sem := make(chan struct{}, 16)
		for _, s := range subs {
			sem <- struct{}{}
			wg.Go(func() {
				_ = s.sub.Close()
				<-sem
			})
		}
		wg.Wait()
	}()
	if !cancel {
		return
	}
	select {
	case <-done:
	case <-time.After(closeWait):
	}
}
