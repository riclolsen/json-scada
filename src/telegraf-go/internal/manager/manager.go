/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package manager

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"telegraf-go/internal/child"
	"telegraf-go/internal/config"
	"telegraf-go/internal/gateway"
	"telegraf-go/internal/mapping"
	"telegraf-go/internal/render"
	"telegraf-go/internal/store"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmodel"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsredundancy"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"
	"github.com/riclolsen/json-scada/src/go-common/jsstats"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

// Settings of the host, which the database cannot change.
const (
	// BinaryEnv is the absolute path of telegraf. The default is the one next
	// to the manager.
	BinaryEnv = "JS_TELEGRAF_BIN"
	// StateDirEnv is where the configurations of the launches are written.
	// The default is a new temporary directory.
	StateDirEnv = "JS_TELEGRAF_STATE_DIR"
)

const bindingsReload = time.Minute

// connection is a connection and what it did.
type connection struct {
	cfg   config.Connection
	store *store.Store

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
}

func (c *connection) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if text := err.Error(); text != c.lastError {
		c.lastError = text
		jslog.Log(jslog.LevelNoLog, "Connection %d: %s", c.cfg.Number, text)
	}
}

// Manager runs one instance of the driver.
type Manager struct {
	cfg      jsconfig.Config
	instance int
	conns    []*connection
	managed  []*connection
	external []*connection

	generation atomic.Uint64 // 0: not collecting; otherwise the float's integer value
	ready      atomic.Bool
	childUp    atomic.Bool
	restarts   atomic.Int64
	changed    chan struct{}
	lost       atomic.Bool // the ownership was lost, not given up

	loopback *gateway.Gateway
	outside  *gateway.Gateway
	address  string // of the loopback listener

	binary   string
	stateDir string
}

// Run collects until ctx ends.
func Run(ctx context.Context, cfg jsconfig.Config, instance int) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()

	cli, db, err := jsmongo.ConnectAndWait(ctx, cfg)
	if err != nil {
		return nil // ended while waiting
	}
	defer func() { _ = cli.Disconnect(context.Background()) }()

	m := &Manager{cfg: cfg, instance: instance, changed: make(chan struct{}, 1)}
	listener, err := m.configure(ctx, db)
	if err != nil {
		return err
	}
	if len(m.conns) == 0 {
		return errors.New("no valid enabled connection")
	}

	cleanup, err := m.listen(listener)
	if err != nil {
		return err
	}
	defer cleanup()

	var loader jsscan.Loader
	for _, c := range m.conns {
		loader.Connections = append(loader.Connections, c.cfg.Number)
	}
	loader.Apply = func(now time.Time, docs []bson.M) {
		for _, c := range m.conns {
			c.store.Suppress(now, docs)
		}
	}
	stats := jsstats.Writer{
		NodeName: cfg.NodeName,
		Timeout:  5 * time.Second,
		OnError: func(e jsstats.Entry, err error) {
			jslog.Log(jslog.LevelNoLog, "Stats write error of %s: %v", e.Label, err)
		},
	}

	ctl := &jsredundancy.Controller{
		Config:         cfg,
		DriverName:     mapping.DriverName,
		InstanceNumber: instance,
		OnDeactivate: func() {
			m.lost.Store(true)
			m.own(0)
		},
		OnInstance: func(db *mongo.Database, inst bson.M, active bool) {
			if !jsmongo.GetBool(inst, "enabled", true) {
				jslog.Log(jslog.LevelNoLog, "The instance was disabled. Exiting.")
				stop()
				return
			}
			g := m.generation.Load()
			if active && g != 0 && uint64(jsmongo.GetDouble(inst, "ownershipGeneration", 0)) != g {
				jslog.Log(jslog.LevelNoLog, "Ownership generation changed by another process")
				m.lost.Store(true)
				m.own(0)
			}
			loader.Tick(db, inst, active)
		},
		OnTick: func(db *mongo.Database) {
			// the keep-alive of this node is written: the generation can be taken
			if m.generation.Load() == 0 && ctx.Err() == nil {
				g, err := m.acquire(ctx, db)
				if err != nil {
					jslog.Log(jslog.LevelNoLog, "Ownership generation not acquired: %v", err)
				} else {
					jslog.Log(jslog.LevelNoLog, "Ownership generation %d", g)
					m.lost.Store(false)
					m.own(g)
				}
			}
			entries := make([]jsstats.Entry, 0, len(m.conns))
			for _, c := range m.conns {
				entries = append(entries, m.entry(c, &loader))
			}
			stats.Write(ctx, db.Collection(jsmongo.ProtocolConnectionsCollectionName), entries)
		},
	}

	var wg sync.WaitGroup
	wg.Go(func() { m.sessions(ctx) })
	wg.Go(func() { ctl.Run(ctx) })
	wg.Wait()
	return nil
}

