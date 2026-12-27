/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */
package health

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

// series makes days around usual with some noise, plus an offset from a day.
func series(seed uint64, days, from int, offset float64) []Day {
	r := rand.New(rand.NewPCG(seed, 1))
	var out []Day
	for i := range days {
		d := Day{At: day0.AddDate(0, 0, i), Value: 3 + 0.2*r.NormFloat64()}
		if i >= from {
			d.Value += offset
		}
		out = append(out, d)
	}
	return out
}

func TestJudgeOne(t *testing.T) {
	cfg := DefaultDrift()
	end := func(days []Day) time.Time { return days[len(days)-1].At.AddDate(0, 0, 1) }
	for name, c := range map[string]struct {
		days []Day
		want Result
	}{
		"steady":            {series(1, 40, 99, 0), Good},
		"offset":            {series(2, 40, 30, 3), Bad},
		"offset below zero": {series(3, 40, 30, -3), Bad},
		"small offset":      {series(4, 40, 30, 0.5), Good},
		"one day":           {append(series(5, 39, 99, 0), Day{day0.AddDate(0, 0, 39), 30}), Good},
		"short history":     {series(6, 10, 5, 9), Unknown},
		"nothing":           {nil, Unknown},
	} {
		now := day0.AddDate(0, 0, 40)
		if len(c.days) > 0 {
			now = end(c.days)
		}
		if m := cfg.JudgeOne(Reference{Tolerance: 0.1, Days: c.days}, nil, now); m.Result != c.want {
			t.Errorf("%s: %+v, want %v", name, m, c.want)
		}
	}

	// what is found stays until it ends
	days := series(7, 40, 30, 3)
	m := cfg.JudgeOne(Reference{Tolerance: 0.1, Days: days}, nil, end(days))
	if since := m.Since.Sub(day0).Hours() / 24; since < 29 || since > 31 || math.Abs(m.Value-m.Usual-3) > 0.5 {
		t.Fatalf("%+v", m)
	}
	known := m.Found
	for i := range 40 { // much longer than the baseline
		days = append(days, Day{day0.AddDate(0, 0, 40+i), 6})
	}
	if m := cfg.JudgeOne(Reference{Tolerance: 0.1, Days: days[25:]}, &known, end(days)); m.Result != Bad || m.Usual != known.Usual {
		t.Errorf("after a long time: %+v", m)
	}
	for i := range 3 {
		days = append(days, Day{day0.AddDate(0, 0, 80+i), 3})
	}
	if m := cfg.JudgeOne(Reference{Tolerance: 0.1, Days: days}, &known, end(days)); m.Result != Good {
		t.Errorf("repaired: %+v", m)
	}
	r := Reference{Tolerance: 0.1, Days: series(7, 40, 30, 3)}
	if m := cfg.JudgeOne(r, &known, day0.AddDate(0, 0, 44)); m.Result != Unknown {
		t.Errorf("four days without values: %+v", m)
	}
	if m := cfg.JudgeOne(r, &known, day0.AddDate(0, 0, 50)); m.Result != Good {
		t.Errorf("no values any more: %+v", m)
	}
}

func TestJudgeTogether(t *testing.T) {
	cfg, now := DefaultDrift(), day0.AddDate(0, 0, 40)
	ref := func(item, part, station, quantity string, offset float64) Reference {
		return Reference{Item: item, Part: part, Stations: []string{station}, Quantity: quantity, Tolerance: 0.1,
			Days: series(uint64(len(item))+uint64(item[0]), 40, 30, offset)}
	}
	found := func(known map[string]Found, refs ...Reference) string {
		var out []string
		for i, m := range cfg.Judge(refs, known, now) {
			if m.Result == Bad {
				out = append(out, refs[i].Item)
			}
		}
		return strings.Join(out, " ")
	}
	if got := found(nil, ref("a", "L1|P", "S1", "P", 3), ref("b", "L1|P", "S1", "P", -5), ref("c", "L2|P", "S1", "P", 0),
		ref("d", "L3|Q", "S1", "Q", 3), ref("e", "L4|P", "S2", "P", 3)); got != "b d e" {
		t.Errorf("found %q: one of a part, and the strongest of a station", got)
	}
	if got := found(map[string]Found{"a": {Kind: Drift, Since: day0.AddDate(0, 0, 30), Usual: 3}},
		ref("a", "L1|P", "S1", "P", 3), ref("b", "L1|P", "S1", "P", -5)); got != "a" {
		t.Errorf("found %q, want the known one to stay", got)
	}
	var all []Reference
	for i := range 6 {
		all = append(all, ref(string(rune('a'+i)), "", string(rune('a'+i)), "", 3))
	}
	if got := found(nil, all...); got != "" {
		t.Errorf("found %q, want nothing: all moved together", got)
	}
	if got := found(nil, all[:5]...); got != "a b c d e" {
		t.Errorf("found %q", got)
	}
}

func TestReadResiduals(t *testing.T) {
	x, err := ReadResiduals(strings.NewReader(`{"snapshotTime":"2026-09-01 10:20:30.123456+00:00","measurements":[
		{"tag":"A","element":"L1","quantity":"P","measured":12,"estimated":10,"sigma":2},
		{"tag":"B","element":"L1","quantity":"P","measured":12,"estimated":null,"sigma":2},
		{"tag":"C","element":"L1","quantity":"P","measured":12,"estimated":10,"sigma":2,"substituted":true},
		{"tag":"","element":"L1","quantity":"P","measured":12,"estimated":10,"sigma":2}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if s := x.Samples(); len(s) != 1 || s[0] != (Sample{"A", "L1|P", "P", 2, 1}) || x.At.UTC().Hour() != 10 {
		t.Errorf("%v %+v", x.At, s)
	}
	if _, err := ReadResiduals(strings.NewReader(`{"snapshotTime":"yesterday"}`)); err == nil {
		t.Error("a wrong time is taken")
	}
}
