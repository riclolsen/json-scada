/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Security events (secEvents collection) and the identification of the PLC.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/model"
	"github.com/otfabric/go-s7comm/wire"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Protocol is the secEvents protocol field of this driver's events.
const Protocol = "s7"

// The kinds the driver reports, named as in the other drivers.
const (
	KindPeerIdentified      = "peer.identified"
	KindPeerIdentityChanged = "peer.identity_changed"
	KindPeerMACChanged      = "peer.mac_changed"
	KindRemoteState         = "remote.state"

	KindAccessObjectNonexistent = "access.object_nonexistent"
	KindAccessReadDenied        = "access.read_denied"

	KindCmdRejected      = "cmd.rejected"
	KindCmdObjectUnknown = "cmd.object_unknown"
	KindCmdUnnecessary   = "cmd.unnecessary"
	KindCmdStaleTime     = "cmd.stale_time"
	KindFloodControls    = "flood.controls"

	KindProtoBadResponse = "proto.bad_response"
	KindProtoTxnMismatch = "proto.txn_mismatch"
)

type kindInfo struct{ category, severity, technique string }

var catalogue = map[string]kindInfo{
	KindPeerIdentified:          {"peer", "info", ""},
	KindPeerIdentityChanged:     {"peer", "alert", "T0839"},
	KindPeerMACChanged:          {"peer", "warning", "T0830"},
	KindRemoteState:             {"control", "warning", "T0858"},
	KindAccessObjectNonexistent: {"access", "warning", "T0861"},
	KindAccessReadDenied:        {"access", "warning", ""},
	KindCmdRejected:             {"control", "warning", "T0855"},
	KindCmdObjectUnknown:        {"control", "warning", "T0855"},
	KindCmdUnnecessary:          {"control", "notice", "T0855"},
	KindCmdStaleTime:            {"control", "warning", "T0831"},
	KindFloodControls:           {"flood", "warning", "T0806"},
	KindProtoBadResponse:        {"protocol", "warning", "T0866"},
	KindProtoTxnMismatch:        {"protocol", "warning", "T0830"},
}

// Detection limits.
const (
	commandFloodMax    = 10
	commandFloodWindow = 10 * time.Second
	repeatEvery        = 10 * time.Minute
	maxOnce            = 10000
	// maxIdentFailures is how many sessions in a row may end while the PLC is
	// asked for its identification, before the driver stops asking.
	maxIdentFailures = 2
)

// clientSec is the security event state of one connection.
type clientSec struct {
	mu       sync.Mutex
	w        *jssecevents.Writer
	origin   jssecevents.Origin
	rt       *mongo.Collection
	changes  jssecevents.Tracker
	flood    jssecevents.RateLimit
	repeat   jssecevents.Throttle
	once     map[string]bool
	keys     map[string]string // identity keys, by name
	identity bson.M            // the document published; replaced, never modified
}

// SetSecurity sets, before Start, where the security events go (nil: only
// logged) and the realtimeData collection the command checks read.
func (c *Connection) SetSecurity(w *jssecevents.Writer, origin jssecevents.Origin, rt *mongo.Collection) {
	c.sec.w, c.sec.origin, c.sec.rt = w, origin, rt
}

// seedIdentity starts the change detection from the stored identity.
func (c *Connection) seedIdentity(stored bson.M) {
	s := &c.sec
	s.keys, s.once = map[string]string{}, map[string]bool{}
	if stored == nil {
		return
	}
	s.identity = stored
	for _, k := range jsmongo.GetDocArray(stored, "keys") {
		name, v := jsmongo.GetString(k, "k", ""), jsmongo.GetString(k, "v", "")
		if name != "" {
			s.keys[name] = v
			s.changes.Seed(name, v)
		}
	}
}

// PeerIdentity is stats.peerIdentity, nil when never identified or when
// peerIdentification is off.
func (c *Connection) PeerIdentity() bson.M {
	if !c.Cfg.PeerIdentification {
		return nil
	}
	c.sec.mu.Lock()
	defer c.sec.mu.Unlock()
	return c.sec.identity
}