// configure reads the instance and its connections.
func (m *Manager) configure(ctx context.Context, db *mongo.Database) (*config.Listener, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var inst bson.M
	err := db.Collection(jsmongo.ProtocolDriverInstancesCollectionName).
		FindOne(ctx, jsmodel.InstanceFilter(mapping.DriverName, m.instance)).Decode(&inst)
	if err != nil {
		return nil, fmt.Errorf("instance %d of %s: %w", m.instance, mapping.DriverName, err)
	}
	if err := CheckInstance(inst, m.cfg.NodeName); err != nil {
		return nil, err
	}
	docs, err := jsmongo.FindAll(ctx, db.Collection(jsmongo.ProtocolConnectionsCollectionName), bson.M{
		"protocolDriver":               mapping.DriverName,
		"protocolDriverInstanceNumber": m.instance,
	})
	if err != nil {
		return nil, err
	}
	conns, listener, errs := config.ParseInstance(docs)
	for _, e := range errs {
		jslog.Log(jslog.LevelNoLog, "Config - Error: %v", e)
	}
	for _, c := range conns {
		x := &connection{cfg: c, store: store.New(db, c)}
		m.conns = append(m.conns, x)
		if c.Options.Mode == config.Managed {
			m.managed = append(m.managed, x)
		} else {
			m.external = append(m.external, x)
			if !c.Open() {
				jslog.Log(jslog.LevelNoLog, "Config - Connection %d: the route stays closed without a user name and password", c.Number)
			}
		}
		jslog.Log(jslog.LevelNoLog, "Config - Connection %d %q: %s", c.Number, c.Name, c.Options.Mode)
	}
	return listener, nil
}

// listen opens the listeners. They stay open; a node that does not collect
// answers 503.
func (m *Manager) listen(external *config.Listener) (func(), error) {
	var servers []*http.Server
	cleanup := func() {
		for _, s := range servers {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = s.Shutdown(ctx)
			cancel()
		}
		if m.stateDir != "" && os.Getenv(StateDirEnv) == "" {
			_ = os.RemoveAll(m.stateDir)
		}
	}
	serve := func(s *http.Server, l net.Listener) {
		servers = append(servers, s)
		go func() {
			if err := s.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
				jslog.Log(jslog.LevelNoLog, "Listener %s: %v", l.Addr(), err)
			}
		}()
	}
	failed := func(conn int, sender string) {
		for _, c := range m.conns {
			if c.cfg.Number == conn {
				c.mu.Lock()
				c.authFailures++
				c.lastSender = sender
				c.mu.Unlock()
			}
		}
	}

	if len(m.managed) > 0 {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return cleanup, err
		}
		m.address = l.Addr().String()
		m.loopback = gateway.New(false, m.ready.Load)
		m.loopback.AuthFailed = failed
		serve(m.loopback.Server(), l)
		if err := m.locate(); err != nil {
			// the external connections work without a telegraf here
			for _, c := range m.managed {
				c.fail(err)
			}
			m.binary = ""
		}
	}

	if external != nil {
		m.outside = gateway.New(true, m.ready.Load)
		m.outside.AuthFailed = failed
		var routes []gateway.Route
		for _, c := range m.external {
			routes = append(routes, gateway.Route{Connection: c.cfg, Ingest: m.ingest(c)})
		}
		m.outside.SetRoutes(routes)
		s := m.outside.Server()
		l, err := net.Listen("tcp", external.Bind)
		if err == nil && external.CertFile != "" {
			var cert tls.Certificate
			if cert, err = tls.LoadX509KeyPair(external.CertFile, external.KeyFile); err == nil {
				t := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
				if !external.AllowTLSv12 {
					t.MinVersion = tls.VersionTLS13
				}
				if !external.AllowTLSv13 {
					t.MaxVersion = tls.VersionTLS12
				}
				l = tls.NewListener(l, t)
			} else {
				_ = l.Close()
			}
		}
		if err != nil {
			for _, c := range m.external {
				c.fail(fmt.Errorf("external listener: %w", err))
			}
		} else {
			serve(s, l)
			jslog.Log(jslog.LevelNoLog, "External listener on %s", l.Addr())
		}
	}
	return cleanup, nil
}

