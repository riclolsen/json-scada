/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package clientapp is the Sparkplug B driver: a primary host application, an
// application or an edge node, one role for each connection. The first two
// write what the edge nodes publish into realtimeData and send commandsQueue
// inserts as NCMD and DCMD; the edge node publishes realtimeData and queues
// the commands it receives.
package clientapp

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"sparkplugb-go/internal/drv"

	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Role is what a connection is in Sparkplug.
type Role string

// The roles, as in sparkplugRole.
const (
	RoleEdgeNode    Role = "EDGE_NODE"
	RolePrimaryHost Role = "PRIMARY_HOST"
	RoleApplication Role = "APPLICATION"
)

// Config is one normalized SPARKPLUG-B protocolConnections document.
type Config struct {
	Name       string
	ConnNumber float64

	Role            Role
	CommandsEnabled bool
	AutoCreateTags  bool

	// Endpoints are the brokers, tried in turn.
	Endpoints []Endpoint
	ClientID  string
	Username  string
	Password  string

	// Topics are what a host or an application receives, all when empty.
	Topics []Filter

	GroupID, EdgeNodeID, DeviceID string
	// ScadaHostID is the Host ID of a primary host.
	ScadaHostID string
	// PrimaryHostID is the host an edge node waits for, none when empty.
	PrimaryHostID string
	// PublishGroup1 are the group1 an edge node publishes, all when empty.
	PublishGroup1 []string

	TLS TLSSettings

	errs []error
}

// TLSSettings are the TLS keys of the connection.
type TLSSettings struct {
	UseSecurity                          bool
	ChainValidation                      bool
	RootCertFile, LocalCertFile, KeyFile string
	PfxFile, Passphrase, CipherList      string
	Allow10, Allow11, Allow12, Allow13   bool
}

// Endpoint is one entry of endpointURLs.
type Endpoint struct {
	URL  string // as the MQTT client takes it, without credentials
	Host string
	Port string
	TLS  bool
}

func (e Endpoint) String() string { return e.URL }

// Address is host:port.
func (e Endpoint) Address() string { return net.JoinHostPort(e.Host, e.Port) }

// ignoredKeys are the keys of MQTT-SPARKPLUG-B this driver has no use for.
var ignoredKeys = []string{"topicsAsFiles", "topicsScripted", "publishTopicRoot"}

// Normalize reads a protocolConnections document permissively.
func Normalize(doc bson.M) Config {
	str := func(key string) string { return strings.TrimSpace(drv.Str(doc, key, "")) }
	c := Config{
		ConnNumber:      drv.Num(doc, "protocolConnectionNumber", 0),
		CommandsEnabled: drv.Bool(doc, "commandsEnabled", false),
		AutoCreateTags:  drv.Bool(doc, "autoCreateTags", false),
		ClientID:        str("clientId"),
		Username:        drv.Str(doc, "username", ""),
		Password:        drv.Str(doc, "password", ""),
		GroupID:         str("groupId"),
		EdgeNodeID:      str("edgeNodeId"),
		DeviceID:        str("deviceId"),
		ScadaHostID:     str("scadaHostId"),
		PrimaryHostID:   str("primaryHostId"),
		TLS: TLSSettings{
			UseSecurity:     drv.Bool(doc, "useSecurity", false),
			ChainValidation: drv.Bool(doc, "chainValidation", true),
			RootCertFile:    str("rootCertFilePath"),
			LocalCertFile:   str("localCertFilePath"),
			KeyFile:         str("privateKeyFilePath"),
			PfxFile:         str("pfxFilePath"),
			Passphrase:      drv.Str(doc, "passphrase", ""),
			CipherList:      str("cipherList"),
			Allow10:         drv.Bool(doc, "allowTLSv10", false),
			Allow11:         drv.Bool(doc, "allowTLSv11", false),
			Allow12:         drv.Bool(doc, "allowTLSv12", true),
			Allow13:         drv.Bool(doc, "allowTLSv13", true),
		},
	}
	c.Name = str("name")
	if c.Name == "" {
		c.Name = App.Name + "-" + drv.JSNumberString(c.ConnNumber)
	}
	c.setRole(str("sparkplugRole"))
	for _, s := range drv.StrArr(doc, "publishGroup1") {
		if s = strings.TrimSpace(s); s != "" {
			c.PublishGroup1 = append(c.PublishGroup1, s)
		}
	}
	for _, s := range drv.StrArr(doc, "endpointURLs") {
		if strings.TrimSpace(s) == "" {
			continue
		}
		e, user, err := ParseEndpoint(s, c.TLS.UseSecurity)
		if err != nil {
			jslog.Log(jslog.LevelNoLog, "%s: endpointURLs entry ignored: %v", c.Name, err)
			continue
		}
		if c.Username == "" && user != nil {
			c.Username = user.Username()
			c.Password, _ = user.Password()
		}
		c.Endpoints = append(c.Endpoints, e)
	}
	c.setTopics(drv.StrArr(doc, "topics"))
	for _, k := range ignoredKeys {
		if s, isStr := doc[k].(string); isStr && s != "" || len(drv.StrArr(doc, k)) > 0 {
			jslog.Log(jslog.LevelBasic, "%s: %s is ignored, this driver has no plain MQTT", c.Name, k)
		}
	}
	return c
}