func (c *Connection) secEmit(e jssecevents.Event) {
	info := catalogue[e.Kind]
	e.Category, e.Severity, e.Technique = info.category, info.severity, info.technique
	e.Protocol, e.Role = Protocol, "client"
	if e.Source == "" {
		e.Source = "driver"
	}
	if e.PeerIP == "" && e.PeerAddress != "" {
		if ip := jssecevents.SplitAddr(e.PeerAddress); ip.IsValid() {
			e.PeerIP = ip.String()
		}
	}
	if c.sec.w == nil {
		jslog.Log(jslog.LevelDetailed, "Security event %s [%s] %s %s", e.Kind, e.Severity, e.PeerAddress, e.Detail)
		return
	}
	c.sec.w.Emit(c.sec.origin, e)
}

// secOnce reports e only the first time key is seen by this process.
func (c *Connection) secOnce(key string, e jssecevents.Event) {
	c.sec.mu.Lock()
	seen := c.sec.once[key] || len(c.sec.once) >= maxOnce
	if !seen {
		c.sec.once[key] = true
	}
	c.sec.mu.Unlock()
	if !seen {
		c.secEmit(e)
	}
}

// secRepeat reports e at most once per repeatEvery for key.
func (c *Connection) secRepeat(key string, e jssecevents.Event) {
	ok, n := c.sec.repeat.Allow(key, time.Now())
	if ok {
		e.Count = n
		c.secEmit(e)
	}
}

var lookupMAC = func(ip netip.Addr) string {
	if ip.IsLoopback() {
		return ""
	}
	return jssecevents.LookupMAC(ip)
}

func printable(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, s))
}

func (c *Connection) event(kind string, e Endpoint) jssecevents.Event {
	if e.Host == "" {
		return jssecevents.Event{Kind: kind}
	}
	return jssecevents.Event{Kind: kind, PeerAddress: e.String()}
}

// --- identification ---------------------------------------------------------

// identify asks the PLC who it is. A PLC, or a gateway posing as one, that
// does not serve system status lists refuses, which is no failure; one that
// never answers is not asked again. The error ends the session.
func (p *poller) identify(ctx context.Context, e Endpoint) error {
	c := p.c
	if !c.Cfg.PeerIdentification || c.identFailures >= maxIdentFailures {
		p.noState = true
		return nil
	}
	fail := func(err error) error {
		if ctx.Err() == nil {
			c.identFailures++
			if c.identFailures == maxIdentFailures {
				jslog.Log(jslog.LevelBasic, "%s: the PLC does not answer identification requests, they are not sent any more", c.Cfg.Name)
			}
		}
		return err
	}
	doc, fields := bson.M{"address": e.String()}, []string{}
	compared := false
	info, err := p.cl.Identify(ctx)
	if lost(p.cl, err) {
		return fail(err)
	}
	if info != nil {
		for _, f := range []struct {
			name, value string
			compare     bool
		}{
			{"orderNumber", info.OrderNumber, true},
			{"moduleType", info.ModuleType, true},
			{"serialNumber", info.SerialNumber, true},
			{"firmwareRevision", info.FWVersion, true},
			{"systemName", info.SystemName, false},
			{"moduleName", info.ModuleName, false},
			{"plantId", info.PlantID, false},
			{"memoryCardSerial", info.MemoryCardSerial, false},
		} {
			v := printable(f.value)
			if v != "" {
				doc[f.name] = v
			}
			if f.compare && v != "" {
				compared = true
				fields = append(fields, v)
			}
		}
	}
	level, err := p.cl.GetProtectionLevel(ctx)
	if lost(p.cl, err) {
		return fail(err)
	}
	if err == nil {
		doc["protectionLevel"] = level.String()
	}
	if err := p.checkState(ctx, e); err != nil {
		return fail(err)
	}
	c.identFailures = 0
	keys := map[string]string{}
	if compared {
		keys["device|"+e.String()] = strings.Join(fields, " | ")
	}
	c.secIdentified(e, doc, keys)
	return nil
}

