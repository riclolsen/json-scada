package main

import (
	"flag"
	"fmt"

	"alarm-analytics/internal/correlator"
	"alarm-analytics/internal/pipeline"
	"alarm-analytics/internal/score"
	"alarm-analytics/internal/sim"
)

func runShow(args []string) error {
	fs := flag.NewFlagSet("show", flag.ExitOnError)
	siteName := fs.String("site", "demo", "site")
	name := fs.String("scenario", "trip-supply", "scenario")
	kind := fs.String("topology", "groups", "groups, model, cim or bindings")
	seed := fs.Uint64("seed", 1, "seed")
	wrong := fs.Int("wrong", 0, "instead of one seed, show up to this many runs, from the seed, with the fault chosen by --fault")
	fault := fs.String("fault", "cause", "for --wrong: cause (not found), merged (two trips in one incident) or false (an incident without a trip)")
	list := fs.Bool("alarms", false, "list every alarm")
	_ = fs.Parse(args)
	site, err := loadSite(*siteName)
	if err != nil {
		return err
	}
	spec, err := sim.Find(*name)
	if err != nil {
		return err
	}
	if spec.Group != "trip" {
		return fmt.Errorf("show is for trip scenarios")
	}
	cfg := correlator.Default()
	shown := 0
	for s := *seed; ; s++ {
		if *wrong > 0 && (shown == *wrong || s > *seed+500) {
			return nil
		}
		sc := spec.Build(site, s)
		topo, err := sim.Topology(*kind, sim.DefaultWeights(), sc.Site, s)
		if err != nil {
			return err
		}
		alarms, _ := pipeline.Alarms(sc)
		incidents := pipeline.Correlate(sc, alarms, cfg, topo)
		if *wrong > 0 {
			r := score.ScoreIncidents(sc, alarms, incidents, cfg.OpenAt)
			if n := map[string]int{"cause": r.Causes - r.Top3, "merged": r.Merged, "false": r.False}[*fault]; n == 0 {
				continue
			}
		}
		shown++
		tag := func(id int) string { return sc.Site.Points[id].Tag }
		fmt.Printf("\n=== %s on %s, seed %d: %d samples, %d alarms\n", spec.Name, site.Name, s, len(sc.Samples), len(alarms))
		in := map[int]int{}
		for _, i := range incidents {
			for _, a := range i.Alarms {
				in[a] = i.ID
			}
		}
		perTrip := map[int]map[int]int{}
		for _, a := range alarms {
			l := sc.Answer.Labels[a.Ref]
			if perTrip[l] == nil {
				perTrip[l] = map[int]int{}
			}
			perTrip[l][in[a.ID]]++
			if *list {
				p := sc.Site.Points[a.Point]
				src := "-"
				if !a.Source.IsZero() {
					src = a.Source.Format("15:04:05.000")
				}
				fmt.Printf("  %s %s trip %d incident %-3d %-34s %-24s %g %s\n", a.Time.Format("15:04:05.000"), src, l, in[a.ID], p.Tag, p.Group2, a.Value, p.Description)
			}
		}
		for _, t := range sc.Answer.Trips {
			fmt.Printf("  truth: %s at %s, stations %v, alarms by incident (0 is none) %v\n", t, t.Time.Format("15:04:05.000"), t.Stations, perTrip[t.ID])
			for i, c := range t.Causes {
				if i == 6 {
					fmt.Printf("    ... %d points name the cause\n", len(t.Causes))
					break
				}
				fmt.Printf("    names the cause: %s\n", tag(c))
			}
		}
		for _, i := range incidents {
			fmt.Printf("  incident %d: %d points, %d alarms\n", i.ID, len(i.Points), len(i.Alarms))
			for _, c := range i.Causes {
				fmt.Printf("    %-6s %.2f %s %v\n", c.Confidence, c.Score, tag(c.Point), c.Reasons)
			}
		}
		if *wrong == 0 {
			return nil
		}
	}
}
