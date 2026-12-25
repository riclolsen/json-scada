/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package srvapp

import (
	"net"
	"strings"
	"testing"
	"time"

	"github.com/riclolsen/go-iecp5/asdu"
	"github.com/riclolsen/go-iecp5/cs104"

	"iec60870-5/internal/clockset"
	"iec60870-5/internal/model"
)

func TestClockSyncConfig(t *testing.T) {
	c := clockSyncConfig(&model.ConnCfg{})
	if c.mode != ClockSyncIgnore || c.maxStep != 30*time.Second || c.deadband != 20*time.Millisecond || c.minInterval != 10*time.Second {
		t.Fatalf("defaults %+v", c)
	}
	c = clockSyncConfig(&model.ConnCfg{ClockSyncMode: " SET ", ClockSyncMaxStep: fp(2), ClockSyncDeadband: fp(0),
		ClockSyncMinInterval: fp(0)})
	if c.mode != ClockSyncSet || c.maxStep != 2*time.Second || c.deadband != 0 || c.minInterval != 0 {
		t.Fatalf("set %+v", c)
	}
	if c = clockSyncConfig(&model.ConnCfg{ClockSyncMode: "follow", ClockSyncMaxStep: fp(-1)}); c.mode != ClockSyncIgnore || c.maxStep != 30*time.Second {
		t.Fatalf("unknown mode / bad step %+v", c)
	}
}

func TestDecideClockSync(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	set := clockSyncCfg{ClockSyncSet, 30 * time.Second, 20 * time.Millisecond, 10 * time.Second}
	for _, c := range []struct {
		name    string
		cfg     clockSyncCfg
		master  time.Time
		lastSet time.Time
		sole    bool
		want    clockVerdict
		why     string
	}{
		{"ignore", clockSyncCfg{mode: ClockSyncIgnore}, now.Add(time.Hour), time.Time{}, true, clockConfirm, "ignore"},
		{"reject", clockSyncCfg{mode: ClockSyncReject}, now, time.Time{}, true, clockRefuse, "reject"},
		{"forward 1.5 s", set, now.Add(1500 * time.Millisecond), time.Time{}, true, clockApply, "stepped"},
		{"back 29 s", set, now.Add(-29 * time.Second), time.Time{}, true, clockApply, "stepped"},
		{"back 169 s", set, now.Add(-169 * time.Second), time.Time{}, true, clockRefuse, "exceeds"},
		{"forward 31 s", set, now.Add(31 * time.Second), time.Time{}, true, clockRefuse, "exceeds"},
		{"deadband", set, now.Add(-15 * time.Millisecond), time.Time{}, true, clockConfirm, "Deadband"},
		{"too soon", set, now.Add(time.Second), now.Add(-5 * time.Second), true, clockConfirm, "MinInterval"},
		{"after interval", set, now.Add(time.Second), now.Add(-11 * time.Second), true, clockApply, "stepped"},
		{"invalid IV", set, asdu.MarkTimeInvalid(now.Add(time.Second)), time.Time{}, true, clockRefuse, "invalid"},
		{"zero time", set, time.Time{}, time.Time{}, true, clockRefuse, "not valid"},
		{"two sources", set, now.Add(time.Second), time.Time{}, false, clockRefuse, "more than one"},
	} {
		d := decideClockSync(c.cfg, c.master, now, c.lastSet, c.sole)
		if d.verdict != c.want || !strings.Contains(d.why, c.why) {
			t.Errorf("%s: verdict %d (%s), want %d (%s)", c.name, d.verdict, d.why, c.want, c.why)
		}
	}
}

func TestSerialFrameDelay(t *testing.T) {
	// the bench 101 link: COT 1, CA 1, IOA 2, link address 1 → 21 bytes
	got := serialFrameDelay(&model.ConnCfg{PortName: "COM3", BaudRate: 9600})
	if want := time.Duration(21 * 11 * float64(time.Second) / 9600); got != want {
		t.Fatalf("9600: %v, want %v", got, want)
	}
	if d := serialFrameDelay(&model.ConnCfg{PortName: "192.168.1.10:2404"}); d != 0 {
		t.Fatalf("TCP: %v", d)
	}
	if d := serialFrameDelay(&model.ConnCfg{}); d != 0 {
		t.Fatalf("104: %v", d)
	}
}

func clockSyncPack(t *testing.T, tm time.Time) *asdu.ASDU {
	return buildASDU(t, func(c asdu.Connect) error {
		return asdu.ClockSynchronizationCmd(c, asdu.CauseOfTransmission{Cause: asdu.Activation}, 1, tm)
	})
}

func lastCon(t *testing.T, l *fakeLink) (negative bool) {
	t.Helper()
	all := l.all()
	if len(all) == 0 {
		t.Fatal("no confirmation sent")
	}
	a := all[len(all)-1]
	if a.Type != asdu.C_CS_NA_1 || a.Coa.Cause != asdu.ActivationCon {
		t.Fatalf("reply %v %v", a.Type, a.Coa.Cause)
	}
	return a.Coa.IsNegative
}

