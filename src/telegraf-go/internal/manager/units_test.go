/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package manager

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"telegraf-go/internal/plugins"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func ownDoc(number int, options string) bson.M {
	return with(managedDoc(number), "options", options)
}

// known has the manager not ask the fake for a description.
func (b *bench) known(names ...string) {
	b.m.described.current(b.m.binary)
	for _, n := range names {
		b.m.described.one[n] = plugins.Description{}
	}
}

// A plugin outside the catalog may end telegraf: it must not take the shared
// child with it.
func TestOwnPluginHasItsOwnChild(t *testing.T) {
	b := collecting(t, managedDoc(5),
		ownDoc(6, `{"version":1,"mode":"managed","input":{"plugin":"modbus","intervalMs":7000,"config":{}},"mapping":{"namespace":"N"}}`),
		ownDoc(7, `{"version":1,"mode":"output","output":{"plugin":"mqtt"},"source":{"intervalMs":8000}}`))
	b.known("inputs.modbus", "outputs.mqtt")
	cli, err := mongo.Connect(options.Client().ApplyURI("mongodb://127.0.0.1:1")) // never used
	if err != nil {
		t.Fatal(err)
	}
	b.m.db = cli.Database("none")
	b.set("fail", "inputs.modbus")
	cs := b.m.startCollectors(context.Background())
	defer cs.stop()
	cs.update(b.m.running.Load(), false)
	b.wait("shared child and output", 5*time.Second, func() bool {
		u := b.m.unitOf(7)
		return b.runs(5) && u != nil && u.childUp.Load()
	})
	b.wait("failure", 5*time.Second, func() bool { return b.lastError(6) != "" })
	if !b.runs(5) || b.lastError(5) != "" || b.lastError(7) != "" {
		t.Error("the failure of 6 reached another connection")
	}
	if got := len(b.m.collecting()); got != 3 {
		t.Errorf("%d connections collect", got)
	}

	// a connection that is gone only ends its own child
	next := build([]bson.M{managedDoc(5)}, b.m.running.Load(), false, newStore)
	b.m.running.Store(next)
	cs.update(next, false)
	b.wait("end of 7", 5*time.Second, func() bool { return !b.m.unitOf(7).childUp.Load() })
	if !b.runs(5) {
		t.Error("the shared child stopped")
	}
}

// ask puts a job and waits for its end.
func ask(t *testing.T, coll *mongo.Collection, job bson.M) bson.M {
	t.Helper()
	ctx := context.Background()
	job["protocolDriverInstanceNumber"], job["status"] = 1, "pending"
	job["createdAt"], job["expiresAt"] = time.Now(), time.Now().Add(time.Minute)
	r, err := coll.InsertOne(ctx, job)
	if err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(40 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		var d bson.M
		if err := coll.FindOne(ctx, bson.M{"_id": r.InsertedID}).Decode(&d); err != nil {
			t.Fatal(err)
		}
		if d["status"] == "done" || d["status"] == "failed" {
			return d
		}
	}
	t.Fatalf("no answer to %v", job)
	return nil
}

