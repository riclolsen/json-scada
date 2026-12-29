/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package clientapp is the MQTT driver. It writes what it receives in the
// configured topics into realtimeData or GridFS, sends commandsQueue inserts as
// messages and publishes realtimeData below a topic root.
package clientapp

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"

	"mqtt-go/internal/drv"

	"github.com/dop251/goja"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
	"github.com/riclolsen/json-scada/src/go-common/jsmongo"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// sparkplugNamespace starts the topics of Sparkplug B, which this driver leaves
// to the driver SPARKPLUG-B.
const sparkplugNamespace = "spBv1.0/"

// Config is one normalized MQTT protocolConnections document.
type Config struct {
	Name       string
	ConnNumber float64

	CommandsEnabled bool
	AutoCreateTags  bool

	// Endpoints are the brokers, tried in turn.
	Endpoints []Endpoint
	ClientID  string
	Username  string
	Password  string

	Topics   []TopicFilter
	Files    []string // topic filters of topicsAsFiles
	Scripted []ScriptedTopic
	// PublishRoot is where the tags are published, nowhere when empty.
	PublishRoot string

	// PubSubTopics are the topic filters of topicsPubSub.
	PubSubTopics []string
	// FieldPositions gives the fields of UADP messages their position as name.
	FieldPositions bool
	PubSub         PubSubConfig

	TLS TLSSettings

	// Problems are the entries left out, which do not stop the connection.
	Problems []string
}

// ScriptedTopic is one entry of topicsScripted.
type ScriptedTopic struct {
	Topic  string
	script *goja.Program // nil: nothing to run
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
var ignoredKeys = []string{"groupId", "edgeNodeId", "deviceId", "scadaHostId"}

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
		PublishRoot:     strings.TrimRight(str("publishTopicRoot"), "/"),
		FieldPositions:  drv.Bool(doc, "pubSubFieldPositions", false),
		PubSub: PubSubConfig{
			Prefix:    strings.Trim(str("pubSubTopicPrefix"), "/"),
			Publisher: str("pubSubPublisherId"),
			Interval:  seconds(drv.Num(doc, "pubSubPublishingInterval", 0), 1, 0.1, 3600),
			KeyFrame:  seconds(drv.Num(doc, "pubSubKeyFrameInterval", 0), 60, 1, 86400),
		},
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
	for _, s := range drv.StrArr(doc, "endpointURLs") {
		if strings.TrimSpace(s) == "" {
			continue
		}
		e, user, err := ParseEndpoint(s, c.TLS.UseSecurity)
		if err != nil {
			c.problem("endpointURLs entry ignored: %v", err)
			continue
		}
		if c.Username == "" && user != nil {
			c.Username = user.Username()
			c.Password, _ = user.Password()
		}
		c.Endpoints = append(c.Endpoints, e)
	}
	c.setTopics(doc)
	switch e := strings.ToLower(str("pubSubEncoding")); e {
	case "", "json":
	case "uadp":
		c.PubSub.UADP = true
	default:
		c.problem("pubSubEncoding %q is not json or uadp: json is used", e)
	}
	for _, g := range drv.StrArr(doc, "pubSubGroup1") {
		if g = strings.TrimSpace(g); g != "" {
			c.PubSub.Group1 = append(c.PubSub.Group1, g)
		}
	}
	for _, k := range ignoredKeys {
		if str(k) != "" {
			jslog.Log(jslog.LevelBasic, "%s: %s is ignored, this driver has no Sparkplug B: use the driver SPARKPLUG-B", c.Name, k)
		}
	}
	return c
}

// seconds is a number of seconds within limits, or the default when it is not
// positive.
func seconds(n, def, low, high float64) time.Duration {
	if !(n > 0) {
		n = def
	}
	return time.Duration(min(max(n, low), high) * float64(time.Second))
}

func (c *Config) problem(format string, a ...any) {
	c.Problems = append(c.Problems, fmt.Sprintf(format, a...))
	jslog.Log(jslog.LevelNoLog, "%s: %s", c.Name, c.Problems[len(c.Problems)-1])
}

// setTopics reads topics, topicsAsFiles, topicsPubSub and topicsScripted. An entry with an
// error is left out.
func (c *Config) setTopics(doc bson.M) {
	sparkplug := func(key, topic string) bool {
		if !strings.HasPrefix(topic+"/", sparkplugNamespace) {
			return false
		}
		c.problem("%s entry %q ignored: for Sparkplug B use the driver SPARKPLUG-B", key, topic)
		return true
	}
	for _, s := range drv.StrArr(doc, "topics") {
		if s = strings.TrimSpace(s); s == "" || sparkplug("topics", s) {
			continue
		}
		f, err := ParseTopicFilter(s)
		if err != nil {
			c.problem("topics entry ignored: %v", err)
			continue
		}
		c.Topics = append(c.Topics, f)
	}
	filters := func(key string, list []string) (out []string) {
		for _, s := range list {
			if s = strings.TrimSpace(s); s == "" || sparkplug(key, s) {
				continue
			}
			if err := checkFilter(s); err != nil {
				c.problem("%s entry ignored: %v", key, err)
				continue
			}
			out = append(out, s)
		}
		return out
	}
	c.Files = filters("topicsAsFiles", drv.StrArr(doc, "topicsAsFiles"))
	c.PubSubTopics = filters("topicsPubSub", drv.StrArr(doc, "topicsPubSub"))
	for _, e := range jsmongo.GetDocArray(doc, "topicsScripted") {
		topic, script := strings.TrimSpace(drv.Str(e, "topic", "")), drv.Str(e, "script", "")
		if topic == "" || sparkplug("topicsScripted", topic) {
			continue
		}
		if err := checkFilter(topic); err != nil {
			c.problem("topicsScripted entry ignored: %v", err)
			continue
		}
		t := ScriptedTopic{Topic: topic}
		if strings.TrimSpace(script) != "" {
			var err error
			if t.script, err = compileScript(topic, script); err != nil {
				c.problem("the script of %q is not run: %v", topic, err)
			}
		}
		c.Scripted = append(c.Scripted, t)
	}
}

// subscriptions are the topic filters to subscribe, each one once.
func (c Config) subscriptions() []string {
	var out []string
	add := func(s string) {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	for _, f := range c.Topics {
		add(f.Topic)
	}
	for _, f := range c.Files {
		add(f)
	}
	for _, f := range c.Scripted {
		add(f.Topic)
	}
	for _, f := range c.PubSubTopics {
		add(f)
	}
	if c.PubSub.Prefix != "" {
		add(c.PubSub.topic("metadata", "#")) // to clear the old ones
	}
	return out
}

// Validate reports a configuration the driver cannot run with.
func (c Config) Validate() error {
	var errs []error
	if len(c.Endpoints) == 0 {
		errs = append(errs, errors.New("no valid broker in endpointURLs"))
	}
	if c.Password != "" && c.Username == "" {
		errs = append(errs, errors.New("password needs a username"))
	}
	if strings.ContainsAny(c.PublishRoot, "+#") {
		errs = append(errs, fmt.Errorf("publishTopicRoot %q must not contain + or #", c.PublishRoot))
	}
	if err := c.PubSub.validate(); err != nil {
		errs = append(errs, err)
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
