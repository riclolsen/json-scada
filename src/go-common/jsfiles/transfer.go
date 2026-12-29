package jsfiles

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

const (
	maxListEntries    = 10000
	maxRecursiveDepth = 4
	defaultMaxTotalMB = 5120
	// a device waits for its acknowledgement while a file is stored
	storeTimeout = 10 * time.Second
	// parts of one record are written by a device within this time of each other
	recordWindow = time.Hour
)

// job is one request being executed.
type job struct {
	m   *Manager
	c   *Connection
	req bson.M

	mu    sync.Mutex
	file  int
	files int
	bytes int64
	size  int64
}

func (j *job) progress() bson.M {
	j.mu.Lock()
	defer j.mu.Unlock()
	return bson.M{"file": j.file, "files": j.files, "bytes": j.bytes, "size": j.size}
}

func (j *job) startFile(n, of int, size int64) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.file, j.files, j.bytes, j.size = n, of, 0, size
}

// received notes the bytes of the current file.
func (j *job) received(n int64) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.bytes = n
}

func (j *job) execute(ctx context.Context) (result bson.M, err error) {
	remote, release, err := j.c.Open(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	params := jsmongo.GetDoc(j.req, "params")

	switch typ := jsmongo.GetString(j.req, "type", ""); typ {
	case "test":
		return j.test(ctx, remote)
	case "list":
		return j.list(ctx, remote, jsmongo.GetString(params, "path", ""))
	case "retrieve":
		return j.retrieve(ctx, remote, params)
	case "deleteSource":
		return j.deleteSource(ctx, remote, jsmongo.GetStringArray(params, "paths"))
	case "send":
		return j.send(ctx, remote, jsmongo.GetDocArray(params, "files"))
	default:
		return nil, fmt.Errorf("unknown request type %q", typ)
	}
}

func (j *job) firstDirectory() string {
	if len(j.c.Settings.Directories) > 0 {
		return j.c.Settings.Directories[0]
	}
	return ""
}

func (j *job) test(ctx context.Context, remote Remote) (bson.M, error) {
	caps := remote.Capabilities()
	res := bson.M{"capabilities": caps}
	if !caps.List {
		return res, nil
	}
	entries, err := remote.List(ctx, j.firstDirectory())
	if err != nil {
		return res, err
	}
	res["directory"] = j.firstDirectory()
	res["count"] = len(entries)
	res["entries"] = entries[:min(len(entries), 100)]
	return res, nil
}

func (j *job) list(ctx context.Context, remote Remote, dir string) (bson.M, error) {
	if dir == "" {
		dir = j.firstDirectory()
	}
	dir, err := j.c.Settings.allowedPath(dir)
	if err != nil {
		return nil, err
	}
	entries, err := remote.List(ctx, dir)
	if err != nil {
		return nil, err
	}
	truncated := len(entries) > maxListEntries
	if truncated {
		entries = entries[:maxListEntries]
	}
	return bson.M{"directory": dir, "entries": entries, "truncated": truncated}, nil
}

// entriesOf describes the requested paths, listing each folder once. A path the
// listing does not show is still read, with unknown size and time.
func entriesOf(ctx context.Context, remote Remote, paths []string) []Entry {
	listed := map[string]map[string]Entry{}
	out := make([]Entry, 0, len(paths))
	for _, p := range paths {
		dir := path.Dir(p)
		if dir == "." {
			dir = ""
		}
		byPath, ok := listed[dir]
		if !ok {
			byPath = map[string]Entry{}
			entries, err := remote.List(ctx, dir)
			if err != nil {
				jslog.Log(jslog.LevelDetailed, "Files - list %s: %v", dir, err)
			}
			for _, e := range entries {
				byPath[strings.TrimPrefix(e.Path, "/")] = e
			}
			listed[dir] = byPath
		}
		e, ok := byPath[strings.TrimPrefix(p, "/")]
		if !ok {
			e = Entry{Name: path.Base(p), Path: p, Size: -1}
		}
		e.Path = p
		out = append(out, e)
	}
	return out
}

// recordOrder sorts the files of a record together, the configuration first.
func recordOrder(a, b Entry) int {
	stemA, extA, _ := splitRecord(a.Path)
	stemB, extB, _ := splitRecord(b.Path)
	if c := strings.Compare(stemA, stemB); c != 0 {
		return c
	}
	return recordExtensions[extA] - recordExtensions[extB]
}

func (j *job) retrieve(ctx context.Context, remote Remote, params bson.M) (bson.M, error) {
	if !remote.Capabilities().Read {
		return nil, ErrNotSupported
	}
	var paths []string
	for _, p := range jsmongo.GetStringArray(params, "paths") {
		p, err := j.c.Settings.allowedPath(p)
		if err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	auto := jsmongo.GetBool(params, "auto", false)
	// The web server authorized the deletion a person asked for. The setting of
	// the connection is only for the scheduled retrievals, which carry it here:
	// retrieving by hand must not delete anything by itself.
	deleteSource := jsmongo.GetBool(params, "deleteSource", false) &&
		(!auto || j.c.Settings.DeleteSourceAfterStore)
	incomplete := jsmongo.GetStringArray(params, "incomplete")

	entries := entriesOf(ctx, remote, paths)
	slices.SortStableFunc(entries, recordOrder)

	var files bson.A
	var failures []string
	for i, e := range entries {
		if err := ctx.Err(); err != nil {
			return bson.M{"files": files}, err
		}
		j.startFile(i+1, len(entries), e.Size)
		res := bson.M{"path": e.Path}
		stored, err := j.retrieveOne(ctx, remote, e, auto, slices.Contains(incomplete, e.Path))
		if err != nil {
			if ctx.Err() != nil {
				return bson.M{"files": files}, err
			}
			res["error"] = err.Error()
			failures = append(failures, e.Name+": "+err.Error())
		} else {
			res["size"] = stored
			// only now, with a verified copy, may the source be removed
			if deleteSource {
				err := unchanged(ctx, remote, e)
				if err == nil {
					err = j.removeSource(ctx, remote, e.Path)
				}
				if err != nil {
					res["deleteError"] = err.Error()
					failures = append(failures, e.Name+": not deleted on the device: "+err.Error())
				} else {
					res["deleted"] = true
				}
			}
		}
		files = append(files, res)
	}
	if err := j.m.pairRecords(ctx, j.c.Number); err != nil {
		// the files are stored; only their grouping is missing until the next time
		jslog.Log(jslog.LevelBasic, "%s - Files: grouping records: %v", j.c.Name, err)
	}
	if len(failures) > 0 {
		return bson.M{"files": files}, errors.New(strings.Join(failures, "; "))
	}
	return bson.M{"files": files}, nil
}

// unchanged tells, before the file e is deleted on the device, that the device
// still shows the file that was read and not another under its name.
func unchanged(ctx context.Context, remote Remote, e Entry) error {
	if !remote.Capabilities().List {
		return nil
	}
	dir := path.Dir(e.Path)
	if dir == "." {
		dir = ""
	}
	entries, err := remote.List(ctx, dir)
	if err != nil {
		return fmt.Errorf("the file could not be checked again: %w", err)
	}
	for _, now := range entries {
		if strings.TrimPrefix(now.Path, "/") == strings.TrimPrefix(e.Path, "/") && signature(now) != signature(e) {
			return errors.New("the file changed on the device since it was read")
		}
	}
	return nil
}

// verifyStored reads the stored content of a record and compares it with what
// was received. It returns its size.
func (m *Manager) verifyStored(ctx context.Context, rec bson.M) (int64, error) {
	fileID, ok := rec["fileId"].(bson.ObjectID)
	if !ok {
		return 0, errors.New("no content")
	}
	size := int64(jsmongo.GetDouble(rec, "size", 0))
	back := &meter{w: io.Discard, hash: sha256.New(), limit: size}
	if _, err := m.bucket().DownloadToStream(ctx, fileID, back); err != nil {
		return 0, err
	}
	if back.n != size || hex.EncodeToString(back.hash.Sum(nil)) != jsmongo.GetString(rec, "sha256", "") {
		return 0, errors.New("the stored copy does not match")
	}
	return size, nil
}

func (j *job) removeSource(ctx context.Context, remote Remote, p string) error {
	if !j.c.Settings.AllowDelete {
		return errors.New("deleting on this device is not allowed by the connection")
	}
	if !remote.Capabilities().Delete {
		return ErrNotSupported
	}
	if err := remote.Delete(ctx, p); err != nil {
		return err
	}
	f := bson.M{"protocolConnectionNumber": j.c.Number, "direction": "retrieved", "sourcePath": p}
	// a copy deleted by a person was kept only while the source had the file
	gone := bson.M{}
	for k, v := range f {
		gone[k] = v
	}
	gone["status"] = "deleted"
	if _, err := j.m.records().DeleteMany(ctx, gone); err != nil {
		return err
	}
	_, err := j.m.records().UpdateMany(ctx, f, bson.M{"$set": bson.M{"sourceDeletedAt": time.Now()}})
	return err
}

func (j *job) deleteSource(ctx context.Context, remote Remote, paths []string) (bson.M, error) {
	var files bson.A
	var failures []string
	for i, p := range paths {
		p, err := j.c.Settings.allowedPath(p)
		if err == nil {
			j.startFile(i+1, len(paths), 0)
			err = j.removeSource(ctx, remote, p)
		}
		res := bson.M{"path": p}
		if err != nil {
			res["error"] = err.Error()
			failures = append(failures, p+": "+err.Error())
		}
		files = append(files, res)
	}
	if len(failures) > 0 {
		return bson.M{"files": files}, errors.New(strings.Join(failures, "; "))
	}
	return bson.M{"files": files}, nil
}

func (m *Manager) bucket() *mongo.GridFSBucket {
	return m.DB.GridFSBucket(options.GridFSBucket().
		SetName(BucketName).
		SetWriteConcern(writeconcern.Majority()))
}

// meter counts and hashes what passes, and refuses to go past the limit, so
// that a device declaring a wrong size cannot fill the database.
type meter struct {
	w     io.Writer
	hash  hash.Hash
	n     int64
	limit int64
	job   *job
}

var errTooLarge = errors.New("the file is larger than the limit of the connection")

func (w *meter) Write(p []byte) (int, error) {
	if w.n+int64(len(p)) > w.limit {
		return 0, errTooLarge
	}
	n, err := w.w.Write(p)
	w.n += int64(n)
	if w.hash != nil {
		w.hash.Write(p[:n])
	}
	if w.job != nil {
		w.job.mu.Lock()
		w.job.bytes = w.n
		w.job.mu.Unlock()
	}
	return n, err
}

// spaceFor checks the total size limit: automatic retrieval stops at it, a
// request of a person may go 10% over.
func (m *Manager) spaceFor(ctx context.Context, size int64, auto bool) error {
	var settings bson.M
	err := m.DB.Collection("systemSettings").FindOne(ctx, bson.M{"key": "global"}).Decode(&settings)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return err
	}
	limit := jsmongo.GetDouble(settings, "filesMaxTotalMB", defaultMaxTotalMB) * 1024 * 1024
	if !auto {
		limit *= 1.1
	}
	cur, err := m.records().Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"fileId": bson.M{"$ne": nil}}}},
		{{Key: "$group", Value: bson.M{"_id": nil, "bytes": bson.M{"$sum": "$size"}}}},
	})
	if err != nil {
		return err
	}
	var total []bson.M
	if err := cur.All(ctx, &total); err != nil {
		return err
	}
	used := 0.0
	if len(total) > 0 {
		used = jsmongo.GetDouble(total[0], "bytes", 0)
	}
	if used+float64(max(size, 0)) > limit {
		return errors.New("the storage limit of transferred files is reached")
	}
	return nil
}

