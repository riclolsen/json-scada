/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The driver against the servers of the OT Fabric interoperability suite
// (https://github.com/otfabric/ads-interop), which are other implementations of
// ADS than the library of the driver. interop.sh starts them and runs these
// tests; without ADS_INTEROP_HOST they are skipped.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type expect struct {
	name string
	num  float64
	text string // "" is not compared
}

// The values of the fixtures of the suite.
var interopFixtures = map[string][]expect{
	"baseline": {
		{"Main.bool1", 1, "true"}, {"Main.byte1", 165, "165"}, {"Main.sint1", -5, "-5"}, {"Main.int1", -12345, "-12345"},
		{"Main.uint1", 54321, "54321"}, {"Main.dint1", -123456789, "-123456789"}, {"Main.udint1", 4000000000, "4000000000"},
		{"Main.lint1", -9007199254740991, "-9007199254740991"}, {"Main.real1", 1.5, "1.5"},
		{"Main.lreal1", 3.141592653589793, "3.141592653589793"}, {"Main.string1", 0, "Hello ADS"},
		{"Main.wstring1", 0, "Grüße €"}, {"Main.array1", 0, "[1,-2,300,-400,32767]"},
		{"Main.struct1", 0, `{"count":77,"flag":true,"ratio":-0.25}`}, {"Main.enum1", 3, "Green"},
		{"Main.alias1", 1234, "1234"}, {"Main.scratchDint", 0, "0"}, {"Main.watched", 10, "10"},
	},
	"types": {
		{"Types.bool", 0, "false"}, {"Types.byte", 0, "0"}, {"Types.word", 0, "0"}, {"Types.dword", 0, "0"},
		{"Types.lword", 0, "0"}, {"Types.sint", -128, "-128"}, {"Types.usint", 0, "0"}, {"Types.int", -32768, "-32768"},
		{"Types.uint", 0, "0"}, {"Types.dint", -2147483648, "-2147483648"}, {"Types.udint", 0, "0"},
		{"Types.lint", -9223372036854775808, "-9223372036854775808"}, {"Types.ulint", 0, "0"},
		{"Types.real", 1e-45, "1e-45"}, {"Types.lreal", 5e-324, "5e-324"}, {"Types.string", 0, ""}, {"Types.wstring", 0, ""},
		{"Types.time", 0, "0s"}, {"Types.date", 0, "1970-01-01T00:00:00Z"}, {"Types.tod", 0, "00:00:00"},
		{"Types.dt", 0, "1970-01-01T00:00:00Z"}, {"Types.ltime", 0, "0s"}, {"Types.ldate", 0, "1970-01-01T00:00:00Z"},
		{"Types.ltod", 0, "00:00:00"}, {"Types.ldt", 0, "1970-01-01T00:00:00Z"}, {"Types.enum", -1, "Low"},
		{"Types.negative", 0, "[-1,0,1]"}, {"Types.grid", 0, "[[1,2,3],[4,5,6]]"},
		{"Types.outer", 0, ""}, {"Types.inners", 0, `[{"large":-1,"small":1},{"large":-2,"small":2}]`},
		{"TwinCAT_SystemInfoVarList._AppInfo.OnlineChangeCnt", 0, "0"},
	},
}