// lost reports an error that ended the session.
func lost(cl *client.Client, err error) bool {
	return err != nil && (cl.ConnectionInfo().PDUSize == 0 || errors.Is(err, context.Canceled))
}

// checkState reads the operating mode of the CPU and reports its changes. The
// error is not nil when the session is over.
func (p *poller) checkState(ctx context.Context, e Endpoint) error {
	if p.noState {
		return nil
	}
	c := p.c
	c.io.Lock()
	state, err := p.cl.GetCPUState(ctx)
	c.io.Unlock()
	if lost(p.cl, err) {
		return err
	}
	if err != nil || state == model.CPUStateUnknown {
		p.noState = true
		return nil
	}
	c.stat(func(s *Stats) { s.CPUState = state.String() })
	prev, changed := c.sec.changes.Observe("state|"+e.String(), state.String())
	if changed {
		ev := c.event(KindRemoteState, e)
		ev.Value, ev.Previous, ev.Detail = state.String(), prev, "the operating mode of the CPU changed"
		c.secEmit(ev)
		jslog.Log(jslog.LevelBasic, "%s: CPU of %s from %s to %s", c.Cfg.Name, e, prev, state)
	}
	return nil
}

// secIdentified publishes the identity of the PLC in the statistics and
// reports what changed since the previous session with the same address.
func (c *Connection) secIdentified(e Endpoint, doc bson.M, keys map[string]string) {
	doc["collectedAt"] = time.Now()
	if ip, err := netip.ParseAddr(e.Host); err == nil {
		doc["ip"] = ip.String()
		if mac := lookupMAC(ip.Unmap()); mac != "" {
			doc["mac"] = mac
			keys["mac|"+ip.String()] = mac
		}
	}
	s := &c.sec
	s.mu.Lock()
	known := s.keys["device|"+e.String()] != ""
	for k, v := range keys {
		s.keys[k] = v
	}
	names := make([]string, 0, len(s.keys))
	for k := range s.keys {
		names = append(names, k)
	}
	sort.Strings(names)
	stored := bson.A{}
	for _, k := range names {
		stored = append(stored, bson.M{"k": k, "v": s.keys[k]})
	}
	doc["keys"] = stored
	s.identity = doc
	s.mu.Unlock()
	for k, v := range keys {
		prev, changed := s.changes.Observe(k, v)
		if !changed {
			continue
		}
		ev := c.event(KindPeerIdentityChanged, e)
		ev.Detail = "the identification of the PLC changed"
		if strings.HasPrefix(k, "mac|") {
			ev.Kind, ev.Detail = KindPeerMACChanged, "the MAC address of the PLC changed"
		}
		ev.Value, ev.Previous = v, prev
		c.secEmit(ev)
	}
	if v := keys["device|"+e.String()]; v != "" {
		jslog.Log(jslog.LevelBasic, "%s: PLC %s", c.Cfg.Name, v)
		if !known {
			ev := c.event(KindPeerIdentified, e)
			ev.Value, ev.Detail = v, "first identification of the PLC"
			c.secEmit(ev)
		}
	}
}

// --- reads ------------------------------------------------------------------

// secReadRefused reports, once, a configured tag the PLC does not let read.
func (c *Connection) secReadRefused(b *binding, err error) {
	var s7 *wire.S7Error
	if !errors.As(err, &s7) || s7.Class != 0 {
		return
	}
	_, ep := c.session()
	e := c.event(KindAccessObjectNonexistent, ep)
	e.Detail = "the PLC does not have the address of a tag"
	switch s7.Code {
	case 0x03:
		e.Kind, e.Detail = KindAccessReadDenied, "the PLC denies the read of a tag"
	case 0x05, 0x0A:
	default:
		return
	}
	e.Action, e.ObjectRef, e.Tag, e.Error = "rejected", b.Addr.String(), b.Tag, errText(err)
	c.secOnce("read|"+b.key, e)
}

