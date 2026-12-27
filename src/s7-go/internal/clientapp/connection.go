/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Connection: one PLC. A goroutine keeps the session, with a back-off while
// the PLC does not answer, and polls the tags; commands go between the reads.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"s7-go/internal/drv"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/model"
	"github.com/otfabric/go-s7comm/wire"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Stats are the counters published in stats.
type Stats struct {
	Status     string // connecting, connected, disconnected, stopped, configuration error
	Address    string
	PDUSize    int
	CPUState   string
	Sessions   int64
	Reads      int64
	Writes     int64
	Errors     int64
	Timeouts   int64
	Exceptions int64
	GiCount    int64
	Refused    int // tags the PLC does not let read
	LastError  string
}

// binding is one supervised tag.
type binding struct {
	ID   any
	Tag  string
	Addr Address
	Type DataType
	Asdu string // of sourceDataUpdate
	key  string // identifies the tag and what it reads
}

// scale is the conversion of a command tag.
type scale struct{ k1, k2 float64 }

// Connection is one S7 client connection.
type Connection struct {
	Cfg       Config
	ConfigErr error // the connection is not run when set

	Commands CommandStore
	// Active gates command execution on the redundancy state; nil means active.
	Active func() bool
	// LoadBindings reads the connection's tags, commands included.
	LoadBindings func(ctx context.Context) ([]bson.M, error)

	log   drv.ConnLogger
	pub   *publisher
	sec   clientSec
	owner drv.Owner

	bindMu sync.Mutex // serializes rebind
	tags   []*binding // all the tags, those with their scan off too

	mu       sync.Mutex
	bindings []*binding
	scales   map[string]scale // of the command tags, by _id
	cl       *client.Client   // of the session in place, nil without one
	endpoint Endpoint         // of cl, or the one tried

	// io is held for each request, so that commands and reads alternate and
	// the last checks of a command are made right before its write.
	io  sync.Mutex
	seq uint64 // orders the values read (io held)

	gi   atomic.Bool   // an integrity read was asked for
	wake chan struct{} // polls now

	// identFailures counts the sessions lost while identifying the PLC.
	identFailures int

	statsMu sync.Mutex
	stats   Stats

	runMu     sync.Mutex
	runCancel context.CancelFunc
	runDone   chan struct{}
}

// NewConnection prepares a connection; Start runs it.
func NewConnection(cfg Config, sink Sink) *Connection {
	c := &Connection{Cfg: cfg, log: drv.ConnLogger{Prefix: cfg.Name}, pub: newPublisher(cfg, sink),
		wake: make(chan struct{}, 1), scales: map[string]scale{}}
	c.pub.rebind = c.rebind
	c.sec.repeat.Every = repeatEvery
	c.seedIdentity(cfg.StoredIdentity)
	c.stats.Status = "stopped"
	return c
}

func (c *Connection) stat(f func(s *Stats)) {
	c.statsMu.Lock()
	f(&c.stats)
	c.statsMu.Unlock()
}

// StatsDoc is the statistics document, and whether the PLC is connected.
func (c *Connection) StatsDoc() (bson.M, bool) {
	c.mu.Lock()
	tags := len(c.bindings)
	c.mu.Unlock()
	c.statsMu.Lock()
	s := c.stats
	c.statsMu.Unlock()
	return bson.M{
		"status": s.Status, "address": s.Address, "pduSize": s.PDUSize, "cpuState": s.CPUState, "tags": tags,
		"tagsRefused": s.Refused, "sessions": s.Sessions, "reads": s.Reads, "writes": s.Writes, "errors": s.Errors,
		"timeouts": s.Timeouts, "exceptions": s.Exceptions, "giCount": s.GiCount, "lastError": s.LastError,
	}, s.Status == "connected"
}

func (c *Connection) countError(err error) {
	c.stat(func(s *Stats) {
		switch {
		case isAnswer(err):
			s.Exceptions++
		case isTimeout(err):
			s.Timeouts++
		default:
			s.Errors++
		}
		s.LastError = errText(err)
	})
}

// isAnswer reports an error the PLC answered: the link works.
func isAnswer(err error) bool {
	var e *wire.S7Error
	return errors.As(err, &e)
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout()
}

// jobRefused reports a whole request refused, not one of its items.
func jobRefused(err error) bool {
	var e *wire.S7Error
	return errors.As(err, &e) && e.Class != 0
}

