/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package service

import (
	"cmp"
	"context"
	"slices"
	"time"

	"alarm-analytics/internal/health"
	"alarm-analytics/internal/store"
)

const (
	// HealthPeriod is the period of the sensor health, and healthWork how
	// long it may work in each one: it never loads the historian for long.
	HealthPeriod = 5 * time.Second
	healthWork   = time.Second
	// healthTags is the number of points in a query.
	healthTags = 200
	// settleHour is how long after its end an hour is summarized, and
	// waitHour how long it waits for the loader of the historian.
	settleHour = 5 * time.Minute
	waitHour   = 2 * time.Hour
	// historyDays is how far back the first start reads: enough to know what
	// was usual before a fault of the last weeks.
	historyDays = 42
	// judgeAge is the age of the hours that are judged only every 6 hours:
	// often enough to keep the faults of the past out of what is usual (once
	// a day is not).
	judgeAge = 3 * time.Hour
	// maxFindings limits the findings shown at once.
	maxFindings = 500
)

// HealthStatus is written to the stats of the instance.
type HealthStatus struct {
	Error    string
	Hour     time.Time // last complete one
	Points   int
	Findings int // open or accepted
	Hidden   int // above the limit
	// Reference tells why the drifts are not looked for in all the references.
	Reference string
}

type baseline struct {
	health.Baseline
	day int64
}

// Health finds the sensors that got worse. A new one starts from the
// databases.
type Health struct {
	DB store.Mongo
	PG *store.PG

	cfg    health.Config
	ready  bool
	last   time.Time // last hour that is complete
	hour   time.Time // the one in work, zero when there is none
	points []store.AnalogPoint
	skip   map[string]bool // points suppressed in the hour
	next   int             // next point to summarize
	judged int             // next point to judge
	judge  bool

	known    map[string]store.Finding
	bases    map[string]baseline
	verdicts []health.Verdict
	refs     references

	Status HealthStatus
}

// NewHealth creates the sensor health.
func NewHealth(db store.Mongo, pg *store.PG) *Health {
	return &Health{DB: db, PG: pg, cfg: health.Default(), bases: map[string]baseline{},
		refs: references{cfg: health.DefaultDrift(), failed: map[string]string{}}}
}

// Tick works for a short time. It returns when nothing is left to do.
func (h *Health) Tick(ctx context.Context, now time.Time) error {
	begin := time.Now()
	for {
		more, err := h.step(ctx, now)
		if err != nil || !more || time.Since(begin) > healthWork {
			return err
		}
	}
}

// step does one query or so, and tells whether there is more to do.
func (h *Health) step(ctx context.Context, now time.Time) (bool, error) {
	if !h.ready {
		if err := h.PG.EnsureStats(ctx); err != nil {
			return false, err
		}
		last, err := h.PG.LastHour(ctx)
		if err != nil {
			return false, err
		}
		h.last, h.ready = last, true
		h.Status.Hour = last
	}
	if h.hour.IsZero() {
		return h.begin(ctx, now)
	}
	if h.next < len(h.points) {
		return true, h.summarize(ctx)
	}
	if more, err := h.sampleReferences(ctx, now); more || err != nil {
		return more, err
	}
	if h.judge && h.judged < len(h.points) {
		return true, h.judgeSome(ctx)
	}
	if h.judge {
		if err := h.write(ctx); err != nil {
			return false, err
		}
	}
	if err := h.PG.FinishHour(ctx, h.hour, len(h.points)); err != nil {
		return false, err
	}
	h.last, h.hour = h.hour, time.Time{}
	h.Status.Hour, h.Status.Points = h.last, len(h.points)
	return true, nil
}

// begin starts the next hour, when it is over and loaded.
func (h *Health) begin(ctx context.Context, now time.Time) (bool, error) {
	oldest := now.AddDate(0, 0, -historyDays).Truncate(time.Hour)
	hour := h.last.Add(time.Hour)
	if hour.Before(oldest) { // the first time, or after a long stop
		at, err := h.PG.Oldest(ctx, oldest)
		if err != nil || at.IsZero() {
			return false, err
		}
		hour = at.Truncate(time.Hour)
	}
	end := hour.Add(time.Hour)
	if now.Before(end.Add(settleHour)) {
		return false, nil
	}
	if now.Before(end.Add(waitHour)) {
		at, err := h.PG.Latest(ctx, end)
		if err != nil || at.IsZero() {
			return false, err // the loader is behind, or nothing changes
		}
	}
	points, err := h.PG.AnalogPoints(ctx)
	if err != nil {
		return false, err
	}
	if h.skip, err = h.DB.SuppressedIn(ctx, hour); err != nil {
		return false, err
	}
	h.judge = now.Sub(end) < judgeAge || end.UTC().Hour()%6 == 0
	if h.judge {
		if h.known, err = h.DB.Findings(ctx); err != nil {
			return false, err
		}
	}
	h.points, h.next, h.judged, h.hour = points, 0, 0, hour
	h.verdicts = make([]health.Verdict, len(points))
	return true, h.beginReferences(ctx, now)
}

func (h *Health) summarize(ctx context.Context) error {
	end := min(h.next+healthTags, len(h.points))
	tags := make([]string, 0, healthTags)
	for _, p := range h.points[h.next:end] {
		if !h.skip[p.Tag] {
			tags = append(tags, p.Tag)
		}
	}
	if len(tags) > 0 {
		if err := h.PG.SummarizeHour(ctx, tags, h.hour); err != nil {
			return err
		}
	}
	h.next = end
	return nil
}

func findingID(k health.Kind, key string) string { return string(k) + "|" + key }

