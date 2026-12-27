/*
 * IEC 60870-5-101/103/104 protocol drivers for {json:scada} - file transfer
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

// Package files connects the file services of go-iecp5 to go-common/jsfiles:
// the files of IEC 101/104 stations (Station), the files the 101/104 servers
// offer (Server) and the disturbance recordings of IEC 103 relays (Relay).
package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/riclolsen/go-iecp5/asdu"
	"github.com/riclolsen/go-iecp5/filetransfer"

	"iec60870-5/internal/model"

	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jsfiles"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

// answerTimeout is how long the next ASDU of a transfer may take. A section
// must fit in it, also on a slow serial line.
const answerTimeout = 60 * time.Second

// Run executes the file requests of the connections, on a database connection
// of its own. It returns at once when there is none.
func Run(ctx context.Context, cfg jsconfig.Config, driver string, instance int, active func() bool, conns []*jsfiles.Connection) {
	if len(conns) == 0 {
		return
	}
	_, db, err := jsmongo.ConnectAndWait(ctx, cfg)
	if err != nil {
		jslog.Log(jslog.LevelBasic, "Files - Error connecting to MongoDB: %v", err)
		return
	}
	m := &jsfiles.Manager{DB: db, Driver: driver, Instance: instance, Node: cfg.NodeName, Active: active}
	for _, c := range conns {
		m.Add(c)
	}
	m.Run(ctx)
}

// ClientSettings returns the file transfer settings of a client connection.
func ClientSettings(cc *model.ConnCfg) jsfiles.Settings {
	return jsfiles.ParseSettings(cc.FileTransferDoc())
}

// Station is the file service of one IEC 101/104 controlled station. A nil
// Station has file transfer off.
//
// A folder is a common address. A file is named by its information object
// address and its name of file (a number): "<ioa>-<nof>".
type Station struct {
	name     string
	ca       int
	settings jsfiles.Settings
	master   *filetransfer.Master

	mu sync.Mutex
	// announced holds the files stations offered by themselves: some have no
	// directory. The time is that of the announcement.
	announced map[string]jsfiles.Entry
}

// NewStation returns the file service of a client connection, nil when it is
// not enabled.
func NewStation(cc *model.ConnCfg) *Station {
	settings := ClientSettings(cc)
	if !settings.Enabled {
		return nil
	}
	s := &Station{name: cc.Name, ca: int(cc.RemoteLinkAddress), settings: settings,
		master: filetransfer.NewMaster(), announced: map[string]jsfiles.Entry{}}
	s.master.SetTimeout(answerTimeout)
	s.master.SetMaxFileSize(int(min(settings.MaxFileSize, asdu.LengthOfFileMax)))
	s.master.SetAnnounceHandler(s.announce)
	return s
}

func (s *Station) announce(ca asdu.CommonAddr, e filetransfer.Entry) {
	entry := entryOf(int(ca), int(e.Ioa), int(e.Nof), int64(e.Size))
	entry.Time = time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	// a station may repeat its offer until the file is fetched
	if old, ok := s.announced[entry.Path]; ok && old.Size == entry.Size {
		return
	}
	if len(s.announced) < 1000 {
		s.announced[entry.Path] = entry
		jslog.Log(jslog.LevelDetailed, "%s - Files: %s announced, %d bytes", s.name, entry.Path, entry.Size)
	}
}

// Handle takes the ASDUs of the file transfer. It reports whether the ASDU was
// one.
func (s *Station) Handle(c asdu.Connect, a *asdu.ASDU) bool {
	if s == nil || c == nil {
		return false
	}
	handled, err := s.master.Handle(c, a)
	if err != nil {
		jslog.Log(jslog.LevelDetailed, "%s - Files: %v", s.name, err)
	}
	return handled
}

// Abort ends the transfer in progress, when the connection is lost.
func (s *Station) Abort() {
	if s != nil {
		s.master.Abort()
	}
}

// Connection returns what the manager needs. link gives the active session, or
// nil.
func (s *Station) Connection(number int, link func() asdu.Connect) *jsfiles.Connection {
	return &jsfiles.Connection{Number: number, Name: s.name, Settings: s.settings,
		Open: func(context.Context) (jsfiles.Remote, func(), error) {
			c := link()
			if c == nil {
				return nil, nil, jsfiles.ErrNotConnected
			}
			return stationFiles{s, c}, func() {}, nil
		}}
}

func entryOf(ca, ioa, nof int, size int64) jsfiles.Entry {
	name := fmt.Sprintf("%d-%d", ioa, nof)
	return jsfiles.Entry{Name: name, Path: fmt.Sprintf("%d/%s", ca, name), Size: size}
}

// parseName reads "<ioa>-<nof>", with an extension or not.
func parseName(name string) (ioa asdu.InfoObjAddr, nof asdu.NameOfFile, ok bool) {
	name, _, _ = strings.Cut(name, ".")
	a, b, found := strings.Cut(name, "-")
	i, err1 := strconv.ParseUint(a, 10, 24)
	n, err2 := strconv.ParseUint(b, 10, 16)
	return asdu.InfoObjAddr(i), asdu.NameOfFile(n), found && err1 == nil && err2 == nil
}

// parsePath reads "<ca>/<ioa>-<nof>"; without a folder the file is on own.
func parsePath(p string, own int) (ca asdu.CommonAddr, ioa asdu.InfoObjAddr, nof asdu.NameOfFile, err error) {
	dir, name, found := strings.Cut(strings.Trim(p, "/"), "/")
	if !found {
		dir, name = strconv.Itoa(own), dir
	}
	n, caErr := strconv.ParseUint(dir, 10, 16)
	ioa, nof, ok := parseName(name)
	if caErr != nil || !ok || strings.Contains(name, ".") {
		return 0, 0, 0, fmt.Errorf("%q is not <common address>/<object address>-<file number>", p)
	}
	return asdu.CommonAddr(n), ioa, nof, nil
}

func fileError(err error) error {
	if errors.Is(err, filetransfer.ErrUnsupported) {
		return fmt.Errorf("%w: %v", jsfiles.ErrNotSupported, err)
	}
	return err
}

// stationFiles is the jsfiles.Remote of a station over one session.
type stationFiles struct {
	s *Station
	c asdu.Connect
}

func (stationFiles) Capabilities() jsfiles.Caps {
	return jsfiles.Caps{List: true, Read: true, Delete: true, Write: true}
}

func (f stationFiles) List(ctx context.Context, dir string) ([]jsfiles.Entry, error) {
	ca := f.s.ca
	if dir = strings.Trim(dir, "/"); dir != "" {
		n, err := strconv.ParseUint(dir, 10, 16)
		if err != nil {
			return nil, fmt.Errorf("%q is not a common address", dir)
		}
		ca = int(n)
	}
	infos, err := f.s.master.Directory(ctx, f.c, asdu.CommonAddr(ca))
	out := make([]jsfiles.Entry, 0, len(infos))
	if err != nil {
		if ctx.Err() == nil {
			f.s.mu.Lock()
			for p, e := range f.s.announced {
				if strings.HasPrefix(p, strconv.Itoa(ca)+"/") {
					out = append(out, e)
				}
			}
			f.s.mu.Unlock()
		}
		if len(out) == 0 {
			return nil, fileError(err)
		}
		return out, nil
	}
	for _, i := range infos {
		e := entryOf(ca, int(i.Ioa), int(i.Nof), int64(i.LengthOfFile))
		e.Time, e.IsDir = i.Time, i.Sof.IsDirectory
		out = append(out, e)
	}
	return out, nil
}

func (f stationFiles) ReadStored(ctx context.Context, name string, progress func(int64), store func([]byte) error) error {
	ca, ioa, nof, err := parsePath(name, f.s.ca)
	if err != nil {
		return err
	}
	_, err = f.s.master.Fetch(ctx, f.c, ca, ioa, nof, store, func(done, _ int) { progress(int64(done)) })
	if err == nil {
		f.s.mu.Lock()
		delete(f.s.announced, entryOf(int(ca), int(ioa), int(nof), 0).Path)
		f.s.mu.Unlock()
	}
	return fileError(err)
}

func (f stationFiles) Read(ctx context.Context, name string, offset int64, dst io.Writer) error {
	if offset != 0 {
		return jsfiles.ErrNotSupported
	}
	return f.ReadStored(ctx, name, func(int64) {}, func(data []byte) error {
		_, err := dst.Write(data)
		return err
	})
}

// Write sends a file. Its name may have an extension, which is not transmitted.
func (f stationFiles) Write(ctx context.Context, name string, src io.Reader, size int64) error {
	ca, ioa, nof, err := parsePath(strings.TrimSuffix(name, path.Ext(name)), f.s.ca)
	if err != nil {
		return err
	}
	if size < 0 || size > asdu.LengthOfFileMax {
		return filetransfer.ErrFileTooLarge
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(src, data); err != nil {
		return err
	}
	return fileError(f.s.master.Send(ctx, f.c, ca, ioa, nof, data, nil))
}

func (f stationFiles) Delete(ctx context.Context, name string) error {
	ca, ioa, nof, err := parsePath(name, f.s.ca)
	if err != nil {
		return err
	}
	return fileError(f.s.master.Delete(ctx, f.c, ca, ioa, nof))
}
