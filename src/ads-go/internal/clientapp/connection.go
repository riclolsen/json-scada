/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Connection: one AMS router, with one TCP connection for all its runtimes. A
// goroutine keeps the session, with a back-off while the router does not
// answer; in a session each AMS port that the tags use has a poller
// (reader.go).

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"ads-go/internal/drv"

	"github.com/otfabric/go-ads/client"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Stats are the counters published in stats.
type Stats struct {
	Status     string // connecting, connected, disconnected, stopped, configuration error
	Endpoint   string
	NetID      string
	LocalNetID string
	Single     bool // one request for each variable
	Sessions   int64
	Reads      int64 // read requests
	Errors     int64 // variables and requests that failed
	Timeouts   int64
	GiCount    int64
	PollMs     int64 // duration of the last poll
	Overruns   int64 // polls longer than pollingInterval
	CommandsOk,
	CommandsFailed int64
	Samples        int64 // notifications published
	SamplesLost    int64
	ProgramChanges int64
	LastError      string
}

// runtimeStats is what stats.runtimes has for one AMS port.
type runtimeStats struct {
	State   string
	Tags    int
	Refused int
	Reasons []string // of the refused tags, the first ones

	Subscribed, Polled int // variables
	Revision           string
	RevisionSupported  bool
}

// binding is one supervised tag.
type binding struct {
	ID   any
	Tag  string
	Port uint16
	Addr Address
	Asdu string // protocolSourceASDU
	size int    // of a direct address
	key  string // identifies the tag and what it reads
}

// Connection is one ADS client connection.
type Connection struct {
	Cfg       Config
	ConfigErr error // the connection is not run when set

	// LoadBindings reads the connection's tags.
	LoadBindings func(ctx context.Context) ([]bson.M, error)

	// Tags is where automatic tags are made; nil: none are.
	Tags  TagStore
	tagMu sync.Mutex // one runtime creates tags at a time
	sec   clientSec

	// Commands is where commands come from; nil: none are watched.
	Commands CommandStore
	// Active gates command execution on the redundancy state; nil means active.
	Active func() bool
	owner  drv.Owner
	// cmdTypes is used by the command worker only.
	cmdTypes map[uint16]cachedTypes

	log drv.ConnLogger
	pub *publisher

	bindMu sync.Mutex // serializes rebind
	tags   []*binding // all the tags, those with their scan off too

	mu       sync.Mutex
	bindings []*binding
	version  uint64           // of bindings
	scales   map[string]scale // of the command tags, by _id
	live     *session         // the session that is open, or nil
	online   bool
	giGen    uint64        // integrity reads asked for
	wake     chan struct{} // closed and replaced to poll now

	seq atomic.Uint64 // orders the values read

	sumMu sync.Mutex
	sums  map[Endpoint]sums
	mutes map[Endpoint]mute

	statsMu  sync.Mutex
	stats    Stats
	runtimes map[uint16]runtimeStats

	runMu     sync.Mutex
	runCancel context.CancelFunc
	runDone   chan struct{}
}

// NewConnection prepares a connection; Start runs it.
func NewConnection(cfg Config, sink Sink) *Connection {
	c := &Connection{Cfg: cfg, log: drv.ConnLogger{Prefix: cfg.Name}, pub: newPublisher(cfg, sink),
		wake: make(chan struct{}), runtimes: map[uint16]runtimeStats{}, sums: map[Endpoint]sums{}, mutes: map[Endpoint]mute{},
		cmdTypes: map[uint16]cachedTypes{}, scales: map[string]scale{}}
	c.pub.rebind = c.rebind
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
	identity := c.peerIdentity()
	c.mu.Lock()
	tags := len(c.bindings)
	c.mu.Unlock()
	c.statsMu.Lock()
	defer c.statsMu.Unlock()
	s := c.stats
	runtimes, refused, reasons := bson.M{}, 0, []string{}
	for port, r := range c.runtimes {
		runtimes[fmt.Sprint(port)] = bson.M{"state": r.State, "tags": r.Tags, "tagsRefused": r.Refused,
			"subscribed": r.Subscribed, "polled": r.Polled, "revision": r.Revision, "revisionSupported": r.RevisionSupported}
		refused += r.Refused
		reasons = append(reasons, r.Reasons...)
	}
	slices.Sort(reasons)
	doc := bson.M{
		"status": s.Status, "endpoint": s.Endpoint, "amsNetId": s.NetID, "localAmsNetId": s.LocalNetID,
		"singleRequests": s.Single,
		"runtimes":       runtimes, "tags": tags, "tagsRefused": refused, "refusedReasons": reasons[:min(len(reasons), 20)],
		"sessions": s.Sessions, "reads": s.Reads, "errors": s.Errors, "timeouts": s.Timeouts, "giCount": s.GiCount,
		"pollMs": s.PollMs, "pollOverruns": s.Overruns, "lastError": s.LastError,
		"commandsOk": s.CommandsOk, "commandsFailed": s.CommandsFailed,
		"samples": s.Samples, "samplesLost": s.SamplesLost, "programChanges": s.ProgramChanges,
	}
	if identity != nil {
		doc["peerIdentity"] = identity
	}
	return doc, s.Status == "connected"
}

