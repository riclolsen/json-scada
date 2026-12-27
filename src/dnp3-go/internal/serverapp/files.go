/*
 * DNP3 Server Protocol driver for {json:scada}, in Go.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 */

// File transfer (object group 70) of an outstation: the files published to the
// connection, and uploads into quarantine. The folders and the database are
// kept by go-common/jsfiles, so these calls, made on the session goroutine,
// only touch local files.

package serverapp

import (
	"errors"
	"io"
	"io/fs"
	"math"

	"github.com/riclolsen/json-scada/src/go-common/jsfiles"

	dnp3 "github.com/dscsystems/go-dnp3"
	"github.com/dscsystems/go-dnp3/outstation"
)

// dnpShelf is an outstation.FileHandler. It has one folder.
type dnpShelf struct{ shelf *jsfiles.Shelf }

func isRoot(name string) bool { return name == "" || name == "/" || name == "." }

func fileInfoOf(info fs.FileInfo) dnp3.FileInfo {
	return dnp3.FileInfo{
		Name: info.Name(), Type: dnp3.FileTypeSimple,
		Size: uint32(min(info.Size(), math.MaxUint32)), Created: info.ModTime(),
		Permissions: dnp3.PermOwnerRead | dnp3.PermGroupRead | dnp3.PermWorldRead,
	}
}

func fileStatus(err error) dnp3.FileStatus {
	switch {
	case err == nil:
		return dnp3.FileSuccess
	case errors.Is(err, fs.ErrNotExist):
		return dnp3.FileNotFound
	case errors.Is(err, jsfiles.ErrExists):
		return dnp3.FileLocked
	}
	return dnp3.FilePermissionDenied
}

func (d dnpShelf) Info(name string) (dnp3.FileInfo, dnp3.FileStatus) {
	if isRoot(name) {
		return dnp3.FileInfo{Name: "/", Type: dnp3.FileTypeDirectory,
			Permissions: dnp3.PermOwnerRead | dnp3.PermGroupRead | dnp3.PermWorldRead}, dnp3.FileSuccess
	}
	f, err := d.shelf.Open(name)
	if err != nil {
		return dnp3.FileInfo{}, dnp3.FileNotFound
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return dnp3.FileInfo{}, dnp3.FileNotFound
	}
	return fileInfoOf(info), dnp3.FileSuccess
}

func (d dnpShelf) List(name string) ([]dnp3.FileInfo, dnp3.FileStatus) {
	if !isRoot(name) {
		return nil, dnp3.FileNotFound
	}
	files := d.shelf.Files()
	out := make([]dnp3.FileInfo, len(files))
	for i, info := range files {
		out[i] = fileInfoOf(info)
	}
	return out, dnp3.FileSuccess
}

func (d dnpShelf) OpenRead(name string) (io.ReadCloser, dnp3.FileInfo, dnp3.FileStatus) {
	info, status := d.Info(name)
	if status != dnp3.FileSuccess || info.IsDir() {
		return nil, dnp3.FileInfo{}, dnp3.FileNotFound
	}
	f, err := d.shelf.Open(name)
	if err != nil {
		return nil, dnp3.FileInfo{}, dnp3.FileNotFound
	}
	return f, info, dnp3.FileSuccess
}

func (d dnpShelf) OpenWrite(name string, mode dnp3.FileMode, size uint32) (io.WriteCloser, dnp3.FileStatus) {
	if mode != dnp3.FileModeWrite {
		return nil, dnp3.FileInvalidMode
	}
	u, err := d.shelf.Create(name, int64(size))
	if err != nil {
		return nil, fileStatus(err)
	}
	return u, dnp3.FileSuccess // Upload has Abort, for a write cut short
}

func (d dnpShelf) Delete(name string) dnp3.FileStatus { return fileStatus(d.shelf.Remove(name)) }

// filesConfig is the file transfer of a connection's outstation. With a user
// name on the connection, clients must sign in to open or delete a file.
func filesConfig(conn *Connection) outstation.FileConfig {
	if conn.shelf == nil {
		return outstation.FileConfig{}
	}
	cfg := outstation.FileConfig{Handler: dnpShelf{conn.shelf}}
	if conn.Username != "" {
		cfg.Authenticate = func(user, password string) bool {
			return user == conn.Username && password == conn.Password
		}
	}
	return cfg
}
