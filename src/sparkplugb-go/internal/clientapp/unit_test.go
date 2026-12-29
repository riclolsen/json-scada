/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

import (
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/otfabric/go-sparkplugb/payload"
	pb "github.com/otfabric/go-sparkplugb/proto"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestRoles(t *testing.T) {
	for _, tc := range []struct {
		doc  bson.M
		role Role
		bad  string
	}{
		{bson.M{}, RoleApplication, ""},
		{bson.M{"scadaHostId": "H"}, RolePrimaryHost, ""},
		{bson.M{"groupId": "G", "edgeNodeId": "N"}, RoleEdgeNode, ""},
		{bson.M{"groupId": "G", "edgeNodeId": "N", "scadaHostId": "H"}, "", "two roles"},
		{bson.M{"groupId": "G", "edgeNodeId": "N", "scadaHostId": "H", "sparkplugRole": "primary_host"}, RolePrimaryHost, ""},
		{bson.M{"sparkplugRole": "EDGE_NODE", "groupId": "G"}, RoleEdgeNode, "edgeNodeId"},
		{bson.M{"sparkplugRole": "PRIMARY_HOST"}, RolePrimaryHost, "scadaHostId"},
		{bson.M{"sparkplugRole": "HOST"}, "", "sparkplugRole"},
		{bson.M{"groupId": "G/x", "edgeNodeId": "N"}, RoleEdgeNode, "groupId"},
		{bson.M{"topics": bson.A{"a/b"}}, RoleApplication, "topics"},
	} {
		tc.doc["endpointURLs"] = bson.A{"mqtt://b"}
		c := Normalize(tc.doc)
		err := c.Validate()
		if c.Role != tc.role || (err == nil) != (tc.bad == "") || err != nil && !strings.Contains(err.Error(), tc.bad) {
			t.Errorf("%v: %q %v", tc.doc, c.Role, err)
		}
	}
}

func TestParseEndpoint(t *testing.T) {
	for in, want := range map[string]string{
		"mqtt://h": "tcp://h:1883", "h:1900": "tcp://h:1900", "mqtts://h": "ssl://h:8883", "ssl://h:1": "ssl://h:1",
		"ws://h/mqtt": "ws://h:80/mqtt", "wss://h": "wss://h:443", "tcp://[::1]:5": "tcp://[::1]:5",
	} {
		if e, _, err := ParseEndpoint(in, false); err != nil || e.URL != want {
			t.Errorf("%s: %s %v", in, e.URL, err)
		}
	}
	e, u, err := ParseEndpoint("mqtt://me:secret@h", true)
	if err != nil || e.URL != "ssl://h:8883" || u.Username() != "me" {
		t.Errorf("%v %v %v", e, u, err)
	}
	for _, in := range []string{"http://h", "mqtt://", "mqtt://me:secret@h:x"} {
		if _, _, err := ParseEndpoint(in, false); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v", in, err)
		}
	}
}

func TestCommandAddress(t *testing.T) {
	for in, want := range map[string]CommandAddress{
		"spBv1.0/G/N/D/A|B":                {"G", "N", "D", "A|B"},
		"spBv1.0/G/N/A":                    {"G", "N", "", "A"},
		"spBv1.0/G/N/Node Control/Rebirth": {"G", "N", "", "Node Control/Rebirth"},
	} {
		if a, err := ParseCommandAddress(in); err != nil || a != want {
			t.Errorf("%s: %+v %v", in, a, err)
		}
	}
	for _, in := range []string{"", "a/b", "spBv1.0/G/N", "spBv1.0//N/D/M"} {
		if a, err := ParseCommandAddress(in); err == nil {
			t.Errorf("%q: %+v", in, a)
		}
	}
}

func TestCommandValue(t *testing.T) {
	for _, tc := range []struct {
		dt   pb.DataType
		in   float64
		want any
	}{
		{payload.Boolean, 1, true}, {payload.Boolean, 2, nil}, {payload.Int8, -128, int8(-128)}, {payload.Int8, 128, nil},
		{payload.UInt16, -1, nil}, {payload.Int32, 1.5, nil}, {payload.UInt64, 1e19, uint64(1e19)}, {payload.Int64, 1e19, nil},
		{payload.Float, 1e39, nil}, {payload.Double, 1.5, 1.5}, {payload.DataSet, 1, nil},
	} {
		v, err := commandValue(tc.dt, tc.in, true, nil)
		if tc.want == nil && err == nil || tc.want != nil && (err != nil || v != tc.want) {
			t.Errorf("%s %v: %v %v", tc.dt, tc.in, v, err)
		}
	}
	if _, err := commandValue(payload.Double, 0, false, "1"); err == nil {
		t.Error("a command without a value")
	}
	if v, err := commandValue(payload.String, 0, false, ""); err != nil || v != "" {
		t.Errorf("empty string: %v %v", v, err)
	}
}

