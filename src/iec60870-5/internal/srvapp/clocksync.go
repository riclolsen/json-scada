/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package srvapp

// Clock synchronisation from the master (C_CS_NA_1 received by a 101 or 104
// server connection). clockSyncMode on the connection chooses:
//
//	ignore (default) confirm and log, clock untouched: the master believes
//	                 the gateway synchronised
//	reject           negative confirmation
//	set              step the computer clock to the master time; the
//	                 clients then synchronise the RTUs from it
//	                 (timeSyncInterval), as a gateway does
//
// With "set" the confirmation is positive only when the clock was set (or was
// already within clockSyncDeadband). A time marked invalid, a step over
// clockSyncMaxStep, a command with the test bit set, or more than one
// connection with "set" in the database is refused, the clock untouched.

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/riclolsen/go-iecp5/asdu"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"iec60870-5/internal/clockset"
	"iec60870-5/internal/cs101util"
	"iec60870-5/internal/model"

	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
)

// clockSyncMode values.
const (
	ClockSyncIgnore = "ignore"
	ClockSyncReject = "reject"
	ClockSyncSet    = "set"
)

// Defaults of the clockSync* connection fields.
const (
	DefaultClockMaxStep     = 30 * time.Second
	DefaultClockDeadband    = 20 * time.Millisecond
	DefaultClockMinInterval = 10 * time.Second
)

type clockSyncCfg struct {
	mode                           string
	maxStep, deadband, minInterval time.Duration
}

// clockSyncConfig reads the clockSync* fields; an unknown mode is ignore.
func clockSyncConfig(cc *model.ConnCfg) clockSyncCfg {
	c := clockSyncCfg{mode: strings.ToLower(strings.TrimSpace(cc.ClockSyncMode)),
		maxStep: DefaultClockMaxStep, deadband: DefaultClockDeadband, minInterval: DefaultClockMinInterval}
	if c.mode != ClockSyncReject && c.mode != ClockSyncSet {
		c.mode = ClockSyncIgnore
	}
	if v := cc.ClockSyncMaxStep; v != nil && *v > 0 {
		c.maxStep = time.Duration(*v * float64(time.Second))
	}
	if v := cc.ClockSyncDeadband; v != nil && *v >= 0 {
		c.deadband = time.Duration(*v * float64(time.Millisecond))
	}
	if v := cc.ClockSyncMinInterval; v != nil && *v >= 0 {
		c.minInterval = time.Duration(*v * float64(time.Second))
	}
	return c
}

type clockVerdict int

const (
	clockConfirm clockVerdict = iota // positive confirmation, clock untouched
	clockApply                       // step the clock; positive if that worked
	clockRefuse                      // negative confirmation
)

