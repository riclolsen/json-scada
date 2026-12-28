/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Connection: a client of one of the configured brokers. A goroutine keeps the
// session, with a back-off while no broker answers.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mqtt-go/internal/drv"

	paho "github.com/eclipse/paho.mqtt.golang"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Stats are the counters published in stats.
type Stats struct {
	// Status is connecting, connected, disconnected, stopped or configuration
	// error.
	Status       string
	Address      string
	Sessions     int64
	Messages     int64 // received
	Values       int64 // taken from them
	Files        int64 // stored
	FilesDropped int64 // not stored, too many waited
	NoMetaData   int64 // data sets ignored without their metadata
	Published    int64 // values of tags
	Commands     int64
	Errors       int64
	LastError    string
}

const (
	statusConnecting = "connecting"
	statusConnected  = "connected"
)

// Connection is one MQTT connection.
type Connection struct {
	Cfg       Config
	ConfigErr error // the connection is not run when set

	Commands CommandStore
	// Active gates command execution on the redundancy state; nil means active.
	Active func() bool
	// LoadBindings reads the supervised tags.
	LoadBindings func(ctx context.Context) ([]bson.M, error)
	// Tags creates tags; nil creates none.
	Tags TagStore
	// Files stores the messages of topicsAsFiles.
	Files FileStore
	// Points is what is published.
	Points PointStore

	log     drv.ConnLogger
	pub     *publisher
	sec     connSec
	owner   drv.Owner
	errs    jssecevents.Throttle // of the errors of messages, by topic
	inbox   chan message
	scripts scriptEngine // of the goroutine of receive
	pubsub  *pubSubIn    // of the goroutine of receive

	connects atomic.Uint64 // numbers the sessions, for the messages of each one

	files fileQueue
	feed  *feed

	loadMu sync.Mutex // serializes the loads of the tags and their creation

	mu           sync.Mutex
	bindings     map[string][]*binding // by address
	pending      map[string]Value      // of the tags to be created, by address
	order        []string              // of pending
	pendingBytes int                   // text of pending
	newTags      chan struct{}
	session      *session // nil without one
	endpoint     Endpoint

	statsMu sync.Mutex
	stats   Stats

	runMu     sync.Mutex
	runCancel context.CancelFunc
	runDone   chan struct{}
}

// NewConnection prepares a connection; Start runs it.
func NewConnection(cfg Config, sink Sink) *Connection {
	c := &Connection{Cfg: cfg, log: drv.ConnLogger{Prefix: cfg.Name}, pub: newPublisher(cfg, sink),
		bindings: map[string][]*binding{}, pending: map[string]Value{}, newTags: make(chan struct{}, 1),
		inbox: make(chan message, inboxSize), feed: newFeed(cfg),
		files: fileQueue{data: map[string][]byte{}, wake: make(chan struct{}, 1)}}
	c.sec.repeat.Every, c.errs.Every = repeatEvery, repeatEvery
	c.pub.refresh = c.Reload
	c.stats.Status = "stopped"
	if n := len(cfg.Problems); n > 0 {
		c.stats.Errors, c.stats.LastError = int64(n), strings.Join(cfg.Problems, "; ")
	}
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
	c.mu.Lock()
	tags := c.tags()
	c.mu.Unlock()
	return bson.M{"status": s.Status, "address": s.Address, "sessions": s.Sessions, "messages": s.Messages, "values": s.Values,
		"files": s.Files, "filesDropped": s.FilesDropped, "withoutMetaData": s.NoMetaData, "published": s.Published, "commands": s.Commands, "errors": s.Errors, "lastError": s.LastError,
		"tags": tags, "publishedTags": c.feed.count()}, s.Status == statusConnected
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
// two clients with the same ID would take the session from each other.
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
		defer func() {
			wg.Wait()
			c.files.clear() // the other node stores newer ones
		}()
		// again, the other node may have created tags while it was active
		c.mu.Lock()
		c.bindings, c.pending, c.order, c.pendingBytes = map[string][]*binding{}, map[string]Value{}, nil, 0
		c.mu.Unlock()
		for len(c.inbox) > 0 {
			<-c.inbox
		}
		c.stat(func(s *Stats) { s.Status = statusConnecting })
		if c.publishes() {
			// First of all: without the topics of the tags this connection would
			// receive what it publishes.
			c.feed.reset()
			wg.Go(func() { c.watchPoints(ctx) })
			select {
			case <-ctx.Done():
				return
			case <-c.feed.isReady():
			}
		}
		for {
			err := c.Reload(ctx)
			if err == nil {
				break
			}
			if ctx.Err() != nil {
				return
			}
			jslog.Log(jslog.LevelBasic, "%s: tags load error, will retry: %v", c.Cfg.Name, err)
			c.countError(err)
			sleepCtx(ctx, loadRetry)
		}
		wg.Go(func() { c.pub.run(ctx) })
		wg.Go(func() { c.receive(ctx) })
		if c.Files != nil && len(c.Cfg.Files) > 0 {
			wg.Go(func() { c.saveFiles(ctx) })
		}
		if c.Cfg.AutoCreateTags && c.Tags != nil {
			wg.Go(func() { c.createTags(ctx) })
		}
		if c.Cfg.CommandsEnabled && c.Commands != nil {
			wg.Go(func() { c.runCommands(ctx) })
		}
		c.run(ctx)
	}()
}

