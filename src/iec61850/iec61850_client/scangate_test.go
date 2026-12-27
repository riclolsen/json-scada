/*
 * IEC 61850 MMS Client driver for {json:scada}, in Go.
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

package main

import (
	"context"
	"testing"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const testPoint, otherPoint = "simpleIOGenericIO/GGIO1.AnIn1", "simpleIOGenericIO/GGIO1.AnIn2"

func suppression(conn int, address, mode string, seconds float64, until time.Time) bson.M {
	return bson.M{"_id": 1.0, "protocolSourceConnectionNumber": float64(conn), "protocolSourceObjectAddress": address,
		"scanMode": mode, "intervalSeconds": seconds, "until": until}
}

// resetScan prepares the gate, and leaves it empty for the other tests.
func resetScan(t *testing.T, conn *Iec61850Connection) {
	initScan([]*Iec61850Connection{conn})
	drainQueue()
	t.Cleanup(func() {
		applySuppressions(time.Now(), nil)
		dropHeld(conn.ProtocolConnectionNumber)
		scanGate.Flush(time.Now(), sendHeld)
		scanGate.Returned = nil
		drainQueue()
	})
}

func TestThrottledPoint(t *testing.T) {
	conn := newTestConnection("127.0.0.1:1")
	resetScan(t, conn)
	n, now := conn.ProtocolConnectionNumber, time.Now()
	applySuppressions(now, []bson.M{suppression(n, testPoint, jsscan.ModeThrottled, 60, now.Add(time.Hour))})
	for i := range 10 {
		enqueueValue(IECValue{ConnNumber: n, Address: testPoint, Value: float64(i)})
	}
	enqueueValue(IECValue{ConnNumber: n, Address: otherPoint, Value: 1})
	if got := drainQueue(); len(got) != 2 || got[0].Value != 0 || got[1].Address != otherPoint {
		t.Fatalf("queued %+v, want the first value and the other point", got)
	}
	scanGate.Flush(now.Add(61*time.Second), sendHeld)
	if got := drainQueue(); len(got) != 1 || got[0].Value != 9 || got[0].ServerTimestamp.IsZero() {
		t.Fatalf("queued %+v, want the final value", got)
	}
	st := addScanStats(nil, n)
	if list, _ := st[jsscan.StatsPointsField].(bson.A); len(list) != 1 || list[0].(bson.M)["changes"] != 9.0 {
		t.Fatalf("stats %v", st)
	}
}

// A point with its scan off is not polled, and is read as soon as it is on
// again, a reported one too.
func TestScanOff(t *testing.T) {
	addr, _ := startTestIED(t)
	conn := newTestConnection(addr)
	conn.AutoCreateTags = true
	conn.UseBrcb, conn.UseUrcb = false, false
	redundancy.ForceActive(true)
	defer redundancy.ForceActive(false)
	resetScan(t, conn)
	connectTest(t, conn)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := discoverServer(ctx, conn); err != nil {
		t.Fatal(err)
	}
	count := func(address string) (n int) {
		for _, v := range drainQueue() {
			if v.Address == address {
				n++
			}
		}
		return n
	}
	sweep := func() {
		t.Helper()
		if err := pollSweep(ctx, conn); err != nil {
			t.Fatal(err)
		}
	}
	sweep()
	if count(testPoint) == 0 {
		t.Fatal("the point is not polled")
	}
	now := time.Now()
	applySuppressions(now, []bson.M{suppression(conn.ProtocolConnectionNumber, testPoint, jsscan.ModeOff, 0, now.Add(time.Hour))})
	sweep()
	if n := count(testPoint); n != 0 {
		t.Fatalf("%d values with the scan off", n)
	}

	for _, reported := range []bool{false, true} {
		for _, e := range conn.Entries {
			if e.Path == testPoint && reported {
				conn.SetEntryReport(e, "rcb", "ds")
			}
		}
		applySuppressions(now, []bson.M{suppression(conn.ProtocolConnectionNumber, testPoint, jsscan.ModeOff, 0, now.Add(time.Hour))})
		applySuppressions(time.Now(), nil)
		scanGate.Flush(time.Now(), sendHeld)
		if err := readAsked(ctx, conn); err != nil {
			t.Fatal(err)
		}
		if n := count(testPoint); n != 1 {
			t.Fatalf("%d values after the scan was set on again, want 1 (reported: %v)", n, reported)
		}
	}
}
