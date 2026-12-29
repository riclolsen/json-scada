/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package clientapp is the S7 client driver: it polls the memory areas of
// Siemens S7 PLCs that the tags name and executes commandsQueue inserts as
// S7 write requests.
package clientapp

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"strconv"
	"strings"
	"time"

	"s7-go/internal/drv"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/wire"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmodel"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// DefaultPort is the ISO-on-TCP port (RFC 1006).
const DefaultPort = 102

// Config is one normalized S7 protocolConnections document.
type Config struct {
	Name       string
	ConnNumber float64

	CommandsEnabled bool
	// Endpoints are the addresses of the PLC, tried in turn.
	Endpoints []Endpoint
	LocalBind string

	Rack, Slot int
	// LocalTSAP and RemoteTSAP are what the connection request carries. The
	// remote one is made of the rack and the slot unless configured.
	LocalTSAP, RemoteTSAP uint16
	MaxPDU                int

	Timeout         time.Duration
	PollingInterval time.Duration
	GiInterval      time.Duration
	// MaxGap is how many unused bytes a read may take to join two tags.
	MaxGap int

	KeepProtocolRunningWhileInactive bool
	PeerIdentification               bool
	StoredIdentity                   bson.M

	errs []error // of the keys that have no safe default
}

// Endpoint is one entry of ipAddresses.
type Endpoint struct {
	Host string
	Port int
}

func (e Endpoint) String() string { return net.JoinHostPort(e.Host, strconv.Itoa(e.Port)) }

// Normalize reads a protocolConnections document permissively.
func Normalize(doc bson.M) Config {
	c := Config{
		ConnNumber:      drv.Num(doc, "protocolConnectionNumber", 0),
		CommandsEnabled: drv.Bool(doc, "commandsEnabled", false),
		LocalBind:       strings.TrimSpace(drv.Str(doc, "ipAddressLocalBind", "")),
		Rack:            int(clamp(drv.Num(doc, "rack", 0), 0, 7)),
		Slot:            int(clamp(drv.Num(doc, "slot", 1), 0, 31)),
		MaxPDU:          int(clamp(drv.Num(doc, "maxPduSize", 480), 240, 960)),
		Timeout:         msDur(clamp(drv.Num(doc, "timeoutMs", 3000), 100, 60000)),
		PollingInterval: msDur(clamp(drv.Num(doc, "pollingInterval", 1000), 50, 86400000)),
		GiInterval:      time.Duration(clamp(drv.Num(doc, "giInterval", 300), 5, 86400)) * time.Second,
		MaxGap:          int(clamp(drv.Num(doc, "maxAddressGap", 8), 0, 400)),

		PeerIdentification: drv.Bool(doc, "peerIdentification", true),
	}
	c.Name = strings.TrimSpace(drv.Str(doc, "name", ""))
	if c.Name == "" {
		c.Name = App.Name + "-" + drv.JSNumberString(c.ConnNumber)
	}
	c.StoredIdentity = jsmongo.GetDoc(jsmongo.GetDoc(doc, "stats"), "peerIdentity")

	var err error
	if c.LocalTSAP, err = wire.BuildTSAP(1, 0, 0); err != nil {
		c.errs = append(c.errs, err)
	}
	if c.RemoteTSAP, err = wire.BuildTSAP(3, c.Rack, c.Slot); err != nil {
		c.errs = append(c.errs, err)
	}
	// Another TSAP than the configured one may reach another module: a wrong
	// one is an error, not a default.
	if s := strings.TrimSpace(drv.Str(doc, "localTsap", "")); s != "" {
		if c.LocalTSAP, err = ParseTSAP(s); err != nil {
			c.errs = append(c.errs, fmt.Errorf("localTsap: %w", err))
		}
	}
	if s := strings.TrimSpace(drv.Str(doc, "remoteTsap", "")); s != "" {
		if c.RemoteTSAP, err = ParseTSAP(s); err != nil {
			c.errs = append(c.errs, fmt.Errorf("remoteTsap: %w", err))
		}
	}
	for _, s := range drv.StrArr(doc, "ipAddresses") {
		if strings.TrimSpace(s) == "" {
			continue
		}
		e, err := ParseEndpoint(s)
		if err != nil {
			jslog.Log(jslog.LevelNoLog, "%s: ipAddresses entry ignored: %v", c.Name, err)
			continue
		}
		c.Endpoints = append(c.Endpoints, e)
	}
	return c
}

