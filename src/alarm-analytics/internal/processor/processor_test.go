package processor

import (
	"testing"
	"time"

	"alarm-analytics/internal/scada"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func model(p *scada.Point) *Model { return New(map[int]*scada.Point{p.ID: p}) }

func sample(v float64, sec int, source bool) scada.Sample {
	s := scada.Sample{Point: 1, Value: v, Time: t0.Add(time.Duration(sec) * time.Second)}
	if source {
		s.Source, s.SourceOK = s.Time, true
	}
	return s
}

func TestDigitalAlarms(t *testing.T) {
	for _, c := range []struct {
		name    string
		point   scada.Point
		source  bool
		values  []float64
		alarms  int
		current bool // an active alarm at the end
	}{
		{"both directions raise an alarm", scada.Point{AlarmState: 1}, true, []float64{1, 0}, 2, false},
		{"active in the alarm state", scada.Point{AlarmState: 1}, true, []float64{1}, 1, true},
		{"alarm state 2 is never active", scada.Point{AlarmState: 2}, true, []float64{1}, 1, false},
		{"a repeated event raises another alarm", scada.Point{AlarmState: 1}, true, []float64{1, 1}, 2, true},
		{"a repeated value without event time does not", scada.Point{AlarmState: 1}, false, []float64{1, 1}, 1, true},
		{"the OFF of an event is not an alarm", scada.Point{AlarmState: 1, IsEvent: true}, true, []float64{1, 0}, 1, true},
		{"an event without event time is not an alarm", scada.Point{AlarmState: 1, IsEvent: true}, false, []float64{1}, 0, false},
	} {
		p := c.point
		p.ID, p.Digital = 1, true
		m := model(&p)
		for i, v := range c.values {
			m.Process(&p, sample(v, i, c.source), t0.Add(time.Duration(i)*time.Second))
		}
		if m.Count.Alarms != c.alarms || (m.ActiveAlarm(1) != nil) != c.current {
			t.Errorf("%s: %d alarms, active %v", c.name, m.Count.Alarms, m.ActiveAlarm(1))
		}
	}
}

func TestAnalogLimits(t *testing.T) {
	hi, hihi := 100.0, 110.0
	p := &scada.Point{ID: 1, Hysteresis: 2, Hi: [3]*float64{&hi, &hihi}, Initial: 90}
	m := model(p)
	for i, c := range []struct {
		value  float64
		alarm  bool
		active bool
	}{
		{101, false, false}, // inside the hysteresis
		{103, true, true},
		{99, false, true}, // held by the hysteresis
		{113, true, true}, // escalated
		{105, true, true}, // back to the first level
		{97, false, false},
	} {
		r := m.Process(p, sample(c.value, i, false), t0)
		if (r.Alarm != nil) != c.alarm || (m.ActiveAlarm(1) != nil) != c.active {
			t.Errorf("value %g: alarm %v, active %v", c.value, r.Alarm != nil, m.ActiveAlarm(1) != nil)
		}
	}
}

func TestShelvedPointIsQuiet(t *testing.T) {
	p := &scada.Point{ID: 1, Digital: true, AlarmState: 1}
	m := model(p)
	m.SetAlarmDisabled(1, true)
	for i := range 10 {
		m.Process(p, sample(float64((i+1)%2), i, true), t0)
	}
	if m.Count.Alarms+m.Count.Beeps+m.Count.SOE != 0 || m.Count.Hist != 10 {
		t.Fatalf("%+v", m.Count)
	}
}
