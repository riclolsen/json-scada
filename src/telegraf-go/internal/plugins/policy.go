/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package plugins is what the driver knows of the input and output plugins of
// telegraf in general: which ones may be used and with which settings
// (policy.json of the catalog, which the server reads too), and the settings a plugin has, as
// the installed telegraf describes them.
package plugins

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"telegraf-go/internal/catalog"
)

// Kinds of plugins.
const (
	Inputs  = "inputs"
	Outputs = "outputs"
)

// SecretKey marks a value that is an entry of the secrets file of the host:
// {"@secret": "name"}.
const SecretKey = "@secret"

const (
	maxDepth = 8
	maxKey   = 128
)

// ValueRule limits the texts of a setting. Patterns are for the text in lower
// case.
type ValueRule struct {
	Pattern string `json:"pattern"`
	// Default is written when the setting is missing.
	Default string `json:"default,omitempty"`
	re      *regexp.Regexp
}

var policy struct {
	Version        int                             `json:"version"`
	Denied         map[string]map[string]string    `json:"denied"`
	OwnedSettings  []string                        `json:"ownedSettings"`
	DeniedSettings []string                        `json:"deniedSettings"`
	SecretSettings string                          `json:"secretSettings"`
	SecretTexts    []string                        `json:"secretTexts"`
	Values         map[string]map[string]ValueRule `json:"values"`
}

var (
	owned, denied  = map[string]bool{}, map[string]bool{}
	secretSettings *regexp.Regexp
	secretTexts    []*regexp.Regexp
)

func init() {
	d := json.NewDecoder(bytes.NewReader(catalog.Policy))
	d.DisallowUnknownFields()
	if err := d.Decode(&policy); err != nil {
		panic("policy.json: " + err.Error())
	}
	for _, s := range policy.OwnedSettings {
		owned[normal(s)] = true
	}
	for _, s := range policy.DeniedSettings {
		denied[normal(s)] = true
	}
	secretSettings = regexp.MustCompile(policy.SecretSettings)
	for _, s := range policy.SecretTexts {
		secretTexts = append(secretTexts, regexp.MustCompile(s))
	}
	for plugin, rules := range policy.Values {
		byName := map[string]ValueRule{}
		for name, r := range rules {
			r.re = regexp.MustCompile(r.Pattern)
			byName[name] = r
		}
		policy.Values[plugin] = byName
	}
}

var separators = strings.NewReplacer("_", "", "-", "", " ", "", ".", "")

// normal is a setting name as telegraf compares it: case and underscores do
// not matter.
func normal(name string) string { return separators.Replace(strings.ToLower(name)) }

var pluginName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// CheckPlugin refuses the names of plugins that may not be used: those that
// run commands or work with files of the host.
func CheckPlugin(kind, name string) error {
	if !pluginName.MatchString(name) {
		return fmt.Errorf("invalid plugin name %q", name)
	}
	switch policy.Denied[kind][name] {
	case "":
		return nil
	case "command":
		return fmt.Errorf("plugin %s.%s runs commands of the host and is not allowed", kind, name)
	}
	return fmt.Errorf("plugin %s.%s works with files of the host and is not allowed", kind, name)
}

// IsSecret says whether the texts of a setting must come from the secrets file.
func IsSecret(setting string) bool { return secretSettings.MatchString(normal(setting)) }

// usable says whether a connection may have a setting; those the driver sets
// are only at the top level of a plugin.
func usable(setting string, top bool) error {
	n := normal(setting)
	if top && owned[n] {
		return fmt.Errorf("setting %q is set by the driver", setting)
	}
	if denied[n] {
		return fmt.Errorf("setting %q names a file or program of the host and is not allowed", setting)
	}
	return nil
}

var secretName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// SecretOf gives the name of the secret a value refers to.
func SecretOf(v any) (string, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return "", false
	}
	name, ok := m[SecretKey].(string)
	return name, ok && len(m) == 1
}

// CheckConfig validates the settings of a plugin and returns them with the
// defaults this driver needs. The names and types are not known here:
// telegraf refuses those it does not have.
func CheckConfig(kind, plugin string, config map[string]any) (map[string]any, error) {
	if err := CheckPlugin(kind, plugin); err != nil {
		return nil, err
	}
	rules := map[string]ValueRule{}
	for name, r := range policy.Values[kind+"."+plugin] {
		rules[normal(name)] = r
	}
	if err := checkTable(config, rules, 1); err != nil {
		return nil, err
	}
	out := map[string]any{}
	maps.Copy(out, config)
	for name, r := range policy.Values[kind+"."+plugin] {
		has := func(k string) bool { return normal(k) == normal(name) }
		if r.Default != "" && !slices.ContainsFunc(slices.Collect(maps.Keys(config)), has) {
			out[name] = r.Default
		}
	}
	return out, nil
}

func checkTable(t map[string]any, rules map[string]ValueRule, depth int) error {
	if depth > maxDepth {
		return errors.New("the settings are nested too deep")
	}
	seen := map[string]bool{}
	for _, k := range slices.Sorted(maps.Keys(t)) {
		if k == "" || len(k) > maxKey || k[0] == '@' || strings.ContainsRune(k, '$') || strings.ContainsFunc(k, unicode.IsControl) {
			return fmt.Errorf("invalid setting name %q", k)
		}
		top := depth == 1
		if err := usable(k, top); err != nil {
			return err
		}
		if n := normal(k); top {
			if seen[n] {
				return fmt.Errorf("setting %q is given twice", k)
			}
			seen[n] = true
		}
		var rule *ValueRule
		if r, ok := rules[normal(k)]; ok {
			rule = &r
		}
		if err := checkValue(k, t[k], rule, depth); err != nil {
			return err
		}
	}
	return nil
}

func checkValue(key string, v any, rule *ValueRule, depth int) error {
	switch x := v.(type) {
	case bool:
	case json.Number:
		if f, err := x.Float64(); err != nil || math.IsInf(f, 0) {
			return fmt.Errorf("setting %q: invalid number", key)
		}
	case string:
		low := strings.ToLower(x)
		switch {
		case x != "" && IsSecret(key):
			return fmt.Errorf("setting %q takes a secret of the host: {%q: \"name\"}", key, SecretKey)
		case slices.ContainsFunc(secretTexts, func(re *regexp.Regexp) bool { return re.MatchString(low) }):
			return fmt.Errorf("setting %q has a credential: put the whole text in the secrets file of the host and use {%q: \"name\"}", key, SecretKey)
		case rule != nil && !rule.re.MatchString(low), rule == nil && strings.HasPrefix(strings.TrimSpace(low), "file:"):
			return fmt.Errorf("setting %q: value %q is not allowed", key, x)
		}
	case []any:
		if depth >= maxDepth {
			return errors.New("the settings are nested too deep")
		}
		for _, e := range x {
			if err := checkValue(key, e, rule, depth+1); err != nil {
				return err
			}
		}
	case map[string]any:
		if _, has := x[SecretKey]; has {
			name, ok := SecretOf(x)
			if !ok || !secretName.MatchString(name) {
				return fmt.Errorf("setting %q: a secret is {%q: \"name\"}, the name of an entry of the secrets file of the host", key, SecretKey)
			}
			if rule != nil {
				return fmt.Errorf("setting %q cannot be a secret", key)
			}
			return nil
		}
		return checkTable(x, nil, depth+1)
	default:
		return fmt.Errorf("setting %q has no value", key)
	}
	return nil
}
