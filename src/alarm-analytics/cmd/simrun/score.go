package main

import (
	"flag"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	"alarm-analytics/internal/chatter"
	"alarm-analytics/internal/correlator"
	"alarm-analytics/internal/pipeline"
	"alarm-analytics/internal/score"
	"alarm-analytics/internal/sim"
)

func runList([]string) error {
	for _, s := range sim.Catalogue() {
		held := ""
		if s.HeldOut {
			held = " [kept aside]"
		}
		fmt.Printf("%-18s %-8s %s%s\n", s.Name, s.Group, s.About, held)
	}
	return nil
}

func loadSite(name string) (*sim.Site, error) {
	switch name {
	case "demo":
		return sim.Demo()
	case "svedala":
		return sim.Svedala()
	}
	return nil, fmt.Errorf("unknown site %q (demo, svedala)", name)
}

func selectSpecs(names, group string) ([]sim.Spec, error) {
	var out []sim.Spec
	if names == "" || names == "all" {
		for _, s := range sim.Catalogue() {
			if s.Group == group {
				out = append(out, s)
			}
		}
		return out, nil
	}
	for _, n := range strings.Split(names, ",") {
		s, err := sim.Find(strings.TrimSpace(n))
		if err != nil {
			return nil, err
		}
		if s.Group == group {
			out = append(out, s)
		}
	}
	return out, nil
}

// parallel runs f for 0..n-1 on every CPU.
func parallel(n int, f func(i int)) {
	var wg sync.WaitGroup
	next := make(chan int)
	for range runtime.NumCPU() {
		wg.Go(func() {
			for i := range next {
				f(i)
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
}

func runScore(args []string) error {
	fs := flag.NewFlagSet("score", flag.ExitOnError)
	sites := fs.String("sites", "demo,svedala", "sites to simulate")
	names := fs.String("scenarios", "all", "scenario names, see list")
	first := fs.Uint64("seed", 1, "first seed")
	seeds := fs.Int("seeds", 50, "seeds per scenario")
	_ = fs.Parse(args)

	start := time.Now()
	specs, err := selectSpecs(*names, "trip")
	if err != nil {
		return err
	}
	w, cfg := sim.DefaultWeights(), correlator.Default()
	fmt.Printf("| Scenario | Site | Topology | Trips | Largest | Right pairs | Found pairs | In the station | Fragments | Missed | False | Merged | Cause 1st | Cause in 3 | High, wrong | Warned |\n")
	fmt.Printf("|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|---|\n")
	for _, spec := range specs {
		for _, sn := range strings.Split(*sites, ",") {
			site, err := loadSite(sn)
			if err != nil {
				return err
			}
			for _, kind := range sim.TopologyKinds {
				total, err := scoreTrips(spec, site, kind, w, cfg, *first, *seeds)
				if err != nil {
					return err
				}
				fmt.Printf("| %s | %s | %s | %d | %d | %.1f%% | %.1f%% | %.1f%% | %d | %d | %d | %d | %.1f%% | %.1f%% | %d, %d | %d of %d |\n", spec.Name, sn, kind,
					total.Trips, total.LargestTrip, 100*total.Precision(), 100*total.Recall(), 100*total.StationRecall(), total.Fragments, total.Missed, total.False,
					total.Merged, 100*total.Top1Rate(), 100*total.Top3Rate(), total.High, total.HighWrong, total.Warned, total.Incidents)
			}
		}
	}
	fmt.Printf("\n%.1f s\n", time.Since(start).Seconds())
	return nil
}

func scoreTrips(spec sim.Spec, site *sim.Site, kind string, w sim.Weights, cfg correlator.Config, first uint64, seeds int) (score.Incidents, error) {
	var mu sync.Mutex
	var total score.Incidents
	var failed error
	parallel(seeds, func(i int) {
		seed := first + uint64(i)
		sc := spec.Build(site, seed)
		topo, err := sim.Topology(kind, w, sc.Site, seed)
		if err != nil {
			mu.Lock()
			failed = err
			mu.Unlock()
			return
		}
		alarms, _ := pipeline.Alarms(sc)
		if spec.Group == "chatter" { // the correlator sees what suppression leaves
			cc := chatter.DefaultConfig()
			cc.Mode = chatter.Enforce
			alarms = pipeline.Chatter(sc, cc, chatter.DefaultRule(), pipeline.DefaultTiming()).Alarms
		}
		r := score.ScoreIncidents(sc, alarms, pipeline.Correlate(sc, alarms, cfg, topo), cfg.OpenAt)
		mu.Lock()
		total.Add(r)
		mu.Unlock()
	})
	return total, failed
}