func TestReceivedCommandValue(t *testing.T) {
	m := func(dt pb.DataType, v any) *pb.Payload_Metric {
		x, err := payload.NewMetric("c", dt, v)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	for _, tc := range []struct {
		m      *pb.Payload_Metric
		dt     pb.DataType
		k1, k2 float64
		num    float64
		str    string
		ok     bool
	}{
		{m(payload.Boolean, true), payload.Boolean, 1, 0, 1, "true", true},
		{m(payload.Boolean, true), payload.Boolean, -1, 0, 0, "false", true},
		{m(payload.Int32, int32(3)), payload.Boolean, 1, 0, 0, "", false},
		{m(payload.Int32, int32(-3)), payload.Double, 0.5, 1, -0.5, "-0.5", true},
		{m(payload.Double, math.MaxFloat64), payload.Double, 10, 0, 0, "", false},
		{m(payload.Double, math.NaN()), payload.Double, 1, 0, 0, "", false},
		{m(payload.String, "12"), payload.Double, 1, 0, 0, "", false},
		{m(payload.String, "x"), payload.String, 1, 0, 0, "x", true},
	} {
		n, s, err := received(tc.m, tc.dt, tc.k1, tc.k2)
		if (err == nil) != tc.ok || tc.ok && (n != tc.num || s != tc.str) {
			t.Errorf("%v for %s: %v %q %v", tc.m, tc.dt, n, s, err)
		}
	}
}

func TestPointQualityAndSelection(t *testing.T) {
	cfg := Config{ConnNumber: 9, PublishGroup1: []string{"A"}}
	base := func(more bson.M) bson.M {
		d := bson.M{"_id": 1.0, "tag": "T", "type": "analog", "group1": "A", "value": 1.0}
		for k, v := range more {
			d[k] = v
		}
		return d
	}
	for _, tc := range []struct {
		more    bson.M
		quality int32
		ok      bool
	}{
		{nil, qualityGood, true},
		{bson.M{"invalid": true}, qualityBad, true},
		{bson.M{"invalid": true, "sourceDataUpdate": bson.M{"notTopicalAtSource": true}}, qualityStale, true},
		{bson.M{"invalid": true, "substituted": true, "sourceDataUpdate": bson.M{"notTopicalAtSource": true}}, qualityBad, true},
		{bson.M{"group1": "B"}, 0, false},
		{bson.M{"origin": "command"}, 0, false},
		{bson.M{"type": "json"}, 0, false},
		{bson.M{"_id": -1.0}, 0, false},
		{bson.M{"protocolSourceConnectionNumber": 9.0}, 0, false},
	} {
		p, ok := newPoint(cfg, base(tc.more))
		if ok != tc.ok || ok && p.quality != tc.quality {
			t.Errorf("%v: %v %v", tc.more, ok, p.quality)
		}
	}
	p, _ := newPoint(cfg, base(bson.M{"_id": 1.5}))
	if m, err := p.metric(false); err != nil || m.GetName() != "T" || m.Alias != nil {
		t.Errorf("a point without an alias goes by name: %v %v", m, err)
	}
	p, _ = newPoint(cfg, base(bson.M{"value": math.NaN()}))
	if m, err := p.metric(true); err != nil || !m.GetIsNull() {
		t.Errorf("NaN: %v %v", m, err)
	}
}

func TestDecodeQuality(t *testing.T) {
	m, _ := payload.NewMetric("a", payload.Double, 2.5)
	payload.SetQuality(m, 0)
	if v := decode(m, payload.Double, time.Now()); !v.Invalid || v.Num != 2.5 || !v.TimeOK {
		t.Errorf("%+v", v)
	}
	payload.SetQuality(m, payload.QualityGood)
	m.Timestamp = nil
	if v := decode(m, payload.Double, time.Now()); v.Invalid || v.TimeOK {
		t.Errorf("%+v", v)
	}
}

func TestLatestOnlyKeepsLiveValues(t *testing.T) {
	op := func(id, v float64, hist bool) Op {
		s := bson.M{"valueAtSource": v}
		if hist {
			s["isHistorical"] = true
		}
		return Op{ID: id, Set: bson.M{"sourceDataUpdate": s}}
	}
	got := latestOnly([]Op{op(1, 1, false), op(2, 1, false), op(1, 2, false), op(1, 0, true)})
	if want := []Op{op(2, 1, false), op(1, 2, false)}; !reflect.DeepEqual(got, want) {
		t.Errorf("%v", got)
	}
}

func TestOwnNodes(t *testing.T) {
	got := ownNodes([]bson.M{
		{"protocolDriver": "SPARKPLUG-B", "groupId": "G", "edgeNodeId": "1"},
		{"protocolDriver": "SPARKPLUG-B", "groupId": "G", "edgeNodeId": "2", "sparkplugRole": "APPLICATION"},
		{"protocolDriver": "MQTT-SPARKPLUG-B", "groupId": "G", "edgeNodeId": "3", "scadaHostId": "H"},
		{"protocolDriver": "SPARKPLUG-B"},
		// spaces around the IDs and the role are not part of them
		{"protocolDriver": "SPARKPLUG-B", "groupId": " G ", "edgeNodeId": "4 ", "sparkplugRole": " edge_node "},
		{"protocolDriver": "SPARKPLUG-B", "groupId": "G", "edgeNodeId": "5", "scadaHostId": "  "},
	})
	if want := map[string]bool{"G/1": true, "G/3": true, "G/4": true, "G/5": true}; !reflect.DeepEqual(got, want) {
		t.Errorf("%v", got)
	}
}

// The README must name every key the driver reads.
func TestReadmeNamesTheKeys(t *testing.T) {
	src, err := os.ReadFile("config.go")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, l := range strings.Split(string(src), "\n") {
		for _, call := range []string{`str("`, `(doc, "`} {
			if _, rest, ok := strings.Cut(l, call); ok {
				k, _, _ := strings.Cut(rest, `"`)
				n++
				if !strings.Contains(string(readme), "`"+k+"`") {
					t.Errorf("README.md does not name %s", k)
				}
			}
		}
	}
	if n < 20 {
		t.Errorf("only %d keys found", n)
	}
}
