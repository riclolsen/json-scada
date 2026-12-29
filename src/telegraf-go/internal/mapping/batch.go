/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package mapping turns the JSON batches of the Telegraf HTTP output into
// point samples. It has no database or network access.
package mapping

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Limits of a batch.
const (
	MaxBytes   = 1 << 20
	MaxMetrics = 100
	MaxFields  = 256 // the mongodb input has about 170
)

// The accepted timestamps are epoch milliseconds. Outside this range they are
// seconds, microseconds or nonsense: 1973-03-03 to 5138-11-16.
const (
	minTimestampMs = 1e11
	maxTimestampMs = 1e14
)

// ErrEnvelope rejects a whole batch.
var ErrEnvelope = errors.New("invalid batch")

// Metric is one metric of a batch. Numbers are json.Number.
type Metric struct {
	Name      string
	Tags      map[string]string
	Fields    map[string]any
	Timestamp int64 // epoch milliseconds
}

// DecodeBatch reads {"metrics":[...]}. Anything else rejects the whole batch.
func DecodeBatch(data []byte) ([]Metric, error) {
	bad := func(format string, args ...any) ([]Metric, error) {
		return nil, fmt.Errorf("%w: "+format, append([]any{ErrEnvelope}, args...)...)
	}
	if len(data) > MaxBytes {
		return bad("more than %d bytes", MaxBytes)
	}
	var env struct {
		Metrics []struct {
			Name      string             `json:"name"`
			Tags      map[string]*string `json:"tags"`
			Fields    map[string]any     `json:"fields"`
			Timestamp *json.Number       `json:"timestamp"`
		} `json:"metrics"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	d.UseNumber()
	if err := d.Decode(&env); err != nil {
		return bad("%v", err)
	}
	if _, err := d.Token(); err != io.EOF {
		return bad("data after the JSON object")
	}
	if len(env.Metrics) == 0 || len(env.Metrics) > MaxMetrics {
		return bad("needs 1 to %d metrics", MaxMetrics)
	}
	out := make([]Metric, 0, len(env.Metrics))
	for i, m := range env.Metrics {
		if m.Name == "" || m.Fields == nil || m.Timestamp == nil {
			return bad("metric %d lacks name, fields or timestamp", i)
		}
		if len(m.Fields) > MaxFields {
			return bad("metric %d has more than %d fields", i, MaxFields)
		}
		ts, err := m.Timestamp.Int64()
		if err != nil || ts < minTimestampMs || ts > maxTimestampMs {
			return bad("metric %d: timestamp must be integral epoch milliseconds", i)
		}
		tags := make(map[string]string, len(m.Tags))
		for k, v := range m.Tags {
			if v == nil {
				return bad("metric %d: tag %q is not a string", i, k)
			}
			tags[k] = *v
		}
		out = append(out, Metric{Name: m.Name, Tags: tags, Fields: m.Fields, Timestamp: ts})
	}
	return out, nil
}