type clockDecision struct {
	verdict clockVerdict
	offset  time.Duration // master time - computer time
	why     string
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// decideClockSync decides what a clock synchronisation with master time does
// at computer time now. lastSet is when the clock was last set (zero:
// never); sole is false when more than one connection has mode set.
func decideClockSync(c clockSyncCfg, master, now, lastSet time.Time, sole bool) clockDecision {
	switch c.mode {
	case ClockSyncIgnore:
		return clockDecision{clockConfirm, 0, "clockSyncMode ignore: confirmed, clock not set"}
	case ClockSyncReject:
		return clockDecision{clockRefuse, 0, "clockSyncMode reject"}
	}
	if master.IsZero() {
		return clockDecision{clockRefuse, 0, "the time received is not valid"}
	}
	if asdu.IsTimeInvalid(master) {
		return clockDecision{clockRefuse, 0, "the time received is marked invalid (IV)"}
	}
	off := master.Sub(now)
	if !sole {
		return clockDecision{clockRefuse, off, "more than one connection has clockSyncMode set, or this one no longer has: the clock is not set"}
	}
	if absDur(off) > c.maxStep {
		return clockDecision{clockRefuse, off, fmt.Sprintf("step %v exceeds clockSyncMaxStep %v",
			off.Round(time.Millisecond), c.maxStep)}
	}
	if absDur(off) < c.deadband {
		return clockDecision{clockConfirm, off, fmt.Sprintf("within clockSyncDeadband %v: clock not set", c.deadband)}
	}
	if !lastSet.IsZero() && now.Sub(lastSet) < c.minInterval {
		return clockDecision{clockConfirm, off, fmt.Sprintf("clock set %v ago, under clockSyncMinInterval %v: not set again",
			now.Sub(lastSet).Round(time.Millisecond), c.minInterval)}
	}
	return clockDecision{clockApply, off, "clock stepped"}
}

// serialFrameDelay is the time a 101 C_CS_NA_1 frame takes on the serial
// line (11 bits a character): the master stamps the time before sending, the
// server reads it after the last character. 0 for TCP and for 104.
func serialFrameDelay(cc *model.ConnCfg) time.Duration {
	if cc.PortName == "" || cs101util.IsTCPAddress(cc.PortName) {
		return 0
	}
	baud := cc.BaudRate
	if baud <= 0 {
		baud = 9600
	}
	p := cs101util.BuildParams(cc)
	link := int(cc.SizeOfLinkAddress)
	if link == 0 {
		link = 1
	}
	// 68 L L 68 C A.. | type VSQ COT CA IOA CP56 | CS 16
	n := 4 + 1 + link + 2 + p.CauseSize + p.CommonAddrSize + p.InfoObjAddrSize + 7 + 2
	return time.Duration(float64(n*11) / baud * float64(time.Second))
}

// clockState is the engine-wide clock synchronisation state.
type clockState struct {
	mu      sync.Mutex
	warned  bool // the other time source was reported
	lastSet time.Time
	// setConns, when not nil, replaces the database query (tests)
	setConns func() ([]int, error)
}

// clockSetConnections returns the numbers of the connections of the database
// that have clockSyncMode set.
func (e *Engine) clockSetConnections() ([]int, error) {
	if e.clock.setConns != nil {
		return e.clock.setConns()
	}
	db := e.DB()
	if db == nil || !e.IsMongoLive.Load() {
		return nil, fmt.Errorf("database not available")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cur, err := db.Collection(jsmongo.ProtocolConnectionsCollectionName).Find(ctx,
		bson.M{"clockSyncMode": bson.M{"$regex": `^\s*set\s*$`, "$options": "i"}},
		options.Find().SetProjection(bson.M{"protocolConnectionNumber": 1}))
	if err != nil {
		return nil, err
	}
	var docs []bson.M
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	nums := make([]int, 0, len(docs))
	for _, d := range docs {
		nums = append(nums, int(jsmongo.GetU32(d, "protocolConnectionNumber", 0)))
	}
	return nums, nil
}

// clockSoleSource reports whether connection connNumber is the only one with
// clockSyncMode set. It is asked at every synchronisation: the configuration
// can change while the driver runs, also by another driver's connection.
// Called with clock.mu held.
func (e *Engine) clockSoleSource(connNumber int) (bool, error) {
	nums, err := e.clockSetConnections()
	if err != nil {
		return false, err
	}
	if !e.clock.warned {
		e.clock.warned = true
		if o := clockset.OtherSource(); o != "" {
			jslog.Log(jslog.LevelBasic, "Clock sync - Warning: %s also sets this computer clock; with clockSyncMode set the master should be the only time source.", o)
		}
	}
	return len(nums) == 1 && nums[0] == connNumber, nil
}

// clockSync answers one C_CS_NA_1 and, in mode set, steps the clock.
func (e *Engine) clockSync(srv *Conn, replyTo asdu.Connect, pack *asdu.ASDU, t time.Time) {
	name := srv.Cfg.Name
	cfg := clockSyncConfig(&srv.Cfg)
	if cfg.mode == ClockSyncIgnore {
		e.positiveCon(replyTo, pack)
		jslog.Log(jslog.LevelBasic, "%s -   Received clock sync command with time %s", name, t.String())
		return
	}

	if cfg.mode == ClockSyncSet && pack.Coa.IsTest {
		// a test must not change the computer clock
		e.negativeCon(replyTo, pack)
		jslog.Log(jslog.LevelBasic, "%s - Clock sync refused: test bit set", name)
		srv.Sec.ClockSync(replyTo, pack, false, 0, "command with the test bit set")
		return
	}

	e.clock.mu.Lock()
	defer e.clock.mu.Unlock()
	sole := true
	if cfg.mode == ClockSyncSet {
		ok, err := e.clockSoleSource(int(srv.Cfg.ProtocolConnectionNumber))
		if err != nil {
			e.negativeCon(replyTo, pack)
			jslog.Log(jslog.LevelBasic, "%s - Clock sync refused: cannot check the other connections (%s)", name, err.Error())
			return
		}
		sole = ok
	}
	master := t
	if !master.IsZero() && !asdu.IsTimeInvalid(master) {
		master = master.Add(serialFrameDelay(&srv.Cfg))
	}
	d := decideClockSync(cfg, master, time.Now(), e.clock.lastSet, sole)
	step := d.offset.Round(time.Millisecond)

	switch d.verdict {
	case clockApply:
		if err := clockset.Step(d.offset); err != nil {
			e.negativeCon(replyTo, pack)
			jslog.Log(jslog.LevelBasic, "%s - Clock sync refused: cannot set the clock (%s), step %v", name, err.Error(), step)
			srv.Sec.ClockSync(replyTo, pack, false, d.offset, "cannot set the clock: "+err.Error())
			return
		}
		e.clock.lastSet = time.Now()
		e.positiveCon(replyTo, pack)
		dry := ""
		if clockset.DryRun() {
			dry = " (dry run: clock not changed)"
		}
		jslog.Log(jslog.LevelBasic, "%s - Clock set by the master: step %v, master time %s%s", name, step, t.String(), dry)
		srv.Sec.ClockSync(replyTo, pack, true, d.offset, "computer clock stepped by the master clock synchronisation"+dry)
	case clockConfirm:
		e.positiveCon(replyTo, pack)
		jslog.Log(jslog.LevelBasic, "%s -   Clock sync confirmed, offset %v: %s", name, step, d.why)
	case clockRefuse:
		e.negativeCon(replyTo, pack)
		jslog.Log(jslog.LevelBasic, "%s - Clock sync refused, offset %v: %s", name, step, d.why)
		if cfg.mode == ClockSyncSet { // reject mode refuses every time: log only
			srv.Sec.ClockSync(replyTo, pack, false, d.offset, d.why)
		}
	}
}
