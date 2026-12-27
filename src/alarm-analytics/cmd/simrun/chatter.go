package main

import (
	"flag"
	"fmt"
	"strings"
	"sync"
	"time"

	"alarm-analytics/internal/chatter"
	"alarm-analytics/internal/pipeline"
	"alarm-analytics/internal/score"
	"alarm-analytics/internal/sim"
)

// throttleLimit is the target of section 11.4 of the plan.
const throttleLimit = 30 * time.Second

func runChatter(args []string) error {
	fs := flag.NewFlagSet("chatter", flag.ExitOnError)
	sites := fs.String("sites", "demo,svedala", "sites to simulate")
	names := fs.String("scenarios", "all", "scenario names, see list")
	first := fs.Uint64("seed", 1, "first seed")
	seeds := fs.Int("seeds", 20, "seeds per scenario")
	mode := fs.String("mode", "enforce", "policy: off, observe or enforce")
	forwarded := fs.Bool("protect-forwarded", false, "protect the points sent to other control centres")
	_ = fs.Parse(args)
	specs, err := selectSpecs(*names, "chatter")
	if err != nil {
		return err
	}
	cfg := chatter.DefaultConfig()
	cfg.Mode, cfg.ProtectForwarded = chatter.Mode(*mode), *forwarded
	fmt.Println("| Scenario | Site | Over threshold | Throttled | Later than 30 s | Slowest | Below | Normal hit | Protected over, hit | Shelved | Released, open | Again | Wrong final | Missing alarm | Values sent | Writes saved | Alarms | Final delay |")
	fmt.Println("|---|---|---:|---:|---:|---:|---:|---:|---|---:|---|---:|---:|---:|---:|---:|---:|---:|")
	for _, spec := range specs {
		for _, sn := range strings.Split(*sites, ",") {
			site, err := loadSite(sn)
			if err != nil {
				return err
			}
			s := scoreChatter(spec, site, cfg, chatter.DefaultRule(), *first, *seeds)
			fmt.Printf("| %s | %s | %d | %d | %d | %.1f s | %d | %d | %d, %d | %d | %d, %d | %d | %d | %d | %.1f%% | %.1f%% | %d of %d | %.1f s |\n",
				spec.Name, sn, s.Over, s.Throttled, s.Late, s.Worst.Seconds(), s.Below, s.Normal, s.ProtectedOver, s.Protected,
				s.Shelved, s.Releases, s.StillOpen, s.Repeats, s.WrongFinal, s.MissingAlarm,
				100*float64(s.Sent)/float64(max(s.Offered, 1)), 100*s.WritesSaved(), s.Alarms, s.AlarmsBefore, s.Slowest.Seconds())
		}
	}
	return nil
}

func scoreChatter(spec sim.Spec, site *sim.Site, cfg chatter.Config, rule chatter.Rule, first uint64, seeds int) score.Chatter {
	var mu sync.Mutex
	var total score.Chatter
	parallel(seeds, func(i int) {
		sc := spec.Build(site, first+uint64(i))
		r := score.ScoreChatter(sc, pipeline.Chatter(sc, cfg, rule, pipeline.DefaultTiming()), cfg, rule, throttleLimit)
		mu.Lock()
		total.Add(r)
		mu.Unlock()
	})
	return total
}
