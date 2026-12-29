package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"telegraf-go/internal/config"
	"telegraf-go/internal/mapping"
)

const (
	path = "/telegraf/v1/connections/7/write"
	body = `{"metrics":[{"name":"m","tags":{},"fields":{"f":1},"timestamp":1798503208000}]}`
)

func post(g *Gateway, url, payload string, set func(*http.Request)) int {
	req := httptest.NewRequest(http.MethodPost, url, strings.NewReader(payload))
	req.RemoteAddr = "10.0.0.1:5000"
	if set != nil {
		set(req)
	}
	w := httptest.NewRecorder()
	g.ServeHTTP(w, req)
	return w.Code
}

func bearer(token string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }
}

func basic(user, password string) func(*http.Request) {
	return func(r *http.Request) { r.SetBasicAuth(user, password) }
}

func TestLoopbackStatus(t *testing.T) {
	var ready atomic.Bool
	ready.Store(true)
	var result error
	g := New(false, ready.Load)
	g.SetRoutes([]Route{{
		Connection: config.Connection{Number: 7}, Token: "tok",
		Ingest: func(context.Context, string, []mapping.Metric) error { return result },
	}})
	ok := bearer("tok")
	for _, c := range []struct {
		name, url, body string
		set             func(*http.Request)
		err             error
		want            int
	}{
		{"accepted", path, body, ok, nil, 204},
		{"no token", path, body, nil, nil, 401},
		{"wrong token", path, body, bearer("other"), nil, 401},
		{"unknown route", "/telegraf/v1/connections/8/write", body, ok, nil, 404},
		{"padded number", "/telegraf/v1/connections/07/write", body, ok, nil, 404},
		{"no health here", HealthPath, body, ok, nil, 404},
		{"compressed", path, body, func(r *http.Request) { ok(r); r.Header.Set("Content-Encoding", "gzip") }, nil, 415},
		{"too large", path, strings.Repeat(" ", mapping.MaxBytes+1), ok, nil, 413},
		{"bad envelope", path, "{", ok, nil, 400},
		{"other route", path, body, ok, mapping.ErrRoute, 400},
		{"reserved tag", path, body, ok, mapping.ErrReservedTag, 422},
		{"standby", path, body, ok, ErrUnavailable, 503},
		{"database", path, body, ok, errors.New("boom"), 503},
	} {
		result = c.err
		if got := post(g, c.url, c.body, c.set); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
	ready.Store(false)
	if got := post(g, path, body, ok); got != 503 {
		t.Errorf("not ready: %d", got)
	}
}

func TestQueueIsBounded(t *testing.T) {
	release := make(chan struct{})
	var written atomic.Int32
	g := New(false, func() bool { return true })
	g.SetRoutes([]Route{{
		Connection: config.Connection{Number: 7}, Token: "tok",
		Ingest: func(context.Context, string, []mapping.Metric) error {
			<-release
			written.Add(1)
			return nil
		},
	}})
	codes := make(chan int, 20)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { codes <- post(g, path, body, bearer("tok")) })
	}
	for range 20 - waiting {
		if code := <-codes; code != http.StatusTooManyRequests {
			t.Fatalf("status %d", code)
		}
	}
	close(release)
	wg.Wait()
	if written.Load() != waiting {
		t.Errorf("%d written", written.Load())
	}
}

func TestExternal(t *testing.T) {
	ready := true
	g := New(true, func() bool { return ready })
	ingest := func(context.Context, string, []mapping.Metric) error { return nil }
	g.SetRoutes([]Route{
		{Connection: config.Connection{Number: 7, Username: "u", Password: "p"}, Ingest: ingest},
		{Connection: config.Connection{Number: 8}, Ingest: ingest},
		{Connection: config.Connection{Number: 9, Username: "v", Password: "q"}, Ingest: ingest},
	})
	if got := post(g, path, body, basic("u", "p")); got != 204 {
		t.Errorf("accepted: %d", got)
	}
	if got := post(g, "/telegraf/v1/connections/8/write", body, basic("", "")); got != 403 {
		t.Errorf("closed route: %d", got)
	}
	if got := post(g, path, body, bearer("p")); got != 401 {
		t.Errorf("bearer: %d", got)
	}
	for range maxAuthFailures {
		post(g, path, body, basic("u", "x"))
	}
	if got := post(g, path, body, basic("u", "p")); got != 429 {
		t.Errorf("after failures: %d", got)
	}
	// agents behind one balancer share the address
	if got := post(g, "/telegraf/v1/connections/9/write", body, basic("v", "q")); got != 204 {
		t.Errorf("another connection of the address: %d", got)
	}

	health := func() int {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest(http.MethodGet, HealthPath, nil))
		return w.Code
	}
	if got := health(); got != 200 {
		t.Errorf("health: %d", got)
	}
	ready = false
	if got := health(); got != 503 {
		t.Errorf("health on standby: %d", got)
	}
}
