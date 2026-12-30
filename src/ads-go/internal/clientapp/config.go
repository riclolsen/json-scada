/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package clientapp is the Beckhoff ADS client driver: it polls the variables
// of TwinCAT PLCs that the tags name, and writes commands to them.
package clientapp

import (
	"errors"
	"fmt"
	"math"
	"net"
	"strconv"
	"strings"
	"time"

	"ads-go/internal/drv"

	"github.com/otfabric/go-ads/ams"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmodel"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const (
	// DefaultPort is the TCP port of an AMS router.
	DefaultPort = 48898
	// defaultAmsPort is the first PLC runtime of TwinCAT 3.
	defaultAmsPort = 851
	// defaultLocalAmsPort is our AMS port unless configured.
	defaultLocalAmsPort = 33000
)

// Config is one normalized ADS protocolConnections document.
type Config struct {
	Name       string
	ConnNumber float64

	// Endpoints are the addresses of the AMS router, tried in turn.
	Endpoints []Endpoint
	LocalBind string

	// NetID is that of the PLC; zero: asked on UDP.
	NetID ams.NetID
	// AmsPort is the runtime of the tags without a common address.
	AmsPort uint16
	// LocalNetID is ours, as in the route of the PLC; zero: the local IPv4
	// address followed by .1.1.
	LocalNetID   ams.NetID
	LocalAmsPort uint16

	Timeout         time.Duration
	PollingInterval time.Duration
	GiInterval      time.Duration
	// SumCommands reads many variables with one request.
	SumCommands bool
	// CommandsEnabled lets the commands of this connection write to the PLC.
	CommandsEnabled bool

	KeepProtocolRunningWhileInactive bool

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
		LocalBind:       strings.TrimSpace(drv.Str(doc, "ipAddressLocalBind", "")),
		AmsPort:         portKey(doc, "amsPort", defaultAmsPort),
		LocalAmsPort:    portKey(doc, "localAmsPort", defaultLocalAmsPort),
		Timeout:         msDur(clamp(drv.Num(doc, "timeoutMs", 3000), 100, 60000)),
		PollingInterval: msDur(clamp(drv.Num(doc, "pollingInterval", 1000), 50, 86400000)),
		GiInterval:      time.Duration(clamp(drv.Num(doc, "giInterval", 300), 5, 86400)) * time.Second,
		SumCommands:     drv.Bool(doc, "useSumCommands", true),
		CommandsEnabled: drv.Bool(doc, "commandsEnabled", false),
	}
	c.Name = strings.TrimSpace(drv.Str(doc, "name", ""))
	if c.Name == "" {
		c.Name = App.Name + "-" + drv.JSNumberString(c.ConnNumber)
	}
	// Another NetID than the configured one may be another device: a wrong one
	// is an error, not a default.
	netID := func(key string) (id ams.NetID) {
		s := strings.TrimSpace(drv.Str(doc, key, ""))
		if s == "" {
			return id
		}
		id, err := ams.ParseNetID(s)
		if err != nil {
			c.errs = append(c.errs, fmt.Errorf("%s: %w", key, err))
		}
		return id
	}
	c.NetID = netID("amsNetId")
	c.LocalNetID = netID("localAmsNetId")
	// Never talk in clear to a connection that asks for security.
	if drv.Bool(doc, "useSecurity", false) {
		c.errs = append(c.errs, errors.New("useSecurity: Secure ADS is not implemented yet"))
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

func portKey(doc bson.M, key string, def uint16) uint16 {
	v := drv.Num(doc, key, float64(def))
	if v < 1 || v > math.MaxUint16 {
		return def
	}
	return uint16(v)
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

// markSharedRouters refuses a connection with the router address of an earlier
// one: a router keeps one connection for each remote address, so the two would
// close each other's.
func markSharedRouters(conns []*Connection) {
	taken := map[string]string{}
	for _, c := range conns {
		if c.ConfigErr != nil {
			continue
		}
		for _, e := range c.Cfg.Endpoints {
			k := strings.ToLower(e.String())
			if other := taken[k]; other != "" {
				c.ConfigErr = fmt.Errorf("router %s is used by connection %s: a router accepts one connection from a host, "+
					"select the runtimes with protocolSourceCommonAddress in one connection", e, other)
				break
			}
		}
		if c.ConfigErr != nil {
			continue
		}
		for _, e := range c.Cfg.Endpoints {
			taken[strings.ToLower(e.String())] = c.Cfg.Name
		}
	}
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

func clamp(f, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, f)) }

func msDur(ms float64) time.Duration { return time.Duration(ms * float64(time.Millisecond)) }