// locate finds telegraf and checks its version.
func (m *Manager) locate() error {
	bin, err := child.Executable(os.Getenv(BinaryEnv))
	if err != nil {
		return fmt.Errorf("telegraf not found: %w", err)
	}
	v, err := child.Version(context.Background(), bin)
	if err != nil {
		return err
	}
	dir := os.Getenv(StateDirEnv)
	if dir == "" {
		dir, err = os.MkdirTemp("", "jsonscada-telegraf-*")
	} else {
		err = os.MkdirAll(dir, 0o700)
	}
	if err != nil {
		return err
	}
	m.binary, m.stateDir = bin, dir
	jslog.Log(jslog.LevelNoLog, "Telegraf %s: %s", v, bin)
	return nil
}

// own records the generation held, zero for none, and wakes the sessions.
func (m *Manager) own(g uint64) {
	if g == 0 {
		m.ready.Store(false)
	}
	m.generation.Store(g)
	select {
	case m.changed <- struct{}{}:
	default:
	}
}

// acquire takes a new ownership generation: greater than the stored one and at
// least the server time in milliseconds.
func (m *Manager) acquire(ctx context.Context, db *mongo.Database) (uint64, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	filter := jsmodel.InstanceFilter(mapping.DriverName, m.instance)
	filter["activeNodeName"] = m.cfg.NodeName
	filter["enabled"] = true
	var doc bson.M
	err := db.Collection(jsmongo.ProtocolDriverInstancesCollectionName,
		options.Collection().SetWriteConcern(writeconcern.Majority())).
		FindOneAndUpdate(ctx, filter, mongo.Pipeline{{{Key: "$set", Value: bson.M{
			"ownershipGeneration": bson.M{"$max": bson.A{
				bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$ownershipGeneration", 0}}, 1}},
				bson.M{"$toDouble": "$$NOW"},
			}},
		}}}}, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&doc)
	if err != nil {
		return 0, err
	}
	g := uint64(jsmongo.GetDouble(doc, "ownershipGeneration", 0))
	if g == 0 {
		return 0, errors.New("no generation returned")
	}
	return g, nil
}

// period is a running session.
type period struct {
	cancel context.CancelCauseFunc
	done   chan struct{}
}

// start begins a session. It is not derived from the context of the driver: a
// shutdown ends it through stop.
func (m *Manager) start() period {
	ctx, cancel := context.WithCancelCause(context.Background())
	p := period{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(p.done)
		m.session(ctx)
	}()
	return p
}

// sessions collects while a generation is held.
func (m *Manager) sessions(ctx context.Context) {
	var current period
	var running uint64
	stop := func(cause error) {
		if current.cancel == nil {
			return
		}
		current.cancel(cause)
		<-current.done
		current, running = period{}, 0
		m.ready.Store(false)
		for _, c := range m.conns {
			c.store.DropHeld()
		}
	}
	for {
		select {
		case <-ctx.Done():
			// on shutdown the child is stopped while its last batches are
			// still taken
			stop(nil)
			return
		case <-m.changed:
		}
		want := m.generation.Load()
		if want == running {
			continue
		}
		var cause error
		if m.lost.Load() {
			cause = child.ErrForce
		}
		stop(cause)
		if want != 0 {
			current, running = m.start(), want
		}
	}
}

// session runs one period of ownership.
func (m *Manager) session(ctx context.Context) {
	for _, c := range m.conns {
		for {
			err := c.store.Load(ctx)
			if err == nil {
				break
			}
			c.fail(fmt.Errorf("points not read: %w", err))
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
		}
	}
	if ctx.Err() != nil || m.generation.Load() == 0 {
		return
	}
	m.ready.Store(true)

	var wg sync.WaitGroup
	if m.binary != "" {
		wg.Go(func() { m.collect(ctx) })
	}
	flush := time.NewTicker(jsscan.FlushPeriod)
	defer flush.Stop()
	reload := time.NewTicker(bindingsReload)
	defer reload.Stop()
	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			return
		case <-flush.C:
			if g := m.generation.Load(); g != 0 {
				for _, c := range m.conns {
					if err := c.store.Flush(ctx, float64(g)); err != nil {
						c.fail(fmt.Errorf("held values not written: %w", err))
					}
				}
			}
		case <-reload.C:
			for _, c := range m.conns {
				if err := c.store.Load(ctx); err != nil && ctx.Err() == nil {
					c.fail(fmt.Errorf("points not read: %w", err))
				}
			}
		}
	}
}

