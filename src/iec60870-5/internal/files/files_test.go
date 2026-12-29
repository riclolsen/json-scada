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

package files

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/riclolsen/go-iecp5/asdu"
	"github.com/riclolsen/go-iecp5/cs103"
	"github.com/riclolsen/go-iecp5/cs104"
	"go.mongodb.org/mongo-driver/v2/bson"

	"iec60870-5/internal/model"

	"github.com/riclolsen/json-scada/src/go-common/jsfiles"
)

type outstation struct {
	cs104.ServerHandlerInterface
	s *Server
}

func (h outstation) ASDUHandler(c asdu.Connect, a *asdu.ASDU) error { h.s.Handle(c, a); return nil }
func (h outstation) ASDUHandlerAll(asdu.Connect, *asdu.ASDU, int) error {
	return nil
}

type master struct {
	cs104.ClientHandlerInterface
	s *Station
}

func (h master) ASDUHandler(c asdu.Connect, a *asdu.ASDU, _ *cs104.Server, _ int) error {
	h.s.Handle(c, a)
	return nil
}
func (h master) ASDUHandlerAll(asdu.Connect, *asdu.ASDU, *cs104.Server, int) error { return nil }

// link104 connects a Station to a Server whose published files are in dir.
func link104(t *testing.T, serve jsfiles.ServeSettings) (remote jsfiles.Remote, dir string) {
	t.Helper()
	serve.Enabled, serve.QuotaBytes, serve.QuotaFiles = true, 1<<20, 3
	t.Setenv(jsfiles.InboxEnvVar, t.TempDir())
	shelf, err := jsfiles.NewShelf(nil, "TEST", 1, "S", serve)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(shelf.Close)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	srv := cs104.NewServer(outstation{s: newServer("S", serve, shelf, 3)})
	go srv.ListenAndServer(addr)
	t.Cleanup(func() { _ = srv.Close() })

	st := NewStation(&model.ConnCfg{Name: "C", RemoteLinkAddress: 5,
		FileTransfer: bson.D{{Key: "enabled", Value: true}}})
	opt := cs104.NewOption()
	if err := opt.AddRemoteServer("tcp://" + addr); err != nil {
		t.Fatal(err)
	}
	opt.SetAutoReconnect(true).SetReconnectInterval(50 * time.Millisecond)
	cli := cs104.NewClient(master{s: st}, opt)
	cli.SetOnConnectHandler(func(c *cs104.Client) { c.SendStartDt() })
	if err := cli.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cli.Close() })
	for deadline := time.Now().Add(10 * time.Second); !cli.IsActive(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no session")
		}
	}
	remote, _, err = st.Connection(1, func() asdu.Connect { return cli }).Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return remote, shelf.Dir()
}

func TestStationAndServer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	remote, dir := link104(t, jsfiles.ServeSettings{MaxFileSize: 50_000, AllowUpload: true, UploadPatterns: []string{"7-*"}})
	if l, err := remote.List(ctx, ""); err != nil || len(l) != 0 {
		t.Fatalf("empty: %v, %v", l, err)
	}
	want := bytes.Repeat([]byte("0123456789"), 3000)
	at := time.Date(2026, 5, 6, 7, 8, 9, 0, time.Local)
	for _, name := range []string{"100-2.cfg", "notes.txt"} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, want, 0o600); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, at, at)
	}
	list, err := remote.List(ctx, "")
	if err != nil || len(list) != 2 {
		t.Fatalf("list: %v, %v", list, err)
	}
	if e := list[0]; e.Path != "5/100-2" || e.Size != int64(len(want)) || !e.Time.Equal(at) {
		t.Fatalf("entry %+v", e)
	}
	if !strings.HasSuffix(list[1].Name, "-1") {
		t.Fatalf("a name that is no address: %+v", list[1])
	}
	for _, e := range list {
		var got bytes.Buffer
		if err := remote.Read(ctx, e.Path, 0, &got); err != nil || !bytes.Equal(got.Bytes(), want) {
			t.Fatalf("read %s: %d bytes, %v", e.Path, got.Len(), err)
		}
	}
	full := errors.New("database full")
	err = remote.(jsfiles.Acknowledger).ReadStored(ctx, "5/100-2", func(int64) {}, func([]byte) error { return full })
	if !errors.Is(err, full) {
		t.Fatalf("store failure: %v", err)
	}
	if err := remote.Read(ctx, "5/101-1", 0, &bytes.Buffer{}); err == nil {
		t.Fatal("read a missing file")
	}
	send := func(name string, n int) error {
		return remote.Write(ctx, name, bytes.NewReader(make([]byte, n)), int64(n))
	}
	if err := send("5/7-3.bin", 20_000); err != nil {
		t.Fatalf("send: %v", err)
	}
	for name, n := range map[string]int{"5/7-4": 50_001, "5/8-1": 10, "5/100-2": 10} {
		if send(name, n) == nil {
			t.Errorf("%s with %d bytes was accepted", name, n)
		}
	}
	if remote.Delete(ctx, "5/100-2") == nil {
		t.Error("deleted without permission")
	}
}

func TestUploadsOffByDefault(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	remote, _ := link104(t, jsfiles.ServeSettings{MaxFileSize: 1000})
	if remote.Write(ctx, "5/7-3", strings.NewReader("x"), 1) == nil {
		t.Fatal("upload accepted")
	}
}