// open tells the findings of a point that are not resolved.
func (h *Health) open(tag string) map[health.Kind]health.Found {
	out := map[health.Kind]health.Found{}
	for _, k := range []health.Kind{health.Noise, health.Spikes} {
		if f, ok := h.known[findingID(k, tag)]; ok && f.Status != store.FindingResolved {
			out[k] = health.Found{Kind: k, Since: f.Since, Usual: f.Usual}
		}
	}
	return out
}

func (h *Health) judgeSome(ctx context.Context) error {
	now := h.hour.Add(time.Hour)
	day := now.Unix() / 86400
	end := min(h.judged+healthTags, len(h.points))
	points := h.points[h.judged:end]
	tags, old := make([]string, len(points)), make([]string, 0)
	from := now.Add(-48 * time.Hour)
	since := now
	for i, p := range points {
		tags[i] = p.Tag
		if h.bases[p.Tag].day == day {
			continue
		}
		old = append(old, p.Tag)
		for _, f := range h.open(p.Tag) {
			if f.Since.Before(since) {
				since = f.Since
			}
		}
	}
	if len(old) > 0 {
		// before the oldest fault too: its time is not in the baseline
		hours, err := h.PG.Hours(ctx, old, since.AddDate(0, 0, -h.cfg.BaselineDays), now)
		if err != nil {
			return err
		}
		for _, t := range old {
			h.bases[t] = baseline{h.cfg.BaselineOf(hours[t], h.open(t), now), day}
		}
	}
	hours, err := h.PG.Hours(ctx, tags, from, now)
	if err != nil {
		return err
	}
	for i, t := range tags {
		h.verdicts[h.judged+i] = h.cfg.Judge(h.bases[t].Baseline, hours[t], now)
	}
	h.judged = end
	return nil
}

// write compares the verdicts with the findings and stores the differences.
func (h *Health) write(ctx context.Context) error {
	now := h.hour.Add(time.Hour)
	places, noisy := make([]string, len(h.points)), make([]bool, len(h.points))
	exists := make(map[string]bool, len(h.points))
	for i, p := range h.points {
		if p.Group1 != "" && p.Group2 != "" {
			places[i] = p.Group1 + "\x00" + p.Group2
		}
		_, noisy[i] = h.open(p.Tag)[health.Noise]
		exists[p.Tag] = true
	}
	h.cfg.Compare(h.verdicts, places, noisy)

	found, clocks, good := map[string]store.Finding{}, map[string][]float64{}, map[string]bool{}
	for i, p := range h.points {
		device := cmp.Or(p.ConnectionAddresses, p.Tag)
		for _, k := range health.Kinds {
			if h.verdicts[i].Of(k) == health.Good {
				if k == health.Clock {
					good[findingID(k, device)] = true
				} else {
					good[findingID(k, p.Tag)] = true
				}
			}
		}
		for _, x := range h.verdicts[i].Found {
			id := findingID(x.Kind, p.Tag)
			if x.Kind == health.Clock { // one for the whole device
				id = findingID(x.Kind, device)
				clocks[id] = append(clocks[id], x.Value)
			}
			f, ok := found[id]
			if !ok {
				f = store.Finding{ID: id, Kind: string(x.Kind), PointKey: p.Key, Tag: p.Tag, Description: p.Description,
					Connection: float64(p.Connection), Value: x.Value, Usual: x.Usual, Since: x.Since, LastSeen: now}
			}
			f.Points++
			if x.Since.Before(f.Since) {
				f.Since = x.Since
			}
			if p.Group1 != "" && !slices.Contains(f.Group1List, p.Group1) {
				f.Group1List = append(f.Group1List, p.Group1)
			}
			found[id] = f
		}
	}
	for id, x := range clocks {
		slices.Sort(x)
		f := found[id]
		f.Value = x[len(x)/2]
		found[id] = f
	}

	if err := h.judgeDrift(ctx, now, found, good); err != nil {
		return err
	}

	active := 0
	for id, f := range h.known {
		if f.Status != store.FindingOpen && f.Status != store.FindingAccepted {
			continue
		}
		_, still := found[id]
		// the drifts are judged once a day, also without a point
		if !still && (good[id] || !exists[f.Tag] && f.Kind != string(health.Drift)) {
			if err := h.DB.ResolveFinding(ctx, id, now); err != nil {
				return err
			}
			continue
		}
		active++
	}
	ids := make([]string, 0, len(found))
	for id := range found {
		ids = append(ids, id)
	}
	// the strongest first, for the limit
	slices.SortFunc(ids, func(a, b string) int {
		return cmp.Or(cmp.Compare(strength(found[b]), strength(found[a])), cmp.Compare(a, b))
	})
	hidden := 0
	for _, id := range ids {
		f := found[id]
		old, ok := h.known[id]
		expired := ok && old.Status == store.FindingIgnored && old.IgnoredUntil != nil && old.IgnoredUntil.Before(now)
		var err error
		switch {
		case ok && old.Status != store.FindingResolved && !expired:
			err = h.DB.UpdateFinding(ctx, f)
		case active >= maxFindings:
			hidden++
		default:
			if expired {
				f.Since = old.Since
			}
			err = h.DB.OpenFinding(ctx, f)
			active++
		}
		if err != nil {
			return err
		}
	}
	h.Status.Findings, h.Status.Hidden = active, hidden
	return nil
}

// strength is how many times the usual a finding is.
func strength(f store.Finding) float64 {
	if f.Kind == string(health.Drift) {
		return f.Strength
	}
	if f.Usual > 0 {
		return f.Value / f.Usual
	}
	return max(f.Value, -f.Value)
}
