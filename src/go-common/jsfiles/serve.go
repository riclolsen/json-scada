package jsfiles

// The server side of file transfer: what a server driver offers to the remote
// clients of one connection, and what they upload.
//
// The published files are copied to a local folder, and uploads are written to
// another one, so the protocol sessions only ever touch local files: a slow or
// stopped database never holds them. Run keeps the folders and the database in
// step. The folder of the uploads outlives the process: an upload is on disk,
// with what is known about it, before its sender is told it arrived, and one
// not yet in the database is stored after a restart.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

// ServeSettings is the fileTransfer object of a server connection.
type ServeSettings struct {
	Enabled           bool
	Group1            string
	AllowUpload       bool
	AllowRemoteDelete bool
	MaxFileSize       int64
	QuotaBytes        int64 // of the uploads kept
	QuotaFiles        int
	UploadPatterns    []string // none means any name
}

const (
	defaultServeMaxFileMB = 16
	defaultQuotaMB        = 256
	defaultQuotaFiles     = 500
	// parts of one uploaded record arrive within this time of each other
	uploadRecordWindow = 10 * time.Minute
)

// ParseServeSettings reads the fileTransfer object of a server connection.
func ParseServeSettings(conn bson.M) ServeSettings {
	doc := jsmongo.GetDoc(conn, "fileTransfer")
	positive := func(key string, dflt float64) float64 {
		if v := jsmongo.GetDouble(doc, key, dflt); v > 0 {
			return v
		}
		return dflt
	}
	return ServeSettings{
		Enabled:           jsmongo.GetBool(doc, "enabled", false),
		Group1:            strings.TrimSpace(jsmongo.GetString(doc, "group1", "")),
		AllowUpload:       jsmongo.GetBool(doc, "allowUpload", false),
		AllowRemoteDelete: jsmongo.GetBool(doc, "allowRemoteDelete", false),
		MaxFileSize:       int64(positive("maxFileSizeMB", defaultServeMaxFileMB) * 1024 * 1024),
		QuotaBytes:        int64(positive("quotaMB", defaultQuotaMB) * 1024 * 1024),
		QuotaFiles:        int(positive("quotaFiles", defaultQuotaFiles)),
		UploadPatterns:    jsmongo.GetStringArray(doc, "uploadPatterns"),
	}
}

// Errors an upload or removal is refused with.
var (
	ErrDenied = errors.New("not allowed on this connection")
	ErrQuota  = errors.New("the quota of the connection is full")
	ErrExists = errors.New("the file exists")
)

// Shelf is the files of one server connection.
type Shelf struct {
	Driver   string
	Number   int
	Name     string
	Settings ServeSettings

	// Interval between two looks at the database, set by the tests.
	Interval time.Duration

	// Hold keeps a completed upload for a while before it is stored, for a
	// protocol library that closes a failed upload and only then removes it.
	Hold time.Duration

	db      *mongo.Database
	root    string
	public  string // published files, served
	inbox   string // uploads, never served
	staging string // copies being made

	mu        sync.Mutex
	published map[string]bson.ObjectID // served name: record
	removed   []bson.ObjectID          // to unpublish
	open      map[string]int64         // uploads being written: inbox name, size
	complete  []upload                 // to store
	usedBytes int64                    // of the uploads in the database
	usedFiles int
	wake      chan struct{}
}

type upload struct {
	id         bson.ObjectID // of its record, so that it is stored once
	name, file string
	meta       string // what a restart needs to know about file
	size       int64
	at         time.Time
	storing    bool // too late to discard
}

// uploadMeta is the content of the meta file of a completed upload.
type uploadMeta struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	Size int64     `json:"size"`
	At   time.Time `json:"at"`
}

// InboxEnvVar names the folder where uploads wait to be stored.
const InboxEnvVar = "JS_FILES_INBOX"

