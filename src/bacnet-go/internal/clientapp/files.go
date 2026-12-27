/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// File transfer over the File objects of the devices (AtomicReadFile,
// AtomicWriteFile). The queue, the storage and the automatic retrieval are in
// go-common/jsfiles.
//
// BACnet has no folders, so each online device of the connection is one, named
// by its device instance, and holds the File objects under their object names.
// There is no service to create or delete a file here: sending replaces the
// content of an existing one. Only stream access files are transferred.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/otfabric/go-bacnet"
	"github.com/otfabric/go-bacnet/service"
	"github.com/riclolsen/json-scada/src/go-common/jsfiles"
)

const (
	// data octets of one AtomicReadFile or AtomicWriteFile
	fileChunkMax     = 1400
	fileChunkMin     = 32
	fileChunkDefault = 400 // when the device does not tell its APDU size
	fileAPDUOverhead = 64  // headers and tags, routing included
	maxFileObjects   = 1000
)

// newFileConnection is the file transfer side of a connection, nil when the
// connection does not enable it.
func newFileConnection(c *Connection) *jsfiles.Connection {
	if !c.Cfg.Files.Enabled || c.ConfigErr != nil {
		return nil
	}
	return &jsfiles.Connection{
		Number:   int(c.Cfg.ConnNumber),
		Name:     c.Cfg.Name,
		Settings: c.Cfg.Files,
		Open: func(context.Context) (jsfiles.Remote, func(), error) {
			for _, d := range c.deviceList() {
				if d.online.Load() {
					return fileRemote{c}, func() {}, nil
				}
			}
			return nil, nil, jsfiles.ErrNotConnected
		},
	}
}

type fileRemote struct{ c *Connection }

func (fileRemote) Capabilities() jsfiles.Caps {
	return jsfiles.Caps{List: true, Read: true, Write: true}
}

// fileObject is a File object of a device and the name it is listed under.
type fileObject struct {
	id   bacnet.ObjectIdentifier
	name string
}

// Delete is not offered: BACnet has no file service for it.
func (fileRemote) Delete(context.Context, string) error { return jsfiles.ErrNotSupported }

// split reads "<device instance>/<file name>" (the name empty for a folder).
func (r fileRemote) split(p string) (*device, string, error) {
	folder, name, _ := strings.Cut(strings.Trim(p, "/"), "/")
	inst, err := strconv.ParseUint(folder, 10, 32)
	if err != nil {
		return nil, "", fmt.Errorf("%q does not start with a device instance", p)
	}
	for _, d := range r.c.deviceList() {
		if d.inst == uint32(inst) {
			if !d.online.Load() {
				return nil, "", fmt.Errorf("%w: device %d is offline", jsfiles.ErrNotConnected, inst)
			}
			return d, name, nil
		}
	}
	return nil, "", fmt.Errorf("%w: device %d was not found", jsfiles.ErrNotConnected, inst)
}

func (d *device) property(ctx context.Context, o bacnet.ObjectIdentifier, p bacnet.PropertyIdentifier) (bacnet.ApplicationValue, error) {
	return d.cl.ReadProperty(ctx, d.getTarget(), o, bacnet.PropertyReference{Identifier: p})
}

func (d *device) unsigned(ctx context.Context, o bacnet.ObjectIdentifier, p bacnet.PropertyIdentifier) (uint64, bool) {
	v, err := d.property(ctx, o, p)
	if err != nil || v.Kind != bacnet.ValueUnsigned {
		return 0, false
	}
	return v.Unsigned, true
}

