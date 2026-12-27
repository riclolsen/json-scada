package main

import (
	"flag"
	"fmt"
	"math"
	"math/rand/v2"
	"sync"
	"time"

	"alarm-analytics/internal/correlator"
	"alarm-analytics/internal/pipeline"
	"alarm-analytics/internal/scada"
	"alarm-analytics/internal/score"
	"alarm-analytics/internal/sim"
)

// knob is a parameter to tune.
type knob struct {
	name   string
	values []float64
	get    func(*settings) float64
	set    func(*settings, float64)
}

type settings struct {
	w   sim.Weights
	cfg correlator.Config
}

func seconds(v float64) time.Duration { return time.Duration(v * float64(time.Second)) }

var knobs = []knob{
	{"tau", []float64{5, 7, 10, 14, 20}, func(s *settings) float64 { return s.cfg.Tau.Seconds() }, func(s *settings, v float64) { s.cfg.Tau = seconds(v) }},
	{"effect", []float64{10, 20, 30, 45, 60, 90}, func(s *settings) float64 { return s.cfg.Effect.Seconds() }, func(s *settings, v float64) { s.cfg.Effect = seconds(v) }},
	{"instant", []float64{0.2, 0.5, 1, 2}, func(s *settings) float64 { return s.cfg.Instant.Seconds() }, func(s *settings, v float64) { s.cfg.Instant = seconds(v) }},
	{"before", []float64{0.5, 1, 3, 6}, func(s *settings) float64 { return s.cfg.Before.Seconds() }, func(s *settings, v float64) { s.cfg.Before = seconds(v) }},
	{"quiet", []float64{10, 15, 20, 30, 45}, func(s *settings) float64 { return s.cfg.Quiet.Seconds() }, func(s *settings, v float64) { s.cfg.Quiet = seconds(v) }},
	{"station", []float64{0.26, 0.3, 0.35, 0.4, 0.45, 0.5}, func(s *settings) float64 { return s.w.Groups.Station }, func(s *settings, v float64) { s.w.Groups.Station = v }},
	{"bay", []float64{0.4, 0.5, 0.6, 0.7, 0.8}, func(s *settings) float64 { return s.w.Groups.Bay }, func(s *settings, v float64) { s.w.Groups.Bay = v }},
	{"asset", []float64{0.7, 0.8, 0.9}, func(s *settings) float64 { return s.w.Model.Asset }, func(s *settings, v float64) { s.w.Model.Asset = v }},
	{"sibling", []float64{0, 0.3, 0.4, 0.5, 0.6}, func(s *settings) float64 { return s.w.Model.Sibling }, func(s *settings, v float64) { s.w.Model.Sibling = v }},
	{"near", []float64{0.5, 0.6, 0.7, 0.8}, func(s *settings) float64 { return s.w.CIM.Near }, func(s *settings, v float64) { s.w.CIM.Near = v }},
	{"decay", []float64{0.4, 0.5, 0.6, 0.7, 0.8}, func(s *settings) float64 { return s.w.CIM.Decay }, func(s *settings, v float64) { s.w.CIM.Decay = v }},
	{"hops", []float64{0, 1, 2, 3}, func(s *settings) float64 { return float64(s.w.CIM.Hops) }, func(s *settings, v float64) { s.w.CIM.Hops = int(v) }},
	{"fed", []float64{0, 0.5, 0.6, 0.7, 0.8, 0.9}, func(s *settings) float64 { return s.w.CIM.Fed }, func(s *settings, v float64) { s.w.CIM.Fed = v }},
}

type prepared struct {
	spec   sim.Spec
	sc     *sim.Scenario
	alarms []scada.Alarm
}

