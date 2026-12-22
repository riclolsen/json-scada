/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

import (
	"context"
	"errors"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/otfabric/go-bacnet"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestReadmeDocumentsEveryConfigKey(t *testing.T) {
	src, err := os.ReadFile("config.go")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	keys := regexp.MustCompile(`\(doc, "([A-Za-z0-9]+)"`).FindAllStringSubmatch(string(src), -1)
	if len(keys) < 20 {
		t.Fatalf("only %d keys found in config.go", len(keys))
	}
	for _, k := range keys {
		if !strings.Contains(string(readme), "`"+k[1]+"`") {
			t.Errorf("config key %s is not documented in the README", k[1])
		}
	}
	for k := range catalogue {
		if !strings.Contains(string(readme), "`"+k+"`") {
			t.Errorf("security event %s is not documented in the README", k)
		}
	}
}

func TestParseAddress(t *testing.T) {
	for in, want := range map[string]string{
		"analog-input:1":                      "analog-input:1",
		"AI:1":                                "analog-input:1",
		"0:1":                                 "analog-input:1",
		" bv:12@10 ":                          "binary-value:12@10",
		"analog-value:3/present-value":        "analog-value:3",
		"MSV:3/state-text[2]":                 "multi-state-value:3/state-text[2]",
		"8:1001/112":                          "device:1001/system-status",
		"AO:1/priority-array[8]":              "analog-output:1/priority-array[8]",
		"130:5/600":                           "130:5/600",
		"analog_output:4194302/COV_Increment": "analog-output:4194302/cov-increment",
	} {
		a, err := ParseAddress(in)
		if err != nil || a.String() != want {
			t.Errorf("ParseAddress(%q) = %q, %v; want %q", in, a.String(), err, want)
			continue
		}
		if b, err := ParseAddress(a.String()); err != nil || b != a {
			t.Errorf("%q does not round-trip: %+v %+v %v", in, a, b, err)
		}
	}
	for _, in := range []string{"", "AI", "AI:", "AI:-1", "AI:4194303", "XX:1", "AI:1/nothing", "AI:1@0", "AI:1@17",
		"AI:1/state-text[", "AI:1/state-text[x]", "2000:1"} {
		if a, err := ParseAddress(in); err == nil {
			t.Errorf("ParseAddress(%q) accepted as %s", in, a)
		}
	}
}

