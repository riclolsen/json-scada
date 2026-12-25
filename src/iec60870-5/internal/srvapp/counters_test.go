package srvapp

import (
	"testing"
	"time"

	"github.com/riclolsen/go-iecp5/asdu"
	"go.mongodb.org/mongo-driver/v2/bson"

	"iec60870-5/internal/conv"
)

// A batch that does not fit in one ASDU is sent in several, not refused.
func TestSendInfoBatchSplits(t *testing.T) {
	tt := time.Now()
	for _, typ := range []int{1, 3, 9, 13, 15, 30, 31, 34, 36, 37} {
		var objs []*conv.InfoObject
		for i := 0; i < 70; i++ {
			objs = append(objs, conv.BuildInfoObj(typ, 100+i, 1, false, 0, conv.Quality{}, &tt, 1, 0, false))
		}
		l := &fakeLink{}
		if err := conv.SendInfoBatch(l, asdu.CauseOfTransmission{Cause: asdu.Spontaneous}, 1, objs[0].TypeID, objs); err != nil {
			t.Errorf("type %d: %v", typ, err)
		}
		n := 0
		for _, a := range l.all() {
			n += int(a.Variable.Number)
		}
		if n != 70 {
			t.Errorf("type %d: %d of 70 objects sent", typ, n)
		}
	}
}

func TestCounterInterrogation(t *testing.T) {
	src := time.Date(2026, 12, 14, 10, 22, 49, 0, time.UTC)
	withTime := point(50, "analog", 195, dest(1, 24, 2102, 37, bson.M{"protocolDestinationGroup": 2.0}))
	withTime["timeTagAtSource"] = src
	bad := point(52, "analog", 9, dest(1, 24, 2104, 15, nil))
	bad["invalid"] = true
	e, c, _ := cmdEngine(t, withTime,
		point(51, "analog", -7, dest(1, 24, 2103, 15, nil)),
		bad,
		point(53, "analog", 3, dest(1, 7, 2102, 15, nil)),   // another station
		point(54, "analog", 4, dest(2, 24, 2105, 15, nil)),  // another connection
		point(55, "analog", 5, dest(1, 24, 10002, 13, nil)), // not a counter
	)
	ask := func(ca asdu.CommonAddr, qcc asdu.QualifierCountCall) ([]*asdu.ASDU, map[int]asdu.BinaryCounterReadingInfo) {
		l := &fakeLink{}
		e.HandleCounterInterrogation(c, l, buildASDU(t, func(l asdu.Connect) error {
			return asdu.CounterInterrogationCmd(l, asdu.CauseOfTransmission{Cause: asdu.Activation}, ca, qcc)
		}), qcc)
		got := map[int]asdu.BinaryCounterReadingInfo{}
		for _, a := range l.all() {
			if a.Type == asdu.M_IT_NA_1 || a.Type == asdu.M_IT_TB_1 {
				for _, i := range a.GetIntegratedTotals() {
					got[int(i.Ioa)] = i
				}
			}
		}
		return l.all(), got
	}
	all, got := ask(24, asdu.QualifierCountCall{Request: asdu.QCCTotal})
	if len(got) != 3 || got[2102].Value.CounterReading != 195 || got[2103].Value.CounterReading != -7 || !got[2104].Value.IsInvalid || got[2103].Value.IsInvalid {
		t.Errorf("general request: %v", got)
	}
	if !got[2102].Time.Equal(src) {
		t.Errorf("source time %v, want %v", got[2102].Time, src)
	}
	for i, a := range all {
		want := asdu.RequestByGeneralCounter
		if i == 0 {
			want = asdu.ActivationCon
		} else if i == len(all)-1 {
			want = asdu.ActivationTerm
		}
		if a.Coa.Cause != want || a.Coa.IsNegative {
			t.Errorf("ASDU %d: cause %v, want %v", i, a.Coa, want)
		}
	}
	all, got = ask(24, asdu.QualifierCountCall{Request: asdu.QCCGroup2})
	if len(got) != 1 || got[2102].Value.CounterReading != 195 || all[1].Coa.Cause != asdu.RequestByGroup2Counter {
		t.Errorf("group 2: %v", got)
	}
	if _, got = ask(asdu.GlobalCommonAddr, asdu.QualifierCountCall{Request: asdu.QCCTotal}); len(got) != 3 { // 2102 twice (CA 7, 24)
		t.Errorf("global address: %v", got)
	}
	// nothing to answer, or a freeze: one negative confirmation, as before
	for _, q := range []asdu.QualifierCountCall{{Request: asdu.QCCGroup4}, {Request: asdu.QCCTotal, Freeze: asdu.QCCFrzFreezeReset}} {
		if all, _ = ask(24, q); len(all) != 1 || !all[0].Coa.IsNegative {
			t.Errorf("%v: want one negative confirmation, got %d ASDUs", q, len(all))
		}
	}
}

// Counters stay out of a station interrogation (IEC 60870-5-101 7.4.5).
func TestInterrogationLeavesCountersOut(t *testing.T) {
	e, c, _ := cmdEngine(t, point(60, "analog", 195, dest(1, 24, 2102, 37, nil)), point(61, "analog", 1, dest(1, 24, 1, 13, nil)))
	l := &fakeLink{}
	e.Interrogation(c, l, buildASDU(t, func(l asdu.Connect) error {
		return asdu.InterrogationCmd(l, asdu.CauseOfTransmission{Cause: asdu.Activation}, 24, asdu.QOIStation)
	}), asdu.QOIStation)
	if got := l.all(); len(got) != 3 || got[1].Type != asdu.M_ME_NC_1 {
		t.Errorf("got %d ASDUs", len(got))
	}
}
