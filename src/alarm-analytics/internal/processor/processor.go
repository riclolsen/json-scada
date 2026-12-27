// Package processor is a small model of the alarm rules of
// cs_data_processor: which samples raise an alarm, start a beep, write an SOE
// event or a hist row. It exists so that scenarios run in memory.
//
// It must follow ../../../cs_data_processor-go/process.go and limits.go. The
// protocol output of simrun checks it against the real processor.
package processor

import (
	"time"

	"alarm-analytics/internal/scada"
)

// Result is what one sample writes.
type Result struct {
	Updated bool // realtimeData was written
	Alarm   *scada.Alarm
	Hist    *scada.HistRow
	SOE     bool
	Beep    bool
}

type state struct {
	value         float64
	alarmed       bool
	rng           int
	invalid       bool
	source        time.Time
	alarmDisabled bool
	active        *scada.Alarm
}

// Counters are the database operations caused by the samples so far.
type Counters struct {
	Samples, Updated, Alarms, SOE, Beeps, Hist int
	// Writes counts every MongoDB write: the update of the driver, the
	// processed point, the beep point, the update counter, alarmsData, SOE
	// and hist.
	Writes int
}

// Model keeps the state of every point.
type Model struct {
	states map[int]*state
	nextID int
	Count  Counters
}

// New creates a model with every point at its initial value, valid and
// without alarm.
func New(points map[int]*scada.Point) *Model {
	m := &Model{states: make(map[int]*state, len(points)), nextID: 1}
	for id, p := range points {
		m.states[id] = &state{value: p.Initial}
	}
	return m
}

// Process handles a sample that reached the processor at now.
func (m *Model) Process(p *scada.Point, s scada.Sample, now time.Time) Result {
	m.Count.Samples++
	m.Count.Writes++ // sourceDataUpdate, by the driver
	st := m.states[p.ID]
	var r Result

	isSOE := p.Digital && !s.Source.IsZero()
	changed := s.Value != st.value
	eventOff := p.Digital && p.IsEvent && s.Value == 0
	alarmed := st.alarmed
	rng, escalated, rangeChanged := 0, false, false

	if p.Digital {
		if changed && !st.alarmDisabled && !eventOff {
			alarmed = true
		}
	} else if p.HasLimits() && !st.alarmDisabled {
		var normal bool
		rng, normal, escalated = alarmRange(p, s.Value, st.rng)
		if normal {
			alarmed = false
		}
		if rng != st.rng {
			rangeChanged = true
			if rng != 0 {
				alarmed = true
			}
			r.SOE = true
		}
	}
	if st.alarmDisabled && st.rng != 0 {
		rangeChanged = true
	}

	newAlarm := !st.alarmDisabled && alarmed && !eventOff &&
		(!st.alarmed || (p.Digital && (changed || isSOE)) || escalated)

	sourceChanged := !s.Source.IsZero() && !s.Source.Equal(st.source)
	r.Updated = isSOE || (changed && !(p.Digital && p.IsEvent)) || sourceChanged || s.Invalid != st.invalid
	if isSOE && !st.alarmDisabled && !eventOff {
		r.SOE = true
	}
	if !r.Updated {
		return r
	}
	m.Count.Updated++

	if !st.alarmDisabled {
		r.Beep = (alarmed && isSOE && p.IsEvent && s.Value != 0) ||
			(alarmed && !p.IsEvent && p.Digital) ||
			(alarmed && !st.alarmed) || (alarmed && escalated)
		if r.Beep {
			m.Count.Beeps++
			m.Count.Writes++
		}
		if p.Digital {
			m.Count.Writes++ // update counter
		}
	}

	if (p.Digital && !eventOff && (changed || newAlarm)) || (!p.Digital && rangeChanged) {
		m.Count.Writes++ // ends the earlier alarms of the point
		if st.active != nil {
			st.active.Active = false
			st.active = nil
		}
	}
	if (p.Digital && !eventOff && newAlarm) || (!p.Digital && rangeChanged && rng != 0 && !st.alarmDisabled) {
		r.Alarm = &scada.Alarm{
			ID: m.nextID, Point: p.ID, Time: now, Source: s.Source, SourceOK: s.SourceOK,
			Value: s.Value, Range: rng, Active: true, Ref: s.Ref,
		}
		if p.Digital {
			r.Alarm.Active = DigitalActive(p, s.Value)
		}
		if r.Alarm.Active {
			st.active = r.Alarm
		}
		m.nextID++
		m.Count.Alarms++
		m.Count.Writes++
	}
	if r.SOE {
		m.Count.SOE++
		m.Count.Writes++
	}

	r.Hist = &scada.HistRow{
		Point: p.ID, Time: s.Time, Value: s.Value, Invalid: s.Invalid, Integrity: s.GI,
		Analog: !p.Digital, Source: s.Source, SourceOK: s.SourceOK,
	}
	m.Count.Hist++
	m.Count.Writes++

	if !eventOff || (st.invalid && !s.Invalid) {
		if !(eventOff && st.alarmed && st.value != 0) {
			st.value = s.Value
			st.source = s.Source
		}
		st.invalid = s.Invalid
		st.rng = rng
		st.alarmed = alarmed && !st.alarmDisabled
		m.Count.Writes++ // processed point
	}
	return r
}

