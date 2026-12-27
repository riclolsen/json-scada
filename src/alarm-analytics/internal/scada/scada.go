// Package scada holds the point, sample and alarm types shared by the
// analytics logic and its simulator.
package scada

import "time"

// Point is the part of a realtimeData document the analytics need.
type Point struct {
	ID          int    `json:"id"`
	Tag         string `json:"tag"`
	Description string `json:"description,omitempty"`
	Group1      string `json:"group1"`
	Group2      string `json:"group2,omitempty"`
	Group3      string `json:"group3,omitempty"`
	Digital     bool   `json:"digital"`
	Unit        string `json:"unit,omitempty"`
	Priority    int    `json:"priority"`
	AlarmState  int    `json:"alarmState"`
	IsEvent     bool   `json:"isEvent,omitempty"`
	StateOn     string `json:"stateOn,omitempty"`    // stateTextTrue
	HasCommand  bool   `json:"hasCommand,omitempty"` // commandOfSupervised not 0
	Forwarded   bool   `json:"forwarded,omitempty"`  // has protocolDestinations
	Input       bool   `json:"input,omitempty"`      // input of a calculation, soft-PLC or CIM-EMS binding
	Connection  int    `json:"connection"`
	// Protect is another reason to leave the point alone, "" when none.
	Protect    string  `json:"-"`
	Hysteresis float64 `json:"hysteresis,omitempty"`
	// Limits by level: hi, hihi, hihihi and lo, lolo, lololo; nil when not set.
	Hi [3]*float64 `json:"hi,omitzero"`
	Lo [3]*float64 `json:"lo,omitzero"`
	// InvalidAfter is invalidDetectTimeout in seconds, 0 when not used.
	InvalidAfter int `json:"invalidAfter,omitempty"`
	// Initial is the value at the start of a scenario, without alarm.
	Initial float64 `json:"initial"`
}

// HasLimits reports whether an alarm limit is set.
func (p *Point) HasLimits() bool {
	for i := range p.Hi {
		if p.Hi[i] != nil || p.Lo[i] != nil {
			return true
		}
	}
	return false
}

// Sample is one value as the protocol driver receives it.
type Sample struct {
	Time     time.Time // arrival at the driver
	Point    int
	Value    float64
	Invalid  bool
	Source   time.Time // zero when the device sends no time
	SourceOK bool      // the device declares its time valid
	GI       bool      // sent by an interrogation, not by a change
	Ref      int       // index of the sample in its scenario
}

// Alarm is an alarmsData document, with the fields the correlator reads.
type Alarm struct {
	ID       int
	Point    int
	Time     time.Time // timeTag: written by the processor
	Source   time.Time // timeTagAtSource, zero when absent
	SourceOK bool
	Value    float64
	Range    int // analog alarm level, 0 for a digital
	Active   bool
	Ref      int // sample that raised it; for scoring, never read by the correlator
}

// HistRow is a row of the PostgreSQL hist table.
type HistRow struct {
	Point     int
	Time      time.Time
	Value     float64
	Invalid   bool
	Integrity bool // flags bit 4: from an interrogation
	Analog    bool
	Source    time.Time
	SourceOK  bool
}
