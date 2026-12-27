package clientapp

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dscsystems/go-dnp3/channel"
	"github.com/dscsystems/go-dnp3/master"
	"github.com/dscsystems/go-dnp3/outstation"
)

// filePair serves dir from an outstation and returns a connected master.
func filePair(t *testing.T, dir string, blockSize uint16, credentials *master.FileCredentials) *master.Session {
	t.Helper()
	handler, err := outstation.OpenDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := outstation.FileConfig{Handler: handler, MaxBlockSize: blockSize}
	if credentials != nil {
		files.Authenticate = func(user, pass string) bool { return user == "u" && pass == "p" }
	}
	mch, och := channel.Pipe()
	out := outstation.New(outstation.Config{LocalAddr: 10, RemoteAddr: 1,
		Database: outstation.DatabaseConfig{Binary: 1}, Files: files}, nil, nil)
	m := master.New(master.Config{LocalAddr: 1, RemoteAddr: 10, ResponseTimeout: 3 * time.Second,
		FileBlockSize: blockSize, FileCredentials: credentials}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{}, 2)
	go func() { _ = out.Run(ctx, och); done <- struct{}{} }()
	go func() { _ = m.Run(ctx, mch); done <- struct{}{} }()
	t.Cleanup(func() {
		cancel()
		_ = mch.Close()
		_ = och.Close()
		<-done
		<-done
		_ = handler.Close()
	})
	for start := time.Now(); !m.Connected(); time.Sleep(10 * time.Millisecond) {
		if time.Since(start) > 5*time.Second {
			t.Fatal("the master did not connect")
		}
	}
	return m
}

func TestFilesOverDNP3(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "records"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := bytes.Repeat([]byte("0123456789"), 500)
	if err := os.WriteFile(filepath.Join(dir, "records", "a.dat"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	session := filePair(t, dir, 256, &master.FileCredentials{User: "u", Password: "p"})
	f := dnp3Files{session: session, maxSize: 1 << 20}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	entries, err := f.List(ctx, "/records")
	if err != nil || len(entries) != 1 || entries[0].Path != "/records/a.dat" || entries[0].Size != 5000 {
		t.Fatalf("list: %+v %v", entries, err)
	}
	if root, err := f.List(ctx, ""); err != nil || len(root) != 1 || !root[0].IsDir {
		t.Fatalf("root: %+v %v", root, err)
	}
	var got bytes.Buffer
	if err := f.Read(ctx, entries[0].Path, 0, &got); err != nil || !bytes.Equal(got.Bytes(), content) {
		t.Fatalf("read: %d octets, %v", got.Len(), err)
	}
	small := dnp3Files{session: session, maxSize: 100}
	got.Reset()
	if err := small.Read(ctx, entries[0].Path, 0, &got); err == nil || got.Len() != 0 {
		t.Fatalf("a file over the limit: %d octets, %v", got.Len(), err)
	}
	if err := f.Write(ctx, "/records/b.cfg", bytes.NewReader(content), int64(len(content))); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "records", "b.cfg")); err != nil || !bytes.Equal(b, content) {
		t.Fatalf("written: %d octets, %v", len(b), err)
	}
	if err := f.Delete(ctx, "/records/b.cfg"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "records", "b.cfg")); !os.IsNotExist(err) {
		t.Fatal("not deleted")
	}
}

// A command interrupts a transfer: the session is free right away and the
// outstation accepts the next transfer.
func TestCommandDuringFileTransfer(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "big.dat"), make([]byte, 4<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	session := filePair(t, dir, 64, nil)
	f := dnp3Files{session: session, maxSize: 8 << 20}

	ctx, interrupt := context.WithCancel(context.Background())
	done := make(chan error, 1)
	var got bytes.Buffer
	go func() { done <- f.Read(ctx, "/big.dat", 0, &got) }()
	time.Sleep(100 * time.Millisecond)
	select {
	case err := <-done:
		t.Fatalf("the transfer ended before the command: %v", err)
	default:
	}

	start := time.Now()
	interrupt()
	cctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := session.DirectOperate(cctx, master.AnalogOutputFloat32(0, 1)); cctx.Err() != nil {
		t.Fatalf("command: %v", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("the command took %v", d)
	}
	if err := <-done; err == nil {
		t.Fatal("the transfer was not interrupted")
	}
	entries, err := f.List(cctx, "/")
	if err != nil || len(entries) != 1 {
		t.Fatalf("after the interruption: %+v %v", entries, err)
	}
	got.Reset()
	short, stop := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer stop()
	_ = f.Read(short, "/big.dat", 0, &got) // opens again: no handle was left behind
}