// fileObjects are the File objects of a device with their names. A "/" in a
// name is replaced, and a name used twice gets the object instance.
func (d *device) fileObjects(ctx context.Context) ([]fileObject, error) {
	all, err := d.cl.ReadObjectList(ctx, d.getTarget(), d.object(), 0)
	if err != nil {
		return nil, fmt.Errorf("object list of device %d: %w", d.inst, err)
	}
	var out []fileObject
	used := map[string]bool{}
	for _, id := range all {
		if id.Type != bacnet.ObjectTypeFile {
			continue
		}
		if len(out) >= maxFileObjects {
			break
		}
		v, err := d.property(ctx, id, bacnet.PropertyObjectName)
		if err != nil {
			return nil, fmt.Errorf("name of file:%d: %w", id.Instance, err)
		}
		text, err := v.Character.Text()
		if err != nil {
			text = v.Character.Value
		}
		name := strings.Map(func(c rune) rune {
			if c == '/' || c == '\\' || c < ' ' {
				return '_'
			}
			return c
		}, text)
		if name == "" || name == "." || name == ".." {
			name = fmt.Sprintf("file-%d", id.Instance)
		}
		if used[name] {
			name = fmt.Sprintf("%s#%d", name, id.Instance)
		}
		used[name] = true
		out = append(out, fileObject{id, name})
	}
	return out, nil
}

func (d *device) findFile(ctx context.Context, name string) (fileObject, error) {
	files, err := d.fileObjects(ctx)
	if err != nil {
		return fileObject{}, err
	}
	for _, f := range files {
		if f.name == name {
			return f, nil
		}
	}
	return fileObject{}, fmt.Errorf("device %d has no File object named %q", d.inst, name)
}

// modified is the Modification_Date of a file, zero when it has none or parts of
// it are unspecified.
func (d *device) modified(ctx context.Context, o bacnet.ObjectIdentifier) time.Time {
	v, err := d.property(ctx, o, bacnet.PropertyModificationDate)
	if err != nil || len(v.Elements) != 2 {
		return time.Time{}
	}
	day, clock := v.Elements[0].Value.Date, v.Elements[1].Value.Time
	if day.Year == 255 || day.Month < 1 || day.Month > 12 || day.Day < 1 || day.Day > 31 ||
		clock.Hour > 23 || clock.Minute > 59 || clock.Second > 59 {
		return time.Time{}
	}
	hundredths := 0
	if clock.Hundredths <= 99 {
		hundredths = int(clock.Hundredths)
	}
	// BACnet times are the local time of the device, taken as that of this host
	return time.Date(1900+int(day.Year), time.Month(day.Month), int(day.Day),
		int(clock.Hour), int(clock.Minute), int(clock.Second), hundredths*int(10*time.Millisecond), time.Local)
}

func (r fileRemote) List(ctx context.Context, dir string) ([]jsfiles.Entry, error) {
	if strings.Trim(dir, "/") == "" {
		var out []jsfiles.Entry
		for _, d := range r.c.deviceList() {
			if d.online.Load() {
				n := strconv.FormatUint(uint64(d.inst), 10)
				out = append(out, jsfiles.Entry{Name: n, Path: n, IsDir: true})
			}
		}
		return out, nil
	}
	d, rest, err := r.split(dir)
	if err != nil {
		return nil, err
	}
	if rest != "" {
		return nil, fmt.Errorf("%q is not a device", dir)
	}
	files, err := d.fileObjects(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]jsfiles.Entry, 0, len(files))
	for _, f := range files {
		e := jsfiles.Entry{Name: f.name, Path: fmt.Sprintf("%d/%s", d.inst, f.name), Size: -1, Time: d.modified(ctx, f.id)}
		if size, ok := d.unsigned(ctx, f.id, bacnet.PropertyFileSize); ok && size <= math.MaxInt64 {
			e.Size = int64(size)
		}
		out = append(out, e)
	}
	return out, nil
}

// chunk is the number of data octets that fit one message with the device.
func (d *device) chunk(ctx context.Context) int {
	apdu, ok := d.unsigned(ctx, d.object(), bacnet.PropertyMaxAPDULength)
	if !ok {
		return fileChunkDefault
	}
	return int(min(max(int64(min(apdu, math.MaxInt32))-fileAPDUOverhead, fileChunkMin), fileChunkMax))
}

