/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 */

// File transfer over FileType and FileDirectoryType objects (OPC 10000-20),
// by method calls on the session of a connection (deviation D51). The queue, the storage and
// the automatic retrieval are in go-common/jsfiles.
//
// A path is the node id of a folder of the settings (or the Objects folder),
// followed by browse names: "ns=2;s=Records/2026/fault.cfg".

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/gopcua/opcua"
	"github.com/gopcua/opcua/id"
	"github.com/gopcua/opcua/ua"
	"github.com/riclolsen/json-scada/src/go-common/jsconfig"
	"github.com/riclolsen/json-scada/src/go-common/jsfiles"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const (
	fileChunkDefault = 4096
	fileChunkMax     = 32768
	fileOpenRead     = byte(1)
	fileOpenWrite    = byte(2 | 4) // write, erasing what was there
)

// startFileTransfer serves the file requests of the connections that enable it.
func startFileTransfer(ctx context.Context, cfg jsconfig.Config, db *mongo.Database, conns []*OPCUAConnection) {
	files := &jsfiles.Manager{DB: db, Driver: ProtocolDriverName, Instance: instanceNumber,
		Node: cfg.NodeName, Active: redundancy.Active}
	for _, conn := range conns {
		if !conn.Files.Enabled {
			continue
		}
		files.Add(&jsfiles.Connection{
			Number:   conn.ProtocolConnectionNumber,
			Name:     conn.Name,
			Settings: conn.Files,
			Open: func(context.Context) (jsfiles.Remote, func(), error) {
				cli := conn.Client()
				if cli == nil || cli.State() != opcua.Connected {
					return nil, nil, jsfiles.ErrNotConnected
				}
				return fileRemote{uaSession{cli}, conn.Files.Directories}, func() {}, nil
			},
		})
	}
	go files.Run(ctx)
}

// fileSession is what the file transfer asks of a session.
type fileSession interface {
	browse(ctx context.Context, node *ua.NodeID) ([]*ua.ReferenceDescription, error)
	read(ctx context.Context, nodes ...*ua.NodeID) ([]*ua.DataValue, error)
	call(ctx context.Context, object, method *ua.NodeID, args ...any) ([]*ua.Variant, error)
}

type uaSession struct{ cli *opcua.Client }

func (s uaSession) browse(ctx context.Context, node *ua.NodeID) ([]*ua.ReferenceDescription, error) {
	resp, err := s.cli.Browse(ctx, &ua.BrowseRequest{
		View:                          &ua.ViewDescription{ViewID: ua.NewTwoByteNodeID(0)},
		RequestedMaxReferencesPerNode: kMaxReferencesPerNode,
		NodesToBrowse:                 []*ua.BrowseDescription{browseDescription(node)},
	})
	if err != nil {
		return nil, err
	}
	for cps := continuationPoints(resp.Results); len(cps) > 0; {
		next, err := s.cli.BrowseNext(ctx, &ua.BrowseNextRequest{ContinuationPoints: cps})
		if err != nil {
			releaseContinuationPoints(s.cli, cps)
			return nil, err
		}
		mergeContinued(resp.Results, next.Results)
		cps = continuationPoints(next.Results)
	}
	var out []*ua.ReferenceDescription
	for _, r := range resp.Results {
		if !statusIsGood(r.StatusCode) {
			return nil, fmt.Errorf("browse %s: %w", node, r.StatusCode)
		}
		out = append(out, r.References...)
	}
	return out, nil
}

func (s uaSession) read(ctx context.Context, nodes ...*ua.NodeID) ([]*ua.DataValue, error) {
	req := &ua.ReadRequest{TimestampsToReturn: ua.TimestampsToReturnNeither}
	for _, n := range nodes {
		req.NodesToRead = append(req.NodesToRead, &ua.ReadValueID{NodeID: n, AttributeID: ua.AttributeIDValue})
	}
	resp, err := s.cli.Read(ctx, req)
	if err != nil {
		return nil, err
	}
	if len(resp.Results) != len(nodes) {
		return nil, errors.New("incomplete read answer")
	}
	return resp.Results, nil
}

