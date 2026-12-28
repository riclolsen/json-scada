/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package uadp reads and writes the binary messages of OPC UA PubSub (OPC
// 10000-14, 7.2.4). Messages come from whoever may publish: every length is
// checked against the bytes that are there.
package uadp

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/gopcua/opcua/ua"
)

// Flags of the headers.
const (
	version = 1

	flagPublisher = 0x10
	flagGroup     = 0x20
	flagPayload   = 0x40
	flagExt1      = 0x80

	ext1PublisherString = 4 // of the 3 bits with the type of the PublisherId
	ext1Class           = 0x08
	ext1Security        = 0x10
	ext1Timestamp       = 0x20
	ext1Picoseconds     = 0x40
	ext1Ext2            = 0x80

	ext2Chunk        = 0x01
	ext2Promoted     = 0x02
	ext2Action       = 0x20
	typeData         = 0
	typeProbe        = 1
	typeAnnouncement = 2

	setValid    = 0x01
	setSequence = 0x08
	setStatus   = 0x10
	setMajor    = 0x20
	setMinor    = 0x40
	setFlags2   = 0x80
	setTime     = 0x10 // of the second byte
	setPico     = 0x20

	announceMetaData    = 2
	announceApplication = 5
)

// Encoding is how the fields of a data set message are written.
type Encoding byte

// The field encodings.
const (
	Variants Encoding = iota
	RawData
	DataValues
)

// Frame is the type of a data set message.
type Frame byte

// The types of data set messages that have fields.
const (
	KeyFrame Frame = iota
	DeltaFrame
	Event
	KeepAlive
)

var (
	// ErrSecured is a signed or encrypted message.
	ErrSecured = errors.New("signed or encrypted UADP message, which is not supported")
	errShort   = errors.New("UADP message cut short")
)

// Message is a NetworkMessage. One of Sets, Meta and Chunk is set; none is for
// the kinds of messages this package has no use for.
type Message struct {
	Publisher string // "" without one
	Timestamp time.Time
	Sets      []DataSet
	Meta      *MetaData
	Chunk     *Chunk
}

// MetaData describes the data set of a writer.
type MetaData struct {
	Writer uint16
	Data   ua.DataSetMetaDataType
}

// DataSet is a data set message.
type DataSet struct {
	Writer    uint16 // 0 when it is not told
	Frame     Frame
	Encoding  Encoding
	Timestamp time.Time
	Status    ua.StatusCode
	Major     uint32 // version of the metadata
	HasMajor  bool
	body      []byte
}

// Chunk is a part of a message.
type Chunk struct {
	kind          byte
	writer        uint16
	seq           uint16
	offset, total uint32
	data          []byte
}

// Field is a field of a data set, by its position from 0.
type Field struct {
	Index int
	Value *ua.DataValue
}

// FieldType is what the metadata tells of a field.
type FieldType struct {
	Name      string
	BuiltIn   byte // number of the built-in type
	Rank      int32
	MaxString uint32
	Dims      []uint32
}

// Types are the fields of a data set in order.
func Types(m *ua.DataSetMetaDataType) []FieldType {
	out := make([]FieldType, 0, len(m.Fields))
	for _, f := range m.Fields {
		if f == nil {
			f = &ua.FieldMetaData{}
		}
		t := FieldType{Name: f.Name, BuiltIn: f.BuiltInType, Rank: f.ValueRank, MaxString: f.MaxStringLength, Dims: f.ArrayDimensions}
		if t.BuiltIn == 0 && f.DataType != nil && f.DataType.Namespace() == 0 && f.DataType.IntID() <= 25 {
			t.BuiltIn = byte(f.DataType.IntID())
		}
		out = append(out, t)
	}
	return out
}

// guard turns a panic of the codec into an error: a message of anyone must not
// end the driver.
func guard(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("UADP message not read: %v", r)
	}
}

func check(b *ua.Buffer) error {
	if b.Error() != nil {
		return errShort
	}
	return nil
}

// Is tells whether a payload may be UADP. JSON never starts like this.
func Is(b []byte) bool { return len(b) > 0 && b[0]&0x0f == version }

