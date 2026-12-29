/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package config reads and validates the configuration of TELEGRAF
// connections. The versioned JSON of protocolConnections.options is
// described by schema/options.schema.json; unsupported settings are errors.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"telegraf-go/internal/catalog"
	"telegraf-go/internal/plugins"
)

// Version is the only supported version of the options document.
const Version = 1

// Connection modes.
const (
	Managed  = "managed"
	External = "external"
	Output   = "output" // publishes tags of JSON-SCADA through an output plugin
)

// QualityAssumeGood is the only supported quality mapping.
const QualityAssumeGood = "assumeGood"

// RouteTag marks the metrics of a managed connection. It is never part of a
// point identity and external senders may not use it.
const RouteTag = "js_connection"

// AnyField in a rule of an external connection or of an input without a
// profile accepts every scalar field.
const AnyField = "*"

// Any in a rule of an input without a profile takes every measurement that has
// no rule of its own and, as the only identity tag, all the tags of a metric.
const Any = "*"

// Default limits.
const (
	DefaultMaxPoints             = 500
	DefaultMaxNewPointsPerMinute = 100
	DefaultStaleAfterMs          = 60000
)

// Options is the decoded options document.
type Options struct {
	Version int     `json:"version"`
	Mode    string  `json:"mode"`
	Input   *Input  `json:"input,omitempty"`
	Output  *Target `json:"output,omitempty"`
	Source  *Source `json:"source,omitempty"`
	Mapping Mapping `json:"mapping"`
	Limits  Limits  `json:"limits"`
}

// Input is the Telegraf input of a managed connection. Settings are those of
// a profile of the catalog. Config are the ones of the plugin itself, and take
// the place of a profile.
type Input struct {
	Plugin     string         `json:"plugin"`
	IntervalMs int            `json:"intervalMs"`
	Settings   map[string]any `json:"settings,omitempty"`
	Config     map[string]any `json:"config,omitempty"`
}

// Target is the Telegraf output of an output connection.
type Target struct {
	Plugin string         `json:"plugin"`
	Config map[string]any `json:"config"`
}

