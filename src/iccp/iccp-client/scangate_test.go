/*
 * ICCP/TASE.2 Client Driver for JSON-SCADA
 * {json:scada} - Copyright (c) 2020-present - Ricardo L. Olsen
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
	"testing"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func suppression(address, mode string, seconds float64, until time.Time) bson.M {
	return bson.M{"_id": 1.0, "protocolSourceConnectionNumber": 7.0, "protocolSourceObjectAddress": address,
		"scanMode": mode, "intervalSeconds": seconds, "until": until}
}

func drain(ch chan dataUpdate) (out []dataUpdate) {
	for len(ch) > 0 {
		out = append(out, <-ch)
	}
	return out
}

func TestThrottledPoint(t *testing.T) {
	ch := make(chan dataUpdate, 100)
	rt := newConnRuntime(protocolConnection{ProtocolConnectionNumber: 7}, ch)
	isActive.Store(true)
	defer isActive.Store(false)
	now := time.Now()
	rt.applySuppressions(now, []bson.M{suppression("A/X", jsscan.ModeThrottled, 60, now.Add(time.Hour))})
	for i := range 10 {
		if !rt.publish(dataUpdate{protocolSourceObjectAddress: "A/X", value: float64(i)}) {
			t.Fatal("a held value counts as lost")
		}
	}
	rt.publish(dataUpdate{protocolSourceObjectAddress: "A/Y", value: 1})
	if got := drain(ch); len(got) != 2 || got[0].value != 0 || got[1].protocolSourceObjectAddress != "A/Y" {
		t.Fatalf("queued %+v, want the first value and the other point", got)
	}
	rt.flushHeld(now.Add(61 * time.Second))
	if got := drain(ch); len(got) != 1 || got[0].value != 9 || got[0].timeTag.IsZero() || got[0].protocolSourceConnectionNumber != 7 {
		t.Fatalf("queued %+v, want the final value", got)
	}
	if list, _ := rt.scanStats()[jsscan.StatsPointsField].(bson.A); len(list) != 1 || list[0].(bson.M)["changes"] != 9.0 {
		t.Fatalf("stats %v", rt.scanStats())
	}
	// a value held from before a link loss must not make the point valid
	rt.publish(dataUpdate{protocolSourceObjectAddress: "A/X", value: 10})
	rt.invalidate(nil)
	rt.flushHeld(now.Add(time.Hour))
	got := drain(ch)
	if len(got) != 2 || !got[0].invalid || !got[1].invalid {
		t.Fatalf("queued %+v, want the two invalidations", got)
	}
}

func TestScanOff(t *testing.T) {
	ch := make(chan dataUpdate, 100)
	rt := newConnRuntime(protocolConnection{ProtocolConnectionNumber: 7}, ch)
	isActive.Store(true)
	defer isActive.Store(false)
	mappings := buildTagMappings([]rtData{{ProtocolSourceObjectAddress: "A/X"}, {ProtocolSourceObjectAddress: "A/Y"}})
	rt.publish(dataUpdate{protocolSourceObjectAddress: "A/X", value: 1})
	drain(ch)
	now := time.Now()
	off := []bson.M{suppression("A/X", jsscan.ModeOff, 0, now.Add(time.Hour))}
	rt.applySuppressions(now, off)
	rt.publish(dataUpdate{protocolSourceObjectAddress: "A/X", value: 2})
	// the loader marked the point: a lost link must not write over it
	if n := rt.invalidate(nil); n != 0 || len(ch) != 0 {
		t.Fatalf("%d invalidated, %d queued with the scan off", n, len(ch))
	}
	rt.publish(dataUpdate{protocolSourceObjectAddress: "A/X", value: 3})
	rt.applySuppressions(time.Now(), nil)
	rt.flushHeld(time.Now())
	if got := drain(ch); len(got) != 1 || got[0].value != 3 {
		t.Fatalf("queued %+v, want the last value", got)
	}
	if asked := rt.takeAsked(mappings); len(asked) != 0 {
		t.Fatalf("polled again without need: %+v", asked)
	}

	// nothing received while it was off: the point is polled
	rt.applySuppressions(time.Now(), off)
	rt.applySuppressions(time.Now(), nil)
	rt.flushHeld(time.Now())
	if asked := rt.takeAsked(mappings); len(asked) != 1 || refKey(asked[0].ref) != "A/X" {
		t.Fatalf("asked %+v", asked)
	}
	if len(rt.takeAsked(mappings)) != 0 {
		t.Fatal("asked twice")
	}
}
