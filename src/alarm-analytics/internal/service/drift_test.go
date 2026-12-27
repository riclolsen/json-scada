/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */
package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"alarm-analytics/internal/store"
	"alarm-analytics/internal/testdb"
)

// Two drifts, one against the state estimator and one against a second sensor
// of the equipment, are found, stay after a restart and end.
func TestDriftAgainstReferences(t *testing.T) {
	db, conn, ctx := store.Mongo{DB: testdb.Mongo(t)}, testdb.Postgres(t), context.Background()
	const days, begin, repaired = 29, 16, 23 // days
	start := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO hist (tag, time_tag, value, flags) SELECT 'X', t, 1, B'00100000'
		FROM generate_series($1::timestamptz, $1::timestamptz + $2 * interval '1 day', interval '30 minutes') t`, start, days)
	exec(`INSERT INTO realtime_data SELECT tag, now(), jsonb_build_object('_id', id, 'type', 'analog', 'group1', g, 'description', 'about ' || tag)
		FROM (VALUES ('X', 1, 'S0'), ('A;P', 2, 'A'), ('B;P', 3, 'B'), ('C;V', 4, 'C'), ('T1A', 5, 'S1'), ('T1B', 6, 'S2')) v(tag, id, g)`)
	model := func(name string) string {
		return `{"format":"json-scada-data-model/1","name":"` + name + `","attributes":[{"name":"rated"},{"name":"a"},{"name":"b"},
			{"name":"diff","expression":"a - b","unit":"°C","residual":true},{"name":"sum","expression":"a + b"}],
			"instances":[{"assetId":"T1","bindings":{"a":"T1A","b":"T1B"}},{"assetId":"T2","bindings":{"a":"T2A","b":"T2B"}}]}`
	}
	exec(fmt.Sprintf(`CREATE SCHEMA models;
		CREATE VIEW models.pair_model AS SELECT 'json-scada-data-model/1'::text AS format, 'pair'::text AS name, '%s'::jsonb AS spec;
		CREATE VIEW models.broken_model AS SELECT 'json-scada-data-model/1'::text AS format, 'broken'::text AS name, '%s'::jsonb AS spec;
		CREATE TABLE models.pair_history AS SELECT 'T' || n AS asset_id, t AS time, 80::float8 AS a,
			0.3 + 0.1 * sin(extract(epoch FROM t)) + CASE WHEN n = 1 AND t >= '%s' AND t < '%s' THEN 1.6 ELSE 0 END AS diff
		FROM generate_series(1, 2) n, generate_series('%s'::timestamptz, '%[5]s'::timestamptz + interval '%d days', interval '20 minutes') t`,
		model("pair"), model("broken"), start.AddDate(0, 0, begin).Format(time.RFC3339), start.AddDate(0, 0, repaired).Format(time.RFC3339),
		start.Format(time.RFC3339), days))
	if _, err := db.DB.Collection("protocolConnections").InsertOne(ctx, bson.M{"protocolDriver": "CIM-EMS", "protocolConnectionNumber": 7.0, "name": "Network"}); err != nil {
		t.Fatal(err)
	}
	files := db.DB.GridFSBucket(options.GridFSBucket().SetName("cimArtifacts"))
	report := func(at time.Time) {
		t.Helper()
		var ms []bson.M
		for i, tag := range []string{"A;P", "B;P", "C;V"} {
			v := 0.4 * math.Sin(float64(at.Unix()/3600*int64(i+2)))
			if d := at.Sub(start).Hours() / 24; tag == "A;P" && d >= begin && d < repaired {
				v += 6
			}
			ms = append(ms, bson.M{"tag": tag, "element": []string{"L1", "L1", "BUS"}[i], "quantity": tag[2:], "measured": 100 + v, "estimated": 100.0, "sigma": 2.0})
		}
		data, _ := json.Marshal(bson.M{"snapshotTime": strings.Replace(at.Format("2006-01-02T15:04:05-07:00"), "T", " ", 1), "measurements": ms})
		id, err := files.UploadFromStream(ctx, "se_residuals_7.json", bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		c := db.DB.Collection("cimArtifacts.files")
		if _, err := c.DeleteMany(ctx, bson.M{"_id": bson.M{"$ne": id}}); err != nil {
			t.Fatal(err)
		}
		if _, err := c.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"kind": "se-residuals", "connectionNumber": 7}}); err != nil {
			t.Fatal(err)
		}
	}
	pg, err := store.OpenPG(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	h := NewHealth(db, pg)
	const estimator, second = "drift|cim|7|A;P", "drift|model|models.pair.diff|T1"
	first := map[string]float64{}
	for hour := range days*24 - 1 {
		at := start.Add(time.Duration(hour) * time.Hour)
		if hour == 20*24 {
			h = NewHealth(db, pg)
		}
		if hour%3 != 2 {
			continue // several hours at once, with the report of the last one
		}
		report(at.Add(time.Hour + time.Minute))
		finish(t, h, at.Add(time.Hour+settleHour))
		if hour%24 != 23 {
			continue
		}
		known, err := db.Findings(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for id, f := range known {
			if id != estimator && id != second {
				t.Fatalf("day %d: %+v should not be there", hour/24, f)
			}
			if f.Status == store.FindingOpen && first[id] == 0 {
				first[id] = float64(hour+1) / 24
			}
		}
	}
	known, err := db.Findings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for id, tag := range map[string]string{estimator: "A;P", second: "T1A"} {
		f := known[id]
		if first[id] < begin+1 || first[id] > begin+6 || f.Status != store.FindingResolved || f.ResolvedAt.After(start.AddDate(0, 0, repaired+6)) ||
			f.Tag != tag || f.Reference == nil || !f.Since.Equal(start.AddDate(0, 0, begin)) {
			t.Errorf("found on day %v: %+v %+v", first[id], f, f.Reference)
		}
	}
	if r := *known[estimator].Reference; r != (store.FindingReference{Source: "cim|7", Item: "A;P", Name: "Network", Unit: "MW"}) {
		t.Errorf("%+v", r)
	}
	if r := *known[second].Reference; r.Name != "T1: diff (models.pair)" || r.Unit != "°C" || len(known[second].Group1List) != 2 {
		t.Errorf("%+v %+v", r, known[second])
	}
	if !strings.Contains(h.Status.Reference, "models.broken") {
		t.Errorf("the broken model is not reported: %q", h.Status.Reference)
	}
}

// A sensor that is repaired after many weeks is good: the weeks of the fault
// are not what is usual.
func TestRepairedAfterALongTime(t *testing.T) {
	db, conn, ctx := store.Mongo{DB: testdb.Mongo(t)}, testdb.Postgres(t), context.Background()
	pg, err := store.OpenPG(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	if err := pg.EnsureStats(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	day := func(ago int) time.Time { return now.AddDate(0, 0, -ago) }
	insert := func(from, to int, offset float64) {
		t.Helper()
		if _, err := conn.Exec(ctx, `INSERT INTO analytics.reference_stats SELECT 'cim|1', 'A;P', h, $3 + 0.1 * sin(extract(epoch FROM h)), 0.5, 'L|P', 'P'
			FROM generate_series($1::timestamptz, $2::timestamptz - interval '1 hour', interval '3 hours') h`, day(from), day(to), offset); err != nil {
			t.Fatal(err)
		}
	}
	insert(59, 6, 5) // the fault, longer than the statistics are kept
	insert(6, 0, 0)
	h := NewHealth(db, pg)
	judge := func() int {
		t.Helper()
		if h.known, err = db.Findings(ctx); err != nil {
			t.Fatal(err)
		}
		found := map[string]store.Finding{}
		if err := h.judgeDrift(ctx, now, found, map[string]bool{}); err != nil {
			t.Fatal(err)
		}
		return len(found)
	}
	resolved := day(4)
	f := store.Finding{ID: "drift|cim|1|A;P", Kind: "drift", Since: day(70), Usual: 0, Value: 5, Reference: &store.FindingReference{Source: "cim|1", Item: "A;P"}}
	if err := db.OpenFinding(ctx, f); err != nil {
		t.Fatal(err)
	}
	if err := db.ResolveFinding(ctx, f.ID, resolved); err != nil {
		t.Fatal(err)
	}
	if n := judge(); n != 0 {
		t.Error("the repaired sensor is reported")
	}
	if _, err := db.DB.Collection(store.FindingsCollection).DeleteMany(ctx, bson.M{}); err != nil {
		t.Fatal(err)
	}
	if n := judge(); n != 1 {
		t.Error("without the old finding it should look like a drift: the test shows nothing")
	}
}
