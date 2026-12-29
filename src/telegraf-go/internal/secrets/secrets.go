/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package secrets reads the values the host administrator keeps outside the
// database. A connection only names a secret, so whoever edits the database
// can neither read a value nor send it somewhere else.
package secrets

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"unicode"
)

const maxFile = 1 << 20

// File is the content of the secrets file: a JSON object of names and texts,
// or objects for secrets with several parts.
type File struct {
	values map[string]json.RawMessage
	// Sum changes when the file does.
	Sum [sha256.Size]byte
}

// Load reads the file of an absolute path. On Unix it must not be accessible
// to the group or to others.
func Load(path string) (File, error) {
	var f File
	if path == "" {
		return f, errors.New("this host has no secrets file")
	}
	if !filepath.IsAbs(path) {
		return f, fmt.Errorf("the path of the secrets file must be absolute: %q", path)
	}
	r, err := os.Open(path)
	if err != nil {
		return f, fmt.Errorf("secrets file: %w", err)
	}
	defer func() { _ = r.Close() }()
	st, err := r.Stat()
	if err != nil {
		return f, fmt.Errorf("secrets file: %w", err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 {
		return f, fmt.Errorf("secrets file %s must be accessible to its owner only (chmod 600)", path)
	}
	text, err := io.ReadAll(io.LimitReader(r, maxFile+1))
	if err != nil {
		return f, fmt.Errorf("secrets file: %w", err)
	}
	if len(text) > maxFile {
		return f, errors.New("secrets file is too large")
	}
	// a decoding error could quote the content
	bad := errors.New("secrets file is not a JSON object of texts and objects")
	if json.Unmarshal(text, &f.values) != nil {
		return f, bad
	}
	for _, v := range f.values {
		if len(v) == 0 || (v[0] != '"' && v[0] != '{') {
			f.values = nil
			return f, bad
		}
	}
	f.Sum = sha256.Sum256(text)
	return f, nil
}

// Get gives the text of a name.
func (f File) Get(name string) (string, error) {
	var v string
	if json.Unmarshal(f.values[name], &v) != nil || v == "" {
		return "", fmt.Errorf("this host has no secret %q", name)
	}
	return v, nil
}

// Value gives the text of a secret that the settings of a connection may use:
// {"value": "text"}. A plain text is not given, as a connection could send it
// to an address of its own. manager is the connection string of JSON-SCADA
// itself, whose user is refused. No error quotes the value.
func (f File) Value(name, manager string) (value string, redact []string, err error) {
	raw, ok := f.values[name]
	if !ok {
		return "", nil, fmt.Errorf("this host has no secret %q", name)
	}
	var v struct {
		Value string `json:"value"`
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || v.Value == "" {
		return "", nil, fmt.Errorf("secret %q is not for the settings of a connection: it must be {\"value\": \"text\"}", name)
	}
	if strings.ContainsFunc(v.Value, unicode.IsControl) {
		return "", nil, fmt.Errorf("secret %q has a control character", name)
	}
	redact = []string{v.Value}
	if u, err := url.Parse(v.Value); err == nil && u.User != nil {
		if strings.HasPrefix(u.Scheme, "mongodb") && u.User.Username() != "" && u.User.Username() == user(manager) {
			return "", nil, fmt.Errorf("secret %q has the user of JSON-SCADA: create another user", name)
		}
	}
	// the password alone, as errors may quote an address in another form
	for _, m := range password.FindAllStringSubmatch(v.Value, -1) {
		for _, p := range m[1:] {
			if p != "" {
				redact = append(redact, p)
				if decoded, err := url.PathUnescape(p); err == nil {
					redact = append(redact, decoded)
				}
			}
		}
	}
	return v.Value, redact, nil
}

var password = regexp.MustCompile(`(?i)(?:^|//)[^/\s?#:@]*:([^/\s@]+)@|(?:password|pwd)\s*=\s*([^\s;&]+)`)

// MongoDBURI checks a connection string and returns the texts that must not
// appear in logs. manager is the connection string of JSON-SCADA itself: its
// user is refused, the input needs a monitoring user of its own. No error
// quotes the value.
func MongoDBURI(value, manager string) (redact []string, err error) {
	// telegraf expands the environment inside a text of the configuration
	if strings.ContainsFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune(`"'\$`, r)
	}) {
		return nil, errors.New("the connection string has a space, quote, backslash or $: percent-encode it")
	}
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "mongodb" && u.Scheme != "mongodb+srv") || u.Host == "" {
		return nil, errors.New("not a connection string of one MongoDB server")
	}
	redact = []string{value}
	if u.User == nil {
		return redact, nil
	}
	if name := u.User.Username(); name != "" && name == user(manager) {
		return nil, errors.New("the connection string has the user of JSON-SCADA: create a monitoring user")
	}
	if password, ok := u.User.Password(); ok && password != "" {
		_, encoded, _ := strings.Cut(u.User.String(), ":")
		raw, _, _ := strings.Cut(value[strings.Index(value, "//")+2:], "@")
		_, raw, _ = strings.Cut(raw, ":")
		redact = append(redact, password, encoded, raw)
	}
	return redact, nil
}

