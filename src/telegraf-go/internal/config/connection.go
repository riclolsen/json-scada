/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package config

import (
	"errors"
	"fmt"
	"math"
	"net"
	"strconv"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Connection is one validated protocolConnections document.
type Connection struct {
	Number         int
	Name           string
	Enabled        bool
	AutoCreateTags bool
	Options        Options

	// External listener, as in the n8n driver. Unused by managed connections.
	Bind        string
	AllowedIPs  []net.IP
	Username    string
	Password    string
	CertFile    string
	KeyFile     string
	AllowTLSv12 bool
	AllowTLSv13 bool
}

// AllowPlainHTTP lets an external listener that is not on loopback serve
// without a certificate. It is a setting of the host, set once at startup.
var AllowPlainHTTP bool

// Open reports whether an external route may accept data: it stays closed
// while the user name or the password is empty.
func (c Connection) Open() bool { return c.Username != "" && c.Password != "" }

// Number is a connection number as any BSON numeric type: a whole number
// above zero.
func Number(v any) (int, bool) {
	var f float64
	switch x := v.(type) {
	case float64:
		f = x
	case int32:
		f = float64(x)
	case int64:
		f = float64(x)
	case int:
		f = float64(x)
	default:
		return 0, false
	}
	if f < 1 || f > math.MaxInt32 || f != math.Trunc(f) {
		return 0, false
	}
	return int(f), true
}

// ParseConnection validates a connection document.
func ParseConnection(doc bson.M) (Connection, error) {
	var c Connection
	n, ok := Number(doc["protocolConnectionNumber"])
	if !ok {
		return c, errors.New("protocolConnectionNumber must be a whole number above zero")
	}
	c.Number = n
	str := func(k string) string { s, _ := doc[k].(string); return s }
	flag := func(k string, def bool) bool {
		if b, ok := doc[k].(bool); ok {
			return b
		}
		return def
	}
	c.Name = str("name")
	c.Enabled = flag("enabled", false)
	c.AutoCreateTags = flag("autoCreateTags", false)
	if flag("commandsEnabled", false) {
		return c, errors.New("commandsEnabled must be false: this driver has no commands")
	}
	opts, err := ParseOptions(str("options"))
	if err != nil {
		return c, err
	}
	c.Options = opts
	if opts.Mode != External {
		return c, nil
	}

	c.Bind = str("ipAddressLocalBind")
	c.Username, c.Password = str("username"), str("password")
	c.CertFile, c.KeyFile = str("localCertFilePath"), str("privateKeyFilePath")
	c.AllowTLSv12, c.AllowTLSv13 = flag("allowTLSv12", true), flag("allowTLSv13", true)

	host, port, err := net.SplitHostPort(c.Bind)
	ip := net.ParseIP(host)
	if p, perr := strconv.Atoi(port); err != nil || ip == nil || perr != nil || p < 1 || p > 65535 {
		return c, fmt.Errorf("ipAddressLocalBind must be an IP address and port, not %q", c.Bind)
	}
	if (c.CertFile == "") != (c.KeyFile == "") {
		return c, errors.New("localCertFilePath and privateKeyFilePath go together")
	}
	if c.CertFile == "" && !ip.IsLoopback() && !AllowPlainHTTP {
		return c, errors.New("a listener that is not on loopback needs a certificate and key")
	}
	if c.CertFile != "" && !c.AllowTLSv12 && !c.AllowTLSv13 {
		return c, errors.New("TLS 1.2 or 1.3 must be allowed")
	}
	list, _ := doc["ipAddresses"].(bson.A)
	for _, v := range list {
		s, _ := v.(string)
		a := net.ParseIP(s)
		if a == nil {
			return c, fmt.Errorf("ipAddresses: %q is not an IP address", s)
		}
		c.AllowedIPs = append(c.AllowedIPs, a)
	}
	return c, nil
}

// Listener is what all the external connections of an instance must share.
type Listener struct {
	Bind, CertFile, KeyFile  string
	AllowTLSv12, AllowTLSv13 bool
}

// ParseInstance validates the connections of an instance. A connection with
// an error is left out and the others are used. Disabled connections are
// skipped. External connections that disagree on the listener are all errors.
func ParseInstance(docs []bson.M) (conns []Connection, listener *Listener, errs []error) {
	numbers := map[int]int{}
	for _, d := range docs {
		if n, ok := Number(d["protocolConnectionNumber"]); ok {
			numbers[n]++
		}
	}
	listeners := map[Listener]bool{}
	for _, d := range docs {
		if b, _ := d["enabled"].(bool); !b {
			continue
		}
		c, err := ParseConnection(d)
		if err == nil && numbers[c.Number] > 1 {
			err = errors.New("the connection number is used twice")
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("connection %v %q: %w", d["protocolConnectionNumber"], d["name"], err))
			continue
		}
		if c.Options.Mode == External {
			listeners[Listener{c.Bind, c.CertFile, c.KeyFile, c.AllowTLSv12, c.AllowTLSv13}] = true
		}
		conns = append(conns, c)
	}
	switch {
	case len(listeners) == 1:
		for l := range listeners {
			listener = &l
		}
	case len(listeners) > 1:
		errs = append(errs, errors.New("external connections disagree on the bind address or TLS settings: none of them is used"))
		kept := conns[:0]
		for _, c := range conns {
			if c.Options.Mode != External {
				kept = append(kept, c)
			}
		}
		conns = kept
	}
	return conns, listener, errs
}
