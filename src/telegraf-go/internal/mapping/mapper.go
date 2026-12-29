/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package mapping

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"telegraf-go/internal/catalog"
	"telegraf-go/internal/config"
)

// DriverName is the protocolDriver of these connections.
const DriverName = "TELEGRAF"

// MaxAhead is how far a sample time may be ahead of this host.
const MaxAhead = 60 * time.Second

// Errors that reject a whole batch.
var (
	ErrRoute       = errors.New("metric does not belong to this route")
	ErrReservedTag = errors.New("reserved tag from an external sender")
)

// Reasons why a field gives no sample.
const (
	IgnoredMeasurement = "ignoredMeasurement"
	IgnoredField       = "ignoredField"
	MissingIdentity    = "missingIdentity"
	UnsupportedValue   = "unsupportedValue" // null, object, array, unusable number
	TypeMismatch       = "typeMismatch"
	UnsafeInteger      = "unsafeInteger"
	Future             = "future"
	Expired            = "expired"
	Coalesced          = "coalesced"
	Conflict           = "conflict" // same point and time, another value
)

// Sample is the newest value of one point in a batch.
type Sample struct {
	Address     string // protocolSourceObjectAddress
	Tag         string // tag name of an automatically created point
	Type        string // catalog.Analog, Digital or String
	Value       float64
	ValueString string
	Time        time.Time // collector time
	Field       catalog.Field
}

// Result is what a batch gives.
type Result struct {
	Samples []Sample       // sorted by address, one per address
	Counts  map[string]int // fields by reason
}

// Map turns the metrics of one batch of a connection into samples.
func Map(c config.Connection, batch []Metric, now time.Time) (Result, error) {
	res := Result{Counts: map[string]int{}}
	for _, m := range batch {
		route, has := m.Tags[config.RouteTag]
		if c.Options.Mode == config.External {
			if has {
				return res, ErrReservedTag
			}
		} else if route != strconv.Itoa(c.Number) {
			return res, fmt.Errorf("%w: connection %d", ErrRoute, c.Number)
		}
	}

	rules := map[string]config.Rule{}
	for _, r := range c.Options.Mapping.Rules {
		r.IdentityTags = slices.Sorted(slices.Values(r.IdentityTags))
		rules[r.Measurement] = r
	}
	maxAge := time.Duration(c.Options.Limits.MaxSampleAgeMs) * time.Millisecond
	byAddress := map[string]Sample{}

	for _, m := range batch {
		rule, ok := rules[m.Name]
		if !ok {
			rule, ok = rules[config.Any]
		}
		if !ok {
			res.Counts[IgnoredMeasurement] += len(m.Fields)
			continue
		}
		parts := []string{escape(m.Name)}
		missing := false
		identity := rule.IdentityTags
		if len(identity) == 1 && identity[0] == config.Any {
			identity = nil
			for _, k := range slices.Sorted(maps.Keys(m.Tags)) {
				if k != config.RouteTag && m.Tags[k] != "" {
					identity = append(identity, k)
				}
			}
		}
		for _, k := range identity {
			v := m.Tags[k]
			missing = missing || v == ""
			parts = append(parts, escape(k)+"="+escape(v))
		}
		if missing {
			res.Counts[MissingIdentity] += len(m.Fields)
			continue
		}
		at := time.UnixMilli(m.Timestamp).UTC()
		for _, name := range slices.Sorted(maps.Keys(m.Fields)) {
			field, ok := rule.Fields[name]
			if !ok {
				field, ok = rule.Fields[config.AnyField]
			}
			switch {
			case !ok:
				res.Counts[IgnoredField]++
				continue
			case at.Sub(now) > MaxAhead:
				res.Counts[Future]++
				continue
			case now.Sub(at) > maxAge:
				res.Counts[Expired]++
				continue
			}
			s, reason := convert(field, m.Fields[name])
			if reason != "" {
				res.Counts[reason]++
				continue
			}
			p := append(slices.Clip(parts), escape(name))
			s.Address = strings.Join(p, "/")
			s.Tag = escape(c.Options.Mapping.Namespace) + "~" + strings.Join(p, "~")
			s.Time = at

			old, seen := byAddress[s.Address]
			switch {
			case !seen:
				byAddress[s.Address] = s
			case s.Time.After(old.Time):
				byAddress[s.Address] = s
				res.Counts[Coalesced]++
			case s.Time.Equal(old.Time) && (s.Value != old.Value || s.ValueString != old.ValueString):
				res.Counts[Conflict]++
			default:
				res.Counts[Coalesced]++
			}
		}
	}

	for _, s := range byAddress {
		res.Samples = append(res.Samples, s)
	}
	sort.Slice(res.Samples, func(i, j int) bool { return res.Samples[i].Address < res.Samples[j].Address })
	return res, nil
}

// escape percent-encodes the delimiters of addresses and tag names, and
// control characters. Other bytes, UTF-8 included, stay.
func escape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '%' || c == '~' || c == '/' || c == '=' || c < 0x20 || c == 0x7f:
			fmt.Fprintf(&b, "%%%02X", c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// maxSafeInteger is the largest integer a float64 holds without rounding.
const maxSafeInteger = 1<<53 - 1

// number is the float64 of a JSON number that is used as a number.
func number(n json.Number) (float64, string) {
	if !strings.ContainsAny(n.String(), ".eE") {
		i, err := strconv.ParseInt(n.String(), 10, 64)
		if err != nil || i > maxSafeInteger || i < -maxSafeInteger {
			return 0, UnsafeInteger
		}
	}
	f, err := n.Float64()
	if err != nil || math.IsInf(f, 0) {
		return 0, UnsupportedValue
	}
	return f, ""
}

// convert applies the declared type of a field to a value.
func convert(f catalog.Field, v any) (Sample, string) {
	switch v.(type) {
	case json.Number, string, bool:
	default:
		return Sample{}, UnsupportedValue
	}
	typ := f.Type
	if typ == "" {
		switch v.(type) {
		case json.Number:
			typ = catalog.Analog
		case bool:
			typ = catalog.Digital
		default:
			typ = catalog.String
		}
	}
	s := Sample{Type: typ, Field: f}
	digital := func(on bool) (Sample, string) {
		if on {
			s.Value = 1
		}
		s.ValueString = strconv.FormatBool(on)
		return s, ""
	}
	switch typ {
	case catalog.Analog:
		n, ok := v.(json.Number)
		if !ok {
			return s, TypeMismatch
		}
		x, reason := number(n)
		s.Value, s.ValueString = x, strconv.FormatFloat(x, 'f', -1, 64)
		return s, reason
	case catalog.Digital:
		if f.TrueValues == nil {
			if b, ok := v.(bool); ok {
				return digital(b)
			}
			return s, TypeMismatch
		}
		switch x := v.(type) {
		case json.Number:
			if _, ok := f.TrueValues[0].(json.Number); !ok {
				return s, TypeMismatch
			}
			value, reason := number(x)
			if reason != "" {
				return s, reason
			}
			return digital(slices.ContainsFunc(f.TrueValues, func(t any) bool {
				n, _ := t.(json.Number)
				listed, err := n.Float64()
				return err == nil && listed == value
			}))
		case string:
			if _, ok := f.TrueValues[0].(string); !ok {
				return s, TypeMismatch
			}
			return digital(slices.Contains(f.TrueValues, any(x)))
		}
		return s, TypeMismatch
	default: // catalog.String
		switch x := v.(type) {
		case string:
			s.ValueString = x
		case json.Number: // large counters keep every digit
			s.ValueString = x.String()
		default:
			return s, TypeMismatch
		}
		return s, ""
	}
}
