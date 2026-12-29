/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"telegraf-go/internal/config"
	"telegraf-go/internal/mapping"
)

func TestExport(t *testing.T) {
	const tags = "/telegraf/v1/connections/7/tags"
	ready, sent := true, 0
	var result error
	g := New(false, func() bool { return ready })
	g.SetRoutes([]Route{
		{Connection: config.Connection{Number: 7}, Token: "tok",
			Export: func(context.Context) ([]byte, func(), error) { return []byte("[]"), func() { sent++ }, result }},
		{Connection: config.Connection{Number: 8}, Token: "tok",
			Ingest: func(context.Context, string, []mapping.Metric) error { return nil }},
	})
	get := func(method, url, token string) (int, string) {
		req := httptest.NewRequest(method, url, nil)
		bearer(token)(req)
		w := httptest.NewRecorder()
		g.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	if code, text := get(http.MethodGet, tags, "tok"); code != 200 || text != "[]" || sent != 1 {
		t.Errorf("%d %q, %d", code, text, sent)
	}
	for _, c := range []struct {
		method, url, token string
		want               int
	}{
		{http.MethodPost, tags, "tok", 405},
		{http.MethodGet, tags, "other", 401},
		{http.MethodGet, "/telegraf/v1/connections/8/tags", "tok", 404},
		{http.MethodPost, path, "tok", 404}, // an output takes no batch
		{http.MethodPost, "/telegraf/v1/connections/8/write/tags", "tok", 404},
	} {
		if code, _ := get(c.method, c.url, c.token); code != c.want {
			t.Errorf("%s %s: %d, want %d", c.method, c.url, code, c.want)
		}
	}
	result = errors.New("boom")
	if code, text := get(http.MethodGet, tags, "tok"); code != 503 || text == "boom\n" {
		t.Errorf("%d %q", code, text)
	}
	ready = false
	if code, _ := get(http.MethodGet, tags, "tok"); code != 503 {
		t.Errorf("not ready: %d", code)
	}
	if sent != 1 {
		t.Errorf("%d told as sent", sent)
	}
}
