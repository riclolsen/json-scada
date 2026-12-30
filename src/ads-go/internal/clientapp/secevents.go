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
	"maps"
	"math"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/otfabric/go-ads/adscodec"
	"github.com/otfabric/go-ads/client"
	"github.com/otfabric/go-ads/discovery"
	"github.com/otfabric/go-ads/secure"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Protocol is the secEvents protocol field of this driver's events.
const Protocol = "ads"

// The kinds the driver reports, named as in the other drivers.
const (
	KindPeerIdentified      = "peer.identified"
	KindPeerIdentityChanged = "peer.identity_changed"
	KindPeerMACChanged      = "peer.mac_changed"
	KindCertChanged         = "tls.cert_changed"
	KindCertRejected        = "tls.cert_rejected"
	KindRemoteState         = "remote.state"
	KindProgramChanged      = "remote.program_changed"

	KindAccessObjectNonexistent = "access.object_nonexistent"
	KindAccessReadDenied        = "access.read_denied"

	KindCmdRejected      = "cmd.rejected"
	KindCmdObjectUnknown = "cmd.object_unknown"
	KindCmdUnnecessary   = "cmd.unnecessary"
	KindCmdStaleTime     = "cmd.stale_time"
	KindFloodControls    = "flood.controls"

	KindProtoBadResponse = "proto.bad_response"
)

type kindInfo struct{ category, severity, technique string }

var catalogue = map[string]kindInfo{
	KindPeerIdentified:          {"peer", "info", ""},
	KindPeerIdentityChanged:     {"peer", "alert", "T0839"},
	KindPeerMACChanged:          {"peer", "warning", "T0830"},
	KindCertChanged:             {"tls", "alert", "T0830"},
	KindCertRejected:            {"tls", "alert", "T0830"},
	KindRemoteState:             {"control", "warning", "T0858"},
	KindProgramChanged:          {"control", "warning", "T0843"},
	KindAccessObjectNonexistent: {"access", "warning", "T0861"},
	KindAccessReadDenied:        {"access", "warning", ""},
	KindCmdRejected:             {"control", "warning", "T0855"},
	KindCmdObjectUnknown:        {"control", "warning", "T0855"},
	KindCmdUnnecessary:          {"control", "notice", "T0855"},
	KindCmdStaleTime:            {"control", "warning", "T0831"},
	KindFloodControls:           {"flood", "warning", "T0806"},
	KindProtoBadResponse:        {"protocol", "warning", "T0866"},
}

// Detection limits.
const (
	commandFloodMax    = 10
	commandFloodWindow = 10 * time.Second
	repeatEvery        = 10 * time.Minute
	maxOnce            = 10000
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
	s.mu.Lock()
	defer s.mu.Unlock()
	if stored == nil {
		return
	}
	s.identity = stored
	for _, k := range jsmongo.GetDocArray(stored, "keys") {
		name, v := jsmongo.GetString(k, "k", ""), jsmongo.GetString(k, "v", "")
		if name != "" {
			if s.keys == nil {
				s.keys = map[string]string{}
			}
			s.keys[name] = v
			s.changes.Seed(name, v)
		}
	}
}

// peerIdentity is stats.peerIdentity, nil when never identified or when
// peerIdentification is off.
func (c *Connection) peerIdentity() bson.M {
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
	if c.sec.once == nil {
		c.sec.once = map[string]bool{}
	}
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

// printable keeps what a peer says of itself short and clean.
func printable(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, s))
	if r := []rune(s); len(r) > 128 {
		s = string(r[:128])
	}
	return s
}

func (c *Connection) event(kind string, e Endpoint) jssecevents.Event {
	if e.Host == "" {
		return jssecevents.Event{Kind: kind}
	}
	return jssecevents.Event{Kind: kind, PeerAddress: e.String()}
}

// endpoint is that of the session, or the zero one without.
func (c *Connection) endpoint() Endpoint {
	if s := c.current(); s != nil {
		return s.e
	}
	return Endpoint{}
}

