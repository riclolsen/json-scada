package conv

import (
	"testing"
	"time"

	"github.com/riclolsen/go-iecp5/asdu"
)

// A CP56 time with IV set is kept and reported not OK.
func TestDecodeInvalidTimeKept(t *testing.T) {
	tm := time.Date(2026, 12, 18, 10, 0, 0, 123000000, time.UTC)
	a := asdu.NewASDU(asdu.ParamsWide, asdu.Identifier{Type: asdu.M_SP_TB_1, Coa: asdu.CauseOfTransmission{Cause: asdu.Spontaneous}, CommonAddr: 1})
	if err := a.AppendInfoObjAddr(5); err != nil {
		t.Fatal(err)
	}
	a.AppendBytes(1)
	a.AppendBytes(asdu.CP56Time2a(asdu.MarkTimeInvalid(tm), nil)...)
	a.Variable.Number = 1
	raw, err := a.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	b := asdu.NewEmptyASDU(asdu.ParamsWide)
	if err := b.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	res := Decode(b, 1)
	if len(res.Values) != 1 {
		t.Fatalf("values %d", len(res.Values))
	}
	v := res.Values[0]
	if !v.HasSourceTimestamp || v.TimestampOk || !v.SourceTimestamp.Equal(tm) {
		t.Fatalf("has %v ok %v time %v", v.HasSourceTimestamp, v.TimestampOk, v.SourceTimestamp)
	}
}
