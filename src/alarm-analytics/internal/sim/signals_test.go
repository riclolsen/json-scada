package sim

import (
	"math"
	"testing"
	"time"
)

func TestSignals(t *testing.T) {
	start := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	const days = 20
	run := func() (map[string]map[int64]float64, []SignalAnswer, int) {
		rows, n := map[string]map[int64]float64{}, 0
		ans, err := Signals(3, 10, start, days, func(r SignalRow) error {
			if rows[r.Tag] == nil {
				rows[r.Tag] = map[int64]float64{}
			}
			rows[r.Tag][int64(r.Time.Sub(start)/time.Minute)] = r.Value
			n++
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return rows, ans, n
	}
	rows, ans, n := run()
	if _, _, again := run(); again != n {
		t.Fatalf("not repeatable: %d and %d rows", n, again)
	}
	seen := map[string]bool{}
	for _, a := range ans {
		seen[a.Fault] = true
		// the mean difference of the pair in the last day
		sum, count, usual := 0.0, 0, 0.0
		for m, v := range rows[a.Tag] {
			if r, ok := rows[a.Reference][m]; ok && m >= (days-1)*24*60 {
				sum, usual, count = sum+v-r, usual+r, count+1
			}
		}
		d := math.Abs(sum / usual)
		if a.Fault == SignalDrift && d < a.Size/3 {
			t.Errorf("%s: offset %.4f at the end, want about %.4f", a.Tag, d, a.Size)
		}
		if a.Fault == SignalClean && d > 0.003 {
			t.Errorf("%s: a clean pair differs by %.4f", a.Tag, d)
		}
	}
	if len(seen) != 5 {
		t.Errorf("faults %v, want all five kinds", seen)
	}
}
