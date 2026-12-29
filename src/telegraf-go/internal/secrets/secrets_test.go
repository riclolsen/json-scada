package secrets

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secrets.json")
	write := func(text string, mode os.FileMode) {
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"a":"s3cret"}`, 0o600)
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := f.Get("a"); err != nil || v != "s3cret" {
		t.Errorf("a = %q, %v", v, err)
	}
	if _, err := f.Get("b"); err == nil {
		t.Error("a missing name was found")
	}
	write(`{"a":"s3cret2"}`, 0o600)
	if g, _ := Load(path); g.Sum == f.Sum {
		t.Error("a change kept the sum")
	}
	write(`{"a":s3cret}`, 0o600)
	if _, err := Load(path); err == nil || strings.Contains(err.Error(), "s3") {
		t.Errorf("invalid JSON: %v", err)
	}
	if runtime.GOOS != "windows" {
		write(`{}`, 0o640)
		if _, err := Load(path); err == nil {
			t.Error("a file the group reads was used")
		}
	}
	for _, p := range []string{"", "secrets.json"} {
		if _, err := Load(p); err == nil {
			t.Errorf("path %q was used", p)
		}
	}
}

func TestMongoDBURI(t *testing.T) {
	const manager = "mongodb://json_scada:x@a:1,b:2/json_scada?replicaSet=rs1"
	got, err := MongoDBURI("mongodb://mon:p%40ss@127.0.0.1:27017/?authSource=admin", manager)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"p@ss", "p%40ss"} {
		if !slices.Contains(got, want) {
			t.Errorf("%q is not redacted: %v", want, got)
		}
	}
	if _, err := MongoDBURI("mongodb://127.0.0.1:27017", manager); err != nil {
		t.Error(err)
	}
	for _, v := range []string{
		"http://mon:pw@h", "127.0.0.1:27017", "mongodb://", "mongodb://mon:pw@[h:1",
		"mongodb://mon:p w@h", "mongodb://mon:${HOME}@h", `mongodb://mon:p"@h`,
		"mongodb://json_scada:pw@h:27017",
	} {
		if _, err := MongoDBURI(v, manager); err == nil || strings.Contains(err.Error(), "pw@") {
			t.Errorf("%s: %v", v, err)
		}
	}
}

func TestSNMP(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secrets.json")
	load := func(text string) File {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	f := load(`{"v3":{"agent":"udp://10.0.0.1:161","version":3,"secName":"m","authProtocol":"SHA","authPassword":"authpass123"},"text":"x"}`)
	a, err := f.SNMP("v3")
	if err != nil || a.Level() != "authNoPriv" {
		t.Errorf("%+v, %v", a, err)
	}
	for _, name := range []string{"text", "missing"} {
		if _, err := f.SNMP(name); err == nil {
			t.Errorf("%s was used as an agent", name)
		}
	}
	if _, err := f.Get("v3"); err == nil {
		t.Error("an object was used as a text")
	}
	for _, bad := range []string{
		`{"agent":"10.0.0.1:161","version":2,"community":"hidden1"}`,
		`{"agent":"udp://10.0.0.1:161","version":1,"community":"hidden1"}`,
		`{"agent":"udp://10.0.0.1:161","version":2,"community":"hidden1$X"}`,
		`{"agent":"udp://10.0.0.1:161","version":2,"community":"hidden1","secName":"m"}`,
		`{"agent":"udp://10.0.0.1:161","version":3,"secName":"m","privProtocol":"AES","privPassword":"hidden1"}`,
		`{"agent":"udp://10.0.0.1:161","version":3,"secName":"m","authProtocol":"ROT13","authPassword":"hidden1"}`,
		`{"agent":"udp://10.0.0.1:161","version":2,"community":"hidden1","extra":true}`,
	} {
		_, err := load(`{"a":` + bad + `}`).SNMP("a")
		if err == nil || strings.Contains(err.Error(), "hidden1") {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secrets.json")
	text := `{"ok":{"value":"p$w\"1"},"dsn":{"value":"postgres://u:p%40s@h/db"},"kv":{"value":"Server=h;Password=abc;"},
		"text":"plain","more":{"value":"a","agent":"b"},"empty":{"value":""},"line":{"value":"a\nb"},
		"self":{"value":"mongodb://json_scada:pw@h/"}}`
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	const manager = "mongodb://json_scada:x@a:1/json_scada"
	for name, want := range map[string][]string{"ok": {`p$w"1`}, "dsn": {"p%40s", "p@s"}, "kv": {"abc"}} {
		v, redact, err := f.Value(name, manager)
		if err != nil || !slices.Contains(redact, v) {
			t.Errorf("%s: %q, %v", name, v, err)
		}
		for _, w := range want {
			if !slices.Contains(redact, w) {
				t.Errorf("%s: %q is not redacted: %v", name, w, redact)
			}
		}
	}
	for _, name := range []string{"text", "more", "empty", "line", "self", "none"} {
		if v, _, err := f.Value(name, manager); err == nil || v != "" || strings.Contains(err.Error(), "pw") {
			t.Errorf("%s: %q, %v", name, v, err)
		}
	}
}
