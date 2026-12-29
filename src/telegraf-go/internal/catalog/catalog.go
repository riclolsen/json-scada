/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package catalog holds the profiles of the managed Telegraf inputs, and the
// field types that connection mappings use. catalog.json is the machine
// readable fixture the administration UI and API are generated from.
package catalog

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Policy says which plugins and settings may be used without a profile. Package
// plugins applies it.
//
//go:embed policy.json
var Policy []byte

//go:embed catalog.json
var raw []byte

// Field types of a mapped field.
const (
	Analog  = "analog"
	Digital = "digital"
	String  = "string"
)

// Field is how one field of a measurement becomes a point.
type Field struct {
	// Type is Analog, Digital or String. Empty takes it from the value.
	Type string `json:"type,omitempty"`
	Unit string `json:"unit,omitempty"`
	// TrueValues makes a digital from a number or a string: listed values
	// give 1, all others 0. Numbers are json.Number.
	TrueValues     []any  `json:"trueValues,omitempty"`
	StateTextTrue  string `json:"stateTextTrue,omitempty"`
	StateTextFalse string `json:"stateTextFalse,omitempty"`
	// AlarmState as in realtimeData: -1 none, 0 false, 1 true, 2 both,
	// 3 off to on.
	AlarmState *int `json:"alarmState,omitempty"`
}

// Check reports the first inconsistency of the field definition.
func (f Field) Check() error {
	switch f.Type {
	case "", Analog, Digital, String:
	default:
		return fmt.Errorf("unknown type %q", f.Type)
	}
	if f.Unit != "" && f.Type != "" && f.Type != Analog {
		return fmt.Errorf("unit is only for %s fields", Analog)
	}
	if f.Type != Digital && (f.TrueValues != nil || f.StateTextTrue != "" || f.StateTextFalse != "" || f.AlarmState != nil) {
		return fmt.Errorf("trueValues, state texts and alarmState need type %q", Digital)
	}
	if f.AlarmState != nil && (*f.AlarmState < -1 || *f.AlarmState > 3) {
		return fmt.Errorf("alarmState must be -1 to 3")
	}
	if f.TrueValues == nil {
		return nil
	}
	if len(f.TrueValues) == 0 {
		return fmt.Errorf("trueValues is empty")
	}
	numbers, texts := 0, 0
	for _, v := range f.TrueValues {
		switch x := v.(type) {
		case json.Number:
			if _, err := x.Float64(); err != nil {
				return fmt.Errorf("trueValues: invalid number %s", x)
			}
			numbers++
		case string:
			texts++
		default:
			return fmt.Errorf("trueValues takes numbers or strings")
		}
	}
	if numbers > 0 && texts > 0 {
		return fmt.Errorf("trueValues mixes numbers and strings")
	}
	return nil
}

// Setting is one typed parameter of a plugin.
type Setting struct {
	// Type is bool, int, string, stringList, oidList or secret. A secret is the name
	// of a value the host administrator keeps outside the database.
	Type     string `json:"type"`
	Required bool   `json:"required,omitempty"`
	Default  any    `json:"default,omitempty"`
	Min      *int64 `json:"min,omitempty"`
	Max      *int64 `json:"max,omitempty"`
	Format   string `json:"format,omitempty"` // hostport; of a secret: mongodbURI, snmpAgent
}

// Profile is one supported managed input.
type Profile struct {
	Plugin               string             `json:"plugin"`
	Measurement          string             `json:"measurement"`
	Platforms            []string           `json:"platforms"`
	RequiredIdentityTags []string           `json:"requiredIdentityTags"`
	VolatileTags         []string           `json:"volatileTags"`
	Settings             map[string]Setting `json:"settings"`
	DefaultFields        []string           `json:"defaultFields"`
	Fields               map[string]Field   `json:"fields"`
	// FieldsSetting names the oidList setting that declares the fields, of a
	// profile whose fields the engineer defines.
	FieldsSetting string `json:"fieldsSetting,omitempty"`
}

type file struct {
	Version  int       `json:"version"`
	Profiles []Profile `json:"profiles"`
}

var profiles = mustLoad()

func mustLoad() map[string]Profile {
	var f file
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	d.UseNumber()
	if err := d.Decode(&f); err != nil {
		panic("catalog.json: " + err.Error())
	}
	m := map[string]Profile{}
	for _, p := range f.Profiles {
		m[p.Plugin] = p
	}
	return m
}

// Lookup returns the profile of a plugin.
func Lookup(plugin string) (Profile, bool) {
	p, ok := profiles[plugin]
	return p, ok
}

