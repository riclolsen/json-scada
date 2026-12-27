package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"alarm-analytics/internal/chatter"
	"alarm-analytics/internal/correlator"
	"alarm-analytics/internal/pipeline"
	"alarm-analytics/internal/scada"
	"alarm-analytics/internal/score"
	"alarm-analytics/internal/sim"
)

type realHist struct {
	Tag   string  `json:"tag"`
	Us    int64   `json:"us"`
	Value float64 `json:"v"`
	Src   *int64  `json:"src"`
	Flags int     `json:"flags"`
}

type realBatch struct {
	Tag       string  `json:"tag"`
	Digital   bool    `json:"digital"`
	First     float64 `json:"first"`
	Last      float64 `json:"last"`
	FirstStep float64 `json:"first_step"`
	LastStep  float64 `json:"last_step"`
	Changes   int     `json:"changes"`
	Turns     int     `json:"turns"`
}

func readLines[T any](dir, name string) ([]T, error) {
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []T
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 64<<20)
	for sc.Scan() {
		var v T
		if err := json.Unmarshal(sc.Bytes(), &v); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", name, len(out)+1, err)
		}
		out = append(out, v)
	}
	return out, sc.Err()
}

// checker compares the rows of the real chain with the expected ones.
type checker struct {
	bad  int
	tags map[int]string
}

func (c *checker) diff(what string, point int, want, got any) {
	c.bad++
	if c.bad <= 20 {
		fmt.Printf("  different %s, %s:\n    memory %v\n    real   %v\n", what, c.tags[point], want, got)
	}
}

func same(a, b float64) bool { return math.Abs(a-b) <= 1e-6*math.Max(1, math.Abs(a)) }