// secAccessOff reports a CPU that serves no requests at all.
func (c *Connection) secAccessOff(ep Endpoint, err error) {
	e := c.event(KindAccessReadDenied, ep)
	e.Action, e.Detail, e.Error = "rejected", "the PLC refuses every request", errText(err)
	c.secRepeat("off|"+ep.String(), e)
}

// secBadResponse reports an answer that is malformed or to another request.
func (c *Connection) secBadResponse(cl *client.Client, err error) {
	if !errors.Is(err, client.ErrProtocolFailure) {
		return
	}
	_, ep := c.session()
	e := c.event(KindProtoBadResponse, ep)
	e.Detail = "malformed answer"
	var other *client.PDURefMismatchError
	if errors.As(err, &other) {
		e.Kind, e.Detail = KindProtoTxnMismatch, "answer to another request"
	}
	e.Source, e.Action, e.Error = "library", "blocked", err.Error()
	c.secRepeat(e.Kind, e)
}

// --- commands ---------------------------------------------------------------

func (c *Connection) commandEvent(kind string, doc bson.M) jssecevents.Event {
	_, ep := c.session()
	e := c.event(kind, ep)
	e.Tag, e.ObjectRef = fieldStr(doc, "tag"), fieldStr(doc, "protocolSourceObjectAddress")
	if v := fieldStr(doc, "protocolSourceASDU"); v != "" {
		e.Fields = bson.M{"protocolSourceASDU": v}
	}
	return e
}

// secCommandRefused reports a command refused by the driver (kind given) or
// by the PLC (err); a missing answer is not reported.
func (c *Connection) secCommandRefused(doc bson.M, kind, desc string, err error) {
	if err != nil {
		var s7 *wire.S7Error
		if !errors.As(err, &s7) {
			return
		}
		kind, desc = KindCmdRejected, errText(err)
		if s7.Class == 0 && (s7.Code == 0x05 || s7.Code == 0x0A) {
			kind = KindCmdObjectUnknown
		}
	}
	e := c.commandEvent(kind, doc)
	e.Action, e.Detail = "rejected", desc
	c.secEmit(e)
}

func (c *Connection) secCommandStale(doc bson.M, ts time.Time) {
	e := c.commandEvent(KindCmdStaleTime, doc)
	e.Action, e.Value, e.Detail = "rejected", ts.UTC().Format(time.RFC3339), "command older than its expiry, not executed"
	c.secEmit(e)
}

// secCommand counts a command for the flood detector and checks, in the
// background, a numeric one against the value its supervised point has.
func (c *Connection) secCommand(doc bson.M, value float64) {
	c.sec.mu.Lock()
	if c.sec.flood.Max == 0 {
		c.sec.flood = jssecevents.RateLimit{Max: commandFloodMax, Window: commandFloodWindow}
	}
	c.sec.mu.Unlock()
	if over, n := c.sec.flood.Hit("cmd", time.Now()); over {
		e := c.commandEvent(KindFloodControls, doc)
		e.Value, e.Detail = fmt.Sprint(n), fmt.Sprintf("more than %d commands within %s", commandFloodMax, commandFloodWindow)
		c.secEmit(e)
	}
	if c.sec.rt == nil || math.IsNaN(value) {
		return
	}
	key, before := jsmongo.GetDouble(doc, "pointKey", 0), time.Now()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		state, ok, err := jssecevents.SupervisedState(ctx, c.sec.rt, key, before)
		if err != nil || !ok || math.Abs(state-value) > 1e-6*max(1, math.Abs(value)) {
			return
		}
		e := c.commandEvent(KindCmdUnnecessary, doc)
		e.Value, e.Detail = fmt.Sprint(value), "the supervised point already had the commanded value"
		c.secEmit(e)
	}()
}
