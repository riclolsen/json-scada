/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package health

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

// DriftConfig holds the thresholds of section 8.3 of the plan. One signal
// alone cannot show a drift: these judge its difference to a reference.
type DriftConfig struct {
	MinDays, BaselineDays int // the oldest days are what is usual
	Recent                int // days that must show it
	MinHours              int // values that a day needs
	// Ratio is how many usual deviations of a day the difference must move,
	// and at least its tolerance.
	Ratio float64
	// Slack and Limit are those of the cumulative sum, in usual deviations.
	Slack, Limit float64
	// An estimator spreads an error to what is measured beside it. Another
	// drift in the same station is taken for an effect of the first one when
	// it starts within Together, or is weaker than this share of it.
	Echo     float64
	Together time.Duration
	// More differences than these moving together are a change of the model
	// or the plant, not of the meters.
	ManyShare float64
	Many      int
	Silent    int // days without values until a finding ends
}

// DefaultDrift is the starting configuration.
func DefaultDrift() DriftConfig {
	return DriftConfig{MinDays: 14, BaselineDays: 28, Recent: 3, MinHours: 3, Ratio: 5, Slack: 1, Limit: 8,
		Echo: 0.5, Together: 7 * 24 * time.Hour, ManyShare: 0.05, Many: 5, Silent: 7}
}

// Day is the median difference of a day.
type Day struct {
	At    time.Time
	Value float64
}

// Reference is the difference between a measurement and its reference, by day.
type Reference struct {
	Item string
	// Part is what is measured. Of several measurements of the same part only
	// the one that moved most is reported.
	Part     string
	Stations []string
	Quantity string
	// Tolerance is a difference that does not matter.
	Tolerance float64
	Days      []Day
}

// Moved is the judgement of a reference.
type Moved struct {
	Result Result
	Found
	Strength float64 // times the limit
}

// JudgeOne judges one reference up to now, the end of a day. known is the
// finding that is open.
func (c DriftConfig) JudgeOne(r Reference, known *Found, now time.Time) Moved {
	days := r.Days
	if len(days) == 0 || days[len(days)-1].At.Before(now.AddDate(0, 0, -c.Silent-1)) {
		if known != nil {
			return Moved{Result: Good} // there is no reference any more
		}
		return Moved{}
	}
	n := len(days) - c.Recent
	if n < 0 || days[n].At.Before(now.AddDate(0, 0, -c.Recent-3)) {
		return Moved{} // too many gaps
	}
	recent := values(days[n:])
	value := quantile(recent, 0.5)

	base := days[:n]
	if known != nil {
		i, _ := slices.BinarySearchFunc(base, known.Since, func(d Day, t time.Time) int { return d.At.Compare(t) })
		base = base[:i]
	} else if n < c.MinDays {
		return Moved{}
	} else {
		base = base[:min(max(n/2, c.MinDays), c.BaselineDays)]
	}
	usual, spread := 0.0, 0.0
	if len(base) > 0 {
		x := values(base)
		usual = quantile(x, 0.5)
		spread = (quantile(x, 0.9) - quantile(x, 0.1)) / 2.56
		for i := range x {
			x[i] = math.Abs(x[i] - usual)
		}
		spread = max(spread, 1.4826*quantile(x, 0.5))
	}
	if known != nil {
		usual = known.Usual // also when that time is no longer kept
	}
	unit := max(spread, r.Tolerance/c.Ratio)
	if unit == 0 {
		return Moved{}
	}
	limit := c.Ratio * unit
	m := Moved{Found: Found{Kind: Drift, Value: value, Usual: usual}, Strength: math.Abs(value-usual) / limit}
	if known != nil {
		m.Since, m.Result = known.Since, Bad
		if m.Strength < 0.5 {
			m.Result = Good
		} else if m.Strength < 1 {
			m.Result = Unknown
		}
		return m
	}
	// every recent day on the same side, not only in the middle
	side := math.Copysign(1, value-usual)
	if m.Strength < 1 || slices.ContainsFunc(recent, func(v float64) bool { return (v-usual)*side < limit/2 }) {
		m.Result = Good
		return m
	}
	sum := 0.0
	for _, d := range days[len(base):] {
		if sum == 0 {
			m.Since = d.At
		}
		sum = max(0, sum+(d.Value-usual)*side/unit-c.Slack)
	}
	if sum > c.Limit {
		m.Result = Bad
	}
	return m
}

// Judge judges the references of one source together. known are the findings
// that are open, by item.
func (c DriftConfig) Judge(refs []Reference, known map[string]Found, now time.Time) []Moved {
	out := make([]Moved, len(refs))
	var bad []int
	for i, r := range refs {
		var k *Found
		if f, ok := known[r.Item]; ok {
			k = &f
		}
		if out[i] = c.JudgeOne(r, k, now); out[i].Result == Bad {
			bad = append(bad, i)
		}
	}
	old := func(i int) bool { _, ok := known[refs[i].Item]; return ok }
	// those already found first, then the strongest
	slices.SortFunc(bad, func(a, b int) int {
		if old(a) != old(b) {
			if old(a) {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(out[b].Strength, out[a].Strength), strings.Compare(refs[a].Item, refs[b].Item))
	})
	var kept []int
	fresh := 0
	for _, i := range bad {
		if !old(i) && slices.ContainsFunc(kept, func(k int) bool { return c.echo(refs[i], refs[k], out[i], out[k]) }) {
			out[i].Result = Unknown
			continue
		}
		kept = append(kept, i)
		if !old(i) {
			fresh++
		}
	}
	if fresh > max(c.Many, int(c.ManyShare*float64(len(refs)))) {
		for _, i := range kept {
			if !old(i) {
				out[i].Result = Unknown
			}
		}
	}
	return out
}

// echo tells that a is only an effect of the stronger b.
func (c DriftConfig) echo(a, b Reference, x, y Moved) bool {
	if a.Part != "" && a.Part == b.Part {
		return true
	}
	return a.Quantity != "" && (a.Quantity == "P") == (b.Quantity == "P") && // voltage and reactive power go together
		(x.Strength < c.Echo*y.Strength || x.Since.Sub(y.Since).Abs() <= c.Together) &&
		slices.ContainsFunc(a.Stations, func(s string) bool { return slices.Contains(b.Stations, s) })
}

// ToleranceOf is a difference that does not matter to a sensor with this usual
// value.
func ToleranceOf(level float64) float64 { return 0.005 * math.Abs(level) }

func values(days []Day) []float64 {
	out := make([]float64, len(days))
	for i, d := range days {
		out[i] = d.Value
	}
	return out
}

// DaysOf makes the daily medians of hourly values, by time.
func (c DriftConfig) DaysOf(hours []Day) []Day {
	var out []Day
	for len(hours) > 0 {
		day := hours[0].At.Truncate(24 * time.Hour)
		n := 1
		for n < len(hours) && hours[n].At.Before(day.Add(24*time.Hour)) {
			n++
		}
		if n >= c.MinHours {
			out = append(out, Day{day, quantile(values(hours[:n]), 0.5)})
		}
		hours = hours[n:]
	}
	return out
}
