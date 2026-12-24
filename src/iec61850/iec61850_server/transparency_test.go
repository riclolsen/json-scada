package main

// Source transparency: 61850 quality from the quality the source sent.

import (
	"testing"

	"github.com/dscsystems/go-iec61850/model"
)

func TestMapSourceQuality(t *testing.T) {
	src := func(iv, nt, sb, bl bool, dp int) *SourceQuality {
		return &SourceQuality{Invalid: iv, NotTopical: nt, Substituted: sb, Blocked: bl, DoublePoint: dp}
	}
	cases := []struct {
		name string
		upd  PointUpdate
		want model.Quality
	}{
		{"legacy keeps the old rule", PointUpdate{Invalid: true}, model.QualityGood.WithValidity(model.ValidityInvalid)},
		{"good", PointUpdate{Src: src(false, false, false, false, -1)}, model.QualityGood},
		{"IV", PointUpdate{Invalid: true, Src: src(true, false, false, false, -1)}, model.QualityGood.WithValidity(model.ValidityInvalid)},
		{"NT", PointUpdate{Invalid: true, Src: src(false, true, false, false, -1)}, model.QualityGood.WithValidity(model.ValidityQuestionable) | model.QualityOldData},
		{"link lost / stale", PointUpdate{Invalid: true, Src: src(false, false, false, false, -1)}, model.QualityGood.WithValidity(model.ValidityQuestionable) | model.QualityOldData},
		{"SB from source", PointUpdate{Src: src(false, false, true, false, -1)}, model.QualitySubstituted},
		{"BL", PointUpdate{Src: src(false, false, false, true, -1)}, model.QualityOperatorBlocked},
		{"OV", PointUpdate{Invalid: true, Overflow: true, Src: src(false, false, false, false, -1)}, model.QualityGood.WithValidity(model.ValidityQuestionable) | model.QualityOverflow},
		{"DP 11 on a bool", PointUpdate{Invalid: true, Transient: true, Src: src(false, false, false, false, 3)}, model.QualityGood.WithValidity(model.ValidityInvalid)},
		{"DP 10", PointUpdate{Value: 1, Src: src(false, false, false, false, 2)}, model.QualityGood},
		{"DP 11, link lost", PointUpdate{Invalid: true, Transient: true, Src: src(false, true, false, false, 3)}, model.QualityGood.WithValidity(model.ValidityInvalid) | model.QualityOldData},
	}
	for _, c := range cases {
		if got := mapQuality(c.upd); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestForwardedFieldFilter(t *testing.T) {
	if n := len(forwardedFieldUpdates()); n != len(forwardedFields) || n < 10 {
		t.Fatalf("filter has %d fields", n)
	}
}
