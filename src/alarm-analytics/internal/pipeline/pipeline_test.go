package pipeline_test

import (
	"reflect"
	"testing"
	"time"

	"alarm-analytics/internal/chatter"
	"alarm-analytics/internal/correlator"
	"alarm-analytics/internal/pipeline"
	"alarm-analytics/internal/score"
	"alarm-analytics/internal/sim"
)

func sites(t *testing.T) []*sim.Site {
	t.Helper()
	d, err := sim.Demo()
	if err != nil {
		t.Fatal(err)
	}
	s, err := sim.Svedala()
	if err != nil {
		t.Fatal(err)
	}
	return []*sim.Site{d, s}
}

func enforce() chatter.Config {
	c := chatter.DefaultConfig()
	c.Mode = chatter.Enforce
	return c
}

// The same seed gives the same result, whatever ran before.
func TestRepeatable(t *testing.T) {
	for _, site := range sites(t) {
		for _, spec := range sim.Catalogue() {
			a, b := spec.Build(site, 7), spec.Build(site, 7)
			if !reflect.DeepEqual(a.Samples, b.Samples) || !reflect.DeepEqual(a.Answer, b.Answer) {
				t.Errorf("%s on %s: the scenario changes", spec.Name, site.Name)
			}
			if spec.Group == "chatter" {
				x := pipeline.Chatter(a, enforce(), chatter.DefaultRule(), pipeline.DefaultTiming())
				y := pipeline.Chatter(b, enforce(), chatter.DefaultRule(), pipeline.DefaultTiming())
				if !reflect.DeepEqual(x.Steps, y.Steps) || !reflect.DeepEqual(x.Alarms, y.Alarms) {
					t.Errorf("%s on %s: the suppression changes", spec.Name, site.Name)
				}
			}
			topo, err := sim.Topology("cim", sim.DefaultWeights(), a.Site, 7)
			if err != nil {
				t.Fatal(err)
			}
			alarms, _ := pipeline.Alarms(a)
			x := pipeline.Correlate(a, alarms, correlator.Default(), topo)
			if y := pipeline.Correlate(b, alarms, correlator.Default(), topo); !reflect.DeepEqual(x, y) {
				t.Errorf("%s on %s: the incidents change", spec.Name, site.Name)
			}
		}
	}
}

// The chatter targets of the plan, on a few seeds. simrun report uses many.
func TestChatterTargets(t *testing.T) {
	for _, site := range sites(t) {
		for _, spec := range sim.Catalogue() {
			if spec.Group != "chatter" {
				continue
			}
			var s score.Chatter
			for seed := uint64(1); seed <= 3; seed++ {
				sc := spec.Build(site, seed)
				r := pipeline.Chatter(sc, enforce(), chatter.DefaultRule(), pipeline.DefaultTiming())
				s.Add(score.ScoreChatter(sc, r, enforce(), chatter.DefaultRule(), 30*time.Second))
			}
			if s.Throttled != s.Over || s.Late+s.Normal+s.Protected+s.WrongFinal+s.MissingAlarm+s.StillOpen != 0 {
				t.Errorf("%s on %s: %+v", spec.Name, site.Name, s)
			}
			if s.Writes > s.WritesBefore {
				t.Errorf("%s on %s: suppression adds writes, %d instead of %d", spec.Name, site.Name, s.Writes, s.WritesBefore)
			}
		}
	}
}

// Observing changes nothing for the drivers and the processor.
func TestObserveHasNoEffect(t *testing.T) {
	spec, err := sim.Find("chatter-steady")
	if err != nil {
		t.Fatal(err)
	}
	sc := spec.Build(sites(t)[0], 1)
	c := enforce()
	c.Mode = chatter.Observe
	r := pipeline.Chatter(sc, c, chatter.DefaultRule(), pipeline.DefaultTiming())
	if r.Sent != r.Offered || len(r.Applied) != 0 || len(r.Steps) == 0 {
		t.Fatalf("sent %d of %d, %d applied, %d steps", r.Sent, r.Offered, len(r.Applied), len(r.Steps))
	}
}

// A floor for the correlator with a CIM network, on a few seeds.
func TestIncidentTargets(t *testing.T) {
	for _, name := range []string{"trip-supply", "trip-busbar", "trip-transformer"} {
		spec, err := sim.Find(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, site := range sites(t) {
			var s score.Incidents
			for seed := uint64(1); seed <= 20; seed++ {
				sc := spec.Build(site, seed)
				topo, err := sim.Topology("cim", sim.DefaultWeights(), sc.Site, seed)
				if err != nil {
					t.Fatal(err)
				}
				alarms, _ := pipeline.Alarms(sc)
				s.Add(score.ScoreIncidents(sc, alarms, pipeline.Correlate(sc, alarms, correlator.Default(), topo), correlator.Default().OpenAt))
			}
			if s.Precision() < 0.93 || s.Recall() < 0.88 || s.Top3Rate() < 0.9 || s.HighWrong > 0 {
				t.Errorf("%s on %s: right pairs %.3f, found %.3f, cause %.3f, high but wrong %d", name, site.Name,
					s.Precision(), s.Recall(), s.Top3Rate(), s.HighWrong)
			}
		}
	}
}
