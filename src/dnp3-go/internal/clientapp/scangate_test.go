/*
 * DNP3 Client Protocol driver for {json:scada}, in Go.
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

package clientapp

import (
	"context"
	"testing"
	"time"

	"dnp3-go/internal/dnp3util"

	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	dnp3 "github.com/dscsystems/go-dnp3"
	"github.com/dscsystems/go-dnp3/master"
	"github.com/dscsystems/go-dnp3/outstation"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func gateEngine(conns ...*Connection) *Engine {
	e := &Engine{byNum: map[int]*Connection{}, queue: NewValueQueue(), conns: conns}
	for _, c := range conns {
		e.byNum[c.ProtocolConnectionNumber] = c
	}
	e.scanGate.Returned = e.scanReturned
	return e
}

func suppression(id float64, group, address int, mode string, seconds float64, until time.Time) bson.M {
	return bson.M{"_id": id, "protocolSourceConnectionNumber": 7.0, "protocolSourceCommonAddress": float64(group),
		"protocolSourceObjectAddress": float64(address), "scanMode": mode, "intervalSeconds": seconds, "until": until}
}

func TestThrottledPoint(t *testing.T) {
	e := gateEngine(&Connection{Name: "TEST", ProtocolConnectionNumber: 7})
	now := time.Now()
	e.applySuppressions(now, []bson.M{suppression(1, dnp3util.GroupAnalogInput, 3, jsscan.ModeThrottled, 60, now.Add(time.Hour))})
	for i := range 10 {
		e.receive(Dnp3Value{ConnNumber: 7, BaseGroup: dnp3util.GroupAnalogInput, Address: 3, Value: float64(i), IsEvent: true})
	}
	e.receive(Dnp3Value{ConnNumber: 7, BaseGroup: dnp3util.GroupBinaryInput, Address: 3, Value: 1})
	if got := drainAll(e.queue); len(got) != 2 || got[0].Value != 0 || got[1].BaseGroup != dnp3util.GroupBinaryInput {
		t.Fatalf("queued %+v, want the first value and the other point", got)
	}
	e.scanGate.Flush(now.Add(61*time.Second), e.sendHeld)
	if got := drainAll(e.queue); len(got) != 1 || got[0].Value != 9 || got[0].ServerTimestamp == 0 {
		t.Fatalf("queued %+v, want the final value", got)
	}
	st := bson.M{}
	e.addScanStats(st, 7)
	if list, _ := st[jsscan.StatsPointsField].(bson.A); len(list) != 1 || list[0].(bson.M)["changes"] != 9.0 {
		t.Fatalf("stats %v", st)
	}
	// a value held from before a link loss must not make the point valid
	e.receive(Dnp3Value{ConnNumber: 7, BaseGroup: dnp3util.GroupAnalogInput, Address: 3, Value: 10})
	e.dropHeld(7)
	e.scanGate.Flush(now.Add(time.Hour), e.sendHeld)
	if got := drainAll(e.queue); len(got) != 0 {
		t.Fatalf("queued %+v after the link loss", got)
	}
}

// A point whose scan is on again and that sent nothing meanwhile is read from
// the outstation.
func TestScanOff(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out, mch, och := seededOutstation(t)
	go func() { _ = out.Run(ctx, och) }()

	conn := &Connection{Name: "TEST", ProtocolConnectionNumber: 7}
	e := gateEngine(conn)
	now := time.Now()
	off := []bson.M{suppression(1, dnp3util.GroupAnalogInput, 0, jsscan.ModeOff, 0, now.Add(time.Hour))}
	e.applySuppressions(now, off)
	m := master.New(master.Config{LocalAddr: 1, RemoteAddr: 10, ResponseTimeout: 3 * time.Second},
		newSOEHandler(conn, e.receive))
	conn.setSession(m, cancel)
	go func() { _ = m.Run(ctx, mch) }()
	waitFor(t, "the master to connect", m.Connected)

	got := map[valueKey][]float64{}
	collect := func() {
		for _, v := range drainAll(e.queue) {
			got[keyOf(v)] = append(got[keyOf(v)], v.Value)
		}
	}
	point := valueKey{conn: 7, baseGroup: dnp3util.GroupAnalogInput}
	other := valueKey{conn: 7, baseGroup: dnp3util.GroupAnalogInput, address: 1}
	if err := m.IntegrityPoll(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the other point", func() bool { collect(); return len(got[other]) == 1 })
	if len(got[point]) != 0 {
		t.Fatalf("queued %v with the scan off", got[point])
	}

	// the value held meanwhile goes out when the scan is on again
	out.Update(func(db *outstation.Database) {
		db.UpdateAnalog(0, dnp3.Analog{Value: 5, Flags: dnp3.Online})
	})
	if err := m.ScanClasses(ctx, dnp3.Class123); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	e.applySuppressions(time.Now(), nil)
	e.scanGate.Flush(time.Now(), e.sendHeld)
	collect()
	if v := got[point]; len(v) != 1 || v[0] != 5 {
		t.Fatalf("queued %v, want the last value", v)
	}

	// nothing received while it was off: the driver asks for it
	clear(got)
	e.applySuppressions(time.Now(), off)
	e.applySuppressions(time.Now(), nil)
	e.scanGate.Flush(time.Now(), e.sendHeld)
	waitFor(t, "the integrity scan", func() bool { collect(); return len(got[point]) == 1 && got[point][0] == 5 })
}
