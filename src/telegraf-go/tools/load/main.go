/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Load generator used to qualify the TELEGRAF driver. It writes an instance
// with external connections into a TEST database, sends batches as the stock
// agent does and reports latency, losses and the use of resources of the
// manager. It removes the telegraf connections and points of that database.
//
// Run the manager, and a data processor to measure sample-to-processed time,
// against the same database.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	driver   = "TELEGRAF"
	first    = 5001
	user     = "load"
	password = "load-password"
	batch    = 100
)

var (
	uri      = flag.String("mongo", "", "connection string of the TEST replica set")
	dbName   = flag.String("db", "json_scada_load", "TEST database")
	bind     = flag.String("bind", "127.0.0.1:51950", "address of the external listener")
	routes   = flag.Int("routes", 1, "connections")
	points   = flag.Int("points", 1000, "points, shared by the connections")
	interval = flag.Duration("interval", 10*time.Second, "sending interval")
	duration = flag.Duration("duration", 2*time.Minute, "steady phase")
	burst    = flag.Duration("burst", 0, "extra phase at five times the steady rate")
	report   = flag.Duration("report", 0, "also report every so often (soak)")
	pid      = flag.Int("pid", 0, "process of the manager, to report its use of resources")
	logFile  = flag.String("log", "", "log file of the manager, to report its size")
	slow     = flag.Bool("slow", false, "add a sender that dribbles its body")
	keep     = flag.Bool("keep", false, "keep the connections and points of a previous run")
)

type stats struct {
	mu                        sync.Mutex
	post, processed           []float64
	sent, retries, lost, errs int
}

func (s *stats) add(list *[]float64, v float64) {
	s.mu.Lock()
	*list = append(*list, v)
	s.mu.Unlock()
}

func percentiles(v []float64) string {
	if len(v) == 0 {
		return "-"
	}
	v = slices.Clone(v)
	slices.Sort(v)
	at := func(p float64) float64 { return v[min(len(v)-1, int(p*float64(len(v))))] }
	return fmt.Sprintf("p50=%.0f p95=%.0f p99=%.0f max=%.0f n=%d", at(.5), at(.95), at(.99), v[len(v)-1], len(v))
}

var (
	start = time.Now()
	st    stats
	// last value sent of each point, by tag
	last   = map[string]float64{}
	lastMu sync.Mutex
)

func main() {
	flag.Parse()
	if *uri == "" || !strings.Contains(*dbName, "load") && !strings.Contains(*dbName, "test") {
		fmt.Println("-mongo is required and -db must be a database with load or test in its name")
		os.Exit(2)
	}
	if err := run(context.Background()); err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	client, err := mongo.Connect(options.Client().ApplyURI(*uri))
	if err != nil {
		return err
	}
	db := client.Database(*dbName)
	if !*keep {
		if err := setup(ctx, db); err != nil {
			return err
		}
	}
	if err := waitApplied(ctx, db); err != nil {
		return err
	}
	go watch(ctx, db)

	// discovery: the first round creates the points
	began := time.Now()
	round(*interval, false)
	for {
		n, err := db.Collection("realtimeData").CountDocuments(ctx, bson.M{"protocolSourceConnectionNumber": bson.M{"$gte": first}})
		if err != nil {
			return err
		}
		if n >= int64(*points) {
			break
		}
		if time.Since(began) > 5*time.Minute {
			return fmt.Errorf("only %d of %d points were created", n, *points)
		}
		time.Sleep(time.Second)
		round(*interval, false)
	}
	fmt.Printf("discovery: %d points in %.1f s\n", *points, time.Since(began).Seconds())
	time.Sleep(5 * time.Second)
	reset()

	if *slow {
		go dribble(ctx)
	}
	cpu0, t0 := cpuSeconds(), time.Now()
	steady(*interval, *duration)
	settle()
	summary("steady", cpu0, t0, settleTime)
	if *burst > 0 {
		reset()
		cpu0, t0 = cpuSeconds(), time.Now()
		steady(*interval/5, *burst)
		settle()
		summary("burst", cpu0, t0, settleTime)
	}
	return reconcile(ctx, db)
}

func reset() {
	st.mu.Lock()
	st.post, st.processed, st.sent, st.retries, st.lost, st.errs = nil, nil, 0, 0, 0, 0
	st.mu.Unlock()
}

// settle waits for the processor; the wait is not part of the measured rate
func settle() { time.Sleep(settleTime) }

const settleTime = 8 * time.Second