func (s uaSession) call(ctx context.Context, object, method *ua.NodeID, args ...any) ([]*ua.Variant, error) {
	req := &ua.CallMethodRequest{ObjectID: object, MethodID: method}
	for _, a := range args {
		v, err := ua.NewVariant(a)
		if err != nil {
			return nil, err
		}
		req.InputArguments = append(req.InputArguments, v)
	}
	res, err := s.cli.Call(ctx, req)
	if err != nil {
		return nil, err
	}
	if !statusIsGood(res.StatusCode) {
		return nil, res.StatusCode
	}
	return res.OutputArguments, nil
}

type fileRemote struct {
	s           fileSession
	directories []string
}

func (fileRemote) Capabilities() jsfiles.Caps {
	return jsfiles.Caps{List: true, Read: true, Delete: true, Write: true}
}

// fileNode is a folder or a file under the name it is listed with.
type fileNode struct {
	id    *ua.NodeID
	name  string
	isDir bool
}

// root splits a path into the node id it starts with and the names after it.
// The folders of the settings are matched first, as node ids may hold "/".
func (r fileRemote) root(p string) (string, []string) {
	root := ""
	for _, d := range r.directories {
		d = strings.Trim(d, "/")
		if (p == d || strings.HasPrefix(p, d+"/")) && len(d) > len(root) {
			root = d
		}
	}
	if root == "" {
		root, _, _ = strings.Cut(p, "/")
	}
	rest := strings.Trim(strings.TrimPrefix(p, root), "/")
	if rest == "" {
		return root, nil
	}
	return root, strings.Split(rest, "/")
}

// children are the folders and files below a node.
func (r fileRemote) children(ctx context.Context, node *ua.NodeID) ([]fileNode, error) {
	refs, err := r.s.browse(ctx, node)
	if err != nil {
		return nil, err
	}
	var out []fileNode
	used := map[string]int{}
	for _, ref := range refs {
		t := ref.TypeDefinition
		if ref.NodeClass != ua.NodeClassObject || t == nil || t.NodeID.Namespace() != 0 || ref.BrowseName == nil {
			continue
		}
		var isDir bool
		switch t.NodeID.IntID() {
		case id.FileType:
		case id.FolderType, id.FileDirectoryType:
			isDir = true
		default:
			continue
		}
		name := strings.Map(func(c rune) rune {
			if c == '/' || c == '\\' || c < ' ' {
				return '_'
			}
			return c
		}, ref.BrowseName.Name)
		if name == "" || name == "." || name == ".." {
			name = "_"
		}
		if used[name]++; used[name] > 1 {
			name = fmt.Sprintf("%s#%d", name, used[name])
		}
		out = append(out, fileNode{ref.NodeID.NodeID, name, isDir})
	}
	return out, nil
}

// errNoFile is the answer for a name that its folder does not have.
var errNoFile = errors.New("no such file or folder on the server")

// resolve finds the node of a path, and the folder that holds it. With
// errNoFile for the last name, the folder is still returned.
func (r fileRemote) resolve(ctx context.Context, p string) (node fileNode, parent *ua.NodeID, err error) {
	root, names := r.root(strings.Trim(p, "/"))
	nid, err := ua.ParseNodeID(root)
	if err != nil {
		return node, nil, fmt.Errorf("%q is not a node id: %w", root, err)
	}
	node = fileNode{id: nid, name: root, isDir: true}
	for i, name := range names {
		list, err := r.children(ctx, node.id)
		if err != nil {
			return node, nil, err
		}
		parent = node.id
		found := false
		for _, c := range list {
			if c.name == name {
				node, found = c, true
				break
			}
		}
		if !found {
			if i < len(names)-1 {
				parent = nil
			}
			return fileNode{name: name}, parent, fmt.Errorf("%w: %s", errNoFile, p)
		}
	}
	return node, parent, nil
}