// setRole takes the role from sparkplugRole or, without it, from the keys that
// gave MQTT-SPARKPLUG-B its roles.
func (c *Config) setRole(s string) {
	edge := c.GroupID != "" && c.EdgeNodeID != ""
	switch Role(strings.ToUpper(s)) {
	case RoleEdgeNode:
		c.Role = RoleEdgeNode
	case RolePrimaryHost:
		c.Role = RolePrimaryHost
	case RoleApplication:
		c.Role = RoleApplication
	case "":
		switch {
		case edge && c.ScadaHostID != "":
			c.errs = append(c.errs, errors.New("scadaHostId and groupId/edgeNodeId ask for two roles: "+
				"set sparkplugRole, and use one connection for each role"))
		case edge:
			c.Role = RoleEdgeNode
		case c.ScadaHostID != "":
			c.Role = RolePrimaryHost
		default:
			c.Role = RoleApplication
		}
	default:
		c.errs = append(c.errs, fmt.Errorf("sparkplugRole %q is not EDGE_NODE, PRIMARY_HOST or APPLICATION", s))
	}
}

// setTopics reads the topic filters. One that is not Sparkplug is left out; if
// none is left the connection must not fall back to receiving everything.
func (c *Config) setTopics(list []string) {
	asked := false
	for _, s := range list {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		asked = true
		f, err := ParseFilter(s)
		if err != nil {
			jslog.Log(jslog.LevelNoLog, "%s: topics entry ignored: %v", c.Name, err)
			continue
		}
		c.Topics = append(c.Topics, f)
	}
	if asked && len(c.Topics) == 0 && c.Role != RoleEdgeNode {
		c.errs = append(c.errs, errors.New("topics has no Sparkplug B filter (spBv1.0/...)"))
	}
}

// Validate reports a configuration the driver cannot run with.
func (c Config) Validate() error {
	errs := append([]error{}, c.errs...)
	if len(c.Endpoints) == 0 {
		errs = append(errs, errors.New("no valid broker in endpointURLs"))
	}
	if c.Password != "" && c.Username == "" {
		errs = append(errs, errors.New("password needs a username"))
	}
	id := func(key, v string, required bool) {
		switch {
		case v == "" && required:
			errs = append(errs, fmt.Errorf("%s is required for the role %s", key, c.Role))
		case strings.ContainsAny(v, "/+#"):
			errs = append(errs, fmt.Errorf("%s %q must not contain /, + or #", key, v))
		}
	}
	switch c.Role {
	case RoleEdgeNode:
		id("groupId", c.GroupID, true)
		id("edgeNodeId", c.EdgeNodeID, true)
		id("deviceId", c.DeviceID, false)
		if c.DeviceID == nodeControl {
			errs = append(errs, fmt.Errorf("deviceId must not be %q, which starts the node control metrics", nodeControl))
		}
		id("primaryHostId", c.PrimaryHostID, false)
	case RolePrimaryHost:
		id("scadaHostId", c.ScadaHostID, true)
	}
	return errors.Join(errs...)
}

// ParseEndpoint reads a broker URL: mqtt, tcp, mqtts, ssl, tls, ws or wss, or a
// bare host[:port]. With secure, a plain scheme becomes its TLS one.
func ParseEndpoint(s string, secure bool) (Endpoint, *url.Userinfo, error) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "://") {
		s = "mqtt://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		// the error of net/url repeats the URL, which may carry a password
		return Endpoint{}, nil, errors.New("not a valid URL")
	}
	var scheme, port string
	e := Endpoint{Host: u.Hostname()}
	switch strings.ToLower(u.Scheme) {
	case "mqtt", "tcp":
		scheme, port = "tcp", "1883"
		if secure {
			scheme = "ssl"
		}
	case "mqtts", "ssl", "tls":
		scheme, port = "ssl", "8883"
	case "ws":
		scheme, port = "ws", "80"
		if secure {
			scheme, port = "wss", "443"
		}
	case "wss":
		scheme, port = "wss", "443"
	default:
		return Endpoint{}, nil, fmt.Errorf("scheme %q is not mqtt, mqtts, tcp, ssl, tls, ws or wss", u.Scheme)
	}
	if e.Host == "" {
		return Endpoint{}, nil, errors.New("no host in the URL")
	}
	e.TLS = scheme == "ssl" || scheme == "wss"
	if e.TLS && port == "1883" {
		port = "8883"
	}
	if p := u.Port(); p != "" {
		port = p
	}
	e.Port = port
	e.URL = scheme + "://" + net.JoinHostPort(e.Host, port)
	if strings.HasPrefix(scheme, "ws") {
		e.URL += u.EscapedPath()
	}
	return e, u.User, nil
}
