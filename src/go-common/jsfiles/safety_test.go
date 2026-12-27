package jsfiles

// What must never happen: a file lost on the device or on the way to the
// database, one deleted or served that should not be.

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func (r *rig) hasFile(p string) bool {
	r.dev.mu.Lock()
	defer r.dev.mu.Unlock()
	_, ok := r.dev.files[p]
	return ok
}

func (r *rig) setFile(p, content string) {
	r.dev.mu.Lock()
	defer r.dev.mu.Unlock()
	r.dev.files[p] = content
}

func (r *rig) waitBaseline(dir string) {
	r.t.Helper()
	r.wait("the baseline", func() bool {
		var d bson.M
		r.db.Collection("protocolConnections").FindOne(context.Background(),
			bson.M{"fileTransferState.baselineDirs": dir}).Decode(&d)
		return d != nil
	})
}

// Only a scheduled retrieval deletes because of the setting of the connection:
// a person who may retrieve may not thereby delete.
func TestDeleteAfterStoreOnlyWhenScheduled(t *testing.T) {
	r := newRig(t, Settings{Enabled: true, AutoRetrieve: true, Directories: []string{"/c"},
		AllowDelete: true, DeleteSourceAfterStore: true, MaxFileSize: 100,
		ScanInterval: 50 * time.Millisecond}, map[string]string{"/c/old.bin": "o"})
	r.start()
	r.waitBaseline("/c")
	doc := r.finished(r.request("retrieve", bson.M{"paths": bson.A{"/c/old.bin"}, "deleteSource": false}))
	if doc["status"] != "done" || !r.hasFile("/c/old.bin") {
		t.Fatalf("retrieved by hand: %v", doc)
	}
	r.setFile("/c/new.bin", "n")
	r.wait("the scheduled deletion", func() bool { return !r.hasFile("/c/new.bin") })
}

func TestSourceKeptWithoutAGoodCopy(t *testing.T) {
	r := newRig(t, Settings{Enabled: true, AllowDelete: true, MaxFileSize: 100},
		map[string]string{"/a.bin": "content"})
	r.start()
	if doc := r.finished(r.request("retrieve", bson.M{"paths": bson.A{"/a.bin"}})); doc["status"] != "done" {
		t.Fatalf("retrieve: %v", doc)
	}
	// the stored content is damaged, and the device cannot give it again
	damage := func() {
		_, err := r.db.Collection(BucketName+".chunks").DeleteMany(context.Background(), bson.M{})
		if err != nil {
			t.Fatal(err)
		}
	}
	damage()
	r.dev.block = make(chan struct{})
	id := r.request("retrieve", bson.M{"paths": bson.A{"/a.bin"}, "deleteSource": true})
	r.wait("the second read", func() bool {
		return len(r.records(bson.M{"error": "verification failed"})) == 1
	})
	r.db.Collection(RequestsCollection).UpdateOne(context.Background(),
		bson.M{"_id": id}, bson.M{"$set": bson.M{"cancel": true}})
	r.finished(id)
	if !r.hasFile("/a.bin") {
		t.Fatal("the only good copy was deleted")
	}
	// read again, the copy is repaired before the source goes
	close(r.dev.block)
	doc := r.finished(r.request("retrieve", bson.M{"paths": bson.A{"/a.bin"}, "deleteSource": true}))
	recs := r.records(bson.M{})
	if doc["status"] != "done" || r.hasFile("/a.bin") || len(recs) != 1 || recs[0]["error"] != "" {
		t.Fatalf("repaired: %v %v", doc, recs)
	}
	if r.count(BucketName+".chunks") != 1 {
		t.Fatal("content not replaced")
	}
}

// replacingRemote writes another file under the name once it was read.
type replacingRemote struct{ *fakeRemote }

func (f replacingRemote) Read(ctx context.Context, name string, o int64, dst io.Writer) error {
	err := f.fakeRemote.Read(ctx, name, o, dst)
	f.mu.Lock()
	f.files[name] = "another recording"
	f.mu.Unlock()
	return err
}

func TestSourceKeptWhenItChanged(t *testing.T) {
	r := newRig(t, Settings{Enabled: true, AllowDelete: true, MaxFileSize: 100},
		map[string]string{"/a.bin": "first"})
	r.c.Open = func(context.Context) (Remote, func(), error) { return replacingRemote{r.dev}, func() {}, nil }
	r.start()
	doc := r.finished(r.request("retrieve", bson.M{"paths": bson.A{"/a.bin"}, "deleteSource": true}))
	if doc["status"] != "failed" || !r.hasFile("/a.bin") || !strings.Contains(fmt.Sprint(doc["error"]), "changed") {
		t.Fatalf("changed source: %v", doc)
	}
}

func TestLostLeaseOfADeletingRetrieval(t *testing.T) {
	r := newRig(t, Settings{Enabled: true}, map[string]string{})
	id := bson.NewObjectID()
	r.db.Collection(RequestsCollection).InsertOne(context.Background(), bson.M{
		"_id": id, "type": "retrieve", "params": bson.M{"paths": bson.A{"/a"}, "deleteSource": true},
		"protocolDriver": "TEST", "protocolDriverInstanceNumber": 1, "protocolConnectionNumber": 7,
		"status": "running", "leaseUntil": time.Now().Add(-time.Second), "createdAt": time.Now(),
	})
	r.start()
	if doc := r.finished(id); doc["status"] != "unknown" {
		t.Fatalf("repeated: %v", doc)
	}
}

