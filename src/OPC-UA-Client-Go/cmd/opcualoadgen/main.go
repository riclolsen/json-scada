/*
 * OPC UA benchmark load generator for {json:scada}, in Go.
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

// opcualoadgen serves the OPC UA variables used by src/benchmark.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gopcua/opcua/id"
	"github.com/gopcua/opcua/server"
	"github.com/gopcua/opcua/ua"
)

const firstNodeID = 1000

type point struct {
	nodeID  *ua.NodeID
	digital bool
	value   float64
	seq     int64
	data    atomic.Pointer[ua.DataValue]
}

// store publishes an immutable DataValue for server reads, including reads
// triggered asynchronously by CreateMonitoredItems.
func (p *point) store(now time.Time) {
	var value any = p.value
	if p.digital {
		value = p.value != 0
	}
	p.data.Store(&ua.DataValue{
		EncodingMask: ua.DataValueValue | ua.DataValueSourceTimestamp,
		Value:        ua.MustVariant(value), SourceTimestamp: now,
	})
}

type generator struct {
	mu     sync.Mutex
	srv    *server.Server
	points []point
	rate   int
	seq    int64
}

func newGenerator(port, analog, digital int) *generator {
	srv := server.New(
		server.EndPoint("127.0.0.1", port),
		server.EnableSecurity("None", ua.MessageSecurityModeNone),
		server.EnableAuthMode(ua.UserTokenTypeAnonymous),
	)
	ns := server.NewNodeNameSpace(srv, "Benchmark")
	g := &generator{srv: srv, points: make([]point, analog+digital)}
	root := ns.Objects()
	now := time.Now()
	for i := range g.points {
		p := &g.points[i]
		p.nodeID = ua.NewNumericNodeID(ns.ID(), uint32(firstNodeID+i))
		p.digital = i >= analog
		p.value = 1
		if !p.digital {
			p.value += rand.Float64() * 999
		}
		p.store(now)
		node := server.NewVariableNode(p.nodeID, "Point "+strconv.Itoa(i+1), func() *ua.DataValue {
			return p.data.Load()
		})
		ns.AddNode(node)
		root.AddRef(node, server.RefTypeIDOrganizes, true)
	}
	return g
}

func (g *generator) ready() bool {
	service := g.srv.MonitoredItemService
	service.Mu.Lock()
	defer service.Mu.Unlock()
	count := len(service.Nodes)
	if _, ok := service.Nodes[ua.NewNumericNodeID(0, id.Server_ServerStatus_CurrentTime).String()]; ok {
		count--
	}
	return count == len(g.points)
}

func (g *generator) run() {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	last := time.Now()
	lastHeartbeat := last
	heartbeat := ua.NewNumericNodeID(0, id.Server_ServerStatus_CurrentTime)
	var fraction float64
	for now := range ticker.C {
		if now.Sub(lastHeartbeat) >= time.Second {
			g.srv.ChangeNotification(heartbeat)
			lastHeartbeat = now
		}
		g.mu.Lock()
		if g.rate > 0 && g.ready() {
			budget := float64(g.rate)*min(now.Sub(last).Seconds(), 0.1) + fraction
			count := int(budget)
			fraction = budget - float64(count)
			for range count {
				p := &g.points[rand.IntN(len(g.points))]
				if p.digital {
					p.value = 1 - p.value
				} else {
					p.value += rand.Float64()*2 - 1
				}
				g.seq++
				p.seq = g.seq
				p.store(now)
				g.srv.ChangeNotification(p.nodeID)
			}
		} else {
			fraction = 0
		}
		g.mu.Unlock()
		last = now
	}
}

func writeJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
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
		seq := g.seq
		g.mu.Unlock()
		// The server may coalesce several changes into one publish.
		writeJSON(w, map[string]any{"giDone": g.ready(), "seq": seq, "sent": seq})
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
		for i := range g.points {
			p := &g.points[i]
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
	port := flag.Int("port", 4842, "OPC UA loopback TCP port")
	control := flag.String("control", "127.0.0.1:2407", "HTTP control address")
	analog := flag.Int("analog", 8000, "number of Double variables")
	digital := flag.Int("digital", 2000, "number of Boolean variables")
	flag.Parse()
	if *port < 1 || *port > 65535 || *analog < 0 || *digital < 0 ||
		*analog > 999999 || *digital > 999999 || *analog+*digital < 1 || *analog+*digital > 999999 {
		log.Fatal("port must be in 1..65535 and total point count in 1..999999")
	}

	g := newGenerator(*port, *analog, *digital)
	if err := g.srv.Start(context.Background()); err != nil {
		log.Fatal(err)
	}
	log.Printf("OPC UA server on opc.tcp://%s, %d Double + %d Boolean variables, control on %s",
		net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)), *analog, *digital, *control)
	go g.run()
	log.Fatal(g.serve(*control))
}
