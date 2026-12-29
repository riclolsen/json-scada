package jsfiles

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// fakeRemote is a device with files in memory.
type fakeRemote struct {
	mu    sync.Mutex
	files map[string]string // path -> content
	lies  int64             // added to the size listed
	block chan struct{}     // when set, Read waits for it
}

func (f *fakeRemote) Capabilities() Caps {
	return Caps{List: true, Read: true, Delete: true, Write: true}
}

func (f *fakeRemote) List(_ context.Context, dir string) ([]Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Entry
	for p, c := range f.files {
		if path.Dir(p) == dir {
			out = append(out, Entry{Name: path.Base(p), Path: p, Size: int64(len(c)) + f.lies,
				Time: time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)})
		}
	}
	return out, nil
}

func (f *fakeRemote) Read(ctx context.Context, name string, _ int64, dst io.Writer) error {
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.mu.Lock()
	c, ok := f.files[name]
	f.mu.Unlock()
	if !ok {
		return errors.New("no such file")
	}
	_, err := io.WriteString(dst, c)
	return err
}

func (f *fakeRemote) Write(_ context.Context, name string, src io.Reader, _ int64) error {
	b, err := io.ReadAll(src)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[name] = string(b)
	return err
}

func (f *fakeRemote) Delete(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.files, name)
	return nil
}

func testDB(t *testing.T) *mongo.Database {
	uri := os.Getenv("JS_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("JS_TEST_MONGO_URI not set")
	}
	cli, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	db := cli.Database(fmt.Sprintf("jsfiles_test_%d", time.Now().UnixNano()))
	t.Cleanup(func() {
		db.Drop(context.Background())
		cli.Disconnect(context.Background())
	})
	return db
}

type rig struct {
	t    *testing.T
	db   *mongo.Database
	m    *Manager
	c    *Connection
	dev  *fakeRemote
	stop context.CancelFunc
}

func newRig(t *testing.T, s Settings, files map[string]string) *rig {
	db := testDB(t)
	dev := &fakeRemote{files: files}
	c := &Connection{Number: 7, Name: "F1", Settings: s,
		Open: func(context.Context) (Remote, func(), error) { return dev, func() {}, nil }}
	m := &Manager{DB: db, Driver: "TEST", Instance: 1, Node: "n1",
		Active: func() bool { return true }, PollInterval: 30 * time.Millisecond}
	m.Add(c)
	_, err := db.Collection("protocolConnections").InsertOne(context.Background(),
		bson.M{"protocolConnectionNumber": 7})
	if err != nil {
		t.Fatal(err)
	}
	return &rig{t: t, db: db, m: m, c: c, dev: dev}
}

func (r *rig) start() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.m.Run(ctx); close(done) }()
	r.stop = func() { cancel(); <-done }
	r.t.Cleanup(r.stop)
}

func (r *rig) request(typ string, params bson.M) bson.ObjectID {
	id := bson.NewObjectID()
	_, err := r.db.Collection(RequestsCollection).InsertOne(context.Background(), bson.M{
		"_id": id, "type": typ, "protocolDriver": "TEST", "protocolDriverInstanceNumber": 1,
		"protocolConnectionNumber": 7, "params": params, "status": "pending",
		"createdBy": "u", "createdAt": time.Now(),
	})
	if err != nil {
		r.t.Fatal(err)
	}
	return id
}

func (r *rig) wait(what string, ok func() bool) {
	r.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		if ok() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	r.t.Fatalf("timeout waiting for %s", what)
}

func (r *rig) finished(id bson.ObjectID) (doc bson.M) {
	r.t.Helper()
	r.wait("the request", func() bool {
		doc = nil
		r.db.Collection(RequestsCollection).FindOne(context.Background(), bson.M{"_id": id}).Decode(&doc)
		s, _ := doc["status"].(string)
		return s != "pending" && s != "running"
	})
	return doc
}

func (r *rig) records(filter bson.M) []bson.M {
	cur, err := r.db.Collection(RecordsCollection).Find(context.Background(), filter,
		options.Find().SetSort(bson.D{{Key: "sourcePath", Value: 1}}))
	if err != nil {
		r.t.Fatal(err)
	}
	var docs []bson.M
	if err := cur.All(context.Background(), &docs); err != nil {
		r.t.Fatal(err)
	}
	return docs
}

func (r *rig) count(coll string) int64 {
	n, err := r.db.Collection(coll).CountDocuments(context.Background(), bson.M{})
	if err != nil {
		r.t.Fatal(err)
	}
	return n
}

