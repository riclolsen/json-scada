package main

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dscsystems/go-iec61850/client"
	"github.com/dscsystems/go-iec61850/mms"
	"github.com/dscsystems/go-iec61850/model"
	"github.com/dscsystems/go-iec61850/server"
)

func TestFileEntry(t *testing.T) {
	for _, c := range []struct {
		dir, name string
		size      uint32
		path      string
		isDir     bool
	}{
		{"", "a.cfg", 1, "a.cfg", false},
		{"/COMTRADE", "a.cfg", 1, "/COMTRADE/a.cfg", false},
		{"/COMTRADE/", `\COMTRADE\a.cfg`, 1, "/COMTRADE/a.cfg", false},
		{"COMTRADE", "COMTRADE/a.cfg", 1, "COMTRADE/a.cfg", false},
		{"", `LD0\`, 0, "LD0", true},
		{"", "COMTRADE", 0, "COMTRADE", true},
		{"", "empty.txt", 0, "empty.txt", false},
	} {
		e, ok := fileEntry(c.dir, mms.FileEntry{Name: c.name, Size: c.size})
		if !ok || e.Path != c.path || e.IsDir != c.isDir {
			t.Errorf("fileEntry(%q, %q) = %q %v", c.dir, c.name, e.Path, e.IsDir)
		}
	}
	if _, ok := fileEntry("", mms.FileEntry{Name: ".."}); ok {
		t.Error(`".." accepted`)
	}
}

// The file services against the library's own server.
func TestFileServicesLoopback(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "COMTRADE"), 0o700); err != nil {
		t.Fatal(err)
	}
	content := strings.Repeat("0123456789", 5000) // several reads
	if err := os.WriteFile(filepath.Join(dir, "COMTRADE", "r.dat"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := server.DirFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := server.New(&model.Model{Name: "IED"}, server.WithFileStore(store))
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go srv.Serve(l)
	defer srv.Close()

	cli, err := client.Dial(ctx, l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	conn := &Iec61850Connection{Cli: cli}
	f := mmsFiles{conn}

	entries, err := f.List(ctx, "/COMTRADE")
	if err != nil || len(entries) != 1 || entries[0].Path != "/COMTRADE/r.dat" || entries[0].Size != int64(len(content)) {
		t.Fatalf("list: %v %+v", err, entries)
	}
	var got bytes.Buffer
	if err := f.Read(ctx, entries[0].Path, 0, &got); err != nil || got.String() != content {
		t.Fatalf("read: %v, %d bytes", err, got.Len())
	}
	if err := f.Write(ctx, "/COMTRADE/sent.cfg", strings.NewReader("cfg"), 3); err != nil {
		t.Fatalf("write: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "COMTRADE", "sent.cfg")); string(b) != "cfg" {
		t.Fatalf("written %q", b)
	}
	if err := f.Delete(ctx, entries[0].Path); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "COMTRADE", "r.dat")); !os.IsNotExist(err) {
		t.Fatal("not deleted")
	}
}
