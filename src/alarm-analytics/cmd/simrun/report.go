package main

import (
	"errors"
	"flag"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"alarm-analytics/internal/chatter"
	"alarm-analytics/internal/correlator"
	"alarm-analytics/internal/pipeline"
	"alarm-analytics/internal/score"
	"alarm-analytics/internal/sim"
)

// Targets of section 11.4 of the plan.
const (
	wantPrecision = 0.95
	wantRecall    = 0.90
	wantCause     = 0.95
	wantHighWrong = 0.02
)

type verdict struct{ failed int }

func (v *verdict) mark(ok bool) string {
	if ok {
		return "pass"
	}
	v.failed++
	return "**FAIL**"
}

func percent(v float64) string { return fmt.Sprintf("%.1f%%", 100*v) }

func runReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	first := fs.Uint64("seed", 30001, "first seed: not the ones used for tuning")
	seeds := fs.Int("seeds", 200, "seeds per scenario")
	sens := fs.Bool("sensitivity", true, "also run every threshold at half and at double")
	_ = fs.Parse(args)
	start := time.Now()
	var v verdict
	sites := map[string]*sim.Site{}
	for _, n := range []string{"demo", "svedala"} {
		s, err := loadSite(n)
		if err != nil {
			return err
		}
		sites[n] = s
	}
	fmt.Printf("# Score report\n\nSeeds %d to %d for each scenario, simulated data only.\n", *first, *first+uint64(*seeds)-1)
	reportChatter(&v, sites, *first, *seeds)
	if err := reportIncidents(&v, sites, *first, *seeds); err != nil {
		return err
	}
	fmt.Printf("\n## Repeatable\n\n")
	a, err := digest(sites, *first)
	if err != nil {
		return err
	}
	b, err := digest(sites, *first)
	if err != nil {
		return err
	}
	fmt.Printf("Every scenario twice with the same seed: %016x and %016x, %s\n", a, b, v.mark(a == b))
	if *sens {
		if err := sensitivity(sites, *first, max(*seeds/5, 10)); err != nil {
			return err
		}
	}
	fmt.Printf("\n%d targets failed.\n", v.failed)
	fmt.Fprintf(flag.CommandLine.Output(), "report took %.0f s\n", time.Since(start).Seconds())
	if v.failed > 0 {
		return errors.New("some targets failed")
	}
	return nil
}

func reportChatter(v *verdict, sites map[string]*sim.Site, first uint64, seeds int) {
	fmt.Printf("\n## Chatter\n\n")
	fmt.Println("| Scenario | Site | Throttled in 30 s | Slowest | Normal hit | Protected hit | Wrong final | Missing alarm | Not released | MongoDB writes saved | Alarms | Result |")
	fmt.Println("|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|")
	specs, _ := selectSpecs("all", "chatter")
	cfg, rule := chatter.DefaultConfig(), chatter.DefaultRule()
	cfg.Mode = chatter.Enforce
	for _, spec := range specs {
		for _, sn := range []string{"demo", "svedala"} {
			s := scoreChatter(spec, sites[sn], cfg, rule, first, seeds)
			ok := s.Throttled == s.Over && s.Late == 0 && s.Normal+s.Protected+s.WrongFinal+s.MissingAlarm+s.StillOpen == 0
			fmt.Printf("| %s | %s | %d of %d | %.1f s | %d | %d | %d | %d | %d | %s | %d of %d | %s |\n", spec.Name, sn,
				s.Throttled-s.Late, s.Over, s.Worst.Seconds(), s.Normal, s.Protected, s.WrongFinal, s.MissingAlarm, s.StillOpen,
				percent(s.WritesSaved()), s.Alarms, s.AlarmsBefore, v.mark(ok))
		}
	}
}

func reportIncidents(v *verdict, sites map[string]*sim.Site, first uint64, seeds int) error {
	fmt.Printf("\n## Incidents\n\n")
	fmt.Println("Groups and the equipment model join points of one station only, so \"found\" counts the pairs of one station for them. The cause target applies to trusted times with a CIM network.")
	fmt.Println()
	fmt.Println("| Scenario | Site | Topology | Trips | Largest | Right pairs | Found pairs | Merged | False | Missed | Cause in 3 | High, wrong | Result |")
	fmt.Println("|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|")
	specs, _ := selectSpecs("all", "trip")
	extra, err := sim.Find("chatter-and-trip")
	if err != nil {
		return err
	}
	specs = append(specs, extra)
	w, cfg := sim.DefaultWeights(), correlator.Default()
	for _, spec := range specs {
		for _, sn := range []string{"demo", "svedala"} {
			for _, kind := range sim.TopologyKinds {
				s, err := scoreTrips(spec, sites[sn], kind, w, cfg, first, seeds)
				if err != nil {
					return err
				}
				found := s.Recall()
				if kind != "cim" {
					found = s.StationRecall()
				}
				var bad []string
				if s.Trips == 0 {
					if s.False > 0 {
						bad = append(bad, "false incidents")
					}
				} else {
					if s.Precision() < wantPrecision {
						bad = append(bad, "right pairs")
					}
					if found < wantRecall {
						bad = append(bad, "found pairs")
					}
					if s.Merged > 0 {
						bad = append(bad, "merged")
					}
					if kind == "cim" && !spec.Poor() && s.Causes > 0 && s.Top3Rate() < wantCause {
						bad = append(bad, "cause")
					}
					if s.High > 0 && float64(s.HighWrong)/float64(s.High) > wantHighWrong {
						bad = append(bad, "high but wrong")
					}
				}
				right, rec, cause := percent(s.Precision()), percent(found), "-"
				if s.Trips == 0 {
					right, rec = "-", "-"
				}
				if s.Causes > 0 {
					cause = percent(s.Top3Rate())
				}
				result := v.mark(len(bad) == 0)
				if len(bad) > 0 {
					result += " " + strings.Join(bad, ", ")
				}
				fmt.Printf("| %s | %s | %s | %d | %d | %s | %s | %d | %d | %d | %s | %d, %d | %s |\n", spec.Name, sn, kind,
					s.Trips, s.LargestTrip, right, rec, s.Merged, s.False, s.Missed, cause, s.High, s.HighWrong, result)
			}
		}
	}
	return nil
}

