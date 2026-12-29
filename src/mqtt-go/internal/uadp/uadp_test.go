/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package uadp

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gopcua/opcua/ua"
)

// raw is a message written byte by byte, from the tables of OPC 10000-14.
func raw(t *testing.T, parts ...string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(strings.Join(parts, ""), " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func show(t *testing.T, s DataSet, types []FieldType) string {
	t.Helper()
	fields, err := s.Fields(types)
	if err != nil {
		return err.Error()
	}
	out := fmt.Sprintf("w%d f%d", s.Writer, s.Frame)
	for _, f := range fields {
		var v any
		if f.Value.Value != nil {
			v = f.Value.Value.Value()
		}
		out += fmt.Sprintf(" %d=%v", f.Index, v)
	}
	return out
}

func TestDecode(t *testing.T) {
	// a Variant field each: Int16 5 and Boolean true
	const two = "0200 04 0500 01 01"
	for name, c := range map[string]struct {
		msg             []byte
		publisher, sets string
	}{
		"bare":        {raw(t, "01", "01"+two), "", "w0 f0 0=5 1=true"},
		"byte":        {raw(t, "51 07 01 0300", "01"+two), "7", "w3 f0 0=5 1=true"},
		"uint16":      {raw(t, "d1 01 0102 01 0300", "01"+two), "513", "w3 f0 0=5 1=true"},
		"uint32":      {raw(t, "d1 02 01000100 01 0300", "01"+two), "65537", "w3 f0 0=5 1=true"},
		"uint64":      {raw(t, "d1 03 ffffffffffffffff 01 0300", "01"+two), "18446744073709551615", "w3 f0 0=5 1=true"},
		"string":      {raw(t, "d1 04 02000000 4142 01 0300", "01"+two), "AB", "w3 f0 0=5 1=true"},
		"all headers": {raw(t, "f1 e9 02 0102 00112233445566778899aabbccddeeff 0f 0100 02000000 0300 0400 01 0300 0080c0d5c1c0dc01 0500 0300 04 0900", "01"+two), "513", "w3 f0 0=5 1=true"},
		"two sets":    {raw(t, "51 07 02 0300 0400 0800 0800", "01"+two, "01"+two), "7", "w3 f0 0=5 1=true|w4 f0 0=5 1=true"},
		"one invalid": {raw(t, "51 07 02 0300 0400 0100 0800", "00", "01"+two), "7", "w4 f0 0=5 1=true"},
		"set header":  {raw(t, "51 07 01 0300", "f9 30 0100 0080c0d5c1c0dc01 0700 0080 05000000 06000000", two), "7", "w3 f0 0=5 1=true"},
		"delta":       {raw(t, "51 07 01 0300", "81 01 0100 0400 01 01"), "7", "w3 f1 4=true"},
		"keep-alive":  {raw(t, "51 07 01 0300", "89 03 0900"), "7", "w3 f3"},
		"heartbeat":   {raw(t, "51 07 01 0300", "29 0000 00000000"), "7", "w3 f0"},
		"data values": {raw(t, "51 07 01 0300", "05 0200 03 04 0500 00000040 01 01 00"), "7", "w3 f0 0=5 1=false"},
		"probe":       {raw(t, "91 80 04 07 01 02 00000000"), "7", ""},
		"action":      {raw(t, "91 80 20 07 00"), "7", ""},
	} {
		m, err := Decode(c.msg)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var got []string
		for _, s := range m.Sets {
			got = append(got, show(t, s, nil))
		}
		if m.Publisher != c.publisher || strings.Join(got, "|") != c.sets {
			t.Errorf("%s: publisher %q, %q", name, m.Publisher, got)
		}
	}
	m, err := Decode(raw(t, "51 07 01 0300", "f9 30 0100 0080c0d5c1c0dc01 0700 0080 05000000 06000000", two))
	if err != nil {
		t.Fatal(err)
	}
	if s := m.Sets[0]; s.Status != 0x80000000 || !s.HasMajor || s.Major != 5 || s.Timestamp.IsZero() {
		t.Errorf("header: %+v", s)
	}
}

func TestDecodeRefuses(t *testing.T) {
	for _, msg := range []string{
		"d1 10 07 01 0300 01 01000000 00 01 0000",    // signed
		"d1 10 07 01 0300 02 01000000 00 0011223344", // encrypted
	} {
		if m, err := Decode(raw(t, msg)); !errors.Is(err, ErrSecured) {
			t.Errorf("secured: %+v %v", m, err)
		}
	}
	for _, msg := range []string{"", "02 00", "d1 05 07", "51 07 02 0300 0400 ff00 0100 01"} {
		if m, err := Decode(raw(t, msg)); err == nil {
			t.Errorf("%s: %+v", msg, m)
		}
	}
	// lengths that are not in the message
	for _, body := range []string{"01 ffff 04 0500", "01 0100 8c ffffff7f", "01 0100 86 ffffffff", "07 0100 01"} {
		m, err := Decode(raw(t, "51 07 01 0300", body))
		if err != nil {
			t.Errorf("%s: %v", body, err)
			continue
		}
		if f, err := m.Sets[0].Fields(nil); err == nil && len(f) != 1 {
			t.Errorf("%s: %+v", body, f)
		}
	}
}

func TestRawData(t *testing.T) {
	types := []FieldType{{Name: "i", BuiltIn: 4, Rank: -1}, {Name: "s", BuiltIn: 12, Rank: -1, MaxString: 4}, {Name: "a", BuiltIn: 5, Rank: 1, Dims: []uint32{3}}, {Name: "d", BuiltIn: 11, Rank: -1}}
	body := "03 feff 02000000 4142 0000 02000000 0100 0200 0000 000000000000f83f"
	m, err := Decode(raw(t, "51 07 01 0300", body))
	if err != nil {
		t.Fatal(err)
	}
	fields, err := m.Sets[0].Fields(types)
	if err != nil || len(fields) != 4 {
		t.Fatal(fields, err)
	}
	if fields[0].Value.Value.Value() != int16(-2) || fields[1].Value.Value.Value() != "AB" || fields[3].Value.Value.Value() != 1.5 {
		t.Errorf("values: %v", show(t, m.Sets[0], types))
	}
	if l, _ := fields[2].Value.Value.Value().([]*ua.Variant); len(l) != 2 || l[1].Value() != uint16(2) {
		t.Errorf("array: %v", fields[2].Value.Value.Value())
	}
	for _, bad := range [][]FieldType{
		append(types[:4:4], types[0]),           // longer than the message
		{{BuiltIn: 22, Rank: -1}},               // a structure
		{{BuiltIn: 4, Rank: 2}},                 // a matrix
		{{BuiltIn: 5, Rank: 1}, {}},             // a length out of the message
		{{BuiltIn: 12, Rank: -1, MaxString: 1}}, // a string longer than it may be
	} {
		if f, err := m.Sets[0].Fields(bad); err == nil {
			t.Errorf("%+v: %v", bad, f)
		}
	}
}

func TestChunks(t *testing.T) {
	whole := raw(t, "01 0200 04 0500 01 01")
	part := func(seq uint16, from, to int) *Message {
		b := ua.NewBuffer(nil)
		for _, c := range raw(t, "d1 80 01 07 0300") {
			b.WriteByte(c)
		}
		b.WriteUint16(seq)
		b.WriteUint32(uint32(from))
		b.WriteUint32(uint32(len(whole)))
		b.WriteByteString(whole[from:to])
		m, err := Decode(b.ReadN(b.Len()))
		if err != nil || m.Chunk == nil {
			t.Fatal(m, err)
		}
		return m
	}
	var c Chunks
	add := func(m *Message, want string) {
		t.Helper()
		done, err := c.Add("t", m)
		got := fmt.Sprint(done, err)
		if done && err == nil {
			got = show(t, m.Sets[0], nil)
		}
		if got != want {
			t.Errorf("%s, not %s", got, want)
		}
	}
	const all = "w3 f0 0=5 1=true"
	add(part(1, 3, 8), "false <nil>") // in any order
	add(part(1, 3, 8), "false <nil>")
	add(part(1, 0, 3), all)
	add(part(2, 0, 3), "false <nil>")
	add(part(3, 3, 8), "false <nil>") // the rest of another message
	add(part(3, 0, 3), all)
	if len(c.list) != 0 || c.bytes != 0 {
		t.Errorf("left: %+v", c)
	}
	m := part(4, 0, 3)
	m.Chunk.total = maxPartialBytes + 1
	add(m, "false invalid UADP chunk: 3 bytes at 0 of 67108865")
	for i := range 3 * maxPartial {
		m := part(5, 0, 3)
		m.Publisher = fmt.Sprint(i)
		add(m, "false <nil>")
	}
	if len(c.list) != maxPartial || c.bytes != 3*maxPartial {
		t.Errorf("%d messages and %d bytes kept", len(c.list), c.bytes)
	}
}

func field(i int, v any) Field {
	d := &ua.DataValue{Value: ua.MustVariant(v), Status: 0x40900000, SourceTimestamp: time.UnixMilli(1750000000123)}
	d.UpdateMask()
	return Field{i, d}
}

func samples(t testing.TB) (out [][]byte) {
	at := time.UnixMilli(1750000000123)
	add := func(b []byte, err error) {
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, b)
	}
	add(EncodeDataSet("P", 5, 9, KeyFrame, at, 77, 78, []Field{field(0, 1.5), field(1, true), field(2, "x")}))
	add(EncodeDataSet("P", 5, 9, DeltaFrame, at, 77, 78, []Field{field(2, "y")}))
	add(EncodeMetaData("P", 3, 5, &ua.DataSetMetaDataType{Name: "N", Description: ua.NewLocalizedText(""), DataSetClassID: ua.NewGUID("00000000-0000-0000-0000-000000000000"),
		Fields: []*ua.FieldMetaData{{Name: "T", Description: ua.NewLocalizedText("d"), BuiltInType: 11, DataType: ua.NewNumericNodeID(0, 11), ValueRank: -1,
			DataSetFieldID: ua.NewGUID("00000000-0000-0000-0000-000000000001")}},
		ConfigurationVersion: &ua.ConfigurationVersionDataType{MajorVersion: 77, MinorVersion: 78}}))
	add(EncodeStatus("P", 4, 2))
	return out
}

