package jsfiles

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// testConfig describes two analog and one digital channel over three samples.
func testConfig(format string) string {
	return strings.Join([]string{"SUB,REC,1999", "3,2A,1D",
		"1,IA,A,,A,1,0,0,-32767,32767,1,1,P", "2,IB,B,,A,1,0,0,-32767,32767,1,1,P", "1,TRIP,,,0",
		"50", "1", "4000,3", "27/12/2026,10:00:00.000000", "27/12/2026,10:00:00.000000",
		format, "1"}, "\r\n") + "\r\n"
}

const testASCII = "1,0,1,2,0\r\n2,250,3,4,1\r\n3,500,5,6,1\r\n"

func TestParseConfig(t *testing.T) {
	l, ok := parseConfig([]byte(testConfig("BINARY")))
	// 3 samples of 4+4 octets of number and time, 2*2 analog and 2 digital
	if !ok || l.analog != 2 || l.digital != 1 || l.samples != 3 || l.dataSize() != 3*14 {
		t.Fatalf("layout %+v ok %v size %d", l, ok, l.dataSize())
	}
	if l, ok := parseConfig([]byte(testConfig("ascii"))); !ok || !l.holds([]byte(testASCII)) || l.holds([]byte("1,0\r\n")) {
		t.Fatalf("ascii layout %+v ok %v", l, ok)
	}
	for _, other := range []string{"", "a,b\r\nc\r\n", testASCII, "Fault record,see the notes\r\nof the day\r\n",
		strings.Replace(testConfig("ASCII"), "3,2A,1D", "9,2A,1D", 1),
		strings.Replace(testConfig("ASCII"), "ASCII", "TEXT", 1)} {
		if _, ok := parseConfig([]byte(other)); ok {
			t.Errorf("taken for a configuration: %q", other)
		}
	}
}

func TestPairRecordsByContent(t *testing.T) {
	binary := strings.Repeat("x", 3*14)
	r := newRig(t, Settings{Enabled: true, MaxFileSize: 1 << 20}, map[string]string{
		// two records of the same layout, told apart by their address
		"1/100-1": testConfig("ASCII"), "1/100-2": testASCII, "1/100-3": "notes of the record",
		"1/200-1": testConfig("ASCII"), "1/200-2": testASCII,
		"1/300-7": testConfig("BINARY"), "1/300-8": binary,
		// the data under another address may be of another record
		"1/700-1": testConfig("BINARY"), "1/701-1": binary,
		// two data files could be meant: none is taken
		"2/400-1": testConfig("ASCII"), "2/500-1": testASCII, "2/600-1": testASCII,
		// files with extensions are left as they are
		"3/a.txt": testConfig("ASCII"), "3/b.txt": testASCII,
	})
	r.start()
	retrieve := func(paths ...string) {
		t.Helper()
		a := bson.A{}
		for _, p := range paths {
			a = append(a, p)
		}
		if res := r.finished(r.request("retrieve", bson.M{"paths": a})); res["status"] != "done" {
			t.Fatalf("request %v", res)
		}
	}
	// the data file arrives in a later request than its configuration
	retrieve("1/100-1", "1/100-3", "1/200-2", "1/300-7", "1/701-1")
	retrieve("1/100-2", "1/200-1", "1/300-8", "1/700-1", "2/400-1", "2/500-1", "2/600-1", "3/a.txt", "3/b.txt")

	got := map[string]bson.M{}
	for _, d := range r.records(bson.M{}) {
		got[d["sourcePath"].(string)] = d
	}
	name := func(p string) any { return got[p]["name"] }
	for _, pair := range [][2]string{{"1/100-1", "1/100-2"}, {"1/200-1", "1/200-2"}, {"1/300-7", "1/300-8"}} {
		cfg, dat := pair[0], pair[1]
		if got[cfg]["recordKey"] != got[dat]["recordKey"] {
			t.Errorf("%s and %s are not one record", cfg, dat)
		}
		if name(cfg) != cfg[2:]+".cfg" || name(dat) != dat[2:]+".dat" {
			t.Errorf("names %v and %v", name(cfg), name(dat))
		}
	}
	if got["1/100-1"]["recordKey"] == got["1/200-1"]["recordKey"] {
		t.Error("two records are one")
	}
	for p, want := range map[string]string{"1/100-3": "100-3", "2/500-1": "500-1", "2/600-1": "600-1",
		"1/701-1": "701-1", "3/a.txt": "a.txt", "3/b.txt": "b.txt"} {
		if name(p) != want {
			t.Errorf("%s was renamed %v", p, name(p))
		}
	}
}