// --- identification ---------------------------------------------------------

// identify asks the runtime and, on UDP, the computer who they are. What
// cannot be read is left out. It reports that the device did not answer for
// its information.
func (c *Connection) identify(ctx context.Context, s *session, port uint16, d *client.Device) (unanswered bool) {
	if !c.Cfg.PeerIdentification {
		return false
	}
	e := s.e
	doc := bson.M{"address": e.String(), "netId": s.netID.String()}
	keys := map[string]string{}

	// The answer on UDP is not authenticated: it is recorded as a claim.
	ictx, cancel := context.WithTimeout(ctx, min(c.Cfg.Timeout, time.Second))
	found, err := discovery.Identify(ictx, net.JoinHostPort(e.Host, discoveryPort), discovery.WithTimeout(min(c.Cfg.Timeout, time.Second)))
	cancel()
	device := []string{s.netID.String()}
	if err == nil {
		for _, f := range []struct{ name, value string }{
			{"deviceName", printable(found.Name)},
			{"twinCatVersion", printable(fmt.Sprint(found.Version))},
			{"os", printable(fmt.Sprint(found.OS))},
		} {
			if f.value != "" {
				doc[f.name] = f.value
				device = append(device, f.value)
			}
		}
		keys["device|"+e.String()] = strings.Join(device, " | ")
	}
	if !c.muteOf(e).info {
		info, err := d.Info(ctx)
		switch {
		case err == nil:
			name, version := printable(info.Name), fmt.Sprintf("%d.%d.%d", info.Major, info.Minor, info.Build)
			doc["runtimes"] = bson.M{fmt.Sprint(port): bson.M{"name": name, "version": version}}
			keys[fmt.Sprintf("runtime|%s|%d", e, port)] = name + " " + version
		case isTimeout(err):
			unanswered = true
		}
	}
	if about, ok := s.cl.Secure(); ok {
		fp := about.Fingerprint.String()
		doc["certificate"] = bson.M{"fingerprint": fp, "commonName": printable(about.CommonName),
			"serialNumber": about.SerialNumber, "notAfter": about.NotAfter}
		keys["cert|"+e.String()] = fp
	}
	c.secIdentified(e, doc, keys)
	return unanswered
}

// secIdentified publishes the identity in the statistics and reports what
// changed since the previous session with the same address.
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
	if s.keys == nil {
		s.keys = map[string]string{}
	}
	known := false
	for k := range s.keys {
		known = known || strings.Contains(k, "|"+e.String())
	}
	// the runtimes of one session add to each other
	if old, ok := s.identity["runtimes"].(bson.M); ok && s.identity["address"] == doc["address"] {
		if now, ok := doc["runtimes"].(bson.M); ok {
			all := maps.Clone(old)
			maps.Copy(all, now)
			doc["runtimes"] = all
		}
	}
	maps.Copy(s.keys, keys)
	stored := bson.A{}
	for _, k := range slices.Sorted(maps.Keys(s.keys)) {
		stored = append(stored, bson.M{"k": k, "v": s.keys[k]})
	}
	doc["keys"] = stored
	s.identity = doc
	s.mu.Unlock()

	for _, k := range slices.Sorted(maps.Keys(keys)) {
		v := keys[k]
		prev, changed := s.changes.Observe(k, v)
		if !changed {
			continue
		}
		ev := c.event(KindPeerIdentityChanged, e)
		ev.Detail = "the identification of the PLC changed"
		switch {
		case strings.HasPrefix(k, "mac|"):
			ev.Kind, ev.Detail = KindPeerMACChanged, "the MAC address of the PLC changed"
		case strings.HasPrefix(k, "cert|"):
			ev.Kind, ev.Detail = KindCertChanged, "the certificate of the router changed"
		}
		ev.Value, ev.Previous = v, prev
		c.secEmit(ev)
	}
	if !known && len(keys) > 0 {
		ev := c.event(KindPeerIdentified, e)
		ev.Value, ev.Detail = fmt.Sprint(doc["netId"]), "first identification of the PLC"
		ev.Peer = doc
		c.secEmit(ev)
	}
}

