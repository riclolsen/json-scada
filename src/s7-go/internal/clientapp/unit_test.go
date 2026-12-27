/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/wire"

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
	if len(keys) < 14 {
		t.Fatalf("only %d keys found in config.go", len(keys))
	}
	want := map[string]bool{}
	for _, k := range keys {
		want[k[1]] = true
	}
	for k := range catalogue {
		want[k] = true
	}
	for k := range kindBytes {
		want[string(k)] = true
	}
	for k := range kindAliases {
		want[k] = true
	}
	st, _ := NewConnection(Normalize(bson.M{}), nil).StatsDoc()
	for k := range st {
		want[k] = true
	}
	for k := range want {
		if !strings.Contains(string(readme), "`"+k+"`") {
			t.Errorf("%s is not documented in the README", k)
		}
	}
}

func TestParseAddress(t *testing.T) {
	for in, want := range map[string]string{
		"DB1.DBX10.3": "DB1.DBX10.3", " db1.dbw4 ": "DB1.DBW4", "%DB20.DBD8": "DB20.DBD8", "DB1.DBL16": "DB1.DBL16", "DB1.DBB0": "DB1.DBB0",
		"M10.2": "M10.2", "MX10.2": "M10.2", "MW20": "MW20", "%MD4": "MD4", "E0.7": "I0.7", "EB3": "IB3", "IW2": "IW2",
		"A0.1": "Q0.1", "QB1": "QB1", "T5": "T5", "Z3": "C3", "C0": "C0",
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
	for _, in := range []string{"", "DB1", "DB0.DBW0", "DB65536.DBW0", "DB1.DBX1", "DB1.DBX1.8", "DB1.DBW1.0", "M1", "MW", "X1.0", "T", "T1.0",
		"DB1.DBW2097152", "MW-1", "DB1,W4", "IB99999999999999999999"} {
		if a, err := ParseAddress(in); err == nil {
			t.Errorf("ParseAddress(%q) accepted as %s", in, a)
		}
	}
}

func dataType(t *testing.T, asdu, addr string) DataType {
	t.Helper()
	a, err := ParseAddress(addr)
	if err != nil {
		t.Fatal(err)
	}
	d, err := ParseType(asdu, a)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestParseType(t *testing.T) {
	for _, x := range [][3]string{
		{"", "DB1.DBX0.1", "bool"}, {"", "MB1", "byte"}, {"", "MW2", "word"}, {"", "MD2", "dword"}, {"", "DB1.DBL0", "lword"}, {"", "T1", "s5time"},
		{"", "C1", "counter"}, {"REAL", "DB1.DBD4", "real"}, {"Float32", "DB1.DBB4", "real"}, {"UINT", "MW2", "word"}, {"String[20]", "DB1.DBB0", "string[20]"},
		{"string(20)", "DB1.DBX0.0", "string[20]"}, {"string", "DB1.DBB0", "string[254]"}, {"dtl", "DB1.DBB0", "dtl"}, {"char", "MB0", "char[1]"},
	} {
		if d := dataType(t, x[0], x[1]); d.String() != x[2] {
			t.Errorf("type %q at %s is %s, want %s", x[0], x[1], d, x[2])
		}
	}
	for _, x := range [][2]string{{"real", "DB1.DBW0"}, {"bool", "MB0"}, {"int", "DB1.DBX0.1"}, {"xyz", "MW0"}, {"int[3]", "MW0"}, {"string[255]", "DB1.DBB0"},
		{"string[0]", "DB1.DBB0"}, {"word", "T1"}, {"s5time", "C1"}, {"sint", "MW0"}, {"int[", "MW0"}} {
		a, _ := ParseAddress(x[1])
		if d, err := ParseType(x[0], a); err == nil {
			t.Errorf("type %q accepted at %s as %s", x[0], x[1], d)
		}
	}
}

func TestDecode(t *testing.T) {
	for _, x := range []struct {
		asdu, addr string
		raw        []byte
		num        float64
		str        string
		invalid    bool
	}{
		{"", "M0.3", []byte{0x08}, 1, "true", false},
		{"", "M0.4", []byte{0x08}, 0, "false", false},
		{"sint", "MB0", []byte{0xFF}, -1, "-1", false},
		{"int", "MW0", []byte{0xFF, 0xFE}, -2, "-2", false},
		{"word", "MW0", []byte{0xFF, 0xFE}, 65534, "65534", false},
		{"dint", "MD0", []byte{0xFF, 0xFF, 0xFF, 0xFE}, -2, "-2", false},
		{"dword", "MD0", []byte{0xFF, 0xFF, 0xFF, 0xFE}, 4294967294, "4294967294", false},
		{"lint", "MB0", []byte{0x7F, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}, 9223372036854775807, "9223372036854775807", false},
		{"real", "MD0", []byte{0x3D, 0xCC, 0xCC, 0xCD}, 0.1, "0.1", false},
		{"real", "MD0", []byte{0x7F, 0xC0, 0, 0}, 0, "NaN", true},
		{"lreal", "MB0", []byte{0x3F, 0xF8, 0, 0, 0, 0, 0, 0}, 1.5, "1.5", false},
		{"bcd16", "MW0", []byte{0xF1, 0x23}, -123, "-123", false},
		{"bcd16", "MW0", []byte{0x0A, 0x23}, 0, "0x0A23", true},
		{"", "C1", []byte{0x01, 0x27}, 127, "127", false},
		{"", "T1", []byte{0x21, 0x27}, 127000, "127000", false},
		{"time", "MD0", []byte{0, 0, 0x13, 0x88}, 5000, "5000", false},
		{"tod", "MD0", []byte{0, 0x36, 0xEE, 0x80}, 3600000, "01:00:00.000", false},
		{"date", "MW0", []byte{0, 1}, 631238400000, "1990-01-02T00:00:00.000", false},
		{"dt", "MB0", []byte{0x26, 0x12, 0x27, 0x13, 0x14, 0x15, 0x67, 0x81}, 1798377255678, "2026-12-27T13:14:15.678", false},
		{"dt", "MB0", []byte{0x26, 0x13, 0x27, 0x13, 0x14, 0x15, 0x67, 0x81}, 0, "0x2613271314156781", true},
		{"dtl", "DB1.DBB0", []byte{0x07, 0xEA, 12, 27, 1, 13, 14, 15, 0x28, 0x69, 0x75, 0x80}, 1798377255678, "2026-12-27T13:14:15.678", false},
		{"ldt", "MB0", []byte{0, 0, 0, 0, 0x3B, 0x9A, 0xCA, 0}, 1000, "1970-01-01T00:00:01.000", false},
		{"char[3]", "MB0", []byte("4.5"), 4.5, "4.5", false},
		{"string[4]", "DB1.DBB0", []byte{4, 2, 'O', 0xE9, 'x', 'x'}, 0, "Oé", false},
		{"string[4]", "DB1.DBB0", []byte{4, 5, 'O', 'K', 'x', 'x'}, 0, "0x0405", true},
		{"string[4]", "DB1.DBB0", []byte{0, 0, 0, 0, 0, 0}, 0, "", false},
		{"wstring[2]", "DB1.DBB0", []byte{0, 2, 0, 1, 0x20, 0xAC, 0, 0}, 0, "€", false},
	} {
		d := dataType(t, x.asdu, x.addr)
		a, _ := ParseAddress(x.addr)
		if v := d.Decode(x.raw, a.Bit); v.Num != x.num || v.Str != x.str || v.Invalid != x.invalid {
			t.Errorf("%s % X = %+v, want %v %q invalid %t", d, x.raw, v, x.num, x.str, x.invalid)
		}
		if v := d.Decode(x.raw[:d.Size()-1], a.Bit); !v.noData {
			t.Errorf("%s decoded from too few bytes: %+v", d, v)
		}
	}
}

func TestEncode(t *testing.T) {
	for _, x := range []struct {
		asdu string
		v    float64
		back float64
	}{{"byte", 255, 255}, {"sint", -128, -128}, {"word", 65535, 65535}, {"int", -32768, -32768}, {"int", 2.6, 3}, {"dint", -7, -7}, {"dword", 4294967295, 4294967295},
		{"lint", -9007199254740992, -9007199254740992}, {"lword", 5, 5}, {"real", 1.1, 1.1}, {"lreal", 1e300, 1e300}, {"bcd16", -999, -999}, {"bcd32", -1234567, -1234567},
		{"time", -5, -5}, {"ltime", 1e9, 1e9}, {"s5time", 9990, 9990}, {"s5time", 9995, 10000}, {"s5time", 127000, 127000}, {"s5time", 9990000, 9990000}} {
		d := dataType(t, x.asdu, "DB1.DBB0")
		raw, err := d.Encode(x.v)
		if err != nil || len(raw) != d.Size() {
			t.Errorf("%s %v: % X %v", x.asdu, x.v, raw, err)
			continue
		}
		if v := d.Decode(raw, 0); v.Num != x.back || v.Invalid {
			t.Errorf("%s %v read back as %+v", x.asdu, x.v, v)
		}
	}
	for asdu, vals := range map[string][]float64{"byte": {-1, 256, math.NaN()}, "sint": {128}, "int": {32768, math.Inf(1)}, "word": {-1}, "dint": {1 << 31}, "dword": {1 << 32},
		"lint": {1 << 54}, "real": {1e39}, "bcd16": {1000}, "s5time": {-10, 9999999}, "date": {1}, "dt": {1}, "dtl": {1}, "tod": {1}, "string": {1}, "counter": {1}} {
		for _, v := range vals {
			if raw, err := dataType(t, asdu, "DB1.DBB0").Encode(v); err == nil {
				t.Errorf("%s %v accepted as % X", asdu, v, raw)
			}
		}
	}
	if off, raw, err := dataType(t, "string[4]", "DB1.DBB0").EncodeText("né"); err != nil || off != 1 || fmt.Sprintf("%X", raw) != "026EE9" {
		t.Errorf("string: %d % X %v", off, raw, err)
	}
	if off, raw, err := dataType(t, "wstring[4]", "DB1.DBB0").EncodeText("€"); err != nil || off != 2 || fmt.Sprintf("%X", raw) != "000120AC" {
		t.Errorf("wstring: %d % X %v", off, raw, err)
	}
	for asdu, s := range map[string]string{"string[4]": "12345", "wstring[1]": "ab", "char[2]": "abc", "string[5]": "€"} {
		if _, _, err := dataType(t, asdu, "DB1.DBB0").EncodeText(s); err == nil {
			t.Errorf("%s accepted %q", asdu, s)
		}
	}
}

func testBindings(t *testing.T, specs ...string) []*binding {
	t.Helper()
	var out []*binding
	for i, s := range specs {
		addr, asdu, _ := strings.Cut(s, " ")
		b, err := newBinding(bson.M{"_id": float64(i + 1), "tag": s, "protocolSourceObjectAddress": addr, "protocolSourceASDU": asdu})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, b)
	}
	return out
}

func plan(l []*block) string {
	var out []string
	for _, b := range l {
		out = append(out, fmt.Sprintf("%s%d:%d+%d(%d)", b.area, b.db, b.start, b.size, len(b.tags)))
	}
	return strings.Join(out, " ")
}

func TestPlanReads(t *testing.T) {
	tags := testBindings(t, "DB1.DBD4 real", "DB1.DBX0.0", "DB1.DBX0.7", "DB1.DBW2", "DB1.DBW20", "DB2.DBW0", "MB0", "T1", "T2", "DB1.DBB2 string[10]")
	area := func(i int) string { return fmt.Sprint(tags[i].Addr.Area) }
	db, m, tm := area(0), area(6), area(7)
	want := func(l ...string) map[string]bool {
		w := map[string]bool{}
		for _, s := range l {
			w[s] = true
		}
		return w
	}
	check := func(name string, got string, want map[string]bool) {
		t.Helper()
		l := strings.Fields(got)
		for _, s := range l {
			if !want[s] {
				t.Errorf("%s: unexpected %s in %s", name, s, got)
			}
		}
		if len(l) != len(want) {
			t.Errorf("%s: %s, want %v", name, got, want)
		}
	}
	check("gap 8", plan(planReads(tags, 8, 222, nil)), want(db+"1:0+22(6)", db+"2:0+2(1)", m+"0:0+1(1)", tm+"0:1+2(2)"))
	check("gap 0", plan(planReads(tags, 0, 222, nil)), want(db+"1:0+1(2)", db+"1:2+12(3)", db+"1:20+2(1)", db+"2:0+2(1)", m+"0:0+1(1)", tm+"0:1+2(2)"))
	check("small", plan(planReads(tags[:5], 8, 8, nil)), want(db+"1:0+8(4)", db+"1:20+2(1)"))
	check("alone", plan(planReads(tags[:5], 20, 222, map[string]bool{tags[3].key: true})), want(db+"1:0+22(4)", db+"1:2+2(1)"))
	blocks := planReads(tags[7:9], 0, 222, nil)
	if raw := blocks[0].raw(tags[8], []byte{1, 2, 3, 4}); string(raw) != "\x03\x04" {
		t.Errorf("second timer % X", raw)
	}
	if raw := blocks[0].raw(tags[8], []byte{1, 2, 3}); raw != nil {
		t.Errorf("short answer % X", raw)
	}
}

func TestConfig(t *testing.T) {
	c := Normalize(bson.M{"protocolConnectionNumber": 9.0, "ipAddresses": bson.A{"10.0.0.1", "plc.example:1102", " ", "[::1]:103", "fe80::1", "a:b"},
		"slot": 2.0, "pollingInterval": 1.0, "maxPduSize": 5000.0})
	if c.Validate() != nil || fmt.Sprint(c.Endpoints) != "[10.0.0.1:102 plc.example:1102 [::1]:103 [fe80::1]:102]" {
		t.Errorf("%v %v", c.Endpoints, c.Validate())
	}
	if c.CommandsEnabled {
		t.Error("commands are enabled by default")
	}
	if c.Name != "S7-9" || c.LocalTSAP != 0x0100 || c.RemoteTSAP != 0x0302 || c.PollingInterval != 50*time.Millisecond || c.MaxPDU != 960 {
		t.Errorf("%+v", c)
	}
	c = Normalize(bson.M{"ipAddresses": "10.0.0.1", "localTsap": "10.00", "remoteTsap": "0x2000", "commandsEnabled": false})
	if c.LocalTSAP != 0x1000 || c.RemoteTSAP != 0x2000 || c.CommandsEnabled {
		t.Errorf("%+v", c)
	}
	if err := Normalize(bson.M{"ipAddresses": bson.A{"10.0.0.1"}, "remoteTsap": "3.2"}).Validate(); err == nil {
		t.Error("wrong TSAP accepted")
	}
	if err := Normalize(bson.M{}).Validate(); err == nil {
		t.Error("no address accepted")
	}
}

func TestErrText(t *testing.T) {
	for want, err := range map[string]error{
		"no confirmation":  fmt.Errorf("x: %w", client.ErrOutcomeUnknown),
		"PUT/GET":          wire.NewS7Error(0x81, 0x04),
		"access denied":    wire.NewS7Error(0, 0x03),
		"optimized access": wire.NewS7Error(0, 0x0A),
		"0x8500":           wire.NewS7Error(0x85, 0x00),
		"boom":             errors.New("boom"),
	} {
		if s := errText(err); !strings.Contains(s, want) {
			t.Errorf("%q does not have %q", s, want)
		}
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