// accessOff reports the answer of a CPU that serves no reads or writes at all:
// an S7-1200 or S7-1500 without PUT/GET access.
func accessOff(err error) bool {
	var e *wire.S7Error
	return errors.As(err, &e) && (e.Class == 0x81 || e.Class == 0x83) && e.Code == 0x04
}

// SetBindings replaces the tags from realtimeData documents.
func (c *Connection) SetBindings(docs []bson.M) {
	var tags []*binding
	scales := map[string]scale{}
	for _, doc := range docs {
		if jsmongo.GetString(doc, "origin", "") == "command" {
			scales[drv.AnyString(doc["_id"])] = scale{finite(drv.Num(doc, "kconv1", 1), 1), finite(drv.Num(doc, "kconv2", 0), 0)}
			continue
		}
		b, err := newBinding(doc)
		if err != nil {
			c.log.Info(fmt.Sprintf("skipping tag %s - %v", jsmongo.GetString(doc, "tag", ""), err))
			continue
		}
		tags = append(tags, b)
	}
	c.mu.Lock()
	c.scales = scales
	c.mu.Unlock()
	c.bindMu.Lock()
	c.tags = tags
	c.bindMu.Unlock()
	c.rebind()
}

func newBinding(doc bson.M) (*binding, error) {
	a, err := ParseAddress(fieldStr(doc, "protocolSourceObjectAddress"))
	if err != nil {
		return nil, err
	}
	t, err := ParseType(fieldStr(doc, "protocolSourceASDU"), a)
	if err != nil {
		return nil, err
	}
	b := &binding{ID: doc["_id"], Tag: jsmongo.GetString(doc, "tag", ""), Addr: a, Type: t, Asdu: t.String()}
	b.key = fmt.Sprintf("%s|%s|%s", drv.AnyString(b.ID), a, t)
	return b, nil
}

// rebind polls the tags whose scan is not off.
func (c *Connection) rebind() {
	c.bindMu.Lock()
	defer c.bindMu.Unlock()
	var list []*binding
	keep := map[string]*binding{}
	now := time.Now()
	for _, b := range c.tags {
		if c.pub.gate.Off(now, drv.AnyString(b.ID)) || keep[b.key] != nil {
			continue
		}
		list = append(list, b)
		keep[b.key] = b
	}
	c.mu.Lock()
	changed := len(list) != len(c.bindings)
	for _, b := range c.bindings {
		changed = changed || keep[b.key] == nil
	}
	c.bindings = list
	online := c.cl != nil
	c.mu.Unlock()
	c.pub.forget(keep)
	if !changed {
		return
	}
	jslog.Log(jslog.LevelBasic, "%s: %d tags", c.Cfg.Name, len(list))
	c.requestGI()
	if !online {
		c.invalidate()
	}
}

func fieldStr(doc bson.M, key string) string {
	if doc[key] == nil {
		return ""
	}
	return drv.AnyString(doc[key])
}

// Reload reads the tags again through LoadBindings.
func (c *Connection) Reload(ctx context.Context) error {
	if c.LoadBindings == nil {
		return nil
	}
	docs, err := c.LoadBindings(ctx)
	if err != nil {
		return err
	}
	c.SetBindings(docs)
	return nil
}

func (c *Connection) currentBindings() []*binding {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bindings
}

// session is the client in place, nil without a session, and the endpoint.
func (c *Connection) session() (*client.Client, Endpoint) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cl, c.endpoint
}

func (c *Connection) setSession(cl *client.Client, e Endpoint) {
	c.mu.Lock()
	c.cl, c.endpoint = cl, e
	c.mu.Unlock()
}

// poke polls now.
func (c *Connection) poke() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// requestGI publishes every tag again, with the next read.
func (c *Connection) requestGI() {
	c.gi.Store(true)
	c.poke()
}

// Start runs the connection in the background. One already running (kept
// running while inactive) publishes every value again.
func (c *Connection) Start() {
	c.runMu.Lock()
	defer c.runMu.Unlock()
	c.pub.enable(true)
	if c.runCancel != nil {
		if cl, _ := c.session(); cl == nil {
			c.invalidate()
		}
		c.requestGI()
		return
	}
	c.launch()
}

