/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package chatter

import (
	_ "embed"
	"path"
	"slices"
	"strings"
	"time"

	"alarm-analytics/internal/scada"
)

// BatchesSQL is the detection query. Parameters: the last time already read
// and the last time to read.
//
//go:embed batches.sql
var BatchesSQL string

// Match selects points. The conditions are combined with AND, an empty one
// accepts every point.
type Match struct {
	Group1      []string
	Tags        []string // names or patterns with * and ?
	Digital     *bool
	PriorityMin int // points with this priority number or a larger one
	Connections []int
}

// Accepts reports whether the point matches.
func (m Match) Accepts(p *scada.Point) bool {
	return (len(m.Group1) == 0 || slices.Contains(m.Group1, p.Group1)) &&
		(len(m.Tags) == 0 || MatchTag(m.Tags, p.Tag)) &&
		(m.Digital == nil || *m.Digital == p.Digital) &&
		p.Priority >= m.PriorityMin &&
		(len(m.Connections) == 0 || slices.Contains(m.Connections, p.Connection))
}

var literal = strings.NewReplacer(`\`, `\\`, `[`, `\[`, `/`, "\x00")

// MatchTag reports whether a tag is one of the names, or fits one of the
// patterns.
func MatchTag(patterns []string, tag string) bool {
	return slices.ContainsFunc(patterns, func(p string) bool {
		if !strings.ContainsAny(p, "*?") {
			return p == tag
		}
		// path.Match, without its character classes and separators
		ok, err := path.Match(literal.Replace(p), strings.ReplaceAll(tag, "/", "\x00"))
		return err == nil && ok
	})
}

// Policy is a document of alarmPolicies.
type Policy struct {
	Match  Match
	Config Config
}

// Policies are the enabled ones, in their order.
type Policies []Policy

// For returns the configuration of a point: the first policy that matches, or
// the built-in one with the site settings.
func (ps Policies) For(p *scada.Point, site Config) Config {
	for _, x := range ps {
		if x.Match.Accepts(p) {
			return x.Config
		}
	}
	return site
}

// Widest is the rule that finds the candidates of every policy.
func (ps Policies) Widest(site Config) Rule {
	r := site.Rule
	for _, p := range ps {
		if p.Config.Mode == Off {
			continue
		}
		r.Window = max(r.Window, p.Config.Rule.Window)
		r.Digital = min(r.Digital, p.Config.Rule.Digital)
		r.Analog = min(r.Analog, p.Config.Rule.Analog)
	}
	if r.Window > time.Minute {
		r.Turns = 0 // each policy checks it in its own window
	}
	return r
}
