/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package store

import (
	"context"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jsrtdata"
	"github.com/riclolsen/json-scada/src/go-common/jstags"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// CreateSystemPoint creates a digital system point that alarms when on.
func (m Mongo) CreateSystemPoint(ctx context.Context, key float64, tag, description, on, off string) error {
	doc := jstags.BaseDoc()
	fields := bson.M{
		"tag": tag, "type": "digital", "origin": "system", "description": "_System~Alarm Analytics~" + description,
		"ungroupedDescription": description, "group1": "_System", "group2": "Alarm Analytics", "group3": "",
		"alarmState": 1.0, "stateTextTrue": on, "stateTextFalse": off, "eventTextTrue": on, "eventTextFalse": off,
		"priority": 1.0, "value": 0.0, "valueString": off, "valueJson": "", "invalid": false, "invalidDetectTimeout": 0.0,
		"alarmRange": 0.0, "commandOfSupervised": 0.0, "supervisedOfCommand": 0.0, "protocolDestinations": bson.A{},
		"protocolSourceConnectionNumber": 0.0, "protocolSourceCommonAddress": 0.0, "protocolSourceObjectAddress": 0.0,
		"protocolSourceASDU": 0.0, "protocolSourceCommandDuration": 0.0, "protocolSourceCommandUseSBO": false,
		"timeTag": time.Now(),
	}
	for k, v := range fields {
		doc[k] = v
	}
	_, err := m.points().UpdateOne(ctx, bson.M{"_id": key}, bson.M{"$setOnInsert": doc}, options.UpdateOne().SetUpsert(true))
	return err
}

// SetSystemPoint writes a system point as a protocol driver would, so that the
// data processor handles its alarm.
func (m Mongo) SetSystemPoint(ctx context.Context, tag string, on bool) error {
	value := 0.0
	if on {
		value = 1
	}
	now := time.Now()
	_, err := m.points().UpdateOne(ctx, bson.M{"tag": tag}, jsrtdata.SourceDataUpdate{
		ValueAtSource: value, CauseOfTransmissionAtSource: "3", TimeTagAtSource: nil, TimeTag: now,
	}.SetDoc())
	return err
}