func TestSettings(t *testing.T) {
	s := ParseSettings(bson.M{"fileTransfer": bson.D{
		{Key: "enabled", Value: true}, {Key: "directories", Value: bson.A{"/COMTRADE"}},
		{Key: "patterns", Value: bson.A{"*.cfg"}}, {Key: "allowedHours", Value: "22:00-06:00"},
	}})
	if !s.Enabled || s.MaxFileSize != 64<<20 || s.ScanInterval != 5*time.Minute {
		t.Fatalf("settings %+v", s)
	}
	for p, want := range map[string]bool{"/COMTRADE/a": true, "COMTRADE": true, "/COMTRADE2/a": false, "/etc": false} {
		if s.InDirectories(p) != want {
			t.Errorf("InDirectories(%q) != %v", p, want)
		}
	}
	if _, err := s.allowedPath(`\COMTRADE\..\x`); err == nil {
		t.Error("\"..\" accepted")
	}
	if !s.Matches("A.CFG") || s.Matches("a.dat") {
		t.Error("patterns")
	}
	at := func(h int) time.Time { return time.Date(2026, 1, 1, h, 0, 0, 0, time.UTC) }
	if !s.InHours(at(23)) || !s.InHours(at(1)) || s.InHours(at(12)) {
		t.Error("hours")
	}
}

func TestRetrieveDeleteAndSend(t *testing.T) {
	r := newRig(t, Settings{Enabled: true, Group1: "KAW2", Directories: []string{"/c"},
		MaxFileSize: 100, AllowDelete: true, AllowSend: true},
		map[string]string{"/c/R1.dat": "data", "/c/R1.cfg": "cfg", "/c/big.dat": string(make([]byte, 101))})
	r.start()

	doc := r.finished(r.request("retrieve", bson.M{"paths": bson.A{"/c/R1.dat", "/c/R1.cfg"}}))
	if doc["status"] != "done" {
		t.Fatalf("retrieve: %v", doc)
	}
	recs := r.records(bson.M{})
	if len(recs) != 2 || recs[0]["status"] != "stored" || recs[0]["group1"] != "KAW2" ||
		recs[0]["recordKey"] != recs[1]["recordKey"] || recs[0]["sha256"] == "" {
		t.Fatalf("records: %v", recs)
	}

	// again: nothing is read twice
	r.finished(r.request("retrieve", bson.M{"paths": bson.A{"/c/R1.dat"}}))
	if r.count(BucketName+".files") != 2 {
		t.Fatal("stored twice")
	}

	// too large, and outside the folders
	doc = r.finished(r.request("retrieve", bson.M{"paths": bson.A{"/c/big.dat"}}))
	if doc["status"] != "failed" || r.count(BucketName+".files") != 2 {
		t.Fatalf("big: %v", doc)
	}
	if doc = r.finished(r.request("retrieve", bson.M{"paths": bson.A{"/etc/passwd"}})); doc["status"] != "failed" {
		t.Fatalf("outside: %v", doc)
	}

	// a device that declares a wrong size: nothing is kept, nothing deleted
	r.dev.lies = 1
	r.dev.files["/c/R2.dat"] = "xx"
	doc = r.finished(r.request("retrieve", bson.M{"paths": bson.A{"/c/R2.dat"}, "deleteSource": true}))
	r.dev.lies = 0
	if doc["status"] != "failed" || r.dev.files["/c/R2.dat"] == "" || r.count(BucketName+".files") != 2 {
		t.Fatalf("wrong size: %v", doc)
	}

	// send a stored file back under another name, then delete the source
	id := recs[0]["_id"].(bson.ObjectID).Hex()
	doc = r.finished(r.request("send", bson.M{"files": bson.A{bson.M{"recordId": id, "path": "/c/copy.cfg"}}}))
	if doc["status"] != "done" || r.dev.files["/c/copy.cfg"] != "cfg" {
		t.Fatalf("send: %v", doc)
	}
	doc = r.finished(r.request("deleteSource", bson.M{"paths": bson.A{"/c/R1.cfg"}}))
	if doc["status"] != "done" || r.dev.files["/c/R1.cfg"] != "" {
		t.Fatalf("delete: %v", doc)
	}
	if r.records(bson.M{"sourcePath": "/c/R1.cfg"})[0]["sourceDeletedAt"] == nil {
		t.Fatal("deletion not noted")
	}
}

