// Package pipeline runs a scenario in memory, with a simulated clock,
// through the same steps as the real system.
package pipeline

import (
	"time"

	"alarm-analytics/internal/correlator"
	"alarm-analytics/internal/processor"
	"alarm-analytics/internal/scada"
	"alarm-analytics/internal/sim"
	"alarm-analytics/internal/topology"
)

// Processing is the time from the driver to alarmsData.
const Processing = 20 * time.Millisecond

// Alarms runs the samples through the processor model.
func Alarms(sc *sim.Scenario) ([]scada.Alarm, *processor.Model) {
	m := processor.New(sc.Site.Points)
	var made []*scada.Alarm
	for _, s := range sc.Samples {
		if r := m.Process(sc.Site.Points[s.Point], s, s.Time.Add(Processing)); r.Alarm != nil {
			made = append(made, r.Alarm)
		}
	}
	out := make([]scada.Alarm, len(made))
	for i, a := range made {
		out[i] = *a
	}
	return out, m
}

// Correlate feeds the alarms to a correlator.
func Correlate(sc *sim.Scenario, alarms []scada.Alarm, cfg correlator.Config, topo topology.Topology) []correlator.Incident {
	c := correlator.New(cfg, topo, sc.Site.Points)
	for _, l := range sc.Links {
		c.Reconnected(l.Connection, l.Time)
	}
	c.Add(alarms)
	return c.Incidents()
}
