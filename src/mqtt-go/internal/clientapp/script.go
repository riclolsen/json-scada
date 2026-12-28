/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The scripts of topicsScripted, in JavaScript. Those of a connection share one
// context, which keeps what they leave in it. They are trusted configuration:
// the time limit protects from a mistake, not from an attack.

import (
	"errors"
	"fmt"
	"time"

	"github.com/dop251/goja"
	"github.com/dop251/goja/ast"
)

// scriptTimeout is the limit of one run of a script.
var scriptTimeout = time.Second

type scriptEngine struct{ rt *goja.Runtime }

// compileScript compiles a script. One with a let, const or class outside of
// functions runs as a block, since the context would refuse to declare them
// again in the next run. The var and functions of the others stay in the context.
func compileScript(name, src string) (*goja.Program, error) {
	tree, err := goja.Parse(name, src)
	if err != nil {
		return nil, err
	}
	for _, st := range tree.Body {
		switch st.(type) {
		case *ast.LexicalDeclaration, *ast.ClassDeclaration:
			return goja.Compile(name, "{"+src+"\n}", false)
		}
	}
	return goja.Compile(name, src, false)
}

// run runs a script with a payload and returns its shared.dataArray.
func (e *scriptEngine) run(p *goja.Program, payload []byte) (list []any, err error) {
	defer func() {
		if r := recover(); r != nil { // a defect of the interpreter must not end the driver
			e.rt = nil
			err = fmt.Errorf("script engine: %v", r)
		}
	}()
	if e.rt == nil {
		e.rt = goja.New()
		e.rt.SetMaxCallStackSize(10000)
		if _, err := e.rt.RunString("var shared = {}"); err != nil {
			return nil, err
		}
	}
	rt := e.rt
	shared, ok := rt.Get("shared").(*goja.Object)
	if !ok { // a script replaced it
		shared = rt.NewObject()
		if err := rt.Set("shared", shared); err != nil {
			return nil, err
		}
	}
	bytes, err := rt.New(rt.Get("Uint8Array"), rt.ToValue(rt.NewArrayBuffer(append([]byte{}, payload...))))
	if err != nil {
		return nil, err
	}
	err = errors.Join(shared.Set("payload", payloadText(payload)), shared.Set("payloadBytes", bytes),
		shared.Set("dataArray", rt.NewArray()))
	if err != nil {
		return nil, err
	}
	timer := time.AfterFunc(scriptTimeout, func() { rt.Interrupt(fmt.Sprintf("longer than %s", scriptTimeout)) })
	defer func() {
		timer.Stop()
		rt.ClearInterrupt()
	}()
	if _, err := rt.RunProgram(p); err != nil {
		return nil, err
	}
	// as JSON, so that nothing of the context is left in the result
	out, err := rt.RunString("JSON.stringify(Array.isArray(shared.dataArray) ? shared.dataArray : [])")
	if err != nil {
		return nil, err
	}
	v, err := parseJSON([]byte(out.String()))
	if err != nil {
		return nil, err
	}
	list, _ = v.([]any)
	return list, nil
}

// scriptValue reads an element of shared.dataArray. ok is false for one without
// id or value.
func scriptValue(e any, now time.Time) (id string, v Value, ok bool) {
	o, _ := e.(*Object)
	if o == nil {
		return "", v, false
	}
	switch x := o.vals["id"].(type) {
	case string:
		id = x
	case float64:
		if x != 0 {
			id = stringify(x)
		}
	}
	value, has := o.vals["value"]
	if id == "" || !has {
		return "", v, false
	}
	v.setJSON(value)
	v.Type, v.Asdu, v.Time = "analog", "scripted", now
	if s, _ := o.vals["type"].(string); s != "" {
		v.Type = s
	}
	if s, _ := o.vals["valueString"].(string); s != "" {
		v.Str = s
	}
	if j := o.vals["valueJson"]; j != nil && j != "" {
		if s, isStr := j.(string); isStr {
			v.JSON = s
		} else {
			v.JSON = stringify(j)
		}
	}
	v.Invalid = o.vals["qualityOk"] == false
	if t, ok := jsDate(o.vals["timestamp"]); ok {
		v.Time, v.TimeOK = t, true
	}
	switch c := o.vals["causeOfTransmissionAtSource"].(type) {
	case string:
		v.Cot = c
	case float64:
		v.Cot = stringify(c)
	}
	return id, v, true
}

var dateLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999Z0700"}
var localLayouts = []string{"2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05.999999999", "2006-01-02T15:04"}

// jsDate reads a time as new Date(v) does: milliseconds, or an ISO 8601 text.
// ok is false for anything else, and for 0.
func jsDate(v any) (time.Time, bool) {
	switch x := v.(type) {
	case float64:
		if x == 0 || x != x || x > 8.64e15 || x < -8.64e15 {
			return time.Time{}, false
		}
		return time.UnixMilli(int64(x)), true
	case string:
		for _, l := range dateLayouts {
			if t, err := time.Parse(l, x); err == nil {
				return t, true
			}
		}
		for _, l := range localLayouts {
			if t, err := time.ParseInLocation(l, x, time.Local); err == nil {
				return t, true
			}
		}
		if t, err := time.Parse(time.DateOnly, x); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
