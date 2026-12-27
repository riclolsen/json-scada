/*
 * IEC 60870-5-103 client driver for {json:scada} - disturbance recordings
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
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/riclolsen/go-iecp5/cs103"

	"iec60870-5/internal/model"

	"github.com/riclolsen/json-scada/src/go-common/jsfiles"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
)

// Relay gives the disturbance recordings of an IEC 103 device as COMTRADE
// files, one .cff per recording. A nil Relay has file transfer off.
type Relay struct {
	name     string
	addr     byte
	settings jsfiles.Settings

	mu     sync.Mutex
	reader *cs103.DisturbanceReader // of the current client
}

// NewRelay returns the recordings of the device of a client connection, nil
// when file transfer is not enabled.
func NewRelay(cc *model.ConnCfg, addr byte) *Relay {
	settings := ClientSettings(cc)
	if !settings.Enabled {
		return nil
	}
	return &Relay{name: cc.Name, addr: addr, settings: settings}
}

// Use sets the client that reaches the device.
func (r *Relay) Use(cli *cs103.Client) {
	if r == nil {
		return
	}
	reader := cs103.NewDisturbanceReader(cli, r.addr).SetTimeout(answerTimeout)
	r.mu.Lock()
	r.reader = reader
	r.mu.Unlock()
}

func (r *Relay) current() *cs103.DisturbanceReader {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reader
}

// Handle takes the ASDUs of the disturbance data. It reports whether the ASDU
// was one.
func (r *Relay) Handle(a *cs103.ASDU) bool {
	if r == nil {
		return false
	}
	reader := r.current()
	if reader == nil {
		return false
	}
	handled, err := reader.Handle(a)
	if err != nil {
		jslog.Log(jslog.LevelDetailed, "%s - Files: %v", r.name, err)
	}
	return handled
}

// Abort ends the transfer in progress, when the connection is lost.
func (r *Relay) Abort() {
	if r == nil {
		return
	}
	if reader := r.current(); reader != nil {
		reader.Abort()
	}
}

// Connection returns what the manager needs. active tells whether the link is
// up.
func (r *Relay) Connection(number int, active func() bool) *jsfiles.Connection {
	return &jsfiles.Connection{Number: number, Name: r.name, Settings: r.settings,
		Open: func(context.Context) (jsfiles.Remote, func(), error) {
			reader := r.current()
			if reader == nil || !active() {
				return nil, nil, jsfiles.ErrNotConnected
			}
			return &recordings{r: r, reader: reader, listed: map[uint16]time.Time{}}, func() {}, nil
		}}
}

// recordings is the jsfiles.Remote of one operation.
type recordings struct {
	r      *Relay
	reader *cs103.DisturbanceReader
	listed map[uint16]time.Time // times by fault number: a recording has no date
}

func (*recordings) Capabilities() jsfiles.Caps { return jsfiles.Caps{List: true, Read: true} }

func (d *recordings) List(ctx context.Context, dir string) ([]jsfiles.Entry, error) {
	if strings.Trim(dir, "/") != "" {
		return nil, errors.New("the recordings of an IEC 103 device have no folders")
	}
	list, err := d.reader.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]jsfiles.Entry, 0, len(list))
	for _, e := range list {
		d.listed[e.FaultNumber] = e.Time
		name := fmt.Sprintf("fault_%05d.cff", e.FaultNumber)
		out = append(out, jsfiles.Entry{Name: name, Path: name, Size: -1, Time: e.Time})
	}
	return out, nil
}

func (d *recordings) ReadStored(ctx context.Context, name string, progress func(int64), store func([]byte) error) error {
	number, ok := strings.CutPrefix(strings.Trim(name, "/"), "fault_")
	number, isCff := strings.CutSuffix(number, ".cff")
	n, err := strconv.ParseUint(number, 10, 16)
	if !ok || !isCff || err != nil {
		return fmt.Errorf("%q is not the name of a recording", name)
	}
	_, err = d.reader.Fetch(ctx, uint16(n), func(rec *cs103.Disturbance) error {
		data := comtrade(d.r.name, d.r.addr, rec, d.listed[uint16(n)])
		if int64(len(data)) > d.r.settings.MaxFileSize {
			return errors.New("the file is larger than the limit of the connection")
		}
		return store(data)
	}, func(done, _ int) { progress(2 * int64(done)) })
	return err
}

func (d *recordings) Read(ctx context.Context, name string, offset int64, dst io.Writer) error {
	if offset != 0 {
		return jsfiles.ErrNotSupported
	}
	return d.ReadStored(ctx, name, func(int64) {}, func(data []byte) error {
		_, err := dst.Write(data)
		return err
	})
}

func (*recordings) Write(context.Context, string, io.Reader, int64) error {
	return jsfiles.ErrNotSupported
}

func (*recordings) Delete(context.Context, string) error { return jsfiles.ErrNotSupported }