func (c *Connection) publishes() bool {
	return (c.Cfg.PublishRoot != "" || c.Cfg.PubSub.Prefix != "") && c.Points != nil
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
	writeTimeout   = 10 * time.Second
	keepAlive      = 15 * time.Second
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
		c.countError(err)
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

// session is one MQTT session.
type session struct {
	client paho.Client
	ended  <-chan struct{}
	since  time.Time // when it was ready, in the milliseconds of MongoDB
}

// over tells whether the session was lost.
func (s *session) over() bool {
	select {
	case <-s.ended:
		return true
	default:
		return false
	}
}

var errEnded = errors.New("the MQTT session ended")

// wait waits for an operation, for the end of the session or for ctx.
func (s *session) wait(ctx context.Context, t paho.Token) error {
	select {
	case <-t.Done():
		return t.Error()
	case <-s.ended:
		return errEnded
	case <-ctx.Done():
		return ctx.Err()
	}
}

// publish sends a message; with qos 1 or 2 it returns when the broker has it.
func (s *session) publish(ctx context.Context, topic string, qos byte, retain bool, payload []byte) error {
	return s.wait(ctx, s.client.Publish(topic, qos, retain, payload))
}

// subscribeBatch is how many filters go in one request.
const subscribeBatch = 100

func (s *session) subscribe(ctx context.Context, filters []string) error {
	for len(filters) > 0 {
		n := min(subscribeBatch, len(filters))
		ask := map[string]byte{}
		for _, f := range filters[:n] {
			ask[f] = 1
		}
		filters = filters[n:]
		sctx, cancel := context.WithTimeout(ctx, connectTimeout)
		t := s.client.SubscribeMultiple(ask, nil)
		err := s.wait(sctx, t)
		cancel()
		if st, ok := t.(*paho.SubscribeToken); ok && err == nil {
			for f, qos := range st.Result() {
				if qos == 0x80 {
					err = fmt.Errorf("the broker refused the topic %s", f)
				}
			}
		}
		if err != nil {
			return fmt.Errorf("subscription: %w", err)
		}
	}
	return nil
}

// serve runs a session with a broker until it ends. up is false when the
// session was never established.
func (c *Connection) serve(ctx context.Context, e Endpoint) (up bool, err error) {
	tc, err := c.Cfg.tlsConfig(e)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	lost := make(chan error, 1)
	ended := make(chan struct{})
	o := paho.NewClientOptions().AddBroker(e.URL).SetClientID(c.Cfg.ClientID).SetCleanSession(true).
		SetProtocolVersion(4).SetAutoReconnect(false).SetConnectRetry(false).SetKeepAlive(keepAlive).
		SetConnectTimeout(connectTimeout).SetWriteTimeout(writeTimeout)
	if c.Cfg.Username != "" {
		o.SetUsername(c.Cfg.Username).SetPassword(c.Cfg.Password)
	}
	if tc != nil {
		o.SetTLSConfig(tc)
	}
	if c.Cfg.PubSub.Prefix != "" && c.Points != nil {
		o.SetBinaryWill(c.Cfg.PubSub.topic("status"), c.feed.sets.status(stateError), 1, true)
	}
	o.SetConnectionLostHandler(func(_ paho.Client, err error) {
		lost <- err
		close(ended)
	})
	number := c.connects.Add(1)
	// All the messages come here, once, whatever the subscriptions they match.
	o.SetDefaultPublishHandler(func(_ paho.Client, m paho.Message) {
		select {
		case c.inbox <- message{m.Topic(), m.Payload(), number}:
		case <-ctx.Done():
		}
	})
	s := &session{client: paho.NewClient(o), ended: ended}
	defer s.client.Disconnect(250)
	cctx, stop := context.WithTimeout(ctx, connectTimeout)
	err = s.wait(cctx, s.client.Connect())
	stop()
	if err != nil {
		return false, err
	}
	if err := s.subscribe(ctx, c.Cfg.subscriptions()); err != nil {
		return false, err
	}
	jslog.Log(jslog.LevelBasic, "%s: connected to %s, %d topics", c.Cfg.Name, e, len(c.Cfg.subscriptions()))
	s.since = time.Now().Truncate(time.Millisecond)
	c.mu.Lock()
	c.session = s
	c.mu.Unlock()
	c.stat(func(s *Stats) { s.Sessions++; s.Status = statusConnected })
	defer func() {
		c.mu.Lock()
		c.session = nil
		c.mu.Unlock()
	}()
	failed := make(chan error, 2)
	if c.publishes() {
		var wg sync.WaitGroup
		if c.Cfg.PublishRoot != "" {
			wg.Go(func() { failed <- c.publishPoints(ctx, s) })
		}
		if c.Cfg.PubSub.Prefix != "" {
			wg.Go(func() { failed <- c.publishSets(ctx, s) })
		}
		defer wg.Wait()
		defer cancel() // before the wait
	}
	select {
	case <-ctx.Done():
		return true, ctx.Err()
	case err = <-lost:
	case err = <-failed:
	}
	if err == nil || errors.Is(err, errEnded) {
		err = errEnded
		select {
		case l := <-lost:
			if l != nil {
				err = l
			}
		default:
		}
	}
	return true, err
}
