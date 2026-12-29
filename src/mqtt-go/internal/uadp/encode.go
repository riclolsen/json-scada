/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package uadp

import (
	"time"

	"github.com/gopcua/opcua/ua"
)

// EncodeDataSet writes a NetworkMessage with one data set, its fields as
// DataValue. major and minor are the version of its metadata.
func EncodeDataSet(publisher string, writer, seq uint16, frame Frame, at time.Time, major, minor uint32, fields []Field) ([]byte, error) {
	b := ua.NewBuffer(nil)
	b.WriteByte(version | flagPublisher | flagPayload | flagExt1)
	b.WriteByte(ext1PublisherString)
	b.WriteString(publisher)
	b.WriteByte(1)
	b.WriteUint16(writer)

	b.WriteByte(setValid | byte(DataValues)<<1 | setSequence | setMajor | setMinor | setFlags2)
	b.WriteByte(byte(frame) | setTime)
	b.WriteUint16(seq)
	b.WriteTime(at)
	b.WriteUint32(major)
	b.WriteUint32(minor)
	b.WriteUint16(uint16(len(fields)))
	for _, f := range fields {
		if frame == DeltaFrame {
			b.WriteUint16(uint16(f.Index))
		}
		b.WriteStruct(f.Value)
	}
	return b.ReadN(b.Len()), b.Error()
}

// announcement starts a discovery announcement, with the flags that the
// standard fixes: there is a security header, with no security.
func announcement(publisher string, seq uint16, kind byte) *ua.Buffer {
	b := ua.NewBuffer(nil)
	b.WriteByte(version | flagPublisher | flagExt1)
	b.WriteByte(ext1PublisherString | ext1Security | ext1Ext2)
	b.WriteByte(typeAnnouncement << 2)
	b.WriteString(publisher)
	b.WriteByte(0)   // security flags
	b.WriteUint32(0) // token
	b.WriteByte(0)   // length of the nonce
	b.WriteByte(kind)
	b.WriteUint16(seq)
	return b
}

// EncodeMetaData writes the announcement of the metadata of a writer.
func EncodeMetaData(publisher string, seq, writer uint16, m *ua.DataSetMetaDataType) ([]byte, error) {
	b := announcement(publisher, seq, announceMetaData)
	b.WriteUint16(writer)
	b.WriteStruct(m)
	b.WriteUint32(0) // Good
	return b.ReadN(b.Len()), b.Error()
}

// EncodeStatus writes the state of a publisher that a broker watches.
func EncodeStatus(publisher string, seq uint16, state uint32) ([]byte, error) {
	b := announcement(publisher, seq, announceApplication)
	b.WriteUint16(2) // status
	b.WriteBool(false)
	b.WriteUint32(state)
	return b.ReadN(b.Len()), b.Error()
}
