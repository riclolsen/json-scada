/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package clientapp is the BACNET client driver: it finds BACnet/IP devices
// (Who-Is or configured addresses), creates tags from their object lists,
// keeps the tags updated by change-of-value notifications and polling, and
// executes commandsQueue inserts as WriteProperty requests.
package clientapp

import (
	"encoding/hex"
	"fmt"
	"math"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"bacnet-go/internal/drv"

	"github.com/otfabric/go-bacnet"
	"github.com/otfabric/go-bacnet/bip"
	"github.com/otfabric/go-bacnet/client"
	"github.com/riclolsen/json-scada/src/go-common/jsfiles"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// DefaultPort is the BACnet/IP UDP port (0xBAC0).
const DefaultPort = 47808

// Config is one normalized BACNET protocolConnections document.
type Config struct {
	Name       string
	ConnNumber float64

	CommandsEnabled bool
	// LocalBind is the UDP address to bind, "" for the default.
	LocalBind string
	Interface string
	// Static are the devices of ipAddresses; empty means broadcast discovery.
	Static []StaticAddress
	// DeviceInstances limits the devices served; empty means all found.
	DeviceInstances []uint32
	BBMD            string
	BBMDTTL         time.Duration

	Timeout         time.Duration
	MaxRetries      int
	PollingInterval time.Duration
	GiInterval      time.Duration

	UseCOV       bool
	COVLifetime  uint32
	COVConfirmed bool

	// CommandPriority is the priority of commands whose address has none;
	// 0 writes without a priority.
	CommandPriority int
	// PriorityCheckInterval is the period of the reads of the priority
	// arrays that detect writes by others; 0 does not read them.
	PriorityCheckInterval time.Duration

	AutoCreateTags        bool
	AutoCreateCommandTags bool
	ObjectTypes           map[bacnet.ObjectType]bool

	KeepProtocolRunningWhileInactive bool
	PeerIdentification               bool
	StoredIdentity                   bson.M
	// Files is the fileTransfer object of the connection (files.go).
	Files jsfiles.Settings
}

// StaticAddress is one entry of ipAddresses: a device on BACnet/IP, or one
// behind a BACnet router (network and MAC, with the router's IP address).
type StaticAddress struct {
	Text    string
	Host    string // host or IP, resolved when used
	Port    uint16
	Routed  bool
	Network uint16
	MAC     []byte
}

// Normalize reads a protocolConnections document permissively.
func Normalize(doc bson.M) Config {
	c := Config{
		ConnNumber:      drv.Num(doc, "protocolConnectionNumber", 0),
		CommandsEnabled: drv.Bool(doc, "commandsEnabled", true),
		LocalBind:       strings.TrimSpace(drv.Str(doc, "ipAddressLocalBind", "")),
		Interface:       strings.TrimSpace(drv.Str(doc, "networkInterface", "")),
		BBMD:            strings.TrimSpace(drv.Str(doc, "bbmdAddress", "")),
		BBMDTTL:         time.Duration(clamp(drv.Num(doc, "bbmdTtl", 60), 10, 65535)) * time.Second,
		Timeout:         msDur(clamp(drv.Num(doc, "timeoutMs", 3000), 100, 60000)),
		MaxRetries:      int(clamp(drv.Num(doc, "maxRetries", 2), 0, 10)),
		PollingInterval: msDur(clamp(drv.Num(doc, "pollingInterval", 5000), 100, 86400000)),
		GiInterval:      time.Duration(clamp(drv.Num(doc, "giInterval", 300), 5, 86400)) * time.Second,
		UseCOV:          drv.Bool(doc, "useCov", true),
		COVLifetime:     uint32(clamp(drv.Num(doc, "covLifetime", 300), 10, 86400)),
		COVConfirmed:    drv.Bool(doc, "covConfirmed", false),
		CommandPriority: int(clamp(drv.Num(doc, "commandPriority", 8), 0, 16)),

		AutoCreateTags:        drv.Bool(doc, "autoCreateTags", false),
		AutoCreateCommandTags: drv.Bool(doc, "autoCreateCommandTags", true),

		KeepProtocolRunningWhileInactive: drv.Bool(doc, "keepProtocolRunningWhileInactive", false),
		PeerIdentification:               drv.Bool(doc, "peerIdentification", true),
	}
	if s := drv.Num(doc, "priorityCheckInterval", 60); s > 0 {
		c.PriorityCheckInterval = time.Duration(clamp(s, 10, 86400)) * time.Second
	}
	c.Name = strings.TrimSpace(drv.Str(doc, "name", ""))
	if c.Name == "" {
		c.Name = App.Name + "-" + drv.JSNumberString(c.ConnNumber)
	}
	c.Files = jsfiles.ParseSettings(doc)
	c.StoredIdentity = jsmongo.GetDoc(jsmongo.GetDoc(doc, "stats"), "peerIdentity")
	for _, s := range drv.StrArr(doc, "ipAddresses") {
		if strings.TrimSpace(s) == "" {
			continue
		}
		a, err := ParseStaticAddress(s)
		if err != nil {
			jslog.Log(jslog.LevelNoLog, "%s: ipAddresses entry ignored: %v", c.Name, err)
			continue
		}
		c.Static = append(c.Static, a)
	}
	for _, s := range drv.StrArr(doc, "deviceInstances") {
		f := drv.JSNumberFromString(s)
		if strings.TrimSpace(s) == "" || f != math.Trunc(f) || f < 0 || f >= bacnet.MaxObjectInstance {
			jslog.Log(jslog.LevelNoLog, "%s: deviceInstances entry %q ignored", c.Name, s)
			continue
		}
		c.DeviceInstances = append(c.DeviceInstances, uint32(f))
	}
	for _, s := range drv.StrArr(doc, "objectTypes") {
		if strings.TrimSpace(s) == "" {
			continue
		}
		t, err := parseObjectType(s)
		if err != nil {
			jslog.Log(jslog.LevelNoLog, "%s: objectTypes entry ignored: %v", c.Name, err)
			continue
		}
		if c.ObjectTypes == nil {
			c.ObjectTypes = map[bacnet.ObjectType]bool{}
		}
		c.ObjectTypes[t] = true
	}
	return c
}

// wantsDevice reports whether a device instance is served.
func (c Config) wantsDevice(inst uint32) bool {
	if len(c.DeviceInstances) == 0 {
		return true
	}
	for _, d := range c.DeviceInstances {
		if d == inst {
			return true
		}
	}
	return false
}

// wantsType reports whether auto creation covers an object type.
func (c Config) wantsType(t bacnet.ObjectType) bool {
	if len(c.ObjectTypes) == 0 {
		return typeInfos[t].auto
	}
	return c.ObjectTypes[t]
}

// Validate reports a configuration the driver cannot run with as written.
func (c Config) Validate(doc bson.M) error {
	if len(c.Static) == 0 && len(nonEmpty(drv.StrArr(doc, "ipAddresses"))) > 0 {
		return fmt.Errorf("no valid address in ipAddresses")
	}
	if len(c.DeviceInstances) == 0 && len(nonEmpty(drv.StrArr(doc, "deviceInstances"))) > 0 {
		return fmt.Errorf("no valid number in deviceInstances")
	}
	return nil
}

func nonEmpty(a []string) (out []string) {
	for _, s := range a {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

// clientOptions are the go-bacnet options of the connection's socket.
func (c Config) clientOptions() ([]client.Option, error) {
	opts := []client.Option{client.WithTransactionOptions(c.Timeout, c.MaxRetries, c.Timeout)}
	bind := c.LocalBind
	if bind == "" {
		// Broadcast answers go to the BACnet port, so discovery needs it;
		// unicast and foreign-device traffic work from any port.
		bind = ":0"
		if len(c.Static) == 0 && c.BBMD == "" {
			bind = fmt.Sprintf(":%d", DefaultPort)
		}
	}
	host, port, err := splitHostPort(bind, DefaultPort)
	if err != nil {
		return nil, fmt.Errorf("ipAddressLocalBind: %w", err)
	}
	if host == "" {
		host = "0.0.0.0"
	}
	if port != 0 {
		opts = append(opts, client.WithPort(int(port)))
	}
	opts = append(opts, client.WithLocalAddr(net.JoinHostPort(host, strconv.Itoa(int(port)))))
	if c.Interface != "" {
		opts = append(opts, client.WithInterface(c.Interface))
	}
	if c.BBMD != "" {
		host, port, err := splitHostPort(c.BBMD, DefaultPort)
		if err != nil {
			return nil, fmt.Errorf("bbmdAddress: %w", err)
		}
		ep, err := resolve(host, port)
		if err != nil {
			return nil, fmt.Errorf("bbmdAddress: %w", err)
		}
		opts = append(opts, client.WithForeignDevice(client.ForeignDeviceConfig{BBMD: ep, TTL: c.BBMDTTL}))
	}
	return opts, nil
}

// ParseStaticAddress reads "ip[:port]" or "network:mac@ip[:port]" (the MAC in
// hexadecimal, the address being the router's).
func ParseStaticAddress(s string) (StaticAddress, error) {
	s = strings.TrimSpace(s)
	a := StaticAddress{Text: s}
	rest := s
	if station, router, ok := strings.Cut(s, "@"); ok {
		rest = router
		netw, mac, ok := strings.Cut(station, ":")
		n, err := strconv.ParseUint(strings.TrimSpace(netw), 10, 16)
		if !ok || err != nil || n == 0 || n == 0xFFFF {
			return a, fmt.Errorf("%q: want network:mac@router, network 1 to 65534", s)
		}
		mac = strings.NewReplacer(":", "", "-", "", " ", "").Replace(mac)
		b, err := hex.DecodeString(mac)
		if err != nil || len(b) == 0 || len(b) > bacnet.MaxMACLength {
			return a, fmt.Errorf("%q: the MAC must be 1 to %d octets in hexadecimal", s, bacnet.MaxMACLength)
		}
		a.Routed, a.Network, a.MAC = true, uint16(n), b
	}
	host, port, err := splitHostPort(rest, DefaultPort)
	if err != nil {
		return a, err
	}
	if host == "" || port == 0 {
		return a, fmt.Errorf("%q: no address", s)
	}
	a.Host, a.Port = host, port
	return a, nil
}

// Target resolves the address to a request target.
func (a StaticAddress) Target() (client.Target, error) {
	ep, err := resolve(a.Host, a.Port)
	if err != nil {
		return client.Target{}, err
	}
	t := client.Target{Endpoint: ep}
	if a.Routed {
		mac, err := bacnet.NewMAC(a.MAC)
		if err != nil {
			return t, err
		}
		t.Address = bacnet.RemoteStation(a.Network, mac)
	}
	return t, nil
}

// splitHostPort splits "host[:port]" (or ":port").
func splitHostPort(s string, def uint16) (string, uint16, error) {
	s = strings.TrimSpace(s)
	host, p, ok := strings.Cut(s, ":")
	if !ok || p == "" {
		return host, def, nil
	}
	n, err := strconv.ParseUint(p, 10, 16)
	if err != nil {
		return "", 0, fmt.Errorf("%q: invalid address (IPv4 or name, with an optional port)", s)
	}
	return host, uint16(n), nil
}

// resolve finds the IPv4 endpoint of a host.
func resolve(host string, port uint16) (bip.Endpoint, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		if !ip.Unmap().Is4() {
			return bip.Endpoint{}, fmt.Errorf("%s: BACnet/IP needs an IPv4 address", host)
		}
		return bip.NewEndpoint(netip.AddrPortFrom(ip.Unmap(), port)), nil
	}
	ua, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(host, strconv.Itoa(int(port))))
	if err != nil {
		return bip.Endpoint{}, err
	}
	ap := ua.AddrPort()
	return bip.NewEndpoint(netip.AddrPortFrom(ap.Addr().Unmap(), port)), nil
}

func clamp(f, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, f)) }

func msDur(ms float64) time.Duration { return time.Duration(ms * float64(time.Millisecond)) }
