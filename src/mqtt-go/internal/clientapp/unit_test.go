/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */
package clientapp

import (
	"os"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestNormalize(t *testing.T) {
	c := Normalize(bson.M{"name": "C", "protocolConnectionNumber": 3.0, "endpointURLs": bson.A{"mqtt://u:p@h1", "h2:99", "ftp://x"}, "useSecurity": true,
		"topics":        bson.A{"a/#", "a/#", "b/$.x", "b/$.y", "c/#/d", "e/$.[", "spBv1.0/#", " "},
		"topicsAsFiles": bson.A{"a/#", "f/+", "g+"},
		"topicsScripted": bson.A{bson.M{"topic": "s", "script": "syntax error here"}, bson.M{"topic": "", "script": "1"},
			bson.M{"topic": "r", "script": "1"}},
		"publishTopicRoot": "root/"})
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.Username != "u" || c.Password != "p" || len(c.Endpoints) != 2 || c.Endpoints[0].URL != "ssl://h1:8883" || c.Endpoints[1].URL != "ssl://h2:99" {
		t.Errorf("brokers: %+v", c)
	}
	if got := strings.Join(c.subscriptions(), " "); got != "a/# b f/+ s r" {
		t.Errorf("subscriptions: %s", got)
	}
	if len(c.Problems) != 6 { // ftp, c/#/d, e/$.[, spBv1.0, g+, the script
		t.Errorf("problems: %q", c.Problems)
	}
	if c.PublishRoot != "root" {
		t.Errorf("root %q", c.PublishRoot)
	}
	for _, p := range c.Problems {
		if strings.Contains(p, "u:p") {
			t.Errorf("password shown: %s", p)
		}
	}
	if err := Normalize(bson.M{"publishTopicRoot": "a/+", "password": "x"}).Validate(); err == nil || strings.Count(err.Error(), "\n") != 2 {
		t.Errorf("errors: %v", err)
	}
}

func TestScriptLimits(t *testing.T) {
	defer func(d time.Duration) { scriptTimeout = d }(scriptTimeout)
	scriptTimeout = 100 * time.Millisecond
	var e scriptEngine
	run := func(src string) ([]any, error) {
		p, err := compileScript("t", src)
		if err != nil {
			t.Fatal(err)
		}
		return e.run(p, []byte(`{"a":1}`))
	}
	if _, err := run("for(;;){}"); err == nil || !strings.Contains(err.Error(), "longer than") {
		t.Errorf("endless script: %v", err)
	}
	if _, err := run("function f(){return f()+1}; f()"); err == nil {
		t.Error("endless recursion")
	}
	if _, err := run("throw new Error('x')"); err == nil {
		t.Error("exception")
	}
	if _, err := run("require('fs')"); err == nil {
		t.Error("a script has modules")
	}
	// the context is still good, also without its shared
	if _, err := run("shared = 1"); err != nil {
		t.Error(err)
	}
	for _, src := range []string{"shared.dataArray = 5", "shared.dataArray = null", ""} {
		if l, err := run(src); err != nil || len(l) != 0 {
			t.Errorf("%s: %v %v", src, l, err)
		}
	}
	// let and const are of a run, var and functions of the connection
	if _, err := run("function f(x) { return x + 2 }"); err != nil {
		t.Error(err)
	}
	for i := range 3 {
		l, err := run("const c = 1; var n = (n || 0) + c; shared.dataArray.push(f(n)) // end")
		if err != nil || len(l) != 1 || l[0] != float64(i+3) {
			t.Errorf("run %d: %v %v", i, l, err)
		}
	}
	l, err := run(`shared.dataArray.push({id: 5, value: true, type: "digital"}, {id: "j", value: {b: 1, a: 2}, type: "json", timestamp: "2025-06-15T00:00:00Z",
		causeOfTransmissionAtSource: "20"}, {id: "z"}, {value: 1}, 7, {id: "n", value: 1.5, valueString: "1.5 V", valueJson: {u: "V"}})`)
	if err != nil || len(l) != 6 {
		t.Fatal(l, err)
	}
	now := time.Now()
	id, v, ok := scriptValue(l[0], now)
	if !ok || id != "5" || v.Num != 1 || v.Type != "digital" || v.TimeOK || !v.Time.Equal(now) {
		t.Errorf("%q %+v", id, v)
	}
	if _, v, _ = scriptValue(l[1], now); v.JSON != `{"b":1,"a":2}` || !v.TimeOK || v.Time.Unix() != 1749945600 || v.Cot != "20" {
		t.Errorf("%+v", v)
	}
	if _, v, _ = scriptValue(l[5], now); v.Num != 1.5 || v.Str != "1.5 V" || v.JSON != `{"u":"V"}` || v.Type != "analog" {
		t.Errorf("%+v", v)
	}
	for _, i := range []int{2, 3, 4} {
		if _, _, ok := scriptValue(l[i], now); ok {
			t.Errorf("element %d taken", i)
		}
	}
}

func TestUaBad(t *testing.T) {
	for in, want := range map[string]bool{
		"null": false, "0": false, "1073741824": true, "2147483648": true, "-2147483648": true, "1024": false, `"Good"`: true,
		`{"Code":0}`: false, `{"Code":2150891520,"Symbol":"BadX"}`: true, `{"Symbol":"GoodClamped"}`: false, `{"Symbol":"UncertainX"}`: true,
		`{}`: false, `{"Code":"x"}`: true, "true": true,
	} {
		v, err := parseJSON([]byte(in))
		if err != nil {
			t.Fatal(err)
		}
		if got := uaBad(v); got != want {
			t.Errorf("%s: %v", in, got)
		}
	}
}

func TestJSDate(t *testing.T) {
	for in, want := range map[any]int64{1750000000123.0: 1750000000123, "2025-06-15T15:06:40.123Z": 1750000000123,
		"2025-06-15T12:06:40.123-03:00": 1750000000123, "2025-06-15T15:06:40.1234567Z": 1750000000123, "2025-06-15": 1749945600000} {
		if got, ok := jsDate(in); !ok || got.UnixMilli() != want {
			t.Errorf("%v: %v %v", in, got, ok)
		}
	}
	for _, in := range []any{nil, 0.0, "", "yesterday", true, 1e300} {
		if got, ok := jsDate(in); ok {
			t.Errorf("%v: %v", in, got)
		}
	}
}

func TestCommandPayload(t *testing.T) {
	for _, c := range []struct {
		asdu  string
		value any
		str   string
		want  string // "" for a refusal
	}{
		{"double", 1.5, "", "1.5"}, {"float", 100.0, "", "100"}, {" Boolean ", 0.0, "", "false"}, {"boolean", true, "", "true"},
		{"int8", -200.0, "", "-128"}, {"uint8", -1.0, "", "0"}, {"int16", 3.9, "", "3"}, {"datetime", -1750000000123.0, "", "1750000000123"},
		{"string", 1.0, "abc", "abc"}, {"text", 1.5, "", "1.5"}, {"", 1.0, "", ""}, {"blob", 1.0, "", ""}, {"double", nil, "", ""}, {"string", nil, "", ""},
	} {
		got, _, _, err := commandPayload(bson.M{"protocolSourceASDU": c.asdu, "value": c.value, "valueString": c.str})
		if got != c.want || (err != nil) != (c.want == "") {
			t.Errorf("%+v: %q %v", c, got, err)
		}
	}
}

func TestPoint(t *testing.T) {
	cfg := Config{PublishRoot: "r", ConnNumber: 9}
	base := func(more bson.M) bson.M {
		d := bson.M{"_id": 1.0, "tag": "T", "type": "analog", "origin": "supervised", "value": 2.0, "protocolSourceConnectionNumber": 1.0}
		for k, v := range more {
			d[k] = v
		}
		return d
	}
	for _, more := range []bson.M{{"_id": -1.0}, {"origin": "command"}, {"type": "json"}, {"protocolSourceConnectionNumber": 9.0}, {"tag": ""}} {
		if _, ok := newPoint(cfg, base(more)); ok {
			t.Errorf("published: %v", more)
		}
	}
	p, ok := newPoint(cfg, base(bson.M{"valueString": "2 V", "valueJson": bson.D{{Key: "b", Value: int32(1)}, {Key: "a", Value: bson.A{"x", nil}}}}))
	if want := `{"value":2,"valueString":"2 V","valueJson":"{\"b\":1,\"a\":[\"x\",null]}","type":"double","good":true}`; !ok || p.full != want {
		t.Errorf("%s", p.full)
	}
	if p.topic != "r/T" || p.byTag != "r/T/value" {
		t.Errorf("%s %s", p.topic, p.byTag)
	}
	if p, _ = newPoint(cfg, base(bson.M{"type": "digital", "isEvent": true, "value": 1.0})); p.text != "false" {
		t.Errorf("event: %s", p.text)
	}
}

func TestFeedOwnsItsTopics(t *testing.T) {
	f := newFeed(Config{PublishRoot: "r", ConnNumber: 9})
	d := func(id float64, tag, desc string) bson.M {
		return bson.M{"_id": id, "tag": tag, "type": "analog", "ungroupedDescription": desc}
	}
	f.load([]bson.M{d(1, "A", "same"), d(2, "B", "same")})
	if !f.owns("r/same") || !f.owns("r/A/value") || f.owns("r/C/value") {
		t.Error("topics")
	}
	f.change(1.0, nil)
	if !f.owns("r/same") || f.owns("r/A/value") {
		t.Error("a topic of two tags")
	}
	f.load(nil)
	if f.owns("r/same") || len(f.topics) != 0 {
		t.Error("topics of tags that are gone")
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
