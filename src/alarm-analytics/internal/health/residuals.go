/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package health

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
	"time"
)

// Residuals is the report of a state estimate of the CIM-EMS driver: a file
// of the kind se-residuals in cimArtifacts.
type Residuals struct {
	SnapshotTime string `json:"snapshotTime"`
	Measurements []struct {
		Tag         string   `json:"tag"`
		Element     string   `json:"element"`
		Quantity    string   `json:"quantity"`
		Measured    *float64 `json:"measured"`
		Estimated   *float64 `json:"estimated"`
		Sigma       float64  `json:"sigma"`
		Substituted bool     `json:"substituted"`
	} `json:"measurements"`
	At time.Time `json:"-"`
}

// sigmaTolerance is the part of the declared deviation of a measurement that
// its residual may move. The estimator takes a part of an error for true, so
// the residual moves less than the measurement.
const sigmaTolerance = 0.5

// Sample is a difference to a reference in an hour.
type Sample struct {
	Item, Part, Quantity string
	Value, Tolerance     float64
}

// ReadResiduals reads a report.
func ReadResiduals(r io.Reader) (*Residuals, error) {
	var x Residuals
	if err := json.NewDecoder(r).Decode(&x); err != nil {
		return nil, fmt.Errorf("residual report: %w", err)
	}
	var err error
	if x.At, err = time.Parse("2006-01-02T15:04:05Z07:00", strings.Replace(x.SnapshotTime, " ", "T", 1)); err != nil {
		return nil, fmt.Errorf("residual report: %w", err)
	}
	return &x, nil
}

// Samples returns measured less estimated of every measurement.
func (x *Residuals) Samples() []Sample {
	out := make([]Sample, 0, len(x.Measurements))
	seen := map[string]bool{}
	for _, m := range x.Measurements {
		if m.Tag == "" || seen[m.Tag] || m.Measured == nil || m.Estimated == nil || m.Substituted || !(m.Sigma > 0) {
			continue
		}
		if v := *m.Measured - *m.Estimated; !math.IsNaN(v) && !math.IsInf(v, 0) {
			seen[m.Tag] = true
			out = append(out, Sample{Item: m.Tag, Part: m.Element + "|" + m.Quantity, Quantity: m.Quantity,
				Value: v, Tolerance: sigmaTolerance * m.Sigma})
		}
	}
	return out
}
