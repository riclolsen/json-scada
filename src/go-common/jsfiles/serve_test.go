package jsfiles

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func testShelf(t *testing.T, s ServeSettings) *Shelf {
	t.Helper()
	t.Setenv(InboxEnvVar, t.TempDir())
	sh, err := NewShelf(nil, "DNP3_SERVER", 7, "srv", s)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sh.Close)
	return sh
}

func TestServedName(t *testing.T) {
	for in, want := range map[string]string{
		"a.cfg": "a.cfg", "/a.cfg": "a.cfg", "\\a.cfg": "a.cfg", "./a.cfg": "a.cfg",
		"": "", "/": "", "..": "", "../a": "", "d/a": "", "a\x00": "", "c:a": "", "a*": "",
		strings.Repeat("x", 201): "",
	} {
		got, ok := ServedName(in)
		if got != want || ok != (want != "") {
			t.Errorf("ServedName(%q) = %q, %v", in, got, ok)
		}
	}
}

func TestUploadRules(t *testing.T) {
	off := testShelf(t, ServeSettings{MaxFileSize: 100, QuotaBytes: 100, QuotaFiles: 5})
	if _, err := off.Create("a.cfg", 1); !errors.Is(err, ErrDenied) {
		t.Fatalf("uploads are off: %v", err)
	}
	s := testShelf(t, ServeSettings{AllowUpload: true, MaxFileSize: 10, QuotaBytes: 25, QuotaFiles: 3,
		UploadPatterns: []string{"*.cfg"}})
	for _, bad := range []string{"a.exe", "../a.cfg", "d/a.cfg", ""} {
		if _, err := s.Create(bad, 1); !errors.Is(err, ErrDenied) {
			t.Errorf("Create(%q): %v", bad, err)
		}
	}
	if _, err := s.Create("big.cfg", 11); err == nil {
		t.Fatal("a file declared larger than the limit")
	}
	// larger than declared
	u, err := s.Create("liar.cfg", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(u, "01234567890"); err == nil {
		t.Fatal("wrote past the limit")
	}
	if u.Close() == nil || len(s.complete) != 0 || len(s.open) != 0 {
		t.Fatal("a failed upload was kept")
	}
	// quota of files and bytes
	for _, n := range []string{"1.cfg", "2.cfg"} {
		u, err := s.Create(n, 10)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(u, "0123456789")
		if err := u.Close(); err != nil {
			t.Fatal(err)
		}
	}
	u, err = s.Create("3.cfg", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(u, "012345"); !errors.Is(err, ErrQuota) {
		t.Fatalf("past the quota: %v", err)
	}
	u.Abort()
	last, _ := s.Create("4.cfg", 1)
	if _, err := s.Create("5.cfg", 1); !errors.Is(err, ErrQuota) {
		t.Fatalf("too many files: %v", err)
	}
	last.Abort()
	if err := s.Remove("1.cfg"); !errors.Is(err, ErrDenied) {
		t.Fatalf("remote delete is off: %v", err)
	}
}

func TestDiscardFailedUpload(t *testing.T) {
	s := testShelf(t, ServeSettings{AllowUpload: true, MaxFileSize: 10, QuotaBytes: 100, QuotaFiles: 5})
	s.Hold = time.Hour
	u, err := s.Create("a.cfg", 0)
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(u, "half")
	u.Close()
	if err := s.storeUploads(context.Background()); err != nil || len(s.complete) != 1 {
		t.Fatalf("stored before the hold ended: %v", err)
	}
	if !s.Discard("/a.cfg") || s.Discard("a.cfg") || len(s.complete) != 0 {
		t.Fatal("not discarded once")
	}
}

func TestShelfPublishAndReceive(t *testing.T) {
	db := testDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s := testShelf(t, ServeSettings{AllowUpload: true, AllowRemoteDelete: true, Group1: "G",
		MaxFileSize: 1000, QuotaBytes: 1000, QuotaFiles: 10})
	s.db = db

	records := db.Collection(RecordsCollection)
	add := func(name, content string, publishedTo int) bson.ObjectID {
		fileID, err := s.bucket().UploadFromStream(ctx, name, strings.NewReader(content))
		if err != nil {
			t.Fatal(err)
		}
		id := bson.NewObjectID()
		if _, err := records.InsertOne(ctx, bson.M{"_id": id, "name": name, "status": "stored",
			"fileId": fileID, "publishedTo": bson.A{publishedTo}, "createdAt": time.Now()}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	first := add("a.dat", "one", 7)
	add("a.dat", "two", 7)
	add("other.dat", "for another connection", 8)
	if err := s.step(ctx); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		f, err := s.Open(name)
		if err != nil {
			return "error"
		}
		defer f.Close()
		b, _ := io.ReadAll(f)
		return string(b)
	}
	if len(s.Files()) != 2 || read("a.dat") != "one" || read("a_2.dat") != "two" || read("other.dat") != "error" {
		t.Fatalf("published: %d files, %q %q", len(s.Files()), read("a.dat"), read("a_2.dat"))
	}
	if _, err := s.Create("a.dat", 1); !errors.Is(err, ErrExists) {
		t.Fatalf("upload over a published file: %v", err)
	}

	// a client removes the publication, never the stored file
	if err := s.Remove("a.dat"); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("a.dat"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("removed twice: %v", err)
	}
	if err := s.step(ctx); err != nil {
		t.Fatal(err)
	}
	var doc bson.M
	if err := records.FindOne(ctx, bson.M{"_id": first}).Decode(&doc); err != nil ||
		doc["status"] != "stored" || len(doc["publishedTo"].(bson.A)) != 0 {
		t.Fatalf("after removal: %v %v", doc, err)
	}
	if len(s.Files()) != 1 {
		t.Fatalf("still served: %d", len(s.Files()))
	}

	for _, name := range []string{"r.cfg", "r.dat"} {
		u, err := s.Create(name, 0)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(u, "content of "+name)
		if err := u.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.step(ctx); err != nil {
		t.Fatal(err)
	}
	cur, err := records.Find(ctx, bson.M{"direction": "received"})
	if err != nil {
		t.Fatal(err)
	}
	var got []bson.M
	if err := cur.All(ctx, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0]["status"] != "quarantine" || got[0]["group1"] != "G" ||
		got[0]["recordKey"] != got[1]["recordKey"] {
		t.Fatalf("received: %v", got)
	}
	// an upload is not offered back before a person decides
	if len(s.Files()) != 1 || s.usedFiles != 2 {
		t.Fatalf("after upload: %d served, %d used", len(s.Files()), s.usedFiles)
	}
}
