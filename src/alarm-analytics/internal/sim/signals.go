package sim

import (
	"fmt"
	"math"
	"math/rand/v2"
	"time"
)

// Signal faults of section 11.3 of the plan.
const (
	SignalClean  = "clean"
	SignalNoise  = "noise"  // the deviation grows
	SignalSpikes = "spikes" // single wrong samples
	SignalClock  = "clock"  // the device clock is wrong
	SignalDrift  = "drift"  // a slow offset
)

// SignalAnswer is the truth of a simulated analog history.
type SignalAnswer struct {
	Tag string `json:"tag"`
	// Reference measures the same quantity at another place.
	Reference string    `json:"reference"`
	Fault     string    `json:"fault"`
	Start     time.Time `json:"start,omitzero"`
	// Size is, by fault: times the normal noise, spikes per day, seconds of
	// clock error, or the final offset as a share of the usual value.
	Size float64 `json:"size,omitempty"`
	// Off tells that the equipment is out of service for some days. The
	// signal is then constant for a good reason: a trap, not a fault.
	Off bool `json:"off,omitempty"`
	// Trap is another normal behaviour that can look like a fault.
	Trap string `json:"trap,omitempty"`
}

// Traps, only in the pairs without a fault.
const (
	TrapWeather   = "weather"   // much more noise by day, on some days
	TrapGusts     = "gusts"     // the same day and night, for one to three days
	TrapStarts    = "starts"    // single high values, always some a day
	TrapPulses    = "pulses"    // zero, with pulses of one sample
	TrapReconnect = "reconnect" // after a link loss the values arrive late, for hours
	TrapNew       = "new"       // in service only after half of the time
)

// SignalRow is a row of hist.
type SignalRow struct {
	Tag    string
	Time   time.Time
	Value  float64
	Source time.Time
}

