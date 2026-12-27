/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 */

package main

// The file transfer against a session in memory: the in-process gopcua server
// has no Call service.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/gopcua/opcua/id"
	"github.com/gopcua/opcua/ua"
	"github.com/riclolsen/json-scada/src/go-common/jsfiles"
)

type memNode struct {
	name     string
	typ      uint32 // FileType or a folder type
	data     []byte
	children []string // node ids
}

type memFS struct {
	nodes   map[string]*memNode
	handles map[uint32]*memHandle
	next    uint32
}

type memHandle struct {
	node string
	pos  int
}

var fileMethods = []string{"Open", "Close", "Read", "Write", "SetPosition"}
var dirMethods = []string{"CreateFile", "Delete"}

// members are "<node id>/<member>" string node ids.
func member(node, name string) *ua.NodeID { return ua.NewStringNodeID(1, node+"/"+name) }

func (m *memFS) browse(_ context.Context, node *ua.NodeID) ([]*ua.ReferenceDescription, error) {
	n := m.nodes[node.String()]
	if n == nil {
		return nil, ua.StatusBadNodeIDUnknown
	}
	var out []*ua.ReferenceDescription
	ref := func(nid *ua.NodeID, name string, class ua.NodeClass, typ uint32) {
		out = append(out, &ua.ReferenceDescription{
			NodeID:         ua.NewExpandedNodeID(nid, "", 0),
			BrowseName:     &ua.QualifiedName{Name: name},
			NodeClass:      class,
			TypeDefinition: ua.NewNumericExpandedNodeID(0, typ),
		})
	}
	for _, c := range n.children {
		nid := ua.MustParseNodeID(c)
		ref(nid, m.nodes[c].name, ua.NodeClassObject, m.nodes[c].typ)
	}
	methods := dirMethods
	if n.typ == id.FileType {
		methods = fileMethods
		ref(member(node.String(), "Size"), "Size", ua.NodeClassVariable, 68)
	}
	for _, name := range methods {
		ref(member(node.String(), name), name, ua.NodeClassMethod, 0)
	}
	return out, nil
}

func (m *memFS) read(_ context.Context, nodes ...*ua.NodeID) ([]*ua.DataValue, error) {
	var out []*ua.DataValue
	for _, nid := range nodes {
		v := &ua.DataValue{Status: ua.StatusBadNodeIDUnknown}
		if nid.Namespace() == 0 && nid.IntID() == id.Server_ServerCapabilities_MaxByteStringLength {
			v = &ua.DataValue{Value: ua.MustVariant(uint32(64))}
		} else if owner, ok := strings.CutSuffix(nid.StringID(), "/Size"); ok {
			v = &ua.DataValue{Value: ua.MustVariant(uint64(len(m.nodes[owner].data)))}
		}
		out = append(out, v)
	}
	return out, nil
}

func (m *memFS) call(_ context.Context, object, method *ua.NodeID, args ...any) ([]*ua.Variant, error) {
	obj := object.String()
	n := m.nodes[obj]
	name := strings.TrimPrefix(method.StringID(), obj+"/")
	result := func(v any) ([]*ua.Variant, error) { return []*ua.Variant{ua.MustVariant(v)}, nil }
	switch name {
	case "Open":
		m.next++
		m.handles[m.next] = &memHandle{node: obj}
		if args[0].(byte)&4 != 0 {
			n.data = nil
		}
		return result(m.next)
	case "CreateFile":
		nid := "ns=1;s=new-" + args[0].(string)
		m.nodes[nid] = &memNode{name: args[0].(string), typ: id.FileType}
		n.children = append(n.children, nid)
		return result(ua.MustParseNodeID(nid))
	case "Delete":
		target := args[0].(*ua.NodeID).String()
		n.children = slices.DeleteFunc(n.children, func(c string) bool { return c == target })
		delete(m.nodes, target)
		return nil, nil
	}
	h := m.handles[args[0].(uint32)]
	if h == nil || h.node != obj {
		return nil, ua.StatusBadInvalidArgument
	}
	switch name {
	case "Close":
		delete(m.handles, args[0].(uint32))
		return nil, nil
	case "SetPosition":
		h.pos = int(args[1].(uint64))
		return nil, nil
	case "Read":
		end := min(h.pos+int(args[1].(int32)), len(n.data))
		data := n.data[h.pos:end]
		h.pos = end
		return result(data)
	case "Write":
		n.data = append(n.data, args[1].([]byte)...)
		return nil, nil
	}
	return nil, fmt.Errorf("unknown method %s", method)
}

