/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package service

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"alarm-analytics/internal/health"
	"alarm-analytics/internal/store"
)

// references are the sources of the drift: each hour the differences are
// stored, and once a day they are judged.
type references struct {
	cfg       health.DriftConfig
	loaded    bool
	residuals []store.Residual
	next      int  // next residual to read
	reports   bool // still to read, in this hour
	// failed are the errors by source. A source that failed is not asked again
	// for the hours of the past.
	failed map[string]string
}

const readingModels = "equipment models"

// beginReferences prepares the hour.
func (h *Health) beginReferences(ctx context.Context, now time.Time) error {
	r := &h.refs
	recent := now.Sub(h.hour.Add(time.Hour)) < waitHour
	r.next, r.reports = 0, recent
	if recent {
		clear(r.failed)
	}
	if !recent && r.loaded {
		return nil
	}
	r.loaded = true
	models, err := h.PG.EquipmentModels(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		r.failed[readingModels] = err.Error()
		return nil // those of before
	}
	r.residuals = store.Residuals(models)
	return nil
}

// sampleReferences reads one source, and tells whether there may be more. Only
// an error of the own tables stops the sensor health.
func (h *Health) sampleReferences(ctx context.Context, now time.Time) (bool, error) {
	r := &h.refs
	if r.reports {
		r.reports = false
		reports, err := h.DB.Reports(ctx, now.Add(-waitHour))
		if err != nil {
			r.failed["cim"] = err.Error()
		}
		for source, x := range reports {
			if err := h.PG.SaveSamples(ctx, source, x.At.UTC().Truncate(time.Hour), x.Samples()); err != nil {
				return false, err
			}
		}
		return true, ctx.Err()
	}
	for r.next < len(r.residuals) {
		x := r.residuals[r.next]
		r.next++
		if r.failed[x.Source()] != "" {
			continue
		}
		samples, err := h.PG.ModelSamples(ctx, x, h.hour)
		if err != nil {
			r.failed[x.Source()] = err.Error()
			return true, ctx.Err()
		}
		return true, h.PG.SaveSamples(ctx, x.Source(), h.hour, samples)
	}
	h.Status.Reference = ""
	for _, source := range slices.Sorted(maps.Keys(r.failed)) {
		h.Status.Reference = source + ": " + r.failed[source]
		break
	}
	return false, nil
}

// cimUnits are the units of the residuals of the state estimator.
var cimUnits = map[string]string{"V": "kV", "P": "MW", "Q": "Mvar"}

// judgeDrift judges the references at the end of a day, and adds what it finds.
func (h *Health) judgeDrift(ctx context.Context, now time.Time, found map[string]store.Finding, good map[string]bool) error {
	if now.UTC().Hour() != 0 {
		return nil
	}
	all, err := h.PG.References(ctx, now, h.refs.cfg.MinHours)
	if err != nil {
		return err
	}
	known := map[string]map[string]health.Found{} // by source and item
	for id, f := range h.known {
		if f.Reference == nil {
			continue
		}
		if f.Status == store.FindingResolved {
			// the time of a fault that ended is not what is usual
			refs := all[f.Reference.Source]
			if i := slices.IndexFunc(refs, func(r health.Reference) bool { return r.Item == f.Reference.Item }); i >= 0 && f.ResolvedAt != nil {
				refs[i].Days = slices.DeleteFunc(refs[i].Days, func(d health.Day) bool {
					return !d.At.Before(f.Since) && d.At.Before(*f.ResolvedAt)
				})
			}
			continue
		}
		s := f.Reference.Source
		if known[s] == nil {
			known[s] = map[string]health.Found{}
		}
		known[s][f.Reference.Item] = health.Found{Kind: health.Drift, Since: f.Since, Usual: f.Usual}
		if !slices.ContainsFunc(all[s], func(r health.Reference) bool { return r.Item == f.Reference.Item }) {
			good[id] = true // nothing is left to compare it with
		}
	}
	if len(all) == 0 {
		return nil
	}
	points := make(map[string]store.AnalogPoint, len(h.points))
	for _, p := range h.points {
		points[p.Tag] = p
	}
	names, err := h.DB.ConnectionNames(ctx)
	if err != nil {
		return err
	}
	for source, refs := range all {
		about := func(r health.Reference) (tags []string, ref store.FindingReference) {
			return nil, store.FindingReference{Name: source}
		}
		if n, ok := strings.CutPrefix(source, "cim|"); ok {
			number, _ := strconv.Atoi(n)
			stations := map[string][]string{} // both ends of a line have the same part
			for _, r := range refs {
				if g := points[r.Item].Group1; g != "" && !slices.Contains(stations[r.Part], g) {
					stations[r.Part] = append(stations[r.Part], g)
				}
			}
			for i := range refs {
				refs[i].Stations = stations[refs[i].Part]
			}
			about = func(r health.Reference) ([]string, store.FindingReference) {
				return []string{r.Item}, store.FindingReference{Name: names[number], Unit: cimUnits[r.Quantity]}
			}
		} else if i := slices.IndexFunc(h.refs.residuals, func(r store.Residual) bool { return r.Source() == source }); i >= 0 {
			x := h.refs.residuals[i]
			about = func(r health.Reference) ([]string, store.FindingReference) {
				return x.Tags(r.Item), store.FindingReference{Unit: x.Unit,
					Name: fmt.Sprintf("%s: %s (%s.%s)", r.Item, x.Attribute, x.Model.Schema, x.Model.Name)}
			}
		}
		for i, m := range h.refs.cfg.Judge(refs, known[source], now) {
			id := findingID(health.Drift, source+"|"+refs[i].Item)
			switch m.Result {
			case health.Good:
				good[id] = true
			case health.Bad:
				tags, ref := about(refs[i])
				ref.Source, ref.Item = source, refs[i].Item
				f := store.Finding{ID: id, Kind: string(health.Drift), Reference: &ref, Strength: m.Strength, Points: float64(max(1, len(tags))),
					Value: m.Value, Usual: m.Usual, Since: m.Since, LastSeen: now, Group1List: []string{}}
				for _, t := range tags {
					p, ok := points[t]
					if !ok {
						continue
					}
					if f.Tag == "" {
						f.PointKey, f.Tag, f.Description, f.Connection = p.Key, p.Tag, p.Description, float64(p.Connection)
					}
					if p.Group1 != "" && !slices.Contains(f.Group1List, p.Group1) {
						f.Group1List = append(f.Group1List, p.Group1)
					}
				}
				if f.Tag == "" && len(tags) > 0 {
					f.Tag = tags[0]
				}
				found[id] = f
			}
		}
	}
	return nil
}
