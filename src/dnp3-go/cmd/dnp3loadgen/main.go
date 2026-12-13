/*
 * DNP3 benchmark load generator for {json:scada}, in Go.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

// dnp3loadgen is a TCP outstation simulator for src/benchmark.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	dnp3 "github.com/dscsystems/go-dnp3"
	"github.com/dscsystems/go-dnp3/channel"
	"github.com/dscsystems/go-dnp3/outstation"
)

const eventCapacity = 4096

type point struct {
	station int
	index   uint16
	digital bool
	value   float64
	seq     int64
}

type change struct {
	index   uint16
	digital bool
	value   float64
}

type generator struct {
	mu       sync.Mutex
	stations []*outstation.Session
	points   []point
	rate     int
	seq      int64
}

func (g *generator) addStation(ctx context.Context, address string, analog, digital int) {
	s := outstation.New(outstation.Config{
		LocalAddr: 1, RemoteAddr: 1,
		Database:     outstation.DatabaseConfig{Analog: analog, Binary: digital},
		Events:       outstation.EventBufferConfig{MaxEvents: eventCapacity},
		Unsolicited:  outstation.UnsolicitedConfig{Enabled: true},
		WriteTimeout: 5 * time.Second,
	}, nil, nil)
	station := len(g.stations)
	g.stations = append(g.stations, s)
	db := s.Database()
	now := time.Now()
	for i := 0; i < analog; i++ {
		p := point{station: station, index: uint16(i), value: float64(float32(1 + rand.Float64()*999))}
		apply(db, change{index: p.index, value: p.value}, now)
		db.Configure(dnp3.TypeAnalog, p.index, outstation.PointConfig{
			Class: dnp3.Class1, StaticVariation: 5, EventVariation: 7,
		})
		g.points = append(g.points, p)
	}
	for i := 0; i < digital; i++ {
		// Start all binaries on so an untouched tag cannot pass as its default zero.
		p := point{station: station, index: uint16(i), digital: true, value: 1}
		apply(db, change{index: p.index, digital: true, value: p.value}, now)
		db.Configure(dnp3.TypeBinary, p.index, outstation.PointConfig{
			Class: dnp3.Class1, StaticVariation: 2, EventVariation: 2,
		})
		g.points = append(g.points, p)
	}
	go func() {
		log.Printf("DNP3 outstation on %s, %d analog + %d binary points", address, analog, digital)
		if err := s.Run(ctx, channel.TCPServer(address)); err != nil {
			log.Fatal(err)
		}
	}()
}

func apply(db *outstation.Database, c change, now time.Time) {
	if c.digital {
		db.UpdateBinary(c.index, dnp3.Binary{Value: c.value != 0, Flags: dnp3.Online, Time: dnp3.Unsynchronized(now)})
		return
	}
	db.UpdateAnalog(c.index, dnp3.Analog{Value: c.value, Flags: dnp3.Online, Time: dnp3.Unsynchronized(now)})
}

// The benchmark master clears restart, scans integrity, then enables
// unsolicited reporting. A completed third response on each station marks
// the end of that sequence. The runner separately verifies all tag values.
func (g *generator) ready() bool {
	for _, s := range g.stations {
		if s.Stats().ResponsesSent < 3 {
			return false
		}
	}
	return true
}

func (g *generator) run() {
	t := time.NewTicker(10 * time.Millisecond)
	defer t.Stop()
	last := time.Now()
	var fraction float64
	for now := range t.C {
		g.mu.Lock()
		if g.rate > 0 && g.ready() {
			budget := float64(g.rate)*min(now.Sub(last).Seconds(), 0.1) + fraction
			count := int(budget)
			fraction = budget - float64(count)
			g.generate(min(count, eventCapacity*len(g.stations)), now)
		} else {
			fraction = 0
		}
		g.mu.Unlock()
		last = now
	}
}

func (g *generator) generate(count int, now time.Time) {
	batches := make([][]change, len(g.stations))
	room := make([]int, len(g.stations))
	for i, s := range g.stations {
		room[i] = eventCapacity - s.Events().Total()
	}
	for range count {
		p := &g.points[rand.IntN(len(g.points))]
		if room[p.station] == 0 {
			continue
		}
		room[p.station]--
		if p.digital {
			p.value = 1 - p.value
		} else {
			v := float64(float32(p.value + rand.Float64()*2 - 1))
			if v == p.value {
				continue
			}
			p.value = v
		}
		g.seq++
		p.seq = g.seq
		batches[p.station] = append(batches[p.station], change{p.index, p.digital, p.value})
	}
	for i, batch := range batches {
		if len(batch) == 0 {
			continue
		}
		done := make(chan struct{})
		g.stations[i].Update(func(db *outstation.Database) {
			for _, c := range batch {
				apply(db, c, now)
			}
			close(done)
		})
		<-done
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (g *generator) serve(control string) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/rate", func(w http.ResponseWriter, r *http.Request) {
		rate, err := strconv.Atoi(r.URL.Query().Get("v"))
		if err != nil || rate < 0 {
			http.Error(w, "v must be a non-negative integer", http.StatusBadRequest)
			return
		}
		g.mu.Lock()
		g.rate = rate
		g.mu.Unlock()
		writeJSON(w, map[string]int{"rate": rate})
	})
	mux.HandleFunc("/stats", func(w http.ResponseWriter, _ *http.Request) {
		g.mu.Lock()
		var pending int
		for _, s := range g.stations {
			pending += s.Events().Total()
		}
		seq := g.seq
		g.mu.Unlock()
		writeJSON(w, map[string]any{"giDone": g.ready(), "seq": seq, "sent": seq - int64(pending), "pending": pending})
	})
	mux.HandleFunc("/values", func(w http.ResponseWriter, r *http.Request) {
		since := int64(-1)
		if v := r.URL.Query().Get("since"); v != "" {
			var err error
			since, err = strconv.ParseInt(v, 10, 64)
			if err != nil {
				http.Error(w, "since must be an integer", http.StatusBadRequest)
				return
			}
		}
		g.mu.Lock()
		values := make(map[string]float64)
		for i, p := range g.points {
			if p.seq > since {
				values[strconv.Itoa(i+1)] = p.value
			}
		}
		g.mu.Unlock()
		writeJSON(w, values)
	})
	return http.ListenAndServe(control, mux)
}

func main() {
	port := flag.Int("port", 20000, "first loopback outstation TCP port")
	control := flag.String("control", "127.0.0.1:2407", "HTTP control address")
	layout := flag.String("stations", "8000:2000", "comma-separated analog:binary counts per outstation")
	flag.Parse()

	stations := strings.Split(*layout, ",")
	if *port < 1 || *port > 65536-len(stations) {
		log.Fatal("outstation ports must be in 1..65535")
	}
	var counts [][2]int
	for _, spec := range stations {
		a, b, ok := strings.Cut(spec, ":")
		analog, errA := strconv.Atoi(a)
		binary, errB := strconv.Atoi(b)
		if !ok || errA != nil || errB != nil || analog < 0 || analog > 65536 ||
			binary < 0 || binary > 65536 || analog+binary == 0 {
			log.Fatalf("invalid station point counts %q", spec)
		}
		counts = append(counts, [2]int{analog, binary})
	}
	var g generator
	for i, count := range counts {
		g.addStation(context.Background(), net.JoinHostPort("127.0.0.1", fmt.Sprint(*port+i)), count[0], count[1])
	}
	go g.run()
	log.Fatal(g.serve(*control))
}
