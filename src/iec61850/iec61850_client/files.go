/*
 * IEC 61850 MMS Client driver for {json:scada}, in Go.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 */

// File transfer (MMS file services) on the association of a connection. The
// queue, the storage and the automatic retrieval are in go-common/jsfiles.

package main

import (
	"context"
	"io"
	"path"
	"strings"
	"sync"

	"github.com/riclolsen/json-scada/src/go-common/jsfiles"

	"github.com/dscsystems/go-iec61850/mms"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// fileNames remembers how an IED names the files whose names had to be
// normalised, so that requests use its own spelling.
type fileNames struct{ m sync.Map }

func (n *fileNames) original(name string) string {
	if v, ok := n.m.Load(strings.TrimPrefix(name, "/")); ok {
		return v.(string)
	}
	return name
}

type mmsFiles struct {
	conn *Iec61850Connection
}

func (mmsFiles) Capabilities() jsfiles.Caps {
	return jsfiles.Caps{List: true, Read: true, Delete: true, Write: true}
}

// fileEntry gives a directory entry "/" separators and a full path. IEDs answer
// with the name alone or with the whole path, with "/" or "\", and mark folders
// with a trailing separator, or not at all.
func fileEntry(dir string, e mms.FileEntry) (jsfiles.Entry, bool) {
	name := strings.ReplaceAll(e.Name, "\\", "/")
	isDir := strings.HasSuffix(name, "/")
	name = strings.TrimRight(name, "/")
	dir = strings.TrimRight(dir, "/")
	full := name
	trimmedDir := strings.TrimLeft(dir, "/")
	if trimmedDir != "" && !strings.HasPrefix(strings.TrimLeft(name, "/"), trimmedDir+"/") {
		full = dir + "/" + strings.TrimLeft(name, "/")
	}
	base := path.Base(full)
	if base == "." || base == ".." || base == "/" || base == "" {
		return jsfiles.Entry{}, false
	}
	// an unmarked folder: no size and no extension
	isDir = isDir || (e.Size == 0 && path.Ext(base) == "")
	return jsfiles.Entry{
		Name:  base,
		Path:  full,
		Size:  int64(e.Size),
		Time:  e.LastModified,
		IsDir: isDir,
	}, true
}

func (f mmsFiles) List(ctx context.Context, dir string) ([]jsfiles.Entry, error) {
	cli := f.conn.Client()
	if cli == nil {
		return nil, jsfiles.ErrNotConnected
	}
	entries, err := cli.FileDirectory(ctx, f.conn.fileNames.original(dir))
	if err != nil {
		return nil, err
	}
	out := make([]jsfiles.Entry, 0, len(entries))
	for _, e := range entries {
		entry, ok := fileEntry(dir, e)
		if !ok {
			continue
		}
		// a server that answers with whole paths is asked with its own
		if raw := strings.TrimLeft(e.Name, "/\\"); strings.ContainsAny(raw, "/\\") {
			f.conn.fileNames.m.Store(strings.TrimPrefix(entry.Path, "/"), e.Name)
		}
		out = append(out, entry)
	}
	return out, nil
}

func (f mmsFiles) Read(ctx context.Context, name string, offset int64, dst io.Writer) error {
	cli := f.conn.Client()
	if cli == nil {
		return jsfiles.ErrNotConnected
	}
	if offset != 0 {
		return jsfiles.ErrNotSupported
	}
	r, err := cli.OpenFile(ctx, f.conn.fileNames.original(name))
	if err != nil {
		return err
	}
	defer r.Close()
	_, err = io.Copy(dst, r)
	return err
}

// Write is SetFile: the IED reads the file back from this client, and refuses
// a name that exists.
func (f mmsFiles) Write(ctx context.Context, name string, src io.Reader, size int64) error {
	cli := f.conn.Client()
	if cli == nil {
		return jsfiles.ErrNotConnected
	}
	data, err := io.ReadAll(io.LimitReader(src, size))
	if err != nil {
		return err
	}
	return cli.SetFile(ctx, name, data)
}

func (f mmsFiles) Delete(ctx context.Context, name string) error {
	cli := f.conn.Client()
	if cli == nil {
		return jsfiles.ErrNotConnected
	}
	return cli.DeleteFile(ctx, f.conn.fileNames.original(name))
}

// fileManager builds the file work of the connections that enable it.
func fileManager(db *mongo.Database, instance int, node string, conns []*Iec61850Connection) *jsfiles.Manager {
	m := &jsfiles.Manager{
		DB:       db,
		Driver:   ProtocolDriverName,
		Instance: instance,
		Node:     node,
		Active:   func() bool { return redundancy.Active() },
	}
	for _, conn := range conns {
		if !conn.Files.Enabled {
			continue
		}
		m.Add(&jsfiles.Connection{
			Number:   conn.ProtocolConnectionNumber,
			Name:     conn.Name,
			Settings: conn.Files,
			Open: func(context.Context) (jsfiles.Remote, func(), error) {
				cli := conn.Client()
				if cli == nil || cli.State() != mms.StateConnected {
					return nil, nil, jsfiles.ErrNotConnected
				}
				return mmsFiles{conn}, func() {}, nil
			},
		})
	}
	return m
}
