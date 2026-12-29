/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package manager

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"telegraf-go/internal/child"
	"telegraf-go/internal/config"
	"telegraf-go/internal/gateway"
	"telegraf-go/internal/mapping"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmodel"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jsredundancy"
	"github.com/riclolsen/json-scada/src/go-common/jsscan"
	"github.com/riclolsen/json-scada/src/go-common/jsstats"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Settings of the host, which the database cannot change.
const (
	// BinaryEnv is the absolute path of telegraf. The default is the one next
	// to the manager.
	BinaryEnv = "JS_TELEGRAF_BIN"
	// StateDirEnv is where the configurations of the launches are written.
	// The default is a new temporary directory.
	StateDirEnv = "JS_TELEGRAF_STATE_DIR"
	// SecretsEnv is the absolute path of the file with the secrets that
	// connections name. It is read again when it changes.
	SecretsEnv = "JS_TELEGRAF_SECRETS"
	// PlainHTTPEnv set to "true" lets an external listener that is not on
	// loopback serve without a certificate, behind a TLS proxy.
	PlainHTTPEnv = "JS_TELEGRAF_ALLOW_PLAIN_HTTP"
)

// Manager runs one instance of the driver.
type Manager struct {
	cfg      jsconfig.Config
	instance int

	own        *ownership
	readyEpoch atomic.Uint64 // ownership whose configuration is loaded
	running    atomic.Pointer[set]
	db         *mongo.Database

	unit                 // the telegraf that the inputs of the catalog share
	changes atomic.Int64 // of what the children collect with
	units   sync.Mutex
	singles map[int]*unit // by connection, for those with a telegraf of their own

	outside *gateway.Gateway
	mu      sync.Mutex // guards the external listener
	server  *http.Server
	open    config.Listener // what server listens on
	want    *config.Listener

	// sum of the secrets file the collector has read last
	secretsSum atomic.Pointer[[32]byte]

	capture atomic.Pointer[capture] // of the preview that waits for a batch

	// set once by locate, which the collector and the previews call
	locating sync.Mutex
	binary   string
	version  string
	stateDir string

	described descriptions
}

// Run collects until ctx ends.
func Run(ctx context.Context, cfg jsconfig.Config, instance int) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	allowPlainHTTP()

	cli, db, err := jsmongo.ConnectAndWait(ctx, cfg)
	if err != nil {
		return nil // ended while waiting
	}
	defer func() { _ = cli.Disconnect(context.Background()) }()

	// On first boot MongoDB can be ready before the demo instance is imported.
	instances := db.Collection(jsmongo.ProtocolDriverInstancesCollectionName)
	filter := jsmodel.InstanceFilter(mapping.DriverName, instance)
	var inst bson.M
	for {
		ictx, icancel := context.WithTimeout(ctx, 30*time.Second)
		err = instances.FindOne(ictx, filter).Decode(&inst)
		icancel()
		if !errors.Is(err, mongo.ErrNoDocuments) {
			break
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(followPeriod):
		}
	}
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		return fmt.Errorf("instance %d of %s: %w", instance, mapping.DriverName, err)
	}
	if err := CheckInstance(inst, cfg.NodeName); err != nil {
		return err
	}

	m := &Manager{cfg: cfg, instance: instance, db: db, own: newOwnership(db, cfg.NodeName, instance)}
	m.outside = gateway.New(true, m.ready)
	m.outside.AuthFailed = m.authFailed

	defer m.cleanup()
	closeUnit, err := m.listenLoopback(&m.unit)
	if err != nil {
		return err
	}
	defer closeUnit()

	follow := &follower{m: m, db: db}
	first, err := m.read(ctx, db)
	if err != nil {
		return err
	}
	// a standby needs the listener and the routes, not the points
	if err := follow.apply(ctx, first, false, false); err != nil {
		return err
	}

	var loader jsscan.Loader
	var loaded *set // the set the loader was given
	var loadedChanges int64
	loader.Apply = func(now time.Time, docs []bson.M) {
		for _, c := range m.collecting() {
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
		OnDeactivate:   func() { m.own.release(child.ErrForce, "this node is not the active one") },
		OnInstance: func(db *mongo.Database, inst bson.M, active bool) {
			if !jsmongo.GetBool(inst, "enabled", true) {
				jslog.Log(jslog.LevelNoLog, "The instance was disabled. Exiting.")
				stop()
				return
			}
			if s, ch := m.running.Load(), m.changes.Load(); s != loaded || ch != loadedChanges {
				// new stores have to be told the suppressed points
				loader.Tick(db, inst, false)
				loaded, loadedChanges, loader.Connections = s, ch, nil
				for n := range s.conns {
					loader.Connections = append(loader.Connections, n)
				}
			}
			loader.Tick(db, inst, active && m.own.held() != 0)
		},
		OnTick: func(db *mongo.Database) {
			// the keep-alive of this node is written: the generation can be taken
			if _, epoch := m.own.period(); epoch == 0 && ctx.Err() == nil {
				if err := m.own.acquire(ctx); err != nil {
					jslog.Log(jslog.LevelNoLog, "Ownership generation not acquired: %v", err)
				}
			}
			if m.own.held() == 0 {
				return
			}
			stats.Write(ctx, db.Collection(jsmongo.ProtocolConnectionsCollectionName), m.entries(&loader))
		},
	}

	// the watch of the generation outlasts ctx, for the last batches
	wctx, unwatch := context.WithCancel(context.Background())
	defer unwatch()
	var watched, wg sync.WaitGroup
	watched.Go(func() { m.own.watch(wctx) })
	wg.Go(func() { follow.follow(ctx) })
	wg.Go(func() { ctl.Run(ctx) })
	wg.Go(func() { m.previews(ctx, db) })
	wg.Go(func() { m.pluginJobs(ctx, db) })
	wg.Wait()
	unwatch()
	watched.Wait()
	m.own.release(nil, "")
	return nil
}

