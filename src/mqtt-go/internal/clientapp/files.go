/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Messages of topicsAsFiles: GridFS files named as the topic. Only the latest
// one of each topic is kept, so only that one waits when the database is slow.

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// FileStore keeps files.
type FileStore interface {
	// Save stores a file in place of the older ones of its name.
	Save(ctx context.Context, name string, data []byte) error
}

// MongoFiles is the GridFS bucket fs.
type MongoFiles struct{ DB *mongo.Database }

// Save implements FileStore. The older versions are deleted after the new one
// is complete.
func (m MongoFiles) Save(ctx context.Context, name string, data []byte) error {
	bucket := m.DB.GridFSBucket()
	id, err := bucket.UploadFromStream(ctx, name, bytes.NewReader(data))
	if err != nil {
		return err
	}
	cur, err := bucket.Find(ctx, bson.M{"filename": name})
	if err != nil {
		return err
	}
	type file struct {
		ID         any       `bson:"_id"`
		UploadDate time.Time `bson:"uploadDate"`
	}
	var files []file
	if err := cur.All(ctx, &files); err != nil {
		return err
	}
	var own time.Time
	for _, f := range files {
		if f.ID == id {
			own = f.UploadDate
		}
	}
	for _, f := range files {
		// one stored later by another process stays
		if f.ID == id || f.UploadDate.After(own) {
			continue
		}
		if err := bucket.Delete(ctx, f.ID); err != nil {
			return err
		}
	}
	return nil
}

// Limits of the files that wait. A file longer than filesMaxBytes may only wait
// alone.
const (
	filesMax      = 10000
	filesMaxBytes = 128 << 20
)

type fileQueue struct {
	mu    sync.Mutex
	bytes int
	order []string
	data  map[string][]byte
	wake  chan struct{}
}

// put adds a file, or replaces the one that waits with its name. Past the limits
// the ones that wait for the longest are dropped. One put back (not replace) is
// older than the others: it goes only if there is room.
func (q *fileQueue) put(name string, data []byte, replace bool) (dropped int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	old, waits := q.data[name]
	if !replace {
		if waits {
			return 0
		}
		if len(q.order) > 0 && (len(q.order) >= filesMax || q.bytes+len(data) > filesMaxBytes) {
			return 1
		}
	}
	if !waits {
		q.order = append(q.order, name)
	}
	q.data[name] = data
	q.bytes += len(data) - len(old)
	for len(q.order) > 1 && (len(q.order) > filesMax || q.bytes > filesMaxBytes) {
		i := 0
		if q.order[0] == name {
			i = 1
		}
		q.bytes -= len(q.data[q.order[i]])
		delete(q.data, q.order[i])
		q.order = slices.Delete(q.order, i, i+1)
		dropped++
	}
	select {
	case q.wake <- struct{}{}:
	default:
	}
	return dropped
}

func (q *fileQueue) clear() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.order, q.data, q.bytes = nil, map[string][]byte{}, 0
}

// putFile leaves a file to be stored.
func (c *Connection) putFile(name string, data []byte, replace bool) {
	n := c.files.put(name, data, replace)
	if n == 0 {
		return
	}
	c.stat(func(s *Stats) { s.FilesDropped += int64(n) })
	c.messageError("files", errors.New("files dropped, too many wait for the database"))
}

func (q *fileQueue) take() (name string, data []byte, ok bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.order) == 0 {
		return "", nil, false
	}
	name = q.order[0]
	q.order = q.order[1:]
	data = q.data[name]
	delete(q.data, name)
	q.bytes -= len(data)
	return name, data, true
}

const saveTimeout = 60 * time.Second

// saveFiles stores the files received until ctx ends, then those that wait,
// within a short time.
func (c *Connection) saveFiles(ctx context.Context) {
	for {
		for {
			name, data, ok := c.files.take()
			if !ok {
				break
			}
			base, limit := ctx, saveTimeout
			if ctx.Err() != nil {
				base, limit = context.Background(), 3*time.Second
			}
			sctx, cancel := context.WithTimeout(base, limit)
			err := c.Files.Save(sctx, name, data)
			cancel()
			if err == nil {
				c.stat(func(s *Stats) { s.Files++ })
				continue
			}
			jslog.Log(jslog.LevelBasic, "%s: file %s not stored: %v", c.Cfg.Name, name, err)
			c.countError(err)
			if limit != saveTimeout {
				return
			}
			c.putFile(name, data, false) // unless a newer one came
			sleepCtx(ctx, 5*time.Second)
		}
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
		case <-c.files.wake:
		}
	}
}