func TestEncode(t *testing.T) {
	l := samples(t)
	for i, want := range []string{"w5 f0 0=1.5 1=true 2=x", "w5 f1 2=y"} {
		m, err := Decode(l[i])
		if err != nil || m.Publisher != "P" || len(m.Sets) != 1 {
			t.Fatal(m, err)
		}
		if got := show(t, m.Sets[0], nil); got != want || m.Sets[0].Major != 77 || !m.Sets[0].Timestamp.Equal(time.UnixMilli(1750000000123)) {
			t.Errorf("%s %+v", got, m.Sets[0])
		}
		f, _ := m.Sets[0].Fields(nil)
		if f[0].Value.Status != 0x40900000 || !f[0].Value.SourceTimestamp.Equal(time.UnixMilli(1750000000123)) {
			t.Errorf("field: %+v", f[0].Value)
		}
	}
	m, err := Decode(l[2])
	if err != nil || m.Meta == nil {
		t.Fatal(m, err)
	}
	if f := Types(&m.Meta.Data); m.Meta.Writer != 5 || m.Meta.Data.ConfigurationVersion.MajorVersion != 77 || len(f) != 1 || f[0].Name != "T" || f[0].BuiltIn != 11 {
		t.Errorf("metadata: %+v %+v", m.Meta, f)
	}
	if m, err := Decode(l[3]); err != nil || m.Meta != nil || m.Sets != nil {
		t.Errorf("status: %+v %v", m, err)
	}
	// flags, PublisherId, security header without security, type 5, sequence, status 2, not cyclic, Operational
	if got, want := hex.EncodeToString(l[3]), "9194080100000050000000000000050400020000"+"02000000"; got != want {
		t.Errorf("status:\n%s\n%s", got, want)
	}
}

func FuzzDecode(f *testing.F) {
	for _, b := range samples(f) {
		f.Add(b)
	}
	types := []FieldType{{BuiltIn: 4, Rank: -1}, {BuiltIn: 12, Rank: 1}, {BuiltIn: 15, Rank: -1, MaxString: 9}}
	f.Fuzz(func(t *testing.T, b []byte) {
		m, err := Decode(b)
		if err != nil {
			return
		}
		if m.Chunk != nil {
			_, _ = new(Chunks).Add("t", m)
		}
		for i := range m.Sets {
			_, _ = m.Sets[i].Fields(types)
		}
	})
}

// Every message cut at any byte is an error or less fields, never a panic.
func TestTruncated(t *testing.T) {
	for _, b := range samples(t) {
		for n := range b {
			m, err := Decode(b[:n])
			if err != nil {
				if strings.Contains(err.Error(), "not read: runtime") {
					t.Errorf("%d of %x: %v", n, b, err)
				}
				continue
			}
			for i := range m.Sets {
				if f, err := m.Sets[i].Fields(nil); err == nil && len(f) > 0 {
					t.Errorf("%d of %d bytes read: %v", n, len(b), f)
				}
			}
		}
	}
}
