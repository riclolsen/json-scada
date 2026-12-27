package health

import (
	"math"
	"slices"
	"time"
)

// Kind of a finding. Part of the contract of sensorFindings.
type Kind string

// Kinds of findings.
const (
	Noise  Kind = "noise"
	Spikes Kind = "spikes"
	Clock  Kind = "clock"
	Drift  Kind = "drift" // against a reference, see drift.go
)

// Kinds lists those that a signal shows alone.
var Kinds = []Kind{Noise, Spikes, Clock}

// Config holds the thresholds of section 8.2 of the plan.
type Config struct {
	BaselineDays int // history a point is compared with
	MinDays      int // days with values that it needs
	NoiseRatio   float64
	// NoiseHigh is how far above the noisiest tenth of its usual hours the
	// noise must be: some signals are noisy on some days.
	NoiseHigh float64
	// NoiseShare of the known hours of a day must be noisy, and NoiseHours of
	// them known: bad weather passes, a bad sensor stays.
	NoiseShare float64
	NoiseHours int
	// PeerShare of noisy hours in another point of the same equipment tells
	// that the process got noisy, not the sensor.
	PeerShare  float64
	Margin     float64 // share by which the range of the levels is made wider
	SpikesDay  int     // more than this a day
	SpikeRatio float64 // and more than this times the usual
	ClockLimit float64 // seconds
	// ClockSpread is the width of the delays, in seconds or as a share of the
	// offset, from which they are not of a wrong clock but of late data.
	ClockSpread, ClockShare float64
	ClockHours              int
	Calm                    time.Duration // without the fault until a finding ends
}

// Default is the starting configuration.
func Default() Config {
	return Config{BaselineDays: 28, MinDays: 14, NoiseRatio: 4, NoiseHigh: 1.5, NoiseShare: 0.75, NoiseHours: 12, PeerShare: 0.4, Margin: 0.2,
		SpikesDay: 5, SpikeRatio: 3, ClockLimit: 2, ClockSpread: 2, ClockShare: 0.1, ClockHours: 2, Calm: 24 * time.Hour}
}

// level is a usual value and a high one that is still usual.
type level struct{ usual, high float64 }

const (
	bands     = 20 // parts of the range of a signal
	bandHours = 24 // hours near a level that make it known
)

// Baseline is what is usual for a point.
type Baseline struct {
	Days     int // with values
	low, top float64
	hour     [24]level    // noise, by hour of the day
	band     [bands]level // noise, by the level of the signal
	known    [bands]bool
	spikes   level // a day
	fixed    bool  // see Remembered
}

// Remembered is the baseline of a point whose fault is older than its history:
// what was usual when the fault was found.
func (c Config) Remembered(noise, spikes float64) Baseline {
	b := Baseline{Days: c.MinDays, fixed: true, spikes: level{spikes, spikes}}
	b.band[0] = level{noise, noise}
	return b
}

// at is the band of a level, -1 outside the range.
func (b *Baseline) at(avg float64) int {
	if avg < b.low || avg > b.top {
		return -1
	}
	if b.top == b.low {
		return 0
	}
	return min(int(bands*(avg-b.low)/(b.top-b.low)), bands-1)
}

// noise is what is usual for an hour. Equipment in a state that is new to it
// has nothing to compare with.
func (b *Baseline) noise(h Hour) (level, bool) {
	if b.fixed {
		return b.band[0], b.band[0].usual > 0
	}
	i := b.at(h.Avg)
	if i < 0 || !b.known[i] {
		return level{}, false
	}
	x, y := b.hour[h.At.UTC().Hour()], b.band[i]
	return level{max(x.usual, y.usual), max(x.high, y.high)}, true
}

// NewBaseline makes the baseline from the hours of a point, by time. Give it
// only hours before a fault that is already known.
func (c Config) NewBaseline(hours []Hour) Baseline {
	b := Baseline{}
	if len(hours) == 0 {
		return b
	}
	b.low, b.top = hours[0].Avg, hours[0].Avg
	var steps, days []float64
	day, spikes := hours[0].At.Unix()/86400, 0
	for _, h := range hours {
		b.low, b.top = min(b.low, h.Avg), max(b.top, h.Avg)
		if h.Step > 0 {
			steps = append(steps, h.Step)
		}
		if d := h.At.Unix() / 86400; d != day {
			days = append(days, float64(spikes))
			day, spikes = d, 0
		}
		spikes += h.Spikes
	}
	days = append(days, float64(spikes))
	b.Days = len(days)
	b.spikes = level{quantile(days, 0.5), quantile(days, 0.9)}
	margin := c.Margin * max(b.top-b.low, 0.1*max(math.Abs(b.top), math.Abs(b.low)))
	b.low, b.top = b.low-margin, b.top+margin

	// A signal that seldom changes shows no noise: it is below the deadband,
	// which the changes tell.
	step := quantile(steps, 0.5) / 2
	var byHour [24][]float64
	var byBand [bands][]float64
	for _, h := range hours {
		x := step
		if h.Samples >= minSamples {
			x = max(h.Noise, step)
		}
		for _, k := range []int{23, 0, 1} { // also the hours beside it
			at := (h.At.UTC().Hour() + k) % 24
			byHour[at] = append(byHour[at], x)
		}
		i := b.at(h.Avg)
		for k := max(i-1, 0); k <= min(i+1, bands-1); k++ {
			byBand[k] = append(byBand[k], x)
		}
	}
	for i, x := range byHour {
		b.hour[i] = level{quantile(x, 0.5), quantile(x, 0.9)}
	}
	for i, x := range byBand {
		b.band[i], b.known[i] = level{quantile(x, 0.5), quantile(x, 0.9)}, len(x) >= bandHours
	}
	return b
}

