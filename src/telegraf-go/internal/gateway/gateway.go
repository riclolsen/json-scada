/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package gateway receives the JSON batches of Telegraf's HTTP output. The
// managed child posts to a loopback listener with a token of its launch;
// external agents post to their own listener with a user name and password.
// A batch is answered 204 only when every field has its final disposition.
package gateway

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"telegraf-go/internal/config"
	"telegraf-go/internal/mapping"
)

// Errors of an Ingest function that decide the status of the answer. Errors of
// the mapping package are permanent; any other error is retried.
var (
	ErrUnavailable = errors.New("not collecting on this node")
	ErrBusy        = errors.New("too many batches waiting")
	ErrGone        = errors.New("unknown route") // the connection was closed
)

const (
	pathPrefix = "/telegraf/v1/connections/"
	// HealthPath answers 200 while the node takes batches.
	HealthPath = "/telegraf/v1/health"

	// waiting is how many batches of a route may wait or be written.
	waiting = 4
	// maxBytesInFlight bounds the bodies held at once.
	maxBytesInFlight = 16 << 20
	// requestBudget ends a request before the sender's timeout of 5 s.
	requestBudget = 4 * time.Second
	// exportBudget ends a reading of tags before the write timeout.
	exportBudget = 8 * time.Second
	// maxAuthFailures per address, connection and minute before the address
	// has to wait. Per connection, so that one wrong agent behind a shared
	// address, as of a load balancer, does not stop the other connections.
	maxAuthFailures = 10
)

// Ingest takes the metrics of a batch.
type Ingest func(ctx context.Context, sender string, batch []mapping.Metric) error

// Route is one connection on a listener.
type Route struct {
	Connection config.Connection
	Token      string // loopback listener; empty closes the route
	Ingest     Ingest
	// Export, of an output connection on the loopback listener, gives the
	// values telegraf asks for. sent is called when it has them.
	Export func(ctx context.Context) (body []byte, sent func(), err error)

	slots  chan struct{} // one batch is written at a time
	queued *atomic.Int32 // batches that wait or are being written
}

// Gateway serves one listener.
type Gateway struct {
	external bool
	routes   atomic.Pointer[map[int]*Route]
	inFlight atomic.Int64

	// Ready says whether this node takes batches now.
	Ready func() bool
	// AuthFailed, when set, is told of every refused credential.
	AuthFailed func(connection int, sender string)

	mu       sync.Mutex
	failures map[string][]time.Time
}

// New returns the gateway of the loopback listener, or of the external one.
func New(external bool, ready func() bool) *Gateway {
	g := &Gateway{external: external, Ready: ready, failures: map[string][]time.Time{}}
	g.SetRoutes(nil)
	return g
}

// SetRoutes replaces the route table.
func (g *Gateway) SetRoutes(routes []Route) {
	m := make(map[int]*Route, len(routes))
	for i := range routes {
		r := routes[i]
		r.slots, r.queued = make(chan struct{}, 1), new(atomic.Int32)
		m[r.Connection.Number] = &r
	}
	g.routes.Store(&m)
}

// Server is an HTTP server of the gateway with its timeouts.
func (g *Gateway) Server() *http.Server {
	return &http.Server{
		Handler:           g,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    8 << 10,
	}
}

// ServeHTTP implements http.Handler.
func (g *Gateway) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	sender, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		sender = req.RemoteAddr
	}
	if g.external && req.URL.Path == HealthPath && req.Method == http.MethodGet {
		if !g.Ready() {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		return
	}

	name, ok := strings.CutPrefix(req.URL.Path, pathPrefix)
	name, export := strings.CutSuffix(name, "/tags")
	name, ok2 := strings.CutSuffix(name, "/write")
	ok2 = ok2 != export
	n, err := strconv.Atoi(name)
	if !ok || !ok2 || err != nil || strconv.Itoa(n) != name {
		http.Error(w, "unknown route", http.StatusNotFound)
		return
	}
	r := (*g.routes.Load())[n]
	if r == nil || export == (r.Export == nil) {
		http.Error(w, "unknown route", http.StatusNotFound)
		return
	}
	if export {
		g.export(w, req, r, sender)
		return
	}
	if req.Method != http.MethodPost {
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
		return
	}
	if code := g.authorize(r, sender, req); code != 0 {
		if code == http.StatusUnauthorized && g.external {
			w.Header().Set("WWW-Authenticate", `Basic realm="telegraf"`)
		}
		http.Error(w, http.StatusText(code), code)
		return
	}
	if !g.Ready() {
		http.Error(w, ErrUnavailable.Error(), http.StatusServiceUnavailable)
		return
	}
	if enc := req.Header.Get("Content-Encoding"); enc != "" && enc != "identity" {
		http.Error(w, "compressed bodies are not accepted", http.StatusUnsupportedMediaType)
		return
	}

	size := req.ContentLength
	if size < 0 || size > mapping.MaxBytes {
		size = mapping.MaxBytes
	}
	if g.inFlight.Add(size) > maxBytesInFlight {
		g.inFlight.Add(-size)
		http.Error(w, ErrBusy.Error(), http.StatusTooManyRequests)
		return
	}
	defer g.inFlight.Add(-size)

	body, err := io.ReadAll(http.MaxBytesReader(w, req.Body, mapping.MaxBytes))
	if err != nil {
		if _, large := errors.AsType[*http.MaxBytesError](err); large {
			http.Error(w, "body too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "body not read", http.StatusServiceUnavailable)
		}
		return
	}
	batch, err := mapping.DecodeBatch(body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(req.Context(), requestBudget)
	defer cancel()
	err = r.commit(ctx, func() error { return r.Ingest(ctx, sender, batch) })
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrBusy):
		http.Error(w, ErrBusy.Error(), http.StatusTooManyRequests)
	case errors.Is(err, ErrGone):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, mapping.ErrReservedTag):
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
	case errors.Is(err, mapping.ErrRoute), errors.Is(err, mapping.ErrEnvelope):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, ErrUnavailable):
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
	default: // the reason stays in the log of this host
		http.Error(w, "not written, send again", http.StatusServiceUnavailable)
	}
}