func TestPaths(t *testing.T) {
	for _, p := range []string{"", "5", "5/1", "5/1-x", "70000/1-1", "5/16777216-1", "5/1-70000", "5/1-1.cfg", "a/1-1"} {
		if _, _, _, err := parsePath(p, 5); err == nil {
			t.Errorf("%q accepted", p)
		}
	}
	if ca, ioa, nof, err := parsePath("/5/100-2", 1); err != nil || ca != 5 || ioa != 100 || nof != 2 {
		t.Error(ca, ioa, nof, err)
	}
	if ca, _, _, err := parsePath("100-2", 7); err != nil || ca != 7 {
		t.Error(ca, err)
	}
	if NewStation(&model.ConnCfg{}) != nil || NewRelay(&model.ConnCfg{}, 1) != nil {
		t.Error("on without settings")
	}
	var s *Station
	var srv *Server
	var r *Relay
	if s.Handle(nil, nil) || srv.Handle(nil, nil) || r.Handle(nil) {
		t.Error("handled while off")
	}
	s.Abort()
	srv.Forget(nil)
	r.Use(nil)
	r.Abort()
}

func TestAnnounced(t *testing.T) {
	st := NewStation(&model.ConnCfg{RemoteLinkAddress: 5, FileTransfer: bson.D{{Key: "enabled", Value: true}}})
	silent := silentConn{}
	st.master.SetTimeout(20 * time.Millisecond)
	remote := stationFiles{st, silent}
	if _, err := remote.List(context.Background(), ""); err == nil {
		t.Fatal("no error from a silent station")
	}
	a := asdu.NewASDU(asdu.ParamsWide, asdu.Identifier{Type: asdu.F_FR_NA_1, Variable: asdu.VariableStruct{Number: 1},
		Coa: asdu.CauseOfTransmission{Cause: asdu.FileTransfer}, CommonAddr: 5})
	if err := a.AppendInfoObjAddr(9); err != nil {
		t.Fatal(err)
	}
	a.AppendBytes(2, 0, 44, 1, 0, 0)
	if !st.Handle(silent, a) {
		t.Fatal("not handled")
	}
	l, err := remote.List(context.Background(), "5")
	if err != nil || len(l) != 1 || l[0].Path != "5/9-2" || l[0].Size != 300 || l[0].Time.IsZero() {
		t.Fatalf("list %+v, %v", l, err)
	}
}

type silentConn struct{}

func (silentConn) Params() *asdu.Params     { return asdu.ParamsWide }
func (silentConn) Send(*asdu.ASDU) error    { return nil }
func (silentConn) UnderlyingConn() net.Conn { return nil }

func TestComtrade(t *testing.T) {
	d := &cs103.Disturbance{Fun: 160, FaultNumber: 12, GridFaults: 3, Samples: 4, Interval: time.Millisecond,
		Time: time.Date(2026, 12, 28, 23, 59, 59, 500e6, time.UTC), // the date is a guess
		Channels: []cs103.DisturbanceChannel{
			{Channel: 1, RatedPrimary: 600, RatedSecondary: 1, Reference: 32.768, Values: []int16{0, 1, -32768, 3}},
			{Channel: 70, Reference: 32768, Values: []int16{5, 6, 7, 8}}},
		Tags: []cs103.DisturbanceTag{
			{Position: 2, Fun: 160, Inf: 69, State: cs103.DPIOff},
			{Position: 0, Fun: 160, Inf: 68, State: cs103.DPIOff}, {Position: 1, Fun: 160, Inf: 68, State: cs103.DPIOn}}}
	listed := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	got := comtrade("Feeder, 1", 3, d, listed)
	head, data, ok := bytes.Cut(got, []byte("--- file type: DAT BINARY: 56 ---\r\n"))
	if !ok || len(data) != 56 {
		t.Fatalf("data section: %d bytes\n%s", len(data), head)
	}
	want := strings.ReplaceAll(`--- file type: CFG ---
Feeder  1,IEC103-3,2013
4,2A,2D
1,IL1,A,,A,0.6,0,0,-32767,32767,600,1,P
2,ACC70,,,,1,0,0,-32767,32767,1,1,S
1,FUN160 INF68,,,0
2,FUN160 INF69,,,0

1
1000,4
27/12/2026,23:59:59.500000
27/12/2026,23:59:59.500000
BINARY
1
0,0
F,3
--- file type: INF ---
--- file type: HDR ---
IEC 60870-5-103 device 3, function type 160, fault number 12, grid fault 3
`, "\n", "\r\n")
	if string(head) != want {
		t.Fatalf("got\n%s\nwant\n%s", head, want)
	}
	if want := []byte{
		1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 5, 0, 2, 0,
		2, 0, 0, 0, 0xe8, 3, 0, 0, 1, 0, 6, 0, 3, 0,
		3, 0, 0, 0, 0xd0, 7, 0, 0, 1, 0x80, 7, 0, 1, 0,
		4, 0, 0, 0, 0xb8, 11, 0, 0, 3, 0, 8, 0, 1, 0}; !bytes.Equal(data, want) {
		t.Fatalf("data % x", data)
	}
}