func TestFileTransfer(t *testing.T) {
	ctx := context.Background()
	record := bytes.Repeat([]byte("0123456789"), 30)
	// a string node id with a "/", as some servers use
	const root = "ns=1;s=plant/records"
	fs := &memFS{handles: map[uint32]*memHandle{}, nodes: map[string]*memNode{
		root:          {name: "records", typ: id.FileDirectoryType, children: []string{"ns=1;s=a", "ns=1;s=d"}},
		"ns=1;s=a":    {name: "fault.cfg", typ: id.FileType, data: record},
		"ns=1;s=d":    {name: "old", typ: id.FolderType, children: []string{"ns=1;s=deep"}},
		"ns=1;s=deep": {name: "a/b.dat", typ: id.FileType, data: []byte("x")},
	}}
	r := fileRemote{fs, []string{root}}

	list, err := r.List(ctx, root)
	if err != nil || len(list) != 2 || list[0].Path != root+"/fault.cfg" || list[0].Size != 300 || !list[1].IsDir {
		t.Fatalf("list: %v %v", list, err)
	}
	sub, err := r.List(ctx, list[1].Path)
	if err != nil || len(sub) != 1 || sub[0].Name != "a_b.dat" {
		t.Fatalf("folder: %v %v", sub, err)
	}
	read := func(path string, offset int64) []byte {
		t.Helper()
		var b bytes.Buffer
		if err := r.Read(ctx, path, offset, &b); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	if got := read(root+"/fault.cfg", 0); !bytes.Equal(got, record) {
		t.Fatalf("read %d bytes", len(got))
	}
	if got := read(root+"/fault.cfg", 290); string(got) != "0123456789" {
		t.Fatalf("read from an offset: %q", got)
	}
	write := func(path string, data []byte) error {
		return r.Write(ctx, path, bytes.NewReader(data), int64(len(data)))
	}
	for _, name := range []string{"/fault.cfg", "/old/new.bin"} {
		data := bytes.Repeat([]byte("z"), 150)
		if err := write(root+name, data); err != nil {
			t.Fatal(err)
		}
		if got := read(root+name, 0); !bytes.Equal(got, data) {
			t.Fatalf("%s: %q", name, got)
		}
	}
	if err := write(root+"/none/new.bin", []byte("a")); !errors.Is(err, errNoFile) {
		t.Errorf("write into a missing folder: %v", err)
	}
	if err := r.Delete(ctx, root+"/fault.cfg"); err != nil {
		t.Fatal(err)
	}
	if err := r.Read(ctx, root+"/fault.cfg", 0, &bytes.Buffer{}); !errors.Is(err, errNoFile) {
		t.Errorf("deleted file: %v", err)
	}
	if err := r.Delete(ctx, root+"/old"); err == nil {
		t.Error("a folder was deleted")
	}
	if len(fs.handles) != 0 {
		t.Errorf("%d handles left open", len(fs.handles))
	}
}

func TestFileTransferWithoutMethods(t *testing.T) {
	fs := &memFS{handles: map[uint32]*memHandle{}, nodes: map[string]*memNode{}}
	r := fileRemote{fs, nil}
	if _, err := r.method(context.Background(), ua.NewNumericNodeID(1, 1), map[string]*ua.NodeID{}, "Delete"); !errors.Is(err, jsfiles.ErrNotSupported) {
		t.Errorf("missing method: %v", err)
	}
}