// recordKey gives the files of one COMTRADE record the same key: that of the
// newest entry with the same name that still lacks this part.
func (m *Manager) recordKey(ctx context.Context, conn int, e Entry) (string, error) {
	stem, ext, isRecord := splitRecord(e.Path)
	stamp := int64(0)
	if !e.Time.IsZero() {
		stamp = e.Time.Unix()
	}
	key := fmt.Sprintf("%d|%s|%d", conn, stem, stamp)
	if !isRecord {
		return fmt.Sprintf("%d|%s|%d", conn, e.Path, stamp), nil
	}
	cur, err := m.records().Find(ctx, bson.M{
		"protocolConnectionNumber": conn,
		"direction":                "retrieved",
		"sourcePath": bson.M{
			"$regex":   "^" + regexp.QuoteMeta(stem) + `\.(cfg|cff|hdr|inf|dat)$`,
			"$options": "i",
		},
	}, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "_id", Value: -1}}))
	if err != nil {
		return "", err
	}
	var docs []bson.M
	if err := cur.All(ctx, &docs); err != nil {
		return "", err
	}
	// a recorder reuses names: only an entry written about the same time can be
	// of the same record
	near := func(d bson.M) bool {
		at := jsmongo.GetTime(d, "sourceTime")
		if e.Time.IsZero() || at.Year() <= 1970 {
			return time.Since(jsmongo.GetTime(d, "createdAt")) <= recordWindow
		}
		return e.Time.Sub(at).Abs() <= recordWindow
	}
	for _, d := range docs {
		if !near(d) {
			continue
		}
		k := jsmongo.GetString(d, "recordKey", "")
		taken := slices.ContainsFunc(docs, func(o bson.M) bool {
			_, oExt, _ := splitRecord(jsmongo.GetString(o, "sourcePath", ""))
			return jsmongo.GetString(o, "recordKey", "") == k && oExt == ext
		})
		if !taken {
			return k, nil
		}
	}
	if len(docs) > 0 && stamp == 0 {
		// no device time to tell two records of one name apart
		key = fmt.Sprintf("%d|%s|%d", conn, stem, time.Now().Unix())
	}
	return key, nil
}

