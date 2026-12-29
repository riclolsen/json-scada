/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package preview tells what a sample of a connection would become, without
// storing it. The same mapper and the same binding rules as collection are
// used, and the database is only read.
package preview

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	"telegraf-go/internal/config"
	"telegraf-go/internal/mapping"
	"telegraf-go/internal/store"
	"telegraf-go/internal/tagfeed"
)

const (
	// MaxRows and MaxBytes bound a result.
	MaxRows  = 50
	MaxBytes = 64 << 10
	// maxUnseen is how many of the points that got no value are named.
	maxUnseen = 20
	maxText   = 200

	// Ignored is the outcome of a field that gives no sample.
	Ignored = "ignored"
)

// Row is one field of the sample.
type Row struct {
	Measurement string            `bson:"measurement" json:"measurement"`
	Field       string            `bson:"field" json:"field"`
	Tags        map[string]string `bson:"tags" json:"tags"`
	Outcome     string            `bson:"outcome" json:"outcome"`
	Reason      string            `bson:"reason" json:"reason"`
	Address     string            `bson:"address" json:"address"`
	Tag         string            `bson:"tag" json:"tag"`
	Groups      []string          `bson:"groups" json:"groups"`
	Type        string            `bson:"type" json:"type"`
	Value       string            `bson:"value" json:"value"`
	Unit        string            `bson:"unit" json:"unit"`
	Quality     string            `bson:"quality" json:"quality"`
	Time        time.Time         `bson:"time" json:"time"`
}

// Result is what a preview job reports.
type Result struct {
	Rows []Row `bson:"rows" json:"rows"`
	// Counts are all rows by outcome, shown or not.
	Counts map[string]int `bson:"counts" json:"counts"`
	// Unseen are some of the points of the connection that the sample has no
	// value for, as after a change of identity tags.
	Unseen         []string `bson:"unseen" json:"unseen"`
	UnseenCount    int      `bson:"unseenCount" json:"unseenCount"`
	Truncated      bool     `bson:"truncated" json:"truncated"`
	AutoCreateTags bool     `bson:"autoCreateTags" json:"autoCreateTags"`
	// Missing are the fields of a managed input that are selected and came in
	// no metric, as a wrong OID.
	Missing []string `bson:"missing" json:"missing"`
	// Errors are the error lines of telegraf, secrets removed.
	Errors []string `bson:"errors" json:"errors"`
	// Tags are the first values of an output connection, of TagCount.
	Tags     []tagfeed.Value `bson:"tags,omitempty" json:"tags,omitempty"`
	TagCount int             `bson:"tagCount,omitempty" json:"tagCount,omitempty"`
}

// Tags gives the result of an output connection.
func Tags(values []tagfeed.Value) Result {
	res := Result{Counts: map[string]int{}, Rows: []Row{}, Unseen: []string{}, Missing: []string{}, Errors: []string{}}
	res.TagCount = len(values)
	res.Truncated = len(values) > MaxRows
	for _, v := range values[:min(len(values), MaxRows)] {
		if v.Text != nil {
			text := short(*v.Text)
			v.Text = &text
		}
		res.Tags = append(res.Tags, v)
	}
	if len(values) == 0 {
		res.Errors = []string{"the source selects no tag with a value"}
	}
	return res
}

func short(s string) string {
	if len(s) <= maxText {
		return s
	}
	return strings.ToValidUTF8(s[:maxText], "") + "..."
}

// Build gives the result of the metrics of a connection. st must be a store
// of its own for that connection.
func Build(ctx context.Context, st *store.Store, c config.Connection, metrics []mapping.Metric, now time.Time) (Result, error) {
	res := Result{Counts: map[string]int{}, AutoCreateTags: c.AutoCreateTags, Rows: []Row{}, Unseen: []string{}, Missing: []string{}, Errors: []string{}}
	samples := map[string]mapping.Sample{}
	rows := map[string]Row{} // of the samples, by address
	ignored := map[string]Row{}
	for _, m := range metrics {
		tags := map[string]string{}
		for k, v := range m.Tags {
			if k != config.RouteTag {
				tags[short(k)] = short(v)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(m.Fields)) {
			// one field at a time, to know what becomes of each
			one := m
			one.Fields = map[string]any{name: m.Fields[name]}
			got, err := mapping.Map(c, []mapping.Metric{one}, now)
			if err != nil {
				return res, err
			}
			row := Row{Measurement: short(m.Name), Field: short(name), Tags: tags, Groups: []string{},
				Value: short(fmt.Sprint(m.Fields[name])), Time: time.UnixMilli(m.Timestamp).UTC()}
			if len(got.Samples) == 0 {
				row.Outcome = Ignored
				for reason := range got.Counts {
					row.Reason = reason
				}
				key, _ := json.Marshal([]any{row.Measurement, row.Field, tags})
				ignored[string(key)] = row
				continue
			}
			s := got.Samples[0]
			if old, ok := samples[s.Address]; ok && !s.Time.After(old.Time) {
				continue
			}
			samples[s.Address] = s
			row.Address, row.Type, row.Unit, row.Quality = short(s.Address), s.Type, s.Field.Unit, "good"
			row.Value = short(s.ValueString)
			rows[s.Address] = row
		}
	}

	if c.Options.Mode == config.Managed && len(metrics) > 0 {
		got := map[string]bool{}
		for _, m := range metrics {
			for name := range m.Fields {
				got[m.Name+"."+name] = true
			}
		}
		for _, r := range c.Options.Mapping.Rules {
			for _, name := range slices.Sorted(maps.Keys(r.Fields)) {
				if name != config.AnyField && r.Measurement != config.Any && !got[r.Measurement+"."+name] && len(res.Missing) < MaxRows {
					res.Missing = append(res.Missing, name)
				}
			}
		}
	}

	ordered := make([]mapping.Sample, 0, len(samples))
	for _, a := range slices.Sorted(maps.Keys(samples)) {
		ordered = append(ordered, samples[a])
	}
	proposals, unseen, err := st.Inspect(ctx, ordered)
	if err != nil {
		return res, err
	}
	for i, p := range proposals {
		row := rows[ordered[i].Address]
		row.Outcome, row.Reason, row.Tag, row.Groups = p.Outcome, p.Reason, short(p.Tag), p.Groups
		res.Rows = append(res.Rows, row)
	}
	// conflicts first: they need the engineer
	sort.SliceStable(res.Rows, func(i, j int) bool {
		return res.Rows[i].Outcome == store.Conflict && res.Rows[j].Outcome != store.Conflict
	})
	for _, k := range slices.Sorted(maps.Keys(ignored)) {
		res.Rows = append(res.Rows, ignored[k])
	}
	for _, r := range res.Rows {
		res.Counts[r.Outcome]++
	}
	res.UnseenCount = len(unseen)
	for _, a := range unseen[:min(len(unseen), maxUnseen)] {
		res.Unseen = append(res.Unseen, short(a))
	}
	res.trim()
	return res, nil
}

// trim cuts the rows to what a result may hold.
func (r *Result) trim() {
	if len(r.Rows) > MaxRows {
		r.Rows, r.Truncated = r.Rows[:MaxRows], true
	}
	for len(r.Rows) > 0 {
		if b, err := json.Marshal(r); err == nil && len(b) <= MaxBytes {
			return
		}
		r.Rows, r.Truncated = r.Rows[:len(r.Rows)*3/4], true
	}
}