// Decode reads a NetworkMessage.
func Decode(p []byte) (m *Message, err error) {
	defer guard(&err)
	b := ua.NewBuffer(p)
	flags := b.ReadByte()
	if b.Error() != nil || flags&0x0f != version {
		return nil, errors.New("not a UADP message of version 1")
	}
	var ext1, ext2 byte
	if flags&flagExt1 != 0 {
		ext1 = b.ReadByte()
	}
	if ext1&ext1Ext2 != 0 {
		ext2 = b.ReadByte()
	}
	m = &Message{}
	if flags&flagPublisher != 0 {
		switch ext1 & 7 {
		case 0:
			m.Publisher = strconv.Itoa(int(b.ReadByte()))
		case 1:
			m.Publisher = strconv.Itoa(int(b.ReadUint16()))
		case 2:
			m.Publisher = strconv.FormatUint(uint64(b.ReadUint32()), 10)
		case 3:
			m.Publisher = strconv.FormatUint(b.ReadUint64(), 10)
		case ext1PublisherString:
			m.Publisher = b.ReadString()
		default:
			return nil, errors.New("UADP message with an unknown type of PublisherId")
		}
	}
	if ext1&ext1Class != 0 {
		b.ReadN(16)
	}
	if flags&flagGroup != 0 {
		g := b.ReadByte()
		for bit, size := range map[byte]int{1: 2, 2: 4, 4: 2, 8: 2} {
			if g&bit != 0 {
				b.ReadN(size)
			}
		}
	}
	kind, chunk := ext2>>2&7, ext2&ext2Chunk != 0
	var writers []uint16
	if flags&flagPayload != 0 && kind == typeData {
		n := 1
		if !chunk {
			n = int(b.ReadByte())
		}
		for range n {
			writers = append(writers, b.ReadUint16())
		}
		if n == 0 {
			return nil, errors.New("UADP message without data sets")
		}
	}
	if ext1&ext1Timestamp != 0 {
		m.Timestamp = b.ReadTime()
	}
	if ext1&ext1Picoseconds != 0 {
		b.ReadUint16()
	}
	if ext2&ext2Promoted != 0 {
		b.ReadN(int(b.ReadUint16()))
	}
	if ext1&ext1Security != 0 {
		// announcements have this header also without security
		s := b.ReadByte()
		if s&3 != 0 {
			return nil, ErrSecured
		}
		b.ReadUint32()
		b.ReadN(int(b.ReadByte()))
		if s&4 != 0 {
			b.ReadUint16()
		}
	}
	if err := check(b); err != nil {
		return nil, err
	}
	if ext2&ext2Action != 0 || kind != typeData && kind != typeAnnouncement {
		return m, nil
	}
	if chunk {
		c := &Chunk{kind: kind, seq: b.ReadUint16(), offset: b.ReadUint32(), total: b.ReadUint32()}
		c.data = b.ReadBytes()
		if len(writers) > 0 {
			c.writer = writers[0]
		}
		m.Chunk = c
		return m, check(b)
	}
	return m, m.payload(kind, writers, b.ReadN(b.Len()))
}

func (m *Message) payload(kind byte, writers []uint16, p []byte) (err error) {
	if kind == typeAnnouncement {
		m.Meta, err = decodeAnnouncement(p)
		return err
	}
	if len(writers) < 2 {
		// without a payload header there may be more than one, but only the
		// configuration of the publisher tells it
		s, err := decodeSet(p)
		if err != nil || s == nil {
			return err
		}
		if len(writers) == 1 {
			s.Writer = writers[0]
		}
		m.Sets = []DataSet{*s}
		return nil
	}
	b := ua.NewBuffer(p)
	sizes := make([]int, len(writers))
	for i := range sizes {
		sizes[i] = int(b.ReadUint16())
	}
	for i, n := range sizes {
		part := b.ReadN(n)
		if err := check(b); err != nil {
			return err
		}
		s, err := decodeSet(part)
		if err != nil {
			return err
		}
		if s != nil {
			s.Writer = writers[i]
			m.Sets = append(m.Sets, *s)
		}
	}
	return nil
}

func decodeAnnouncement(p []byte) (*MetaData, error) {
	b := ua.NewBuffer(p)
	kind := b.ReadByte()
	b.ReadUint16() // sequence number
	if kind != announceMetaData {
		return nil, check(b)
	}
	m := &MetaData{Writer: b.ReadUint16()}
	b.ReadStruct(&m.Data)
	status := ua.StatusCode(b.ReadUint32())
	if b.Error() != nil {
		return nil, fmt.Errorf("UADP metadata not read: %w", b.Error())
	}
	if Severity(status) == 2 {
		return nil, fmt.Errorf("the publisher has no metadata for the writer %d: %v", m.Writer, status)
	}
	return m, nil
}

// Severity is 0 for Good, 1 for Uncertain and 2 for Bad.
func Severity(s ua.StatusCode) int { return min(int(uint32(s)>>30), 2) }

// decodeSet reads the header of a data set message; nil is one that the
// publisher marked as not valid.
func decodeSet(p []byte) (*DataSet, error) {
	b := ua.NewBuffer(p)
	f1 := b.ReadByte()
	var f2 byte
	if f1&setFlags2 != 0 {
		f2 = b.ReadByte()
	}
	if b.Error() == nil && f1&setValid == 0 {
		return nil, nil
	}
	s := &DataSet{Encoding: Encoding(f1 >> 1 & 3), Frame: Frame(f2 & 0x0f)}
	if f1&setSequence != 0 {
		b.ReadUint16()
	}
	if f2&setTime != 0 {
		s.Timestamp = b.ReadTime()
	}
	if f2&setPico != 0 {
		b.ReadUint16()
	}
	if f1&setStatus != 0 {
		s.Status = ua.StatusCode(uint32(b.ReadUint16()) << 16)
	}
	if f1&setMajor != 0 {
		s.Major, s.HasMajor = b.ReadUint32(), true
	}
	if f1&setMinor != 0 {
		b.ReadUint32()
	}
	if err := check(b); err != nil {
		return nil, err
	}
	s.body = b.ReadN(b.Len())
	return s, nil
}

