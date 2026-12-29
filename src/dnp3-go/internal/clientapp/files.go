/*
 * DNP3 Client Protocol driver for {json:scada}, in Go.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 */

// File transfer (object group 70) on the master session of a connection. The
// queue, the storage and the automatic retrieval are in go-common/jsfiles.
//
// A DNP3 transfer owns the session until it ends, so a command interrupts it
// (executeCommand). The content goes through a temporary file: the library
// reads and writes it on the session goroutine, which must not wait for the
// database.

package clientapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"strings"
	"sync"

	"dnp3-go/internal/dnp3util"

	"github.com/riclolsen/json-scada/src/go-common/jsfiles"

	dnp3 "github.com/dscsystems/go-dnp3"
	"github.com/dscsystems/go-dnp3/master"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type dnp3Files struct {
	session *master.Session
	maxSize int64
}

func (dnp3Files) Capabilities() jsfiles.Caps {
	return jsfiles.Caps{List: true, Read: true, Delete: true, Write: true}
}

func fileError(err error) error {
	if errors.Is(err, dnp3.ErrNotSupported) {
		return fmt.Errorf("%w: %v", jsfiles.ErrNotSupported, err)
	}
	return err
}

// fileEntry gives a directory entry its full path. Outstations answer with the
// name alone or with the whole path, with "/" or "\".
func fileEntry(dir string, e dnp3.FileInfo) (jsfiles.Entry, bool) {
	name := path.Base(strings.TrimRight(strings.ReplaceAll(e.Name, "\\", "/"), "/"))
	if name == "." || name == ".." || name == "/" || strings.ContainsRune(name, 0) {
		return jsfiles.Entry{}, false
	}
	return jsfiles.Entry{
		Name:  name,
		Path:  path.Join("/", dir, name),
		Size:  int64(e.Size),
		Time:  e.Created,
		IsDir: e.IsDir(),
	}, true
}

func (f dnp3Files) List(ctx context.Context, dir string) ([]jsfiles.Entry, error) {
	if dir == "" {
		dir = "/"
	}
	entries, err := f.session.ReadDirectory(ctx, dir)
	if err != nil {
		return nil, fileError(err)
	}
	out := make([]jsfiles.Entry, 0, len(entries))
	for _, e := range entries {
		if entry, ok := fileEntry(dir, e); ok {
			out = append(out, entry)
		}
	}
	return out, nil
}

// cappedWriter stops a device that sends more than the size limit.
type cappedWriter struct {
	w    io.Writer
	left int64
}

func (c *cappedWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > c.left {
		return 0, errors.New("the file is larger than the limit of the connection")
	}
	c.left -= int64(len(p))
	return c.w.Write(p)
}

// spool is a temporary file, removed by done.
func spool() (file *os.File, done func(), err error) {
	file, err = os.CreateTemp("", "jsdnp3file-*")
	if err != nil {
		return nil, nil, err
	}
	return file, func() {
		file.Close()
		os.Remove(file.Name())
	}, nil
}

func (f dnp3Files) Read(ctx context.Context, name string, offset int64, dst io.Writer) error {
	if offset != 0 {
		return jsfiles.ErrNotSupported
	}
	tmp, done, err := spool()
	if err != nil {
		return err
	}
	defer done()
	if _, err := f.session.ReadFile(ctx, name, &cappedWriter{tmp, f.maxSize}); err != nil {
		return fileError(err)
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, err = io.Copy(dst, tmp)
	return err
}

func (f dnp3Files) Write(ctx context.Context, name string, src io.Reader, size int64) error {
	if size < 0 || size > math.MaxUint32 {
		return errors.New("the file is too large for DNP3")
	}
	tmp, done, err := spool()
	if err != nil {
		return err
	}
	defer done()
	if _, err := io.CopyN(tmp, src, size); err != nil {
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return fileError(f.session.WriteFile(ctx, name, tmp, uint32(size)))
}

func (f dnp3Files) Delete(ctx context.Context, name string) error {
	return fileError(f.session.DeleteFile(ctx, name))
}

// fileManager builds the file work of the connections that enable it, or nil.
// Stations of one line take turns.
func (e *Engine) fileManager(db *mongo.Database, node string) *jsfiles.Manager {
	m := &jsfiles.Manager{
		DB:       db,
		Driver:   ProtocolDriverName,
		Instance: e.instanceNumber,
		Node:     node,
		Active:   e.redundancy.Active,
	}
	lines := map[*dnp3util.Group]*sync.Mutex{}
	for _, conn := range e.conns {
		if !conn.Files.Enabled {
			continue
		}
		if lines[conn.Group] == nil {
			lines[conn.Group] = &sync.Mutex{}
		}
		m.Add(&jsfiles.Connection{
			Number:   conn.ProtocolConnectionNumber,
			Name:     conn.Name,
			Settings: conn.Files,
			Line:     lines[conn.Group],
			Open: func(context.Context) (jsfiles.Remote, func(), error) {
				session := conn.Session()
				if session == nil || !conn.Connected() {
					return nil, nil, jsfiles.ErrNotConnected
				}
				return dnp3Files{session: session, maxSize: conn.Files.MaxFileSize}, func() {}, nil
			},
		})
	}
	return m
}
