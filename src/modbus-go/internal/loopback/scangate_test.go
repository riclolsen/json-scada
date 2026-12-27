/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package loopback

import (
	"context"
	"testing"
	"time"

	"modbus-go/internal/clientapp"
	"modbus-go/internal/serverapp"

	"github.com/riclolsen/json-scada/src/go-common/jsscan"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// countSink counts the writes per tag.
type countSink struct {
	rtSink
	n map[string]int
}

func (s *countSink) Apply(ctx context.Context, ops []clientapp.RtOp) error {
	s.mu.Lock()
	for _, op := range ops {
		s.n[op.ID.(string)]++
	}
	s.mu.Unlock()
	return s.rtSink.Apply(ctx, ops)
}

func (s *countSink) count(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.n[id]
}

func suppression(id, mode string, seconds float64, until time.Time) bson.M {
	return bson.M{"_id": id, "protocolSourceConnectionNumber": 60.0, "scanMode": mode, "intervalSeconds": seconds, "until": until}
}

func TestScanGate(t *testing.T) {
	srv := serverapp.NewServer(serverapp.Normalize(bson.M{"protocolConnectionNumber": srvConn, "name": "SRV",
		"connectionMode": serverapp.ModeTCP, "ipAddressLocalBind": "127.0.0.1:0"}), cmdSink{ch: make(chan bson.D, 4)}, nil)
	var tags []serverapp.TagDoc
	for i, addr := range []string{"hr:0", "hr:2"} {
		tag, _ := serverapp.ExtractTagDoc(bson.M{"_id": float64(i + 1), "tag": addr, "type": "analog", "value": 1.0,
			"protocolDestinations": dest(addr, "float32")}, srvConn)
		tags = append(tags, tag)
	}
	srv.PM.Rebuild(tags)
	srv.Start()
	defer srv.Stop()
	waitFor(t, "server listening", 5*time.Second, func() bool { return srv.Addr() != "" })

	sink := &countSink{n: map[string]int{}}
	cli := clientapp.NewConnection(clientapp.Normalize(bson.M{"protocolConnectionNumber": 60.0, "name": "CLI",
		"connectionMode": clientapp.ModeTCP, "pollingInterval": 20.0, "ipAddresses": bson.A{srv.Addr()}}), sink)
	docs := []bson.M{
		{"_id": "a", "tag": "A", "protocolSourceObjectAddress": "hr:0", "protocolSourceASDU": "float32", "protocolSourceCommonAddress": 1.0},
		{"_id": "b", "tag": "B", "protocolSourceObjectAddress": "hr:2", "protocolSourceASDU": "float32", "protocolSourceCommonAddress": 1.0},
	}
	cli.SetBindings(docs)
	value := func(id string, want float64) func() bool {
		return func() bool { v, ok := sink.get(id); return ok && v["valueAtSource"] == want }
	}
	now := time.Now()
	cli.Scan().Apply(now, []bson.M{suppression("a", jsscan.ModeThrottled, 1, now.Add(time.Hour))})
	cli.Start()
	defer cli.Stop()
	waitFor(t, "the first values", 5*time.Second, func() bool { return value("a", 1)() && value("b", 1)() })

	// the chattering point is written at most once per interval, its last value
	// arrives, and the point in the same block is not written with it
	a, b := sink.count("a"), sink.count("b")
	start := time.Now()
	last := 0.0
	for time.Since(start) < 2500*time.Millisecond {
		last++
		srv.PM.Update(1.0, last, "", false)
		time.Sleep(25 * time.Millisecond)
	}
	waitFor(t, "the final value", 5*time.Second, value("a", last))
	if n := sink.count("a") - a; n < 2 || n > 4 {
		t.Errorf("%d writes of the suppressed point in 2.5 s, want about 3", n)
	}
	if n := sink.count("b") - b; n != 0 {
		t.Errorf("%d writes of the point beside it, which did not change", n)
	}
	st := bson.M{}
	cli.Scan().AddStats(st, &jsscan.Loader{})
	if list, _ := st[jsscan.StatsPointsField].(bson.A); len(list) != 1 || list[0].(bson.M)["changes"].(float64) < 40 {
		t.Errorf("stats %v", st)
	}
	srv.PM.Update(2.0, 5, "", false)
	waitFor(t, "the change of the other point", 5*time.Second, value("b", 5))

	// scan off: not read, also after a reload of the tags
	cli.Scan().Apply(time.Now(), []bson.M{suppression("a", jsscan.ModeOff, 0, now.Add(time.Hour))})
	time.Sleep(200 * time.Millisecond)
	a = sink.count("a")
	cli.SetBindings(docs)
	srv.PM.Update(1.0, -3, "", false)
	srv.PM.Update(2.0, 6, "", false)
	waitFor(t, "the other point", 5*time.Second, value("b", 6))
	time.Sleep(200 * time.Millisecond)
	if n := sink.count("a") - a; n != 0 {
		t.Errorf("%d writes with the scan off", n)
	}
	if _, ok := cli.BindingByKey("a"); !ok {
		t.Error("the tag is unknown while its scan is off")
	}
	// the entry ends by itself
	cli.Scan().Apply(time.Now(), []bson.M{suppression("a", jsscan.ModeOff, 0, time.Now().Add(200*time.Millisecond))})
	waitFor(t, "the value after the return", 5*time.Second, value("a", -3))
}
