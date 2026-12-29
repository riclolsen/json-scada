package mapping

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"telegraf-go/internal/config"

	"go.mongodb.org/mongo-driver/v2/bson"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// one second after the timestamp of the fixtures
var now = time.UnixMilli(1798503209000)

func connection(t *testing.T, options string) config.Connection {
	t.Helper()
	o, err := config.ParseOptions(options)
	if err != nil {
		t.Fatal(err)
	}
	return config.Connection{Number: 4101, Options: o}
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type goldenSample struct {
	Address, Tag, Type, ValueString string
	Value                           float64
	TimeMs                          int64
}

type golden struct {
	Samples []goldenSample
	Counts  map[string]int
}

func run(t *testing.T, c config.Connection, batch []byte) golden {
	t.Helper()
	metrics, err := DecodeBatch(batch)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Map(c, metrics, now)
	if err != nil {
		t.Fatal(err)
	}
	g := golden{Counts: res.Counts, Samples: []goldenSample{}}
	for _, s := range res.Samples {
		g.Samples = append(g.Samples, goldenSample{s.Address, s.Tag, s.Type, s.ValueString, s.Value, s.Time.UnixMilli()})
	}
	return g
}

// TestGolden pins the identity, type and value of every point: a change of a
// golden file renames or retypes points of running systems.
func TestGolden(t *testing.T) {
	files, _ := filepath.Glob("testdata/*.batch.json")
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".batch.json")
		t.Run(name, func(t *testing.T) {
			c := connection(t, string(read(t, "testdata/"+name+".options.json")))
			got, err := json.MarshalIndent(run(t, c, read(t, f)), "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, '\n')
			path := "testdata/" + name + ".golden.json"
			if *update {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if !bytes.Equal(got, read(t, path)) {
				t.Errorf("differs from %s:\n%s", path, got)
			}
		})
	}
}

// Reordering metrics, tags and fields gives the same result (maps already
// ignore the order of keys; this covers metrics and identity tags).
func TestOrderDoesNotMatter(t *testing.T) {
	o := `{"version":1,"mode":"external","mapping":{"namespace":"N","rules":[{"measurement":"m","identityTags":["b","a"],"fields":{"x":{},"y":{}}}]}}`
	one := `{"metrics":[{"name":"m","tags":{"a":"1","b":"2"},"fields":{"x":1,"y":2},"timestamp":1798503208000},{"name":"m","tags":{"b":"3","a":"1"},"fields":{"x":3},"timestamp":1798503208000}]}`
	two := `{"metrics":[{"timestamp":1798503208000,"fields":{"x":3},"tags":{"a":"1","b":"3"},"name":"m"},{"fields":{"y":2,"x":1},"name":"m","tags":{"b":"2","a":"1"},"timestamp":1798503208000}]}`
	a, b := run(t, connection(t, o), []byte(one)), run(t, connection(t, o), []byte(two))
	if !reflect.DeepEqual(a, b) {
		t.Errorf("%+v\n%+v", a, b)
	}
	if a.Samples[0].Address != "m/a=1/b=2/x" {
		t.Errorf("identity tags are not sorted: %s", a.Samples[0].Address)
	}
}

func TestSeparatorsCannotCollide(t *testing.T) {
	o := `{"version":1,"mode":"external","mapping":{"namespace":"N~x","rules":[{"measurement":"m","identityTags":["a","b"],"fields":{"f":{}}}]}}`
	batch := `{"metrics":[
	 {"name":"m","tags":{"a":"1/b=2","b":"3"},"fields":{"f":1},"timestamp":1798503208000},
	 {"name":"m","tags":{"a":"1","b":"2/b=3"},"fields":{"f":2},"timestamp":1798503208000}]}`
	g := run(t, connection(t, o), []byte(batch))
	if len(g.Samples) != 2 || g.Samples[0].Tag == g.Samples[1].Tag {
		t.Fatalf("collision: %+v", g.Samples)
	}
	if !strings.HasPrefix(g.Samples[0].Tag, "N%7Ex~m~") {
		t.Errorf("namespace not escaped: %s", g.Samples[0].Tag)
	}
}

func TestConflictAndTimeWindow(t *testing.T) {
	o := `{"version":1,"mode":"external","mapping":{"namespace":"N","rules":[{"measurement":"m","fields":{"f":{}}}]}}`
	m := func(v string, ts string) string {
		return `{"name":"m","tags":{},"fields":{"f":` + v + `},"timestamp":` + ts + `}`
	}
	// limits: 60 s ahead and 60 s of age, both accepted on the boundary
	for ts, reason := range map[string]string{
		"1798503269000": "", "1798503269001": Future,
		"1798503149000": "", "1798503148999": Expired,
	} {
		g := run(t, connection(t, o), []byte(`{"metrics":[`+m("1", ts)+`]}`))
		if (reason == "") != (len(g.Samples) == 1) || (reason != "" && g.Counts[reason] != 1) {
			t.Errorf("%s: %+v", ts, g)
		}
	}
	g := run(t, connection(t, o), []byte(`{"metrics":[`+m("1", "1798503208000")+`,`+m("2", "1798503208000")+`]}`))
	if g.Counts[Conflict] != 1 || g.Samples[0].Value != 1 {
		t.Errorf("first value of equal times must stay: %+v", g)
	}
}

func TestRoute(t *testing.T) {
	managed := connection(t, `{"version":1,"mode":"managed","input":{"plugin":"mem","intervalMs":10000},"mapping":{"namespace":"N"}}`)
	external := connection(t, string(read(t, "testdata/external_agents.options.json")))
	m := func(tags map[string]string) []Metric {
		return []Metric{{Name: "mem", Tags: tags, Timestamp: now.UnixMilli()}}
	}
	for _, tags := range []map[string]string{{}, {"js_connection": "4102"}} {
		if _, err := Map(managed, m(tags), now); !errors.Is(err, ErrRoute) {
			t.Errorf("%v: %v", tags, err)
		}
	}
	if _, err := Map(external, m(map[string]string{"js_connection": "4101"}), now); !errors.Is(err, ErrReservedTag) {
		t.Errorf("reserved tag: %v", err)
	}
}

func TestDecodeRejects(t *testing.T) {
	ok := `{"name":"m","tags":{},"fields":{},"timestamp":1798503208000}`
	for name, body := range map[string]string{
		"not json":      `mem used=1`,
		"no metrics":    `{}`,
		"empty":         `{"metrics":[]}`,
		"single metric": ok,
		"trailing":      `{"metrics":[` + ok + `]}{}`,
		"unknown key":   `{"metrics":[` + ok + `],"x":1}`,
		"no name":       `{"metrics":[{"tags":{},"fields":{},"timestamp":1798503208000}]}`,
		"no fields":     `{"metrics":[{"name":"m","tags":{},"timestamp":1798503208000}]}`,
		"seconds":       `{"metrics":[{"name":"m","fields":{},"timestamp":1798503208}]}`,
		"nanoseconds":   `{"metrics":[{"name":"m","fields":{},"timestamp":1798503208000000000}]}`,
		"fraction":      `{"metrics":[{"name":"m","fields":{},"timestamp":1798503208000.5}]}`,
		"text time":     `{"metrics":[{"name":"m","fields":{},"timestamp":"2026-12-28T00:00:00Z"}]}`,
		"number tag":    `{"metrics":[{"name":"m","tags":{"a":1},"fields":{},"timestamp":1798503208000}]}`,
		"null tag":      `{"metrics":[{"name":"m","tags":{"a":null},"fields":{},"timestamp":1798503208000}]}`,
		"101 metrics":   `{"metrics":[` + strings.Repeat(ok+",", 100) + ok + `]}`,
		"too large":     `{"metrics":[` + ok + `]}` + strings.Repeat(" ", MaxBytes),
	} {
		if _, err := DecodeBatch([]byte(body)); !errors.Is(err, ErrEnvelope) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A source time would make every sample an SOE record in the data processors.
func TestSourceDataUpdate(t *testing.T) {
	collected, received := now.Add(-time.Second).UTC(), now.UTC()
	got := Sample{Value: 1, ValueString: "true", Time: collected}.SourceDataUpdate(4101, 1798503000000, received).BSON()
	want := bson.M{
		"valueAtSource": 1.0, "valueStringAtSource": "true",
		"asduAtSource": "", "causeOfTransmissionAtSource": "",
		"timeTagAtSource": nil, "timeTagAtSourceOk": false, "timeTag": received,
		"notTopicalAtSource": false, "invalidAtSource": false, "overflowAtSource": false,
		"blockedAtSource": false, "substitutedAtSource": false, "transientAtSource": false,
		"originator": "TELEGRAF|4101", "collectorTimeTag": collected, "ownerGeneration": 1798503000000.0,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%v", got)
	}
}

func FuzzDecodeAndMap(f *testing.F) {
	files, _ := filepath.Glob("testdata/*.batch.json")
	for _, name := range files {
		b, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	o, err := config.ParseOptions(`{"version":1,"mode":"external","mapping":{"namespace":"N","rules":[
	 {"measurement":"mem","identityTags":["host"],"fields":{"*":{},"used_percent":{"type":"digital","trueValues":[1]}}}]}}`)
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		metrics, err := DecodeBatch(data)
		if err != nil {
			return
		}
		res, err := Map(config.Connection{Number: 1, Options: o}, metrics, now)
		if err != nil {
			return
		}
		for i := 1; i < len(res.Samples); i++ {
			if res.Samples[i].Address <= res.Samples[i-1].Address {
				t.Fatalf("addresses not unique and sorted")
			}
		}
	})
}
