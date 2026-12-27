package srvapp

// Source transparency: what the master gets is what the source sent.

import (
	"testing"
	"time"

	"github.com/riclolsen/go-iecp5/asdu"

	"iec60870-5/internal/model"
)

func bp(b bool) *bool       { return &b }
func fp(f float64) *float64 { return &f }

func TestSourceQualityForwarded(t *testing.T) {
	cases := []struct {
		name string
		p    model.RtDataPoint
		want string // IV NT SB BL OV
	}{
		{"point without source quality yet: invalid is IV", model.RtDataPoint{Invalid: true}, "IV"},
		{"good", model.RtDataPoint{InvalidAtSource: bp(false)}, ""},
		{"scan off before the processor handled it", model.RtDataPoint{Invalid: true, NotTopicalAtSource: true, BlockedAtSource: true}, "IVNTBL"},
		{"scan off", model.RtDataPoint{Invalid: true, InvalidAtSource: bp(true), NotTopicalAtSource: true, BlockedAtSource: true}, "IVNTBL"},
		{"IV from source", model.RtDataPoint{Invalid: true, InvalidAtSource: bp(true)}, "IV"},
		{"NT from source", model.RtDataPoint{Invalid: true, InvalidAtSource: bp(false), NotTopicalAtSource: true}, "NT"},
		{"SB from source", model.RtDataPoint{InvalidAtSource: bp(false), SubstitutedAtSource: true}, "SB"},
		{"SB by the operator", model.RtDataPoint{InvalidAtSource: bp(false), Substituted: true}, "SB"},
		{"operator's value hides the source's IV", model.RtDataPoint{InvalidAtSource: bp(true), NotTopicalAtSource: true, Substituted: true}, "SB"},
		{"operator's value marked invalid", model.RtDataPoint{Invalid: true, InvalidAtSource: bp(false), Substituted: true}, "IVSB"},
		{"BL from source", model.RtDataPoint{InvalidAtSource: bp(false), BlockedAtSource: true}, "BL"},
		{"OV", model.RtDataPoint{Invalid: true, InvalidAtSource: bp(false), Overflow: true}, "OV"},
		{"link lost / stale: NT", model.RtDataPoint{Invalid: true, InvalidAtSource: bp(false)}, "NT"},
		{"DP 00 without IV: no flag", model.RtDataPoint{Invalid: true, Transient: true, InvalidAtSource: bp(false), DoublePointState: fp(0)}, ""},
		{"DP 11 without IV: no flag", model.RtDataPoint{Invalid: true, Transient: true, InvalidAtSource: bp(false), DoublePointState: fp(3)}, ""},
	}
	for _, c := range cases {
		q, _ := SourceQuality(&c.p)
		got := ""
		for _, f := range []struct {
			on bool
			s  string
		}{{q.Invalid, "IV"}, {q.NonTopical, "NT"}, {q.Substituted, "SB"}, {q.Blocked, "BL"}, {q.Overflow, "OV"}} {
			if f.on {
				got += f.s
			}
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDoublePointSentAsReceived(t *testing.T) {
	for _, c := range []struct {
		state, kconv1 float64
		asdu          int
		value         float64
		want          asdu.DoublePoint
		iv            bool
	}{
		{0, 1, 31, 1, asdu.DPIIndeterminateOrIntermediate, false},
		{3, 1, 31, 0, asdu.DPIIndeterminate, false},
		{1, 1, 31, 0, asdu.DPIDeterminedOff, false},
		{2, 1, 31, 1, asdu.DPIDeterminedOn, false},
		{2, -1, 31, 1, asdu.DPIDeterminedOff, false},
		{3, -1, 3, 0, asdu.DPIIndeterminate, false},
	} {
		p := &model.RtDataPoint{Value: c.value, Invalid: c.state == 0 || c.state == 3, Transient: c.state == 0 || c.state == 3,
			InvalidAtSource: bp(false), DoublePointState: fp(c.state)}
		dst := &model.ProtocolDestination{ObjectAddress: 100, ASDU: model.U32(c.asdu), KConv1: c.kconv1}
		io := destInfoObj(p, dst, c.asdu, nil)
		dp := io.Info.(asdu.DoublePointInfo)
		if dp.Value != c.want || (dp.Qds&asdu.QDSInvalid != 0) != c.iv {
			t.Errorf("state %v kconv1 %v: sent %v qds %v, want %v", c.state, c.kconv1, dp.Value, dp.Qds, c.want)
		}
	}
	// a single point destination cannot carry 00 / 11: IV
	p := &model.RtDataPoint{Value: 1, Invalid: true, Transient: true, InvalidAtSource: bp(false), DoublePointState: fp(0)}
	io := destInfoObj(p, &model.ProtocolDestination{ObjectAddress: 1, ASDU: 30, KConv1: 1}, 30, nil)
	if sp := io.Info.(asdu.SinglePointInfo); sp.Qds&asdu.QDSInvalid == 0 {
		t.Errorf("single point of a DP at 00 sent without IV")
	}
}

// An operator's value is what the master gets, not the state the source sent
// before it.
func TestOperatorValueOfDoublePoint(t *testing.T) {
	dst := &model.ProtocolDestination{ObjectAddress: 100, ASDU: 31, KConv1: 1}
	for _, p := range []*model.RtDataPoint{
		{Value: 0, InvalidAtSource: bp(false), DoublePointState: fp(2)},
		{Value: 0, Substituted: true, InvalidAtSource: bp(false), DoublePointState: fp(3)},
	} {
		io := destInfoObj(p, dst, 31, nil)
		if dp := io.Info.(asdu.DoublePointInfo); dp.Value != asdu.DPIDeterminedOff {
			t.Errorf("sent %v, want off", dp.Value)
		}
	}
}

func TestInvalidTimeMarked(t *testing.T) {
	tm := time.Date(2026, 12, 18, 10, 0, 0, 123000000, time.UTC)
	p := &model.RtDataPoint{TimeTagAtSource: &tm, TimeTagAtSourceOk: bp(false), InvalidAtSource: bp(false)}
	if tt := destTimeTag(p, &model.ProtocolDestination{}); tt == nil || !asdu.IsTimeInvalid(*tt) {
		t.Fatalf("time not marked invalid: %v", tt)
	}
	p.TimeTagAtSourceOk = bp(true)
	if tt := destTimeTag(p, &model.ProtocolDestination{}); asdu.IsTimeInvalid(*tt) {
		t.Fatalf("valid time marked invalid")
	}
}