// inboxRoot is $JS_FILES_INBOX, else tmp/files-inbox of the installation that
// holds the configuration file.
func inboxRoot() string {
	if dir := os.Getenv(InboxEnvVar); dir != "" {
		return dir
	}
	arg := ""
	if len(os.Args) > 3 {
		arg = os.Args[3]
	}
	cfg := jsconfig.ResolvePath(jsconfig.DefaultConfigFilePath, jsconfig.WindowsFallbackPath, arg)
	if abs, err := filepath.Abs(cfg); err == nil && jsconfig.FileExists(abs) {
		return filepath.Join(filepath.Dir(filepath.Dir(abs)), "tmp", "files-inbox")
	}
	return filepath.Join(os.TempDir(), "jsfiles-inbox")
}

// NewShelf makes the folders of a server connection and takes back the uploads
// a previous run did not store.
func NewShelf(db *mongo.Database, driver string, number int, name string, s ServeSettings) (*Shelf, error) {
	root, err := os.MkdirTemp("", fmt.Sprintf("jsfiles-%d-*", number))
	if err != nil {
		return nil, err
	}
	sh := &Shelf{
		Driver: driver, Number: number, Name: name, Settings: s,
		db: db, root: root,
		public: filepath.Join(root, "public"), inbox: filepath.Join(root, "inbox"),
		staging:   filepath.Join(root, "staging"),
		published: map[string]bson.ObjectID{}, open: map[string]int64{},
		wake: make(chan struct{}, 1),
	}
	for _, d := range []string{sh.public, sh.inbox, sh.staging} {
		if err := os.Mkdir(d, 0o700); err != nil {
			os.RemoveAll(root)
			return nil, err
		}
	}
	// uploads switched off keep what was received before
	kept := filepath.Join(inboxRoot(), fmt.Sprintf("%s-%d", driver, number))
	if _, err := os.Stat(kept); err == nil || s.AllowUpload {
		if err := os.MkdirAll(kept, 0o700); err != nil {
			os.RemoveAll(root)
			return nil, fmt.Errorf("folder of the uploads: %w", err)
		}
		sh.inbox = kept
		if err := sh.recover(); err != nil {
			os.RemoveAll(root)
			return nil, fmt.Errorf("folder of the uploads: %w", err)
		}
	}
	return sh, nil
}

// recover queues the completed uploads of the inbox and removes the rest: an
// upload without its meta file was never confirmed to its sender.
func (s *Shelf) recover() error {
	entries, err := os.ReadDir(s.inbox)
	if err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			continue
		}
		meta := filepath.Join(s.inbox, e.Name())
		data := strings.TrimSuffix(meta, ".json") + ".data"
		var m uploadMeta
		b, err := os.ReadFile(meta)
		if err == nil {
			err = json.Unmarshal(b, &m)
		}
		var id bson.ObjectID
		if err == nil {
			id, err = bson.ObjectIDFromHex(m.ID)
		}
		if info, serr := os.Stat(data); err != nil || serr != nil || info.Size() != m.Size {
			jslog.Log(jslog.LevelBasic, "%s - Files: unusable upload left in %s", s.Name, meta)
			keep[e.Name()], keep[filepath.Base(data)] = true, true // for a person to see
			continue
		}
		keep[e.Name()], keep[filepath.Base(data)] = true, true
		s.complete = append(s.complete, upload{id: id, name: m.Name, file: data, meta: meta, size: m.Size, at: m.At})
	}
	for _, e := range entries {
		if !keep[e.Name()] {
			os.Remove(filepath.Join(s.inbox, e.Name()))
		}
	}
	slices.SortStableFunc(s.complete, func(a, b upload) int { return a.at.Compare(b.at) })
	return nil
}

// Dir is the folder of the published files.
func (s *Shelf) Dir() string { return s.public }

// Close removes the local copies and the uploads not finished. Completed
// uploads not stored yet stay for the next run.
func (s *Shelf) Close() {
	s.mu.Lock()
	for f := range s.open {
		os.Remove(f)
	}
	s.mu.Unlock()
	os.RemoveAll(s.root)
}

// ServedName reduces a path a client names to a file name of the shelf, which
// has no folders. ok is false for the root and for anything unusable.
func ServedName(p string) (string, bool) {
	p = strings.TrimLeft(strings.ReplaceAll(p, "\\", "/"), "/")
	p = strings.TrimPrefix(p, "./")
	if p == "" || p == "." || p == ".." || len(p) > 200 || strings.Contains(p, "/") ||
		strings.ContainsFunc(p, func(r rune) bool { return unicode.IsControl(r) || strings.ContainsRune(`:*?"<>|`, r) }) {
		return "", false
	}
	return p, true
}

