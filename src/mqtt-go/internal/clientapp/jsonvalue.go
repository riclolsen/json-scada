/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Payloads: JSON, relaxed JSON (unquoted or single-quoted strings, comments,
// trailing commas), JSON compressed with gzip, or text. Objects keep the order
// of their keys, so that the same payload always gives the same text.

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"mqtt-go/internal/drv"
)

// Object is a JSON object. A value is nil, bool, float64, string, []any or
// *Object. It implements jp.Keyed.
type Object struct {
	keys []string
	vals map[string]any
}

func newObject() *Object { return &Object{vals: map[string]any{}} }

// ValueForKey implements jp.Keyed.
func (o *Object) ValueForKey(key string) (any, bool) {
	v, ok := o.vals[key]
	return v, ok
}

// SetValueForKey implements jp.Keyed.
func (o *Object) SetValueForKey(key string, v any) {
	if _, ok := o.vals[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.vals[key] = v
}

// RemoveValueForKey implements jp.Keyed.
func (o *Object) RemoveValueForKey(key string) {
	delete(o.vals, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i:i], o.keys[i+1:]...)
			return
		}
	}
}

// Keys implements jp.Keyed.
func (o *Object) Keys() []string { return o.keys }

// maxDepth bounds the nesting of a payload; a deeper one is taken as text.
const maxDepth = 500

// maxUnzipped bounds a decompressed payload.
const maxUnzipped = 64 << 20

// parsePayload reads the payload of a message. It never fails: what is not
// JSON of any kind is a string.
func parsePayload(b []byte) any {
	if v, err := parseJSON(b); err == nil {
		return v
	}
	text := payloadText(b)
	if t, ok := unrelax(text); ok {
		if v, err := parseJSON([]byte(t)); err == nil {
			return v
		}
	}
	if len(b) > 2 && b[0] == 0x1f && b[1] == 0x8b {
		if z, err := gzip.NewReader(bytes.NewReader(b)); err == nil {
			if u, err := io.ReadAll(io.LimitReader(z, maxUnzipped)); err == nil {
				if v, err := parseJSON(u); err == nil {
					return v
				}
			}
		}
	}
	return text
}

// payloadText is a payload as text, with U+FFFD for what is not UTF-8.
func payloadText(b []byte) string { return strings.ToValidUTF8(string(b), "\uFFFD") }

// parseJSON reads one strict JSON text.
func parseJSON(b []byte) (any, error) {
	if !utf8.Valid(b) {
		b = bytes.ToValidUTF8(b, []byte("\uFFFD"))
	}
	if !json.Valid(b) {
		return nil, errors.New("not JSON")
	}
	return readValue(json.NewDecoder(bytes.NewReader(b)), 0)
}

func readValue(d *json.Decoder, depth int) (any, error) {
	if depth > maxDepth {
		return nil, errors.New("nested too deep")
	}
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch t {
	case json.Delim('['):
		out := []any{}
		for d.More() {
			v, err := readValue(d, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		_, err = d.Token()
		return out, err
	case json.Delim('{'):
		out := newObject()
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return nil, err
			}
			v, err := readValue(d, depth+1)
			if err != nil {
				return nil, err
			}
			out.SetValueForKey(k.(string), v)
		}
		_, err = d.Token()
		return out, err
	}
	return t, nil
}

// The tokens of relaxed JSON, as in the relaxed-json package of Node.js.
var (
	relaxedNumber = regexp.MustCompile(`^-?\d+(\.\d+)?([eE][+-]?\d+)?`)
	relaxedDouble = regexp.MustCompile(`^"([^"\\]|\\["bnrtf\\/]|\\u[0-9a-fA-F]{4})*"`)
	relaxedSingle = regexp.MustCompile(`^'(([^'\\]|\\['bnrtf\\/]|\\u[0-9a-fA-F]{4})*)'`)
	relaxedNote   = regexp.MustCompile(`^(//[^\r\n]*[\r\n]|/\*(?s:.*?)\*/)`)
	relaxedWord   = regexp.MustCompile(`^[$a-zA-Z0-9_\-+.*?!|&%^/#\\]+`)
	singleParts   = regexp.MustCompile(`\\.|"`)
)

