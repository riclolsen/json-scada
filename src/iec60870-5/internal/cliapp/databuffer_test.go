/*
 * IEC 60870-5-101/104 protocol drivers for {json:scada} - acquisition buffer tests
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

package cliapp

import (
	"testing"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"iec60870-5/internal/conv"
)

func values(n int) []conv.IecValue {
	vals := make([]conv.IecValue, n)
	for i := range vals {
		vals[i] = conv.IecValue{Address: i + 1, Value: float64(i)}
	}
	return vals
}

// TestEnqueueBurstLargerThanBuffer checks that a burst three times the
// buffer size is delivered whole while a reader drains the buffer.
func TestEnqueueBurstLargerThanBuffer(t *testing.T) {
	jslog.SetLevel(0)
	e := New(jsconfig.Config{}, "IEC60870-5-104", 1, func() bool { return true })
	const n = 3 * DataBufferLimit
	got := make(chan int)
	go func() {
		c := 0
		for range e.dataQ {
			c++
			if c%1000 == 0 {
				time.Sleep(time.Millisecond) // a writer slower than the burst
			}
			if c == n {
				break
			}
		}
		got <- c
	}()
	e.EnqueueValues(values(n))
	select {
	case c := <-got:
		if c != n {
			t.Fatalf("delivered %d values, want %d", c, n)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("burst not delivered")
	}
	if d := e.dataDiscarded.Load(); d != 0 || e.dataStalled.Load() {
		t.Fatalf("discarded %d, stalled %v; want none", d, e.dataStalled.Load())
	}
}

// TestEnqueueStallDiscards checks that a buffer nobody drains discards after
// DataBufferWait, at once from then on, and recovers when room appears.
func TestEnqueueStallDiscards(t *testing.T) {
	jslog.SetLevel(0)
	saved := DataBufferWait
	DataBufferWait = 100 * time.Millisecond
	defer func() { DataBufferWait = saved }()

	e := New(jsconfig.Config{}, "IEC60870-5-104", 1, func() bool { return true })
	e.EnqueueValues(values(DataBufferLimit)) // fills the buffer

	t0 := time.Now()
	e.EnqueueValues(values(5))
	if el := time.Since(t0); el < DataBufferWait || el > 5*DataBufferWait {
		t.Fatalf("stalled enqueue took %v, want about one DataBufferWait (%v)", el, DataBufferWait)
	}
	if !e.dataStalled.Load() || e.dataDiscarded.Load() != 5 {
		t.Fatalf("stalled %v, discarded %d; want true, 5", e.dataStalled.Load(), e.dataDiscarded.Load())
	}

	<-e.dataQ // the writer frees room
	e.EnqueueValues(values(1))
	if e.dataStalled.Load() || e.dataDiscarded.Load() != 0 {
		t.Fatalf("after room: stalled %v, discarded %d; want false, 0", e.dataStalled.Load(), e.dataDiscarded.Load())
	}
	if len(e.dataQ) != DataBufferLimit {
		t.Fatalf("buffer holds %d, want %d", len(e.dataQ), DataBufferLimit)
	}
}
