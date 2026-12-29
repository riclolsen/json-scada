/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"mqtt-go/internal/uadp"

	"github.com/gopcua/opcua/ua"
	"go.mongodb.org/mongo-driver/v2/bson"
)

var srcTime = time.UnixMilli(1750000000123)

func uaMeta(major uint32, names ...string) *ua.DataSetMetaDataType {
	none := "00000000-0000-0000-0000-000000000000"
	m := &ua.DataSetMetaDataType{Name: "N", Description: ua.NewLocalizedText(""), DataSetClassID: ua.NewGUID(none),
		ConfigurationVersion: &ua.ConfigurationVersionDataType{MajorVersion: major, MinorVersion: major}}
	for _, n := range names {
		m.Fields = append(m.Fields, &ua.FieldMetaData{Name: n, Description: ua.NewLocalizedText(""), BuiltInType: 11,
			DataType: ua.NewNumericNodeID(0, 11), ValueRank: -1, DataSetFieldID: ua.NewGUID(none)})
	}
	return m
}

func must(t *testing.T) func(b []byte, err error) string {
	return func(b []byte, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
}

func uaField1(i int, v any, status ua.StatusCode) uadp.Field {
	d := &ua.DataValue{Status: status}
	if v != nil {
		d.Value = ua.MustVariant(v)
	}
	d.UpdateMask()
	return uadp.Field{Index: i, Value: d}
}

func TestPubSubReceive(t *testing.T) {
	fast(t)
	url, _ := startBroker(t, "127.0.0.1:0", nil)
	m := newMemory()
	c := start(t, connDoc(url, bson.M{"topicsPubSub": bson.A{"opcua/#"}, "topics": bson.A{"other"}}), m)
	connected(t, c)
	p, msg := newPeer(t, url), must(t)

	// binary: nothing is taken before the metadata, nor with another version
	const bin = "opcua/uadp/data/P/G/W"
	set := func(frame uadp.Frame, major uint32, f ...uadp.Field) string {
		return msg(uadp.EncodeDataSet("P", 5, 0, frame, srcTime, major, major, f))
	}
	p.send(t, bin, set(uadp.KeyFrame, 9, uaField1(0, 1.0, 0)))
	p.send(t, "opcua/uadp/metadata/P/G/W", msg(uadp.EncodeMetaData("P", 0, 5, uaMeta(9, "A", "B/b", "C", "D"))))
	p.send(t, bin, set(uadp.KeyFrame, 8, uaField1(0, 1.0, 0)))
	p.send(t, bin, set(uadp.KeyFrame, 9, uaField1(0, 1.5, 0), uaField1(1, float32(0.1), 0x40900000), uaField1(2, int64(9007199254740993), 0), uaField1(3, nil, 0x80000000)))
	p.send(t, bin, set(uadp.DeltaFrame, 9, uaField1(0, 2.5, 0)))
	p.send(t, bin, "\xd1\x10\x07\x01\x03\x00\x01\x01\x00\x00\x00\x00\x01\x00\x00") // signed

	const js = "opcua/json/data/P/G/W"
	p.send(t, "opcua/json/metadata/P/G/W", `{"MessageId":"1","MessageType":"ua-metadata","PublisherId":"P","DataSetWriterId":7,"MetaData":{"Name":"N",
		"Fields":[{"Name":"I","BuiltInType":8},{"Name":"F","BuiltInType":11},{"Name":"Z","BuiltInType":1}],"ConfigurationVersion":{"MajorVersion":3,"MinorVersion":3}}}`)
	p.send(t, "opcua/json/status/P", `{"MessageId":"1","MessageType":"ua-status","PublisherId":"P","IsCyclic":false,"Status":2}`)
	p.send(t, js, `{"MessageId":"2","MessageType":"ua-data","PublisherId":"P","Messages":[
		{"DataSetWriterId":7,"MessageType":"ua-keyframe","Timestamp":"2025-06-15T15:06:40.123Z","MetaDataVersion":{"MajorVersion":3,"MinorVersion":3},
		 "Payload":{"I":"9007199254740993","F":{"Value":"NaN"},"Z":null,"V":{"UaType":11,"Value":4.5},"S":{"Value":3,"Status":{"Code":1083179008}},"U":null}},
		{"DataSetWriterId":7,"MessageType":"ua-keepalive"}]}`)
	p.send(t, "opcua/json/data/P/G/flat", `{"T":1.25}`)
	p.send(t, "opcua/json/data/P/G/list", `[{"DataSetWriterId":8,"Payload":{"T":true}}]`)
	p.send(t, js, "")
	p.send(t, js, "junk")
	p.send(t, "other", "1")
	eventually(t, "last message", func() bool { return m.source("other") != nil })

	for addr, want := range map[string]any{
		bin + "/P/5/A": 2.5, bin + "/P/5/B/b": "invalid", bin + "/P/5/C": 9007199254740992.0, bin + "/P/5/D": "invalid",
		js + "/P/7/I": 9007199254740992.0, js + "/P/7/F": "invalid", js + "/P/7/Z": "invalid", js + "/P/7/V": 4.5, js + "/P/7/S": "invalid", js + "/P/7/U": nil,
		"opcua/json/data/P/G/flat/unknown/unknown/T": 1.25, "opcua/json/data/P/G/list/unknown/8/T": 1.0,
	} {
		if v := m.value(addr); v != want {
			t.Errorf("%s: %v, not %v", addr, v, want)
		}
	}
	types := map[string]string{bin + "/P/5/D": "analog", js + "/P/7/Z": "digital", js + "/P/7/F": "analog"}
	created := m.list(func(d bson.M) bool { return true })
	for _, d := range created {
		a := fieldStr(d, "protocolSourceObjectAddress")
		if want := types[a]; want != "" && d["type"] != want {
			t.Errorf("%s created as %v", a, d["type"])
		}
	}
	if len(created) != 12 { // not U, whose type nothing tells
		t.Errorf("%d tags created", len(created))
	}
	for _, a := range []string{bin + "/P/5/C", js + "/P/7/I"} {
		if s := m.source(a); s["valueStringAtSource"] != "9007199254740993" || s["timeTagAtSource"] != bson.NewDateTimeFromTime(srcTime) || s["asduAtSource"] != uaAsdu {
			t.Errorf("%s: %v", a, s)
		}
	}
	if st, _ := c.StatsDoc(); st["withoutMetaData"] != int64(2) || st["errors"] != int64(2) {
		t.Errorf("stats: %v", st)
	}
}

func TestPubSubFieldPositions(t *testing.T) {
	fast(t)
	url, _ := startBroker(t, "127.0.0.1:0", nil)
	m := newMemory()
	c := start(t, connDoc(url, bson.M{"topicsPubSub": bson.A{"u"}, "pubSubFieldPositions": true}), m)
	connected(t, c)
	p, msg := newPeer(t, url), must(t)
	p.send(t, "u", msg(uadp.EncodeDataSet("P", 5, 0, uadp.DeltaFrame, srcTime, 1, 1, []uadp.Field{uaField1(3, 1.5, 0)})))
	p.send(t, "u", msg(uadp.EncodeMetaData("P", 0, 5, uaMeta(1, "A", "B"))))
	p.send(t, "u", msg(uadp.EncodeDataSet("P", 5, 0, uadp.KeyFrame, srcTime, 1, 1, []uadp.Field{uaField1(0, 2.5, 0)})))
	eventually(t, "values", func() bool { return m.value("u/P/5/4") == 1.5 && m.value("u/P/5/1") == 2.5 })
}

func outTags() []bson.M {
	at := bson.NewDateTimeFromTime(srcTime)
	return []bson.M{
		{"_id": 1.0, "tag": "A/1", "type": "analog", "group1": "KA W", "group2": "b+c", "description": "Volts", "value": 1.5, "timeTagAtSource": at},
		{"_id": 2.0, "tag": "D", "type": "digital", "group1": "KA W", "group2": "b+c", "value": 1.0, "invalid": true},
		{"_id": 3.0, "tag": "S", "type": "string", "group1": "KA W", "group2": "b+c", "valueString": "abc"},
		{"_id": 4.0, "tag": "CMD", "type": "analog", "origin": "command", "group1": "KA W", "group2": "b+c"},
		{"_id": 5.0, "tag": "MINE", "type": "analog", "protocolSourceConnectionNumber": 37.0, "group1": "KA W", "group2": "b+c"},
		{"_id": 6.0, "tag": "O", "type": "analog", "group1": "Other", "value": 7.0},
		{"_id": 7.0, "tag": "X", "type": "analog", "group1": "Hidden", "value": 7.0},
	}
}

func pubDoc(url, enc string, more bson.M) bson.M {
	d := connDoc(url, bson.M{"pubSubTopicPrefix": "/ua/", "pubSubPublisherId": "js1", "pubSubEncoding": enc, "pubSubPublishingInterval": 0.1,
		"pubSubGroup1": bson.A{"KA W", "Other"}, "topics": bson.A{"#"}})
	for k, v := range more {
		d[k] = v
	}
	return d
}

// kinds are the types of the JSON data messages of a topic.
func (p *peer) kinds(topic string) (out []string) {
	for _, s := range p.list(topic) {
		j, _ := parseJSON([]byte(s))
		m := j.(*Object).vals["Messages"].([]any)[0].(*Object)
		out = append(out, m.vals["MessageType"].(string)+" "+strings.Join(m.vals["Payload"].(*Object).keys, ","))
	}
	return out
}

func TestPubSubPublish(t *testing.T) {
	fast(t)
	url, stop := startBroker(t, "127.0.0.1:0", nil)
	// what another run left in the broker
	p := newPeer(t, url, "ua/#")
	const old, theirs = "ua/json/metadata/js1/Gone/W", "ua/json/metadata/js2/Gone/W"
	for _, topic := range []string{old, theirs} {
		if k := p.Publish(topic, 1, true, `{"MessageType":"ua-metadata"}`); !k.WaitTimeout(5*time.Second) || k.Error() != nil {
			t.Fatal(k.Error())
		}
	}
	m := newMemory(outTags()...)
	c := start(t, pubDoc(url, "json", nil), m)
	connected(t, c)
	const data, meta = "ua/json/data/js1/KA W/b^c", "ua/json/metadata/js1/KA W/b^c"
	eventually(t, "key frames", func() bool { return p.last(data) != "" && p.last("ua/json/data/js1/Other/-") != "" })
	eventually(t, "old metadata cleared", func() bool { l := p.list(old); return len(l) > 1 && l[len(l)-1] == "" })
	if p.last(theirs) == "" {
		t.Error("cleared the metadata of another publisher")
	}
	j, _ := parseJSON([]byte(p.last("ua/json/status/js1")))
	if o := j.(*Object); o.vals["Status"] != 2.0 || o.vals["MessageType"] != "ua-status" || o.vals["IsCyclic"] != false {
		t.Errorf("status: %s", stringify(j))
	}
	j, _ = parseJSON([]byte(p.last(meta)))
	md := j.(*Object).vals["MetaData"].(*Object)
	var names []string
	for _, f := range md.vals["Fields"].([]any) {
		names = append(names, fmt.Sprint(f.(*Object).vals["Name"], f.(*Object).vals["BuiltInType"]))
	}
	if !slices.Equal(names, []string{"A/11 11", "D1", "S12"}) && !slices.Equal(names, []string{"A/111", "D1", "S12"}) {
		t.Errorf("fields: %q", names)
	}
	version := md.vals["ConfigurationVersion"].(*Object).vals["MajorVersion"].(float64)
	j, _ = parseJSON([]byte(p.last(data)))
	set := j.(*Object).vals["Messages"].([]any)[0].(*Object)
	if set.vals["DataSetWriterId"] != j2(p.last(meta)).vals["DataSetWriterId"] || set.vals["MetaDataVersion"].(*Object).vals["MajorVersion"] != version {
		t.Errorf("header: %s", stringify(set))
	}
	want := `{"A/1":{"Value":1.5,"SourceTimestamp":"2025-06-15T15:06:40.123Z"},"D":{"Value":true,"Status":{"Code":1083179008,"Symbol":"UncertainLastUsableValue"}},"S":{"Value":"abc"}}`
	if got := stringify(set.vals["Payload"]); got != want {
		t.Errorf("payload:\n%s\n%s", got, want)
	}

	// only the last value of each interval, and only the fields that changed
	for i := range 50 {
		m.set(1, bson.M{"value": float64(i)})
	}
	eventually(t, "change", func() bool { return strings.Contains(p.last(data), `"A/1":{"Value":49`) })
	k := p.kinds(data)
	if len(k) > 10 || k[0] != "ua-keyframe A/1,D,S" || k[len(k)-1] != "ua-deltaframe A/1" {
		t.Errorf("messages: %q", k)
	}
	n := len(p.list(data))
	m.set(3, bson.M{"other": 1}) // nothing that is published
	time.Sleep(300 * time.Millisecond)
	if len(p.list(data)) != n {
		t.Error("published without a change")
	}

	// a new tag is a new version, with all the fields
	m.set(8, bson.M{"tag": "N", "type": "analog", "group1": "KA W", "group2": "b+c", "value": 3.0})
	eventually(t, "new tag", func() bool { k := p.kinds(data); return k[len(k)-1] == "ua-keyframe A/1,D,S,N" })
	if v := j2(p.last(meta)).vals["MetaData"].(*Object).vals["ConfigurationVersion"].(*Object).vals["MajorVersion"].(float64); v <= version {
		t.Errorf("version %v after %v", v, version)
	}
	// a data set without tags has no metadata
	m.set(6, bson.M{"group1": "Hidden"})
	eventually(t, "metadata cleared", func() bool { return p.last("ua/json/metadata/js1/Other/-") == "" })

	for _, d := range m.list(func(bson.M) bool { return true }) {
		if a := fieldStr(d, "protocolSourceObjectAddress"); strings.HasPrefix(a, "ua/json/") && strings.Contains(a, "/js1/") {
			t.Errorf("tag created for what the driver publishes: %s", a)
		}
	}

	// all of it again in another session
	p.Disconnect(10)
	stop()
	m.set(2, bson.M{"value": 0.0})
	url, _ = startBroker(t, strings.TrimPrefix(url, "mqtt://"), nil)
	p = newPeer(t, url, "ua/#")
	eventually(t, "new session", func() bool {
		return p.last(meta) != "" && strings.Contains(p.last(data), `"D":{"Value":false`) && strings.Contains(p.last("ua/json/status/js1"), `"Status":2`)
	})
	c.Stop()
	eventually(t, "Disabled", func() bool { return strings.Contains(p.last("ua/json/status/js1"), `"Status":0`) })
}

func j2(s string) *Object {
	j, _ := parseJSON([]byte(s))
	return j.(*Object)
}

func TestPubSubKeyFrames(t *testing.T) {
	c := newFeed(Normalize(pubDoc("mqtt://x", "json", bson.M{"pubSubKeyFrameInterval": 60.0})))
	c.load(outTags())
	o, now := &c.sets, time.Now()
	k := [2]string{"KA W", "b^c"}
	frames := func(now time.Time) (out []string) {
		keys, _ := o.due(now)
		if !slices.Contains(keys, k) {
			return nil
		}
		list, err := o.build(k, now)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range list {
			out = append(out, fmt.Sprintf("%s %d", strings.Split(m.topic, "/")[2], m.values))
		}
		return out
	}
	expect := func(at time.Duration, want ...string) {
		t.Helper()
		if got := frames(now.Add(at)); !slices.Equal(got, want) {
			t.Errorf("after %v: %q, not %q", at, got, want)
		}
	}
	expect(0, "metadata 0", "data 3")
	expect(time.Second)
	c.change(1.0, bson.M{"_id": 1.0, "tag": "A/1", "type": "analog", "group1": "KA W", "group2": "b+c", "description": "Volts", "value": 9.0})
	expect(2*time.Second, "data 1")
	expect(61*time.Second, "data 3")
	expect(62 * time.Second)
	o.restart()
	expect(63*time.Second, "metadata 0", "data 3")
	d := outTags()[0]
	d["value"], d["description"] = 9.0, "Volts of phase A"
	c.change(1.0, d)
	expect(64*time.Second, "metadata 0", "data 3")

	// the node is no longer active, and is again without the other data set
	v := o.sets[k].version
	id := o.sets[k].id
	c.reset()
	if keys, gone := o.due(now); keys != nil || gone != nil {
		t.Errorf("published before the tags are read: %v %v", keys, gone)
	}
	c.load(outTags()[:5])
	_, gone := o.due(now)
	if !slices.Equal(gone, []string{"ua/json/metadata/js1/Other/-"}) {
		t.Errorf("cleared: %q", gone)
	}
	if _, err := o.build(k, now); err != nil || o.sets[k].version <= v || o.sets[k].id != id {
		t.Errorf("version %d after %d, writer %d %d, %v", o.sets[k].version, v, o.sets[k].id, id, err)
	}
}

// What one connection publishes another one receives, in both encodings.
func TestPubSubRoundTrip(t *testing.T) {
	for _, enc := range []string{"json", "uadp"} {
		t.Run(enc, func(t *testing.T) {
			fast(t)
			url, _ := startBroker(t, "127.0.0.1:0", nil)
			in, out := newMemory(), newMemory(outTags()...)
			start(t, connDoc(url, bson.M{"topicsPubSub": bson.A{"ua/#"}, "clientId": "in"}), in)
			c := start(t, pubDoc(url, enc, bson.M{"publishTopicRoot": "plain"}), out)
			connected(t, c)
			find := func(name string) any {
				for _, d := range in.list(func(bson.M) bool { return true }) {
					if a := fieldStr(d, "protocolSourceObjectAddress"); strings.HasPrefix(a, "ua/"+enc+"/data/js1/KA W/b^c/js1/") && strings.HasSuffix(a, "/"+name) {
						if name == "S" {
							return in.source(a)["valueStringAtSource"]
						}
						return in.value(a)
					}
				}
				return nil
			}
			eventually(t, "values", func() bool { return find("A/1") == 1.5 && find("D") == "invalid" && find("S") == "abc" })
			out.set(1, bson.M{"value": -2.25})
			out.set(2, bson.M{"invalid": false})
			eventually(t, "changes", func() bool { return find("A/1") == -2.25 && find("D") == 1.0 })
			out.set(8, bson.M{"tag": "0N", "type": "analog", "group1": "KA W", "group2": "b+c", "value": 3.0, "_id": 0.5})
			eventually(t, "new tag, before the others", func() bool { return find("0N") == 3.0 && find("A/1") == -2.25 && find("S") == "abc" })
		})
	}
}

// Metadata is that of the session it came in, and goes when it is cleared.
func TestPubSubMetadataScope(t *testing.T) {
	fast(t)
	url, stop := startBroker(t, "127.0.0.1:0", nil)
	m := newMemory()
	c := start(t, connDoc(url, bson.M{"topicsPubSub": bson.A{"ua/#"}}), m)
	connected(t, c)
	const data, meta = "ua/data", "ua/meta"
	msg := must(t)
	names := func(a, b string) string { return msg(uadp.EncodeMetaData("P", 0, 5, uaMeta(9, a, b))) }
	set := func(x, y float64) string {
		return msg(uadp.EncodeDataSet("P", 5, 0, uadp.KeyFrame, srcTime, 9, 9, []uadp.Field{uaField1(0, x, 0), uaField1(1, y, 0)}))
	}
	leftOut := func(n int64) func() bool {
		return func() bool { d, _ := c.StatsDoc(); return d["withoutMetaData"] == n }
	}
	p := newPeer(t, url)
	p.send(t, meta, names("T", "P"))
	p.send(t, data, set(1, 2))
	eventually(t, "first values", func() bool { return m.value(data+"/P/5/T") == 1.0 })

	// another broker, or the same one, where the publisher changed meanwhile
	p.Disconnect(10)
	stop()
	url, _ = startBroker(t, strings.TrimPrefix(url, "mqtt://"), nil)
	eventually(t, "second session", func() bool { d, on := c.StatsDoc(); return on && d["sessions"] == int64(2) })
	p = newPeer(t, url)
	p.send(t, data, set(3, 4))
	eventually(t, "left out without metadata", leftOut(1))
	if v := m.value(data + "/P/5/T"); v != 1.0 {
		t.Errorf("read with the old metadata: %v", v)
	}
	p.send(t, meta, names("P", "T"))
	p.send(t, data, set(5, 6))
	eventually(t, "new order", func() bool { return m.value(data+"/P/5/T") == 6.0 && m.value(data+"/P/5/P") == 5.0 })

	p.send(t, meta, "")
	p.send(t, data, set(7, 8))
	eventually(t, "left out after the metadata was cleared", leftOut(2))
}

// A DataValue whose null value is left out keeps its quality and time.
func TestPubSubNoValue(t *testing.T) {
	fast(t)
	url, _ := startBroker(t, "127.0.0.1:0", nil)
	m := newMemory()
	c := start(t, connDoc(url, bson.M{"topicsPubSub": bson.A{"ua/#"}, "topics": bson.A{"old"}}), m)
	connected(t, c)
	p := newPeer(t, url)
	p.send(t, "ua/meta", `{"MessageType":"ua-metadata","PublisherId":"P","DataSetWriterId":7,"MetaData":{"Fields":[{"Name":"B","BuiltInType":11},
		{"Name":"E","BuiltInType":11},{"Name":"N","BuiltInType":1},{"Name":"S","BuiltInType":22}]}}`)
	const fields = `"B":{"Status":{"Code":2147483648,"Symbol":"Bad"},"SourceTimestamp":"2025-06-15T15:06:40.123Z"},"E":{},
		"N":{"UaType":1},"S":{"Status":1,"Name":"pump"}`
	message := `{"MessageType":"ua-data","PublisherId":"P","Messages":[{"DataSetWriterId":7,"Payload":{` + fields + `}}]}`
	p.send(t, "ua/data", message)
	p.send(t, "old", message)
	for _, base := range []string{"ua/data/P/7/", "old/P/7/"} {
		eventually(t, "values of "+base, func() bool { return m.source(base+"S") != nil })
		if s := m.source(base + "B"); s["invalidAtSource"] != true || s["timeTagAtSourceOk"] != true ||
			s["timeTagAtSource"] != bson.NewDateTimeFromTime(srcTime) {
			t.Errorf("%sB: %v", base, s)
		}
	}
	for addr, kind := range map[string]string{"ua/data/P/7/B": "analog", "ua/data/P/7/E": "analog", "ua/data/P/7/N": "digital", "ua/data/P/7/S": "json"} {
		docs := m.list(func(d bson.M) bool { return d["protocolSourceObjectAddress"] == addr })
		if len(docs) != 1 || docs[0]["type"] != kind {
			t.Errorf("%s: %v", addr, docs)
		}
	}
	if v := m.value("ua/data/P/7/E"); v != "invalid" {
		t.Errorf("empty DataValue: %v", v)
	}
}

// A data set that replaced another one after due has no writer yet.
func TestPubSubReplacedSet(t *testing.T) {
	c := newFeed(Normalize(pubDoc("mqtt://x", "json", nil)))
	c.load(outTags())
	o, now := &c.sets, time.Now()
	k := [2]string{"Other", "-"}
	if keys, _ := o.due(now); !slices.Contains(keys, k) {
		t.Fatal(keys)
	}
	d := outTags()[5]
	c.change(6.0, nil)
	c.change(6.0, d)
	if out, err := o.build(k, now); err != nil || len(out) != 0 {
		t.Errorf("published without a writer: %d messages, %v", len(out), err)
	}
	o.due(now)
	out, err := o.build(k, now)
	if err != nil || len(out) != 2 || !out[0].retain {
		t.Fatal(out, err)
	}
	for _, m := range out {
		if strings.Contains(string(m.payload), `"DataSetWriterId":0`) {
			t.Errorf("writer 0: %s", m.payload)
		}
	}
}

// Groups that differ are data sets that differ.
func TestPubSubLevels(t *testing.T) {
	seen := map[string]string{}
	for _, name := range []string{"", "-", "%2D", "a/b", "a|b", "a%7Cb", "a+b", "a^b", "a#b", "a@b", "$a", "_a", "%24a", " a", "a", "a ", "a\x00", "a\x01"} {
		l := pubSubLevel(name)
		if old, again := seen[l]; again {
			t.Errorf("%q and %q are both %q", old, name, l)
		}
		seen[l] = name
		if l == "" || strings.ContainsAny(l, "/+#\x00\x01") || strings.HasPrefix(l, "$") {
			t.Errorf("%q is not a level: %q", name, l)
		}
	}
	c := newFeed(Normalize(pubDoc("mqtt://x", "json", bson.M{"pubSubGroup1": bson.A{}})))
	c.load([]bson.M{{"_id": 1.0, "tag": "A", "type": "analog", "group1": "Plant/A"}, {"_id": 2.0, "tag": "B", "type": "analog", "group1": "Plant|A"}})
	if keys, _ := c.sets.due(time.Now()); len(keys) != 2 {
		t.Errorf("data sets: %q", keys)
	}
}

// The broker tells that the publisher was lost, not one that stopped.
func TestPubSubWill(t *testing.T) {
	c := newFeed(Normalize(pubDoc("mqtt://x", "uadp", nil)))
	if got := fmt.Sprintf("%x", c.sets.status(stateError)); got != "919408030000006a733100000000000005"+"0000"+"0200"+"00"+"03000000" {
		t.Errorf("status: %s", got)
	}
}

func TestPubSubConfig(t *testing.T) {
	c := Normalize(pubDoc("mqtt://x", "UADP", bson.M{"topicsPubSub": bson.A{" a/# ", "", "spBv1.0/#", "a#"}}))
	if err := c.Validate(); err != nil {
		t.Error(err)
	}
	p := c.PubSub
	if !p.UADP || p.Prefix != "ua" || p.Interval != 100*time.Millisecond || p.KeyFrame != time.Minute || !reflect.DeepEqual(c.PubSubTopics, []string{"a/#"}) {
		t.Errorf("%+v %v", p, c.PubSubTopics)
	}
	if s := c.subscriptions(); !slices.Contains(s, "ua/uadp/metadata/js1/#") || !slices.Contains(s, "a/#") {
		t.Errorf("subscriptions: %q", s)
	}
	for _, bad := range []bson.M{{"pubSubPublisherId": ""}, {"pubSubPublisherId": "a/b"}, {"pubSubPublisherId": "$a"}, {"pubSubTopicPrefix": "a/#"}} {
		if err := Normalize(pubDoc("mqtt://x", "json", bad)).Validate(); err == nil {
			t.Errorf("%v: no error", bad)
		}
	}
	if d := Normalize(connDoc("mqtt://x", nil)); d.PubSub.Prefix != "" || d.PubSub.Interval != time.Second || d.PubSub.UADP {
		t.Errorf("defaults: %+v", d.PubSub)
	}
}
