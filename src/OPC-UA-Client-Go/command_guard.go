/*
 * OPC-UA Client Protocol driver for {json:scada}, in Go.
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

// What a queued command must satisfy before it may operate anything: a
// usable value, and a node that has been active since it took the command.

package main

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// owner tracks the current term as the active node. A command takes the term
// when it is received, and is dispatched only while that term lasts: being
// active again later does not revive it (deviation D43).
type owner struct {
	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
}

var commandOwner owner

// Term is the current term; it is done once revoked.
func (o *owner) Term() context.Context {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.ctx == nil {
		o.ctx, o.cancel = context.WithCancel(context.Background())
	}
	return o.ctx
}

// Revoke ends the current term.
func (o *owner) Revoke() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.cancel != nil {
		o.cancel()
		o.ctx, o.cancel = nil, nil
	}
}

// stillOwned reports whether a command taken in term may still be sent.
func stillOwned(term context.Context) bool {
	return term.Err() == nil && redundancy.Active()
}

// commandValue reads the value of a queued command and checks that it says
// unambiguously what to do. A non-empty reason refuses the command.
//
// deviation D44: a missing or non-numeric value used to be read as 0 (OFF),
// and NaN or 2 as ON.
func commandValue(asdu string, doc bson.M) (value float64, valueString, reason string) {
	valueString, hasString := doc["valueString"].(string)

	numeric := false
	switch v := doc["value"].(type) {
	case float64:
		value, numeric = v, true
	case int32:
		value, numeric = float64(v), true
	case int64:
		value, numeric = float64(v), true
	case int:
		value, numeric = float64(v), true
	case bool:
		numeric = true
		if v {
			value = 1
		}
	}

	kind := strings.ToLower(strings.TrimSpace(asdu))
	switch kind {
	case "boolean", "sbyte", "byte", "int16", "uint16", "integer", "int32",
		"uint32", "int64", "uint64", "float", "double", "datetime":
		switch {
		case !numeric:
			reason = "the command has no numeric value"
		case math.IsNaN(value) || math.IsInf(value, 0):
			reason = "the command value is not a finite number"
		case kind == "boolean" && value != 0 && value != 1:
			reason = fmt.Sprintf("a boolean command takes 0 or 1, not %v", value)
		case kind == "float" && math.Abs(value) > math.MaxFloat32:
			reason = fmt.Sprintf("%v does not fit a Float", value)
		}
	case "string", "xmlelement", "bytestring", "localizedtext", "qualifiedname",
		"nodeid", "guid", "expandednodeid":
		if !hasString {
			reason = "the command has no string value"
		}
	}
	return value, valueString, reason
}