// Files lists the published files.
func (s *Shelf) Files() []fs.FileInfo {
	entries, err := os.ReadDir(s.public)
	if err != nil {
		return nil
	}
	out := make([]fs.FileInfo, 0, len(entries))
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() {
			out = append(out, info)
		}
	}
	return out
}

// Open opens a published file.
func (s *Shelf) Open(p string) (*os.File, error) {
	name, ok := ServedName(p)
	if !ok {
		return nil, fs.ErrNotExist
	}
	return os.Open(filepath.Join(s.public, name))
}

// Upload is a file a client is writing. Close stores it, Abort discards it.
type Upload struct {
	s      *Shelf
	name   string
	f      *os.File
	size   int64
	failed error
	done   bool
}

// Create starts an upload. size is the length the client declares, or zero.
func (s *Shelf) Create(p string, size int64) (*Upload, error) {
	name, ok := ServedName(p)
	if !ok || !s.Settings.AllowUpload {
		return nil, ErrDenied
	}
	if len(s.Settings.UploadPatterns) > 0 && !(Settings{Patterns: s.Settings.UploadPatterns}).Matches(name) {
		return nil, ErrDenied
	}
	if size > s.Settings.MaxFileSize {
		return nil, errTooLarge
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.published[name]; ok {
		return nil, ErrExists
	}
	bytes, files := s.used()
	if files >= s.Settings.QuotaFiles || bytes+max(size, 0) >= s.Settings.QuotaBytes {
		return nil, ErrQuota
	}
	f, err := os.CreateTemp(s.inbox, "upload-*.part")
	if err != nil {
		return nil, err
	}
	s.open[f.Name()] = 0
	return &Upload{s: s, name: name, f: f}, nil
}

// used counts the uploads stored, waiting and being written. s.mu is held.
func (s *Shelf) used() (bytes int64, files int) {
	bytes, files = s.usedBytes, s.usedFiles+len(s.complete)+len(s.open)
	for _, u := range s.complete {
		bytes += u.size
	}
	for _, n := range s.open {
		bytes += n
	}
	return bytes, files
}

func (u *Upload) Write(p []byte) (int, error) {
	if u.failed != nil {
		return 0, u.failed
	}
	s := u.s
	s.mu.Lock()
	bytes, _ := s.used()
	switch {
	case u.size+int64(len(p)) > s.Settings.MaxFileSize:
		u.failed = errTooLarge
	case bytes+int64(len(p)) > s.Settings.QuotaBytes:
		u.failed = ErrQuota
	default:
		u.size += int64(len(p))
		s.open[u.f.Name()] = u.size
	}
	s.mu.Unlock()
	if u.failed != nil {
		return 0, u.failed
	}
	n, err := u.f.Write(p)
	if err != nil {
		u.failed = err
	}
	return n, err
}

// Close completes the upload. One that had a failed write is discarded.
func (u *Upload) Close() error {
	if u.done {
		return nil
	}
	if err := u.failed; err != nil {
		u.Abort()
		return err
	}
	done, err := u.commit()
	if err != nil {
		u.Abort()
		return err
	}
	u.done = true
	s := u.s
	s.mu.Lock()
	delete(s.open, u.f.Name())
	s.complete = append(s.complete, done)
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return nil
}

// commit puts the upload on disk so that a restart finds it: the content
// first, then the meta file that marks it complete.
func (u *Upload) commit() (upload, error) {
	var none upload
	if err := errors.Join(u.f.Sync(), u.f.Close()); err != nil {
		return none, err
	}
	base := strings.TrimSuffix(u.f.Name(), ".part")
	out := upload{id: bson.NewObjectID(), name: u.name, file: base + ".data", meta: base + ".json",
		size: u.size, at: time.Now()}
	b, err := json.Marshal(uploadMeta{ID: out.id.Hex(), Name: out.name, Size: out.size, At: out.at})
	if err != nil {
		return none, err
	}
	if err := os.Rename(u.f.Name(), out.file); err != nil {
		return none, err
	}
	tmp, err := os.OpenFile(base+".tmp", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err == nil {
		_, err = tmp.Write(b)
		err = errors.Join(err, tmp.Sync(), tmp.Close())
	}
	if err == nil {
		err = os.Rename(base+".tmp", out.meta)
	}
	if err != nil {
		os.Remove(base + ".tmp")
		os.Remove(out.file)
		return none, err
	}
	// the names too; not possible on every system
	if d, err := os.Open(filepath.Dir(base)); err == nil {
		d.Sync()
		d.Close()
	}
	return out, nil
}

// remove takes a completed upload out of the inbox, the mark first.
func (u upload) remove() {
	os.Remove(u.meta)
	os.Remove(u.file)
}

// Abort discards the upload.
func (u *Upload) Abort() error {
	if u.done {
		return nil
	}
	u.done = true
	u.f.Close()
	err := os.Remove(u.f.Name())
	u.s.mu.Lock()
	delete(u.s.open, u.f.Name())
	u.s.mu.Unlock()
	return err
}

// Discard drops a completed upload that is not stored yet.
func (s *Shelf) Discard(p string) bool {
	name, ok := ServedName(p)
	if !ok {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.complete) - 1; i >= 0; i-- {
		if u := s.complete[i]; u.name == name && !u.storing {
			u.remove()
			s.complete = slices.Delete(s.complete, i, i+1)
			return true
		}
	}
	return false
}

// Remove withdraws a published file. The stored file is never deleted.
func (s *Shelf) Remove(p string) error {
	name, ok := ServedName(p)
	if !ok || !s.Settings.AllowRemoteDelete {
		return ErrDenied
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.published[name]
	if !ok {
		return fs.ErrNotExist
	}
	if err := os.Remove(filepath.Join(s.public, name)); err != nil {
		return err
	}
	delete(s.published, name)
	s.removed = append(s.removed, id)
	return nil
}

// Run keeps the folders and the database in step until ctx ends.
func (s *Shelf) Run(ctx context.Context) {
	if s.Interval <= 0 {
		s.Interval = 2 * time.Second
	}
	said := ""
	for ctx.Err() == nil {
		err := s.step(ctx)
		// once per problem, not on every pass of an outage
		if msg := ""; err != nil && ctx.Err() == nil {
			msg = err.Error()
			if msg != said {
				jslog.Log(jslog.LevelBasic, "%s - Files: %s", s.Name, msg)
			}
			said = msg
		} else {
			said = ""
		}
		select {
		case <-ctx.Done():
		case <-s.wake:
		case <-time.After(s.Interval):
		}
	}
}

func (s *Shelf) records() *mongo.Collection { return s.db.Collection(RecordsCollection) }
func (s *Shelf) bucket() *mongo.GridFSBucket {
	return (&Manager{DB: s.db}).bucket()
}

func (s *Shelf) step(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	// withdrawals first, or the next publication pass would restore them
	if err := s.unpublish(ctx); err != nil {
		return err
	}
	// an upload that cannot be stored must not stop publications from being
	// withdrawn
	return errors.Join(s.storeUploads(ctx), s.count(ctx), s.publish(ctx))
}

func (s *Shelf) unpublish(ctx context.Context) error {
	s.mu.Lock()
	ids := slices.Clone(s.removed)
	s.mu.Unlock()
	if len(ids) == 0 {
		return nil
	}
	_, err := s.records().UpdateMany(ctx, bson.M{"_id": bson.M{"$in": ids}},
		bson.M{"$pull": bson.M{"publishedTo": s.Number}})
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.removed = s.removed[len(ids):]
	s.mu.Unlock()
	return nil
}

func (s *Shelf) storeUploads(ctx context.Context) error {
	for {
		s.mu.Lock()
		if len(s.complete) == 0 || time.Since(s.complete[0].at) < s.Hold {
			s.mu.Unlock()
			return nil
		}
		s.complete[0].storing = true
		u := s.complete[0]
		s.mu.Unlock()
		if err := s.storeUpload(ctx, u); err != nil {
			return fmt.Errorf("storing the upload %q: %w", u.name, err)
		}
		u.remove()
		s.mu.Lock()
		s.complete = s.complete[1:]
		s.usedBytes += u.size
		s.usedFiles++
		s.mu.Unlock()
		jslog.Log(jslog.LevelBasic, "%s - Files: %q received, %d bytes, in quarantine", s.Name, u.name, u.size)
	}
}

// storeUpload puts a received file in the store, in quarantine.
func (s *Shelf) storeUpload(ctx context.Context, u upload) error {
	// stored by a run that ended before removing it from the inbox
	if n, err := s.records().CountDocuments(ctx, bson.M{"_id": u.id}); err != nil || n > 0 {
		return err
	}
	f, err := os.Open(u.file)
	if err != nil {
		return err
	}
	defer f.Close()
	id := u.id
	bucket := s.bucket()
	hash := sha256.New()
	fileID, err := bucket.UploadFromStream(ctx, u.name, io.TeeReader(f, hash),
		options.GridFSUpload().SetMetadata(bson.M{"recordId": id}))
	if err != nil {
		return err
	}
	discard := func(cause error) error {
		c, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		bucket.Delete(c, fileID)
		return cause
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	back := &meter{w: io.Discard, hash: sha256.New(), limit: u.size}
	if _, err := bucket.DownloadToStream(ctx, fileID, back); err != nil {
		return discard(err)
	}
	if back.n != u.size || hex.EncodeToString(back.hash.Sum(nil)) != sum {
		return discard(errors.New("the stored copy does not match the file received"))
	}
	if _, err := s.db.Collection(BucketName+".files").UpdateOne(ctx,
		bson.M{"_id": fileID}, bson.M{"$set": bson.M{"metadata.sha256": sum}}); err != nil {
		return discard(err)
	}

	_, ext, isRecord := splitRecord(u.name)
	content := bson.M{"type": "file", "part": strings.TrimPrefix(ext, ".")}
	if isRecord {
		content["type"] = "comtrade"
	}
	key, err := s.recordKey(ctx, u)
	if err != nil {
		return discard(err)
	}
	now := time.Now()
	_, err = s.records().InsertOne(ctx, bson.M{
		"_id": id, "name": u.name, "direction": "received", "status": "quarantine",
		"protocolDriver": s.Driver, "protocolConnectionNumber": s.Number,
		"connectionName": s.Name, "group1": s.Settings.Group1,
		"sourcePath": "/" + u.name, "sourceTime": u.at, "sourceDeletedAt": nil,
		"size": u.size, "sha256": sum, "fileId": fileID, "recordKey": key, "content": content,
		"verifiedAt": now, "publishedTo": bson.A{}, "keep": false,
		"createdAt": now, "createdBy": "remote client", "error": "",
	})
	if err != nil {
		return discard(err)
	}
	return nil
}

// recordKey joins the parts of a record uploaded one after the other.
func (s *Shelf) recordKey(ctx context.Context, u upload) (string, error) {
	stem, ext, isRecord := splitRecord(u.name)
	key := fmt.Sprintf("r|%d|%s|%d", s.Number, strings.ToLower(stem), u.at.UnixNano())
	if !isRecord {
		return key, nil
	}
	cur, err := s.records().Find(ctx, bson.M{
		"protocolConnectionNumber": s.Number, "direction": "received",
		// when it was received, which can be long before it was stored
		"sourceTime": bson.M{"$gt": u.at.Add(-uploadRecordWindow), "$lt": u.at.Add(uploadRecordWindow)},
	}, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}))
	if err != nil {
		return "", err
	}
	var docs []bson.M
	if err := cur.All(ctx, &docs); err != nil {
		return "", err
	}
	part := func(d bson.M) (string, string) {
		st, e, _ := splitRecord(jsmongo.GetString(d, "name", ""))
		return st, e
	}
	for _, d := range docs {
		if st, _ := part(d); !strings.EqualFold(st, stem) {
			continue
		}
		k := jsmongo.GetString(d, "recordKey", "")
		if !slices.ContainsFunc(docs, func(o bson.M) bool {
			_, e := part(o)
			return jsmongo.GetString(o, "recordKey", "") == k && e == ext
		}) {
			return k, nil
		}
	}
	return key, nil
}

// count reads how much of the quota the stored uploads take.
func (s *Shelf) count(ctx context.Context) error {
	if !s.Settings.AllowUpload {
		return nil
	}
	cur, err := s.records().Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.M{
			"protocolConnectionNumber": s.Number, "direction": "received",
			"status": bson.M{"$in": bson.A{"quarantine", "stored"}},
		}}},
		{{Key: "$group", Value: bson.M{"_id": nil, "bytes": bson.M{"$sum": "$size"}, "files": bson.M{"$sum": 1}}}},
	})
	if err != nil {
		return err
	}
	var out []bson.M
	if err := cur.All(ctx, &out); err != nil {
		return err
	}
	var bytes int64
	var files int
	if len(out) > 0 {
		bytes = int64(jsmongo.GetDouble(out[0], "bytes", 0))
		files = jsmongo.GetInt(out[0], "files", 0)
	}
	s.mu.Lock()
	s.usedBytes, s.usedFiles = bytes, files
	s.mu.Unlock()
	return nil
}

