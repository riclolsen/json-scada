/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package mapping

import (
	"strconv"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jsrtdata"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// SourceDataUpdate is the sourceDataUpdate sub-document of a sample.
//
// timeTagAtSource stays null: the sample time is that of the collector, and
// both data processors would take any source time as an event of the device
// (an SOE record and a beep at every sample of an alarmed digital). The
// collector time and the ownership generation go in fields of their own,
// which order the writes and which the processors do not read.
func (s Sample) SourceDataUpdate(connection int, generation float64, received time.Time) jsrtdata.SourceDataUpdate {
	return jsrtdata.SourceDataUpdate{
		ValueAtSource:       s.Value,
		ValueStringAtSource: s.ValueString,
		TimeTagAtSource:     nil,
		TimeTagAtSourceOk:   false,
		TimeTag:             received,
		Extra: bson.M{
			"originator":        DriverName + "|" + strconv.Itoa(connection),
			"transientAtSource": false,
			"collectorTimeTag":  s.Time,
			"ownerGeneration":   generation,
		},
	}
}
