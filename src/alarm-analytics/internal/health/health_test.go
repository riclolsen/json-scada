package health

import (
	"math"
	"testing"
	"time"
)

var day0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func TestSummarize(t *testing.T) {
	var rows []Row
	for i := range 60 { // a ramp with one spike and one step
		v := 100 + float64(i)
		if i == 20 {
			v += 500
		}
		if i >= 40 {
			v += 300
		}
		at := day0.Add(time.Duration(i) * time.Minute)
		rows = append(rows, Row{Time: at, Value: v, Source: at.Add(-30 * time.Second)})
	}
	h := Summarize(day0, rows)
	if h.Noise > 1e-9 || h.Step != 1 || h.Spikes != 1 || h.Clock != 30 || h.Spread != 0 || h.Timed != 60 {
		t.Fatalf("%+v", h)
	}
	if h := Summarize(day0, rows[:1]); h.Samples != 1 || h.Noise != 0 {
		t.Fatalf("%+v", h)
	}
}

// history makes steady hours, and change alters them.
func history(days int, change func(i int, h *Hour)) []Hour {
	var out []Hour
	for i := range days * 24 {
		h := Hour{At: day0.Add(time.Duration(i) * time.Hour), Samples: 60, Avg: 100 + 10*math.Sin(float64(i)), Noise: 1, Step: 1.5, Timed: 60, Clock: 0.5}
		if change != nil {
			change(i, &h)
		}
		out = append(out, h)
	}
	return out
}

func kinds(changes []Change) (out []string) {
	for _, c := range changes {
		s := string(c.Kind)
		if c.Ended {
			s = "-" + s
		}
		out = append(out, s)
	}
	return out
}

func TestFindings(t *testing.T) {
	from, to := 20*24, 25*24
	in := func(i int) bool { return i >= from && i < to }
	for name, c := range map[string]struct {
		change func(int, *Hour)
		want   []string
	}{
		"steady":              {nil, nil},
		"noise":               {func(i int, h *Hour) { h.Noise = pick(in(i), 6, 1) }, []string{"noise", "-noise"}},
		"noise for ten hours": {func(i int, h *Hour) { h.Noise = pick(i >= from && i < from+10, 9, 1) }, nil},
		"noise at another duty": {func(i int, h *Hour) {
			if in(i) {
				h.Noise, h.Avg = 6, 400
			}
		}, nil},
		"new in service": {func(i int, h *Hour) {
			if i < from {
				h.Avg, h.Noise, h.Step = 0, 0, 0
			}
		}, nil},
		"spikes":          {func(i int, h *Hour) { h.Spikes = int(pick(in(i) && i%3 == 0, 1, 0)) }, []string{"spikes", "-spikes"}},
		"always peaks":    {func(i int, h *Hour) { h.Spikes = int(pick(i%2 == 0, 1, 0)) }, nil},
		"clock":           {func(i int, h *Hour) { h.Clock = pick(in(i), -60, 0.5) }, []string{"clock", "-clock"}},
		"late data":       {func(i int, h *Hour) { h.Clock = pick(in(i), 600, 0.5); h.Spread = pick(in(i), 300, 0) }, nil},
		"no source times": {func(i int, h *Hour) { h.Timed, h.Clock = 0, 0 }, nil},
	} {
		tr := Tracker{Config: Default()}
		var got []Change
		for _, h := range history(30, c.change) {
			got = append(got, tr.Add(h)...)
		}
		if k := kinds(got); len(k) != len(c.want) || len(k) > 0 && (k[0] != c.want[0] || k[1] != c.want[1]) {
			t.Errorf("%s: %v, want %v", name, k, c.want)
		}
	}
}

func pick(yes bool, a, b float64) float64 {
	if yes {
		return a
	}
	return b
}

func TestEquipmentThatGetsNoisy(t *testing.T) {
	noisy := func(from int) []Hour {
		return history(30, func(i int, h *Hour) { h.Noise = pick(i >= from, 8, 1) })
	}
	run := func(a, b []Hour) (out []Change) {
		tr := Tracker{Config: Default()}
		for i := range a {
			out = append(out, tr.Add(a[i], b[i])...)
		}
		return out
	}
	if got := run(noisy(20*24), noisy(20*24+2)); len(got) != 0 {
		t.Errorf("both points of an equipment: %+v", got)
	}
	if got := run(noisy(20*24), noisy(23*24)); len(got) != 2 {
		t.Errorf("a second sensor, three days later: %+v, want both", got)
	}
}

// A finding stays while its fault does, also when that is longer than the
// history: the fault does not become usual.
func TestLongFaultDoesNotBecomeUsual(t *testing.T) {
	tr := Tracker{Config: Default()}
	var got []Change
	for _, h := range history(120, func(i int, h *Hour) { h.Noise = pick(i >= 20*24, 6, 1) }) {
		got = append(got, tr.Add(h)...)
	}
	if len(got) != 1 {
		t.Fatalf("%v, want one finding without an end", kinds(got))
	}
	// the history before the fault is deleted, and then the sensor repaired
	c, open := Default(), map[Kind]Found{Noise: got[0].Found}
	for noise, want := range map[float64]Result{6: Bad, 1: Good} {
		hours := history(120, func(i int, h *Hour) { h.Noise = noise })[60*24:]
		now := hours[len(hours)-1].At.Add(time.Hour)
		if v := c.Judge(c.BaselineOf(hours, open, now), hours, now); v.Noise != want {
			t.Errorf("noise %g long after: %v, want %v", noise, v.Noise, want)
		}
	}
}