// Source selects the tags an output connection publishes: those of the
// groups and those named, or all without either.
type Source struct {
	Group1      []string `json:"group1,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	IntervalMs  int      `json:"intervalMs"`
	Measurement string   `json:"measurement,omitempty"`
}

// DefaultMeasurement names the metrics of an output connection.
const DefaultMeasurement = "jsonscada"

const (
	maxSourceGroups = 200
	maxSourceTags   = 1000
)

// Own says whether the connection has a telegraf of its own: the plugins the
// catalog does not have may end the process that runs them.
func (o Options) Own() bool {
	return o.Mode == Output || o.Mode == Managed && o.Input != nil && o.Input.Config != nil
}

// Child says whether a telegraf of this host works for the connection.
func (o Options) Child() bool { return o.Mode == Managed || o.Mode == Output }

// Mapping says which metrics become which points.
type Mapping struct {
	Namespace string   `json:"namespace"`
	Groups    []string `json:"groups"`
	Quality   string   `json:"quality"`
	Rules     []Rule   `json:"rules"`
}

// Rule maps the fields of one measurement.
type Rule struct {
	Measurement  string                   `json:"measurement"`
	IdentityTags []string                 `json:"identityTags"`
	Fields       map[string]catalog.Field `json:"fields"`
}

// Limits bound what a connection may create and accept.
type Limits struct {
	MaxPoints             int `json:"maxPoints"`
	MaxNewPointsPerMinute int `json:"maxNewPointsPerMinute"`
	StaleAfterMs          int `json:"staleAfterMs"`
	MaxSampleAgeMs        int `json:"maxSampleAgeMs"`
}

// ParseOptions decodes and validates an options document and fills in the
// defaults, including those of the input profile.
func ParseOptions(text string) (Options, error) {
	var o Options
	if strings.TrimSpace(text) == "" {
		return o, errors.New("options is empty")
	}
	d := json.NewDecoder(bytes.NewReader([]byte(text)))
	d.DisallowUnknownFields()
	d.UseNumber()
	if err := d.Decode(&o); err != nil {
		return o, fmt.Errorf("invalid options: %w", err)
	}
	if _, err := d.Token(); err != io.EOF {
		return o, errors.New("invalid options: data after the JSON object")
	}
	if o.Version != Version {
		return o, fmt.Errorf("unsupported options version %d", o.Version)
	}
	if err := o.limits(); err != nil {
		return o, err
	}
	if o.Mode == Output {
		return o, o.output()
	}
	if o.Output != nil || o.Source != nil {
		return o, errors.New("output and source are only for an output connection")
	}
	if o.Mapping.Namespace == "" {
		return o, errors.New("mapping.namespace is required")
	}
	if len(o.Mapping.Groups) > 3 {
		return o, errors.New("mapping.groups takes at most 3 names")
	}
	switch o.Mapping.Quality {
	case "":
		o.Mapping.Quality = QualityAssumeGood
	case QualityAssumeGood:
	default:
		return o, fmt.Errorf("unsupported mapping.quality %q", o.Mapping.Quality)
	}

	switch o.Mode {
	case Managed:
		if err := o.managed(); err != nil {
			return o, err
		}
	case External:
		if o.Input != nil {
			return o, errors.New("an external connection has no input")
		}
		if len(o.Mapping.Rules) == 0 {
			return o, errors.New("an external connection needs mapping.rules")
		}
	default:
		return o, fmt.Errorf("unsupported mode %q", o.Mode)
	}
	return o, o.rules()
}

func (o *Options) limits() error {
	l := &o.Limits
	def := func(v *int, d int) {
		if *v == 0 {
			*v = d
		}
	}
	def(&l.MaxPoints, DefaultMaxPoints)
	def(&l.MaxNewPointsPerMinute, DefaultMaxNewPointsPerMinute)
	def(&l.StaleAfterMs, DefaultStaleAfterMs)
	def(&l.MaxSampleAgeMs, l.StaleAfterMs)
	check := func(name string, v, lo, hi int) error {
		if v < lo || v > hi {
			return fmt.Errorf("limits.%s must be from %d to %d", name, lo, hi)
		}
		return nil
	}
	return errors.Join(
		check("maxPoints", l.MaxPoints, 1, 100000),
		check("maxNewPointsPerMinute", l.MaxNewPointsPerMinute, 1, 100000),
		check("staleAfterMs", l.StaleAfterMs, 1000, 86400000),
		check("maxSampleAgeMs", l.MaxSampleAgeMs, 1000, 86400000),
	)
}

// managed checks the input against its profile and completes the rules.
func (o *Options) managed() error {
	in := o.Input
	if in == nil {
		return errors.New("a managed connection needs an input")
	}
	if in.IntervalMs < 1000 || in.IntervalMs > 3600000 {
		return errors.New("input.intervalMs must be from 1000 to 3600000")
	}
	if o.Limits.StaleAfterMs < 3*in.IntervalMs {
		return errors.New("limits.staleAfterMs must be at least three times input.intervalMs")
	}
	if in.Config != nil {
		return o.anyInput()
	}
	p, ok := catalog.Lookup(in.Plugin)
	if !ok {
		return fmt.Errorf("unsupported input plugin %q without a config", in.Plugin)
	}
	settings, err := p.CheckSettings(in.Settings)
	if err != nil {
		return err
	}
	in.Settings = settings
	fields, defaults := p.Fields, p.DefaultFields
	if p.FieldsSetting != "" {
		list, _ := settings[p.FieldsSetting].([]string)
		oids, err := catalog.OIDs(list)
		if err != nil {
			return fmt.Errorf("setting %q: %w", p.FieldsSetting, err)
		}
		fields, defaults = map[string]catalog.Field{}, nil
		for _, x := range oids {
			fields[x.Name] = catalog.Field{}
			defaults = append(defaults, x.Name)
		}
	}

	if len(o.Mapping.Rules) == 0 {
		r := Rule{Measurement: p.Measurement, IdentityTags: p.RequiredIdentityTags, Fields: map[string]catalog.Field{}}
		for _, name := range defaults {
			r.Fields[name] = catalog.Field{}
		}
		o.Mapping.Rules = []Rule{r}
	}
	for _, r := range o.Mapping.Rules {
		if r.Measurement != p.Measurement {
			return fmt.Errorf("input %s has no measurement %q", p.Plugin, r.Measurement)
		}
		for _, tag := range p.RequiredIdentityTags {
			if !slices.Contains(r.IdentityTags, tag) {
				return fmt.Errorf("measurement %s needs identity tag %q", r.Measurement, tag)
			}
		}
		for _, tag := range r.IdentityTags {
			if slices.Contains(p.VolatileTags, tag) {
				return fmt.Errorf("tag %q of %s changes and cannot identify a point", tag, r.Measurement)
			}
		}
		for name, f := range r.Fields {
			base, ok := fields[name]
			if !ok {
				return fmt.Errorf("input %s has no supported field %q", p.Plugin, name)
			}
			r.Fields[name] = merge(base, f)
		}
	}
	return nil
}

// anyInput checks an input that has no profile. What it gives is not known, so
// without rules everything is taken, each metric identified by all its tags.
func (o *Options) anyInput() error {
	in := o.Input
	if in.Settings != nil {
		return errors.New("input takes settings or config, not both")
	}
	var err error
	if in.Config, err = plugins.CheckConfig(plugins.Inputs, in.Plugin, in.Config); err != nil {
		return err
	}
	if len(o.Mapping.Rules) == 0 {
		o.Mapping.Rules = []Rule{{Measurement: Any, IdentityTags: []string{Any}, Fields: map[string]catalog.Field{AnyField: {}}}}
	}
	return nil
}

// output checks a connection that publishes.
func (o *Options) output() error {
	m := o.Mapping
	if o.Input != nil || m.Namespace != "" || m.Quality != "" || len(m.Groups)+len(m.Rules) > 0 {
		return errors.New("an output connection has no input and no mapping")
	}
	if o.Output == nil || o.Source == nil {
		return errors.New("an output connection needs output and source")
	}
	var err error
	if o.Output.Config, err = plugins.CheckConfig(plugins.Outputs, o.Output.Plugin, o.Output.Config); err != nil {
		return err
	}
	s := o.Source
	if s.IntervalMs < 1000 || s.IntervalMs > 3600000 {
		return errors.New("source.intervalMs must be from 1000 to 3600000")
	}
	if len(s.Group1) > maxSourceGroups || len(s.Tags) > maxSourceTags {
		return fmt.Errorf("source takes at most %d groups and %d tags", maxSourceGroups, maxSourceTags)
	}
	if slices.Contains(s.Group1, "") || slices.Contains(s.Tags, "") {
		return errors.New("source has an empty group or tag")
	}
	if s.Measurement == "" {
		s.Measurement = DefaultMeasurement
	}
	if !measurementName.MatchString(s.Measurement) {
		return errors.New("source.measurement takes letters, digits, and _ . - after the first letter")
	}
	return nil
}

var measurementName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,63}$`)

