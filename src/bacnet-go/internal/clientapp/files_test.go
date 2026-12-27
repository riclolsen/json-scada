/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/otfabric/go-bacnet/server/object"
	"github.com/riclolsen/json-scada/src/go-common/jsfiles"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func content(n int, seed byte) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(i*7) + seed
	}
	return out
}

func addFile(t *testing.T, d *testDevice, cfg object.FileConfig) {
	t.Helper()
	f, err := object.NewFile(cfg)
	if err == nil {
		err = d.dev.Add(f)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func fileDevice(t *testing.T, inst uint32, over bson.M) (jsfiles.Remote, *testDevice) {
	t.Helper()
	dev := startDevice(t, inst, "127.0.0.1:0")
	addFile(t, dev, object.FileConfig{Instance: 1, Name: "fault.cfg", Data: content(5000, 1)})
	addFile(t, dev, object.FileConfig{Instance: 2, Name: "logs/event.log", Data: content(10, 2)})
	addFile(t, dev, object.FileConfig{Instance: 3, Name: "locked", ReadOnly: true, Data: content(10, 3)})
	addFile(t, dev, object.FileConfig{Instance: 4, Name: "records", Record: true, Records: [][]byte{{1}, {2}}})
	doc := bson.M{"ipAddresses": bson.A{dev.addr}, "fileTransfer": bson.M{"enabled": true, "allowSend": true}}
	for k, v := range over {
		doc[k] = v
	}
	c, _ := startDriver(t, newFakeDB(), doc)
	files := newFileConnection(c)
	if files == nil {
		t.Fatal("file transfer is not enabled")
	}
	var remote jsfiles.Remote
	eventually(t, "the device", func() bool {
		r, _, err := files.Open(context.Background())
		remote = r
		return err == nil
	})
	return remote, dev
}

func TestFileTransfer(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	remote, _ := fileDevice(t, 20, nil)
	folder := strconv.Itoa(20)

	root, err := remote.List(ctx, "")
	if err != nil || len(root) != 1 || root[0].Path != folder || !root[0].IsDir {
		t.Fatalf("root: %v %v", root, err)
	}
	list, err := remote.List(ctx, folder)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]jsfiles.Entry{}
	for _, e := range list {
		byName[e.Name] = e
	}
	if len(list) != 4 || byName["fault.cfg"].Size != 5000 || byName["fault.cfg"].Time.IsZero() ||
		byName["logs_event.log"].Path != "20/logs_event.log" {
		t.Fatalf("list: %v", list)
	}
	read := func(name string, offset int64) ([]byte, error) {
		var b bytes.Buffer
		err := remote.Read(ctx, "20/"+name, offset, &b)
		return b.Bytes(), err
	}
	if got, err := read("fault.cfg", 0); err != nil || !bytes.Equal(got, content(5000, 1)) {
		t.Fatalf("read: %d bytes, %v", len(got), err)
	}
	if got, err := read("fault.cfg", 4000); err != nil || !bytes.Equal(got, content(5000, 1)[4000:]) {
		t.Fatalf("read from an offset: %d bytes, %v", len(got), err)
	}
	if got, err := read("logs_event.log", 0); err != nil || !bytes.Equal(got, content(10, 2)) {
		t.Fatalf("renamed file: %v %v", got, err)
	}
	if _, err := read("records", 0); !errors.Is(err, jsfiles.ErrNotSupported) {
		t.Errorf("record file: %v", err)
	}
	if _, err := read("none", 0); err == nil {
		t.Error("a missing file was read")
	}

	write := func(name string, data []byte) error {
		return remote.Write(ctx, "20/"+name, bytes.NewReader(data), int64(len(data)))
	}
	if err := write("fault.cfg", content(6000, 9)); err != nil {
		t.Fatal(err)
	}
	if got, err := read("fault.cfg", 0); err != nil || !bytes.Equal(got, content(6000, 9)) {
		t.Fatalf("after writing: %d bytes, %v", len(got), err)
	}
	// the test device has a read only File_Size, so it cannot shorten a file
	if err := write("fault.cfg", content(100, 4)); err == nil || !strings.Contains(err.Error(), "cut") {
		t.Errorf("shorter content: %v", err)
	}
	if got, _ := read("fault.cfg", 0); !bytes.Equal(got, content(6000, 9)) {
		t.Error("a refused write changed the file")
	}
	if err := write("locked", content(20, 1)); err == nil {
		t.Error("a read only file was written")
	}
	if err := write("new.bin", content(20, 1)); err == nil {
		t.Error("a file was created")
	}
	if err := remote.Delete(ctx, "20/fault.cfg"); !errors.Is(err, jsfiles.ErrNotSupported) {
		t.Errorf("delete: %v", err)
	}
}

func TestFileTransferOffAndSendOff(t *testing.T) {
	t.Parallel()
	if newFileConnection(NewConnection(Normalize(bson.M{}), newFakeDB())) != nil {
		t.Error("enabled without settings")
	}
	remote, _ := fileDevice(t, 21, bson.M{"fileTransfer": bson.M{"enabled": true}})
	if err := remote.Write(context.Background(), "21/fault.cfg", bytes.NewReader(content(5000, 0)), 5000); err == nil {
		t.Error("the library wrote a file without allowSend")
	}
}