// user is the user name of a connection string, which may list several hosts.
func user(uri string) string {
	_, rest, ok := strings.Cut(uri, "://")
	if !ok {
		return ""
	}
	if i := strings.IndexAny(rest, "/?"); i >= 0 {
		rest = rest[:i]
	}
	i := strings.LastIndexByte(rest, '@')
	if i < 0 {
		return ""
	}
	name, _, _ := strings.Cut(rest[:i], ":")
	if decoded, err := url.PathUnescape(name); err == nil {
		return decoded
	}
	return name
}

// SNMPAgent is one SNMP agent and how to authenticate to it. The address is
// part of the secret, so that the database cannot have a community or a
// password sent to another host.
type SNMPAgent struct {
	Agent        string `json:"agent"` // udp://host:port or tcp://host:port
	Version      int    `json:"version"`
	Community    string `json:"community,omitempty"`
	SecName      string `json:"secName,omitempty"`
	AuthProtocol string `json:"authProtocol,omitempty"`
	AuthPassword string `json:"authPassword,omitempty"`
	PrivProtocol string `json:"privProtocol,omitempty"`
	PrivPassword string `json:"privPassword,omitempty"`
}

var (
	authProtocols = []string{"MD5", "SHA", "SHA224", "SHA256", "SHA384", "SHA512"}
	privProtocols = []string{"DES", "AES", "AES192", "AES256", "AES192C", "AES256C"}
)

// Level is the SNMPv3 security level the credentials give.
func (a SNMPAgent) Level() string {
	switch {
	case a.PrivPassword != "":
		return "authPriv"
	case a.AuthPassword != "":
		return "authNoPriv"
	}
	return "noAuthNoPriv"
}

// Redact are the texts that must not appear in logs.
func (a SNMPAgent) Redact() []string {
	return []string{a.Community, a.AuthPassword, a.PrivPassword}
}

// SNMP gives the SNMP agent of a name. No error quotes a value.
func (f File) SNMP(name string) (SNMPAgent, error) {
	var a SNMPAgent
	raw, ok := f.values[name]
	if !ok {
		return a, fmt.Errorf("this host has no secret %q", name)
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&a) != nil {
		return SNMPAgent{}, fmt.Errorf("secret %q is not an SNMP agent object", name)
	}
	if err := a.check(); err != nil {
		return SNMPAgent{}, fmt.Errorf("secret %q: %w", name, err)
	}
	return a, nil
}

func (a SNMPAgent) check() error {
	for _, v := range []string{a.Agent, a.Community, a.SecName, a.AuthPassword, a.PrivPassword} {
		// telegraf expands the environment inside a text of the configuration
		if strings.ContainsFunc(v, func(r rune) bool {
			return unicode.IsControl(r) || strings.ContainsRune(`"'\$`, r)
		}) {
			return errors.New("a value has a quote, backslash, $ or control character")
		}
	}
	u, err := url.Parse(a.Agent)
	if err != nil || (u.Scheme != "udp" && u.Scheme != "tcp") || u.Hostname() == "" || u.Port() == "" || u.Path != "" || u.User != nil {
		return errors.New("agent must be udp://host:port or tcp://host:port")
	}
	switch a.Version {
	case 2:
		if a.Community == "" || a.SecName+a.AuthProtocol+a.AuthPassword+a.PrivProtocol+a.PrivPassword != "" {
			return errors.New("version 2 takes a community and nothing of version 3")
		}
	case 3:
		switch {
		case a.Community != "" || a.SecName == "":
			return errors.New("version 3 takes a secName and no community")
		case (a.AuthProtocol == "") != (a.AuthPassword == ""), (a.PrivProtocol == "") != (a.PrivPassword == ""):
			return errors.New("a protocol and its password go together")
		case a.PrivPassword != "" && a.AuthPassword == "":
			return errors.New("privacy needs authentication")
		case a.AuthProtocol != "" && !slices.Contains(authProtocols, a.AuthProtocol):
			return errors.New("unknown authProtocol")
		case a.PrivProtocol != "" && !slices.Contains(privProtocols, a.PrivProtocol):
			return errors.New("unknown privProtocol")
		}
	default:
		return errors.New("version must be 2 or 3")
	}
	return nil
}