// members are the methods and properties of a node by browse name.
func (r fileRemote) members(ctx context.Context, node *ua.NodeID) (map[string]*ua.NodeID, error) {
	refs, err := r.s.browse(ctx, node)
	if err != nil {
		return nil, err
	}
	out := map[string]*ua.NodeID{}
	for _, ref := range refs {
		if ref.BrowseName != nil && ref.NodeClass != ua.NodeClassObject {
			out[ref.BrowseName.Name] = ref.NodeID.NodeID
		}
	}
	return out, nil
}

func (r fileRemote) method(ctx context.Context, node *ua.NodeID, members map[string]*ua.NodeID, name string, args ...any) ([]*ua.Variant, error) {
	m := members[name]
	if m == nil {
		return nil, fmt.Errorf("%w: %s has no %s method", jsfiles.ErrNotSupported, node, name)
	}
	out, err := r.s.call(ctx, node, m, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}

// variantSize is the Size property of a file, -1 when the server does not give it.
func variantSize(v *ua.DataValue) int64 {
	if v == nil || v.Value == nil || !statusIsGood(v.Status) {
		return -1
	}
	if n, ok := v.Value.Value().(uint64); ok && n <= math.MaxInt64 {
		return int64(n)
	}
	return -1
}

func (r fileRemote) List(ctx context.Context, dir string) ([]jsfiles.Entry, error) {
	if dir = strings.Trim(dir, "/"); dir == "" {
		dir = fmt.Sprintf("i=%d", id.ObjectsFolder)
	}
	node, _, err := r.resolve(ctx, dir)
	if err != nil {
		return nil, err
	}
	if !node.isDir {
		return nil, fmt.Errorf("%q is not a folder", dir)
	}
	list, err := r.children(ctx, node.id)
	if err != nil {
		return nil, err
	}
	out := make([]jsfiles.Entry, 0, len(list))
	for _, c := range list {
		e := jsfiles.Entry{Name: c.name, Path: dir + "/" + c.name, IsDir: c.isDir}
		if !c.isDir {
			e.Size = -1
			members, err := r.members(ctx, c.id)
			if err != nil {
				return nil, err
			}
			var nodes []*ua.NodeID
			for _, name := range []string{"Size", "LastModifiedTime"} {
				if n := members[name]; n != nil {
					nodes = append(nodes, n)
				} else {
					nodes = append(nodes, ua.NewTwoByteNodeID(0))
				}
			}
			values, err := r.s.read(ctx, nodes...)
			if err != nil {
				return nil, err
			}
			e.Size = variantSize(values[0])
			if v := values[1]; v.Value != nil && statusIsGood(v.Status) {
				if t, ok := v.Value.Value().(time.Time); ok && t.Year() > 1601 {
					e.Time = t
				}
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// chunk is the number of octets of one Read or Write call.
func (r fileRemote) chunk(ctx context.Context) int {
	v, err := r.s.read(ctx, ua.NewNumericNodeID(0, id.Server_ServerCapabilities_MaxByteStringLength))
	if err != nil || v[0].Value == nil || !statusIsGood(v[0].Status) {
		return fileChunkDefault
	}
	if n, ok := v[0].Value.Value().(uint32); ok && n > 0 {
		return int(min(n, fileChunkMax))
	}
	return fileChunkDefault
}

// open opens a file and returns its handle and the function that closes it,
// which runs even when the transfer is cancelled.
func (r fileRemote) open(ctx context.Context, node *ua.NodeID, mode byte) (map[string]*ua.NodeID, uint32, func() error, error) {
	members, err := r.members(ctx, node)
	if err != nil {
		return nil, 0, nil, err
	}
	out, err := r.method(ctx, node, members, "Open", mode)
	if err != nil {
		return nil, 0, nil, err
	}
	var handle uint32
	ok := len(out) == 1
	if ok {
		handle, ok = out[0].Value().(uint32)
	}
	if !ok {
		return nil, 0, nil, errors.New("Open returned no file handle")
	}
	closed := false
	return members, handle, func() error {
		if closed {
			return nil
		}
		closed = true
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		_, err := r.method(cctx, node, members, "Close", handle)
		return err
	}, nil
}

func (r fileRemote) file(ctx context.Context, name string) (fileNode, error) {
	node, _, err := r.resolve(ctx, name)
	if err == nil && node.isDir {
		err = fmt.Errorf("%q is a folder", name)
	}
	return node, err
}

func (r fileRemote) Read(ctx context.Context, name string, offset int64, dst io.Writer) error {
	node, err := r.file(ctx, name)
	if err != nil {
		return err
	}
	members, handle, done, err := r.open(ctx, node.id, fileOpenRead)
	if err != nil {
		return err
	}
	defer done()
	if offset > 0 {
		if _, err := r.method(ctx, node.id, members, "SetPosition", handle, uint64(offset)); err != nil {
			return err
		}
	}
	length := int32(r.chunk(ctx))
	for {
		out, err := r.method(ctx, node.id, members, "Read", handle, length)
		if err != nil {
			return err
		}
		if len(out) != 1 {
			return errors.New("Read returned no data")
		}
		data, ok := out[0].Value().([]byte)
		if !ok && out[0].Value() != nil {
			return errors.New("Read did not return a ByteString")
		}
		if len(data) == 0 {
			return nil
		}
		if _, err := dst.Write(data); err != nil {
			return err
		}
	}
}

// Write replaces the content of a file, creating it when the folder can.
func (r fileRemote) Write(ctx context.Context, name string, src io.Reader, size int64) error {
	node, parent, err := r.resolve(ctx, name)
	if errors.Is(err, errNoFile) && parent != nil {
		members, merr := r.members(ctx, parent)
		if merr != nil {
			return merr
		}
		out, cerr := r.method(ctx, parent, members, "CreateFile", node.name, false)
		if cerr != nil {
			return cerr
		}
		var created *ua.NodeID
		if len(out) > 0 {
			created, _ = out[0].Value().(*ua.NodeID)
		}
		if created == nil {
			return errors.New("CreateFile returned no node id")
		}
		node, err = fileNode{id: created, name: node.name}, nil
	}
	if err != nil {
		return err
	}
	if node.isDir {
		return fmt.Errorf("%q is a folder", name)
	}
	members, handle, done, err := r.open(ctx, node.id, fileOpenWrite)
	if err != nil {
		return err
	}
	defer done()
	buf := make([]byte, r.chunk(ctx))
	for left := size; left > 0; {
		n := int(min(int64(len(buf)), left))
		if _, err := io.ReadFull(src, buf[:n]); err != nil {
			return err
		}
		if _, err := r.method(ctx, node.id, members, "Write", handle, buf[:n]); err != nil {
			return fmt.Errorf("after %d bytes: %w", size-left, err)
		}
		left -= int64(n)
	}
	// Close commits the content on many servers
	if err := done(); err != nil {
		return err
	}
	if n := members["Size"]; n != nil {
		if v, err := r.s.read(ctx, n); err == nil {
			if now := variantSize(v[0]); now >= 0 && now != size {
				return fmt.Errorf("the file has %d bytes on the server after writing %d", now, size)
			}
		}
	}
	return nil
}

func (r fileRemote) Delete(ctx context.Context, name string) error {
	node, parent, err := r.resolve(ctx, name)
	if err != nil {
		return err
	}
	if node.isDir || parent == nil {
		return errors.New("only files are deleted")
	}
	members, err := r.members(ctx, parent)
	if err != nil {
		return err
	}
	_, err = r.method(ctx, parent, members, "Delete", node.id)
	return err
}