// identity is what makes a file of a device the same file. The size counts
// unless the device does not tell it, which a time makes up for.
func identity(conn int, e Entry) bson.M {
	f := bson.M{
		"protocolConnectionNumber": conn,
		"direction":                "retrieved",
		"sourcePath":               e.Path,
		"sourceTime":               nil,
	}
	if !e.Time.IsZero() {
		f["sourceTime"] = e.Time.UTC().Truncate(time.Millisecond)
	}
	if e.Size >= 0 || e.Time.IsZero() {
		f["size"] = e.Size
	}
	return f
}

// retrieveOne reads one file into the store and verifies the stored copy. It
// returns the size stored.
func (j *job) retrieveOne(ctx context.Context, remote Remote, e Entry, auto, incomplete bool) (int64, error) {
	m, c := j.m, j.c
	records := m.records()

	var old bson.M
	err := records.FindOne(ctx, identity(c.Number, e)).Decode(&old)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return 0, err
	}
	if old != nil && jsmongo.GetString(old, "status", "") == "stored" && !e.Time.IsZero() {
		// already stored, if the copy is still good: the source may be deleted
		// on the strength of this answer
		size, err := m.verifyStored(ctx, old)
		if err == nil {
			return size, nil
		}
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		jslog.Log(jslog.LevelBasic, "%s - Files: stored copy of %s: %v; reading it again", c.Name, e.Path, err)
		if _, err := records.UpdateOne(ctx, bson.M{"_id": old["_id"]},
			bson.M{"$set": bson.M{"verifiedAt": nil, "error": "verification failed"}}); err != nil {
			return 0, err
		}
	}
	if e.Size > c.Settings.MaxFileSize {
		return 0, errTooLarge
	}
	if err := m.spaceFor(ctx, e.Size, auto); err != nil {
		return 0, err
	}

	id := bson.NewObjectID()
	oldFile := any(nil)
	if old != nil {
		id, _ = old["_id"].(bson.ObjectID)
		oldFile = old["fileId"]
	} else {
		key, err := m.recordKey(ctx, c.Number, e)
		if err != nil {
			return 0, err
		}
		_, ext, isRecord := splitRecord(e.Path)
		content := bson.M{"type": "file", "part": strings.TrimPrefix(ext, ".")}
		if isRecord {
			content["type"] = "comtrade"
		}
		doc := identity(c.Number, e)
		doc["_id"] = id
		doc["size"] = e.Size
		doc["name"] = path.Base(e.Path)
		doc["status"] = "transferring"
		doc["protocolDriver"] = m.Driver
		doc["connectionName"] = c.Name
		doc["group1"] = c.Settings.Group1
		doc["sourceDeletedAt"] = nil
		doc["fileId"] = nil
		doc["sha256"] = ""
		doc["recordKey"] = key
		doc["content"] = content
		doc["verifiedAt"] = nil
		doc["publishedTo"] = bson.A{}
		doc["keep"] = false
		doc["createdAt"] = time.Now()
		doc["createdBy"] = jsmongo.GetString(j.req, "createdBy", "")
		doc["error"] = ""
		if _, err := records.InsertOne(ctx, doc); err != nil {
			return 0, err
		}
	}

	var size int64
	saved := false
	save := func(ctx context.Context, read func(dst io.Writer) error) error {
		n, sum, fileID, err := j.store(ctx, read, e, id)
		if err != nil {
			return err
		}
		set := bson.M{
			"status":     "stored",
			"size":       n,
			"sha256":     sum,
			"fileId":     fileID,
			"verifiedAt": time.Now(),
			"error":      "",
			"attempts":   0,
		}
		if incomplete {
			set["content.incomplete"] = true
		}
		endCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
		defer cancel()
		if _, err := records.UpdateOne(endCtx, bson.M{"_id": id}, bson.M{"$set": set}); err != nil {
			m.bucket().Delete(endCtx, fileID)
			return err
		}
		if f, ok := oldFile.(bson.ObjectID); ok {
			m.bucket().Delete(endCtx, f)
		}
		size, saved = n, true
		return nil
	}
	if a, ok := remote.(Acknowledger); ok {
		err = a.ReadStored(ctx, e.Path, j.received, func(data []byte) error {
			ctx, cancel := context.WithTimeout(ctx, storeTimeout)
			defer cancel()
			return save(ctx, func(dst io.Writer) error { _, err := dst.Write(data); return err })
		})
	} else {
		err = save(ctx, func(dst io.Writer) error { return remote.Read(ctx, e.Path, 0, dst) })
	}
	if saved {
		return size, nil // even if the acknowledgement was lost
	}
	if err == nil {
		err = errors.New("the driver gave no content")
	}
	// a copy stored before stays as it was
	if oldFile == nil {
		set := bson.M{"status": "failed", "error": err.Error()}
		update := bson.M{"$set": set}
		if ctx.Err() == nil {
			update["$inc"] = bson.M{"attempts": 1}
			set["failedAt"] = time.Now()
		}
		endCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		records.UpdateOne(endCtx, bson.M{"_id": id}, update)
	}
	return 0, err
}

