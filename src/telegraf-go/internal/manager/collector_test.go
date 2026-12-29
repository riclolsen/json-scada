/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package manager

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"telegraf-go/internal/gateway"
	"telegraf-go/internal/render"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func init() { retryPeriod = 300 * time.Millisecond }

// fake takes the place of telegraf. It refuses a configuration, or ends at
// once with it, when a line matches the pattern in the file refuse or fail.
const fake = `#!/bin/sh
for a; do conf=$a; done
d=$(dirname "$0")
if [ "$1" = config ]; then
	[ -e "$d/refuse" ] && grep -q -f "$d/refuse" "$conf" && exit 1
	exit 0
fi
[ -e "$d/fail" ] && grep -q -f "$d/fail" "$conf" && exit 1
cp "$conf" "$d/last"
echo started >> "$d/starts"
exec sleep 600
`

type bench struct {
	*testing.T
	dir string
	m   *Manager
	c   *collector
}

func collecting(t *testing.T, docs ...bson.M) *bench {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell")
	}
	b := &bench{T: t, dir: t.TempDir()}
	bin := filepath.Join(b.dir, "telegraf")
	if err := os.WriteFile(bin, []byte(fake), 0o700); err != nil {
		t.Fatal(err)
	}
	b.m = &Manager{binary: bin, stateDir: t.TempDir()}
	b.m.address = "127.0.0.1:1"
	b.m.loopback = gateway.New(false, func() bool { return true })
	b.m.running.Store(build(docs, nil, false, newStore))
	return b
}

func (b *bench) start() {
	b.c = b.m.startCollector(context.Background(), &b.m.unit)
	b.Cleanup(b.c.stop)
	b.c.update(b.m.running.Load(), false)
}

func (b *bench) set(file, pattern string) {
	b.Helper()
	if err := os.WriteFile(filepath.Join(b.dir, file), []byte(pattern+"\n"), 0o600); err != nil {
		b.Fatal(err)
	}
}

func (b *bench) clear(file string) { _ = os.Remove(filepath.Join(b.dir, file)) }

func (b *bench) starts() int {
	text, _ := os.ReadFile(filepath.Join(b.dir, "starts"))
	return strings.Count(string(text), "started")
}

func (b *bench) wait(what string, limit time.Duration, ok func() bool) {
	b.Helper()
	for end := time.Now().Add(limit); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			b.Fatal("not in time: " + what)
		}
	}
}

func (b *bench) lastError(number int) string {
	c := b.m.running.Load().conns[number]
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastError
}

// runs says whether a child collects for exactly these connections.
func (b *bench) runs(numbers ...int) bool {
	p := b.m.child.Load()
	if !b.m.childUp.Load() || p == nil || len(*p) != len(numbers) {
		return false
	}
	for _, n := range numbers {
		if (*p)[n] == nil {
			return false
		}
	}
	return true
}

// every is a managed connection with an interval in seconds, by which the
// fake knows it.
func every(number int, ms string) bson.M {
	d := managedDoc(number)
	d["options"] = strings.Replace(d["options"].(string), "10000", ms, 1)
	return d
}

func TestRefusedConnectionIsTriedAgain(t *testing.T) {
	b := collecting(t, managedDoc(5))
	b.set("refuse", "10s")
	b.start()
	b.wait("refusal", 5*time.Second, func() bool { return b.lastError(5) != "" })
	b.clear("refuse")
	b.wait("start", 5*time.Second, func() bool { return b.runs(5) })
}

func TestRetryDoesNotStopTheChild(t *testing.T) {
	file := filepath.Join(t.TempDir(), "secrets.json")
	secret := func() {
		if err := os.WriteFile(file, []byte(`{"monitor":"mongodb://mon:pw@127.0.0.1:27017/"}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	secret()
	t.Setenv(SecretsEnv, file)
	five := managedDoc(5)
	five["options"] = strings.Replace(five["options"].(string), `"mem"`, `"mongodb","settings":{"uriSecret":"monitor"}`, 1)
	b := collecting(t, five, every(6, "7000"))
	b.set("refuse", "7s")
	b.start()
	b.wait("start without 6", 5*time.Second, func() bool { return b.runs(5) && b.starts() == 1 })
	// now a try fails for the running connection too
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	time.Sleep(4 * retryPeriod)
	if !b.runs(5) || b.starts() != 1 {
		t.Fatalf("the running child was touched, %d starts", b.starts())
	}
	secret()
	b.clear("refuse")
	b.wait("start with 6", 5*time.Second, func() bool { return b.runs(5, 6) && b.starts() == 2 })
}

func TestGivenUpChildIsStartedAgain(t *testing.T) {
	if testing.Short() {
		t.Skip("the supervisor takes 20 s to give up")
	}
	b := collecting(t, managedDoc(5))
	b.set("fail", "10s")
	b.start()
	b.wait("giving up", 40*time.Second, func() bool { return strings.Contains(b.lastError(5), "failed 5 times") })
	b.clear("fail")
	b.wait("start", 10*time.Second, func() bool { return b.runs(5) })
}

// A connection that became external has its agent as the only source, also
// when the previous child configuration is restored.
func TestRestoredChildLeavesExternalOut(t *testing.T) {
	b := collecting(t, managedDoc(5), managedDoc(6))
	b.start()
	b.wait("start", 5*time.Second, func() bool { return b.runs(5, 6) && b.starts() == 1 })
	b.set("fail", "7s")
	next := build([]bson.M{externalDoc(5), every(6, "7000")}, b.m.running.Load(), false, newStore)
	b.m.running.Store(next)
	b.c.update(next, true)
	b.wait("restore", 10*time.Second, func() bool { return b.runs(6) && b.starts() == 2 })
	last, err := os.ReadFile(filepath.Join(b.dir, "last"))
	if err != nil || strings.Contains(string(last), render.TokenEnv(5)) || !strings.Contains(string(last), render.TokenEnv(6)) {
		t.Errorf("the restored configuration has the wrong connections, %v", err)
	}
	// the failed configuration is not tried over the restored one
	time.Sleep(4 * retryPeriod)
	if !b.runs(6) || b.starts() != 2 {
		t.Errorf("the restored child was touched, %d starts", b.starts())
	}
}