// export answers telegraf with the values to publish.
func (g *Gateway) export(w http.ResponseWriter, req *http.Request, r *Route, sender string) {
	if req.Method != http.MethodGet {
		http.Error(w, "use GET", http.StatusMethodNotAllowed)
		return
	}
	if code := g.authorize(r, sender, req); code != 0 {
		http.Error(w, http.StatusText(code), code)
		return
	}
	if !g.Ready() {
		http.Error(w, ErrUnavailable.Error(), http.StatusServiceUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(req.Context(), exportBudget)
	defer cancel()
	body, sent, err := r.Export(ctx)
	if err != nil {
		http.Error(w, "the tags were not read", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	if _, err := w.Write(body); err == nil && http.NewResponseController(w).Flush() == nil {
		sent()
	}
}

// commit runs one batch of a route at a time, with a bounded queue.
func (r *Route) commit(ctx context.Context, f func() error) error {
	defer r.queued.Add(-1)
	if r.queued.Add(1) > waiting {
		return ErrBusy
	}
	select {
	case r.slots <- struct{}{}:
	case <-ctx.Done():
		return ErrBusy
	}
	defer func() { <-r.slots }()
	return f()
}

// authorize returns the status that refuses a request, or zero.
func (g *Gateway) authorize(r *Route, sender string, req *http.Request) int {
	if !g.external {
		token, ok := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
		if r.Token == "" || !ok || !same(token, r.Token) {
			g.failed(r, sender)
			return http.StatusUnauthorized
		}
		return 0
	}
	c := r.Connection
	if !allowed(c, sender) || !c.Open() {
		g.failed(r, sender)
		return http.StatusForbidden
	}
	if g.blocked(failureKey(sender, c.Number)) {
		return http.StatusTooManyRequests
	}
	user, password, ok := req.BasicAuth()
	// compare both, so that the time does not tell which one is wrong
	userOK, passwordOK := same(user, c.Username), same(password, c.Password)
	if !ok || !userOK || !passwordOK {
		g.failed(r, sender)
		return http.StatusUnauthorized
	}
	return 0
}

func same(a, b string) bool {
	x, y := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(x[:], y[:]) == 1
}

// allowed applies the address list of a connection; an empty list allows all.
func allowed(c config.Connection, sender string) bool {
	if len(c.AllowedIPs) == 0 {
		return true
	}
	ip := net.ParseIP(sender)
	for _, a := range c.AllowedIPs {
		if a.Equal(ip) {
			return true
		}
	}
	return false
}

// failed records a refused credential.
func (g *Gateway) failed(r *Route, sender string) {
	if g.AuthFailed != nil {
		g.AuthFailed(r.Connection.Number, sender)
	}
	if !g.external {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.failures) > 10000 { // forget rather than grow without bound
		clear(g.failures)
	}
	key := failureKey(sender, r.Connection.Number)
	list := append(g.failures[key], time.Now())
	g.failures[key] = list[max(0, len(list)-maxAuthFailures):]
}

func failureKey(sender string, connection int) string {
	return sender + "/" + strconv.Itoa(connection)
}

// blocked says whether an address failed too often in the last minute.
func (g *Gateway) blocked(key string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	list := g.failures[key]
	return len(list) >= maxAuthFailures && time.Since(list[0]) < time.Minute
}
