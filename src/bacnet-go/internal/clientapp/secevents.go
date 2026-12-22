/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Security events (secEvents collection) and the identification of the devices.
// Everything is detected by the driver, except the malformed frames, foreign
// answers and address conflicts that go-bacnet reports as diagnostics.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/otfabric/go-bacnet"
	"github.com/otfabric/go-bacnet/client"
	"github.com/otfabric/go-bacnet/service"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Protocol is the secEvents protocol field of this driver's events.
const Protocol = "bacnet"

// The kinds the driver reports, named as in the other drivers.
const (
	KindPeerIdentified      = "peer.identified"
	KindPeerIdentityChanged = "peer.identity_changed"
	KindPeerMACChanged      = "peer.mac_changed"
	KindPeerAddressChanged  = "peer.address_changed"
	KindPeerDuplicate       = "peer.duplicate_id"

	KindAccessObjectNonexistent = "access.object_nonexistent"

	KindCmdRejected      = "cmd.rejected"
	KindCmdObjectUnknown = "cmd.object_unknown"
	KindCmdUnnecessary   = "cmd.unnecessary"
	KindCmdStaleTime     = "cmd.stale_time"
	KindCmdOverwritten   = "cmd.overwritten"
	KindCmdForeignWrite  = "cmd.foreign_write"
	KindFloodControls    = "flood.controls"

	KindBBMDFailed   = "conn.registration_failed"
	KindBBMDLost     = "conn.registration_lost"
	KindBBMDRestored = "conn.registration_restored"

	KindProtoBadFrame     = "proto.bad_frame"
	KindProtoTxnMismatch  = "proto.txn_mismatch"
	KindProtoPeerMismatch = "proto.peer_mismatch"
	KindProtoUnsolicited  = "proto.unsolicited_response"
)

type kindInfo struct{ category, severity, technique string }

var catalogue = map[string]kindInfo{
	KindPeerIdentified:          {"peer", "info", ""},
	KindPeerIdentityChanged:     {"peer", "alert", "T0839"},
	KindPeerMACChanged:          {"peer", "warning", "T0830"},
	KindPeerAddressChanged:      {"peer", "warning", "T0830"},
	KindPeerDuplicate:           {"peer", "alert", "T0848"},
	KindAccessObjectNonexistent: {"access", "warning", "T0861"},
	KindCmdRejected:             {"control", "warning", "T0855"},
	KindCmdObjectUnknown:        {"control", "warning", "T0855"},
	KindCmdUnnecessary:          {"control", "notice", "T0855"},
	KindCmdStaleTime:            {"control", "warning", "T0831"},
	KindCmdOverwritten:          {"control", "warning", "T0855"},
	KindCmdForeignWrite:         {"control", "notice", "T0855"},
	KindFloodControls:           {"flood", "warning", "T0806"},
	KindBBMDFailed:              {"connection", "warning", ""},
	KindBBMDLost:                {"connection", "warning", ""},
	KindBBMDRestored:            {"connection", "info", ""},
	KindProtoBadFrame:           {"protocol", "notice", "T0866"},
	KindProtoTxnMismatch:        {"protocol", "notice", "T0830"},
	KindProtoPeerMismatch:       {"protocol", "warning", "T0830"},
	KindProtoUnsolicited:        {"protocol", "warning", "T0856"},
}

// Detection limits.
const (
	commandFloodMax    = 10
	commandFloodWindow = 10 * time.Second
	unsolicitedMax     = 20 // per device known, since late answers look the same
	unsolicitedWindow  = time.Minute
	repeatEvery        = 10 * time.Minute
	maxOnce            = 10000
	maxIdentityDevices = 200 // devices listed in stats.peerIdentity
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
	devices  map[uint32]bson.M
	identity bson.M // the document published; replaced, never modified

	bbmdDown      bool // a failed or lost BBMD registration was reported
	unsolicitedAt time.Time
	unsolicited   int // since unsolicitedAt
}

