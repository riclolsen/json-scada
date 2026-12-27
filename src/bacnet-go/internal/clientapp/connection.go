/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Connection: one BACnet/IP socket and the devices reached through it. It
// opens the socket, finds the devices and runs one goroutine per device.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"sync"
	"time"

	"bacnet-go/internal/drv"

	"github.com/otfabric/go-bacnet"
	"github.com/otfabric/go-bacnet/apdu"
	"github.com/otfabric/go-bacnet/client"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Stats are the counters published in stats.
type Stats struct {
	Status      string // connecting, connected, disconnected, stopped, configuration error
	Local       string
	Reads       int64
	Writes      int64
	COVNotifs   int64
	Errors      int64
	Timeouts    int64
	Exceptions  int64
	GiCount     int64
	Discoveries int64
	LastError   string
}

// binding is one supervised tag.
type binding struct {
	ID   any
	Tag  string
	Dev  uint32
	Addr Address
	Asdu string
	key  string // identifies the tag and what it reads
}

// objectRef names an object of a device.
type objectRef struct {
	dev uint32
	obj bacnet.ObjectIdentifier
}

// Connection is one BACNET client connection.
type Connection struct {
	Cfg       Config
	ConfigErr error // the connection is not run when set

	Commands CommandStore
	// Active gates command execution on the redundancy state; nil means active.
	Active func() bool
	Tags   TagStore
	// LoadBindings reads the connection's supervised tags.
	LoadBindings func(ctx context.Context) ([]bson.M, error)

	log drv.ConnLogger
	pub *publisher
	sec clientSec

	bindMu sync.Mutex // serializes rebind
	tags   []*binding // all the tags, those with their scan off too

	mu       sync.Mutex
	bindings map[uint32][]*binding    // by device instance
	present  map[objectRef][]*binding // those of a whole present value
	devices  map[uint32]*device
	orphans  map[uint32]bool // devices of tags published invalid for lack of the device

	tagMu sync.Mutex // serializes tag creation

	rescan chan struct{} // asks for a discovery: a device was lost

	statsMu sync.Mutex
	stats   Stats

	seqMu sync.Mutex
	seq   uint64

	runMu     sync.Mutex
	runCancel context.CancelFunc
	runDone   chan struct{}
}

// NewConnection prepares a connection; Start runs it.
func NewConnection(cfg Config, sink Sink) *Connection {
	c := &Connection{Cfg: cfg, log: drv.ConnLogger{Prefix: cfg.Name}, pub: newPublisher(cfg, sink),
		bindings: map[uint32][]*binding{}, devices: map[uint32]*device{}, orphans: map[uint32]bool{},
		rescan: make(chan struct{}, 1)}
	c.pub.rebind = c.rebind
	c.sec.repeat.Every = repeatEvery
	c.seedIdentity(cfg.StoredIdentity)
	c.stats.Status = "stopped"
	return c
}

// nextSeq orders acquired values: taken when a read starts or a notification
// arrives.
func (c *Connection) nextSeq() uint64 {
	c.seqMu.Lock()
	defer c.seqMu.Unlock()
	c.seq++
	return c.seq
}

func (c *Connection) stat(f func(s *Stats)) {
	c.statsMu.Lock()
	f(&c.stats)
	c.statsMu.Unlock()
}

// StatsDoc is the statistics document, and whether a device is online.
func (c *Connection) StatsDoc() (bson.M, bool) {
	c.statsMu.Lock()
	s := c.stats
	c.statsMu.Unlock()
	var found, online, subs int64
	for _, d := range c.deviceList() {
		found++
		if d.online.Load() {
			online++
		}
		subs += d.activeSubs()
	}
	return bson.M{
		"status": s.Status, "localAddress": s.Local, "devices": found, "devicesOnline": online,
		"covSubscriptions": subs, "covNotifications": s.COVNotifs, "reads": s.Reads, "writes": s.Writes,
		"errors": s.Errors, "timeouts": s.Timeouts, "exceptions": s.Exceptions, "giCount": s.GiCount,
		"discoveries": s.Discoveries, "lastError": s.LastError,
	}, online > 0
}