// --- sessions and reads -----------------------------------------------------

// secSessionError reports the ends of a session that are of security interest.
func (c *Connection) secSessionError(e Endpoint, err error) {
	switch {
	case errors.Is(err, secure.ErrUntrusted) || jssecevents.IsCertError(err):
		ev := c.event(KindCertRejected, e)
		ev.Action, ev.Detail, ev.Error = "rejected", "the certificate of the router is not accepted", err.Error()
		c.secRepeat("cert|"+e.String(), ev)
	case errors.Is(err, client.ErrInvalidAnswer):
		ev := c.event(KindProtoBadResponse, e)
		ev.Source, ev.Action, ev.Detail, ev.Error = "library", "blocked", "malformed answer", err.Error()
		c.secRepeat("answer|"+e.String(), ev)
	}
}

// secReadRefused reports, once, a configured tag the PLC does not let read.
func (c *Connection) secReadRefused(e Endpoint, it *item, code adscodec.ReturnCode) {
	ev := c.event(KindAccessObjectNonexistent, e)
	ev.Detail = "the PLC does not have the variable of a tag"
	switch code {
	case adscodec.CodeAccessDenied:
		ev.Kind, ev.Detail = KindAccessReadDenied, "the PLC denies the read of a tag"
	case adscodec.CodeSymbolNotFound:
	default:
		return
	}
	ev.Action, ev.ObjectRef, ev.Error = "rejected", it.addr.String(), code.Error()
	if len(it.tags) > 0 {
		ev.Tag = it.tags[0].Tag
	}
	c.secOnce("read|"+e.String()+"|"+it.addr.id(), ev)
}

func (c *Connection) secState(e Endpoint, port uint16, state, prev string) {
	ev := c.event(KindRemoteState, e)
	ev.Value, ev.Previous, ev.ObjectRef = state, prev, fmt.Sprintf("AMS port %d", port)
	ev.Detail = "the state of a PLC runtime changed"
	c.secEmit(ev)
}

func (c *Connection) secProgramChanged(e Endpoint, port uint16, before, now string) {
	ev := c.event(KindProgramChanged, e)
	ev.Value, ev.Previous, ev.ObjectRef = now, before, fmt.Sprintf("AMS port %d", port)
	ev.Detail = "the program of the PLC changed (download or online change)"
	c.secEmit(ev)
}

// --- commands ---------------------------------------------------------------

func (c *Connection) commandEvent(kind string, doc bson.M) jssecevents.Event {
	e := c.event(kind, c.endpoint())
	e.Tag, e.ObjectRef = fieldStr(doc, "tag"), fieldStr(doc, "protocolSourceObjectAddress")
	if v := fieldStr(doc, "protocolSourceASDU"); v != "" {
		e.Fields = bson.M{"protocolSourceASDU": v}
	}
	return e
}

// secCommandFailed reports a command refused by the driver or by the PLC; a
// missing answer is not reported.
func (c *Connection) secCommandFailed(doc bson.M, err error) {
	var r refusal
	kind, desc := KindCmdRejected, ""
	switch code := returnCode(err); {
	case errors.Is(err, client.ErrOutcomeUnknown):
		return
	case errors.As(err, &r):
		desc = string(r)
		switch {
		case desc == expiredCommand:
			kind = KindCmdStaleTime
		case desc == noConnection:
			return
		case strings.Contains(desc, "no such variable"):
			kind = KindCmdObjectUnknown
		}
	case code != 0:
		desc = code.Error()
		if code == adscodec.CodeSymbolNotFound {
			kind = KindCmdObjectUnknown
		}
	default:
		return
	}
	e := c.commandEvent(kind, doc)
	e.Action, e.Detail = "rejected", desc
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
	if c.sec.rt == nil || math.IsNaN(value) || value == noNumber {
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