// Empty tells that there are no fields: a keep-alive or a heartbeat, or a type
// of message that is not data.
func (s *DataSet) Empty() bool { return s.Frame > Event || len(s.body) == 0 }

// Fields reads the fields. types is only needed for RawData.
func (s *DataSet) Fields(types []FieldType) (out []Field, err error) {
	defer guard(&err)
	if s.Empty() {
		return nil, nil
	}
	b := ua.NewBuffer(s.body)
	switch s.Encoding {
	case RawData:
		if s.Frame != KeyFrame {
			return nil, errors.New("RawData is only for key frames")
		}
		for i, t := range types {
			v, err := rawField(b, t)
			if err != nil {
				return nil, fmt.Errorf("field %d (%s) in RawData: %w", i+1, t.Name, err)
			}
			out = append(out, Field{i, &ua.DataValue{EncodingMask: ua.DataValueValue, Value: v}})
		}
		return out, nil
	case Variants, DataValues:
	default:
		return nil, errors.New("unknown encoding of the fields")
	}
	n := int(b.ReadUint16())
	for i := range n {
		f := Field{Index: i, Value: &ua.DataValue{}}
		if s.Frame == DeltaFrame {
			f.Index = int(b.ReadUint16())
		}
		if s.Encoding == DataValues {
			b.ReadStruct(f.Value)
		} else {
			f.Value.EncodingMask, f.Value.Value = ua.DataValueValue, &ua.Variant{}
			b.ReadStruct(f.Value.Value)
		}
		if b.Error() != nil {
			return nil, fmt.Errorf("field %d of %d: %w", i+1, n, b.Error())
		}
		out = append(out, f)
	}
	return out, nil
}

// maxRawArray is the longest array read in RawData.
const maxRawArray = 0xffff

// rawField reads a field written without its type.
func rawField(b *ua.Buffer, t FieldType) (*ua.Variant, error) {
	switch t.Rank {
	case -1:
		v, err := rawScalar(b, t)
		if err != nil {
			return nil, err
		}
		return ua.NewVariant(v)
	case 1:
	default:
		return nil, fmt.Errorf("ValueRank %d is not supported", t.Rank)
	}
	n := int(int32(b.ReadUint32()))
	limit := n
	if len(t.Dims) == 1 && t.Dims[0] > 0 {
		limit = int(t.Dims[0])
	}
	if n > limit || limit > maxRawArray {
		return nil, fmt.Errorf("array of %d elements", n)
	}
	list := []*ua.Variant{}
	for i := range max(limit, 0) {
		v, err := rawScalar(b, t) // after n it is padding, of the same size
		if err != nil {
			return nil, err
		}
		if i < n {
			x, err := ua.NewVariant(v)
			if err != nil {
				return nil, err
			}
			list = append(list, x)
		}
	}
	return ua.NewVariant(list)
}

func rawScalar(b *ua.Buffer, t FieldType) (v any, err error) {
	switch ua.TypeID(t.BuiltIn) {
	case ua.TypeIDBoolean:
		v = b.ReadBool()
	case ua.TypeIDSByte:
		v = b.ReadInt8()
	case ua.TypeIDByte:
		v = b.ReadByte()
	case ua.TypeIDInt16:
		v = b.ReadInt16()
	case ua.TypeIDUint16:
		v = b.ReadUint16()
	case ua.TypeIDInt32:
		v = b.ReadInt32()
	case ua.TypeIDUint32:
		v = b.ReadUint32()
	case ua.TypeIDInt64:
		v = b.ReadInt64()
	case ua.TypeIDUint64:
		v = b.ReadUint64()
	case ua.TypeIDFloat:
		v = b.ReadFloat32()
	case ua.TypeIDDouble:
		v = b.ReadFloat64()
	case ua.TypeIDDateTime:
		v = b.ReadTime()
	case ua.TypeIDStatusCode:
		v = ua.StatusCode(b.ReadUint32())
	case ua.TypeIDGUID:
		g := &ua.GUID{}
		b.ReadStruct(g)
		v = g
	case ua.TypeIDString, ua.TypeIDByteString:
		d := b.ReadBytes()
		if t.MaxString > 0 {
			if len(d) > int(t.MaxString) {
				return nil, errors.New("longer than its MaxStringLength")
			}
			b.ReadN(int(t.MaxString) - len(d))
		}
		if ua.TypeID(t.BuiltIn) == ua.TypeIDString {
			v = string(d)
		} else {
			v = slices.Clone(d)
		}
	default:
		return nil, fmt.Errorf("the built-in type %d is not supported", t.BuiltIn)
	}
	return v, check(b)
}