// unrelax rewrites relaxed JSON as JSON. ok is false for a text that has no
// place in it; the result may still not be valid.
func unrelax(s string) (string, bool) {
	var out strings.Builder
	comma, afterValue := false, false // a comma held back, as it may be a trailing one
	put := func(t string, value bool) {
		if comma {
			out.WriteByte(',')
			comma = false
		}
		out.WriteString(t)
		afterValue = value
	}
	for s != "" {
		if t := strings.TrimLeft(s, " \t\r\n\v\f\u00a0\ufeff"); len(t) < len(s) {
			s = t
			// keeps apart what a space keeps apart
			if !comma {
				out.WriteByte(' ')
			}
			continue
		}
		n := 1
		switch c := s[0]; {
		case c == '{' || c == '[' || c == ':':
			put(s[:1], false)
		case c == '}' || c == ']':
			if comma && afterValue {
				comma = false
			}
			put(s[:1], true)
		case c == ',':
			if comma {
				return "", false
			}
			comma = true
		case strings.HasPrefix(s, "true"), strings.HasPrefix(s, "null"):
			n = 4
			put(s[:n], true)
		case strings.HasPrefix(s, "false"):
			n = 5
			put(s[:n], true)
		default:
			if m := relaxedNumber.FindString(s); m != "" {
				n = len(m)
				put(m, true)
			} else if m := relaxedDouble.FindString(s); m != "" {
				n = len(m)
				put(m, true)
			} else if m := relaxedSingle.FindStringSubmatch(s); m != nil {
				n = len(m[0])
				put(`"`+singleParts.ReplaceAllStringFunc(m[1], func(p string) string {
					switch p {
					case `"`:
						return `\"`
					case `\'`:
						return `'`
					}
					return p
				})+`"`, true)
			} else if m := relaxedNote.FindString(s); m != "" {
				n = len(m)
				if !comma {
					out.WriteByte(' ')
				}
			} else if m := relaxedWord.FindString(s); m != "" {
				n = len(m)
				put(`"`+strings.ReplaceAll(m, `\`, `\\`)+`"`, true)
			} else {
				return "", false
			}
		}
		s = s[n:]
	}
	return out.String(), !comma
}

// stringify is JavaScript's JSON.stringify.
func stringify(v any) string {
	var b strings.Builder
	writeJSON(&b, v)
	return b.String()
}

func writeJSON(b *strings.Builder, v any) {
	switch x := v.(type) {
	case string:
		writeString(b, x)
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			b.WriteString("null")
			return
		}
		b.WriteString(drv.JSNumberString(x))
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			writeJSON(b, e)
		}
		b.WriteByte(']')
	case *Object:
		b.WriteByte('{')
		for i, k := range x.keys {
			if i > 0 {
				b.WriteByte(',')
			}
			writeString(b, k)
			b.WriteByte(':')
			writeJSON(b, x.vals[k])
		}
		b.WriteByte('}')
	default:
		b.WriteString("null")
	}
}

func writeString(b *strings.Builder, s string) {
	const hex = "0123456789abcdef"
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r < 0x20:
			b.WriteString(`\u00`)
			b.WriteByte(hex[r>>4])
			b.WriteByte(hex[r&15])
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
}

var leadingNumber = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?`)

// parseFloat is JavaScript's parseFloat: the number a text starts with, 0
// instead of NaN and the infinities.
func parseFloat(s string) float64 {
	m := leadingNumber.FindString(strings.TrimSpace(s))
	if m == "" {
		return 0
	}
	f, err := strconv.ParseFloat(m, 64)
	if err != nil {
		return 0
	}
	return f
}

// jsonType is JavaScript's typeof.
func jsonType(v any) string {
	switch v.(type) {
	case bool:
		return "boolean"
	case float64:
		return "number"
	case string:
		return "string"
	}
	return "object"
}

// setJSON fills the value of a tag, and its type, from a JSON value.
func (v *Value) setJSON(j any) {
	v.Num, v.Str = 0, ""
	switch x := j.(type) {
	case bool:
		v.Type = "digital"
		if x {
			v.Num = 1
		}
		v.Str = strconv.FormatBool(x)
	case float64:
		v.Type, v.Num, v.Str = "analog", x+0, drv.JSNumberString(x)
	case string:
		v.Type, v.Num, v.Str = "string", parseFloat(x), x
	case nil:
		v.Type = "json"
		j = newObject()
	default:
		v.Type, v.Str = "json", stringify(j)
	}
	v.JSON = stringify(j)
}