// merge applies the values a connection sets over those of the profile. A
// different type takes nothing else from the profile.
func merge(base, f catalog.Field) catalog.Field {
	if f.Type != "" && f.Type != base.Type {
		return f
	}
	f.Type = base.Type
	if f.Unit == "" {
		f.Unit = base.Unit
	}
	if f.TrueValues == nil {
		f.TrueValues = base.TrueValues
	}
	if f.StateTextTrue == "" {
		f.StateTextTrue = base.StateTextTrue
	}
	if f.StateTextFalse == "" {
		f.StateTextFalse = base.StateTextFalse
	}
	if f.AlarmState == nil {
		f.AlarmState = base.AlarmState
	}
	return f
}

func (o *Options) rules() error {
	seen := map[string]bool{}
	open := o.Mode == Managed && o.Input.Config != nil // nothing is known of the metrics
	for _, r := range o.Mapping.Rules {
		if r.Measurement == "" {
			return errors.New("a mapping rule has no measurement")
		}
		if r.Measurement == Any && !open {
			return errors.New("a mapping rule for any measurement needs an input with a config")
		}
		if slices.Contains(r.IdentityTags, Any) && (!open || len(r.IdentityTags) > 1) {
			return fmt.Errorf("measurement %s: identity tag %q stands alone and needs an input with a config", r.Measurement, Any)
		}
		if seen[r.Measurement] {
			return fmt.Errorf("measurement %q has two rules", r.Measurement)
		}
		seen[r.Measurement] = true
		tags := map[string]bool{}
		for _, t := range r.IdentityTags {
			if t == "" || tags[t] {
				return fmt.Errorf("measurement %s: empty or repeated identity tag", r.Measurement)
			}
			if t == RouteTag {
				return fmt.Errorf("tag %q is reserved", RouteTag)
			}
			tags[t] = true
		}
		if len(r.Fields) == 0 {
			return fmt.Errorf("measurement %s has no fields", r.Measurement)
		}
		for name, f := range r.Fields {
			if name == "" || (name == AnyField && o.Mode != External && !open) {
				return fmt.Errorf("measurement %s: unsupported field name %q", r.Measurement, name)
			}
			if err := f.Check(); err != nil {
				return fmt.Errorf("field %s of %s: %w", name, r.Measurement, err)
			}
		}
	}
	return nil
}
