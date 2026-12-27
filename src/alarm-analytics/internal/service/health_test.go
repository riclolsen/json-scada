/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package service

import (
	"context"
	"fmt"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"go.mongodb.org/mongo-driver/v2/bson"

	"alarm-analytics/internal/health"
	"alarm-analytics/internal/sim"
	"alarm-analytics/internal/store"
	"alarm-analytics/internal/testdb"
)

// finish works until nothing is left to do.
func finish(t *testing.T, h *Health, now time.Time) {
	t.Helper()
	for {
		more, err := h.step(context.Background(), now)
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			return
		}
	}
}

// Signals of a month with faults and traps, hour by hour: the statistics and
// the findings must be those of the memory model.
func TestHealthOfAMonth(t *testing.T) {
	db, conn, ctx := store.Mongo{DB: testdb.Mongo(t)}, testdb.Postgres(t), context.Background()
	pairs, days := 14, 30
	if n, err := strconv.Atoi(os.Getenv("JSALARM_PAIRS")); err == nil {
		pairs = n
	}
	start := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	byTag := map[string][]health.Row{}
	var rows [][]any
	analog := pgtype.Bits{Bytes: []byte{0x20}, Len: 8, Valid: true}
	answers, err := sim.Signals(11, pairs, start, days, func(r sim.SignalRow) error {
		r.Time, r.Source = r.Time.Truncate(time.Millisecond), r.Source.Truncate(time.Millisecond)
		byTag[r.Tag] = append(byTag[r.Tag], health.Row{Time: r.Time, Value: r.Value, Source: r.Source})
		rows = append(rows, []any{r.Tag, r.Time, r.Value, r.Source, analog})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "SELECT create_hypertable('hist', 'time_tag', chunk_time_interval => INTERVAL '1 day')"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.CopyFrom(ctx, pgx.Identifier{"hist"}, []string{"tag", "time_tag", "value", "time_tag_at_source", "flags"},
		pgx.CopyFromRows(rows)); err != nil {
		t.Fatal(err)
	}
	for k, a := range answers {
		for _, tag := range []string{a.Tag, a.Reference} {
			if _, err := conn.Exec(ctx, `INSERT INTO realtime_data VALUES ($1::text, now(), jsonb_build_object('_id', 1, 'type', 'analog',
				'origin', 'supervised', 'group1', 'S1', 'group2', $2::text, 'protocolSourceConnectionNumber', $3::int))`,
				tag, "BAY"+strconv.Itoa(k), k+1); err != nil {
				t.Fatal(err)
			}
		}
	}

	pg, err := store.OpenPG(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	h := NewHealth(db, pg)
	trackers := make([]health.Tracker, pairs)
	memory := map[string][]health.Hour{}
	for tag, r := range byTag {
		slices.SortFunc(r, func(a, b health.Row) int { return a.Time.Compare(b.Time) })
		i := 0
		for n := range days * 24 {
			at, k := start.Add(time.Duration(n)*time.Hour), i
			for k < len(r) && r[k].Time.Before(at.Add(time.Hour)) {
				k++
			}
			memory[tag] = append(memory[tag], health.Summarize(at, r[i:k]))
			i = k
		}
	}
	want := map[string]bool{}
	seen := 0
	for n := range days*24 - 1 { // the last hour has no row after it
		at := start.Add(time.Duration(n) * time.Hour)
		for k, a := range answers {
			trackers[k].Config = health.Default()
			for _, c := range trackers[k].Add(memory[a.Tag][n], memory[a.Reference][n]) {
				key := findingID(c.Kind, []string{a.Tag, a.Reference}[c.Point])
				if c.Kind == health.Clock {
					key = findingID(c.Kind, fmt.Sprintf("%d|", k+1))
				}
				seen++
				if c.Ended {
					delete(want, key)
				} else {
					want[key] = true
				}
			}
		}
		if n < 13*24 {
			continue // summarized together, later
		}
		if n == 20*24 { // a restart in between changes nothing
			h = NewHealth(db, pg)
		}
		finish(t, h, at.Add(time.Hour+settleHour))
		known, err := db.Findings(ctx)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for id, f := range known {
			if f.Status == store.FindingOpen {
				got[id] = true
			}
		}
		if !maps.Equal(got, want) {
			t.Fatalf("hour %d: findings %v, want %v", n, got, want)
		}
	}
	if seen < 3 {
		t.Errorf("only %d changes: the test shows nothing", seen)
	}
	stored, err := pg.Hours(ctx, slices.Collect(maps.Keys(byTag)), start, start.AddDate(0, 0, days))
	if err != nil {
		t.Fatal(err)
	}
	same := func(a, b float64) bool { return math.Abs(a-b) <= 1e-6*max(1, math.Abs(a)) }
	bad := 0
	for tag, hours := range memory {
		i := 0
		for _, m := range hours[:len(hours)-1] {
			if m.Samples == 0 {
				continue
			}
			if i >= len(stored[tag]) {
				t.Fatalf("%s: hours are missing", tag)
			}
			s := stored[tag][i]
			i++
			if !s.At.Equal(m.At) || s.Samples != m.Samples || s.Spikes != m.Spikes || s.Timed != m.Timed || !same(s.Noise, m.Noise) ||
				!same(s.Step, m.Step) || !same(s.Avg, m.Avg) || !same(s.Min, m.Min) || !same(s.Max, m.Max) ||
				!same(s.Clock, m.Clock) || !same(s.Spread, m.Spread) {
				if bad++; bad < 5 {
					t.Errorf("%s: memory %+v, PostgreSQL %+v", tag, m, s)
				}
			}
		}
	}

	// installed at the end of the month: it finds the faults that began before
	if _, err := conn.Exec(ctx, "TRUNCATE analytics.signal_stats, analytics.signal_hours"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB.Collection(store.FindingsCollection).DeleteMany(ctx, bson.M{}); err != nil {
		t.Fatal(err)
	}
	finish(t, NewHealth(db, pg), start.AddDate(0, 0, days).Add(-time.Hour+settleHour))
	known, err := db.Findings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for id := range want {
		if known[id].Status != store.FindingOpen {
			t.Errorf("installed late: %s not found", id)
		}
	}
	for id := range known {
		if !want[id] && known[id].Status == store.FindingOpen {
			t.Errorf("installed late: %s should not be there", id)
		}
	}
}

// What a person decides about a finding stays.
func TestFindingsAndPeople(t *testing.T) {
	db, conn, ctx := store.Mongo{DB: testdb.Mongo(t)}, testdb.Postgres(t), context.Background()
	start := time.Now().UTC().Truncate(time.Hour).Add(-6 * time.Hour)
	set := func(offset int, from, hours int) {
		t.Helper()
		if _, err := conn.Exec(ctx, `INSERT INTO hist (tag, time_tag, value, time_tag_at_source, flags)
			SELECT 'P' || p, t + p * interval '1 ms', extract(minute FROM t), t + p * interval '1 ms' - $1 * interval '1 second', B'00100000'
			FROM generate_series(1, 3) p, generate_series($2::timestamptz, $2::timestamptz + $3 * interval '1 hour' - interval '1 minute', interval '1 minute') t`,
			offset, start.Add(time.Duration(from)*time.Hour), hours); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := conn.Exec(ctx, `INSERT INTO realtime_data SELECT 'P' || p, now(), jsonb_build_object('_id', p, 'type', 'analog',
		'group1', 'S' || p, 'protocolSourceConnectionNumber', 7, 'protocolSourceCommonAddress', 4) FROM generate_series(1, 3) p`); err != nil {
		t.Fatal(err)
	}
	pg, err := store.OpenPG(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	h := NewHealth(db, pg)
	at := func(hour int) time.Time { return start.Add(time.Duration(hour)*time.Hour + settleHour) }
	one := func() store.Finding {
		t.Helper()
		all, err := db.Findings(ctx)
		if err != nil || len(all) != 1 {
			t.Fatalf("%v, findings %+v, want one for the device", err, all)
		}
		return all["clock|7|4"]
	}
	status := func(set bson.M) {
		t.Helper()
		if _, err := db.DB.Collection(store.FindingsCollection).UpdateOne(ctx, bson.M{}, bson.M{"$set": set}); err != nil {
			t.Fatal(err)
		}
	}

	set(90, 0, 4)
	finish(t, h, at(3))
	f := one()
	if f.Points != 3 || f.Value != 90 || f.Status != store.FindingOpen || len(f.Group1List) != 3 || f.PointKey != 1 {
		t.Fatalf("%+v", f)
	}
	status(bson.M{"status": store.FindingAccepted, "note": "in repair"})
	set(0, 4, 1)
	finish(t, h, at(4)) // hour 3 still has the fault
	if f = one(); f.Status != store.FindingAccepted || f.Note != "in repair" {
		t.Fatalf("%+v", f)
	}
	set(0, 5, 3)
	finish(t, h, at(6))
	if f = one(); f.Status != store.FindingResolved || f.ResolvedAt == nil {
		t.Fatalf("%+v, want it resolved", f)
	}
	set(-40, 8, 5)
	finish(t, h, at(10))
	if f = one(); f.Status != store.FindingOpen || f.Note != "" || f.Value != -40 {
		t.Fatalf("%+v, want a new one", f)
	}
	until := at(11).Add(-time.Minute)
	status(bson.M{"status": store.FindingIgnored, "ignoredUntil": at(20)})
	finish(t, h, at(11))
	if f = one(); f.Status != store.FindingIgnored || !f.LastSeen.Equal(start.Add(11*time.Hour)) {
		t.Fatalf("%+v, want it ignored", f)
	}
	status(bson.M{"ignoredUntil": until})
	finish(t, h, at(12))
	if f = one(); f.Status != store.FindingOpen {
		t.Fatalf("%+v, want it shown again", f)
	}
}