// The handler answers as the mode says; with mode set (dry run, the source
// check already done) a valid time is confirmed positively and the step
// limit refuses a large one. Nothing changes the real clock.
func TestHandleClockSyncModes(t *testing.T) {
	t.Setenv(clockset.DryRunEnv, "1")
	now := time.Now()

	e := &Engine{}
	l := &fakeLink{}
	e.HandleClockSync(NewConn(model.ConnCfg{Name: "M"}), l, clockSyncPack(t, now), now.Add(time.Hour))
	if lastCon(t, l) {
		t.Fatal("ignore: negative confirmation")
	}

	e.HandleClockSync(NewConn(model.ConnCfg{Name: "M", ClockSyncMode: "reject"}), l, clockSyncPack(t, now), now)
	if !lastCon(t, l) {
		t.Fatal("reject: positive confirmation")
	}

	srv := NewConn(model.ConnCfg{Name: "M", ClockSyncMode: "set"})
	nums := []int{0}
	e.clock.setConns = func() ([]int, error) { return nums, nil }

	test := clockSyncPack(t, now)
	test.Coa.IsTest = true
	e.HandleClockSync(srv, l, test, time.Now().Add(2*time.Second))
	if !lastCon(t, l) || !e.clock.lastSet.IsZero() {
		t.Fatal("set: a test command set the clock")
	}

	e.HandleClockSync(srv, l, clockSyncPack(t, now), time.Now().Add(2*time.Second))
	if lastCon(t, l) || e.clock.lastSet.IsZero() {
		t.Fatal("set: not applied")
	}

	// the configuration changes while running: asked again each time
	for _, changed := range [][]int{{0, 7}, {7}, {}} {
		nums = changed
		e.HandleClockSync(srv, l, clockSyncPack(t, now), time.Now().Add(2*time.Second))
		if !lastCon(t, l) {
			t.Fatalf("set with connections %v: confirmed", changed)
		}
	}
	nums = []int{0}
	e.HandleClockSync(srv, l, clockSyncPack(t, now), time.Now().Add(-time.Minute))
	if !lastCon(t, l) {
		t.Fatal("set: a 60 s step was confirmed")
	}

	// the source check could not be made (no database): refused
	e2 := &Engine{}
	e2.HandleClockSync(srv, l, clockSyncPack(t, now), time.Now().Add(2*time.Second))
	if !lastCon(t, l) {
		t.Fatal("set without the source check: confirmed")
	}
}

type clockSrvHandler struct {
	bigGIHandler
	conn *Conn
}

func (h *clockSrvHandler) ClockSyncHandler(c asdu.Connect, pack *asdu.ASDU, tm time.Time) error {
	h.e.HandleClockSync(h.conn, c, pack, tm)
	return nil
}

type clockCliHandler struct {
	countingClient
	cons chan bool // negative bit of each ActCon
}

func (h *clockCliHandler) ClockSyncHandler(_ asdu.Connect, pack *asdu.ASDU) error {
	if pack.Coa.Cause == asdu.ActivationCon {
		h.cons <- pack.Coa.IsNegative
	}
	return nil
}

// Over a real 104 link, local time both sides as the drivers use: mode set
// (dry run) confirms a 2 s step and refuses a 60 s one.
func TestClockSyncLoopback(t *testing.T) {
	t.Setenv(clockset.DryRunEnv, "1")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()

	e := &Engine{}
	e.clock.setConns = func() ([]int, error) { return []int{0}, nil }
	sh := &clockSrvHandler{bigGIHandler: bigGIHandler{e: e}, conn: NewConn(model.ConnCfg{Name: "MASTER", ClockSyncMode: "set"})}
	srv := cs104.NewServer(sh)
	srv.SetInfoObjTimeZone(time.Local)
	go func() { _ = srv.ListenAndServer(addr) }()
	defer srv.Close()
	time.Sleep(300 * time.Millisecond)

	ch := &clockCliHandler{cons: make(chan bool, 4)}
	opt := cs104.NewOption()
	if err := opt.AddRemoteServer("tcp://" + addr); err != nil {
		t.Fatal(err)
	}
	p := *asdu.ParamsWide
	p.InfoObjTimeZone = time.Local
	opt.SetParams(&p)
	cli := cs104.NewClient(ch, opt)
	activated := make(chan struct{}, 1)
	cli.SetOnConnectHandler(func(c *cs104.Client) { c.SendStartDt() })
	cli.SetOnActivatedHandler(func(*cs104.Client) {
		select {
		case activated <- struct{}{}:
		default:
		}
	})
	if err := cli.Start(); err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	select {
	case <-activated:
	case <-time.After(5 * time.Second):
		t.Fatal("client did not activate")
	}
	for _, c := range []struct {
		step     time.Duration
		negative bool
	}{{2 * time.Second, false}, {-60 * time.Second, true}} {
		if err := cli.ClockSynchronizationCmd(asdu.CauseOfTransmission{Cause: asdu.Activation}, 1,
			time.Now().Add(c.step)); err != nil {
			t.Fatal(err)
		}
		select {
		case neg := <-ch.cons:
			if neg != c.negative {
				t.Errorf("step %v: negative %v, want %v", c.step, neg, c.negative)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("step %v: no ActCon", c.step)
		}
	}
	if e.clock.lastSet.IsZero() {
		t.Error("the 2 s step was not applied")
	}
}