// A folder too large to remember is not retrieved from at all.
func TestAutoRetrieveTooManyFiles(t *testing.T) {
	files := map[string]string{}
	for i := range maxBaseline + 1 {
		files[fmt.Sprintf("/c/%d.bin", i)] = "x"
	}
	r := newRig(t, Settings{Enabled: true, AutoRetrieve: true, Directories: []string{"/c"}, MaxFileSize: 100}, files)
	ctx := context.Background()
	for range 2 {
		if err := r.m.queueNewFiles(ctx, r.c); err != nil {
			t.Fatal(err)
		}
	}
	var conn bson.M
	if err := r.db.Collection("protocolConnections").FindOne(ctx, bson.M{}).Decode(&conn); err != nil {
		t.Fatal(err)
	}
	if conn["fileTransferState"] != nil || r.count(RequestsCollection) != 0 {
		t.Fatalf("initialized: %v", conn["fileTransferState"] != nil)
	}
}

func TestRecordKeyOfAReusedName(t *testing.T) {
	db := testDB(t)
	m := &Manager{DB: db}
	ctx := context.Background()
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	db.Collection(RecordsCollection).InsertOne(ctx, bson.M{"protocolConnectionNumber": 7,
		"direction": "retrieved", "sourcePath": "/r.cfg", "sourceTime": at, "createdAt": at, "recordKey": "old"})
	key, err := m.recordKey(ctx, 7, Entry{Path: "/r.dat", Time: at.Add(time.Minute)})
	if err != nil || key != "old" {
		t.Fatalf("same record: %q %v", key, err)
	}
	key, err = m.recordKey(ctx, 7, Entry{Path: "/r.dat", Time: at.Add(48 * time.Hour)})
	if err != nil || key == "old" {
		t.Fatalf("a later record joined the old one: %q %v", key, err)
	}
	// without device times, by when the other part came
	if key, err = m.recordKey(ctx, 7, Entry{Path: "/r.dat"}); err != nil || key == "old" {
		t.Fatalf("no time: %q %v", key, err)
	}
}

func TestUploadsOutliveTheProcess(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	s := ServeSettings{AllowUpload: true, MaxFileSize: 100, QuotaBytes: 1000, QuotaFiles: 10}
	first := testShelf(t, s)
	inbox := os.Getenv(InboxEnvVar)
	reopen := func() *Shelf {
		sh, err := NewShelf(db, "DNP3_SERVER", 7, "srv", s)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(sh.Close)
		return sh
	}
	u, err := first.Create("a.bin", 0)
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(u, "confirmed")
	if err := u.Close(); err != nil {
		t.Fatal(err)
	}
	half, _ := first.Create("b.bin", 0)
	io.WriteString(half, "not confirmed")
	left, err := filepath.Glob(filepath.Join(inbox, "*", "*.json"))
	if err != nil || len(left) != 1 {
		t.Fatal(left, err)
	}
	meta, _ := os.ReadFile(left[0])
	data, _ := os.ReadFile(strings.TrimSuffix(left[0], ".json") + ".data")
	first.Close() // stopped before anything reached the database

	second := reopen()
	if len(second.complete) != 1 {
		t.Fatalf("recovered: %d", len(second.complete))
	}
	if err := second.step(ctx); err != nil {
		t.Fatal(err)
	}
	if rest, _ := os.ReadDir(filepath.Dir(left[0])); len(rest) != 0 {
		t.Fatalf("left in the inbox: %v", rest)
	}

	// stopped after the record was written, before the inbox was emptied
	os.WriteFile(left[0], meta, 0o600)
	os.WriteFile(strings.TrimSuffix(left[0], ".json")+".data", data, 0o600)
	if err := reopen().step(ctx); err != nil {
		t.Fatal(err)
	}
	n, err := db.Collection(RecordsCollection).CountDocuments(ctx, bson.M{"name": "a.bin", "status": "quarantine"})
	if err != nil || n != 1 {
		t.Fatalf("%d records: %v", n, err)
	}
}

func TestWithdrawnDespiteAFailedPublication(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	s := testShelf(t, ServeSettings{})
	s.db = db
	records := db.Collection(RecordsCollection)
	add := func(name string) bson.ObjectID {
		fileID, err := s.bucket().UploadFromStream(ctx, name, strings.NewReader(name))
		if err != nil {
			t.Fatal(err)
		}
		id := bson.NewObjectID()
		records.InsertOne(ctx, bson.M{"_id": id, "name": name, "status": "stored",
			"fileId": fileID, "publishedTo": bson.A{7}, "createdAt": time.Now()})
		return id
	}
	old := add("old.bin")
	if err := s.step(ctx); err != nil {
		t.Fatal(err)
	}
	records.InsertOne(ctx, bson.M{"name": "gone.bin", "status": "stored",
		"fileId": bson.NewObjectID(), "publishedTo": bson.A{7}, "createdAt": time.Now()})
	add("good.bin")
	records.UpdateOne(ctx, bson.M{"_id": old}, bson.M{"$set": bson.M{"publishedTo": bson.A{}}})
	if err := s.step(ctx); err == nil {
		t.Fatal("the missing content was not reported")
	}
	var names []string
	for _, f := range s.Files() {
		names = append(names, f.Name())
	}
	if fmt.Sprint(names) != "[good.bin]" {
		t.Fatalf("served: %v", names)
	}
}