// store streams what read gives into GridFS, then reads it back and compares.
func (j *job) store(ctx context.Context, read func(dst io.Writer) error, e Entry, record bson.ObjectID) (int64, string, bson.ObjectID, error) {
	var none bson.ObjectID
	bucket := j.m.bucket()
	up, err := bucket.OpenUploadStream(ctx, path.Base(e.Path),
		options.GridFSUpload().SetMetadata(bson.M{"recordId": record}))
	if err != nil {
		return 0, "", none, err
	}
	w := &meter{w: up, hash: sha256.New(), limit: j.c.Settings.MaxFileSize, job: j}
	err = read(w)
	if err == nil && e.Size >= 0 && w.n != e.Size {
		err = fmt.Errorf("received %d bytes of a file of %d", w.n, e.Size)
	}
	if err == nil {
		err = up.Close()
	}
	fileID, _ := up.FileID.(bson.ObjectID)
	if err != nil {
		up.Abort()
		return 0, "", none, err
	}
	sum := hex.EncodeToString(w.hash.Sum(nil))

	back := &meter{w: io.Discard, hash: sha256.New(), limit: w.n}
	_, err = bucket.DownloadToStream(ctx, fileID, back)
	if err == nil && (back.n != w.n || hex.EncodeToString(back.hash.Sum(nil)) != sum) {
		err = errors.New("the stored copy does not match the file received")
	}
	if err != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		bucket.Delete(cleanup, fileID)
		return 0, "", none, err
	}
	_, err = j.m.DB.Collection(BucketName+".files").UpdateOne(ctx,
		bson.M{"_id": fileID}, bson.M{"$set": bson.M{"metadata.sha256": sum}})
	if err != nil {
		bucket.Delete(context.WithoutCancel(ctx), fileID)
		return 0, "", none, err
	}
	return w.n, sum, fileID, nil
}

