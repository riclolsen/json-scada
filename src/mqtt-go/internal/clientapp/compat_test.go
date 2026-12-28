/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"testing"
)

type compatValue struct {
	Addr, Str, JSON, Type, Asdu, Error string
	Num                                float64
}

func (w compatValue) equal(addr string, j any) bool {
	var v Value
	v.setJSON(j)
	return w == compatValue{Addr: addr, Str: v.Str, JSON: v.JSON, Type: v.Type, Asdu: jsonType(j), Num: v.Num}
}

// differs are the paths whose result is another one on purpose (README.md,
// "JSONPath"): nil when the path is refused, else the values as JSON.
var differs = map[string][]string{
	// a name alone in a filter asks for its presence (RFC 9535), not for its truth
	"$.sensors[?(@.ok)].id":  {`["s1","s2"]`},
	"$.sensors[?(!@.ok)].id": {`["s3"]`},
	// always an array, also for one match in the root
	"$..a-b": {`[7]`},
	// each property once
	"$.sensors[*].*~": {`["s1","s2","s3"]`, `[1,2.5,30]`, `["C","V","C"]`, `[true,false]`},
	// JavaScript, and operators that only JSONPath-Plus has
	"$.sensors[(@.length-1)].v":            nil,
	"$.sensors[?(@.id.match(/s[12]/))].id": nil,
	"$.nested.a^":                          nil,
	"$.nested.*@number()":                  nil,
}

// TestCompat compares with the results of src/mqtt-sparkplug (testdata/compat.mjs).
func TestCompat(t *testing.T) {
	data, err := os.ReadFile("testdata/compat.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Parse []struct {
			Text, Hex string
			Want      compatValue
		}
		Paths []struct {
			Payload, Path string
			Want          []compatValue
		}
	}
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	for _, p := range c.Parse {
		b, _ := hex.DecodeString(p.Hex)
		if got := parsePayload(b); !p.Want.equal("x", got) {
			t.Errorf("payload %q: got %s, want %+v", p.Text, stringify(got), p.Want)
		}
	}
	for _, p := range c.Paths {
		f, err := ParseTopicFilter("t/x/" + p.Path)
		if want, ok := differs[p.Path]; ok {
			if (want == nil) != (err != nil) {
				t.Errorf("%s: error %v", p.Path, err)
			}
			var got []string
			if err == nil {
				for _, m := range f.find(parsePayload([]byte(p.Payload))) {
					got = append(got, stringify(m.value))
				}
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s: got %v", p.Path, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", p.Path, err)
			continue
		}
		got := slices.DeleteFunc(f.find(parsePayload([]byte(p.Payload))), func(m match) bool { return m.address == "/dot.key" })
		ok := len(got) == len(p.Want)
		for i := 0; ok && i < len(got); i++ {
			ok = p.Want[i].equal("t/x"+got[i].address, got[i].value)
		}
		if !ok {
			t.Errorf("%s:", p.Path)
			for _, g := range got {
				t.Logf("  got  %s = %s", g.address, stringify(g.value))
			}
			for _, w := range p.Want {
				t.Logf("  want %s = %s", w.Addr, w.JSON)
			}
		}
	}
}