// SetSecurity sets, before Start, where the security events go (nil: only
// logged) and the realtimeData collection the command checks read.
func (c *Connection) SetSecurity(w *jssecevents.Writer, origin jssecevents.Origin, rt *mongo.Collection) {
	c.sec.w, c.sec.origin, c.sec.rt = w, origin, rt
}

// seedIdentity starts the change detection from the stored identity.
func (c *Connection) seedIdentity(stored bson.M) {
	s := &c.sec
	s.keys, s.devices, s.once = map[string]string{}, map[uint32]bson.M{}, map[string]bool{}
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
	for _, d := range jsmongo.GetDocArray(stored, "devices") {
		if i := jsmongo.GetDouble(d, "deviceInstance", -1); i >= 0 {
			s.devices[uint32(i)] = d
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

// secRepeat reports e at most once per repeatEvery for key. It tells whether
// it did.
func (c *Connection) secRepeat(key string, e jssecevents.Event) bool {
	ok, n := c.sec.repeat.Allow(key, time.Now())
	if ok {
		e.Count = n
		c.secEmit(e)
	}
	return ok
}

func (d *device) event(kind string) jssecevents.Event {
	return d.c.deviceEvent(kind, d.inst, d.getTarget())
}

func (c *Connection) deviceEvent(kind string, inst uint32, t client.Target) jssecevents.Event {
	return jssecevents.Event{Kind: kind, PeerAddress: t.Endpoint.String(), Fields: bson.M{"deviceInstance": int(inst)}}
}

// --- identification ---------------------------------------------------------

// identityProps are the Device properties read when a session starts, with
// the names stored in stats.peerIdentity.
var identityProps = []struct {
	prop    bacnet.PropertyIdentifier
	field   string
	compare bool // part of the compared identification
}{
	{bacnet.PropertyVendorName, "vendorName", true},
	{bacnet.PropertyVendorIdentifier, "vendorId", true},
	{bacnet.PropertyModelName, "modelName", true},
	{bacnet.PropertyFirmwareRevision, "firmwareRevision", true},
	{bacnet.PropertyApplicationSoftwareVersion, "softwareVersion", true},
	{bacnet.PropertySerialNumber, "serialNumber", true},
	{bacnet.PropertyProtocolRevision, "protocolRevision", true},
	{bacnet.PropertyObjectName, "name", false},
	{bacnet.PropertyLocation, "location", false},
	{bacnet.PropertyDescription, "description", false},
	{bacnet.PropertySystemStatus, "systemStatus", false},
}

// identification is what a device says of itself.
type identification struct {
	fields  map[string]string
	compare string
}

func (i identification) summary() string {
	var p []string
	for _, f := range []string{"name", "vendorName", "modelName", "firmwareRevision", "serialNumber"} {
		if v := i.fields[f]; v != "" {
			p = append(p, v)
		}
	}
	if len(p) == 0 {
		return "(no identification)"
	}
	return strings.Join(p, " / ")
}

// identify checks that the address answers as the device and reads its
// identification.
func (d *device) identify(ctx context.Context) (identification, error) {
	id := identification{fields: map[string]string{}}
	_, err := d.cl.ReadProperty(ctx, d.getTarget(), d.object(), bacnet.PropertyReference{Identifier: bacnet.PropertyObjectIdentifier})
	if err != nil {
		if ctx.Err() == nil {
			d.c.countError(err)
		}
		var er *bacnet.ErrorResponse
		if errors.As(err, &er) && er.Code == bacnet.ErrorCodeUnknownObject {
			return id, errOtherDevice
		}
		return id, err
	}
	d.lastAnswer = time.Now()
	spec := service.ReadAccessSpecification{Object: d.object()}
	for _, p := range identityProps {
		spec.Properties = append(spec.Properties, bacnet.PropertyReference{Identifier: p.prop})
	}
	res, err := d.read(ctx, []service.ReadAccessSpecification{spec})
	if err != nil {
		return id, err
	}
	var parts []string
	for i, p := range identityProps {
		r := res[readKey(d.object(), spec.Properties[i])]
		if r.err != nil {
			continue
		}
		v := printable(Decode(r.v, nil).Str)
		if v == "" {
			continue
		}
		id.fields[p.field] = v
		if p.compare {
			parts = append(parts, v)
		}
	}
	id.compare = strings.Join(parts, " | ")
	d.mu.Lock()
	d.name = id.fields["name"]
	d.mu.Unlock()
	return id, nil
}

// secIdentified publishes the identity of a device in the statistics and
// reports what changed since the previous session.
func (c *Connection) secIdentified(d *device, id identification) {
	if !c.Cfg.PeerIdentification {
		return
	}
	t := d.getTarget()
	doc := bson.M{"deviceInstance": int(d.inst), "address": targetText(t)}
	for k, v := range id.fields {
		if n, err := strconv.Atoi(v); err == nil && (k == "vendorId" || k == "protocolRevision" || k == "systemStatus") {
			doc[k] = n
			continue
		}
		doc[k] = v
	}
	keys := map[string]string{}
	if id.compare != "" {
		keys[fmt.Sprintf("device:%d", d.inst)] = id.compare
	}
	ip := t.Endpoint.Addr.Addr().Unmap()
	if t.Address.Scope() != bacnet.AddressRemoteStation {
		if mac := lookupMAC(ip); mac != "" {
			doc["mac"] = mac
			keys[fmt.Sprintf("mac:%d", d.inst)] = mac
		}
	}
	s := &c.sec
	s.mu.Lock()
	_, known := s.devices[d.inst]
	s.devices[d.inst] = doc
	for k, v := range keys {
		s.keys[k] = v
	}
	s.identity = identityDoc(s.devices, s.keys)
	s.mu.Unlock()
	for k, v := range keys {
		prev, changed := s.changes.Observe(k, v)
		if !changed {
			continue
		}
		e := d.event(KindPeerIdentityChanged)
		e.Detail = fmt.Sprintf("identification of device %d changed", d.inst)
		if strings.HasPrefix(k, "mac:") {
			e.Kind, e.Detail = KindPeerMACChanged, fmt.Sprintf("MAC address of device %d changed", d.inst)
		}
		e.ObjectRef, e.Value, e.Previous = k, v, prev
		c.secEmit(e)
	}
	if !known {
		e := d.event(KindPeerIdentified)
		e.Value, e.Detail = id.summary(), fmt.Sprintf("first identification of device %d", d.inst)
		c.secEmit(e)
	}
}

var lookupMAC = func(ip netip.Addr) string {
	if ip.IsLoopback() {
		return ""
	}
	return jssecevents.LookupMAC(ip)
}

func identityDoc(devices map[uint32]bson.M, keys map[string]string) bson.M {
	insts := make([]uint32, 0, len(devices))
	for i := range devices {
		insts = append(insts, i)
	}
	sort.Slice(insts, func(i, j int) bool { return insts[i] < insts[j] })
	id := bson.M{"collectedAt": time.Now(), "deviceCount": len(insts)}
	if len(insts) > maxIdentityDevices {
		insts = insts[:maxIdentityDevices]
	}
	devs, stored := bson.A{}, bson.A{}
	for _, i := range insts {
		devs = append(devs, devices[i])
		for _, k := range []string{fmt.Sprintf("device:%d", i), fmt.Sprintf("mac:%d", i)} {
			if v := keys[k]; v != "" {
				stored = append(stored, bson.M{"k": k, "v": v})
			}
		}
	}
	id["devices"], id["keys"] = devs, stored
	return id
}

func printable(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, s))
}

func (c *Connection) secAddressChanged(d *device, old, now client.Target) {
	e := d.event(KindPeerAddressChanged)
	e.Previous, e.Value = targetText(old), targetText(now)
	e.Detail = fmt.Sprintf("device %d answers from another address", d.inst)
	c.secEmit(e)
}

func (c *Connection) secOtherDevice(d *device) {
	e := d.event(KindPeerIdentityChanged)
	e.Previous = fmt.Sprintf("device %d", d.inst)
	e.Detail = "another device answers at the address"
	c.secRepeat(fmt.Sprintf("other|%d", d.inst), e)
}

func (c *Connection) secDuplicate(inst uint32, first, second string) {
	jslog.Log(jslog.LevelDetailed, "%s: device %d answers at %s and at %s", c.Cfg.Name, inst, first, second)
	c.secRepeat(fmt.Sprintf("dup|%d", inst), jssecevents.Event{Kind: KindPeerDuplicate, PeerAddress: second, Previous: first,
		Value: second, Fields: bson.M{"deviceInstance": int(inst)},
		Detail: fmt.Sprintf("device instance %d answers from two addresses", inst)})
}

// --- traffic ----------------------------------------------------------------

// secDiagnostic maps go-bacnet's diagnostics about hostile or broken traffic.
func (c *Connection) secDiagnostic(d client.Diagnostic) {
	kind := ""
	switch d.Kind {
	case "malformed":
		kind = KindProtoBadFrame
	case "wrong_source":
		kind = KindProtoPeerMismatch
	case "wrong_service":
		kind = KindProtoTxnMismatch
	case "duplicate_device_instance":
		kind = KindPeerDuplicate
	case "unknown_invoke_id":
		c.secUnsolicited()
		return
	case "foreign_device":
		c.secForeignDevice(d)
		return
	case "transport", "queue_drop":
		jslog.Log(jslog.LevelDetailed, "%s: %s: %s", c.Cfg.Name, d.Kind, d.Message)
		return
	default:
		return
	}
	e := jssecevents.Event{Kind: kind, Source: "library", Action: "blocked", Detail: d.Message}
	if kind == KindPeerDuplicate {
		e.Action = "observed"
	}
	f := bson.M{}
	for k, v := range d.Fields {
		f[k] = fmt.Sprint(v)
	}
	if len(f) > 0 {
		e.Fields = f
	}
	c.secRepeat("diag|"+d.Kind, e)
}

// secUnsolicited counts the answers to no pending request. A late answer, or
// the second one to a repeated request, is one too: only many are reported.
// The library does not tell where they come from.
func (c *Connection) secUnsolicited() {
	s, now := &c.sec, time.Now()
	s.mu.Lock()
	if now.Sub(s.unsolicitedAt) >= unsolicitedWindow {
		s.unsolicitedAt, s.unsolicited = now, 0
	}
	s.unsolicited++
	n := s.unsolicited
	s.mu.Unlock()
	if n <= unsolicitedMax {
		return
	}
	c.mu.Lock()
	limit := unsolicitedMax * max(1, len(c.devices))
	c.mu.Unlock()
	if n != limit+1 { // once per window
		return
	}
	c.secRepeat("unsolicited", jssecevents.Event{Kind: KindProtoUnsolicited, Source: "library", Action: "blocked",
		Detail: fmt.Sprintf("more than %d answers to no pending request within %s", limit, unsolicitedWindow)})
}

// secForeignDevice reports the state of the registration with the BBMD, and
// hosts that pose as it.
func (c *Connection) secForeignDevice(d client.Diagnostic) {
	jslog.Log(jslog.LevelDetailed, "%s: %s: %s %v", c.Cfg.Name, d.Kind, d.Message, d.Fields)
	e := jssecevents.Event{Source: "library", PeerAddress: c.Cfg.BBMD}
	failure, failed := d.Fields["failure"]
	_, valid := d.Fields["valid_for"]
	from, peer := d.Fields["from"]
	switch {
	case failed && valid: // a renewal got no answer, the registration still holds
		return
	case failed:
		e.Kind, e.Value, e.Error = KindBBMDFailed, fmt.Sprint(failure), fmt.Sprint(d.Fields["error"])
		e.Detail = "not registered with the BBMD: no broadcasts from other subnets"
	case strings.HasSuffix(d.Message, "registration recovered"):
		c.sec.mu.Lock()
		down := c.sec.bbmdDown
		c.sec.bbmdDown = false
		c.sec.mu.Unlock()
		if down {
			e.Kind, e.Detail = KindBBMDRestored, "registered with the BBMD again"
			c.secEmit(e)
		}
		return
	case strings.HasPrefix(d.Message, "foreign-device registration expired"):
		e.Kind, e.Detail = KindBBMDLost, "the registration with the BBMD ended without a renewal"
	case peer && (strings.HasPrefix(d.Message, "Forwarded-NPDU from non-BBMD") || strings.HasPrefix(d.Message, "BVLC-Result from unexpected")):
		e.Kind, e.Action, e.PeerAddress = KindProtoPeerMismatch, "blocked", fmt.Sprint(from)
		e.Detail = "a host that is not the BBMD sent a message only the BBMD sends"
		c.secRepeat("diag|bbmd_peer|"+e.PeerAddress, e)
		return
	default: // broadcasts of the local subnet and late results are normal
		return
	}
	if c.secRepeat("bbmd|"+e.Kind, e) {
		c.sec.mu.Lock()
		c.sec.bbmdDown = true
		c.sec.mu.Unlock()
	}
}

// secReadRefused reports, once, a configured tag whose object or property the
// device does not have.
func (c *Connection) secReadRefused(d *device, b *binding, err error) {
	var er *bacnet.ErrorResponse
	if !errors.As(err, &er) || er.Code != bacnet.ErrorCodeUnknownObject && er.Code != bacnet.ErrorCodeUnknownProperty {
		return
	}
	e := d.event(KindAccessObjectNonexistent)
	e.Action, e.ObjectRef, e.Tag, e.Error = "rejected", b.Addr.Key(), b.Tag, errText(err)
	e.Detail = "the device does not have the object or property of a tag"
	c.secOnce(fmt.Sprintf("read|%d|%s", d.inst, b.Addr.Key()), e)
}

// --- commands ---------------------------------------------------------------

func (c *Connection) commandEvent(kind string, doc bson.M) jssecevents.Event {
	f := bson.M{}
	for _, k := range []string{"protocolSourceCommonAddress", "protocolSourceObjectAddress", "protocolSourceASDU"} {
		if v := fieldStr(doc, k); v != "" {
			f[k] = v
		}
	}
	e := jssecevents.Event{Kind: kind, Tag: fieldStr(doc, "tag"), ObjectRef: fieldStr(doc, "protocolSourceObjectAddress"), Fields: f}
	if inst, err := deviceInstance(doc); err == nil {
		c.mu.Lock()
		d := c.devices[inst]
		c.mu.Unlock()
		if d != nil {
			e.PeerAddress = d.getTarget().Endpoint.String()
		}
	}
	return e
}

// secCommandRefused reports a command refused by the driver (kind given) or
// by the device (err); a missing answer is not reported.
func (c *Connection) secCommandRefused(doc bson.M, kind, desc string, err error) {
	if err != nil {
		if !isAnswer(err) {
			return
		}
		kind, desc = KindCmdRejected, "the device refused the command: "+errText(err)
		var er *bacnet.ErrorResponse
		if errors.As(err, &er) && (er.Code == bacnet.ErrorCodeUnknownObject || er.Code == bacnet.ErrorCodeUnknownProperty) {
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
func (c *Connection) secCommand(doc bson.M, value float64, numeric bool) {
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
	if c.sec.rt == nil || !numeric || math.IsNaN(value) {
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