// SetAlarmDisabled shelves or releases a point, as server_realtime_auth and
// the analytics service do.
func (m *Model) SetAlarmDisabled(id int, v bool) {
	st := m.states[id]
	st.alarmDisabled = v
	if v {
		st.alarmed = false
	}
	m.Count.Writes++
}

// AlarmDisabled reports the state of a point.
func (m *Model) AlarmDisabled(id int) bool { return m.states[id].alarmDisabled }

// Value is the current value of a point.
func (m *Model) Value(id int) float64 { return m.states[id].value }

// ActiveAlarm is the active alarm of a point, nil when it has none.
func (m *Model) ActiveAlarm(id int) *scada.Alarm { return m.states[id].active }

// InsertAlarm is the alarm the service inserts when a digital point is
// released while in its alarm state (plan, section 3.5).
func (m *Model) InsertAlarm(p *scada.Point, now time.Time, ref int) *scada.Alarm {
	st := m.states[p.ID]
	a := &scada.Alarm{ID: m.nextID, Point: p.ID, Time: now, Value: st.value, Active: true, Ref: ref}
	m.nextID++
	st.alarmed = true
	st.active = a
	m.Count.Alarms++
	m.Count.Writes += 3 // alarm, alarmed, beep
	return a
}

// DigitalActive reports whether the value is the alarm state of a digital
// point. Points that alarm on any change (alarmState 2 or 3) are never active.
func DigitalActive(p *scada.Point, value float64) bool {
	return (p.AlarmState == 0 || p.AlarmState == 1) && value == float64(p.AlarmState)
}

// AlarmRangeOf is the alarm level a value has without history.
func AlarmRangeOf(p *scada.Point, value float64) int { return level(p, value, 0, false) }

func level(p *scada.Point, value, offset float64, inclusive bool) int {
	for i := len(p.Hi) - 1; i >= 0; i-- {
		if l := p.Hi[i]; l != nil && (value > *l+offset || (inclusive && value == *l+offset)) {
			return i + 1
		}
	}
	for i := len(p.Lo) - 1; i >= 0; i-- {
		if l := p.Lo[i]; l != nil && (value < *l-offset || (inclusive && value == *l-offset)) {
			return -(i + 1)
		}
	}
	return 0
}

func alarmRange(p *scada.Point, value float64, prev int) (rng int, normal, escalated bool) {
	entry := level(p, value, p.Hysteresis, false)
	hold := level(p, value, -p.Hysteresis, true)
	switch {
	case entry != 0 && (prev == 0 || (entry > 0) != (prev > 0) || abs(entry) > abs(prev)):
		rng, escalated = entry, true
	case prev > 0:
		rng = min(max(hold, 0), prev)
	case prev < 0:
		rng = max(min(hold, 0), prev)
	}
	return rng, rng == 0 && (hold == 0 || prev != 0), escalated
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