// countError counts a failure and shows it in lastError.
func (c *Connection) countError(err error, text string) {
	c.stat(func(s *Stats) {
		if isTimeout(err) {
			s.Timeouts++
		} else {
			s.Errors++
		}
		s.LastError = text
	})
}

// SetBindings replaces the tags from realtimeData documents.
func (c *Connection) SetBindings(docs []bson.M) {
	var tags []*binding
	scales := map[string]scale{}
	for _, doc := range docs {
		if jsmongo.GetString(doc, "origin", "") == "command" {
			// commands read nothing: their tags only give the conversion
			scales[drv.AnyString(doc["_id"])] = scale{finite(drv.Num(doc, "kconv1", 1), 1), finite(drv.Num(doc, "kconv2", 0), 0)}
			continue
		}
		b, err := newBinding(doc, c.Cfg.AmsPort)
		if err != nil {
			c.log.Info(fmt.Sprintf("skipping tag %s - %v", jsmongo.GetString(doc, "tag", ""), err))
			continue
		}
		tags = append(tags, b)
	}
	c.bindMu.Lock()
	c.tags = tags
	c.bindMu.Unlock()
	c.mu.Lock()
	c.scales = scales
	c.mu.Unlock()
	c.rebind()
}

func newBinding(doc bson.M, defPort uint16) (*binding, error) {
	a, err := ParseAddress(fieldStr(doc, "protocolSourceObjectAddress"))
	if err != nil {
		return nil, err
	}
	port, err := parseAmsPort(fieldStr(doc, "protocolSourceCommonAddress"), defPort)
	if err != nil {
		return nil, err
	}
	b := &binding{ID: doc["_id"], Tag: jsmongo.GetString(doc, "tag", ""), Port: port, Addr: a,
		Asdu: fieldStr(doc, "protocolSourceASDU")}
	if a.Direct() {
		if b.Asdu == "" {
			return nil, fmt.Errorf("address %s: a direct address needs its type in protocolSourceASDU", a)
		}
		if b.size, err = directSize(b.Asdu, a); err != nil {
			return nil, err
		}
	}
	b.key = fmt.Sprintf("%s|%d|%s|%s", drv.AnyString(b.ID), port, a.id(), b.Asdu)
	return b, nil
}