// ready says whether this node takes batches.
func (m *Manager) ready() bool {
	_, epoch := m.own.period()
	return epoch != 0 && epoch == m.readyEpoch.Load() && m.own.held() != 0
}

// publish puts a set in force.
func (m *Manager) publish(s *set) {
	var routes []gateway.Route
	for n, c := range s.conns {
		if c.cfg.Options.Mode == config.External {
			routes = append(routes, gateway.Route{Connection: c.cfg, Ingest: m.ingest(n)})
		}
	}
	m.running.Store(s)
	m.outside.SetRoutes(routes)
	m.mu.Lock()
	m.want = s.listener
	m.mu.Unlock()
	m.retryListener()
}

func (u *unit) setCandidateError(text string) {
	if old := u.candidate.Swap(&text); text != "" && (old == nil || *old != text) {
		jslog.Log(jslog.LevelNoLog, "Config - %s", text)
	}
}

func (m *Manager) authFailed(connection int, sender string) {
	if c := m.running.Load().conns[connection]; c != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.authFailures++
		c.lastSender = sender
	}
}

// serve runs a server on a listener.
func serve(s *http.Server, l net.Listener) {
	go func() {
		if err := s.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
			jslog.Log(jslog.LevelNoLog, "Listener %s: %v", l.Addr(), err)
		}
	}()
}

func shutdown(s *http.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if s.Shutdown(ctx) != nil {
		_ = s.Close()
	}
}

// listenLoopback opens the listener of the child of a unit, which stays open,
// and gives the function that closes it.
func (m *Manager) listenLoopback(u *unit) (func(), error) {
	u.loopback = gateway.New(false, m.ready)
	u.loopback.AuthFailed = m.authFailed
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	u.address = l.Addr().String()
	s := u.loopback.Server()
	serve(s, l)
	return func() { shutdown(s) }, nil
}

func (m *Manager) cleanup() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.server != nil {
		shutdown(m.server)
	}
	if m.stateDir != "" && os.Getenv(StateDirEnv) == "" {
		_ = os.RemoveAll(m.stateDir)
	}
}

// retryListener brings the external listener in step with the configuration.
// It stays open on a standby, which answers 503.
func (m *Manager) retryListener() {
	m.mu.Lock()
	defer m.mu.Unlock()
	var want config.Listener
	if m.want != nil {
		want = *m.want
	}
	if want == m.open {
		return
	}
	if m.server != nil {
		shutdown(m.server)
		m.server, m.open = nil, config.Listener{}
		jslog.Log(jslog.LevelNoLog, "External listener closed")
	}
	if m.want == nil {
		return
	}
	l, err := listen(want)
	if err != nil {
		for _, c := range m.running.Load().conns {
			if c.cfg.Options.Mode == config.External {
				c.fail(fmt.Errorf("external listener: %w", err))
			}
		}
		return
	}
	m.server, m.open = m.outside.Server(), want
	serve(m.server, l)
	jslog.Log(jslog.LevelNoLog, "External listener on %s", l.Addr())
}