// numbered makes a name free by adding a number before its extension.
func numbered(name string, taken map[string]bool) string {
	ext := path.Ext(name)
	out := name
	for n := 2; taken[strings.ToLower(out)]; n++ {
		out = fmt.Sprintf("%s_%d%s", strings.TrimSuffix(name, ext), n, ext)
	}
	return out
}

// publish makes the served folder hold the files published to the connection.
func (s *Shelf) publish(ctx context.Context) error {
	cur, err := s.records().Find(ctx,
		bson.M{"publishedTo": s.Number, "status": "stored"},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: 1}, {Key: "_id", Value: 1}}).
			SetProjection(bson.M{"name": 1, "fileId": 1, "sourceTime": 1}))
	if err != nil {
		return err
	}
	var docs []bson.M
	if err := cur.All(ctx, &docs); err != nil {
		return err
	}

	wanted := map[bson.ObjectID]bool{}
	for _, d := range docs {
		id, _ := d["_id"].(bson.ObjectID)
		wanted[id] = true
	}

	// withdrawals first: a file that cannot be copied must not keep them served
	s.mu.Lock()
	names := map[bson.ObjectID]string{}
	taken := map[string]bool{}
	for name, id := range s.published {
		if !wanted[id] {
			// an open file stays readable until it is closed, except on
			// Windows, where the next pass tries again
			if err := os.Remove(filepath.Join(s.public, name)); err == nil || errors.Is(err, fs.ErrNotExist) {
				delete(s.published, name)
				continue
			}
		}
		names[id] = name
		taken[strings.ToLower(name)] = true
	}
	s.mu.Unlock()

	var failed []error
	for _, d := range docs {
		id, _ := d["_id"].(bson.ObjectID)
		if names[id] != "" {
			continue
		}
		name, ok := ServedName(jsmongo.GetString(d, "name", ""))
		fileID, isID := d["fileId"].(bson.ObjectID)
		if !ok || !isID {
			continue
		}
		name = numbered(name, taken)
		if err := s.copyOut(ctx, fileID, name, jsmongo.GetTime(d, "sourceTime")); err != nil {
			failed = append(failed, fmt.Errorf("publishing %q: %w", name, err))
			continue
		}
		taken[strings.ToLower(name)] = true
		s.mu.Lock()
		// not one withdrawn by a client since the query
		if slices.Contains(s.removed, id) {
			os.Remove(filepath.Join(s.public, name))
		} else {
			s.published[name] = id
		}
		s.mu.Unlock()
	}
	return errors.Join(failed...)
}

func (s *Shelf) copyOut(ctx context.Context, fileID bson.ObjectID, name string, modified time.Time) error {
	tmp, err := os.CreateTemp(s.staging, "copy-*")
	if err != nil {
		return err
	}
	_, err = s.bucket().DownloadToStream(ctx, fileID, tmp)
	err = errors.Join(err, tmp.Close())
	if err == nil && !modified.IsZero() {
		err = os.Chtimes(tmp.Name(), modified, modified)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(s.public, name))
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}
