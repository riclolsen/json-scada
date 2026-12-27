/*
 * IEC 61850 MMS Server driver for {json:scada}, in Go.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 */

// The MMS file services of the server: the files published to the connection,
// and uploads (SetFile) into quarantine. The folders and the database are kept
// by go-common/jsfiles.

package main

import (
	"context"
	"io"
	"io/fs"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jsfiles"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

// uploadHold is how long a completed upload waits before it is stored: the
// library closes a failed one and only then removes it.
const uploadHold = 5 * time.Second

// mmsShelf is a server.WritableFS. It has one folder.
type mmsShelf struct{ shelf *jsfiles.Shelf }

func (m mmsShelf) Open(name string) (fs.File, error) {
	f, err := m.shelf.Open(name)
	if err != nil {
		// not the local path of the cache
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return f, nil
}

func (m mmsShelf) ReadDir(name string) ([]fs.DirEntry, error) {
	if name != "." {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	files := m.shelf.Files()
	out := make([]fs.DirEntry, len(files))
	for i, info := range files {
		out[i] = fs.FileInfoToDirEntry(info)
	}
	return out, nil
}

func (m mmsShelf) Create(name string) (io.WriteCloser, error) {
	u, err := m.shelf.Create(name, 0)
	if err != nil {
		if err == jsfiles.ErrExists {
			return nil, fs.ErrExist
		}
		return nil, err
	}
	return u, nil
}

// Remove discards an upload that failed or was just made, or else withdraws a
// published file.
func (m mmsShelf) Remove(name string) error {
	if m.shelf.Discard(name) {
		return nil
	}
	return m.shelf.Remove(name)
}

// startShelf serves files on the connection when it enables them.
func startShelf(ctx context.Context, db *mongo.Database, conn *ServerConnection) (*jsfiles.Shelf, error) {
	if !conn.Files.Enabled {
		return nil, nil
	}
	shelf, err := jsfiles.NewShelf(db, ProtocolDriverName, conn.ProtocolConnectionNumber, conn.Name, conn.Files)
	if err != nil {
		return nil, err
	}
	shelf.Hold = uploadHold
	conn.Shelf = shelf
	go shelf.Run(ctx)
	return shelf, nil
}