// collect runs telegraf for the managed connections whose configuration it
// accepts.
func (m *Manager) collect(ctx context.Context) {
	defer m.childUp.Store(false)
	var good []*connection
	var cfgs []config.Connection
	for _, c := range m.managed {
		if err := m.check(ctx, c); err != nil {
			if ctx.Err() != nil {
				return
			}
			c.fail(err)
			continue
		}
		good = append(good, c)
		cfgs = append(cfgs, c.cfg)
	}
	if len(good) == 0 {
		return
	}
	sup := child.Supervisor{
		Binary:   m.binary,
		StateDir: m.stateDir,
		Prepare: func() (child.Launch, error) {
			file, err := render.Config(cfgs, m.address)
			if err != nil {
				return child.Launch{}, err
			}
			l := child.Launch{Config: file}
			var routes []gateway.Route
			for _, c := range good {
				token := rand.Text()
				l.Env = append(l.Env, render.TokenEnv(c.cfg.Number)+"="+token)
				l.Secret = append(l.Secret, token)
				routes = append(routes, gateway.Route{Connection: c.cfg, Token: token, Ingest: m.ingest(c)})
			}
			m.loopback.SetRoutes(routes)
			return l, nil
		},
		Log: func(line string) { jslog.Log(jslog.LevelNoLog, "telegraf: %s", line) },
		State: func(running bool, restarts int, err error) {
			m.childUp.Store(running)
			m.restarts.Store(int64(restarts))
			if err != nil {
				for _, c := range good {
					c.fail(err)
				}
			}
		},
	}
	err := sup.Run(ctx)
	m.loopback.SetRoutes(nil)
	if err != nil {
		for _, c := range good {
			c.fail(err)
		}
	}
}

// check has telegraf validate the configuration of one connection, so that one
// it refuses is left out and the others run.
func (m *Manager) check(ctx context.Context, c *connection) error {
	file, err := render.Config([]config.Connection{c.cfg}, m.address)
	if err != nil {
		return err
	}
	files, err := child.WriteConfig(m.stateDir, file)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(files.Dir) }()
	if err := child.Check(ctx, m.binary, files.Config, []string{render.TokenEnv(c.cfg.Number) + "=" + rand.Text()}); err != nil {
		return fmt.Errorf("configuration refused: %w", err)
	}
	return nil
}

// ingest maps and stores the batches of a connection.
func (m *Manager) ingest(c *connection) gateway.Ingest {
	return func(ctx context.Context, sender string, batch []mapping.Metric) error {
		g := m.generation.Load()
		if g == 0 {
			return gateway.ErrUnavailable
		}
		now := time.Now()
		res, err := mapping.Map(c.cfg, batch, now)
		if err != nil {
			c.fail(err)
			return err
		}
		_, err = c.store.Write(ctx, res.Samples, float64(g), now)

		c.mu.Lock()
		c.lastSender = sender
		c.received += int64(len(batch))
		for reason, n := range res.Counts {
			switch reason {
			case mapping.Coalesced:
				c.coalesced += int64(n)
			case mapping.Expired:
				c.expired += int64(n)
			default:
				c.rejected += int64(n)
			}
		}
		if err == nil {
			c.latency = time.Since(now)
			c.lastError = ""
			if len(res.Samples) > 0 {
				c.lastMetric, c.lastWrite = now, time.Now()
			}
		}
		c.mu.Unlock()
		if err != nil {
			c.fail(fmt.Errorf("batch not written: %w", err))
		}
		return err
	}
}

// entry is the statistics of a connection.
func (m *Manager) entry(c *connection, l *jsscan.Loader) jsstats.Entry {
	t := c.store.Totals()
	managed := c.cfg.Options.Mode == config.Managed
	c.mu.Lock()
	connected := !c.lastMetric.IsZero() &&
		time.Since(c.lastMetric) <= time.Duration(c.cfg.Options.Limits.StaleAfterMs)*time.Millisecond &&
		(!managed || m.childUp.Load())
	st := bson.M{
		"lastMetricAt":    c.lastMetric,
		"lastWriteAt":     c.lastWrite,
		"lastError":       c.lastError,
		"lastSender":      c.lastSender,
		"points":          float64(c.store.Points()),
		"metricsReceived": float64(c.received),
		"fieldsWritten":   float64(t.Written),
		"fieldsRejected":  float64(c.rejected + t.Unbound + t.Refused + t.OverQuota + t.TypeMismatch),
		"quotaRejected":   float64(t.OverQuota),
		"fieldsHeld":      float64(t.Held),
		"replays":         float64(t.Replays),
		"late":            float64(t.Late),
		"expired":         float64(c.expired),
		"coalesced":       float64(c.coalesced),
		"authFailures":    float64(c.authFailures),
		"writeLatencyMs":  float64(c.latency.Microseconds()) / 1000,
	}
	c.mu.Unlock()
	if managed {
		st["childRestarts"] = float64(m.restarts.Load())
	}
	c.store.ScanStats(st, l)
	return jsstats.Entry{ConnectionNumber: c.cfg.Number, Label: c.cfg.Name, Stats: st, IsConnected: jsstats.Bool(connected)}
}
