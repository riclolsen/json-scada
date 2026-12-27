package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"alarm-analytics/internal/pipeline"
	"alarm-analytics/internal/processor"
	"alarm-analytics/internal/scada"
	"alarm-analytics/internal/sim"
)

// exportedPoint is a point with its address in the load generator: the
// analogs first, from 1.
type exportedPoint struct {
	*scada.Point
	IOA int `json:"ioa"`
}

// exportedSample is a line of samples.jsonl, times in ms from the start.
type exportedSample struct {
	Ms      int64   `json:"ms"`
	IOA     int     `json:"ioa"`
	Value   float64 `json:"v"`
	Src     *int64  `json:"src,omitempty"`
	Invalid bool    `json:"invalid,omitempty"`
	Point   int     `json:"point"`
	Trip    int     `json:"trip,omitempty"`
}

type exportedAlarm struct {
	Point  int     `json:"point"`
	Value  float64 `json:"value"`
	Range  int     `json:"range"`
	Active bool    `json:"active"` // at the end of the scenario
	Ms     int64   `json:"ms"`
	Src    *int64  `json:"src,omitempty"`
}

// runExport writes a scenario as files, for the runs outside this program.
func runExport(args []string) error {
	fs := flag.NewFlagSet("export", flag.ExitOnError)
	siteName := fs.String("site", "demo", "site")
	name := fs.String("scenario", "trip-supply", "scenario")
	seed := fs.Uint64("seed", 1, "seed")
	out := fs.String("out", "", "folder to create (required)")
	_ = fs.Parse(args)
	if *out == "" {
		return errors.New("export: -out is required")
	}
	site, err := loadSite(*siteName)
	if err != nil {
		return err
	}
	spec, err := sim.Find(*name)
	if err != nil {
		return err
	}
	sc := spec.Build(site, *seed)
	if len(sc.Links) > 0 {
		return errors.New("export: a script cannot hold interrogations")
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}

	used := map[int]bool{}
	for _, s := range sc.Samples {
		used[s.Point] = true
	}
	ioa := map[int]int{}
	var points []any
	for _, digital := range []bool{false, true} {
		for _, id := range sc.Site.IDs {
			if p := sc.Site.Points[id]; used[id] && p.Digital == digital {
				ioa[id] = len(points) + 1
				points = append(points, exportedPoint{p, ioa[id]})
			}
		}
	}
	since := func(t time.Time) int64 { return t.Sub(sc.Start).Milliseconds() }
	source := func(t time.Time) *int64 {
		if t.IsZero() {
			return nil
		}
		v := since(t)
		return &v
	}

	var samples, alarms []any
	for i, s := range sc.Samples {
		samples = append(samples, exportedSample{Ms: since(s.Time), IOA: ioa[s.Point], Value: s.Value,
			Src: source(s.Source), Invalid: s.Invalid, Point: s.Point, Trip: sc.Answer.Labels[i]})
	}
	// what the memory model expects, without any suppression
	m := processor.New(sc.Site.Points)
	var raised []*scada.Alarm
	var hist []any
	for _, s := range sc.Samples {
		// the protocol carries a measured value as a 32 bit float
		if !sc.Site.Points[s.Point].Digital {
			s.Value = float64(float32(s.Value))
		}
		r := m.Process(sc.Site.Points[s.Point], s, s.Time.Add(pipeline.Processing))
		if r.Alarm != nil {
			raised = append(raised, r.Alarm)
		}
		if r.Hist != nil {
			hist = append(hist, exportedSample{Ms: since(s.Time), IOA: ioa[s.Point], Value: s.Value,
				Src: source(s.Source), Invalid: s.Invalid, Point: s.Point})
		}
	}
	for _, a := range raised {
		alarms = append(alarms, exportedAlarm{a.Point, a.Value, a.Range, a.Active, since(a.Time), source(a.Source)})
	}
	for file, rows := range map[string][]any{"points.jsonl": points, "samples.jsonl": samples,
		"expected-alarms.jsonl": alarms, "expected-hist.jsonl": hist} {
		if err := writeLines(filepath.Join(*out, file), rows); err != nil {
			return err
		}
	}
	info := map[string]any{"scenario": spec.Name, "site": site.Name, "seed": *seed,
		"lengthMs": since(sc.End), "answer": sc.Answer}
	if err := writeLines(filepath.Join(*out, "answer.json"), []any{info}); err != nil {
		return err
	}
	fmt.Printf("%s: %d points, %d samples, %d alarms and %d hist rows expected\n", *out, len(points), len(samples), len(alarms), len(hist))
	return nil
}

func writeLines(path string, rows []any) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	e := json.NewEncoder(w)
	for _, r := range rows {
		if err := e.Encode(r); err != nil {
			f.Close()
			return err
		}
	}
	return errors.Join(w.Flush(), f.Close())
}