func listen(c config.Listener) (net.Listener, error) {
	var t *tls.Config
	if c.CertFile != "" {
		cert, err := tls.LoadX509KeyPair(c.CertFile, c.KeyFile)
		if err != nil {
			return nil, err
		}
		t = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
		if !c.AllowTLSv12 {
			t.MinVersion = tls.VersionTLS13
		}
		if !c.AllowTLSv13 {
			t.MaxVersion = tls.VersionTLS12
		}
	}
	l, err := net.Listen("tcp", c.Bind)
	if err != nil || t == nil {
		return l, err
	}
	return tls.NewListener(l, t), nil
}

// locate finds telegraf, checks its version and prepares the state directory.
func (m *Manager) locate() error {
	m.locating.Lock()
	defer m.locating.Unlock()
	if m.binary != "" {
		return nil
	}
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
		dir = filepath.Join(dir, fmt.Sprintf("instance-%d", m.instance))
		err = os.MkdirAll(dir, 0o700)
		// left by a manager that was killed
		old, _ := filepath.Glob(filepath.Join(dir, "launch-*"))
		for _, d := range old {
			_ = os.RemoveAll(d)
		}
	}
	if err != nil {
		return err
	}
	m.binary, m.version, m.stateDir = bin, v, dir
	jslog.Log(jslog.LevelNoLog, "Telegraf %s: %s", v, bin)
	return nil
}

// collecting are the connections that take batches now: those in force, the
// managed ones as the child was started with them.
func (m *Manager) collecting() map[int]*connection {
	s := m.running.Load()
	out := maps.Clone(s.conns)
	for _, u := range m.allUnits() {
		if ch := u.child.Load(); ch != nil {
			for n, c := range *ch {
				if s.runs(n, u.key) {
					out[n] = c
				}
			}
		}
	}
	return out
}

// ingest maps and stores the batches of a connection as configured now.
func (m *Manager) ingest(number int) gateway.Ingest {
	return m.ingestWith(number, func() *connection { return m.running.Load().conns[number] })
}

// ingestChild maps and stores the batches of the child with what it was
// started with, as long as the connection is in force and managed: one that
// became external takes the batches of its agent only.
func (m *Manager) ingestChild(unit, number int, bound *atomic.Pointer[map[int]*connection]) gateway.Ingest {
	return m.ingestWith(number, func() *connection {
		if !m.running.Load().runs(number, unit) {
			return nil
		}
		return (*bound.Load())[number]
	})
}

func (m *Manager) ingestWith(number int, find func() *connection) gateway.Ingest {
	return func(ctx context.Context, sender string, batch []mapping.Metric) error {
		g := m.own.held()
		if g == 0 || !m.ready() {
			return gateway.ErrUnavailable
		}
		c := find()
		if c == nil {
			return gateway.ErrGone
		}
		now := time.Now()
		res, err := mapping.Map(c.cfg, batch, now)
		if err != nil {
			c.fail(err)
			return err
		}
		m.capture.Load().offer(number, batch)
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

// entries are the statistics of the connections.
func (m *Manager) entries(l *jsscan.Loader) []jsstats.Entry {
	s := m.running.Load()
	var out []jsstats.Entry
	for n, c := range m.collecting() {
		t := c.store.Totals()
		var u *unit // whose telegraf works for the connection
		if c.cfg.Options.Child() {
			u = m.unitOf(unitKey(c.cfg))
		}
		stale := time.Duration(c.cfg.Options.Limits.StaleAfterMs) * time.Millisecond
		publishes := c.cfg.Options.Mode == config.Output
		if publishes {
			stale = max(stale, 3*time.Duration(c.cfg.Options.Source.IntervalMs)*time.Millisecond)
		}
		c.mu.Lock()
		connected := !c.lastMetric.IsZero() &&
			time.Since(c.lastMetric) <= stale &&
			(!c.cfg.Options.Child() || u != nil && u.childUp.Load()) &&
			// an output that fails says so at each attempt
			(!publishes || time.Since(c.lastReport) > reportLife)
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
		st["configAppliedRevision"], st["configError"] = s.revision, ""
		if u != nil {
			st["childRestarts"] = float64(u.restarts.Load())
			if p := u.candidate.Load(); p != nil {
				st["configError"] = *p
			}
		}
		if publishes {
			st["valuesPublished"] = st["metricsReceived"]
			delete(st, "metricsReceived")
		}
		c.store.ScanStats(st, l)
		out = append(out, jsstats.Entry{ConnectionNumber: n, Label: c.cfg.Name, Stats: st, IsConnected: jsstats.Bool(connected)})
	}
	for n, e := range s.invalid {
		out = append(out, jsstats.Entry{ConnectionNumber: n, Label: fmt.Sprint(n), IsConnected: jsstats.Bool(false),
			Stats: bson.M{"configAppliedRevision": s.revision, "configError": e, "lastError": e}})
	}
	return out
}
