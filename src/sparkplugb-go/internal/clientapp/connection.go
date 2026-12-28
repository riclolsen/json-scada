/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Connection: one Sparkplug B role on one of the configured brokers. A
// goroutine keeps the session, with a back-off while no broker answers.

import (
	"context"
	"crypto/tls"
	"errors"
	"sync"
	"time"

	"sparkplugb-go/internal/drv"

	"github.com/otfabric/go-sparkplugb/mqtt"
	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Stats are the counters published in stats.
type Stats struct {
	// Status is connecting, connected, waiting for primary host, disconnected,
	// stopped or configuration error.
	Status    string
	Address   string
	Sessions  int64
	Births    int64
	Data      int64
	Deaths    int64
	Rebirths  int64 // requested by a host or an application, answered by an edge node
	Metrics   int64
	Commands  int64
	Errors    int64
	LastError string
}

const (
	statusConnecting = "connecting"
	statusConnected  = "connected"
	statusWaiting    = "waiting for primary host"
)

// Connection is one SPARKPLUG-B connection.
type Connection struct {
	Cfg       Config
	ConfigErr error // the connection is not run when set

	Commands CommandStore
	// Active gates command execution on the redundancy state; nil means active.
	Active func() bool
	// LoadBindings reads the supervised tags of a host or an application, with
	// their last source values if asked.
	LoadBindings func(ctx context.Context, values bool) ([]bson.M, error)
	// LoadOwnNodes reads the edge nodes this system publishes itself, as
	// group/node. They are not received.
	LoadOwnNodes func(ctx context.Context) (map[string]bool, error)
	// Tags creates tags; nil creates none.
	Tags TagStore
	// Points is what an edge node publishes.
	Points PointStore
	// BdSeq keeps the bdSeq of an edge node between runs.
	BdSeq BdSeqStore
	// NewTransport makes the MQTT client of a session.
	NewTransport func(tc *tls.Config) mqtt.Transport

	log   drv.ConnLogger
	pub   *publisher
	sec   connSec
	owner drv.Owner

	loadMu sync.Mutex // serializes the loads of the tags and their creation

	mu       sync.Mutex
	bindings map[string][]*binding // by address
	byNode   map[string][]*binding // by path of the edge node
	pending  map[string]*newTag    // to be created, by address
	order    []string              // of pending
	newTags  chan struct{}
	ownNodes map[string]bool
	session  *receiver // of a host or an application, nil without one
	endpoint Endpoint

	feed *feed // of an edge node

	statsMu sync.Mutex
	stats   Stats

	runMu     sync.Mutex
	runCancel context.CancelFunc
	runDone   chan struct{}
}

// NewConnection prepares a connection; Start runs it.
func NewConnection(cfg Config, sink Sink) *Connection {
	c := &Connection{Cfg: cfg, log: drv.ConnLogger{Prefix: cfg.Name}, pub: newPublisher(cfg, sink),
		bindings: map[string][]*binding{}, byNode: map[string][]*binding{}, pending: map[string]*newTag{},
		newTags: make(chan struct{}, 1), ownNodes: map[string]bool{}, feed: newFeed(cfg)}
	c.NewTransport = func(tc *tls.Config) mqtt.Transport {
		t := mqtt.NewPahoTransport()
		t.TLSConfig = tc
		return t
	}
	c.sec.repeat.Every = repeatEvery
	c.stats.Status = "stopped"
	return c
}

func (c *Connection) stat(f func(s *Stats)) {
	c.statsMu.Lock()
	f(&c.stats)
	c.statsMu.Unlock()
}

// StatsDoc is the statistics document, and whether the broker is connected.
func (c *Connection) StatsDoc() (bson.M, bool) {
	c.statsMu.Lock()
	s := c.stats
	c.statsMu.Unlock()
	st := bson.M{"status": s.Status, "role": string(c.Cfg.Role), "address": s.Address, "sessions": s.Sessions, "births": s.Births,
		"data": s.Data, "deaths": s.Deaths, "rebirths": s.Rebirths, "metrics": s.Metrics, "commands": s.Commands,
		"errors": s.Errors, "lastError": s.LastError}
	if c.Cfg.Role == RoleEdgeNode {
		st["tags"] = c.feed.count()
	} else {
		c.mu.Lock()
		tags := 0
		for _, l := range c.bindings {
			tags += len(l)
		}
		r := c.session
		c.mu.Unlock()
		nodes, devices := 0, 0
		if r != nil {
			nodes, devices = r.online()
		}
		st["tags"], st["edgeNodes"], st["devices"] = tags, nodes, devices
	}
	return st, s.Status == statusConnected || s.Status == statusWaiting
}

func (c *Connection) countError(err error) {
	if err != nil {
		c.stat(func(s *Stats) { s.Errors++; s.LastError = err.Error() })
	}
}

func fieldStr(doc bson.M, key string) string {
	if doc[key] == nil {
		return ""
	}
	return drv.AnyString(doc[key])
}

func (c *Connection) currentEndpoint() Endpoint {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.endpoint
}

// Start runs the connection in the background. Only the active node runs it:
// two clients with the same IDs would take the session from each other.
func (c *Connection) Start() {
	c.runMu.Lock()
	defer c.runMu.Unlock()
	if c.runCancel != nil {
		return
	}
	if c.ConfigErr != nil {
		jslog.Log(jslog.LevelNoLog, "%s: not started: %v", c.Cfg.Name, c.ConfigErr)
		c.stat(func(s *Stats) { s.Status, s.LastError = "configuration error", c.ConfigErr.Error() })
		return
	}
	c.pub.enable(true)
	ctx, cancel := context.WithCancel(context.Background())
	c.runCancel = cancel
	c.runDone = make(chan struct{})
	done := c.runDone
	go func() {
		defer close(done)
		var wg sync.WaitGroup
		if c.Cfg.Role == RoleEdgeNode {
			c.feed.reset()
			wg.Go(func() { c.watchPoints(ctx) })
		} else {
			// again, the other node may have created tags while it was active
			c.mu.Lock()
			c.bindings, c.byNode = map[string][]*binding{}, map[string][]*binding{}
			c.pending, c.order = map[string]*newTag{}, nil
			c.mu.Unlock()
			// No session without them: it would take the edge nodes of this
			// system for others, and create tags for what they publish.
			c.stat(func(s *Stats) { s.Status = statusConnecting })
			for ctx.Err() == nil {
				err := c.reload(ctx, true)
				if err == nil || ctx.Err() != nil {
					break
				}
				jslog.Log(jslog.LevelBasic, "%s: tags load error, will retry: %v", c.Cfg.Name, err)
				c.countError(err)
				sleepCtx(ctx, loadRetry)
			}
			wg.Go(func() { c.pub.run(ctx) })
			if c.Cfg.AutoCreateTags && c.Tags != nil {
				wg.Go(func() { c.createTags(ctx) })
			}
			if c.Cfg.CommandsEnabled && c.Commands != nil {
				wg.Go(func() {
					c.Commands.Watch(ctx, c.Cfg.ConnNumber, func(doc bson.M) { c.HandleCommand(ctx, doc) })
				})
			}
		}
		c.run(ctx)
		wg.Wait()
	}()
}

// Suspend ends the connection on a node that becomes inactive.
func (c *Connection) Suspend() {
	c.owner.Revoke()
	c.Stop()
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
	c.pub.enable(false)
	c.stat(func(s *Stats) { s.Status = "stopped" })
}

var (
	backoffMin = time.Second
	backoffMax = 30 * time.Second
	// loadRetry is the wait after a failure to load the tags.
	loadRetry = 5 * time.Second
)

const (
	connectTimeout = 15 * time.Second
	closeTimeout   = 5 * time.Second
)

// Reasons an edge node leaves a broker that works.
var (
	errReboot      = errors.New("restarted by the command Node Control/Reboot")
	errNextServer  = errors.New("sent to the next broker by the command Node Control/Next Server")
	errHostOffline = errors.New("the primary host is offline")
)

// run keeps a session with one of the brokers. The next one is tried at once
// when one fails, and all of them again after a back-off.
func (c *Connection) run(ctx context.Context) {
	backoff, tried, next := backoffMin, 0, 0
	for ctx.Err() == nil {
		e := c.Cfg.Endpoints[next%len(c.Cfg.Endpoints)]
		c.mu.Lock()
		c.endpoint = e
		c.mu.Unlock()
		c.stat(func(s *Stats) { s.Status, s.Address = statusConnecting, e.String() })
		up, err := c.serve(ctx, e)
		c.stat(func(s *Stats) { s.Status = "disconnected" })
		if ctx.Err() != nil {
			return
		}
		switch {
		case errors.Is(err, errReboot):
			jslog.Log(jslog.LevelBasic, "%s: %v", c.Cfg.Name, err)
			backoff, tried = backoffMin, 0
			sleepCtx(ctx, backoff)
			continue
		case errors.Is(err, errNextServer), errors.Is(err, errHostOffline):
			jslog.Log(jslog.LevelBasic, "%s: leaving %s: %v", c.Cfg.Name, e, err)
			next++
			backoff, tried = backoffMin, 0
			sleepCtx(ctx, backoff)
			continue
		}
		c.countError(err)
		if c.Cfg.Role != RoleEdgeNode {
			c.expire(namespace, time.Now())
		}
		c.secConnectFailed(e, err)
		if up {
			jslog.Log(jslog.LevelBasic, "%s: connection to %s lost: %v", c.Cfg.Name, e, err)
			backoff, tried = backoffMin, 0
		} else {
			level := jslog.LevelDetailed
			if backoff == backoffMin {
				level = jslog.LevelBasic
			}
			jslog.Log(level, "%s: no connection to %s: %v", c.Cfg.Name, e, err)
			next++
			if tried++; tried < len(c.Cfg.Endpoints) {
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

// serve runs a session with a broker until it ends. up is false when the
// session was never established.
func (c *Connection) serve(ctx context.Context, e Endpoint) (up bool, err error) {
	tc, err := c.Cfg.tlsConfig(e)
	if err != nil {
		return false, err
	}
	if c.Cfg.Role == RoleEdgeNode {
		return c.serveEdge(ctx, e, c.NewTransport(tc))
	}
	return c.serveReceiver(ctx, e, c.NewTransport(tc))
}

// libLogger passes the log of the library on, one level down: it logs what the
// driver reports itself.
type libLogger struct{ c *Connection }

func (l libLogger) Debugf(f string, a ...any) { l.log(jslog.LevelDebug, f, a) }
func (l libLogger) Infof(f string, a ...any)  { l.log(jslog.LevelDebug, f, a) }
func (l libLogger) Warnf(f string, a ...any)  { l.log(jslog.LevelDetailed, f, a) }
func (l libLogger) Errorf(f string, a ...any) { l.log(jslog.LevelBasic, f, a) }

func (l libLogger) log(level int, f string, a []any) {
	if jslog.Level() >= level {
		jslog.Log(level, l.c.Cfg.Name+": "+f, a...)
	}
}
