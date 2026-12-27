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

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/riclolsen/go-iecp5/asdu"

	"iec60870-5/internal/conv"
)

// maxScript is the largest script accepted, in bytes.
const maxScript = 256 << 20

// event is a line of a script: a change with its own time.
type event struct {
	Ms      int64   `json:"ms"` // when to send it, from the start of the script
	IOA     int     `json:"ioa"`
	Value   float64 `json:"v"`
	Src     *int64  `json:"src"`     // event time in ms from the start; digital only
	Invalid bool    `json:"invalid"` // quality bit IV
}

// readScript reads JSON lines ordered by ms.
func readScript(r io.Reader, points int) ([]event, error) {
	var out []event
	d := json.NewDecoder(r)
	for {
		var e event
		err := d.Decode(&e)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("event %d: %w", len(out)+1, err)
		}
		if e.IOA < 1 || e.IOA > points {
			return nil, fmt.Errorf("event %d: ioa %d is not in 1..%d", len(out)+1, e.IOA, points)
		}
		if len(out) > 0 && e.Ms < out[len(out)-1].Ms {
			return nil, fmt.Errorf("event %d: ms goes back", len(out)+1)
		}
		out = append(out, e)
	}
}

// scriptObj builds the information object of a script event.
func (g *gen) scriptObj(e event, start time.Time) *conv.InfoObject {
	q := conv.Quality{Invalid: e.Invalid}
	if !g.isDigital(e.IOA) {
		return conv.BuildInfoObj(13, e.IOA, e.Value, false, 0, q, nil, 1, 0, false)
	}
	if e.Src == nil {
		return conv.BuildInfoObj(1, e.IOA, e.Value, false, 0, q, nil, 1, 0, false)
	}
	at := start.Add(time.Duration(*e.Src) * time.Millisecond).UTC()
	return conv.BuildInfoObj(30, e.IOA, e.Value, false, 0, q, &at, 1, 0, false)
}

// play sends the events in order, each at its time.
func (g *gen) play(events []event, start time.Time) {
	defer g.playing.Store(false)
	for i := 0; i < len(events); {
		if d := time.Until(start.Add(time.Duration(events[i].Ms) * time.Millisecond)); d > 0 {
			time.Sleep(d)
		}
		// what is due now and has the same type goes in one ASDU
		due := time.Since(start).Milliseconds()
		first := g.scriptObj(events[i], start)
		objs := []*conv.InfoObject{first}
		n := i + 1
		for ; n < len(events) && len(objs) < asduObjects && events[n].Ms <= due; n++ {
			o := g.scriptObj(events[n], start)
			if o.TypeID != first.TypeID {
				break
			}
			objs = append(objs, o)
		}
		g.mu.Lock()
		c := g.conn
		for _, e := range events[i:n] {
			g.seq++
			g.chgSeq[e.IOA-1], g.values[e.IOA-1] = g.seq, e.Value
		}
		g.mu.Unlock()
		if c == nil {
			log.Printf("script: no master connected, %d events lost", n-i)
		} else if err := g.send(c, asdu.Spontaneous, first.TypeID, objs); err != nil {
			log.Printf("script: %v", err)
		} else {
			g.sent.Add(int64(n - i))
			g.played.Add(int64(n - i))
		}
		i = n
	}
	log.Printf("script: end")
}

// handlePlay starts a script: POST with one JSON object per line. The answer
// holds the time that corresponds to ms 0.
func (g *gen) handlePlay(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST a script", http.StatusMethodNotAllowed)
		return
	}
	events, err := readScript(http.MaxBytesReader(w, r.Body, maxScript), g.points())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !g.playing.CompareAndSwap(false, true) {
		http.Error(w, "a script is running", http.StatusConflict)
		return
	}
	g.played.Store(0)
	start := time.Now().Truncate(time.Millisecond)
	log.Printf("script: %d events", len(events))
	go g.play(events, start)
	writeJSON(w, map[string]any{"events": len(events), "start": start.UTC().Format("2006-01-02T15:04:05.000Z")})
}

// handleInitial sets values without sending them, for the interrogation: POST
// a JSON object of value by IOA.
func (g *gen) handleInitial(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST the values", http.StatusMethodNotAllowed)
		return
	}
	var values map[string]float64
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxScript)).Decode(&values); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ioas := make([]int, 0, len(values))
	for k := range values {
		ioa, err := strconv.Atoi(k)
		if err != nil || ioa < 1 || ioa > g.points() {
			http.Error(w, "unknown ioa "+strconv.Quote(k), http.StatusBadRequest)
			return
		}
		ioas = append(ioas, ioa)
	}
	slices.Sort(ioas)
	g.mu.Lock()
	for _, ioa := range ioas {
		g.values[ioa-1] = values[strconv.Itoa(ioa)]
	}
	g.mu.Unlock()
	writeJSON(w, map[string]int{"values": len(ioas)})
}