// Signals generates pairs of analog histories that measure the same
// quantity, as a driver with a deadband records them: a daily and weekly
// load curve, steps, rounding, and noise. Half of the pairs have a fault in
// their first signal, which starts after half of the time. Most of the others
// have a trap. emit gets the rows of one signal after another.
func Signals(seed uint64, pairs int, start time.Time, days int, emit func(SignalRow) error) ([]SignalAnswer, error) {
	var out []SignalAnswer
	for k := range pairs {
		a, err := SignalPair(seed, k, start, days, emit)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// SignalPair generates one pair of Signals.
func SignalPair(seed uint64, k int, start time.Time, days int, emit func(SignalRow) error) (SignalAnswer, error) {
	const step = time.Minute
	n := days * 24 * 60
	traps := []string{"", TrapWeather, TrapPulses, TrapReconnect, TrapNew, TrapGusts, TrapStarts}
	faults := []string{SignalNoise, SignalSpikes, SignalClock, SignalDrift}
	rng := rand.New(rand.NewPCG(seed, uint64(k)))
	base := []float64{13.8, 69, 230, 50, 400}[rng.IntN(5)]
	daily, noise := 0.02+0.3*rng.Float64(), 0.001+0.002*rng.Float64()
	phase := rng.Float64() * 2 * math.Pi
	a := SignalAnswer{Tag: fmt.Sprintf("SIG%04dA", k), Reference: fmt.Sprintf("SIG%04dB", k), Fault: SignalClean, Off: k%5 == 4}
	if k%2 == 1 {
		a.Fault = faults[k/2%len(faults)]
		a.Start = start.Add(time.Duration(float64(days)*(0.5+0.3*rng.Float64())*24) * time.Hour)
		switch a.Fault {
		case SignalNoise:
			a.Size = 4 + 6*rng.Float64()
		case SignalSpikes:
			a.Size = 5 + 20*rng.Float64()
		case SignalClock:
			a.Size = 30 + 600*rng.Float64()
		case SignalDrift:
			a.Size = 0.01 + 0.03*rng.Float64()
		}
	}
	if a.Fault == SignalClean {
		a.Trap = traps[k/2%len(traps)]
	}
	offFrom, offTo := -1, -1
	if a.Off {
		offFrom = n/10 + rng.IntN(n/10+1)
		offTo = offFrom + n/20
	}
	// the quantity, the same for both signals
	truth := make([]float64, n)
	level := 0.0
	for i := range truth {
		at := start.Add(time.Duration(i) * step)
		if rng.Float64() < 4.0/(24*60) { // a load is switched
			level += (rng.Float64() - 0.5) * daily / 2
			level *= 0.8
		}
		week := 1.0
		if d := at.Weekday(); d == time.Saturday || d == time.Sunday {
			week = 0.8
		}
		hour := float64(at.Hour()) + float64(at.Minute())/60
		truth[i] = base * (1 + week*daily*math.Sin(hour/24*2*math.Pi+phase) + level)
		if i >= offFrom && i < offTo {
			truth[i] = 0
		}
	}
	stormy := make([]float64, days+3) // times the noise, by day
	delay := make([]time.Duration, n) // of the arrival
	switch a.Trap {
	case TrapWeather:
		for d := range stormy {
			stormy[d] = 1 + 0.5*rng.Float64()
			if rng.Float64() < 0.25 {
				stormy[d] = 4 + 6*rng.Float64()
			}
		}
	case TrapGusts:
		for d := 0; d < days; d++ {
			stormy[d] = 1 + 0.5*rng.Float64()
			if rng.Float64() < 0.1 {
				for end := min(d+1+rng.IntN(3), days); d < end; d++ {
					stormy[d] = 4 + 6*rng.Float64()
				}
				d--
			}
		}
	case TrapStarts:
		for i := range truth {
			if rng.Float64() < 9.0/(24*60) {
				truth[i] *= 1.5 + rng.Float64()
			}
		}
	case TrapPulses:
		for i := range truth {
			truth[i] = 0
			if rng.Float64() < 20.0/(24*60) {
				truth[i] = base
			}
		}
	case TrapReconnect:
		for i := rng.IntN(2 * 24 * 60); i < n; i += 24*60 + rng.IntN(4*24*60) {
			out, sent := 60+rng.IntN(5*60), 120+rng.IntN(3*60) // minutes lost, and until all is sent
			for k := i; k < min(i+out+sent, n); k++ {
				at := i + out + (k-i)*sent/(out+sent)
				delay[k] = time.Duration(at-k)*step + time.Duration(k%50)*time.Second
			}
			i += out + sent
		}
	case TrapNew:
		for i := range n / 2 {
			truth[i] = 0
		}
	}
	end := start.Add(time.Duration(n) * step)
	for side := range 2 {
		tag, faulty := a.Reference, false
		if side == 0 {
			tag, faulty = a.Tag, a.Fault != SignalClean
		}
		last, have := 0.0, false
		taken := map[int64]bool{} // hist has one row per millisecond
		for i := range truth {
			at := start.Add(time.Duration(i) * step)
			v, dev, clock := truth[i], base*noise, 0.0
			if faulty && !at.Before(a.Start) && v != 0 {
				switch a.Fault {
				case SignalNoise:
					dev *= a.Size
				case SignalSpikes:
					if rng.Float64() < a.Size/(24*60) {
						v *= 1.3 + rng.Float64()
					}
				case SignalDrift:
					v += base * a.Size * float64(at.Sub(a.Start)) / float64(end.Sub(a.Start))
				}
			}
			if faulty && !at.Before(a.Start) && a.Fault == SignalClock {
				clock = a.Size
			}
			if h := at.Hour(); a.Trap == TrapWeather && h >= 6 && h < 18 || a.Trap == TrapGusts {
				dev *= stormy[i/(24*60)]
			}
			if v != 0 {
				v += rng.NormFloat64() * dev
			}
			v = math.Round(v/base*2000) / 2000 * base // resolution of the transducer
			if have && math.Abs(v-last) < base*0.001 && i%60 != 0 {
				continue // deadband, with a record every hour
			}
			last, have = v, true
			arrive := at.Add(time.Duration(rng.IntN(2000)) * time.Millisecond)
			arrive = arrive.Add(max(delay[i], 0))
			for taken[arrive.UnixMilli()] {
				arrive = arrive.Add(time.Millisecond)
			}
			taken[arrive.UnixMilli()] = true
			err := emit(SignalRow{Tag: tag, Time: arrive, Value: v, Source: at.Add(time.Duration(clock * float64(time.Second)))})
			if err != nil {
				return a, err
			}
		}
	}
	return a, nil
}