// Found is a fault of a point.
type Found struct {
	Kind  Kind
	Since time.Time
	// Value is the noise, the spikes in the last day, or the seconds that the
	// clock of the device is behind. Usual is the same before the fault.
	Value, Usual float64
}

// Result is the judgement of one kind.
type Result int

// Results. Unknown changes nothing: there are not enough values.
const (
	Unknown Result = iota
	Good
	Bad
)

// Verdict is the judgement of a point.
type Verdict struct {
	Noise, Spikes, Clock Result
	Found                []Found
	noisy                float64 // share of the known hours of the last day
}

// Of is the result of a kind.
func (v Verdict) Of(k Kind) Result {
	switch k {
	case Noise:
		return v.Noise
	case Spikes:
		return v.Spikes
	}
	return v.Clock
}

// Compare takes back the new noise findings of the points that got noisy
// together with another one of their equipment. places tells the equipment of
// each point, "" when not known, and known the points whose noise was already
// found: those say nothing about another one.
func (c Config) Compare(verdicts []Verdict, places []string, known []bool) {
	noisy := map[string]int{}
	for i, v := range verdicts {
		if places[i] != "" && v.noisy >= c.PeerShare && !known[i] {
			noisy[places[i]]++
		}
	}
	for i := range verdicts {
		if v := &verdicts[i]; v.Noise == Bad && noisy[places[i]] > 1 {
			v.Noise = Unknown
			v.Found = slices.DeleteFunc(v.Found, func(f Found) bool { return f.Kind == Noise })
		}
	}
}

// Judge judges the last hours of a point, by time, up to now, the end of the
// last complete hour. It needs the hours of 2 days.
func (c Config) Judge(b Baseline, hours []Hour, now time.Time) (v Verdict) {
	last := func(d time.Duration) []Hour {
		i := len(hours)
		for i > 0 && !hours[i-1].At.Before(now.Add(-d)) {
			i--
		}
		return hours[i:]
	}
	inRow := func(n int, bad func(Hour) bool) []Hour {
		x := last(time.Duration(n) * time.Hour)
		if len(x) < n {
			return nil
		}
		for _, h := range x {
			if !bad(h) {
				return nil
			}
		}
		return x
	}
	calm := func(known, bad func(Hour) bool) Result {
		n := 0
		for _, h := range last(c.Calm) {
			if !known(h) {
				continue
			}
			if bad(h) {
				return Unknown
			}
			n++
		}
		if n < 3 {
			return Unknown
		}
		return Good
	}

	if b.Days >= c.MinDays {
		known := func(h Hour) bool {
			_, ok := b.noise(h)
			return ok && h.Samples >= minSamples
		}
		noisy := func(h Hour) bool {
			n, _ := b.noise(h)
			return known(h) && h.Noise > c.NoiseRatio*n.usual && h.Noise > c.NoiseHigh*n.high
		}
		day := last(24 * time.Hour)
		all, bad := 0, []Hour(nil)
		for _, h := range day {
			if known(h) {
				all++
				if noisy(h) {
					bad = append(bad, h)
				}
			}
		}
		if all >= c.NoiseHours {
			v.noisy = float64(len(bad)) / float64(all)
		}
		if all >= c.NoiseHours && float64(len(bad)) >= c.NoiseShare*float64(all) {
			h := bad[len(bad)-1]
			v.Noise = Bad
			n, _ := b.noise(h)
			v.Found = append(v.Found, Found{Noise, bad[0].At, h.Noise, n.usual})
		} else {
			v.Noise = calm(known, noisy)
		}

		n, since := 0, time.Time{}
		for _, h := range day {
			if h.Spikes > 0 && since.IsZero() {
				since = h.At
			}
			n += h.Spikes
		}
		if n > c.SpikesDay && float64(n) > c.SpikeRatio*b.spikes.high {
			v.Spikes = Bad
			v.Found = append(v.Found, Found{Spikes, since, float64(n), b.spikes.usual})
		} else if len(day) >= 3 {
			v.Spikes = Good
			for _, h := range last(48 * time.Hour) {
				if h.At.Before(now.Add(-24 * time.Hour)) {
					n += h.Spikes
				}
			}
			if n > c.SpikesDay {
				v.Spikes = Unknown
			}
		}
	}

	timed := func(h Hour) bool { return h.Timed >= 3 }
	wrong := func(h Hour) bool {
		return timed(h) && math.Abs(h.Clock) > c.ClockLimit && h.Spread <= c.allowed(h.Clock)
	}
	if x := inRow(c.ClockHours, wrong); x != nil && math.Abs(x[0].Clock-x[len(x)-1].Clock) <= c.allowed(x[0].Clock) {
		v.Clock = Bad
		v.Found = append(v.Found, Found{Clock, x[0].At, x[len(x)-1].Clock, 0})
	} else if g := inRow(c.ClockHours, func(h Hour) bool { return timed(h) && math.Abs(h.Clock) <= c.ClockLimit }); g != nil {
		v.Clock = Good
	}
	return v
}

func (c Config) allowed(offset float64) float64 {
	return max(c.ClockSpread, c.ClockShare*math.Abs(offset))
}