func TestInterop(t *testing.T) {
	host := os.Getenv("ADS_INTEROP_HOST")
	if host == "" {
		t.Skip("ADS_INTEROP_HOST is not set: run interop.sh")
	}
	fixture := os.Getenv("ADS_INTEROP_FIXTURE")
	// direct reads the memory by index group and offset, else the symbols;
	// types: the server has a table of types.
	direct, types := os.Getenv("ADS_INTEROP_DIRECT") != "", os.Getenv("ADS_INTEROP_TYPES") != ""
	want := interopFixtures[fixture]
	if want == nil {
		t.Fatalf("unknown fixture %q", fixture)
	}
	var docs []bson.M
	if direct {
		// The symbols of a fixture are in index group 0x4020 without gaps.
		offset := 0
		sized := []string{"BOOL", "BYTE", "SINT", "INT", "UINT", "DINT", "UDINT", "LINT", "REAL", "LREAL", "STRING(80)", "WSTRING(20)"}
		want = want[:len(sized)]
		for i, typ := range sized {
			docs = append(docs, tagDoc(float64(i+1), fmt.Sprintf("16#4020:%d", offset), typ))
			n, err := sizeOf(typ)
			if err != nil {
				t.Fatal(err)
			}
			offset += n
		}
	} else {
		for i, w := range want {
			docs = append(docs, tagDoc(float64(i+1), w.name, ""))
		}
	}
	db := newFakeDB(docs...)
	c := newDriver(t, db, bson.M{"ipAddresses": bson.A{host}, "amsNetId": "192.0.2.10.1.1", "amsPort": 25000.0,
		"localAmsNetId": os.Getenv("ADS_INTEROP_LOCAL_NETID"), "timeoutMs": 5000.0, "commandsEnabled": true,
		// subscriptions for all that a server takes them for; the rest is polled
		"useNotifications": true, "useSumCommands": os.Getenv("ADS_INTEROP_MODE") != "single"})
	store := newFakeStore()
	c.Commands = store
	c.Start()
	t.Cleanup(func() { // before the connection stops and forgets its runtimes
		if t.Failed() {
			s, _ := c.StatsDoc()
			t.Log("statistics: ", s)
		}
	})
	eventually(t, "all tags", func() bool {
		for i := range want {
			if db.value(float64(i+1)) == nil || !online(c)() {
				return false
			}
		}
		return true
	})
	if t.Failed() {
		t.Fatal(c.StatsDoc())
	}
	// "auto" is a server without the sum commands: the driver changes by itself.
	mode := os.Getenv("ADS_INTEROP_MODE")
	if got := stat(c, "singleRequests"); got != (mode != "grouped") {
		t.Errorf("mode %s: singleRequests %v", mode, got)
	}
	// the change costs no unanswered request
	if got := stat(c, "timeouts"); mode == "auto" && got != int64(0) {
		t.Errorf("timeouts: %v", got)
	}
	for i, w := range want {
		v := db.value(float64(i + 1))
		text, _ := v["valueStringAtSource"].(string)
		ok := v["invalidAtSource"] == false && v["valueAtSource"] == w.num && (w.text == "" || text == w.text)
		if w.name == "Types.outer" {
			// integers past 2^53 keep their digits
			ok = v["invalidAtSource"] == false && json.Valid([]byte(text)) && strings.Contains(text, "9007199254740993")
		}
		if (w.name == "Types.string" || w.name == "Types.wstring") && text != "" {
			ok = false
		}
		if !types && !direct {
			// Without the types, enumerations are numbers and structures and
			// arrays are not read.
			switch w.name {
			case "Main.array1", "Main.struct1", "Types.negative", "Types.grid", "Types.outer", "Types.inners":
				ok = v["invalidAtSource"] == true
			case "Main.enum1", "Types.enum":
				ok = v["invalidAtSource"] == false && v["valueAtSource"] == w.num
			}
		}
		if !ok {
			t.Errorf("%s (%v): value %v %q invalid %v, want %v %q", w.name, v["asduAtSource"], v["valueAtSource"], text,
				v["invalidAtSource"], w.num, w.text)
		}
	}

	// Commands, by name or by address: the value is read back into its tag.
	// Not every server takes writes by address.
	if fixture == "baseline" && (!direct || os.Getenv("ADS_INTEROP_WRITE_RAW") != "") {
		tagOf := func(name string) float64 {
			for i, w := range want {
				if w.name == name {
					return float64(i + 1)
				}
			}
			t.Fatalf("no tag %s", name)
			return 0
		}
		commands := []struct {
			name  string
			value any
		}{{"Main.int1", 4321.0}, {"Main.bool1", 0.0}, {"Main.real1", 2.5}, {"Main.string1", "from JSON-SCADA"}}
		if !direct {
			commands = append(commands, struct {
				name  string
				value any
			}{"Main.scratchDint", -77.0})
		}
		for _, cmd := range commands {
			id := tagOf(cmd.name)
			addr := docs[int(id)-1]["protocolSourceObjectAddress"].(string)
			doc := commandDoc(addr, cmd.value)
			if direct {
				doc["protocolSourceASDU"] = docs[int(id)-1]["protocolSourceASDU"]
			}
			o := run(c, store, doc)
			if o != (outcome{true, "OK"}) {
				t.Errorf("command %s (%s): %+v", cmd.name, addr, o)
				continue
			}
			eventually(t, "command read back "+cmd.name, func() bool {
				if s, ok := cmd.value.(string); ok {
					return db.text(id, s)
				}
				return db.is(id, cmd.value.(float64))
			})
		}
	}

	t.Logf("subscriptions: runtimes %v, samples %v, lastError %q", stat(c, "runtimes"), stat(c, "samples"), stat(c, "lastError"))

	// A value that another client writes reaches the tag.
	writer := os.Getenv("ADS_INTEROP_WRITE")
	if writer == "" || direct || fixture != "baseline" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "sh", "-c", writer+" --symbol Main.watched --data 3930").CombinedOutput()
	if err != nil || !strings.Contains(string(out), `"ok":true`) {
		t.Logf("the suite's client could not write: %v %s", err, out)
		t.SkipNow()
	}
	for i, w := range want {
		if w.name == "Main.watched" {
			eventually(t, "written value", func() bool { return db.is(float64(i+1), 12345) })
		}
	}
}
