/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package clientapp is the Beckhoff ADS client driver: it polls the variables
// of TwinCAT PLCs that the tags name, and writes commands to them.
package clientapp

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"ads-go/internal/drv"

	"github.com/otfabric/go-ads/ams"
	"github.com/otfabric/go-ads/secure"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmodel"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const (
	// DefaultPort is the TCP port of an AMS router.
	DefaultPort = 48898
	// DefaultSecurePort is that of Secure ADS.
	DefaultSecurePort = 8016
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

	// Notifications subscribes variables instead of polling them.
	Notifications        bool
	NotificationCycle    time.Duration
	NotificationMaxDelay time.Duration
	MaxNotifications     int // subscriptions of a runtime

	AutoCreateTags        bool
	AutoCreateCommandTags bool
	Topics                []string // symbol filters of automatic tags
	PeerIdentification    bool

	// Secure has who is trusted with Secure ADS; nil: plain ADS.
	Secure *secure.Client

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

		Notifications:        drv.Bool(doc, "useNotifications", false),
		NotificationCycle:    msDur(clamp(drv.Num(doc, "notificationCycle", 100), 10, 60000)),
		NotificationMaxDelay: msDur(clamp(drv.Num(doc, "notificationMaxDelay", 0), 0, 10000)),
		MaxNotifications:     int(clamp(drv.Num(doc, "maxNotifications", 500), 0, 1000)),

		AutoCreateTags:        drv.Bool(doc, "autoCreateTags", false),
		AutoCreateCommandTags: drv.Bool(doc, "autoCreateCommandTags", false),
		Topics:                drv.StrArr(doc, "topics"),
		PeerIdentification:    drv.Bool(doc, "peerIdentification", true),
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
	useSecurity := drv.Bool(doc, "useSecurity", false)
	port := DefaultPort
	if useSecurity {
		port = DefaultSecurePort
		s, err := loadSecurity(doc)
		if err != nil {
			c.errs = append(c.errs, fmt.Errorf("useSecurity: %w", err))
		}
		c.Secure = s
	}
	for _, s := range drv.StrArr(doc, "ipAddresses") {
		if strings.TrimSpace(s) == "" {
			continue
		}
		e, err := parseEndpoint(s, port)
		if err != nil {
			jslog.Log(jslog.LevelNoLog, "%s: ipAddresses entry ignored: %v", c.Name, err)
			continue
		}
		if useSecurity && e.Port == DefaultPort || !useSecurity && e.Port == DefaultSecurePort {
			jslog.Log(jslog.LevelNoLog, "%s: warning: useSecurity is %v with an address on port %d", c.Name, useSecurity, e.Port)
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

// loadSecurity reads our certificate and the trust in that of the router: its
// fingerprint, or the CA that signed it.
func loadSecurity(doc bson.M) (*secure.Client, error) {
	str := func(key string) string { return strings.TrimSpace(drv.Str(doc, key, "")) }
	cert, key, root := str("localCertFilePath"), str("privateKeyFilePath"), str("rootCertFilePath")
	var peers []string
	for _, p := range drv.StrArr(doc, "peerCertFilesPaths") {
		if p = strings.TrimSpace(p); p != "" {
			peers = append(peers, p)
		}
	}
	if cert == "" || key == "" {
		return nil, errors.New("localCertFilePath and privateKeyFilePath are required")
	}
	if (len(peers) == 0) == (root == "") {
		return nil, errors.New("set peerCertFilesPaths or rootCertFilePath, one of the two")
	}
	pair, err := tls.LoadX509KeyPair(cert, key)
	if err != nil {
		return nil, fmt.Errorf("our certificate: %w", err)
	}
	s := &secure.Client{Certificate: pair}
	for _, p := range peers {
		certs, err := readCerts(p)
		if err != nil {
			return nil, err
		}
		s.Fingerprints = append(s.Fingerprints, secure.FingerprintOf(certs[0]))
	}
	if root != "" {
		certs, err := readCerts(root)
		if err != nil {
			return nil, err
		}
		s.Roots = x509.NewCertPool()
		for _, c := range certs {
			s.Roots.AddCert(c)
		}
	}
	return s, nil
}

// readCerts reads the certificates of a PEM or a DER file.
func readCerts(path string) ([]*x509.Certificate, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var der []byte
	for block, rest := pem.Decode(data); block != nil; block, rest = pem.Decode(rest) {
		if block.Type == "CERTIFICATE" {
			der = append(der, block.Bytes...)
		}
	}
	if der == nil {
		der = data
	}
	certs, err := x509.ParseCertificates(der)
	if err != nil || len(certs) == 0 {
		return nil, fmt.Errorf("%s: no certificate: %v", path, err)
	}
	return certs, nil
}

// ParseEndpoint reads "host[:port]"; an IPv6 address with a port goes in
// brackets.
func ParseEndpoint(s string) (Endpoint, error) { return parseEndpoint(s, DefaultPort) }

func parseEndpoint(s string, defPort int) (Endpoint, error) {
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
	e := Endpoint{Host: strings.TrimSpace(host), Port: defPort}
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