// Plugins lists the supported plugins, sorted.
func Plugins() []string {
	var out []string
	for k := range profiles {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Formats of secrets.
const (
	// SecretFormatMongoDB is a connection string of a MongoDB server.
	SecretFormatMongoDB = "mongodbURI"
	// SecretFormatSNMP is the address and credentials of an SNMP agent.
	SecretFormatSNMP = "snmpAgent"
)

// MaxOIDs bounds the fields an oidList declares.
const MaxOIDs = 64

const maxOIDLength = 256

var (
	oidName   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)
	numberOID = regexp.MustCompile(`^\.?[0-2](\.[0-9]+){3,}$`)
)

// OID is one read-only value of an oidList, written "name=1.3.6.1...".
type OID struct{ Name, OID string }

// OIDs parses the entries of an oidList. OIDs are numeric, so that no MIB is
// needed and nothing can be addressed by a text of its own.
func OIDs(entries []string) ([]OID, error) {
	if len(entries) == 0 || len(entries) > MaxOIDs {
		return nil, fmt.Errorf("takes 1 to %d entries", MaxOIDs)
	}
	seen := map[string]bool{}
	var out []OID
	for _, e := range entries {
		name, oid, ok := strings.Cut(e, "=")
		if !ok || !oidName.MatchString(name) || len(oid) > maxOIDLength || !numberOID.MatchString(oid) {
			return nil, fmt.Errorf("entry %q is not name=numeric.oid", e)
		}
		if seen[name] {
			return nil, fmt.Errorf("name %q is used twice", name)
		}
		seen[name] = true
		out = append(out, OID{name, "." + strings.TrimPrefix(oid, ".")})
	}
	return out, nil
}

var secretName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// Secret gives the setting that names a secret, if the profile has one. A
// profile has at most one.
func (p Profile) Secret() (setting string, s Setting, ok bool) {
	for name, s := range p.Settings {
		if s.Type == "secret" {
			return name, s, true
		}
	}
	return "", Setting{}, false
}

// CheckSettings validates the plugin parameters of a connection and returns
// them with the defaults filled in. Unknown parameters are rejected.
func (p Profile) CheckSettings(settings map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for name := range settings {
		if _, ok := p.Settings[name]; !ok {
			return nil, fmt.Errorf("unsupported setting %q of input %s", name, p.Plugin)
		}
	}
	for name, s := range p.Settings {
		v, ok := settings[name]
		if !ok {
			if s.Required {
				return nil, fmt.Errorf("input %s needs setting %q", p.Plugin, name)
			}
			v = s.Default
		}
		c, err := s.check(v)
		if err != nil {
			return nil, fmt.Errorf("setting %q: %w", name, err)
		}
		// telegraf replaces $NAME anywhere in its file
		if strings.Contains(fmt.Sprint(c), "$") {
			return nil, fmt.Errorf("setting %q: must not contain $", name)
		}
		out[name] = c
	}
	return out, nil
}

func (s Setting) check(v any) (any, error) {
	switch s.Type {
	case "bool":
		if b, ok := v.(bool); ok {
			return b, nil
		}
	case "int":
		if n, ok := v.(json.Number); ok {
			i, err := strconv.ParseInt(n.String(), 10, 64)
			if err != nil {
				return nil, fmt.Errorf("must be an integer")
			}
			lo, hi := int64(math.MinInt64), int64(math.MaxInt64)
			if s.Min != nil {
				lo = *s.Min
			}
			if s.Max != nil {
				hi = *s.Max
			}
			if i < lo || i > hi {
				return nil, fmt.Errorf("must be from %d to %d", lo, hi)
			}
			return i, nil
		}
	case "string":
		if t, ok := v.(string); ok && t != "" {
			if s.Format == "hostport" {
				host, port, err := net.SplitHostPort(t)
				n, perr := strconv.Atoi(port)
				if err != nil || host == "" || perr != nil || n < 1 || n > 65535 {
					return nil, fmt.Errorf("must be host:port")
				}
			}
			return t, nil
		}
	case "secret":
		if t, ok := v.(string); ok && secretName.MatchString(t) {
			return t, nil
		}
		return nil, fmt.Errorf("must be the name of a secret of the host")
	case "oidList":
		if a, ok := v.([]any); ok {
			var out []string
			for _, x := range a {
				t, ok := x.(string)
				if !ok {
					return nil, fmt.Errorf("must be a list of strings")
				}
				out = append(out, t)
			}
			if _, err := OIDs(out); err != nil {
				return nil, err
			}
			return out, nil
		}
	case "stringList":
		if a, ok := v.([]any); ok {
			out := []string{}
			for _, x := range a {
				t, ok := x.(string)
				if !ok || t == "" {
					return nil, fmt.Errorf("must be a list of strings")
				}
				out = append(out, t)
			}
			return out, nil
		}
	}
	return nil, fmt.Errorf("must be of type %s", s.Type)
}