func TestDecode(t *testing.T) {
	list := func(vs ...bacnet.ApplicationValue) bacnet.ApplicationValue {
		v := bacnet.ApplicationValue{Kind: bacnet.ValueConstructed}
		for _, x := range vs {
			v.Elements = append(v.Elements, bacnet.Element{Value: x})
		}
		return v
	}
	str := func(s string) bacnet.ApplicationValue {
		return bacnet.ApplicationValue{Kind: bacnet.ValueCharacterString, Character: bacnet.CharacterString{Value: s}}
	}
	bits := bacnet.ApplicationValue{Kind: bacnet.ValueBitString, BitString: bacnet.BitString{UnusedBits: 4, Bytes: []byte{0x50}}}
	date := bacnet.DateValue(bacnet.Date{Year: 126, Month: 12, Day: 21, Weekday: 1})
	clock := bacnet.TimeValue(bacnet.Time{Hour: 8, Minute: 5, Second: 0xFF, Hundredths: 0xFF})
	for _, c := range []struct {
		name   string
		in     bacnet.ApplicationValue
		states []string
		want   Value
	}{
		{"real", bacnet.RealValue(21.1), nil, Value{Num: 21.1, Str: "21.1"}},
		{"nan", bacnet.RealValue(float32(math.NaN())), nil, Value{Str: "NaN", Invalid: true}},
		{"double", bacnet.DoubleValue(-1.5), nil, Value{Num: -1.5, Str: "-1.5"}},
		{"enum", bacnet.EnumValue(1), nil, Value{Num: 1, Str: "1"}},
		{"bool", bacnet.BoolValue(true), nil, Value{Num: 1, Str: "true"}},
		{"state", bacnet.UnsignedValue(2), []string{"Off", "On"}, Value{Num: 2, Str: "On"}},
		{"state past the texts", bacnet.UnsignedValue(3), []string{"Off", "On"}, Value{Num: 3, Str: "3"}},
		{"state zero", bacnet.UnsignedValue(0), []string{"Off", "On"}, Value{Str: "0"}},
		{"bits", bits, nil, Value{Num: 10, Str: "0101"}},
		{"string", str("abc\x00"), nil, Value{Str: "abc"}},
		{"numeric string", str("12.5"), nil, Value{Num: 12.5, Str: "12.5"}},
		{"bad utf8", str("a\xff"), nil, Value{Str: "a\uFFFD"}},
		{"null", bacnet.NullValue(), nil, Value{Str: "null"}},
		{"date", date, nil, Value{Str: "2026-12-21"}},
		{"datetime", list(date, clock), nil, Value{Str: "2026-12-21 08:05:**.**"}},
		{"list", list(bacnet.NullValue(), bacnet.RealValue(0.1), str("x")), nil, Value{Str: `[null,0.1,"x"]`}},
	} {
		if got := Decode(c.in, c.states); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	flags := func(b byte) bacnet.ApplicationValue {
		return bacnet.ApplicationValue{Kind: bacnet.ValueBitString, BitString: bacnet.BitString{UnusedBits: 4, Bytes: []byte{b}}}
	}
	if v := (Value{}).applyStatus(flags(0x80)); v != (Value{}) {
		t.Errorf("in-alarm changed the quality: %+v", v)
	}
	if v := (Value{}).applyStatus(flags(0x70)); !v.Invalid || !v.Substituted || !v.Blocked {
		t.Errorf("fault, overridden, out-of-service: %+v", v)
	}
}

func TestEncode(t *testing.T) {
	ok := func(asdu string, num float64) {
		if _, err := encode(asdu, num, "", false); err != nil {
			t.Errorf("%s %v: %v", asdu, num, err)
		}
	}
	bad := func(asdu string, num float64) {
		if v, err := encode(asdu, num, "", false); err == nil {
			t.Errorf("%s %v accepted: %+v", asdu, num, v)
		}
	}
	ok(asduReal, 1.5)
	ok(asduUnsigned, math.MaxUint32)
	ok(asduSigned, -3)
	ok(asduNull, math.NaN())
	bad(asduReal, 1e300)
	bad(asduReal, math.NaN())
	bad(asduUnsigned, -1)
	bad(asduUnsigned, 1.5)
	bad(asduUnsigned, 1e30)
	bad(asduSigned, 1e18)
	bad(asduEnumerated, math.Inf(1))
	bad(asduString, 1)
	if s, err := commandAsdu(Address{Object: bacnet.ObjectIdentifier{Type: 4}, Property: bacnet.PropertyPresentValue, Index: -1}, ""); err != nil || s != asduEnumerated {
		t.Errorf("binary-output default type: %q %v", s, err)
	}
	if _, err := commandAsdu(Address{Object: bacnet.ObjectIdentifier{Type: 1}, Property: bacnet.PropertyCOVIncrement, Index: -1}, ""); err == nil {
		t.Error("a type was guessed for another property")
	}
}

func TestNormalize(t *testing.T) {
	c := Normalize(bson.M{"protocolConnectionNumber": 9.0})
	if c.Name != "BACNET-9" || !c.UseCOV || c.CommandPriority != 8 || c.AutoCreateTags || !c.wantsDevice(5) || !c.wantsType(0) || c.wantsType(8) {
		t.Errorf("defaults: %+v", c)
	}
	c = Normalize(bson.M{"commandPriority": 0.0, "ipAddresses": bson.A{"10.0.0.1", "10.0.0.2:47809", "5:0a@10.0.0.3", "x:y:z", ""},
		"deviceInstances": bson.A{100.0, "200", "x", 4194303.0}, "objectTypes": bson.A{"AI", "device"}})
	if c.CommandPriority != 0 || len(c.Static) != 3 || len(c.DeviceInstances) != 2 || !c.wantsType(8) || c.wantsType(1) || c.wantsDevice(5) {
		t.Errorf("parsed: %+v", c)
	}
	if s := c.Static[2]; !s.Routed || s.Network != 5 || len(s.MAC) != 1 || s.MAC[0] != 0x0a || s.Host != "10.0.0.3" || s.Port != DefaultPort {
		t.Errorf("routed address: %+v", s)
	}
	doc := bson.M{"ipAddresses": bson.A{"5:zz@h"}}
	if Normalize(doc).Validate(doc) == nil {
		t.Error("a list of only invalid addresses must not turn into a broadcast discovery")
	}
}

type sinkFunc func(ops []Op) error

func (f sinkFunc) Apply(_ context.Context, ops []Op) error { return f(ops) }

func TestPublisherOrder(t *testing.T) {
	var got [][]Op
	fail := true
	p := newPublisher(Config{}, sinkFunc(func(ops []Op) error {
		if fail {
			return errors.New("down")
		}
		got = append(got, ops)
		return nil
	}))
	a, b := &binding{ID: 1.0, key: "a"}, &binding{ID: 2.0, key: "b"}
	p.put(a, Value{Num: 1}, "3", false, 1)
	if len(p.queue) != 0 {
		t.Fatal("published while disabled")
	}
	p.enable(true)
	p.put(a, Value{Num: 1}, "3", false, 5)
	p.put(b, Value{Num: 1}, "3", false, 5)
	p.put(a, Value{Num: 9}, "3", false, 4) // older: dropped
	p.put(a, Value{Num: 1}, "3", false, 6) // unchanged: dropped
	p.put(a, Value{Num: 1}, "3", false, 6)
	p.put(a, Value{Num: 2}, "3", false, 7)
	p.put(a, unread, "3", false, 8)
	if p.drain(context.Background()) || len(p.queue) != 4 {
		t.Fatalf("a failed batch must stay queued: %d", len(p.queue))
	}
	fail = false
	if !p.drain(context.Background()) || len(got) != 3 || len(got[0]) != 2 {
		t.Fatalf("batches: %v", got)
	}
	last := got[2][0].Set["sourceDataUpdate"].(bson.M)
	if last["invalidAtSource"] != true || last["valueAtSource"] != 2.0 {
		t.Errorf("an unread value must keep the last one: %v", last)
	}
}
