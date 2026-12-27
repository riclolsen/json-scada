/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"alarm-analytics/internal/health"
)

// runDrift judges the residual reports of weeks day by day, as the service
// does with those of the CIM-EMS driver.
func runDrift(args []string) error {
	fs := flag.NewFlagSet("drift", flag.ExitOnError)
	expect := fs.String("expect", "", "tags that must be found, with no other one, separated by commas; - for none")
	_ = fs.Parse(args)
	if fs.NArg() != 1 {
		return errors.New("usage: simrun drift [-expect tag,tag] <file of src/cim-ems/tools/drift_history.py>")
	}
	f, err := os.Open(fs.Arg(0))
	if err != nil {
		return err
	}
	defer f.Close()
	cfg := health.DefaultDrift()
	hours := map[string][]health.Day{}
	refs := map[string]health.Reference{}
	stations := map[string][]string{}
	open := map[string]health.Found{}
	// a finding names one end of a part, the other one may be the wrong one
	partOf, found := map[string]string{}, map[string]bool{}
	var day time.Time
	judge := func(now time.Time) {
		items := make([]health.Reference, 0, len(refs))
		for tag, r := range refs {
			r.Days, r.Stations = cfg.DaysOf(hours[tag]), stations[r.Part]
			items = append(items, r)
		}
		slices.SortFunc(items, func(a, b health.Reference) int { return strings.Compare(a.Item, b.Item) })
		for i, m := range cfg.Judge(items, open, now) {
			tag := items[i].Item
			_, known := open[tag]
			switch {
			case m.Result == health.Bad && !known:
				open[tag], found[items[i].Part] = m.Found, true
				fmt.Printf("%s  drift %-60s %+.2f, usual %+.2f, since %s, %.1f times the limit\n", now.Format("2006-01-02"), tag,
					m.Value, m.Usual, m.Since.Format("2006-01-02"), m.Strength)
			case m.Result == health.Good && known:
				delete(open, tag)
				fmt.Printf("%s  ended %s\n", now.Format("2006-01-02"), tag)
			}
		}
	}
	in := json.NewDecoder(bufio.NewReaderSize(f, 1<<20))
	for {
		var raw json.RawMessage
		if err := in.Decode(&raw); err == io.EOF {
			break
		} else if err != nil {
			return err
		}
		x, err := health.ReadResiduals(strings.NewReader(string(raw)))
		if err != nil {
			return err
		}
		if d := x.At.UTC().Truncate(24 * time.Hour); d != day {
			if !day.IsZero() {
				judge(d)
			}
			day = d
		}
		for _, s := range x.Samples() {
			partOf[s.Item] = s.Part
			hours[s.Item] = append(hours[s.Item], health.Day{At: x.At.UTC(), Value: s.Value})
			refs[s.Item] = health.Reference{Item: s.Item, Part: s.Part, Quantity: s.Quantity, Tolerance: s.Tolerance}
			if g, _, _ := strings.Cut(s.Item, ";"); !slices.Contains(stations[s.Part], g) {
				stations[s.Part] = append(stations[s.Part], g)
			}
		}
	}
	judge(day.Add(24 * time.Hour))
	fmt.Printf("%d measurements, %d parts found\n", len(refs), len(found))
	if *expect == "" {
		return nil
	}
	missed := 0
	for tag := range strings.SplitSeq(*expect, ",") {
		if tag == "-" {
			continue
		}
		if !found[partOf[tag]] {
			missed++
			fmt.Println("MISSED", tag)
		}
		delete(found, partOf[tag])
	}
	if missed > 0 || len(found) > 0 {
		return fmt.Errorf("%d missed, %d false", missed, len(found))
	}
	fmt.Println("PASS")
	return nil
}