func (c *Connection) countError(err error) {
	c.stat(func(s *Stats) {
		switch {
		case isAnswer(err):
			s.Exceptions++
		case errors.Is(err, bacnet.ErrTimeout), errors.Is(err, context.DeadlineExceeded):
			s.Timeouts++
		default:
			s.Errors++
		}
		s.LastError = err.Error()
	})
}

// isAnswer reports an error the device answered (Error, Reject, Abort PDU):
// the link works.
func isAnswer(err error) bool {
	var er *bacnet.ErrorResponse
	var re *bacnet.RejectError
	var ab *bacnet.AbortError
	return errors.As(err, &er) || errors.As(err, &re) || errors.As(err, &ab)
}

// linkError reports that the device did not answer or the socket failed. Any
// other error is about one request.
func linkError(err error) bool {
	return errors.Is(err, bacnet.ErrTimeout) || errors.Is(err, bacnet.ErrClosed) ||
		errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

func (c *Connection) deviceList() []*device {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]*device, 0, len(c.devices))
	for _, d := range c.devices {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].inst < out[j].inst })
	return out
}

// SetBindings replaces the tag bindings from realtimeData documents.
func (c *Connection) SetBindings(docs []bson.M) {
	var tags []*binding
	for _, doc := range docs {
		tag := jsmongo.GetString(doc, "tag", "")
		addr, err := ParseAddress(fieldStr(doc, "protocolSourceObjectAddress"))
		if err != nil {
			c.log.Info(fmt.Sprintf("skipping tag %s - %v", tag, err))
			continue
		}
		dev, err := deviceInstance(doc)
		if err != nil {
			c.log.Info(fmt.Sprintf("skipping tag %s - %v", tag, err))
			continue
		}
		b := &binding{ID: doc["_id"], Tag: tag, Dev: dev, Addr: addr, Asdu: fieldStr(doc, "protocolSourceASDU")}
		b.key = fmt.Sprintf("%s|%d|%s", drv.AnyString(b.ID), dev, addr.Key())
		tags = append(tags, b)
	}
	c.bindMu.Lock()
	c.tags = tags
	c.bindMu.Unlock()
	c.rebind()
}

// rebind reads and subscribes the tags whose scan is not off.
func (c *Connection) rebind() {
	c.bindMu.Lock()
	defer c.bindMu.Unlock()
	all := map[uint32][]*binding{}
	present := map[objectRef][]*binding{}
	keep := map[string]*binding{}
	now := time.Now()
	for _, b := range c.tags {
		if c.pub.gate.Off(now, drv.AnyString(b.ID)) {
			continue
		}
		all[b.Dev] = append(all[b.Dev], b)
		keep[b.key] = b
		if b.Addr.PresentValue() {
			r := objectRef{b.Dev, b.Addr.Object}
			present[r] = append(present[r], b)
		}
	}
	c.mu.Lock()
	changed := len(c.bindings) != len(all)
	for dev, l := range all {
		if !sameBindings(c.bindings[dev], l) {
			changed = true
			delete(c.orphans, dev)
			if d := c.devices[dev]; d != nil {
				d.requestGI()
			}
		}
	}
	for dev, d := range c.devices {
		if len(all[dev]) == 0 && len(c.bindings[dev]) > 0 {
			d.requestGI()
		}
	}
	c.bindings, c.present = all, present
	c.mu.Unlock()
	c.pub.forget(keep)
	if changed {
		jslog.Log(jslog.LevelBasic, "%s: %d tags of %d devices", c.Cfg.Name, len(keep), len(all))
	}
}

func sameBindings(a, b []*binding) bool {
	if len(a) != len(b) {
		return false
	}
	keys := make(map[string]bool, len(a))
	for _, x := range a {
		keys[x.key] = true
	}
	for _, x := range b {
		if !keys[x.key] {
			return false
		}
	}
	return true
}

// deviceInstance reads protocolSourceCommonAddress.
func deviceInstance(doc bson.M) (uint32, error) {
	v := doc["protocolSourceCommonAddress"]
	f := drv.ToNum(v, v != nil, math.NaN())
	if math.IsNaN(f) || f != math.Trunc(f) || f < 0 || f >= bacnet.MaxObjectInstance {
		return 0, fmt.Errorf("invalid device instance %q in protocolSourceCommonAddress", fieldStr(doc, "protocolSourceCommonAddress"))
	}
	return uint32(f), nil
}