// applyInstance takes the settings of the protocolDriverInstances document.
func (c *Config) applyInstance(inst bson.M) {
	c.KeepProtocolRunningWhileInactive = jsmodel.InstanceFromDoc(inst).KeepProtocolRunningWhileInactive
}

// Validate reports a configuration the driver cannot run with.
func (c Config) Validate() error {
	if len(c.Endpoints) == 0 {
		return errors.New("no valid address in ipAddresses")
	}
	return errors.Join(c.errs...)
}

// ParseTSAP reads a TSAP as TIA Portal and STEP 7 show it: two hexadecimal
// octets, 03.02, 03:02, 0x0302 or 0302.
func ParseTSAP(s string) (uint16, error) {
	t := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "0x")
	t = strings.NewReplacer(".", "", ":", "", " ", "").Replace(t)
	b, err := hex.DecodeString(t)
	if err != nil || len(b) != 2 {
		return 0, fmt.Errorf("invalid TSAP %q: want two hexadecimal octets, as in 03.02", s)
	}
	return uint16(b[0])<<8 | uint16(b[1]), nil
}

// ParseEndpoint reads "host[:port]"; an IPv6 address with a port goes in
// brackets.
func ParseEndpoint(s string) (Endpoint, error) {
	s = strings.TrimSpace(s)
	host, port := s, ""
	if strings.HasPrefix(s, "[") || strings.Count(s, ":") == 1 {
		var err error
		if h, ok := strings.CutSuffix(s, "]"); ok {
			host = strings.TrimPrefix(h, "[")
		} else if host, port, err = net.SplitHostPort(s); err != nil {
			return Endpoint{}, fmt.Errorf("%q: %w", s, err)
		}
	}
	e := Endpoint{Host: strings.TrimSpace(host), Port: DefaultPort}
	if port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return Endpoint{}, fmt.Errorf("%q: invalid port", s)
		}
		e.Port = int(n)
	}
	if e.Host == "" {
		return Endpoint{}, fmt.Errorf("%q: no address", s)
	}
	return e, nil
}

// newClient makes the S7 client of a session with an endpoint. It can only
// read, write when commands are enabled, and ask for the identification.
func (c Config) newClient(e Endpoint) (*client.Client, error) {
	jobs := []byte{wire.FuncReadVar}
	if c.CommandsEnabled {
		jobs = append(jobs, wire.FuncWriteVar)
	}
	dialer := &net.Dialer{Timeout: c.Timeout, KeepAlive: 15 * time.Second}
	if c.LocalBind != "" {
		host := c.LocalBind
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h // the port of a client connection is the system's choice
		}
		if host != "" {
			a, err := net.ResolveTCPAddr("tcp", net.JoinHostPort(host, "0"))
			if err != nil {
				return nil, fmt.Errorf("ipAddressLocalBind: %w", err)
			}
			dialer.LocalAddr = a
		}
	}
	opts := []client.Option{
		client.WithPort(e.Port),
		client.WithRackSlot(c.Rack, c.Slot),
		client.WithTSAP(c.LocalTSAP, c.RemoteTSAP),
		client.WithMaxPDU(c.MaxPDU),
		client.WithTimeout(c.Timeout),
		client.WithRequestTimeout(c.Timeout),
		client.WithAllowedJobs(jobs...),
		client.WithAllowedUserdata(wire.UserdataGroupCPU),
		client.WithDialer(func(ctx context.Context, network, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, addr)
		}),
	}
	if jslog.Level() >= jslog.LevelDebug {
		h := slog.New(jslog.NewTextSlogger().Handler()).With("connection", c.Name).Handler()
		opts = append(opts, client.WithLogger(client.NewSlogLogger(h)))
	}
	return client.New(e.Host, opts...), nil
}

func clamp(f, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, f)) }

func msDur(ms float64) time.Duration { return time.Duration(ms * float64(time.Millisecond)) }
