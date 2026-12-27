// Package score compares what the analytics did with the answers of a
// scenario.
package score

import (
	"alarm-analytics/internal/correlator"
	"alarm-analytics/internal/scada"
	"alarm-analytics/internal/sim"
)

// Incidents is the score of the correlator. Scores of several runs add up.
type Incidents struct {
	Runs, Alarms        int
	Trips               int // trips with enough alarms to make an incident
	Missed              int // trips without an incident
	Fragments           int // incidents beyond the first of a trip
	False               int // incidents without any trip alarm
	Merged              int // trips of different stations in one incident
	PairsIn, PairsRight int // pairs in one incident, and those that belong together
	PairsTrue, PairsHit int // pairs that belong together, and those in one incident
	// The same for the pairs in one station: all that groups can join.
	StationTrue, StationHit int
	Hidden                  int // trips whose own protection and breakers raised no alarm
	Causes                  int // trips with a cause to find
	Top1, Top3              int
	High, HighWrong         int
	LargestTrip             int
	Incidents, Warned       int // all, and those that warn of unrelated alarms
}

func pairs(n int) int { return n * (n - 1) / 2 }

// Add accumulates another score.
func (s *Incidents) Add(o Incidents) {
	s.Runs += o.Runs
	s.Alarms += o.Alarms
	s.Trips += o.Trips
	s.Missed += o.Missed
	s.Fragments += o.Fragments
	s.False += o.False
	s.Merged += o.Merged
	s.PairsIn += o.PairsIn
	s.PairsRight += o.PairsRight
	s.PairsTrue += o.PairsTrue
	s.PairsHit += o.PairsHit
	s.StationTrue += o.StationTrue
	s.StationHit += o.StationHit
	s.Hidden += o.Hidden
	s.Causes += o.Causes
	s.Top1 += o.Top1
	s.Top3 += o.Top3
	s.Incidents += o.Incidents
	s.Warned += o.Warned
	s.High += o.High
	s.HighWrong += o.HighWrong
	s.LargestTrip = max(s.LargestTrip, o.LargestTrip)
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 1
	}
	return float64(a) / float64(b)
}

// Precision is the share of the pairs in one incident that belong together.
func (s Incidents) Precision() float64 { return ratio(s.PairsRight, s.PairsIn) }

// Recall is the share of the pairs that belong together and are in one incident.
func (s Incidents) Recall() float64 { return ratio(s.PairsHit, s.PairsTrue) }

// StationRecall is Recall for the pairs of one station.
func (s Incidents) StationRecall() float64 { return ratio(s.StationHit, s.StationTrue) }

// Top3Rate is the share of the trips whose cause is among the three shown.
func (s Incidents) Top3Rate() float64 { return ratio(s.Top3, s.Causes) }

// Top1Rate is the share of the trips whose first cause is right.
func (s Incidents) Top1Rate() float64 { return ratio(s.Top1, s.Causes) }

// ScoreIncidents compares the incidents of a run with its answers.
func ScoreIncidents(sc *sim.Scenario, alarms []scada.Alarm, incidents []correlator.Incident, openAt int) Incidents {
	s := Incidents{Runs: 1, Alarms: len(alarms)}
	label := func(a scada.Alarm) int { return sc.Answer.Labels[a.Ref] }

	type at struct {
		trip     int
		station  string
		incident int
	}
	local := map[at]int{}  // incident 0 holds the total
	total := map[int]int{} // alarms by trip
	points := map[int]map[int]bool{}
	incidentOf := map[int]int{} // alarm ID -> index + 1
	for i, in := range incidents {
		s.Incidents++
		if in.Flood {
			s.Warned++
		}
		for _, id := range in.Alarms {
			incidentOf[id] = i + 1
		}
	}
	in := make([]map[int]int, len(incidents))    // incident -> trip -> alarms
	noise := make([]map[int]int, len(incidents)) // incident -> point -> unrelated alarms
	for i := range in {
		in[i], noise[i] = map[int]int{}, map[int]int{}
	}
	for _, a := range alarms {
		l := label(a)
		if l > 0 {
			total[l]++
			if points[l] == nil {
				points[l] = map[int]bool{}
			}
			points[l][a.Point] = true
		}
		if l > 0 {
			local[at{l, sc.Site.Points[a.Point].Group1, 0}]++
		}
		if i := incidentOf[a.ID]; i > 0 {
			if l > 0 {
				local[at{l, sc.Site.Points[a.Point].Group1, i}]++
				in[i-1][l]++
			} else {
				noise[i-1][a.Point]++
			}
		}
	}
	stations := map[int]map[string]bool{}
	for _, t := range sc.Answer.Trips {
		stations[t.ID] = map[string]bool{}
		for _, st := range t.Stations {
			stations[t.ID][st] = true
		}
	}
	for i := range incidents {
		n := 0
		for _, c := range in[i] {
			n += c
			s.PairsRight += pairs(c)
		}
		for _, c := range noise[i] { // the same point again
			n += c
			s.PairsRight += pairs(c)
		}
		s.PairsIn += pairs(n)
		if len(in[i]) == 0 {
			s.False++
		}
		// trips of different stations joined by more than a stray alarm
		for x, cx := range in[i] {
			for y, cy := range in[i] {
				if x < y && cx >= 3 && cy >= 3 && !overlap(stations[x], stations[y]) {
					s.Merged++
				}
			}
		}
	}
	for _, t := range sc.Answer.Trips {
		s.LargestTrip = max(s.LargestTrip, total[t.ID])
		if len(points[t.ID]) < openAt {
			continue // too small for an incident: its alarms stay as rows
		}
		s.Trips++
		s.PairsTrue += pairs(total[t.ID])
		for k, n := range local {
			if k.trip == t.ID && k.incident == 0 {
				s.StationTrue += pairs(n)
			} else if k.trip == t.ID {
				s.StationHit += pairs(n)
			}
		}
		main, most, parts := -1, 0, 0
		for i := range incidents {
			c := in[i][t.ID]
			s.PairsHit += pairs(c)
			if c >= 3 {
				parts++
			}
			if c > most {
				main, most = i, c
			}
		}
		if main < 0 {
			s.Missed++
		}
		s.Fragments += max(parts-1, 0)
		if t.Burst {
			continue
		}
		right := map[int]bool{}
		visible := false
		for _, id := range t.Causes {
			right[id] = true
			visible = visible || points[t.ID][id]
		}
		if !visible {
			s.Hidden++
			continue
		}
		s.Causes++
		if main < 0 {
			continue
		}
		found := false
		for k, c := range incidents[main].Causes {
			ok := right[c.Point]
			if ok && k == 0 {
				s.Top1++
			}
			found = found || ok
			if c.Confidence == "high" {
				s.High++
				if !ok {
					s.HighWrong++
				}
			}
		}
		if found {
			s.Top3++
		}
	}
	return s
}

func overlap(a, b map[string]bool) bool {
	for k := range a {
		if b[k] {
			return true
		}
	}
	return false
}
