// Package health finds sensors that got worse, from hourly statistics of
// their values: more noise than usual, spikes, and a wrong device clock. It is
// pure logic. It does not look for frozen sensors.
package health

import (
	_ "embed" // hour.sql
	"math"
	"slices"
	"time"
)

// HourSQL calculates the statistics of an hour in PostgreSQL.
//
//go:embed hour.sql
var HourSQL string

// Row is a valid analog row of hist that a change made.
type Row struct {
	Time   time.Time
	Value  float64
	Source time.Time // zero without a valid source time
}

// Hour is a row of analytics.signal_stats.
type Hour struct {
	At            time.Time
	Samples       int
	Min, Max, Avg float64
	// Noise is the median distance of a value from the line between its
	// neighbours: ramps, steps and single spikes do not change it.
	Noise float64
	Step  float64 // median change, without the repeated values
	// Spikes counts the single values far from both neighbours.
	Spikes int
	// Timed is the number of values with a source time, Clock their median
	// delay in seconds, and Spread the width of the middle 80% of it.
	Timed         int
	Clock, Spread float64
}

const (
	peakShare  = 5   // how much farther a peak is than its neighbours from each other
	peakNoise  = 10  // and than the noise
	peaksKept  = 100 // in an hour
	minSamples = 10  // of an hour, to tell its noise
)

// Summarize is HourSQL in memory, for the rows of one point in one hour, by
// time.
func Summarize(at time.Time, rows []Row) Hour {
	h := Hour{At: at, Samples: len(rows)}
	if len(rows) == 0 {
		return h
	}
	h.Min, h.Max = rows[0].Value, rows[0].Value
	var residuals, steps, peaks, late []float64
	sum := 0.0
	for i, r := range rows {
		sum += r.Value
		h.Min, h.Max = min(h.Min, r.Value), max(h.Max, r.Value)
		if !r.Source.IsZero() {
			late = append(late, r.Time.Sub(r.Source).Seconds())
		}
		if i == 0 {
			continue
		}
		p := rows[i-1]
		if r.Value != p.Value {
			steps = append(steps, math.Abs(r.Value-p.Value))
		}
		if i == len(rows)-1 {
			continue
		}
		n := rows[i+1]
		a, b := r.Time.Sub(p.Time).Seconds(), n.Time.Sub(r.Time).Seconds()
		residuals = append(residuals, math.Abs(r.Value-(p.Value*b+n.Value*a)/(a+b)))
		x := min(math.Abs(r.Value-p.Value), math.Abs(r.Value-n.Value))
		if (r.Value-p.Value)*(r.Value-n.Value) > 0 && x > peakShare*math.Abs(n.Value-p.Value) {
			peaks = append(peaks, x)
		}
	}
	h.Avg = sum / float64(len(rows))
	h.Noise, h.Step = quantile(residuals, 0.5), quantile(steps, 0.5)
	n := 0
	for _, x := range peaks {
		if x > peakNoise*max(h.Noise, h.Step) {
			n++
		}
	}
	h.Spikes = min(n, peaksKept)
	h.Timed = len(late)
	h.Clock, h.Spread = quantile(late, 0.5), quantile(late, 0.9)-quantile(late, 0.1)
	return h
}

// quantile sorts x and interpolates like percentile_cont. 0 without values.
func quantile(x []float64, q float64) float64 {
	if len(x) == 0 {
		return 0
	}
	slices.Sort(x)
	at := q * float64(len(x)-1)
	i := int(at)
	if i+1 >= len(x) {
		return x[i]
	}
	return x[i] + (at-float64(i))*(x[i+1]-x[i])
}
