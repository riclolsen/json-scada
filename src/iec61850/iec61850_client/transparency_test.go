package main

// Source transparency: the 61850 client keeps the relay's quality bits
// and the Dbpos position.

import (
	"testing"

	"github.com/dscsystems/go-iec61850/mms"
	"github.com/dscsystems/go-iec61850/model"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func sdu(t *testing.T, iv IECValue) bson.M {
	t.Helper()
	m := updateModel(iv).(*mongo.UpdateOneModel)
	raw, err := bson.Marshal(m.Update)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Set struct {
			SDU bson.M `bson:"sourceDataUpdate"`
		} `bson:"$set"`
	}
	if err := bson.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Set.SDU
}

func TestSourceQualityKept(t *testing.T) {
	q := func(v model.Quality) *model.Quality { return &v }
	dp := func(s int) *int { return &s }
	cases := []struct {
		name            string
		iv              IECValue
		iv_, nt, sb, bl bool
		ov              bool
		dp              any
	}{
		{"good", IECValue{Quality: true, SrcQuality: q(model.QualityGood)}, false, false, false, false, false, nil},
		{"invalid", IECValue{SrcQuality: q(model.QualityGood.WithValidity(model.ValidityInvalid))}, true, false, false, false, false, nil},
		{"questionable oldData", IECValue{SrcQuality: q(model.QualityGood.WithValidity(model.ValidityQuestionable) | model.QualityOldData)}, false, true, false, false, false, nil},
		{"questionable overflow", IECValue{SrcQuality: q(model.QualityGood.WithValidity(model.ValidityQuestionable) | model.QualityOverflow)}, false, false, false, false, true, nil},
		{"substituted", IECValue{Quality: true, SrcQuality: q(model.QualitySubstituted)}, false, false, true, false, false, nil},
		{"operatorBlocked", IECValue{Quality: true, SrcQuality: q(model.QualityOperatorBlocked)}, false, false, false, true, false, nil},
		{"Dbpos bad, quality good", IECValue{Quality: false, SrcQuality: q(model.QualityGood), DPState: dp(3)}, false, false, false, false, false, int32(3)},
		{"Dbpos intermediate, no q", IECValue{Quality: false, DPState: dp(0)}, false, false, false, false, false, int32(0)},
		{"no q, failed", IECValue{Quality: false}, true, false, false, false, false, nil},
	}
	for _, c := range cases {
		d := sdu(t, c.iv)
		got := []any{d["invalidAtSource"], d["notTopicalAtSource"], d["substitutedAtSource"], d["blockedAtSource"], d["overflowAtSource"], d["doublePointAtSource"]}
		want := []any{c.iv_, c.nt, c.sb, c.bl, c.ov, c.dp}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s: field %d got %v want %v", c.name, i, got[i], want[i])
			}
		}
	}
}

func TestDoublePointState(t *testing.T) {
	for bits, want := range map[[2]bool]int{{false, false}: 0, {false, true}: 1, {true, false}: 2, {true, true}: 3} {
		v := mms.NewBitStringBits([]byte{boolByte(bits[0])<<7 | boolByte(bits[1])<<6}, 2)
		if got := doublePointState(v); got != want {
			t.Errorf("Dbpos %v: got %d want %d", bits, got, want)
		}
	}
}

func boolByte(b bool) byte {
	if b {
		return 1
	}
	return 0
}