func sameSource(a, b *int64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

// runCheck compares what the real chain wrote (tools/run-chain.js) with the
// memory model, and scores the correlator on the real alarms.
func runCheck(args []string) error {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	dir := fs.String("dir", "", "folder of the run (required)")
	_ = fs.Parse(args)
	points, err := readLines[exportedPoint](*dir, "points.jsonl")
	if err != nil {
		return err
	}
	c := &checker{tags: map[int]string{}}
	byTag := map[string]*scada.Point{}
	for _, p := range points {
		c.tags[p.ID], byTag[p.Tag] = p.Tag, p.Point
	}

	// alarms, in order for each point
	want, err := readLines[exportedAlarm](*dir, "expected-alarms.jsonl")
	if err != nil {
		return err
	}
	got, err := readLines[exportedAlarm](*dir, "real-alarms.jsonl")
	if err != nil {
		return err
	}
	perPoint := func(a []exportedAlarm) map[int][]int {
		m := map[int][]int{}
		for i, x := range a {
			m[x.Point] = append(m[x.Point], i)
		}
		return m
	}
	w, g := perPoint(want), perPoint(got)
	var delays []float64
	match := make([]int, len(got)) // real alarm -> expected, or -1
	for i := range match {
		match[i] = -1
	}
	for _, p := range points {
		a, b := w[p.ID], g[p.ID]
		if len(a) != len(b) {
			c.diff("number of alarms", p.ID, len(a), len(b))
		}
		for i := range min(len(a), len(b)) {
			x, y := want[a[i]], got[b[i]]
			match[b[i]] = a[i]
			if !same(x.Value, y.Value) || x.Range != y.Range || x.Active != y.Active || !sameSource(x.Src, y.Src) {
				c.diff("alarm", p.ID, fmtAlarm(x), fmtAlarm(y))
			}
			delays = append(delays, float64(y.Ms-x.Ms)+float64(pipeline.Processing.Milliseconds()))
		}
	}
	other := 0
	for _, a := range got {
		if c.tags[a.Point] == "" {
			other++
		}
	}
	fmt.Printf("alarmsData: %d expected, %d found, %d more of tags outside the scenario\n", len(want), len(got)-other, other)
	if len(delays) > 0 {
		sort.Float64s(delays)
		fmt.Printf("  time from the sample to timeTag: median %.0f ms, 99%% %.0f ms, longest %.0f ms\n",
			delays[len(delays)/2], delays[len(delays)*99/100], delays[len(delays)-1])
	}

	// hist
	wantHist, err := readLines[exportedSample](*dir, "expected-hist.jsonl")
	if err != nil {
		return err
	}
	gotHist, err := readLines[realHist](*dir, "real-hist.jsonl")
	if err != nil {
		return err
	}
	wh, gh := map[int][]exportedSample{}, map[int][]realHist{}
	for _, r := range wantHist {
		wh[r.Point] = append(wh[r.Point], r)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var rows []scada.HistRow
	for _, r := range gotHist {
		p := byTag[r.Tag]
		if p == nil {
			continue // tags of the processor itself
		}
		gh[p.ID] = append(gh[p.ID], r)
		rows = append(rows, scada.HistRow{Point: p.ID, Time: base.Add(time.Duration(r.Us) * time.Microsecond), Value: r.Value,
			Invalid: r.Flags&0x80 != 0, Integrity: r.Flags&0x10 != 0, Analog: r.Flags&0x20 != 0})
	}
	lost := 0
	for _, p := range points {
		a, b := wh[p.ID], gh[p.ID]
		// the primary key of hist is the tag and the time of the processor to
		// the millisecond: changes processed in the same one leave one row
		j := 0
		for i, x := range a {
			if j < len(b) && same(x.Value, b[j].Value) && sameSource(x.Src, b[j].Src) && x.Invalid == (b[j].Flags&0x80 != 0) && p.Digital == (b[j].Flags&0x20 == 0) {
				j++
				continue
			}
			if j > 0 && i > 0 && b[j-1].Us >= x.Ms*1000 {
				lost++
				continue
			}
			c.diff("hist row", p.ID, fmtHist(x.Ms, x.Value, x.Src), "missing")
		}
		if j < len(b) {
			c.diff("hist rows not expected", p.ID, len(a), len(b))
		}
	}
	fmt.Printf("hist in PostgreSQL: %d rows expected, %d found, %d lost with the same tag and millisecond\n", len(wantHist), len(rows), lost)

	// the detection query
	batches, err := readLines[realBatch](*dir, "real-batches.jsonl")
	if err != nil {
		return err
	}
	sql := map[int]realBatch{}
	for _, b := range batches {
		if p := byTag[b.Tag]; p != nil {
			sql[p.ID] = b
		}
	}
	mem := chatter.Aggregate(rows)
	for _, m := range mem {
		q, ok := sql[m.Point]
		if !ok || q.Digital != m.Digital || q.Changes != m.Changes || q.Turns != m.Turns || !same(q.First, m.First) ||
			!same(q.Last, m.Last) || !same(q.FirstStep, m.FirstStep) || !same(q.LastStep, m.LastStep) {
			c.diff("detection batch", m.Point, m, q)
		}
	}
	if len(sql) != len(mem) {
		c.bad++
	}
	fmt.Printf("detection query: %d points in SQL, %d in memory\n", len(sql), len(mem))

	// final values
	final, err := readLines[struct {
		Point int     `json:"point"`
		Value float64 `json:"value"`
	}](*dir, "final-values.jsonl")
	if err != nil {
		return err
	}
	info, err := readLines[struct {
		Scenario, Site string
		Seed           uint64
	}](*dir, "answer.json")
	if err != nil {
		return err
	}
	site, err := loadSite(info[0].Site)
	if err != nil {
		return err
	}
	spec, err := sim.Find(info[0].Scenario)
	if err != nil {
		return err
	}
	sc := spec.Build(site, info[0].Seed)
	memory, model := pipeline.Alarms(sc)
	for _, f := range final {
		if v := model.Value(f.Point); !same(float64(float32(v)), f.Value) {
			c.diff("final value", f.Point, v, f.Value)
		}
	}
	fmt.Printf("final values: %d points\n", len(final))

	// the correlator on the real alarms
	var inReal []scada.Alarm
	if spec.Group == "trip" {
		real := make([]scada.Alarm, 0, len(got))
		for i, a := range got {
			if match[i] < 0 {
				continue
			}
			x := scada.Alarm{ID: i + 1, Point: a.Point, Time: sc.Start.Add(time.Duration(a.Ms) * time.Millisecond), Value: a.Value,
				Range: a.Range, Active: a.Active, Ref: memory[match[i]].Ref}
			if a.Src != nil {
				x.Source, x.SourceOK = sc.Start.Add(time.Duration(*a.Src)*time.Millisecond), true
			}
			real = append(real, x)
		}
		inReal = real
		cfg := correlator.Default()
		for _, k := range sim.TopologyKinds {
			topo, err := sim.Topology(k, sim.DefaultWeights(), sc.Site, sc.Seed)
			if err != nil {
				return err
			}
			for _, s := range []struct {
				name   string
				alarms []scada.Alarm
			}{{"memory", memory}, {"real", real}} {
				r := score.ScoreIncidents(sc, s.alarms, pipeline.Correlate(sc, s.alarms, cfg, topo), cfg.OpenAt)
				fmt.Printf("incidents with %-6s %-6s alarms: right pairs %s, found pairs %s, cause in 3: %d of %d\n",
					k, s.name, percent(r.Precision()), percent(r.Recall()), r.Top3, r.Causes)
			}
		}
	}
	if err := checkService(*dir, sc, inReal, got, c); err != nil {
		return err
	}
	if c.bad > 0 {
		return errors.New(fmt.Sprint(c.bad, " differences between the memory model and the real chain"))
	}
	fmt.Println("no differences between the memory model and the real chain")
	return nil
}

// checkService compares the incidents that the service wrote during the run
// with those of the memory model on the same alarms (topology: groups).
func checkService(dir string, sc *sim.Scenario, alarms []scada.Alarm, got []exportedAlarm, c *checker) error {
	if _, err := os.Stat(filepath.Join(dir, "real-incidents.jsonl")); err != nil {
		return nil // run without the service
	}
	rows, err := readLines[struct {
		Title  string
		Flood  bool
		Alarms []int
		Causes []struct {
			Point      int
			Confidence string
		}
	}](dir, "real-incidents.jsonl")
	if err != nil {
		return err
	}
	points := map[int]int{} // alarm ID -> point
	for _, a := range alarms {
		points[a.ID] = a.Point
	}
	var service []correlator.Incident
	for _, r := range rows {
		in := correlator.Incident{Flood: r.Flood}
		for _, i := range r.Alarms {
			if points[i+1] == 0 {
				c.bad++
				fmt.Printf("  incident %s has an alarm that is not of the scenario\n", r.Title)
				continue
			}
			in.Alarms = append(in.Alarms, i+1)
		}
		for _, k := range r.Causes {
			in.Causes = append(in.Causes, correlator.Cause{Point: k.Point, Confidence: k.Confidence})
		}
		service = append(service, in)
	}
	// The usual alarm rate is counted in slots of the clock, so the memory
	// model must get the times of the run, not those of the scenario.
	start, err := readLines[struct{ Start time.Time }](dir, "real-start.jsonl")
	if err != nil {
		return err
	}
	shift := start[0].Start.Sub(sc.Start)
	alarms = slices.Clone(alarms)
	for i := range alarms {
		alarms[i].Time = alarms[i].Time.Add(shift)
		if alarms[i].SourceOK {
			alarms[i].Source = alarms[i].Source.Add(shift)
		}
	}
	// The service also sees the alarms of system tags, which tell it since
	// when it knows the alarm rate.
	run := *sc
	site := *sc.Site
	run.Site, site.Points = &site, maps.Clone(sc.Site.Points)
	all := slices.Clone(alarms)
	for i, a := range got {
		if c.tags[a.Point] == "" {
			site.Points[a.Point] = &scada.Point{ID: a.Point, Group1: "_System", Digital: true}
			all = append(all, scada.Alarm{ID: i + 1, Point: a.Point, Time: start[0].Start.Add(time.Duration(a.Ms) * time.Millisecond), Value: a.Value, Active: a.Active})
		}
	}
	slices.SortStableFunc(all, func(a, b scada.Alarm) int { return a.Time.Compare(b.Time) })
	topo, err := sim.Topology("groups", sim.DefaultWeights(), sc.Site, sc.Seed)
	if err != nil {
		return err
	}
	cfg := correlator.Default()
	memory := pipeline.Correlate(&run, all, cfg, topo)
	key := func(list []correlator.Incident) string {
		var out []string
		for _, in := range list {
			ids := slices.Clone(in.Alarms)
			slices.Sort(ids)
			s := fmt.Sprint(ids)
			for _, k := range in.Causes {
				s += fmt.Sprint(" ", c.tags[k.Point], " ", k.Confidence)
			}
			out = append(out, s)
		}
		slices.Sort(out)
		return strings.Join(out, "\n    ")
	}
	r := score.ScoreIncidents(sc, alarms, service, cfg.OpenAt)
	fmt.Printf("incidents of the service: %d, right pairs %s, found pairs %s, cause in 3: %d of %d, unrelated trips merged %d\n",
		len(service), percent(r.Precision()), percent(r.Recall()), r.Top3, r.Causes, r.Merged)
	if a, b := key(memory), key(service); a != b {
		c.bad++
		fmt.Printf("  different incidents:\n  memory\n    %s\n  service\n    %s\n", a, b)
	}
	return nil
}

func fmtHist(ms int64, v float64, src *int64) string {
	if src == nil {
		return fmt.Sprintf("value %g at %d ms", v, ms)
	}
	return fmt.Sprintf("value %g at %d ms, source %d", v, ms, *src)
}

func fmtAlarm(a exportedAlarm) string {
	src := "none"
	if a.Src != nil {
		src = fmt.Sprint(*a.Src)
	}
	return fmt.Sprintf("value %g range %d active %v at %d ms, source %s", a.Value, a.Range, a.Active, a.Ms, src)
}