// digest hashes the samples, actions, alarms and incidents of every scenario.
func digest(sites map[string]*sim.Site, seed uint64) (uint64, error) {
	h := fnv.New64a()
	cfg := chatter.DefaultConfig()
	cfg.Mode = chatter.Enforce
	for _, sn := range []string{"demo", "svedala"} {
		for _, spec := range sim.Catalogue() {
			sc := spec.Build(sites[sn], seed)
			for _, s := range sc.Samples {
				fmt.Fprintln(h, s.Point, s.Time.UnixNano(), s.Source.UnixNano(), s.Value)
			}
			alarms, _ := pipeline.Alarms(sc)
			if spec.Group == "chatter" {
				r := pipeline.Chatter(sc, cfg, chatter.DefaultRule(), pipeline.DefaultTiming())
				for _, s := range r.Steps {
					fmt.Fprintln(h, s.Time.UnixNano(), s.Point, s.Kind)
				}
				alarms = r.Alarms
			}
			topo, err := sim.Topology("cim", sim.DefaultWeights(), sc.Site, seed)
			if err != nil {
				return 0, err
			}
			for _, in := range pipeline.Correlate(sc, alarms, correlator.Default(), topo) {
				fmt.Fprintln(h, in.ID, in.Alarms, in.Causes)
			}
		}
	}
	return h.Sum64(), nil
}

func sensitivity(sites map[string]*sim.Site, first uint64, seeds int) error {
	fmt.Printf("\n## Thresholds at half and at double\n\n%d seeds, both sites.\n\n", seeds)
	fmt.Println("| Chatter threshold | Over | Throttled in 30 s | Normal hit | Writes saved |")
	fmt.Println("|---|---:|---:|---:|---:|")
	specs, _ := selectSpecs("all", "chatter")
	cfg := chatter.DefaultConfig()
	cfg.Mode = chatter.Enforce
	for _, f := range []float64{0.5, 1, 2} {
		rule := chatter.DefaultRule()
		rule.Digital, rule.Analog = int(f*float64(rule.Digital)), int(f*float64(rule.Analog))
		var sum score.Chatter
		for _, spec := range specs {
			for _, sn := range []string{"demo", "svedala"} {
				sum.Add(scoreChatter(spec, sites[sn], cfg, rule, first, seeds))
			}
		}
		fmt.Printf("| %d digital, %d analog | %d | %d | %d | %s |\n", rule.Digital, rule.Analog, sum.Over, sum.Throttled-sum.Late, sum.Normal, percent(sum.WritesSaved()))
	}
	fmt.Println("\n| Correlator | Right pairs, half | Found, half | Right pairs, double | Found, double |")
	fmt.Println("|---|---:|---:|---:|---:|")
	trips, _ := selectSpecs("trip-supply,trip-two,trip-poor-times,trip-sequence", "trip")
	eval := func(s settings) (score.Incidents, error) {
		var sum score.Incidents
		for _, spec := range trips {
			for _, sn := range []string{"demo", "svedala"} {
				r, err := scoreTrips(spec, sites[sn], "cim", s.w, s.cfg, first, seeds)
				if err != nil {
					return sum, err
				}
				sum.Add(r)
			}
		}
		return sum, nil
	}
	base := settings{sim.DefaultWeights(), correlator.Default()}
	s, err := eval(base)
	if err != nil {
		return err
	}
	fmt.Printf("| as configured | %s | %s | %s | %s |\n", percent(s.Precision()), percent(s.Recall()), percent(s.Precision()), percent(s.Recall()))
	for _, k := range knobs {
		x := k.get(&base)
		if x == 0 || k.name == "asset" || k.name == "sibling" {
			continue
		}
		half, double := base, base
		k.set(&half, x/2)
		k.set(&double, x*2)
		a, err := eval(half)
		if err != nil {
			return err
		}
		b, err := eval(double)
		if err != nil {
			return err
		}
		fmt.Printf("| %s %g | %s | %s | %s | %s |\n", k.name, x, percent(a.Precision()), percent(a.Recall()), percent(b.Precision()), percent(b.Recall()))
	}
	return nil
}