// send writes stored files to the device.
func (j *job) send(ctx context.Context, remote Remote, files []bson.M) (bson.M, error) {
	if !j.c.Settings.AllowSend {
		return nil, errors.New("sending to this device is not allowed by the connection")
	}
	if !remote.Capabilities().Write {
		return nil, ErrNotSupported
	}
	var results bson.A
	for i, f := range files {
		p, err := j.c.Settings.allowedPath(jsmongo.GetString(f, "path", ""))
		if err != nil {
			return bson.M{"files": results}, err
		}
		id, err := bson.ObjectIDFromHex(jsmongo.GetString(f, "recordId", ""))
		if err != nil {
			return bson.M{"files": results}, errors.New("invalid file id")
		}
		var rec bson.M
		if err := j.m.records().FindOne(ctx, bson.M{"_id": id, "status": "stored"}).Decode(&rec); err != nil {
			return bson.M{"files": results}, fmt.Errorf("stored file not found: %w", err)
		}
		fileID, ok := rec["fileId"].(bson.ObjectID)
		if !ok {
			return bson.M{"files": results}, errors.New("the file has no content")
		}
		size := int64(jsmongo.GetDouble(rec, "size", 0))
		j.startFile(i+1, len(files), size)
		stream, err := j.m.bucket().OpenDownloadStream(ctx, fileID)
		if err != nil {
			return bson.M{"files": results}, err
		}
		err = remote.Write(ctx, p, stream, size)
		stream.Close()
		if err != nil {
			return bson.M{"files": results}, fmt.Errorf("%s: %w", p, err)
		}
		results = append(results, bson.M{"path": p, "size": size})
	}
	return bson.M{"files": results}, nil
}
