/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// OPC UA PubSub, JSON messages (OPC UA Part 14) in the entries of topics: each
// field of each data set message is a value, with the address
// topic/publisher/writer/field. See pubsub.go for topicsPubSub.

import (
	"math"
	"strings"
	"time"

	"mqtt-go/internal/drv"
)

// uaData returns a payload that is an OPC UA PubSub data message, else nil.
func uaData(payload any) *Object {
	if o, _ := payload.(*Object); o != nil && o.vals["MessageType"] == "ua-data" {
		return o
	}
	return nil
}

// uaName is an identifier of a message as a level of the address.
func uaName(v any) string {
	switch x := v.(type) {
	case string:
		if x != "" {
			return x
		}
	case float64:
		if x != 0 {
			return drv.JSNumberString(x)
		}
	}
	return "unknown"
}

// uaValues calls put with each value of a message.
func uaValues(msg *Object, topic string, now time.Time, put func(addr string, v Value)) {
	publisher := uaName(msg.vals["PublisherId"])
	list, _ := msg.vals["Messages"].([]any)
	for _, m := range list {
		set, _ := m.(*Object)
		if set == nil {
			continue
		}
		fields, _ := set.vals["Payload"].(*Object)
		if fields == nil {
			continue
		}
		at, atOK := jsDate(set.vals["Timestamp"])
		if !atOK {
			at = now
		}
		bad := uaBad(set.vals["Status"])
		base := topic + "/" + publisher + "/" + uaName(set.vals["DataSetWriterId"]) + "/"
		for _, name := range fields.keys {
			field := fields.vals[name]
			value, t, fieldBad := uaField(field)
			v := Value{Asdu: uaAsdu, Time: at, TimeOK: atOK, Invalid: bad || fieldBad || value == nil}
			if !t.IsZero() {
				v.Time, v.TimeOK = t, true
			}
			v.setJSON(value)
			v.JSON = stringify(field)
			put(base+name, v)
		}
	}
}

// uaAsdu is the asduAtSource of the values of OPC UA PubSub.
const uaAsdu = "opcua-pubsub"

// uaField takes apart a field of a JSON data set message, which is the value, a
// Variant or a DataValue. The time is zero without one.
func uaField(field any) (value any, at time.Time, bad bool) {
	o, _ := field.(*Object)
	if o == nil {
		return field, at, false
	}
	x, hasValue := o.vals["Value"]
	if !hasValue {
		if body, isVariant := o.vals["Body"]; isVariant {
			return body, at, false
		}
		if !uaNoValue(o) {
			return o, at, false
		}
	}
	value = x
	if body, _ := x.(*Object); body != nil && body.vals["Body"] != nil {
		value = body.vals["Body"]
	}
	for _, k := range []string{"SourceTimestamp", "ServerTimestamp"} {
		if t, ok := jsDate(o.vals[k]); ok {
			at = t
			break
		}
	}
	// Status since version 1.05
	return value, at, uaBad(o.vals["StatusCode"]) || uaBad(o.vals["Status"])
}

// uaNoValue tells whether an object is a DataValue or a Variant without a value,
// which the encodings leave out when it is null: it has only their members, and
// at least one that tells it apart from a structure.
func uaNoValue(o *Object) bool {
	told := len(o.keys) == 0
	for _, k := range o.keys {
		switch k {
		case "SourceTimestamp", "ServerTimestamp":
			if _, ok := jsDate(o.vals[k]); !ok {
				return false
			}
			told = true
		case "Status", "StatusCode":
			if s, _ := o.vals[k].(*Object); s != nil {
				for _, m := range s.keys {
					if m != "Code" && m != "Symbol" {
						return false
					}
				}
			} else if _, ok := o.vals[k].(float64); !ok {
				return false
			}
			told = true
		case "UaType":
			told = true
		case "SourcePicoseconds", "ServerPicoseconds", "Dimensions":
		default:
			return false
		}
	}
	return told
}

// uaBad tells whether a StatusCode, a number or {Code, Symbol}, is Uncertain or
// Bad, or is not a StatusCode. An absent one is Good.
func uaBad(status any) bool {
	if o, _ := status.(*Object); o != nil {
		code, hasCode := o.vals["Code"]
		if n, isNum := code.(float64); isNum {
			status = n
		} else if s, isStr := o.vals["Symbol"].(string); isStr {
			return !strings.HasPrefix(s, "Good")
		} else {
			_, hasSymbol := o.vals["Symbol"]
			return hasCode || hasSymbol
		}
	}
	switch x := status.(type) {
	case nil:
		return false
	case float64:
		return math.IsInf(x, 0) || uint32(int64(x)) >= 0x40000000
	}
	return true
}