// value is what the tuner maximizes: the shares found, with a heavy cost for
// joining what does not belong together.
func value(s score.Incidents, kind string) float64 {
	recall := s.Recall()
	if kind == "groups" {
		recall = s.StationRecall()
	}
	v := recall + 0.5*s.Top3Rate()
	if s.Trips > 0 { // without a trip, only the count of false incidents says something
		v -= 6 * math.Min(math.Max(0, 0.97-s.Precision()), 0.2)
	}
	v -= 3 * ratioOf(s.Merged, s.Trips)
	v -= 0.3 * ratioOf(s.False, s.Runs)
	return v
}

func ratioOf(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

func runTune(args []string) error {
	fs := flag.NewFlagSet("tune", flag.ExitOnError)
	seeds := fs.Int("seeds", 40, "seeds per scenario")
	first := fs.Uint64("seed", 1, "first seed")
	starts := fs.Int("starts", 3, "random starting points besides the defaults")
	_ = fs.Parse(args)

	site, err := loadSite("demo")
	if err != nil {
		return err
	}
	var specs []sim.Spec
	for _, s := range sim.Catalogue() {
		if s.Group == "trip" && !s.HeldOut && s.Name != "trip-chatter" {
			specs = append(specs, s)
		}
	}
	runs := make([]prepared, len(specs)**seeds)
	parallel(len(runs), func(i int) {
		spec := specs[i / *seeds]
		sc := spec.Build(site, *first+uint64(i%*seeds))
		alarms, _ := pipeline.Alarms(sc)
		runs[i] = prepared{spec, sc, alarms}
	})
	evaluate := func(s settings) float64 {
		sums := make([]map[string]*score.Incidents, len(specs))
		for i := range sums {
			sums[i] = map[string]*score.Incidents{}
			for _, k := range sim.TunedKinds {
				sums[i][k] = &score.Incidents{}
			}
		}
		var mu sync.Mutex
		parallel(len(runs), func(i int) {
			r := runs[i]
			for _, k := range sim.TunedKinds {
				topo, _ := sim.Topology(k, s.w, r.sc.Site, r.sc.Seed)
				in := score.ScoreIncidents(r.sc, r.alarms, pipeline.Correlate(r.sc, r.alarms, s.cfg, topo), s.cfg.OpenAt)
				mu.Lock()
				sums[i / *seeds][k].Add(in)
				mu.Unlock()
			}
		})
		v := 0.0
		for i := range sums {
			w := 1.0
			if specs[i].Name == "trip-flood" {
				w = 0.15 // groups cannot separate a flood: it must not decide alone
			}
			for _, k := range sim.TunedKinds {
				v += w * value(*sums[i][k], k)
			}
		}
		return v / float64(len(specs)*len(sim.TunedKinds))
	}

	rng := rand.New(rand.NewPCG(*first, 5))
	var best settings
	bestV := math.Inf(-1)
	for start := 0; start <= *starts; start++ {
		cur := settings{sim.DefaultWeights(), correlator.Default()}
		if start > 0 {
			for _, k := range knobs {
				k.set(&cur, k.values[rng.IntN(len(k.values))])
			}
		}
		v := evaluate(cur)
		for improved := true; improved; {
			improved = false
			for _, k := range knobs {
				old := k.get(&cur)
				pick := old
				for _, x := range k.values {
					if x == old {
						continue
					}
					try := cur
					k.set(&try, x)
					if n := evaluate(try); n > v+1e-4 {
						v, pick, improved = n, x, true
					}
				}
				k.set(&cur, pick)
			}
		}
		fmt.Printf("start %d: %.4f", start, v)
		for _, k := range knobs {
			fmt.Printf("  %s %g", k.name, k.get(&cur))
		}
		fmt.Println()
		if v > bestV {
			best, bestV = cur, v
		}
	}

	fmt.Printf("\nbest %.4f; each value at half and at double:\n", bestV)
	for _, k := range knobs {
		x := k.get(&best)
		if x == 0 {
			continue
		}
		half, double := best, best
		k.set(&half, x/2)
		k.set(&double, x*2)
		fmt.Printf("  %-8s %-6g half %+.4f  double %+.4f\n", k.name, x, evaluate(half)-bestV, evaluate(double)-bestV)
	}
	return nil
}
