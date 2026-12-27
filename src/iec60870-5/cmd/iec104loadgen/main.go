/*
 * IEC 60870-5-104 load generator for {json:scada} benchmarks
 * {json:scada} - Copyright (c) 2020 - 2026 - Ricardo L. Olsen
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

// iec104loadgen is an IEC 60870-5-104 outstation for throughput benchmarks
// (src/benchmark). It serves -analog measured floats (M_ME_NC_1, IOA 1..N)
// and -digital single points (IOA N+1..N+M; M_SP_NA_1 in interrogation,
// M_SP_TB_1 with a local time tag when spontaneous) on one common address,
// answers general interrogation with all of them, and sends
// spontaneous changes of randomly chosen points at a rate set through its
// HTTP control endpoint:
//
//	GET /rate?v=<values per second>  set the spontaneous rate (0 stops)
//	GET /stats                       JSON: connected, giDone, rate, sent, seq
//	GET /values[?since=<seq>]        JSON: last value sent per IOA; with since,
//	                                 only the points changed after that seq
//	POST /initial                    JSON object of value by IOA, not sent: for
//	                                 the interrogation
//	POST /play                       play a script, one JSON object per line:
//	                                 ms (when, from the start), ioa, v, src
//	                                 (event time in ms from the start, digital
//	                                 only), invalid. See play.go
//
// Sending waits for room in the session's send buffer, so a master that
// cannot keep up lowers the rate actually sent (see "sent" in /stats).
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"log"
	"math/rand/v2"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/riclolsen/go-iecp5/asdu"
	"github.com/riclolsen/go-iecp5/cs104"

	"iec60870-5/internal/conv"
)

// asduObjects is the number of information objects per ASDU.
const asduObjects = 30

// tick is the spontaneous send period.
const tick = 10 * time.Millisecond

type gen struct {
	ca      asdu.CommonAddr
	analog  int
	digital int
	random  int // points 1..random take part in the random changes

	mu     sync.Mutex
	values []float64 // index ioa-1; analog values as float32, digital 0/1
	seq    int64     // spontaneous changes made so far
	chgSeq []int64   // index ioa-1; seq of the point's last change (0: none)
	conn   asdu.Connect

	rate    atomic.Int64 // values per second
	sent    atomic.Int64 // spontaneous values sent
	playing atomic.Bool
	played  atomic.Int64 // events of the script sent
	giDone  atomic.Bool
	giCount atomic.Int64
}

func (g *gen) points() int { return g.analog + g.digital }

func (g *gen) isDigital(ioa int) bool { return ioa > g.analog }

// digitalType is the TypeID of digital points: time-tagged single points for
// spontaneous changes, plain single points for interrogation (the standard
// does not allow time tags with cause "interrogated").
func digitalType(cot asdu.Cause) asdu.TypeID {
	if cot == asdu.Spontaneous {
		return asdu.M_SP_TB_1
	}
	return asdu.M_SP_NA_1
}

// infoObj builds the information object of ioa with value v. IEC 104 time
// tags carry no zone: the server sends them in local time (see main), as the
// driver reads them.
func (g *gen) infoObj(ioa int, v float64, cot asdu.Cause) *conv.InfoObject {
	if g.isDigital(ioa) {
		if digitalType(cot) == asdu.M_SP_TB_1 {
			now := time.Now().UTC()
			return conv.BuildInfoObj(30, ioa, v, false, 0, conv.Quality{}, &now, 1, 0, false)
		}
		return conv.BuildInfoObj(1, ioa, v, false, 0, conv.Quality{}, nil, 1, 0, false)
	}
	return conv.BuildInfoObj(13, ioa, v, false, 0, conv.Quality{}, nil, 1, 0, false)
}

// send sends one ASDU of objs, waiting for room in a full send buffer.
func (g *gen) send(c asdu.Connect, cot asdu.Cause, typeID asdu.TypeID, objs []*conv.InfoObject) error {
	deadline := time.Now().Add(10 * time.Second)
	for {
		err := conv.SendInfoBatch(c, asdu.CauseOfTransmission{Cause: cot}, g.ca, typeID, objs)
		if !errors.Is(err, cs104.ErrBufferFulled) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(time.Millisecond)
	}
}

// sendPoints sends the current values of ioas, grouped by type.
func (g *gen) sendPoints(c asdu.Connect, cot asdu.Cause, ioas []int) error {
	var an, dg []*conv.InfoObject
	flush := func(objs *[]*conv.InfoObject, typeID asdu.TypeID) error {
		if len(*objs) == 0 {
			return nil
		}
		err := g.send(c, cot, typeID, *objs)
		*objs = (*objs)[:0]
		return err
	}
	for _, ioa := range ioas {
		g.mu.Lock()
		v := g.values[ioa-1]
		g.mu.Unlock()
		if g.isDigital(ioa) {
			dg = append(dg, g.infoObj(ioa, v, cot))
			if len(dg) == asduObjects {
				if err := flush(&dg, digitalType(cot)); err != nil {
					return err
				}
			}
		} else {
			an = append(an, g.infoObj(ioa, v, cot))
			if len(an) == asduObjects {
				if err := flush(&an, asdu.M_ME_NC_1); err != nil {
					return err
				}
			}
		}
	}
	if err := flush(&an, asdu.M_ME_NC_1); err != nil {
		return err
	}
	return flush(&dg, digitalType(cot))
}

// spontaneous sends changes of random points at the configured rate.
func (g *gen) spontaneous() {
	t := time.NewTicker(tick)
	defer t.Stop()
	var budget float64
	last := time.Now()
	ioas := make([]int, 0, 1024)
	for now := range t.C {
		dt := now.Sub(last).Seconds()
		last = now
		rate := g.rate.Load()
		g.mu.Lock()
		c := g.conn
		g.mu.Unlock()
		if rate <= 0 || c == nil || !g.giDone.Load() {
			budget = 0
			continue
		}
		budget += float64(rate) * dt
		n := int(budget)
		if n == 0 {
			continue
		}
		// a master that cannot keep up must not build an unbounded burst
		if max := int(float64(rate)*0.1) + 1; n > max {
			n = max
		}
		budget -= float64(n)
		ioas = ioas[:0]
		g.mu.Lock()
		for i := 0; i < n; i++ {
			ioa := 1 + rand.IntN(g.random)
			g.seq++
			g.chgSeq[ioa-1] = g.seq
			if g.isDigital(ioa) {
				g.values[ioa-1] = 1 - g.values[ioa-1]
			} else {
				v := g.values[ioa-1] + rand.Float64()*2 - 1
				g.values[ioa-1] = float64(float32(v))
			}
			ioas = append(ioas, ioa)
		}
		g.mu.Unlock()
		if err := g.sendPoints(c, asdu.Spontaneous, ioas); err != nil {
			log.Printf("spontaneous send: %v", err)
			continue
		}
		g.sent.Add(int64(n))
	}
}

// handler answers the master's requests.
type handler struct{ g *gen }

func (h *handler) InterrogationHandler(c asdu.Connect, pack *asdu.ASDU, _ asdu.QualifierOfInterrogation) error {
	g := h.g
	_ = pack.SendReplyMirror(c, asdu.ActivationCon)
	start := time.Now()
	ioas := make([]int, g.points())
	for i := range ioas {
		ioas[i] = i + 1
	}
	if err := g.sendPoints(c, asdu.InterrogatedByStation, ioas); err != nil {
		log.Printf("interrogation: %v", err)
	}
	err := pack.SendReplyMirror(c, asdu.ActivationTerm)
	g.giCount.Add(1)
	g.giDone.Store(true)
	log.Printf("interrogation: %d points sent in %v", len(ioas), time.Since(start).Round(time.Millisecond))
	return err
}

func (h *handler) CounterInterrogationHandler(c asdu.Connect, p *asdu.ASDU, _ asdu.QualifierCountCall) error {
	return p.SendReplyMirror(c, asdu.ActivationCon)
}
func (h *handler) ReadHandler(asdu.Connect, *asdu.ASDU, asdu.InfoObjAddr) error { return nil }
func (h *handler) ClockSyncHandler(c asdu.Connect, p *asdu.ASDU, _ time.Time) error {
	return p.SendReplyMirror(c, asdu.ActivationCon)
}
func (h *handler) ResetProcessHandler(asdu.Connect, *asdu.ASDU, asdu.QualifierOfResetProcessCmd) error {
	return nil
}
func (h *handler) DelayAcquisitionHandler(asdu.Connect, *asdu.ASDU, uint16) error { return nil }
func (h *handler) ASDUHandler(asdu.Connect, *asdu.ASDU) error                     { return nil }
func (h *handler) ASDUHandlerAll(asdu.Connect, *asdu.ASDU, int) error             { return nil }

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	listen := flag.String("listen", "127.0.0.1:2406", "IEC 104 listen address")
	control := flag.String("control", "127.0.0.1:2407", "HTTP control address")
	ca := flag.Int("ca", 1, "common address")
	analog := flag.Int("analog", 8000, "measured float points (IOA 1..analog)")
	digital := flag.Int("digital", 2000, "single points (IOA analog+1..)")
	rate := flag.Int("rate", 0, "initial spontaneous values per second")
	analogOnly := flag.Bool("rate-analog-only", false, "random changes only of the analog points; the digital ones change by script")
	flag.Parse()

	g := &gen{ca: asdu.CommonAddr(*ca), analog: *analog, digital: *digital}
	g.random = g.points()
	if *analogOnly && g.analog > 0 {
		g.random = g.analog
	}
	g.values = make([]float64, g.points())
	g.chgSeq = make([]int64, g.points())
	for i := 0; i < g.analog; i++ {
		g.values[i] = float64(float32(rand.Float64() * 1000))
	}
	g.rate.Store(int64(*rate))

	srv := cs104.NewServer(&handler{g: g})
	srv.SetInfoObjTimeZone(time.Local)
	srv.SetOnConnectionHandler(func(c asdu.Connect) {
		g.mu.Lock()
		g.conn = c
		g.mu.Unlock()
		log.Printf("master connected")
	})
	srv.SetConnectionLostHandler(func(c asdu.Connect) {
		g.mu.Lock()
		if g.conn == c {
			g.conn = nil
		}
		g.mu.Unlock()
		log.Printf("master disconnected")
	})
	go g.spontaneous()

	mux := http.NewServeMux()
	mux.HandleFunc("/rate", func(w http.ResponseWriter, r *http.Request) {
		v, err := strconv.Atoi(r.URL.Query().Get("v"))
		if err != nil || v < 0 {
			http.Error(w, "v must be a non-negative integer", http.StatusBadRequest)
			return
		}
		g.rate.Store(int64(v))
		log.Printf("rate %d/s", v)
		writeJSON(w, map[string]int{"rate": v})
	})
	mux.HandleFunc("/stats", func(w http.ResponseWriter, _ *http.Request) {
		g.mu.Lock()
		connected := g.conn != nil
		seq := g.seq
		g.mu.Unlock()
		writeJSON(w, map[string]any{
			"connected": connected, "giDone": g.giDone.Load(), "giCount": g.giCount.Load(),
			"rate": g.rate.Load(), "sent": g.sent.Load(), "seq": seq,
			"analog": g.analog, "digital": g.digital,
			"playing": g.playing.Load(), "played": g.played.Load(),
		})
	})
	mux.HandleFunc("/play", g.handlePlay)
	mux.HandleFunc("/initial", g.handleInitial)
	mux.HandleFunc("/values", func(w http.ResponseWriter, r *http.Request) {
		since := int64(-1)
		if q := r.URL.Query().Get("since"); q != "" {
			v, err := strconv.ParseInt(q, 10, 64)
			if err != nil {
				http.Error(w, "since must be an integer", http.StatusBadRequest)
				return
			}
			since = v
		}
		g.mu.Lock()
		out := make(map[string]float64, len(g.values))
		for i, v := range g.values {
			if g.chgSeq[i] > since {
				out[strconv.Itoa(i+1)] = v
			}
		}
		g.mu.Unlock()
		writeJSON(w, out)
	})
	go func() { log.Fatal(http.ListenAndServe(*control, mux)) }()

	log.Printf("IEC 104 load generator on %s, CA %d, %d analog + %d digital points, control on %s",
		*listen, *ca, g.analog, g.digital, *control)
	log.Fatal(srv.ListenAndServer(*listen))
}
