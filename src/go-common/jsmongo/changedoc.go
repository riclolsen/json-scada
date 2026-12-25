/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

package jsmongo

import (
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// ChangeEvent is the part of a realtimeData change stream event a protocol
// server needs (the stream opened with fullDocument: updateLookup).
type ChangeEvent struct {
	OperationType     string   `bson:"operationType"`
	FullDocument      bson.Raw `bson:"fullDocument"`
	UpdateDescription struct {
		UpdatedFields bson.Raw `bson:"updatedFields"`
	} `bson:"updateDescription"`
}

// Doc is the point as this change wrote it. The fullDocument of an
// updateLookup stream is the point when the event is read, not when it was
// written: two writes a few milliseconds apart both arrive with the second
// write's values, so the first value is lost and the second is sent twice.
// The fields this update set are put back over the looked-up document, so
// each event carries its own value, quality and time. Nil when the point is
// gone (deleted after the write).
func (ev *ChangeEvent) Doc() bson.M {
	if len(ev.FullDocument) == 0 {
		return nil
	}
	var doc bson.M
	if err := bson.Unmarshal(ev.FullDocument, &doc); err != nil || doc == nil {
		return nil
	}
	if ev.OperationType != "update" || len(ev.UpdateDescription.UpdatedFields) == 0 {
		return doc
	}
	var set bson.M
	if err := bson.Unmarshal(ev.UpdateDescription.UpdatedFields, &set); err != nil {
		return doc
	}
	for k, v := range set {
		// a dotted path changes part of an embedded document (configuration,
		// sourceDataUpdate.*): the looked-up document has it already
		if !strings.Contains(k, ".") {
			doc[k] = v
		}
	}
	return doc
}

// DocRaw is Doc encoded again, for a caller that decodes into a struct.
func (ev *ChangeEvent) DocRaw() bson.Raw {
	doc := ev.Doc()
	if doc == nil {
		return nil
	}
	b, err := bson.Marshal(doc)
	if err != nil {
		return ev.FullDocument
	}
	return b
}
