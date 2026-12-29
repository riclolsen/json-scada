/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package render

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"telegraf-go/internal/config"
	"telegraf-go/internal/plugins"
	"telegraf-go/internal/tagfeed"
)

// ownBufferLimit is the most metrics an output holds while its target cannot
// be reached: all the tags of a connection, several times.
const ownBufferLimit = 5 * tagfeed.MaxTags

// File is the configuration of a connection with a telegraf of its own, and
// what its environment must have.
type File struct {
	Text []byte
	// Texts are settings with a $, which telegraf would expand in the file. In
	// the environment they are taken as they are.
	Texts map[string]string
	// Secrets are the names of the secrets by variable.
	Secrets map[string]string
}

// Plugin renders a connection whose plugin is not in the catalog. d tells
// which settings are floats; it may be empty. The settings were checked by
// the options.
func Plugin(c config.Connection, address string, d plugins.Description) (File, error) {
	f := File{Texts: map[string]string{}, Secrets: map[string]string{}}
	number := strconv.Itoa(c.Number)
	url := "http://" + address + "/telegraf/v1/connections/" + number
	agent := table{
		"flush_interval":      FlushInterval.String(),
		"metric_batch_size":   BatchSize,
		"metric_buffer_limit": BufferLimit,
		"omit_hostname":       true,
		// the default rounds the time of a sample to the interval
		"precision": "1ms",
	}
	doc := table{"agent": agent}
	switch {
	case !c.Options.Own():
		return f, errors.New("not a connection with a plugin of its own")
	case c.Options.Mode == config.Managed:
		in := c.Options.Input
		t, err := f.settings(c.Number, d.Coerce(in.Config))
		if err != nil {
			return f, err
		}
		t["alias"] = "c" + number
		t["interval"] = (time.Duration(in.IntervalMs) * time.Millisecond).String()
		t["tags"] = table{config.RouteTag: number}
		if fields := declared(c.Options.Mapping.Rules); fields != nil {
			t["fieldinclude"] = fields
		}
		doc["inputs"] = table{in.Plugin: []table{t}}
		doc["outputs"] = table{"http": []table{output(c, address)}}
	default:
		t, err := f.settings(c.Number, d.Coerce(c.Options.Output.Config))
		if err != nil {
			return f, err
		}
		t["alias"] = "c" + number
		interval := time.Duration(c.Options.Source.IntervalMs) * time.Millisecond
		agent["flush_interval"] = min(interval, 10*time.Second).String()
		agent["metric_batch_size"] = 1000
		agent["metric_buffer_limit"] = ownBufferLimit
		doc["inputs"] = table{"http": []table{{
			"alias":            "tags",
			"interval":         interval.String(),
			"urls":             []string{url + "/tags"},
			"timeout":          "10s",
			"headers":          table{"Authorization": "Bearer ${" + TokenEnv(c.Number) + "}"},
			"tagexclude":       []string{"url"},
			"data_format":      "json",
			"json_name_key":    tagfeed.KeyName,
			"json_time_key":    tagfeed.KeyTime,
			"json_time_format": "unix_ms",
			"tag_keys":         tagfeed.TagKeys,
			// a text is only a field when it is named
			"json_string_fields": []string{tagfeed.KeyText},
		}}}
		doc["outputs"] = table{c.Options.Output.Plugin: []table{t}}
	}
	var err error
	f.Text, err = encode(doc)
	return f, err
}

// declared are the fields of the rules, or nil when any is taken.
func declared(rules []config.Rule) []string {
	var fields []string
	for _, r := range rules {
		if _, ok := r.Fields[config.AnyField]; ok {
			return nil
		}
		fields = append(fields, slices.Collect(maps.Keys(r.Fields))...)
	}
	slices.Sort(fields)
	return slices.Compact(fields)
}

func (f *File) settings(number int, config map[string]any) (table, error) {
	v, err := f.value(number, config)
	if err != nil {
		return nil, err
	}
	return v.(table), nil
}

// variable gives the name for the next value of the environment.
func (f *File) variable(number int) string {
	return SecretEnv(number, "V"+strconv.Itoa(len(f.Texts)+len(f.Secrets)+1))
}

// value turns a setting into what the TOML encoder takes.
func (f *File) value(number int, v any) (any, error) {
	switch x := v.(type) {
	case bool:
		return x, nil
	case json.Number:
		if !strings.ContainsAny(x.String(), ".eE") {
			i, err := strconv.ParseInt(x.String(), 10, 64)
			if err != nil {
				return nil, fmt.Errorf("number %s is out of range", x)
			}
			return i, nil
		}
		n, err := x.Float64()
		if err != nil || math.IsInf(n, 0) {
			return nil, fmt.Errorf("number %s is out of range", x)
		}
		return n, nil
	case string:
		if !strings.Contains(x, "$") {
			return x, nil
		}
		name := f.variable(number)
		f.Texts[name] = x
		return "${" + name + "}", nil
	case []any:
		tables := len(x) > 0
		out := make([]any, len(x))
		for i, e := range x {
			var err error
			if out[i], err = f.value(number, e); err != nil {
				return nil, err
			}
			_, ok := out[i].(table)
			tables = tables && ok
		}
		if !tables {
			return out, nil
		}
		list := make([]table, len(out))
		for i, e := range out {
			list[i] = e.(table)
		}
		return list, nil
	case map[string]any:
		if secret, ok := plugins.SecretOf(x); ok {
			name := f.variable(number)
			f.Secrets[name] = secret
			return "${" + name + "}", nil
		}
		out := table{}
		for _, k := range slices.Sorted(maps.Keys(x)) {
			if strings.Contains(k, "$") {
				return nil, fmt.Errorf("invalid setting name %q", k)
			}
			var err error
			if out[k], err = f.value(number, x[k]); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	return nil, fmt.Errorf("unsupported value %v", v)
}
