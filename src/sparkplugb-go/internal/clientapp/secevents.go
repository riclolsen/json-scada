/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Security events (secEvents collection).

import (
	"context"
	"fmt"
	"math"
	"net"
	"strings"
	"sync"
	"time"

	sparkplugb "github.com/otfabric/go-sparkplugb"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"
	"github.com/riclolsen/json-scada/src/go-common/jssecevents"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Protocol is the secEvents protocol field of this driver's events.
const Protocol = "sparkplug-b"

// The kinds the driver reports, named as in the other drivers.
const (
	KindTLSCertRejected  = "tls.cert_rejected"
	KindAuthFailed       = "auth.failed"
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
	KindTLSCertRejected:  {"tls", "alert", "T0830"},
	KindAuthFailed:       {"auth", "alert", "T0859"},
	KindCmdRejected:      {"control", "warning", "T0855"},
	KindCmdObjectUnknown: {"control", "warning", "T0855"},
	KindCmdUnnecessary:   {"control", "notice", "T0855"},
	KindCmdStaleTime:     {"control", "warning", "T0831"},
	KindFloodControls:    {"flood", "warning", "T0806"},
	KindProtoBadResponse: {"protocol", "warning", "T0866"},
	KindProtoTxnMismatch: {"protocol", "notice", "T0830"},
}

// Detection limits.
const (
	commandFloodMax    = 10
	commandFloodWindow = 10 * time.Second
	repeatEvery        = 10 * time.Minute
)

// connSec is the security event state of one connection.
type connSec struct {
	w      *jssecevents.Writer
	origin jssecevents.Origin
	rt     *mongo.Collection
	repeat jssecevents.Throttle

	once  sync.Once
	flood jssecevents.RateLimit
}

// SetSecurity sets, before Start, where the security events go (nil: only
// logged) and the realtimeData collection the command checks read.
func (c *Connection) SetSecurity(w *jssecevents.Writer, origin jssecevents.Origin, rt *mongo.Collection) {
	c.sec.w, c.sec.origin, c.sec.rt = w, origin, rt
}

func (c *Connection) secEmit(e jssecevents.Event) {
	info := catalogue[e.Kind]
	e.Category, e.Severity, e.Technique = info.category, info.severity, info.technique
	e.Protocol, e.Role = Protocol, "client"
	if e.Source == "" {
		e.Source = "driver"
	}
	if e.PeerAddress == "" {
		e.PeerAddress = c.currentEndpoint().Address()
	}
	if host, _, err := net.SplitHostPort(e.PeerAddress); err == nil && net.ParseIP(host) != nil {
		e.PeerIP = host
	}
	if c.sec.w == nil {
		jslog.Log(jslog.LevelDetailed, "Security event %s [%s] %s %s", e.Kind, e.Severity, e.PeerAddress, e.Detail)
		return
	}
	c.sec.w.Emit(c.sec.origin, e)
}

// secRepeat reports e at most once per repeatEvery for key.
func (c *Connection) secRepeat(key string, e jssecevents.Event) {
	if ok, n := c.sec.repeat.Allow(key, time.Now()); ok {
		e.Count = n
		c.secEmit(e)
	}
}

// secConnectFailed reports a broker whose certificate was refused, or that
// refuses the login of the driver.
func (c *Connection) secConnectFailed(ep Endpoint, err error) {
	if err == nil {
		return
	}
	text := strings.ToLower(err.Error())
	e := jssecevents.Event{PeerAddress: ep.Address(), Error: err.Error()}
	switch {
	case jssecevents.IsCertError(err), strings.Contains(text, "x509:"), strings.Contains(text, "certificate"):
		e.Kind, e.Action, e.Detail = KindTLSCertRejected, "rejected", "the TLS certificate of the broker, or the one of the driver, was refused"
	case strings.Contains(text, "not authorized"), strings.Contains(text, "bad user name or password"):
		e.Kind, e.Action, e.Detail = KindAuthFailed, "rejected", "the broker refused the login of the driver"
	default:
		return
	}
	c.secRepeat(e.Kind+"|"+ep.Address(), e)
}

// secProtocol reports what the library found wrong with a message. The IDs are
// those of its topic, which anyone allowed to publish may choose.
func (c *Connection) secProtocol(kind string, n sparkplugb.NodeEvent, detail string) {
	e := jssecevents.Event{Kind: kind, Source: "library", Action: "observed", Detail: detail}
	if n.GroupID != "" {
		e.ObjectRef = DevicePath(n.GroupID, n.EdgeNodeID, n.DeviceID)
		e.FC = n.Type.String()
	}
	if n.Err != nil {
		e.Error = n.Err.Error()
	}
	c.secRepeat(kind+"|"+detail+"|"+nodeKey(n.GroupID, n.EdgeNodeID), e)
}

// --- commands ---------------------------------------------------------------

func commandEvent(kind string, doc bson.M) jssecevents.Event {
	e := jssecevents.Event{Kind: kind, Tag: fieldStr(doc, "tag"), ObjectRef: fieldStr(doc, "protocolSourceObjectAddress")}
	if v := fieldStr(doc, "protocolSourceASDU"); v != "" {
		e.Fields = bson.M{"protocolSourceASDU": v}
	}
	return e
}

func (c *Connection) secCommandRefused(doc bson.M, kind, desc string) {
	e := commandEvent(kind, doc)
	e.Action, e.Detail = "rejected", desc
	c.secEmit(e)
}

func (c *Connection) secCommandStale(doc bson.M, ts time.Time) {
	e := commandEvent(KindCmdStaleTime, doc)
	e.Action, e.Value, e.Detail = "rejected", ts.UTC().Format(time.RFC3339), "command older than its expiry, not executed"
	c.secEmit(e)
}

// secCommand counts a command for the flood detector and checks, in the
// background, a numeric one against the value its supervised point has.
func (c *Connection) secCommand(doc bson.M, value float64, numeric bool) {
	c.sec.once.Do(func() { c.sec.flood = jssecevents.RateLimit{Max: commandFloodMax, Window: commandFloodWindow} })
	if over, n := c.sec.flood.Hit("cmd", time.Now()); over {
		e := commandEvent(KindFloodControls, doc)
		e.Value, e.Detail = fmt.Sprint(n), fmt.Sprintf("more than %d commands within %s", commandFloodMax, commandFloodWindow)
		c.secEmit(e)
	}
	if c.sec.rt == nil || !numeric {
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
		e := commandEvent(KindCmdUnnecessary, doc)
		e.Value, e.Detail = fmt.Sprint(value), "the supervised point already had the commanded value"
		c.secEmit(e)
	}()
}