func TestCancelAndInterrupt(t *testing.T) {
	r := newRig(t, Settings{Enabled: true, MaxFileSize: 100}, map[string]string{"/a.dat": "x"})
	r.dev.block = make(chan struct{})
	r.start()
	running := func(id bson.ObjectID) func() bool {
		return func() bool {
			var d bson.M
			r.db.Collection(RequestsCollection).FindOne(context.Background(), bson.M{"_id": id}).Decode(&d)
			return d["status"] == "running"
		}
	}

	id := r.request("retrieve", bson.M{"paths": bson.A{"/a.dat"}})
	r.wait("running", running(id))
	r.db.Collection(RequestsCollection).UpdateOne(context.Background(),
		bson.M{"_id": id}, bson.M{"$set": bson.M{"cancel": true}})
	if doc := r.finished(id); doc["status"] != "cancelled" {
		t.Fatalf("cancel: %v", doc)
	}

	// a command interrupts; after three times the request fails
	id = r.request("retrieve", bson.M{"paths": bson.A{"/a.dat"}})
	for range maxPreemptions {
		r.wait("a transfer to interrupt", func() bool { return r.m.Interrupt(7) })
		time.Sleep(10 * time.Millisecond)
	}
	if doc := r.finished(id); doc["status"] != "failed" || doc["error"] != errPreempted.Error() {
		t.Fatalf("interrupt: %v", doc)
	}
	if r.count(BucketName+".chunks") != 0 {
		t.Fatal("chunks left behind")
	}
}

func TestLostLeases(t *testing.T) {
	r := newRig(t, Settings{Enabled: true}, map[string]string{})
	for _, typ := range []string{"list", "send"} {
		r.db.Collection(RequestsCollection).InsertOne(context.Background(), bson.M{
			"type": typ, "protocolDriver": "TEST", "protocolDriverInstanceNumber": 1,
			"protocolConnectionNumber": 7, "status": "running",
			"leaseUntil": time.Now().Add(-time.Second), "createdAt": time.Now(),
		})
	}
	r.start()
	status := func(typ string) string {
		var d bson.M
		r.db.Collection(RequestsCollection).FindOne(context.Background(), bson.M{"type": typ}).Decode(&d)
		s, _ := d["status"].(string)
		return s
	}
	r.wait("recovery", func() bool { return status("list") == "done" && status("send") == "unknown" })
}

func TestAutoRetrieve(t *testing.T) {
	r := newRig(t, Settings{Enabled: true, AutoRetrieve: true, Directories: []string{"/c"},
		MaxFileSize: 100, ScanInterval: 50 * time.Millisecond},
		map[string]string{"/c/old.cfg": "o", "/c/old.dat": "o"})
	r.start()
	r.wait("the baseline", func() bool {
		var d bson.M
		r.db.Collection("protocolConnections").FindOne(context.Background(),
			bson.M{"fileTransferState.baselineDirs": "/c"}).Decode(&d)
		return d != nil
	})
	r.dev.mu.Lock()
	r.dev.files["/c/new.cfg"] = "n"
	r.dev.files["/c/new.dat"] = "n"
	r.dev.mu.Unlock()
	r.wait("the new record", func() bool { return len(r.records(bson.M{"status": "stored"})) == 2 })
	time.Sleep(200 * time.Millisecond)
	recs := r.records(bson.M{})
	if len(recs) != 2 || recs[0]["name"] != "new.cfg" || recs[0]["createdBy"] != "schedule" {
		t.Fatalf("records: %v", recs)
	}
}

// ackRemote is a device that discards a file once its reception is confirmed
// and does not tell the size of its files.
type ackRemote struct {
	*fakeRemote
	reads int
}

func (f *ackRemote) List(ctx context.Context, dir string) ([]Entry, error) {
	l, err := f.fakeRemote.List(ctx, dir)
	for i := range l {
		l[i].Size = -1
	}
	return l, err
}

func (f *ackRemote) ReadStored(_ context.Context, name string, progress func(int64), store func([]byte) error) error {
	f.reads++
	progress(1)
	return store([]byte(f.files[name]))
}

func TestStoredBeforeAcknowledged(t *testing.T) {
	r := newRig(t, Settings{Enabled: true, MaxFileSize: 100, AutoRetrieve: true, Directories: []string{"/c"},
		ScanInterval: 50 * time.Millisecond}, map[string]string{})
	dev := &ackRemote{fakeRemote: r.dev}
	r.c.Open = func(context.Context) (Remote, func(), error) { return dev, func() {}, nil }
	r.start()
	r.wait("the baseline", func() bool {
		var d bson.M
		r.db.Collection("protocolConnections").FindOne(context.Background(),
			bson.M{"fileTransferState.baselineDirs": "/c"}).Decode(&d)
		return d != nil
	})
	r.dev.mu.Lock()
	r.dev.files["/c/f.cff"] = "content"
	r.dev.mu.Unlock()
	r.wait("the file", func() bool { return len(r.records(bson.M{"status": "stored"})) == 1 })
	time.Sleep(300 * time.Millisecond) // more scans
	r.finished(r.request("retrieve", bson.M{"paths": bson.A{"/c/f.cff"}}))
	r.stop()
	recs := r.records(bson.M{})
	if len(recs) != 1 || recs[0]["size"] != int64(7) || dev.reads != 1 {
		t.Fatalf("%d reads, records %v", dev.reads, recs)
	}
}