// StartStandby runs the connection on a node that is not yet active, with
// keepProtocolRunningWhileInactive: it communicates and publishes nothing until
// Start.
func (c *Connection) StartStandby() {
	c.runMu.Lock()
	defer c.runMu.Unlock()
	if c.runCancel == nil {
		c.launch()
	}
}

// launch starts the goroutines of the connection, with runMu held.
func (c *Connection) launch() {
	if c.ConfigErr != nil {
		jslog.Log(jslog.LevelNoLog, "%s: not started: %v", c.Cfg.Name, c.ConfigErr)
		c.stat(func(s *Stats) { s.Status, s.LastError = "configuration error", c.ConfigErr.Error() })
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.runCancel = cancel
	c.runDone = make(chan struct{})
	done := c.runDone
	go func() {
		defer close(done)
		var wg sync.WaitGroup
		wg.Go(func() { c.pub.run(ctx) })
		if c.Cfg.CommandsEnabled && c.Commands != nil {
			wg.Go(func() {
				c.Commands.Watch(ctx, c.Cfg.ConnNumber, func(doc bson.M) { c.HandleCommand(ctx, doc) })
			})
		}
		c.run(ctx)
		wg.Wait()
	}()
}

// Suspend ends the connection on a node that becomes inactive, or only stops
// publishing with keepProtocolRunningWhileInactive.
func (c *Connection) Suspend() {
	c.owner.Revoke()
	if !c.Cfg.KeepProtocolRunningWhileInactive {
		c.Stop()
	}
	c.pub.enable(false)
}

// Stop ends the connection and waits for it.
func (c *Connection) Stop() {
	c.runMu.Lock()
	defer c.runMu.Unlock()
	if c.runCancel == nil {
		return
	}
	c.runCancel()
	<-c.runDone
	c.runCancel, c.runDone = nil, nil
	c.stat(func(s *Stats) { s.Status = "stopped" })
}

const (
	backoffMin = time.Second
	backoffMax = 30 * time.Second
)

// run keeps a session with one of the endpoints. The next endpoint is tried at
// once when one fails, and all of them again after a back-off.
func (c *Connection) run(ctx context.Context) {
	backoff, tried := backoffMin, 0
	next := 0
	for ctx.Err() == nil {
		e := c.Cfg.Endpoints[next%len(c.Cfg.Endpoints)]
		c.setSession(nil, e)
		c.stat(func(s *Stats) { s.Status, s.Address = "connecting", e.String() })
		up, err := c.serve(ctx, e)
		c.stat(func(s *Stats) { s.Status, s.PDUSize, s.CPUState, s.Refused = "disconnected", 0, "", 0 })
		if ctx.Err() != nil {
			return
		}
		c.countError(err)
		c.invalidate()
		if accessOff(err) {
			c.secAccessOff(e, err)
		}
		if up {
			jslog.Log(jslog.LevelBasic, "%s: connection to %s lost: %v", c.Cfg.Name, e, errText(err))
			backoff, tried = backoffMin, 0
		} else {
			level := jslog.LevelDetailed
			if backoff == backoffMin {
				level = jslog.LevelBasic
			}
			jslog.Log(level, "%s: no connection to %s: %v", c.Cfg.Name, e, errText(err))
			next++
			tried++
			if tried < len(c.Cfg.Endpoints) {
				continue
			}
			tried = 0
		}
		sleepCtx(ctx, backoff)
		if !up {
			backoff = min(backoff*2, backoffMax)
		}
	}
}

// invalidate publishes every tag as invalid.
func (c *Connection) invalidate() {
	c.io.Lock()
	c.seq++
	seq := c.seq
	c.io.Unlock()
	for _, b := range c.currentBindings() {
		c.pub.put(b, unread, cotSpontaneous, false, seq)
	}
}

// serve connects to an endpoint and polls it until the session ends. up is
// false when the PLC never answered a read.
func (c *Connection) serve(ctx context.Context, e Endpoint) (up bool, err error) {
	cl, err := c.Cfg.newClient(e)
	if err != nil {
		return false, err
	}
	defer cl.Close()
	if err := cl.Connect(ctx); err != nil {
		return false, err
	}
	p := &poller{c: c, cl: cl, pdu: cl.ConnectionInfo().PDUSize, alone: map[string]bool{}, refused: map[string]bool{}}
	jslog.Log(jslog.LevelBasic, "%s: connected to %s, rack %d slot %d, PDU of %d bytes", c.Cfg.Name, e, c.Cfg.Rack, c.Cfg.Slot, p.pdu)
	c.stat(func(s *Stats) { s.Sessions++; s.PDUSize = p.pdu })
	if err := p.identify(ctx, e); err != nil {
		return false, err
	}
	c.gi.Store(true)
	var lastGI, nextPoll time.Time
	for {
		gi := c.gi.Swap(false) || time.Since(lastGI) >= c.Cfg.GiInterval
		start := time.Now()
		if err := p.cycle(ctx, gi); err != nil {
			return up, err
		}
		if !up {
			up = true
			c.setSession(cl, e)
			defer c.setSession(nil, e)
			c.stat(func(s *Stats) { s.Status = "connected" })
		}
		if gi {
			lastGI = start
			c.stat(func(s *Stats) { s.GiCount++ })
			if err := p.checkState(ctx, e); err != nil {
				return true, err
			}
		}
		nextPoll = start.Add(c.Cfg.PollingInterval)
		t := time.NewTimer(time.Until(nextPoll))
		select {
		case <-ctx.Done():
		case <-c.wake:
		case <-t.C:
		}
		t.Stop()
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
	}
}

// --- reading ----------------------------------------------------------------

// poller reads the tags in one session.
type poller struct {
	c   *Connection
	cl  *client.Client
	pdu int
	// alone are the tags read on their own, because a read that joined them
	// with others was refused; refused those the PLC does not let read, tried
	// again with each integrity read. By binding key.
	alone, refused map[string]bool

	noState bool // the PLC does not tell its operating mode
}

// readItems is the most reads of one request.
const readItems = 20

// maxData is the data of a read that fits one answer.
func (p *poller) maxData() int { return p.pdu - 18 }

// cycle reads the tags once; with gi it publishes them all. The error is not
// nil when the session is over.
func (p *poller) cycle(ctx context.Context, gi bool) error {
	all := p.c.currentBindings()
	var tags []*binding
	alone := map[string]bool{}
	for _, b := range all {
		if p.refused[b.key] && !gi {
			continue
		}
		if p.alone[b.key] || p.refused[b.key] {
			alone[b.key] = true
		}
		tags = append(tags, b)
	}
	if len(tags) == 0 {
		return p.alive(ctx)
	}
	split, err := p.read(ctx, planReads(tags, p.c.Cfg.MaxGap, p.maxData(), alone), gi)
	if err != nil {
		return err
	}
	// The refused reads of several tags, one read for each tag.
	for _, b := range split {
		single := map[string]bool{}
		for _, t := range b.tags {
			single[t.key] = true
		}
		if _, err := p.read(ctx, planReads(b.tags, 0, p.maxData(), single), gi); err != nil {
			return err
		}
		found := false
		for _, t := range b.tags {
			found = found || p.refused[t.key]
		}
		if !found { // no tag is to blame: they cannot be read together
			for _, t := range b.tags {
				p.alone[t.key] = true
			}
		}
	}
	n := 0
	for _, b := range all {
		if p.refused[b.key] {
			n++
		}
	}
	p.c.stat(func(s *Stats) { s.Refused = n })
	return nil
}

// alive reads a byte when there is nothing else to read, to notice a dead link.
func (p *poller) alive(ctx context.Context) error {
	r, _, err := p.request(ctx, []*block{{area: model.AreaMerkers, size: 1}})
	if err != nil {
		return err
	}
	if cause := r[0].Cause; cause != nil && (!isAnswer(cause) || accessOff(cause)) {
		return cause
	}
	return nil
}

// request sends one read request.
func (p *poller) request(ctx context.Context, blocks []*block) ([]*client.ReadResult, uint64, error) {
	addrs := make([]model.Address, len(blocks))
	for i, b := range blocks {
		addrs[i] = b.address()
	}
	p.c.io.Lock()
	defer p.c.io.Unlock()
	p.c.seq++
	res, err := p.cl.ReadMulti(ctx, addrs)
	p.c.stat(func(s *Stats) { s.Reads++ })
	return res, p.c.seq, err
}

// read reads blocks and publishes their tags. It returns the refused blocks of
// several tags; the tags of the others refused are published as invalid.
func (p *poller) read(ctx context.Context, blocks []*block, gi bool) (split []*block, err error) {
	for len(blocks) > 0 {
		n := p.fit(blocks)
		group := blocks[:n]
		blocks = blocks[n:]
		res, seq, err := p.request(ctx, group)
		if err != nil {
			return nil, err
		}
		if n > 1 && jobRefused(res[0].Cause) && !accessOff(res[0].Cause) {
			// The whole request was refused and one of the reads may be to
			// blame: each on its own.
			for _, b := range group {
				one, seq, err := p.request(ctx, []*block{b})
				if err != nil {
					return nil, err
				}
				if split, err = p.result(b, one[0], seq, gi, split); err != nil {
					return nil, err
				}
			}
			continue
		}
		for i, b := range group {
			if split, err = p.result(b, res[i], seq, gi, split); err != nil {
				return nil, err
			}
		}
	}
	return split, nil
}

// fit is how many of the blocks fit one request.
func (p *poller) fit(blocks []*block) int {
	n, answer := 0, 0
	for _, b := range blocks {
		answer += 4 + b.size*b.unit() + b.size*b.unit()%2
		if n > 0 && (n == readItems || answer > p.pdu-14 || 12*(n+1) > p.pdu-12) {
			break
		}
		n++
	}
	return n
}

// result publishes the tags of a block that was read. The error is not nil
// when the session is over.
func (p *poller) result(b *block, r *client.ReadResult, seq uint64, gi bool, split []*block) ([]*block, error) {
	cot := cotSpontaneous
	if gi {
		cot = cotInterrogate
	}
	if r.OK() {
		for _, t := range b.tags {
			delete(p.refused, t.key)
			p.c.pub.put(t, t.Type.Decode(b.raw(t, r.Data), t.Addr.Bit), cot, gi, seq)
		}
		return split, nil
	}
	err := r.Err()
	if r.Status == client.ReadStatusRejected && r.Cause == nil {
		err = &wire.S7Error{Code: r.ReturnCode, Message: wire.ItemReturnCodeString(r.ReturnCode)}
	}
	if r.Cause != nil && !isAnswer(r.Cause) {
		p.c.secBadResponse(p.cl, r.Cause)
		// An answer to another request means that the answers are out of step;
		// a malformed one is only about this read.
		var other *client.PDURefMismatchError
		if !errors.Is(r.Cause, client.ErrProtocolFailure) || errors.As(r.Cause, &other) {
			return split, r.Cause
		}
	}
	if accessOff(err) {
		return split, err
	}
	p.c.countError(err)
	if len(b.tags) > 1 {
		return append(split, b), nil
	}
	for _, t := range b.tags {
		if !p.refused[t.key] {
			p.refused[t.key] = true
			jslog.Log(jslog.LevelBasic, "%s: tag %s (%s) cannot be read: %s", p.c.Cfg.Name, t.Tag, t.Addr, errText(err))
			p.c.secReadRefused(t, err)
		}
		p.c.pub.put(t, unread, cot, gi, seq)
	}
	return split, nil
}

// errText is an error as shown in results, statistics and the log.
func errText(err error) string {
	var e *wire.S7Error
	switch {
	case err == nil:
		return ""
	case errors.Is(err, client.ErrOutcomeUnknown):
		return "no confirmation from the PLC, the command may have been executed"
	case accessOff(err):
		return "the PLC serves no read or write requests: enable PUT/GET access in the protection settings of the CPU"
	case errors.As(err, &e):
		if e.Class != 0 {
			return fmt.Sprintf("refused by the PLC: %s (0x%02X%02X)", strings.TrimSpace(e.Message), e.Class, e.Code)
		}
		switch e.Code {
		case 0x03:
			return "refused by the PLC: access denied"
		case 0x05:
			return "refused by the PLC: the address does not exist or is past the end of the data block"
		case 0x0A:
			return "refused by the PLC: the data block does not exist or has optimized access"
		}
		return fmt.Sprintf("refused by the PLC: %s (0x%02X)", strings.TrimSpace(e.Message), e.Code)
	case isTimeout(err):
		return "timeout: " + err.Error()
	}
	return err.Error()
}

// finite is f, or def when it is not a number.
func finite(f, def float64) float64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return def
	}
	return f
}
