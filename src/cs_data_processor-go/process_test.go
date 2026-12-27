package main

import (
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func newTestProcessor(t *testing.T) *Processor {
	t.Helper()
	cfg := Config{
		Workers:         1,
		ChangeQueueSize: 64,
		WriteQueueSize:  64,
		Instance:        1,
	}
	processActive.Store(true)
	return NewProcessor(cfg)
}

func mkChange(op string, fullDocument bson.D, sourceDataUpdate bson.D) changeEvent {
	ev := bson.D{
		{Key: "operationType", Value: op},
		{Key: "fullDocument", Value: fullDocument},
	}
	if sourceDataUpdate != nil {
		ev = append(ev, bson.E{Key: "updateDescription", Value: bson.D{
			{Key: "updatedFields", Value: bson.D{
				{Key: "sourceDataUpdate", Value: sourceDataUpdate},
			}},
		}})
	}
	raw, err := bson.Marshal(ev)
	if err != nil {
		panic(err)
	}
	return changeEvent{raw: bson.Raw(raw), recvAt: time.Now()}
}

// Changes read with the same (stale) document, as when the writes are still
// pending: each state of a digital must be written, the return to the first
// one included.
func TestDigitalQuickReturnIsWritten(t *testing.T) {
	processActive.Store(true)
	p := NewProcessor(Config{Workers: 1, ChangeQueueSize: 8, WriteQueueSize: 64,
		Instance: 1, RtCoalesce: true})
	for _, v := range []float64{1, 0} {
		p.handleChange(mkChange("update", baseDigital(), bson.D{
			{Key: "valueAtSource", Value: v}, {Key: "valueStringAtSource", Value: ""},
			{Key: "timeTag", Value: time.Now()},
		}))
	}
	point := doubleRawValue(101) // baseDigital
	var got []float64
	for _, pd := range p.rtPend {
		for b := pd.take(0); len(b) > 0; b = pd.take(0) {
			for _, u := range b {
				if idKey(u.id) == idKey(point) {
					v, _ := setVal(u, "value").(float64)
					got = append(got, v)
				}
			}
		}
	}
	if len(got) != 2 || got[0] != 1 || got[1] != 0 {
		t.Errorf("states written = %v, want [1 0]", got)
	}
}

func drainRt(p *Processor) []*rtUpdate {
	var out []*rtUpdate
	for {
		select {
		case u := <-p.rtCh:
			out = append(out, u)
		default:
			return out
		}
	}
}

func drainAlarms(p *Processor) []alarmOp {
	var out []alarmOp
	for {
		select {
		case op := <-p.alarmCh:
			out = append(out, op)
		default:
			return out
		}
	}
}

func drainSoe(p *Processor) []bson.D {
	var out []bson.D
	for {
		select {
		case d := <-p.soeCh:
			out = append(out, d)
		default:
			return out
		}
	}
}

func drainHist(p *Processor) []histEntry {
	var out []histEntry
	for {
		select {
		case e := <-p.histCh:
			out = append(out, e)
		default:
			return out
		}
	}
}

func drainSQL(p *Processor) []string {
	var out []string
	for {
		select {
		case s := <-p.sqlRtCh:
			out = append(out, s)
		default:
			return out
		}
	}
}

func setField(d bson.D, key string) (any, bool) {
	for _, e := range d {
		if e.Key == key {
			return e.Value, true
		}
	}
	return nil, false
}

func baseDigital() bson.D {
	return bson.D{
		{Key: "_id", Value: 101.0},
		{Key: "tag", Value: "KAW2~CB~Status"},
		{Key: "type", Value: "digital"},
		{Key: "value", Value: 0.0},
		{Key: "valueString", Value: "OPEN"},
		{Key: "valueJson", Value: ""},
		{Key: "alarmed", Value: false},
		{Key: "alarmDisabled", Value: false},
		{Key: "alarmRange", Value: 0.0},
		{Key: "isEvent", Value: false},
		{Key: "invalid", Value: false},
		{Key: "kconv1", Value: 1.0},
		{Key: "kconv2", Value: 0.0},
		{Key: "unit", Value: ""},
		{Key: "stateTextTrue", Value: "CLOSED"},
		{Key: "stateTextFalse", Value: "OPEN"},
		{Key: "eventTextTrue", Value: "CLOSED"},
		{Key: "eventTextFalse", Value: "OPEN"},
		{Key: "group1", Value: "KAW2"},
		{Key: "description", Value: "KAW2~CB~Status"},
		{Key: "priority", Value: 1.0},
		{Key: "historianPeriod", Value: 0.0},
		{Key: "updatesCnt", Value: 7.0},
		{Key: "timeTag", Value: time.Now().Add(-time.Minute)},
	}
}

func TestDigitalChangeProducesUpdateSoeAndHist(t *testing.T) {
	p := newTestProcessor(t)
	now := time.Now()
	sdu := bson.D{
		{Key: "valueAtSource", Value: 1.0},
		{Key: "valueStringAtSource", Value: ""},
		{Key: "asduAtSource", Value: "M_SP_TB_1"},
		{Key: "causeOfTransmissionAtSource", Value: "3"},
		{Key: "timeTag", Value: now},
		{Key: "timeTagAtSource", Value: now.Add(-50 * time.Millisecond)},
		{Key: "timeTagAtSourceOk", Value: true},
		{Key: "invalidAtSource", Value: false},
	}
	p.handleChange(mkChange("update", baseDigital(), sdu))

	ups := drainRt(p)
	if len(ups) != 3 {
		t.Fatalf("expected the beep, counter and point updates, got %d", len(ups))
	}
	// the counter point is queued first, the point update last
	pointUpd := ups[len(ups)-1]
	if v, _ := setField(pointUpd.set, "value"); v != 1.0 {
		t.Errorf("value = %v, want 1", v)
	}
	if v, _ := setField(pointUpd.set, "valueString"); v != "CLOSED" {
		t.Errorf("valueString = %v, want CLOSED", v)
	}
	if v, _ := setField(pointUpd.set, "alarmed"); v != true {
		t.Errorf("alarmed = %v, want true", v)
	}
	if v, _ := setField(pointUpd.set, "updatesCnt"); v != 8.0 {
		t.Errorf("updatesCnt = %v, want 8", v)
	}
	if _, ok := setField(pointUpd.set, "timeTagAlarm"); !ok {
		t.Error("timeTagAlarm missing on a new alarm")
	}

	soe := drainSoe(p)
	if len(soe) != 1 {
		t.Fatalf("expected 1 SOE entry, got %d", len(soe))
	}
	if v, _ := setField(soe[0], "eventText"); v != "CLOSED" {
		t.Errorf("eventText = %v", v)
	}
	if v, _ := setField(soe[0], "ack"); v != 0 {
		t.Errorf("ack = %v, want 0", v)
	}

	hist := drainHist(p)
	if len(hist) != 1 {
		t.Fatalf("expected 1 hist entry, got %d", len(hist))
	}
	if !strings.HasPrefix(hist[0].sql, "'KAW2~CB~Status',") {
		t.Errorf("hist sql = %s", hist[0].sql)
	}
	// flags: valid value, valid source time, digital, not integrity
	if !strings.HasSuffix(hist[0].sql, ",B'00000000'") {
		t.Errorf("hist flags wrong: %s", hist[0].sql)
	}

	sql := drainSQL(p)
	if len(sql) != 1 {
		t.Fatalf("expected 1 realtime SQL row, got %d", len(sql))
	}
	if !strings.Contains(sql[0], `\"valueString\":\"CLOSED\"`) &&
		!strings.Contains(sql[0], `"valueString":"CLOSED"`) {
		t.Errorf("realtime SQL row does not carry the new value: %s", sql[0])
	}
}

func TestDigitalNoChangeIsSkipped(t *testing.T) {
	p := newTestProcessor(t)
	fd := baseDigital()
	sdu := bson.D{
		{Key: "valueAtSource", Value: 0.0},
		{Key: "timeTag", Value: time.Now()},
	}
	p.handleChange(mkChange("update", fd, sdu))
	if ups := drainRt(p); len(ups) != 0 {
		t.Fatalf("expected no update for an unchanged value, got %d", len(ups))
	}
	if sql := drainSQL(p); len(sql) != 0 {
		t.Fatalf("expected no SQL row, got %d", len(sql))
	}
}

func TestDoublePointTransientIsInvalidated(t *testing.T) {
	p := newTestProcessor(t)
	fd := baseDigital()
	sdu := bson.D{
		{Key: "valueAtSource", Value: 0.0}, // indeterminate double point state
		{Key: "asduAtSource", Value: "M_DP_TB_1"},
		{Key: "timeTag", Value: time.Now()},
	}
	p.handleChange(mkChange("update", fd, sdu))
	ups := drainRt(p)
	if len(ups) == 0 {
		t.Fatal("expected an update")
	}
	u := ups[len(ups)-1]
	if v, _ := setField(u.set, "invalid"); v != true {
		t.Errorf("invalid = %v, want true", v)
	}
	if v, _ := setField(u.set, "transient"); v != true {
		t.Errorf("transient = %v, want true", v)
	}
	// value 0 with M_DP_ maps to 1
	if v, _ := setField(u.set, "value"); v != 1.0 {
		t.Errorf("value = %v, want 1", v)
	}
	if v, _ := setField(u.set, "valueString"); !strings.Contains(v.(string), "[IV]") {
		t.Errorf("valueString = %v, want the [IV] qualifier", v)
	}
}

// Double points arrive with the raw IEC 60870-5 state: 01 is OFF, 10 is ON,
// 00 and 11 are invalid and transient.
func TestDoublePointConversion(t *testing.T) {
	for _, asdu := range []string{"M_DP_NA_1", "M_DP_TA_1", "M_DP_TB_1"} {
		for _, c := range []struct {
			raw, want float64
			bad       bool
		}{{0, 1, true}, {1, 0, false}, {2, 1, false}, {3, 0, true}} {
			p := newTestProcessor(t)
			fd := baseDigital()
			for i := range fd {
				if fd[i].Key == "value" {
					fd[i].Value = 1 - c.want // force a change
				}
			}
			p.handleChange(mkChange("update", fd, bson.D{
				{Key: "valueAtSource", Value: c.raw},
				{Key: "asduAtSource", Value: asdu},
				{Key: "timeTag", Value: time.Now()},
			}))
			ups := drainRt(p)
			if len(ups) == 0 {
				t.Fatalf("%s raw %v: expected an update", asdu, c.raw)
			}
			set := ups[len(ups)-1].set
			for key, want := range map[string]any{"value": c.want, "invalid": c.bad, "transient": c.bad} {
				if v, _ := setField(set, key); v != want {
					t.Errorf("%s raw %v: %s = %v, want %v", asdu, c.raw, key, v, want)
				}
			}
		}
	}
}

// setDoc replaces fields of a test document.
func setDoc(fd bson.D, vals map[string]any) bson.D {
	for i := range fd {
		if v, ok := vals[fd[i].Key]; ok {
			fd[i].Value = v
		}
	}
	return fd
}

// After a link loss the point is already invalid: an intermediate double
// point with the same value must still be written, once.
func TestDigitalQualifierChangeIsWritten(t *testing.T) {
	sdu := func() bson.D {
		return bson.D{
			{Key: "valueAtSource", Value: 0.0}, // DPI 00
			{Key: "asduAtSource", Value: "M_DP_NA_1"},
			{Key: "causeOfTransmissionAtSource", Value: "20"},
			{Key: "timeTag", Value: time.Now()},
		}
	}
	for _, old := range []string{"CLOSED", "CLOSED [IV]"} {
		p := newTestProcessor(t)
		fd := setDoc(baseDigital(), map[string]any{"value": 1.0, "invalid": true, "valueString": old})
		p.handleChange(mkChange("update", fd, sdu()))
		ups := drainRt(p)
		if len(ups) == 0 {
			t.Fatalf("%q: expected an update", old)
		}
		set := ups[len(ups)-1].set
		if v, _ := setField(set, "valueString"); v != "CLOSED [IV][TR]" {
			t.Errorf("%q: valueString = %q", old, v)
		}
		if v, _ := setField(set, "transient"); v != true {
			t.Errorf("%q: transient = %v, want true", old, v)
		}
		if v, _ := setField(set, "alarmed"); v != false {
			t.Errorf("%q: a qualifier change raised an alarm", old)
		}
	}

	// the same state again is not a change
	p := newTestProcessor(t)
	fd := setDoc(baseDigital(), map[string]any{"value": 1.0, "invalid": true, "valueString": "CLOSED [IV][TR]"})
	p.handleChange(mkChange("update", fd, sdu()))
	if n := len(drainRt(p)) + len(drainHist(p)); n != 0 {
		t.Errorf("repeated state: %d writes, want none", n)
	}
}

// Without a source time, isEvent points keep ignoring state changes in
// interrogations: OFF is never stored, ON must not raise an alarm.
func TestEventPointIgnoresInterrogation(t *testing.T) {
	for _, c := range []struct {
		stored float64
		text   string
		new    float64
	}{{1, "CLOSED", 0}, {0, "OPEN", 1}, {0, "", 0}} {
		p := newTestProcessor(t)
		fd := setDoc(baseDigital(), map[string]any{"value": c.stored, "valueString": c.text, "isEvent": true})
		p.handleChange(mkChange("update", fd, bson.D{
			{Key: "valueAtSource", Value: c.new},
			{Key: "asduAtSource", Value: "M_SP_NA_1"},
			{Key: "causeOfTransmissionAtSource", Value: "20"},
			{Key: "timeTag", Value: time.Now()},
		}))
		if n := len(drainRt(p)) + len(drainHist(p)) + len(drainAlarms(p)); n != 0 {
			t.Errorf("stored %v, new %v: %d writes, want none", c.stored, c.new, n)
		}
	}
}

// The OFF state of an isEvent point is written only when it brings the point
// back from invalid, and never raises an alarm.
func TestEventPointOffRestoresValidity(t *testing.T) {
	for _, c := range []struct {
		name       string
		stored     float64
		invalid    bool // stored
		alarmed    bool // stored
		newInvalid bool
		sourceTime bool
		written    bool
	}{
		{"OFF back from invalid", 0, true, false, false, false, true},
		{"OFF back from invalid with source time", 0, true, false, false, true, true},
		{"ON back from invalid as OFF", 1, true, false, false, false, true},
		{"unacknowledged ON back from invalid as OFF", 1, true, true, false, false, true},
		{"unacknowledged ON back from invalid as OFF with source time", 1, true, true, false, true, true},
		{"still invalid", 0, true, false, true, false, false},
		{"valid ON kept", 1, false, true, false, false, false},
		{"valid ON kept with source time", 1, false, true, false, true, false},
	} {
		p := newTestProcessor(t)
		fd := setDoc(baseDigital(), map[string]any{"isEvent": true, "value": c.stored,
			"invalid": c.invalid, "alarmed": c.alarmed, "valueString": "stored"})
		sdu := bson.D{
			{Key: "valueAtSource", Value: 0.0},
			{Key: "invalidAtSource", Value: c.newInvalid},
			{Key: "asduAtSource", Value: "M_SP_NA_1"},
			{Key: "causeOfTransmissionAtSource", Value: "20"},
			{Key: "timeTag", Value: time.Now()},
		}
		if c.sourceTime {
			sdu = append(sdu, bson.E{Key: "timeTagAtSource", Value: time.Now()})
		}
		p.handleChange(mkChange("update", fd, sdu))

		var set bson.D
		for _, u := range drainRt(p) {
			if _, ok := setField(u.set, "invalid"); ok { // the point, not a counter
				set = u.set
			}
			if v, _ := setField(u.set, "valueString"); v == "Beep Active" {
				t.Errorf("%s: beep", c.name)
			}
		}
		if (set != nil) != c.written {
			t.Errorf("%s: written = %v, want %v", c.name, set != nil, c.written)
		}
		if set != nil {
			// an unacknowledged trip stays visible, with its source time
			wantValue, wantText := 0.0, "OPEN"
			if c.alarmed {
				wantValue, wantText = c.stored, "CLOSED"
			}
			if _, ok := setField(set, "timeTagAtSource"); ok == c.alarmed {
				t.Errorf("%s: timeTagAtSource written = %v", c.name, ok)
			}
			for key, want := range map[string]any{"value": wantValue, "valueString": wantText, "invalid": false, "alarmed": c.alarmed} {
				if v, _ := setField(set, key); v != want {
					t.Errorf("%s: %s = %v, want %v", c.name, key, v, want)
				}
			}
			if _, ok := setField(set, "timeTagAlarm"); ok {
				t.Errorf("%s: timeTagAlarm set", c.name)
			}
		}
		if n := len(drainSoe(p)); n != 0 {
			t.Errorf("%s: %d SOE entries", c.name, n)
		}
		for _, op := range drainAlarms(p) {
			if op.doc != nil || op.deactivate {
				t.Errorf("%s: alarm list changed: %+v", c.name, op)
			}
		}
	}
}

func baseAnalog() bson.D {
	return bson.D{
		{Key: "_id", Value: 202.0},
		{Key: "tag", Value: "KAW2~TR1~MW"},
		{Key: "type", Value: "analog"},
		{Key: "value", Value: 10.0},
		{Key: "valueString", Value: "10 MW"},
		{Key: "valueJson", Value: ""},
		{Key: "alarmed", Value: false},
		{Key: "alarmDisabled", Value: false},
		{Key: "alarmRange", Value: 0.0},
		{Key: "isEvent", Value: false},
		{Key: "invalid", Value: false},
		{Key: "kconv1", Value: 2.0},
		{Key: "kconv2", Value: 1.0},
		{Key: "unit", Value: "MW"},
		{Key: "hiLimit", Value: 50.0},
		{Key: "loLimit", Value: -50.0},
		{Key: "hysteresis", Value: 1.0},
		{Key: "group1", Value: "KAW2"},
		{Key: "description", Value: "KAW2~TR1~MW"},
		{Key: "priority", Value: 2.0},
		{Key: "historianPeriod", Value: 0.0},
		{Key: "historianDeadBand", Value: 0.0},
		{Key: "updatesCnt", Value: 3.0},
		{Key: "timeTag", Value: time.Now().Add(-time.Minute)},
	}
}

func TestAnalogConversionAndHighLimitAlarm(t *testing.T) {
	p := newTestProcessor(t)
	sdu := bson.D{
		{Key: "valueAtSource", Value: 30.0}, // 30*2 + 1 = 61 > 50 + 1
		{Key: "timeTag", Value: time.Now()},
	}
	p.handleChange(mkChange("update", baseAnalog(), sdu))

	ups := drainRt(p)
	if len(ups) != 1 {
		t.Fatalf("expected 1 update, got %d", len(ups))
	}
	if v, _ := setField(ups[0].set, "value"); v != 61.0 {
		t.Errorf("value = %v, want 61", v)
	}
	if v, _ := setField(ups[0].set, "valueString"); v != "61 MW" {
		t.Errorf("valueString = %q, want %q", v, "61 MW")
	}
	if v, _ := setField(ups[0].set, "alarmRange"); v != 1.0 {
		t.Errorf("alarmRange = %v, want 1", v)
	}
	if v, _ := setField(ups[0].set, "alarmed"); v != true {
		t.Errorf("alarmed = %v, want true", v)
	}
	if v, _ := setField(ups[0].set, "historianLastValue"); v != 61.0 {
		t.Errorf("historianLastValue = %v, want 61", v)
	}

	soe := drainSoe(p)
	if len(soe) != 1 {
		t.Fatalf("expected the limit alarm SOE, got %d", len(soe))
	}
	txt, _ := setField(soe[0], "eventText")
	if !strings.HasPrefix(txt.(string), "61 MW") || !strings.Contains(txt.(string), "\U0001F6A9") {
		t.Errorf("eventText = %q", txt)
	}
}

// A new tag has no alarmRange: a first value inside the limits is not a
// return to normal and writes no event.
func TestFirstValueWithinLimitsHasNoSoe(t *testing.T) {
	p := newTestProcessor(t)
	fd := bson.D{}
	for _, e := range baseAnalog() {
		if e.Key != "alarmRange" {
			fd = append(fd, e)
		}
	}
	sdu := bson.D{
		{Key: "valueAtSource", Value: 10.0}, // 10*2 + 1 = 21
		{Key: "timeTag", Value: time.Now()},
	}
	p.handleChange(mkChange("update", fd, sdu))

	if soe := drainSoe(p); len(soe) != 0 {
		t.Errorf("expected no SOE, got %d", len(soe))
	}
}

// An unacknowledged HI alarm that goes to HIHI is a new alarm: it beeps
// again, gets a new alarm time and a HIHI event.
func TestAnalogLimitEscalation(t *testing.T) {
	p := newTestProcessor(t)
	fd := baseAnalog()
	for i := range fd {
		switch fd[i].Key {
		case "alarmed":
			fd[i].Value = true
		case "alarmRange":
			fd[i].Value = 1.0
		case "priority":
			fd[i].Value = 1.0
		case "value":
			fd[i].Value = 52.0
		}
	}
	fd = append(fd, bson.E{Key: "hihiLimit", Value: 55.0}, bson.E{Key: "hihihiLimit", Value: nil})
	sdu := bson.D{
		{Key: "valueAtSource", Value: 30.0}, // 30*2 + 1 = 61 > 55 + 1
		{Key: "timeTag", Value: time.Now()},
	}
	p.handleChange(mkChange("update", fd, sdu))

	ups := drainRt(p)
	var point, beep *rtUpdate
	for _, u := range ups {
		if v, _ := setField(u.set, "valueString"); v == "Beep Active" {
			beep = u
		} else if _, ok := setField(u.set, "alarmRange"); ok {
			point = u
		}
	}
	if point == nil {
		t.Fatalf("no point update in %d updates", len(ups))
	}
	if v, _ := setField(point.set, "alarmRange"); v != 2.0 {
		t.Errorf("alarmRange = %v, want 2", v)
	}
	if v, _ := setField(point.set, "alarmed"); v != true {
		t.Errorf("alarmed = %v, want true", v)
	}
	if _, ok := setField(point.set, "timeTagAlarm"); !ok {
		t.Error("timeTagAlarm not set on escalation")
	}
	if beep == nil {
		t.Error("no beep on escalation")
	}
	soe := drainSoe(p)
	if len(soe) != 1 {
		t.Fatalf("expected the limit alarm SOE, got %d", len(soe))
	}
	if txt, _ := setField(soe[0], "eventText"); txt != "61 MW \u2909 \U0001F6A9 HIHI" {
		t.Errorf("eventText = %q", txt)
	}
	alms := drainAlarms(p)
	if len(alms) != 1 || !alms[0].deactivate || alms[0].doc == nil {
		t.Fatalf("alarm list: %+v", alms)
	}
	if v, _ := setField(alms[0].doc, "alarmText"); v != "61 MW \u2909 \U0001F6A9 HIHI" {
		t.Errorf("alarmText = %q", v)
	}
	if v, _ := setField(alms[0].doc, "alarmRange"); v != 2.0 {
		t.Errorf("alarm alarmRange = %v", v)
	}
	if v, _ := setField(alms[0].doc, "active"); v != true {
		t.Errorf("alarm active = %v", v)
	}

	// back between hiLimit and hihiLimit (out of the band): HI, no new beep
	fd2 := baseAnalog()
	for i := range fd2 {
		switch fd2[i].Key {
		case "alarmed":
			fd2[i].Value = true
		case "alarmRange":
			fd2[i].Value = 2.0
		case "priority":
			fd2[i].Value = 1.0
		case "value":
			fd2[i].Value = 61.0
		}
	}
	fd2 = append(fd2, bson.E{Key: "hihiLimit", Value: 55.0})
	sdu2 := bson.D{
		{Key: "valueAtSource", Value: 26.0}, // 26*2 + 1 = 53 < 55 - 1
		{Key: "timeTag", Value: time.Now()},
	}
	p.handleChange(mkChange("update", fd2, sdu2))
	for _, u := range drainRt(p) {
		if v, _ := setField(u.set, "valueString"); v == "Beep Active" {
			t.Error("beep on de-escalation")
		} else if v, ok := setField(u.set, "alarmRange"); ok && v != 1.0 {
			t.Errorf("alarmRange = %v, want 1", v)
		}
	}
	soe = drainSoe(p)
	if len(soe) != 1 {
		t.Fatalf("expected the limit SOE, got %d", len(soe))
	}
	if txt, _ := setField(soe[0], "eventText"); txt != "53 MW \u2908 \U0001F6A9 HI" {
		t.Errorf("eventText = %q", txt)
	}
}

func TestAnalogQualifierAndDeadBand(t *testing.T) {
	p := newTestProcessor(t)
	fd := baseAnalog()
	for i := range fd {
		if fd[i].Key == "historianDeadBand" {
			fd[i].Value = 100.0
		}
	}
	fd = append(fd, bson.E{Key: "historianLastValue", Value: 21.0})
	sdu := bson.D{
		{Key: "valueAtSource", Value: 10.0}, // 10*2+1 = 21
		{Key: "invalidAtSource", Value: true},
		{Key: "timeTag", Value: time.Now()},
	}
	p.handleChange(mkChange("update", fd, sdu))

	ups := drainRt(p)
	if len(ups) != 1 {
		t.Fatalf("expected 1 update, got %d", len(ups))
	}
	if v, _ := setField(ups[0].set, "valueString"); v != "21 MW [IV]" {
		t.Errorf("valueString = %q, want %q", v, "21 MW [IV]")
	}
	if _, ok := setField(ups[0].set, "historianLastValue"); ok {
		t.Error("historianLastValue must not be updated when the dead band filters the sample")
	}
	if h := drainHist(p); len(h) != 0 {
		t.Errorf("dead band should have suppressed the historical sample, got %d", len(h))
	}
}

func TestBitstringValueString(t *testing.T) {
	p := newTestProcessor(t)
	fd := baseAnalog()
	// identity conversion for the bitstring
	for i := range fd {
		if fd[i].Key == "kconv1" {
			fd[i].Value = 1.0
		}
		if fd[i].Key == "kconv2" {
			fd[i].Value = 0.0
		}
		if fd[i].Key == "unit" {
			fd[i].Value = "Bits"
		}
	}
	sdu := bson.D{
		{Key: "valueAtSource", Value: 5.0},
		{Key: "asduAtSource", Value: "M_BO_NA_1"},
		{Key: "timeTag", Value: time.Now()},
	}
	p.handleChange(mkChange("update", fd, sdu))
	ups := drainRt(p)
	if len(ups) != 1 {
		t.Fatalf("expected 1 update, got %d", len(ups))
	}
	if v, _ := setField(ups[0].set, "valueString"); v != "101 Bits" {
		t.Errorf("valueString = %q, want %q", v, "101 Bits")
	}
}

func TestInactiveNodeIgnoresChanges(t *testing.T) {
	p := newTestProcessor(t)
	processActive.Store(false)
	defer processActive.Store(true)
	sdu := bson.D{
		{Key: "valueAtSource", Value: 1.0},
		{Key: "timeTag", Value: time.Now()},
	}
	p.handleChange(mkChange("update", baseDigital(), sdu))
	if ups := drainRt(p); len(ups) != 0 {
		t.Fatalf("a standby node must not write, got %d updates", len(ups))
	}
}

func TestHistoricalBackfillDoesNotUpdateRealtime(t *testing.T) {
	p := newTestProcessor(t)
	sdu := bson.D{
		{Key: "valueAtSource", Value: 1.0},
		{Key: "isHistorical", Value: true},
		{Key: "timeTag", Value: time.Now()},
		{Key: "timeTagAtSource", Value: time.Now().Add(-time.Hour)},
		{Key: "timeTagAtSourceOk", Value: true},
	}
	p.handleChange(mkChange("update", baseDigital(), sdu))
	if ups := drainRt(p); len(ups) != 0 {
		t.Fatalf("historical backfill must not touch realtimeData, got %d", len(ups))
	}
	// but it still produces the SOE entry
	if soe := drainSoe(p); len(soe) != 1 {
		t.Fatalf("expected the SOE entry, got %d", len(soe))
	}
}

func TestBeepOnPriorityZeroAlarm(t *testing.T) {
	p := newTestProcessor(t)
	fd := baseDigital()
	for i := range fd {
		if fd[i].Key == "priority" {
			fd[i].Value = 0.0
		}
	}
	sdu := bson.D{
		{Key: "valueAtSource", Value: 1.0},
		{Key: "timeTag", Value: time.Now()},
	}
	p.handleChange(mkChange("update", fd, sdu))
	ups := drainRt(p)
	if len(ups) != 3 {
		t.Fatalf("expected beep, counter and point updates, got %d", len(ups))
	}
	beep := ups[0]
	if v, _ := setField(beep.set, "beepType"); v != 2.0 {
		t.Errorf("beepType = %v, want 2", v)
	}
	if v, _ := setField(beep.set, "valueString"); v != "Beep Active" {
		t.Errorf("beep valueString = %v", v)
	}
	if len(beep.addToSet) != 1 || beep.addToSet[0].Key != "beepGroup1List" {
		t.Errorf("beepGroup1List not added: %v", beep.addToSet)
	}
}

func TestInsertProducesRealtimeSQLOnly(t *testing.T) {
	p := newTestProcessor(t)
	p.handleChange(mkChange("insert", baseDigital(), nil))
	if ups := drainRt(p); len(ups) != 0 {
		t.Fatalf("insert must not update, got %d", len(ups))
	}
	sql := drainSQL(p)
	if len(sql) != 1 {
		t.Fatalf("expected 1 SQL row, got %d", len(sql))
	}
	if !strings.Contains(sql[0], "to_json(") {
		t.Errorf("insert SQL row should wrap the document in to_json: %s", sql[0])
	}
}

// A digital change registers an alarm, active when in the alarm state,
// and ends the earlier alarms of the point; no change, no alarm.
func TestDigitalAlarmList(t *testing.T) {
	p := newTestProcessor(t)
	fd := bson.D{
		{Key: "_id", Value: 301.0},
		{Key: "tag", Value: "KAW2~CB1~ST"},
		{Key: "type", Value: "digital"},
		{Key: "value", Value: 0.0},
		{Key: "valueString", Value: "OPEN"},
		{Key: "alarmed", Value: false},
		{Key: "alarmDisabled", Value: false},
		{Key: "alarmState", Value: 1.0},
		{Key: "isEvent", Value: false},
		{Key: "invalid", Value: false},
		{Key: "stateTextTrue", Value: "CLOSED"},
		{Key: "stateTextFalse", Value: "OPEN"},
		{Key: "eventTextTrue", Value: "CLOSE"},
		{Key: "eventTextFalse", Value: "OPEN"},
		{Key: "unit", Value: ""},
		{Key: "group1", Value: "KAW2"},
		{Key: "priority", Value: 2.0},
		{Key: "updatesCnt", Value: 1.0},
		{Key: "timeTag", Value: time.Now().Add(-time.Minute)},
	}
	p.handleChange(mkChange("update", fd, bson.D{
		{Key: "valueAtSource", Value: 1.0},
		{Key: "timeTag", Value: time.Now()},
	}))
	alms := drainAlarms(p)
	if len(alms) != 1 || !alms[0].deactivate || alms[0].doc == nil {
		t.Fatalf("alarm list: %+v", alms)
	}
	if v, _ := setField(alms[0].doc, "alarmText"); v != "CLOSE" {
		t.Errorf("alarmText = %q", v)
	}
	if v, _ := setField(alms[0].doc, "active"); v != true {
		t.Errorf("active = %v, want true (alarmState 1, value 1)", v)
	}
	if _, ok := setField(alms[0].doc, "alarmRange"); ok {
		t.Error("alarmRange on a digital alarm")
	}

	// same value again: no alarm
	for i := range fd {
		switch fd[i].Key {
		case "value":
			fd[i].Value = 1.0
		case "alarmed":
			fd[i].Value = true
		}
	}
	p.handleChange(mkChange("update", fd, bson.D{
		{Key: "valueAtSource", Value: 1.0},
		{Key: "timeTag", Value: time.Now()},
	}))
	if alms := drainAlarms(p); len(alms) != 0 {
		t.Errorf("unchanged value: %+v", alms)
	}
}

// a value substituted by the operator is not replaced by the source, until
// the substitution ends
func TestSubstitutedPointIgnoresSource(t *testing.T) {
	sdu := bson.D{{Key: "valueAtSource", Value: 1.0}, {Key: "timeTag", Value: time.Now()},
		{Key: "timeTagAtSource", Value: time.Now()}, {Key: "timeTagAtSourceOk", Value: true}}
	for _, substituted := range []bool{true, false} {
		p := newTestProcessor(t)
		fd := append(baseDigital(), bson.E{Key: "substituted", Value: substituted})
		p.handleChange(mkChange("update", fd, sdu))
		n := len(drainRt(p)) + len(drainSoe(p)) + len(drainHist(p)) + len(drainAlarms(p)) + len(drainSQL(p))
		if substituted != (n == 0) {
			t.Errorf("substituted %v: %d writes", substituted, n)
		}
	}
}

// A range check hands back the source update already processed: the new limit
// raises its alarm without repeating the source event.
func TestRangeCheckDoesNotRepeatEvent(t *testing.T) {
	at := time.Now().Add(-time.Minute).Truncate(time.Millisecond)
	for _, c := range []struct {
		name    string
		limit   float64
		sourceT time.Time
		soe     int
	}{
		{"new limit passed", 5, at, 1},
		{"still inside the limits", 50, at, 0},
		{"new source time", 50, at.Add(time.Second), 1},
	} {
		p := newTestProcessor(t)
		fd := append(setDoc(baseAnalog(), map[string]any{
			"isEvent": true, "value": 11.0, "valueString": "11 MW", "hiLimit": c.limit,
		}), bson.E{Key: "timeTagAtSource", Value: at})
		p.handleChange(mkChange("update", fd, bson.D{
			{Key: "valueAtSource", Value: 5.0}, // 5*2 + 1 = 11
			{Key: "timeTag", Value: at},
			{Key: "timeTagAtSource", Value: c.sourceT},
			{Key: "rangeCheck", Value: 1.0},
		}))
		if n := len(drainSoe(p)); n != c.soe {
			t.Errorf("%s: %d SOE entries, want %d", c.name, n, c.soe)
		}
		ups := drainRt(p)
		if len(ups) != 1 {
			t.Fatalf("%s: %d updates, want 1", c.name, len(ups))
		}
		if v, _ := setField(ups[0].set, "alarmed"); v != (c.limit == 5) {
			t.Errorf("%s: alarmed = %v", c.name, v)
		}
	}
}
