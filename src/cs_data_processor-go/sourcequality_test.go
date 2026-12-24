package main

import (
	"reflect"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Same cases as ../cs_data_processor/sourcequality.test.js

func rawOf(t *testing.T, d bson.D) rawDoc {
	t.Helper()
	b, err := bson.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return rawDoc{raw: b}
}

func TestSourceQualityBits(t *testing.T) {
	fd := rawOf(t, bson.D{{Key: "type", Value: "analog"}})
	got := sourceQualityOf(fd, rawOf(t, bson.D{{Key: "notTopicalAtSource", Value: true},
		{Key: "blockedAtSource", Value: true}, {Key: "overflowAtSource", Value: true}}), true)
	if want := (sourceQuality{notTopical: true, blocked: true, doublePoint: noDoublePoint}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if !sourceQualityOf(fd, rawOf(t, bson.D{}), false).invalid {
		t.Error("an update without a value is not invalid")
	}
}

func TestSourceQualityDoublePoint(t *testing.T) {
	iec := func(asdu string, v float64) bson.D {
		return bson.D{{Key: "asduAtSource", Value: asdu}, {Key: "valueAtSource", Value: v}}
	}
	other := func(state int32) bson.D {
		return bson.D{{Key: "valueAtSource", Value: 1.0}, {Key: "doublePointAtSource", Value: state}}
	}
	for _, c := range []struct {
		typ    string
		kconv1 float64
		sdu    bson.D
		want   int
	}{
		{"digital", 1, iec("M_DP_TB_1", 0), 0},
		{"digital", 1, iec("M_DP_NA_1", 1), 1},
		{"digital", 1, iec("M_DP_NA_1", 2), 2},
		{"digital", 1, iec("M_DP_NA_1", 3), 3},
		{"digital", -1, iec("M_DP_NA_1", 0), 0},
		{"digital", -1, iec("M_DP_NA_1", 1), 2},
		{"digital", -1, iec("M_DP_NA_1", 2), 1},
		{"digital", -1, iec("M_DP_NA_1", 3), 3},
		{"digital", 1, iec("M_SP_NA_1", 1), noDoublePoint},
		{"digital", 1, other(3), 3},
		{"digital", -1, other(2), 1},
		{"digital", 1, other(7), noDoublePoint},
		{"analog", 1, iec("M_DP_NA_1", 2), noDoublePoint},
	} {
		fd := rawOf(t, bson.D{{Key: "type", Value: c.typ}, {Key: "kconv1", Value: c.kconv1}})
		if got := sourceQualityOf(fd, rawOf(t, c.sdu), true).doublePoint; got != c.want {
			t.Errorf("%s kconv1 %v %v: %d, want %d", c.typ, c.kconv1, c.sdu, got, c.want)
		}
	}
}

func TestSourceQualityChanged(t *testing.T) {
	q := func(f func(*sourceQuality)) sourceQuality {
		s := sourceQuality{doublePoint: noDoublePoint}
		if f != nil {
			f(&s)
		}
		return s
	}
	dp := func(n int) sourceQuality { return q(func(s *sourceQuality) { s.doublePoint = n }) }
	for i, c := range []struct {
		doc  bson.D
		q    sourceQuality
		want bool
	}{
		{bson.D{}, q(nil), false}, // written before the fields existed
		{bson.D{}, q(func(s *sourceQuality) { s.substituted = true }), true},
		{bson.D{{Key: "notTopicalAtSource", Value: true}}, q(nil), true}, // back from a link loss
		{bson.D{{Key: "blockedAtSource", Value: true}}, q(func(s *sourceQuality) { s.blocked = true }), false},
		{bson.D{}, dp(2), false},
		{bson.D{}, dp(3), false},
		{bson.D{{Key: "doublePointState", Value: 2.0}}, dp(2), false},
		{bson.D{{Key: "doublePointState", Value: 2.0}}, dp(0), true},
		{bson.D{{Key: "doublePointState", Value: 2.0}}, q(nil), true},
		{bson.D{{Key: "doublePointState", Value: nil}}, q(nil), false},
	} {
		if got := c.q.changed(rawOf(t, c.doc)); got != c.want {
			t.Errorf("case %d: %v, want %v", i, got, c.want)
		}
	}
}

func TestSourceQualityFields(t *testing.T) {
	good := bson.D{{Key: "invalidAtSource", Value: false}, {Key: "notTopicalAtSource", Value: false},
		{Key: "substitutedAtSource", Value: false}, {Key: "blockedAtSource", Value: false}}
	with := func(v any) bson.D {
		return append(append(bson.D{}, good...), bson.E{Key: "doublePointState", Value: v})
	}
	none := sourceQuality{doublePoint: noDoublePoint}
	if got := none.fields(rawOf(t, bson.D{})); !reflect.DeepEqual(got, good) {
		t.Errorf("never a double point: %v", got)
	}
	if got := none.fields(rawOf(t, bson.D{{Key: "doublePointState", Value: 2.0}})); !reflect.DeepEqual(got, with(nil)) {
		t.Errorf("no longer a double point: %v", got)
	}
	if got := (sourceQuality{doublePoint: 3}).fields(rawOf(t, bson.D{})); !reflect.DeepEqual(got, with(3.0)) {
		t.Errorf("double point: %v", got)
	}
}

// pointSet is the update of the point itself among the queued ones.
func pointSet(ups []*rtUpdate) bson.D {
	for _, u := range ups {
		if _, ok := setField(u.set, "updatesCnt"); ok {
			return u.set
		}
	}
	return nil
}

// A quality change alone is written; the same quality again is not.
func TestAnalogSourceQualityIsWritten(t *testing.T) {
	fd := bson.D{{Key: "_id", Value: 9.0}, {Key: "tag", Value: "A"}, {Key: "type", Value: "analog"},
		{Key: "value", Value: 5.0}, {Key: "invalid", Value: false}, {Key: "unit", Value: ""},
		{Key: "kconv1", Value: 1.0}, {Key: "kconv2", Value: 0.0}, {Key: "alarmed", Value: false},
		{Key: "timeTag", Value: time.Now()}, {Key: "updatesCnt", Value: 1.0}}
	sdu := bson.D{{Key: "valueAtSource", Value: 5.0}, {Key: "substitutedAtSource", Value: true},
		{Key: "timeTag", Value: time.Now()}}
	p := newTestProcessor(t)
	p.handleChange(mkChange("update", fd, sdu))
	set := pointSet(drainRt(p))
	if v, _ := setField(set, "substitutedAtSource"); v != true {
		t.Fatalf("substitutedAtSource = %v in %v", v, set)
	}
	if _, ok := setField(set, "doublePointState"); ok {
		t.Error("an analog got a double point state")
	}
	p.handleChange(mkChange("update", append(fd, bson.E{Key: "substitutedAtSource", Value: true}), sdu))
	if ups := drainRt(p); len(ups) != 0 {
		t.Errorf("the same quality was written again: %d updates", len(ups))
	}
}

// A double point carries its state, and its state text goes to the historian.
func TestDoublePointStateAndHistText(t *testing.T) {
	p := newTestProcessor(t)
	p.handleChange(mkChange("update", baseDigital(), bson.D{{Key: "valueAtSource", Value: 0.0},
		{Key: "asduAtSource", Value: "M_DP_NA_1"}, {Key: "timeTag", Value: time.Now()}}))
	set := pointSet(drainRt(p))
	if v, _ := setField(set, "doublePointState"); v != 0.0 {
		t.Errorf("doublePointState = %v, want 0", v)
	}
	if v, _ := setField(set, "invalidAtSource"); v != false {
		t.Errorf("invalidAtSource = %v: the source did not say invalid", v)
	}
	hist := drainHist(p)
	if len(hist) != 1 {
		t.Fatalf("%d hist entries", len(hist))
	}
	if v, _ := setField(hist[0].obj, "valueString"); v != "CLOSED [IV][TR]" {
		t.Errorf("hist valueString = %v", v)
	}
}

// A repeated OFF of a protection event is never written, so its quality must
// not count as a change at every general interrogation.
func TestEventOffQualityIsNoChange(t *testing.T) {
	p := newTestProcessor(t)
	fd := setDoc(baseDigital(), map[string]any{"isEvent": true, "value": 1.0})
	p.handleChange(mkChange("update", fd, bson.D{{Key: "valueAtSource", Value: 0.0},
		{Key: "substitutedAtSource", Value: true}, {Key: "timeTag", Value: time.Now()}}))
	if n := len(drainHist(p)); n != 0 {
		t.Errorf("%d hist entries for an OFF that is not written", n)
	}
}
