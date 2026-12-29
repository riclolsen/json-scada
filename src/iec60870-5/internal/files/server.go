/*
 * IEC 60870-5-101/104 server drivers for {json:scada} - files offered to masters
 * {json:scada} - Copyright (c) 2020 - 2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

package files

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"slices"
	"sync"
	"syscall"

	"github.com/riclolsen/go-iecp5/asdu"
	"github.com/riclolsen/go-iecp5/filetransfer"

	"iec60870-5/internal/model"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jsfiles"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

// transparentFile is the name of file of what has no number of its own.
const transparentFile asdu.NameOfFile = 1

// Server is what one 101/104 server connection offers to its masters: the
// files published to it and, when allowed, a place for theirs. It only touches
// local files (jsfiles.Shelf). A nil Server has file transfer off.
type Server struct {
	name     string
	settings jsfiles.ServeSettings
	shelf    *jsfiles.Shelf
	maxIoa   uint32

	mu sync.Mutex
	// addresses given to the published files, which masters know by number
	names map[fileID]string
	ids   map[string]fileID

	sessions map[asdu.Connect]*filetransfer.Outstation
}

type fileID struct {
	ioa asdu.InfoObjAddr
	nof asdu.NameOfFile
}

// NewServer returns the file service of a server connection, nil when it is
// not enabled, and starts keeping it in step with the database.
func NewServer(ctx context.Context, cfg jsconfig.Config, driver string, cc *model.ConnCfg, sizeOfIOA int) (*Server, error) {
	settings := jsfiles.ParseServeSettings(cc.FileTransferDoc())
	if !settings.Enabled {
		return nil, nil
	}
	_, db, err := jsmongo.ConnectAndWait(ctx, cfg)
	if err != nil {
		return nil, err
	}
	shelf, err := jsfiles.NewShelf(db, driver, int(cc.ProtocolConnectionNumber), cc.Name, settings)
	if err != nil {
		return nil, err
	}
	go shelf.Run(ctx)
	return newServer(cc.Name, settings, shelf, sizeOfIOA), nil
}

func newServer(name string, settings jsfiles.ServeSettings, shelf *jsfiles.Shelf, sizeOfIOA int) *Server {
	return &Server{name: name, settings: settings, shelf: shelf,
		maxIoa: uint32(1)<<(8*min(max(sizeOfIOA, 1), 3)) - 1,
		names:  map[fileID]string{}, ids: map[string]fileID{},
		sessions: map[asdu.Connect]*filetransfer.Outstation{}}
}

// CloseOnExit removes the local copies when the process is told to stop.
func CloseOnExit(servers []*Server) {
	servers = slices.DeleteFunc(servers, func(s *Server) bool { return s == nil })
	if len(servers) == 0 {
		return
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		for _, s := range servers {
			s.shelf.Close()
		}
		os.Exit(0)
	}()
}

// Handle takes the ASDUs of the file transfer of one session. It reports
// whether the ASDU was one.
func (s *Server) Handle(c asdu.Connect, a *asdu.ASDU) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	out := s.sessions[c]
	if out == nil {
		out = filetransfer.NewOutstation(s).
			SetAllowUpload(s.settings.AllowUpload).SetAllowDelete(s.settings.AllowRemoteDelete)
		out.Receiver().SetMaxFileSize(int(min(s.settings.MaxFileSize, asdu.LengthOfFileMax))).
			SetAcceptHandler(func(_ asdu.CommonAddr, e filetransfer.Entry) error {
				u, err := s.create(e.Ioa, e.Nof, int64(e.Size))
				if err == nil {
					err = u.Abort()
				}
				return err
			})
		s.sessions[c] = out
	}
	s.mu.Unlock()
	handled, err := out.Handle(c, a)
	if err != nil {
		jslog.Log(jslog.LevelBasic, "%s - Files: %v", s.name, err)
	}
	return handled
}

// Forget drops the transfers of a session that ended.
func (s *Server) Forget(c asdu.Connect) {
	if s == nil {
		return
	}
	s.mu.Lock()
	out := s.sessions[c]
	delete(s.sessions, c)
	s.mu.Unlock()
	if out != nil {
		out.Abort()
	}
}

// assign gives every published file an address and forgets the withdrawn ones.
// A name "<ioa>-<nof>", with an extension or not, is the address. Another name
// gets one computed from it, which stays the same over a restart. s.mu is held.
func (s *Server) assign(files []fs.FileInfo) {
	present := map[string]bool{}
	for _, f := range files {
		present[f.Name()] = true
	}
	for name, id := range s.ids {
		if !present[name] {
			delete(s.ids, name)
			delete(s.names, id)
		}
	}
	give := func(name string, id fileID) {
		s.ids[name], s.names[id] = id, name
		jslog.Log(jslog.LevelBasic, "%s - Files: %q is served as object address %d, file number %d",
			s.name, name, id.ioa, id.nof)
	}
	// the names that are addresses first
	for _, f := range files {
		ioa, nof, ok := parseName(f.Name())
		id := fileID{ioa, nof}
		if _, has := s.ids[f.Name()]; has || !ok || uint32(ioa) > s.maxIoa || nof == asdu.FileDefault || s.names[id] != "" {
			continue
		}
		give(f.Name(), id)
	}
	for _, f := range files {
		if _, has := s.ids[f.Name()]; has {
			continue
		}
		h := fnv.New32a()
		h.Write([]byte(f.Name()))
		ioa := h.Sum32() % s.maxIoa
		for range len(s.names) + 1 {
			id := fileID{asdu.InfoObjAddr(ioa + 1), transparentFile}
			if s.names[id] == "" {
				if ioa+1 <= s.maxIoa {
					give(f.Name(), id)
				}
				break
			}
			ioa = (ioa + 1) % s.maxIoa
		}
	}
}

// List implements filetransfer.Store.
func (s *Server) List() ([]filetransfer.Entry, error) {
	files := s.shelf.Files()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.assign(files)
	out := make([]filetransfer.Entry, 0, len(files))
	for _, f := range files {
		id, ok := s.ids[f.Name()]
		if !ok || f.Size() > asdu.LengthOfFileMax {
			continue // more than the protocol can transfer
		}
		out = append(out, filetransfer.Entry{Ioa: id.ioa, Nof: id.nof, Size: uint32(f.Size()), Time: f.ModTime()})
	}
	return out, nil
}

func (s *Server) nameOf(ioa asdu.InfoObjAddr, nof asdu.NameOfFile) (string, error) {
	if _, err := s.List(); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if name := s.names[fileID{ioa, nof}]; name != "" {
		return name, nil
	}
	return "", filetransfer.ErrFileNotFound
}

func notFound(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return filetransfer.ErrFileNotFound
	}
	return err
}

// Read implements filetransfer.Store.
func (s *Server) Read(ioa asdu.InfoObjAddr, nof asdu.NameOfFile) ([]byte, error) {
	name, err := s.nameOf(ioa, nof)
	if err != nil {
		return nil, err
	}
	f, err := s.shelf.Open(name)
	if err != nil {
		return nil, notFound(err)
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, asdu.LengthOfFileMax+1))
}

func (s *Server) create(ioa asdu.InfoObjAddr, nof asdu.NameOfFile, size int64) (*jsfiles.Upload, error) {
	if _, err := s.nameOf(ioa, nof); err == nil {
		return nil, jsfiles.ErrExists
	}
	return s.shelf.Create(fmt.Sprintf("%d-%d", ioa, nof), size)
}

// Write implements filetransfer.Store: a file sent by a master.
func (s *Server) Write(ioa asdu.InfoObjAddr, nof asdu.NameOfFile, data []byte) error {
	u, err := s.create(ioa, nof, int64(len(data)))
	if err != nil {
		return err
	}
	if _, err := u.Write(data); err != nil {
		u.Abort()
		return err
	}
	return u.Close()
}

// Delete implements filetransfer.Store: it withdraws the publication.
func (s *Server) Delete(ioa asdu.InfoObjAddr, nof asdu.NameOfFile) error {
	name, err := s.nameOf(ioa, nof)
	if err != nil {
		return err
	}
	return notFound(s.shelf.Remove(name))
}
