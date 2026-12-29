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