func (r fileRemote) Read(ctx context.Context, name string, offset int64, dst io.Writer) error {
	d, base, err := r.split(name)
	if err != nil {
		return err
	}
	f, err := d.findFile(ctx, base)
	if err != nil {
		return err
	}
	count := uint32(d.chunk(ctx))
	for pos := offset; ; {
		if pos < 0 || pos > math.MaxInt32 {
			return errors.New("the file is beyond the 32-bit file positions of BACnet")
		}
		ack, err := d.cl.AtomicReadFile(ctx, d.getTarget(), service.AtomicReadFileRequest{
			File: f.id, Access: service.FileAccessStream, StartPosition: int32(pos), Count: count,
		})
		if err != nil {
			return fileError(err)
		}
		if ack.Access != service.FileAccessStream || int64(ack.StartPosition) != pos {
			return bacnet.ErrProtocolViolation
		}
		if _, err := dst.Write(ack.Data); err != nil {
			return err
		}
		if ack.EndOfFile {
			return nil
		}
		if len(ack.Data) == 0 {
			return errors.New("the device sent no data before the end of the file")
		}
		pos += int64(len(ack.Data))
	}
}

// fileError explains the answer of a device whose file has records.
func fileError(err error) error {
	var er *bacnet.ErrorResponse
	if errors.As(err, &er) && er.Code == bacnet.ErrorCodeInvalidFileAccessMethod {
		return fmt.Errorf("%w: record access files are not transferred", jsfiles.ErrNotSupported)
	}
	return err
}

// Write replaces the content of an existing File object. A longer content is
// first cut by writing File_Size, which needs commandsEnabled.
func (r fileRemote) Write(ctx context.Context, name string, src io.Reader, size int64) error {
	if size > math.MaxInt32 {
		return errors.New("the file is too large for BACnet")
	}
	d, base, err := r.split(name)
	if err != nil {
		return err
	}
	f, err := d.findFile(ctx, base)
	if err != nil {
		return err
	}
	if v, err := d.property(ctx, f.id, bacnet.PropertyReadOnly); err == nil && v.Kind == bacnet.ValueBoolean && v.Boolean {
		return errors.New("the file is read only on the device")
	}
	old, ok := d.unsigned(ctx, f.id, bacnet.PropertyFileSize)
	if !ok {
		return errors.New("cannot read the size of the file on the device")
	}
	if old > uint64(size) {
		if !r.c.Cfg.CommandsEnabled {
			return errors.New("the new content is shorter: cutting the file is a property write, and commandsEnabled is off")
		}
		err := d.cl.WriteProperty(ctx, d.getTarget(), f.id,
			bacnet.PropertyReference{Identifier: bacnet.PropertyFileSize}, bacnet.UnsignedValue(0), nil)
		if err != nil {
			return fmt.Errorf("the new content is shorter and the device does not let the file be cut: %w", err)
		}
	}
	buf := make([]byte, d.chunk(ctx))
	for pos := int64(0); pos < size; {
		n := int(min(int64(len(buf)), size-pos))
		if _, err := io.ReadFull(src, buf[:n]); err != nil {
			return err
		}
		ack, err := d.cl.AtomicWriteFile(ctx, d.getTarget(), service.AtomicWriteFileRequest{
			File: f.id, Access: service.FileAccessStream, StartPosition: int32(pos), Data: buf[:n],
		})
		if err != nil {
			return fmt.Errorf("after %d bytes: %w", pos, fileError(err))
		}
		if ack.Access != service.FileAccessStream || int64(ack.StartPosition) != pos {
			return bacnet.ErrProtocolViolation
		}
		pos += int64(n)
	}
	if now, ok := d.unsigned(ctx, f.id, bacnet.PropertyFileSize); ok && now != uint64(size) {
		return fmt.Errorf("the file has %d bytes on the device after writing %d", now, size)
	}
	return nil
}
