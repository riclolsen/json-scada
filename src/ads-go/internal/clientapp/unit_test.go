/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/otfabric/go-ads/adscodec"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestNormalize(t *testing.T) {
	c := Normalize(bson.M{"protocolConnectionNumber": 3801.0, "ipAddresses": bson.A{"10.0.0.1", "plc:1234", " "}})
	if c.Validate() != nil || c.Name != "ADS-3801" || c.AmsPort != 851 || c.LocalAmsPort != 33000 || !c.SumCommands ||
		c.CommandsEnabled || c.Timeout != 3*time.Second || c.PollingInterval != time.Second || c.GiInterval != 5*time.Minute ||
		len(c.Endpoints) != 2 || c.Endpoints[0].String() != "10.0.0.1:48898" || c.Endpoints[1].String() != "plc:1234" {
		t.Errorf("%+v", c)
	}
	c = Normalize(bson.M{"ipAddresses": bson.A{"h"}, "amsPort": 70000.0, "timeoutMs": 1.0, "pollingInterval": 1.0, "giInterval": 1.0})
	if c.AmsPort != 851 || c.Timeout != 100*time.Millisecond || c.PollingInterval != 50*time.Millisecond || c.GiInterval != 5*time.Second {
		t.Errorf("%+v", c)
	}
	for _, bad := range []bson.M{
		{}, {"ipAddresses": bson.A{"h"}, "amsNetId": "1.2.3"}, {"ipAddresses": bson.A{"h"}, "localAmsNetId": "x"},
		{"ipAddresses": bson.A{"h"}, "useSecurity": true},
	} {
		if Normalize(bad).Validate() == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestSharedRouters(t *testing.T) {
	conn := func(name string, addresses ...any) *Connection {
		cfg := Normalize(bson.M{"name": name, "ipAddresses": bson.A(addresses)})
		c := NewConnection(cfg, nil)
		c.ConfigErr = cfg.Validate()
		return c
	}
	conns := []*Connection{conn("A", "plc1", "plc2"), conn("B", "PLC2:48898"), conn("C", "plc3"), conn("D", "plc2:1")}
	markSharedRouters(conns)
	for i, shared := range []bool{false, true, false, false} {
		if (conns[i].ConfigErr != nil) != shared {
			t.Errorf("%s: %v", conns[i].Cfg.Name, conns[i].ConfigErr)
		}
	}
}

func TestParseAddress(t *testing.T) {
	for _, c := range []struct {
		in            string
		name          string
		group, offset uint32
		size          int
	}{
		{"MAIN.fbTank.fLevel", "MAIN.fbTank.fLevel", 0, 0, 0},
		{" GVL.a[3] ", "GVL.a[3]", 0, 0, 0},
		{".bRun", ".bRun", 0, 0, 0},
		{"%MW10", "", 0x4020, 10, 2},
		{"16#4020:100", "", 0x4020, 100, 0},
		{"0x4020:0x64", "", 0x4020, 100, 0},
		{"16416:100", "", 0x4020, 100, 0},
	} {
		a, err := ParseAddress(c.in)
		if err != nil || a.Name != c.name || a.Group != c.group || a.Offset != c.offset || a.Size != c.size {
			t.Errorf("%q: %+v %v", c.in, a, err)
		}
	}
	for _, bad := range []string{"", " ", "%", "%ZZ1", "1:x", "a:1"} {
		if _, err := ParseAddress(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	for in, want := range map[string]uint16{"": 851, "0": 851, "852": 852, "801": 801} {
		if p, err := parseAmsPort(in, 851); err != nil || p != want {
			t.Errorf("%q: %d %v", in, p, err)
		}
	}
	for _, bad := range []string{"-1", "1.5", "70000", "plc"} {
		if _, err := parseAmsPort(bad, 851); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestValues(t *testing.T) {
	table, _ := adscodec.NewTypes(nil, adscodec.TypeLimits{})
	sym := func(typ string, id uint32, size int) adscodec.Symbol {
		return adscodec.Symbol{Type: typ, DataType: id, Size: uint32(size)}
	}
	if v := decodeSymbol(table, sym("REAL", adsReal, 4), []byte{0, 0, 0xC0, 0x7F}); !v.Invalid || !v.noData {
		t.Errorf("NaN: %+v", v)
	}
	// an enumeration or alias without the table of types
	if v := decodeSymbol(table, sym("E_Unknown", 2, 2), []byte{5, 0}); v.Invalid || v.Num != 5 {
		t.Errorf("enumeration: %+v", v)
	}
	if v := decodeSymbol(table, sym("ST_Unknown", 65, 2), []byte{5, 0}); !v.Invalid || v.Str != "0500" {
		t.Errorf("structure: %+v", v)
	}
	if v := decodeDirect("WSTRING(2)", []byte{'h', 0, 'i', 0, 0, 0}); v.Str != "hi" || v.Invalid {
		t.Errorf("wstring: %+v", v)
	}
}

func TestBatches(t *testing.T) {
	items := make([]*item, 1201)
	for i := range items {
		items[i] = &item{size: 2}
	}
	items[700].size = sumBytes
	var sizes []int
	for _, b := range batches(items, func(it *item) int { return it.size }) {
		sizes = append(sizes, len(b))
	}
	if len(sizes) != 4 || sizes[0] != 500 || sizes[1] != 200 || sizes[2] != 1 || sizes[3] != 500 {
		t.Error(sizes)
	}
}

// Every key and statistic is in the README.
func TestDirectSizeLimit(t *testing.T) {
	for typ, ok := range map[string]bool{"STRING(65535)": true, "STRING(65536)": false, "WSTRING(40000)": false} {
		if _, err := newBinding(tagDoc(1, "16#4020:0", typ), 851); (err == nil) != ok {
			t.Errorf("%s: %v", typ, err)
		}
	}
}

func TestReadmeDocumentsEveryConfigKey(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(readme)
	src, err := os.ReadFile("config.go")
	if err != nil {
		t.Fatal(err)
	}
	keys := regexp.MustCompile(`(?:Num|Str|Bool|StrArr|portKey)\(doc, "(\w+)"|netID\("(\w+)"\)`).FindAllStringSubmatch(string(src), -1)
	if len(keys) < 10 {
		t.Fatal("keys not found", keys)
	}
	for _, m := range keys {
		if k := m[1] + m[2]; !strings.Contains(doc, "`"+k+"`") {
			t.Errorf("README.md has no `%s`", k)
		}
	}
	stats, _ := NewConnection(Config{}, nil).StatsDoc()
	for k := range stats {
		if !strings.Contains(doc, "`"+k+"`") {
			t.Errorf("README.md has no statistic `%s`", k)
		}
	}
}
