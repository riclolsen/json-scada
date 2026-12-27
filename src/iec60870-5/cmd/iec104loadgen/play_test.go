package main

import (
	"strings"
	"testing"
	"time"

	"github.com/riclolsen/go-iecp5/asdu"
)

func TestReadScript(t *testing.T) {
	ev, err := readScript(strings.NewReader(`{"ms":0,"ioa":1,"v":1.5}
{"ms":10,"ioa":2,"v":1,"src":-200}
`), 2)
	if err != nil || len(ev) != 2 || ev[1].Src == nil || *ev[1].Src != -200 || ev[0].Src != nil {
		t.Fatalf("got %+v, %v", ev, err)
	}
	for name, s := range map[string]string{
		"unknown ioa": `{"ms":0,"ioa":3,"v":1}`,
		"no ioa":      `{"ms":0,"v":1}`,
		"goes back":   `{"ms":5,"ioa":1,"v":1}{"ms":4,"ioa":1,"v":1}`,
		"not JSON":    `x`,
	} {
		if _, err := readScript(strings.NewReader(s), 2); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestScriptObj(t *testing.T) {
	g := &gen{analog: 1, digital: 1}
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	src := int64(-200)
	for _, c := range []struct {
		e    event
		want asdu.TypeID
	}{
		{event{IOA: 1, Value: 2.5}, asdu.M_ME_NC_1},
		{event{IOA: 2, Value: 1}, asdu.M_SP_NA_1},
		{event{IOA: 2, Value: 1, Src: &src}, asdu.M_SP_TB_1},
	} {
		if o := g.scriptObj(c.e, start); o.TypeID != c.want {
			t.Errorf("%+v: type %v, want %v", c.e, o.TypeID, c.want)
		}
	}
	if o := g.scriptObj(event{IOA: 2, Src: &src}, start); !o.Time.Equal(start.Add(-200 * time.Millisecond)) {
		t.Errorf("event time %v", o.Time)
	}
}