// directSize is the size of an elementary type at a direct address.
func directSize(typ string, a Address) (int, error) {
	n, err := sizeOf(typ)
	if err != nil {
		return 0, fmt.Errorf("address %s: type %s: %w", a, typ, err)
	}
	if n > maxSize {
		return 0, fmt.Errorf("address %s: type %s takes %d bytes, more than %d", a, typ, n, maxSize)
	}
	if a.Size != 0 && a.Size != n {
		return 0, fmt.Errorf("address %s holds %d bytes, type %s takes %d", a, a.Size, typ, n)
	}
	return n, nil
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
	if changed {
		// before the pollers see the list, or their first values would be refused
		c.pub.bind(keep)
		c.bindings = list
		c.version++
	}
	online := c.online
	c.mu.Unlock()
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
	switch v := doc[key].(type) {
	case nil:
		return ""
	case float64:
		if !math.IsNaN(v) {
			return drv.JSNumberString(v)
		}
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

func (c *Connection) currentBindings() ([]*binding, uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bindings, c.version
}

// signal is what the pollers wait on: the integrity reads asked for, and the
// channel closed to poll now.
func (c *Connection) signal() (uint64, <-chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.giGen, c.wake
}

// requestGI publishes every tag again, with the next read.
func (c *Connection) requestGI() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.giGen++
	close(c.wake)
	c.wake = make(chan struct{})
}

// health sets the connection online when a runtime of its tags is there.
func (c *Connection) health() {
	c.statsMu.Lock()
	defer c.statsMu.Unlock() // held so that pollers do not cross each other
	on := false
	for _, r := range c.runtimes {
		on = on || r.State != "missing"
	}
	c.setOnline(on)
	if on {
		c.stats.Status = "connected"
	} else if c.stats.Status == "connected" {
		c.stats.Status = "disconnected"
	}
}

func (c *Connection) setLive(s *session) {
	c.mu.Lock()
	c.live = s
	c.mu.Unlock()
}

// current is the session commands can be sent on: open, with a runtime that
// answers.
func (c *Connection) current() *session {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.online {
		return nil
	}
	return c.live
}

func (c *Connection) setOnline(on bool) {
	c.mu.Lock()
	c.online = on
	c.mu.Unlock()
}

// Start runs the connection in the background. One already running (kept
// running while inactive) publishes every value again.
func (c *Connection) Start() {
	c.runMu.Lock()
	defer c.runMu.Unlock()
	c.pub.enable(true)
	if c.runCancel != nil {
		c.mu.Lock()
		online := c.online
		c.mu.Unlock()
		if !online {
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
	c.Revoke()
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

// invalidate publishes every tag as invalid.
func (c *Connection) invalidate() {
	seq := c.seq.Add(1)
	list, _ := c.currentBindings()
	for _, b := range list {
		c.pub.put(b, b.Asdu, unread, cotSpontaneous, false, seq)
	}
}

const (
	backoffMin = time.Second
	backoffMax = 30 * time.Second
	// sessionStable is how long a session lasts to start the back-off anew.
	sessionStable = time.Minute
	// sessionShort sessions in a row are a sign of another client on the host.
	sessionShort = 10 * time.Second
)

// run keeps a session with one of the endpoints. The next endpoint is tried at
// once when one fails, and all of them again after a back-off.
func (c *Connection) run(ctx context.Context) {
	backoff, tried, next, short := backoffMin, 0, 0, 0
	for ctx.Err() == nil {
		e := c.Cfg.Endpoints[next%len(c.Cfg.Endpoints)]
		c.stat(func(s *Stats) { s.Status, s.Endpoint = "connecting", e.String() })
		start := time.Now()
		s, err := c.serve(ctx, e)
		c.setOnline(false)
		c.stat(func(st *Stats) { st.Status = "disconnected" })
		c.statsMu.Lock()
		clear(c.runtimes)
		c.statsMu.Unlock()
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, errSingle) || errors.Is(err, errMute) {
			// The same endpoint. A router can leave a connection made right
			// after another one unanswered.
			sleepCtx(ctx, backoffMin)
			continue
		}
		lasted := time.Since(start)
		text := s.errText(err)
		up := s.up.Load()
		if up && lasted < sessionShort {
			short++
		} else if up {
			short = 0
		}
		if short >= 3 {
			text += " - sessions keep ending: another ADS program on this host may use the same router"
		}
		c.countError(err, text)
		c.secSessionError(e, err)
		c.invalidate()
		level := jslog.LevelDetailed
		if up || backoff == backoffMin {
			level = jslog.LevelBasic
		}
		jslog.Log(level, "%s: session with %s ended: %s", c.Cfg.Name, e, text)
		switch {
		case up && lasted >= sessionStable:
			backoff, tried = backoffMin, 0
		case !up:
			next++
			tried++
			if tried < len(c.Cfg.Endpoints) {
				continue
			}
			tried = 0
		}
		sleepCtx(ctx, backoff)
		backoff = min(backoff*2, backoffMax)
	}
}

// ports are the AMS ports of the tags; the default one without tags, to
// notice a dead link.
func (c *Connection) ports() []uint16 {
	list, _ := c.currentBindings()
	var out []uint16
	for _, b := range list {
		if !slices.Contains(out, b.Port) {
			out = append(out, b.Port)
		}
	}
	if len(out) == 0 {
		out = []uint16{c.Cfg.AmsPort}
	}
	return out
}

// serve connects to an endpoint and polls its runtimes until the session ends.
func (c *Connection) serve(ctx context.Context, e Endpoint) (s *session, err error) {
	s = &session{c: c, e: e}
	if err := s.dial(ctx); err != nil {
		return s, err
	}
	defer s.close()
	c.setLive(s)
	defer c.setLive(nil)

	sctx, cancel := context.WithCancel(ctx)
	defer cancel()
	failed := make(chan error, 1)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()

	type poller struct{ retire, done chan struct{} }
	running := map[uint16]poller{}
	for {
		_, wake := c.signal()
		ports := c.ports()
		for port, p := range running {
			if slices.Contains(ports, port) {
				continue
			}
			close(p.retire)
			<-p.done
			delete(running, port)
			c.statsMu.Lock()
			delete(c.runtimes, port)
			c.statsMu.Unlock()
			c.health()
		}
		for _, port := range ports {
			if _, ok := running[port]; ok {
				continue
			}
			p := poller{make(chan struct{}), make(chan struct{})}
			running[port] = p
			r := s.newRuntime(port)
			r.retire = p.retire
			wg.Go(func() {
				defer close(p.done)
				if err := r.run(sctx); err != nil && sctx.Err() == nil {
					select {
					case failed <- err:
					default:
					}
				}
			})
		}
		select {
		case <-ctx.Done():
			return s, ctx.Err()
		case err := <-failed:
			return s, err
		case <-s.cl.Done():
			// a request says more about why than the connection does
			select {
			case err := <-failed:
				return s, err
			case <-time.After(100 * time.Millisecond):
			}
			return s, fmt.Errorf("%w: %w", client.ErrConnectionLost, s.cl.Err())
		case <-wake:
		}
	}
}

// finite is f, or def when it is not a number.
func finite(f, def float64) float64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return def
	}
	return f
}