// TestPluginsEndToEnd runs the driver with the real telegraf: an input and an
// output outside the catalog, and the questions of the server.
func TestPluginsEndToEnd(t *testing.T) {
	db := instances(t)
	if os.Getenv(BinaryEnv) == "" {
		t.Skip(BinaryEnv + " is not set")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var mu sync.Mutex
	var received []string
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, _ := r.BasicAuth()
		if user != "u" || password != `p$HOME"\w` {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `{"level":12.5,"site":"S1"}`)
			return
		}
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		received = append(received, string(body))
	}))
	defer site.Close()
	taken := func() string {
		mu.Lock()
		defer mu.Unlock()
		return strings.Join(received, "")
	}

	file := filepath.Join(t.TempDir(), "secrets.json")
	if err := os.WriteFile(file, []byte(`{"pw":{"value":"p$HOME\"\\w"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(SecretsEnv, file)

	at := time.Now().Add(-time.Minute)
	point := func(id float64, tag string, value float64) bson.M {
		return bson.M{"_id": id, "tag": tag, "group1": "PUB", "type": "analog", "origin": "supervised", "value": value, "timeTag": at}
	}
	if _, err := db.Collection("realtimeData").InsertMany(ctx, []any{point(1, "T1", 1.25), point(2, "T2", 3), with(point(3, "T3", 4), "group1", "PRIVATE")}); err != nil {
		t.Fatal(err)
	}
	input := with(ownDoc(1, fmt.Sprintf(`{"version":1,"mode":"managed","input":{"plugin":"http","intervalMs":1000,"config":{
		"urls":[%q],"username":"u","password":{"@secret":"pw"},"data_format":"json","tag_keys":["site"]}},
		"mapping":{"namespace":"IN"}}`, site.URL)), "autoCreateTags", true)
	output := ownDoc(2, fmt.Sprintf(`{"version":1,"mode":"output","output":{"plugin":"http","config":{
		"url":%q,"username":"u","password":{"@secret":"pw"},"data_format":"influx"}},
		"source":{"group1":["PUB"],"intervalMs":1000,"measurement":"scada"}}`, site.URL))
	for _, d := range []bson.M{input, output} {
		d["protocolDriver"], d["protocolDriverInstanceNumber"] = "TELEGRAF", 1
		if _, err := db.Collection("protocolConnections").InsertOne(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	setField(t, db, "nodeNames", bson.A{"a"})

	ended := make(chan error, 1)
	go func() {
		ended <- Run(ctx, jsconfig.Config{NodeName: "a", MongoConnectionString: os.Getenv("JS_TG_TEST_MONGO"), MongoDatabaseName: db.Name()}, 1)
	}()
	defer func() {
		cancel()
		if err := <-ended; err != nil {
			t.Error(err)
		}
	}()
	wait := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(60 * time.Second); !ok(); time.Sleep(200 * time.Millisecond) {
			if time.Now().After(end) {
				var c bson.M
				list, _ := db.Collection("protocolConnections").Find(ctx, bson.M{})
				for list.Next(ctx) {
					_ = list.Decode(&c)
					t.Log(c["stats"])
				}
				t.Fatalf("not in time: %s; received %s", what, taken())
			}
		}
	}
	wait("the first values", func() bool { return strings.Contains(taken(), "tag=T2") })
	got := taken()
	if !strings.Contains(got, "scada,group1=PUB,tag=T1 ") || !strings.Contains(got, "value=1.25") ||
		!strings.Contains(got, fmt.Sprint(at.UnixMilli())) || strings.Contains(got, "T3") || strings.Contains(got, "url=") {
		t.Errorf("received %s", got)
	}
	if n := strings.Count(got, "tag=T1"); n != 1 {
		t.Errorf("an unchanged value was sent %d times", n)
	}
	if _, err := db.Collection("realtimeData").UpdateOne(ctx, bson.M{"_id": 1.0}, bson.M{"$set": bson.M{"value": 7.5, "timeTag": time.Now()}}); err != nil {
		t.Fatal(err)
	}
	wait("the change", func() bool { return strings.Contains(taken(), "value=7.5") })

	var made bson.M
	wait("the point of the input", func() bool {
		return db.Collection("realtimeData").FindOne(ctx, bson.M{"protocolSourceConnectionNumber": 1}).Decode(&made) == nil
	})
	t.Logf("point %v %v", made["tag"], made["protocolSourceObjectAddress"])
	if text := fmt.Sprint(made["protocolSourceObjectAddress"]); !strings.Contains(text, "level") || !strings.Contains(text, "S1") {
		t.Errorf("point %v", made)
	}

	jobs := db.Collection(PluginJobsCollection)
	text := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	if d := ask(t, jobs, bson.M{"kind": "inputs", "plugin": ""}); !strings.Contains(text(d), `"modbus"`) || strings.Contains(text(d), `"exec"`) {
		t.Errorf("list %v", d)
	}
	if d := ask(t, jobs, bson.M{"kind": "outputs", "plugin": "mqtt"}); !strings.Contains(text(d), `"servers"`) {
		t.Errorf("description %v", d)
	}
	for _, name := range []string{"exec", "no_such"} {
		if d := ask(t, jobs, bson.M{"kind": "inputs", "plugin": name}); d["status"] != "failed" || fmt.Sprint(d["error"]) == "" {
			t.Errorf("%s: %v", name, d)
		}
	}

	previews := db.Collection(PreviewCollection)
	if d := ask(t, previews, bson.M{"connection": input}); d["status"] != "done" || !strings.Contains(text(d["result"]), "level") {
		t.Errorf("preview of the input %v", d)
	}
	before := strings.Count(taken(), "tag=T2")
	if d := ask(t, previews, bson.M{"connection": output}); d["status"] != "done" || !strings.Contains(text(d["result"]), `"T2"`) {
		t.Errorf("preview of the output %v", d)
	}
	if strings.Count(taken(), "tag=T2") != before {
		t.Error("the preview sent something")
	}
	bad := ownDoc(2, `{"version":1,"mode":"output","output":{"plugin":"http","config":{"no_such":1}},"source":{"intervalMs":1000}}`)
	if d := ask(t, previews, bson.M{"connection": bad}); d["status"] != "failed" || !strings.Contains(fmt.Sprint(d["error"]), "no_such") {
		t.Errorf("preview with an unknown setting %v", d)
	}
	service := ownDoc(3, `{"version":1,"mode":"managed","input":{"plugin":"socket_listener","intervalMs":1000,"config":{"service_address":"udp4://127.0.0.1:18125","data_format":"influx"}},"mapping":{"namespace":"N"}}`)
	sender, err := net.Dial("udp4", "127.0.0.1:18125")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sender.Close() }()
	stop := make(chan struct{})
	defer close(stop)
	go func() { // a device that sends when it wants
		for {
			select {
			case <-stop:
				return
			case <-time.After(4 * time.Second):
				_, _ = io.WriteString(sender, "pushed value=7")
			}
		}
	}()
	begun := time.Now()
	d := ask(t, previews, bson.M{"connection": service})
	if d["status"] != "done" || !strings.Contains(text(d["result"]), "pushed") {
		t.Errorf("preview of an input that is sent its data %v", d)
	}
	t.Logf("service input after %v: %v %v", time.Since(begun), d["status"], d["error"])
}