func steady(every, for_ time.Duration) {
	end := time.Now().Add(for_)
	nextReport := time.Now().Add(*report)
	cpu0, t0 := cpuSeconds(), time.Now()
	tick := time.NewTicker(every)
	defer tick.Stop()
	for time.Now().Before(end) {
		round(every, true)
		if *report > 0 && time.Now().After(nextReport) {
			summary(time.Now().Format("15:04:05"), cpu0, t0, 0)
			reset()
			cpu0, t0 = cpuSeconds(), time.Now()
			nextReport = time.Now().Add(*report)
		}
		<-tick.C
	}
}

// round sends every point once, the routes at the same time and the batches of
// a route one after the other, spread over most of the interval.
func round(every time.Duration, record bool) {
	var wg sync.WaitGroup
	per := *points / *routes
	for r := range *routes {
		wg.Go(func() {
			batches := (per + batch - 1) / batch
			gap := every * 8 / 10 / time.Duration(batches)
			for b := range batches {
				at := time.Now()
				send(first+r, r, b*batch, min(per, (b+1)*batch), record)
				time.Sleep(gap - time.Since(at))
			}
		})
	}
	wg.Wait()
}

func send(number, route, from, to int, record bool) {
	var b bytes.Buffer
	now := time.Now()
	value := float64(now.Sub(start).Microseconds()) / 1000
	b.WriteString(`{"metrics":[`)
	for i := from; i < to; i++ {
		if i > from {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"name":"load","tags":{"id":"%06d"},"fields":{"v":%.3f},"timestamp":%d}`, i, value, now.UnixMilli())
	}
	b.WriteString(`]}`)
	url := fmt.Sprintf("http://%s/telegraf/v1/connections/%d/write", *bind, number)
	for attempt := 0; attempt < 20; attempt++ {
		req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader(b.Bytes()))
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(user+":"+password)))
		at := time.Now()
		res, err := http.DefaultClient.Do(req)
		code := 0
		if err == nil {
			_, _ = io.Copy(io.Discard, res.Body)
			res.Body.Close()
			code = res.StatusCode
		}
		if code == http.StatusNoContent {
			lastMu.Lock()
			for i := from; i < to; i++ {
				last[fmt.Sprintf("R%d~load~id=%06d~v", route, i)] = value
			}
			lastMu.Unlock()
			if record {
				st.add(&st.post, float64(time.Since(at).Microseconds())/1000)
				st.mu.Lock()
				st.sent += to - from
				st.mu.Unlock()
			}
			return
		}
		st.mu.Lock()
		st.retries++
		if err != nil {
			st.errs++
		}
		st.mu.Unlock()
		time.Sleep(500 * time.Millisecond)
	}
	st.mu.Lock()
	st.lost += to - from
	st.mu.Unlock()
}

// dribble holds a request open, sending its body byte by byte.
func dribble(ctx context.Context) {
	for ctx.Err() == nil {
		r, w := io.Pipe()
		go func() {
			defer w.Close()
			for range 30 {
				if _, err := w.Write([]byte(" ")); err != nil {
					return
				}
				time.Sleep(time.Second)
			}
		}()
		req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("http://%s/telegraf/v1/connections/%d/write", *bind, first), r)
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(user+":"+password)))
		if res, err := http.DefaultClient.Do(req); err == nil {
			res.Body.Close()
		}
		time.Sleep(time.Second)
	}
}

// watch times the values the data processor derives.
func watch(ctx context.Context, db *mongo.Database) {
	cs, err := db.Collection("realtimeData").Watch(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"updateDescription.updatedFields.value": bson.M{"$exists": true}}}},
		{{Key: "$project", Value: bson.M{"updateDescription.updatedFields.value": 1}}},
	})
	if err != nil {
		fmt.Println("change stream:", err)
		return
	}
	for cs.Next(ctx) {
		var e struct {
			Update struct {
				Fields struct {
					Value float64 `bson:"value"`
				} `bson:"updatedFields"`
			} `bson:"updateDescription"`
		}
		if cs.Decode(&e) == nil && e.Update.Fields.Value > 0 {
			st.add(&st.processed, float64(time.Since(start).Microseconds())/1000-e.Update.Fields.Value)
		}
	}
}

func summary(name string, cpu0 float64, t0 time.Time, idle time.Duration) {
	st.mu.Lock()
	defer st.mu.Unlock()
	secs := time.Since(t0).Seconds()
	fmt.Printf("%s: %.0f updates/s sent=%d retries=%d lost=%d errors=%d\n  post ms: %s\n  processed ms: %s\n",
		name, float64(st.sent)/(secs-idle.Seconds()), st.sent, st.retries, st.lost, st.errs, percentiles(st.post), percentiles(st.processed))
	if *pid > 0 {
		rss, fds := usage()
		size := int64(0)
		if i, err := os.Stat(*logFile); err == nil {
			size = i.Size()
		}
		fmt.Printf("  manager: cpu=%.0f%% rss=%d MiB fds=%d log=%d bytes\n", 100*(cpuSeconds()-cpu0)/secs, rss/1024, fds, size)
	}
}

func usage() (rssKiB, fds int) {
	b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/status", *pid))
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 1 && f[0] == "VmRSS:" {
			rssKiB, _ = strconv.Atoi(f[1])
		}
	}
	d, _ := os.ReadDir(fmt.Sprintf("/proc/%d/fd", *pid))
	return rssKiB, len(d)
}

func cpuSeconds() float64 {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", *pid))
	if err != nil {
		return 0
	}
	s := string(b)
	f := strings.Fields(s[strings.LastIndexByte(s, ')')+1:])
	u, _ := strconv.ParseFloat(f[11], 64)
	k, _ := strconv.ParseFloat(f[12], 64)
	return (u + k) / 100 // USER_HZ
}

func setup(ctx context.Context, db *mongo.Database) error {
	mine := bson.M{"protocolDriver": driver}
	if _, err := db.Collection("protocolConnections").DeleteMany(ctx, mine); err != nil {
		return err
	}
	if _, err := db.Collection("realtimeData").DeleteMany(ctx, bson.M{"protocolSourceConnectionNumber": bson.M{"$gte": first}}); err != nil {
		return err
	}
	per := *points / *routes
	opts, _ := json.Marshal(map[string]any{"version": 1, "mode": "external",
		"mapping": map[string]any{"namespace": "NS", "rules": []any{map[string]any{"measurement": "load", "identityTags": []string{"id"}, "fields": map[string]any{"v": map[string]any{}}}}},
		"limits":  map[string]any{"maxPoints": per, "maxNewPointsPerMinute": 100000}})
	for r := range *routes {
		o := strings.Replace(string(opts), `"namespace":"NS"`, fmt.Sprintf(`"namespace":"R%d"`, r), 1)
		_, err := db.Collection("protocolConnections").InsertOne(ctx, bson.M{
			"protocolDriver": driver, "protocolDriverInstanceNumber": 1.0, "protocolConnectionNumber": float64(first + r),
			"name": fmt.Sprintf("LOAD%d", r), "description": "load test", "enabled": true, "commandsEnabled": false,
			"autoCreateTags": true, "ipAddressLocalBind": *bind, "ipAddresses": bson.A{}, "username": user, "password": password,
			"options": o, "stats": nil,
		})
		if err != nil {
			return err
		}
	}
	_, err := db.Collection("protocolDriverInstances").UpdateOne(ctx,
		bson.M{"protocolDriver": driver, "protocolDriverInstanceNumber": 1},
		bson.M{"$set": bson.M{"enabled": true}, "$inc": bson.M{"configRequestedRevision": 1.0, "configSavedRevision": 1.0}})
	return err
}

func waitApplied(ctx context.Context, db *mongo.Database) error {
	url := fmt.Sprintf("http://%s/telegraf/v1/connections/%d/write", *bind, first+*routes-1)
	for range 60 {
		req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(`{"metrics":[]}`))
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(user+":"+password)))
		if res, err := http.DefaultClient.Do(req); err == nil {
			res.Body.Close()
			// an empty batch is refused (400) once the route is open and authorized
			if res.StatusCode == http.StatusNoContent || res.StatusCode == http.StatusBadRequest {
				return nil
			}
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("the route did not open")
}

// reconcile compares what was accepted last with what is stored.
func reconcile(ctx context.Context, db *mongo.Database) error {
	cur, err := db.Collection("realtimeData").Find(ctx, bson.M{"protocolSourceConnectionNumber": bson.M{"$gte": first}},
		options.Find().SetProjection(bson.M{"tag": 1, "value": 1, "sourceDataUpdate.valueAtSource": 1}))
	if err != nil {
		return err
	}
	var docs []struct {
		Tag    string  `bson:"tag"`
		Value  float64 `bson:"value"`
		Source struct {
			Value float64 `bson:"valueAtSource"`
		} `bson:"sourceDataUpdate"`
	}
	if err := cur.All(ctx, &docs); err != nil {
		return err
	}
	stored, processed := 0, 0
	lastMu.Lock()
	defer lastMu.Unlock()
	for _, d := range docs {
		if d.Source.Value == last[d.Tag] {
			stored++
		}
		if d.Value == last[d.Tag] {
			processed++
		}
	}
	fmt.Printf("reconcile: points=%d stored-last-value=%d processed-last-value=%d of %d\n", len(docs), stored, processed, len(last))
	return nil
}