func fieldStr(doc bson.M, key string) string {
	if doc[key] == nil {
		return ""
	}
	return drv.AnyString(doc[key])
}

// Reload reads the bindings again through LoadBindings.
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

// presentBindings are the tags of the present value of an object.
func (c *Connection) presentBindings(inst uint32, o bacnet.ObjectIdentifier) []*binding {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.present[objectRef{inst, o}]
}

func (c *Connection) deviceBindings(inst uint32) []*binding {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bindings[inst]
}

// Start runs the connection in the background. One already running (kept
// running while inactive) publishes every value again.
func (c *Connection) Start() {
	c.runMu.Lock()
	defer c.runMu.Unlock()
	c.pub.enable(true)
	if c.runCancel != nil {
		c.mu.Lock()
		c.orphans = map[uint32]bool{}
		c.mu.Unlock()
		for _, d := range c.deviceList() {
			d.requestGI()
		}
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
	c.stat(func(s *Stats) { s.Status, s.Local = "stopped", "" })
}

const (
	backoffMin = time.Second
	backoffMax = 30 * time.Second
)

// run opens the socket, with a back-off while it cannot be, and serves it.
func (c *Connection) run(ctx context.Context) {
	backoff := backoffMin
	for ctx.Err() == nil {
		c.stat(func(s *Stats) { s.Status = "connecting" })
		cl, err := c.open()
		if err != nil {
			c.countError(err)
			c.stat(func(s *Stats) { s.Status = "disconnected" })
			jslog.Log(jslog.LevelBasic, "%s: cannot open the BACnet/IP socket, retry in %s: %v", c.Cfg.Name, backoff, err)
			c.orphanCheck(true)
			sleepCtx(ctx, backoff)
			backoff = min(backoff*2, backoffMax)
			continue
		}
		c.stat(func(s *Stats) { s.Local = cl.LocalEndpoint().String() })
		jslog.Log(jslog.LevelBasic, "%s: BACnet/IP socket open on %s", c.Cfg.Name, cl.LocalEndpoint())
		c.serve(ctx, cl) // returns when ctx ends
		_ = cl.Close()
	}
}

func (c *Connection) open() (*client.Client, error) {
	opts, err := c.Cfg.clientOptions()
	if err != nil {
		return nil, err
	}
	services := []uint8{apdu.ServiceReadProperty, apdu.ServiceReadPropertyMultiple, apdu.ServiceSubscribeCOV}
	if c.Cfg.CommandsEnabled {
		services = append(services, apdu.ServiceWriteProperty)
	}
	// sending a file needs allowSend, which is apart from commandsEnabled
	if c.Cfg.Files.Enabled {
		services = append(services, apdu.ServiceAtomicReadFile)
		if c.Cfg.Files.AllowSend {
			services = append(services, apdu.ServiceAtomicWriteFile)
		}
	}
	opts = append(opts, client.WithAllowedConfirmedServices(services...), client.WithDiagnosticFunc(c.secDiagnostic))
	if jslog.Level() >= jslog.LevelDebug {
		opts = append(opts, client.WithLogger(slog.New(jslog.NewTextSlogger().Handler()).With("connection", c.Cfg.Name)))
	}
	return client.New(opts...)
}

// Discovery timing.
const (
	rescanMin  = 5 * time.Second
	rescanMax  = 60 * time.Second
	rescanSoon = time.Second // after a device is lost
)

// serve finds the devices and keeps looking for the missing ones until ctx
// ends; then it waits for the device goroutines.
func (c *Connection) serve(ctx context.Context, cl *client.Client) {
	var wg sync.WaitGroup
	defer func() {
		wg.Wait()
		c.mu.Lock()
		c.devices = map[uint32]*device{}
		c.orphans = map[uint32]bool{}
		c.mu.Unlock()
	}()
	if c.Cfg.BBMD != "" {
		rctx, cancel := context.WithTimeout(ctx, 2*c.Cfg.Timeout+time.Second)
		if err := cl.WaitForeignDeviceRegistered(rctx); err != nil && ctx.Err() == nil {
			jslog.Log(jslog.LevelBasic, "%s: not registered with the BBMD %s yet: %v", c.Cfg.Name, c.Cfg.BBMD, err)
			c.countError(err)
		}
		cancel()
	}
	add := func(inst uint32, t client.Target, static string) {
		if d := c.addDevice(cl, inst, t, static); d != nil {
			dctx, cancel := context.WithCancel(ctx)
			wg.Go(func() { defer cancel(); d.run(dctx) })
			wg.Go(func() { d.runCommands(dctx) })
		}
	}
	wait := rescanMin
	for ctx.Err() == nil {
		var missing bool
		if len(c.Cfg.Static) > 0 {
			missing = c.scanStatic(ctx, cl, add)
		} else {
			missing = c.scanBroadcast(ctx, cl, add)
		}
		if ctx.Err() != nil {
			return
		}
		c.orphanCheck(false)
		c.updateStatus()
		next := wait
		if !missing {
			next, wait = c.Cfg.GiInterval, rescanMin
		} else {
			wait = min(wait*2, rescanMax)
		}
		t := time.NewTimer(next)
		select {
		case <-ctx.Done():
		case <-t.C:
		case <-c.rescan:
			sleepCtx(ctx, min(wait, rescanSoon))
		}
		t.Stop()
	}
}

// deviceLost asks for a discovery soon: the device may have moved, or another
// one may have its address.
func (c *Connection) deviceLost() {
	select {
	case c.rescan <- struct{}{}:
	default:
	}
}

func (c *Connection) updateStatus() {
	_, online := c.StatsDoc()
	c.stat(func(s *Stats) {
		s.Status = "disconnected"
		if online {
			s.Status = "connected"
		}
	})
}

// addDevice registers a found device; it returns the new one to run, nil when
// it is not wanted or already known (its address is then updated).
func (c *Connection) addDevice(cl *client.Client, inst uint32, t client.Target, static string) *device {
	if !c.Cfg.wantsDevice(inst) {
		return nil
	}
	c.mu.Lock()
	d := c.devices[inst]
	if d == nil {
		d = newDevice(c, cl, inst, t, static)
		c.devices[inst] = d
		delete(c.orphans, inst)
		c.mu.Unlock()
		jslog.Log(jslog.LevelBasic, "%s: device %d found at %s", c.Cfg.Name, inst, targetText(t))
		return d
	}
	c.mu.Unlock()
	d.observed(t, static)
	return nil
}

// scanStatic asks the configured addresses without a device for their device
// instance. It reports whether some did not answer.
func (c *Connection) scanStatic(ctx context.Context, cl *client.Client, add func(uint32, client.Target, string)) bool {
	served := map[string]bool{}
	for _, d := range c.deviceList() {
		served[d.staticText()] = true
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	missing := false
	sem := make(chan struct{}, 16)
	for _, a := range c.Cfg.Static {
		if served[a.Text] {
			continue
		}
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			c.stat(func(s *Stats) { s.Discoveries++ })
			t, err := a.Target()
			var inst uint32
			if err == nil {
				inst, t, err = c.identifyAddress(ctx, cl, t, a.Routed)
			}
			if err != nil {
				if ctx.Err() == nil {
					c.countError(err)
					jslog.Log(jslog.LevelDetailed, "%s: no device at %s: %v", c.Cfg.Name, a.Text, err)
				}
				mu.Lock()
				missing = true
				mu.Unlock()
				return
			}
			if !c.Cfg.wantsDevice(inst) {
				jslog.Log(jslog.LevelDetailed, "%s: device %d at %s is not in deviceInstances", c.Cfg.Name, inst, a.Text)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			add(inst, t, a.Text)
		})
	}
	wg.Wait()
	return missing
}

// identifyAddress learns the device instance at an address: the
// Object_Identifier of the wildcard device, else the I-Am answer to a Who-Is
// sent to the address.
func (c *Connection) identifyAddress(ctx context.Context, cl *client.Client, t client.Target, routed bool) (uint32, client.Target, error) {
	v, err := cl.ReadProperty(ctx, t, bacnet.AnyDevice(), bacnet.PropertyReference{Identifier: bacnet.PropertyObjectIdentifier})
	if err == nil {
		id, e := bacnet.AsObjectID(v)
		if e == nil && id.Type == bacnet.ObjectTypeDevice && id.Instance < bacnet.MaxObjectInstance {
			// a Who-Is teaches the client the APDU size of the device
			if !routed {
				i := id.Instance
				_ = cl.SendWhoIs(ctx, t.Endpoint, false, client.DiscoveryOptions{LowLimit: &i, HighLimit: &i})
			}
			return id.Instance, t, nil
		}
		err = fmt.Errorf("unexpected device identifier %v", v.ObjectID)
	} else if linkError(err) || routed {
		return 0, t, err
	}
	since := time.Now()
	if e := cl.SendWhoIs(ctx, t.Endpoint, false, client.DiscoveryOptions{}); e != nil {
		return 0, t, e
	}
	for time.Since(since) < c.Cfg.Timeout && sleepCtx(ctx, 50*time.Millisecond) {
		for _, o := range cl.Devices() {
			if o.ImmediatePeer.Equal(t.Endpoint) && !o.LastSeen.Before(since) {
				return o.Instance, o.Target(), nil
			}
		}
	}
	return 0, t, err
}

// scanBroadcast sends a Who-Is and registers the devices that answer. It
// reports whether a device with tags, or of deviceInstances, is missing.
func (c *Connection) scanBroadcast(ctx context.Context, cl *client.Client, add func(uint32, client.Target, string)) bool {
	c.stat(func(s *Stats) { s.Discoveries++ })
	opts := client.DiscoveryOptions{Window: max(c.Cfg.Timeout, 2*time.Second)}
	if l := c.Cfg.DeviceInstances; len(l) > 0 {
		lo, hi := l[0], l[0]
		for _, i := range l {
			lo, hi = min(lo, i), max(hi, i)
		}
		opts.LowLimit, opts.HighLimit = &lo, &hi
	}
	obs, err := cl.Discover(ctx, opts)
	if err != nil && ctx.Err() == nil {
		c.countError(err)
		jslog.Log(jslog.LevelBasic, "%s: Who-Is failed: %v", c.Cfg.Name, err)
	}
	sort.SliceStable(obs, func(i, j int) bool { return obs[i].Instance < obs[j].Instance })
	for _, o := range obs {
		add(o.Instance, o.Target(), "")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, i := range c.Cfg.DeviceInstances {
		if c.devices[i] == nil {
			return true
		}
	}
	for i := range c.bindings {
		if c.devices[i] == nil && c.Cfg.wantsDevice(i) {
			return true
		}
	}
	for _, d := range c.devices {
		if !d.online.Load() {
			return true // it may have moved to another address
		}
	}
	return len(c.devices) == 0
}

// removeDevice forgets a device whose address now answers as another one.
func (c *Connection) removeDevice(d *device) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.devices[d.inst] == d {
		delete(c.devices, d.inst)
		c.orphans[d.inst] = true // its tags are already invalid
	}
}

// orphanCheck publishes, once, as invalid the tags of the devices that were
// not found (all: of every device).
func (c *Connection) orphanCheck(all bool) {
	c.mu.Lock()
	var lists [][]*binding
	for dev, l := range c.bindings {
		if (all || c.devices[dev] == nil) && !c.orphans[dev] {
			c.orphans[dev] = true
			lists = append(lists, l)
			jslog.Log(jslog.LevelBasic, "%s: device %d not found, its %d tags are invalid", c.Cfg.Name, dev, len(l))
		}
	}
	c.mu.Unlock()
	seq := c.nextSeq()
	for _, l := range lists {
		for _, b := range l {
			c.pub.put(b, unread, cotSpontaneous, false, seq)
		}
	}
}

func targetText(t client.Target) string {
	if t.Address.Scope() == bacnet.AddressRemoteStation {
		return fmt.Sprintf("%s via %s", t.Address, t.Endpoint)
	}
	return t.Endpoint.String()
}
