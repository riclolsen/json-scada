/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package engine is the only package that imports the nautilus runtime and
// compilers. It turns a project into a runnable resource (Analyze, Build)
// and exposes what the rest of the driver needs from a running one. Keeping
// nautilus behind this package confines a nautilus upgrade to it and its
// contract tests.
package engine

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"iec61131-go/internal/project"

	"github.com/joyautomation/nautilus/lang/fbd"
	"github.com/joyautomation/nautilus/lang/ir"
	"github.com/joyautomation/nautilus/lang/ld"
	"github.com/joyautomation/nautilus/lang/sfc"
	"github.com/joyautomation/nautilus/runtime"
)

// Severities of a diagnostic.
const (
	SevError   = "error"
	SevWarning = "warning"
)

// Diagnostic is one finding of Analyze or Build, located in a source when
// it can be.
type Diagnostic struct {
	Source   string `json:"source,omitempty"`
	Line     int    `json:"line,omitempty"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

func (d Diagnostic) String() string {
	loc := d.Source
	if d.Line > 0 {
		loc += ":" + strconv.Itoa(d.Line)
	}
	if loc != "" {
		loc += ": "
	}
	return loc + d.Severity + ": " + d.Message
}

// Kind is the representation class of a variable.
type Kind int

// Kinds.
const (
	KindOther Kind = iota
	KindBool
	KindInt
	KindReal
	KindTime
	KindString
	KindStruct
	KindArray
	KindFB
)

// Scalar reports whether values of the kind are single numbers, booleans or strings.
func (k Kind) Scalar() bool {
	switch k {
	case KindBool, KindInt, KindReal, KindTime, KindString:
		return true
	}
	return false
}

// Var is a global (VAR_EXTERNAL) variable of the project: one tag of the
// runtime's tag store.
type Var struct {
	Name     string // spelling of its first declaration
	TypeName string // IEC type as the runtime accepts it in runtime.Typed
	Kind     Kind
	Bits     int      // integer width, 0 when not an integer
	Tasks    []string // tasks whose program binds it
	typ      *ir.Type
}

// Analysis is a compiled project: translated libraries, the program of each
// task, and the union of their global variables.
type Analysis struct {
	Project     *project.Project
	Libraries   []string          // ST, in project order
	Programs    map[string]string // task name → program source
	Vars        map[string]*Var   // lower-case name → variable
	Diagnostics []Diagnostic
}

// OK reports whether the analysis found no errors.
func (a *Analysis) OK() bool { return !HasErrors(a.Diagnostics) }

// Var looks a variable up, case-insensitively as IEC 61131-3 names are.
func (a *Analysis) Var(name string) (*Var, bool) {
	v, ok := a.Vars[strings.ToLower(name)]
	return v, ok
}

// VarNames lists the variables, sorted.
func (a *Analysis) VarNames() []string {
	out := make([]string, 0, len(a.Vars))
	for _, v := range a.Vars {
		out = append(out, v.Name)
	}
	sort.Strings(out)
	return out
}

// HasErrors reports whether ds holds an error.
func HasErrors(ds []Diagnostic) bool {
	for _, d := range ds {
		if d.Severity == SevError {
			return true
		}
	}
	return false
}

var lineRe = regexp.MustCompile(`^(.*?)\bline (\d+)(?:(?: col |:)\d+)?:\s*(.*)$`)

// segment is one source inside a composed compile unit.
type segment struct {
	source     string
	start, end int // 1-based line range in the composed text, inclusive
	translated bool
}

// locate maps a compiler error on the composed text back to its source.
func locate(err error, segs []segment, fallback string) Diagnostic {
	msg := err.Error()
	m := lineRe.FindStringSubmatch(msg)
	if m == nil {
		return Diagnostic{Source: fallback, Severity: SevError, Message: msg}
	}
	n, _ := strconv.Atoi(m[2])
	text := m[1] + m[3]
	for _, s := range segs {
		if n >= s.start && n <= s.end {
			if s.translated {
				return Diagnostic{Source: s.source, Severity: SevError, Message: fmt.Sprintf("%s (line %d of the translated ST)", text, n-s.start+1)}
			}
			return Diagnostic{Source: s.source, Line: n - s.start + 1, Severity: SevError, Message: text}
		}
	}
	return Diagnostic{Source: fallback, Severity: SevError, Message: msg}
}

func lineCount(s string) int { return strings.Count(s, "\n") + 1 }

// Analyze translates the libraries, compiles every task program against
// them and collects the global variables. It never panics on bad input; the
// problems are in Diagnostics.
func Analyze(p *project.Project) (a *Analysis) {
	a = &Analysis{Project: p, Programs: map[string]string{}, Vars: map[string]*Var{}}
	defer func() {
		if r := recover(); r != nil {
			a.Diagnostics = append(a.Diagnostics, Diagnostic{Severity: SevError, Message: fmt.Sprintf("compiler failure: %v", r)})
		}
	}()
	for _, err := range p.Validate() {
		a.Diagnostics = append(a.Diagnostics, Diagnostic{Severity: SevError, Message: err.Error()})
	}
	if HasErrors(a.Diagnostics) {
		return a
	}

	// libraries: every textual form becomes ST
	var segs []segment
	line := 1
	var libText []string
	for _, s := range p.Libraries() {
		text, translated, err := toST(s.Text)
		if err != nil {
			d := locate(err, []segment{{source: s.Name, start: 1, end: lineCount(s.Text)}}, s.Name)
			a.Diagnostics = append(a.Diagnostics, d)
			continue
		}
		a.Libraries = append(a.Libraries, text)
		libText = append(libText, text)
		n := lineCount(text)
		segs = append(segs, segment{source: s.Name, start: line, end: line + n - 1, translated: translated})
		line += n
	}
	if HasErrors(a.Diagnostics) {
		return a
	}
	prefix := strings.Join(libText, "\n")

	for _, t := range p.AllTasks() {
		src, _ := p.Source(t.Program)
		a.Programs[t.Name] = src.Text
		composed := src.Text
		psegs := append([]segment(nil), segs...)
		if prefix != "" {
			composed = prefix + "\n" + src.Text
			psegs = append(psegs, segment{source: src.Name, start: line, end: line + lineCount(src.Text) - 1})
		} else {
			psegs = append(psegs, segment{source: src.Name, start: 1, end: lineCount(src.Text)})
		}
		prog, err := runtime.Compile(composed)
		if err != nil {
			a.Diagnostics = append(a.Diagnostics, locate(err, psegs, src.Name))
			continue
		}
		for name, typ := range prog.Globals() {
			a.addVar(name, typ, t.Name, src.Name)
		}
	}
	if !HasErrors(a.Diagnostics) {
		a.checkTagsAndMethods()
	}
	return a
}

// checkTagsAndMethods checks the variables the tags and methods sections
// name against the compiled globals: they must exist and have usable types.
func (a *Analysis) checkTagsAndMethods() {
	p := a.Project
	fail := func(f string, args ...any) {
		a.Diagnostics = append(a.Diagnostics, Diagnostic{Severity: SevError, Message: fmt.Sprintf(f, args...)})
	}
	for _, t := range p.Tags {
		v, ok := a.Var(project.RootName(t.Variable))
		if !ok {
			fail("tag of %q: not a global variable (VAR_EXTERNAL) of any program", t.Variable)
			continue
		}
		kind, typeName, ok := a.PathType(t.Variable)
		if !ok {
			fail("tag of %q: %s has no member or element %q", t.Variable, v.TypeName, t.Variable)
			continue
		}
		if kind == KindFB || kind == KindOther {
			fail("tag of %q: a %s has no tag value", t.Variable, typeName)
			continue
		}
		if t.Alarm == nil {
			continue
		}
		switch {
		case t.Alarm.Analog() && kind != KindInt && kind != KindReal && kind != KindTime:
			fail("tag of %q: alarm limits need a numeric variable, not %s", t.Variable, typeName)
		case !t.Alarm.Analog() && t.Alarm.State != project.AlarmNone && kind != KindBool:
			fail("tag of %q: a digital alarm state needs a BOOL variable, not %s (use limits for numbers)", t.Variable, typeName)
		}
	}
	for _, s := range p.State {
		v, ok := a.Var(s.Variable)
		if !ok || s.Init == nil || !v.Kind.Scalar() {
			continue
		}
		if _, err := Coerce(v, s.Init); err != nil && !errors.Is(err, ErrClamped) {
			fail("state variable %q init: %v", s.Variable, err)
		}
	}
	for _, co := range p.CommandOutputs {
		if _, ok := a.Var(project.RootName(co.Variable)); !ok {
			fail("command output %q: not a global variable (VAR_EXTERNAL) of any program", co.Variable)
			continue
		}
		if _, _, ok := a.PathType(co.Variable); !ok {
			fail("command output %q: no such member or element", co.Variable)
		}
	}
	for _, m := range p.Methods {
		if _, clash := a.Var(m.Name); clash {
			fail("method %q: a global variable has the same name (their tags would clash)", m.Name)
		}
		for _, part := range m.Variables() {
			v, ok := a.Var(part[1])
			if !ok {
				fail("method %q: %s %q is not a global variable (VAR_EXTERNAL) of any program", m.Name, part[0], part[1])
				continue
			}
			switch part[0] {
			case "execute", "done", "busy", "error":
				if v.Kind != KindBool {
					fail("method %q: %s %q must be BOOL, not %s", m.Name, part[0], part[1], v.TypeName)
				}
			default:
				if !v.Kind.Scalar() {
					fail("method %q: %s %q must be BOOL, a number, TIME or STRING, not %s", m.Name, part[0], part[1], v.TypeName)
				}
			}
		}
	}
}

// toST translates an LD, FBD or SFC library to ST; ST passes through.
func toST(text string) (string, bool, error) {
	switch runtime.Language(text) {
	case "ld":
		s, err := ld.Transpile(text)
		return s, true, err
	case "fbd":
		s, err := fbd.Transpile(text)
		return s, true, err
	case "sfc":
		s, err := sfc.Transpile(text)
		return s, true, err
	}
	return text, false, nil
}

func (a *Analysis) addVar(name string, typ *ir.Type, task, source string) {
	key := strings.ToLower(name)
	if v, ok := a.Vars[key]; ok {
		if !v.typ.Equal(typ) {
			a.Diagnostics = append(a.Diagnostics, Diagnostic{Source: source, Severity: SevError,
				Message: fmt.Sprintf("variable %q is declared as %s here and as %s in task %q", name, typeName(typ), v.TypeName, v.Tasks[0])})
			return
		}
		v.Tasks = append(v.Tasks, task)
		return
	}
	v := &Var{Name: name, typ: typ, TypeName: typeName(typ), Kind: kindOf(typ), Tasks: []string{task}}
	if typ.IsInteger() {
		v.Bits = typ.BitWidth()
	}
	a.Vars[key] = v
}

var pathPartRe = regexp.MustCompile(`\.([A-Za-z_][A-Za-z0-9_]*)|\[([0-9]+)\]`)

// PathType resolves a variable path (Var, Var.Member, Var[3]) to the kind
// and type name of what it addresses.
func (a *Analysis) PathType(path string) (Kind, string, bool) {
	root := project.RootName(path)
	v, ok := a.Var(root)
	if !ok {
		return KindOther, "", false
	}
	t := v.typ
	rest := path[len(root):]
	for _, m := range pathPartRe.FindAllStringSubmatchIndex(rest, -1) {
		if m[2] >= 0 { // .member
			name := rest[m[2]:m[3]]
			t = memberType(t, name)
		} else { // [index]
			if t == nil || t.Kind != ir.TypeArray {
				return KindOther, "", false
			}
			i, _ := strconv.Atoi(rest[m[4]:m[5]])
			if i < t.ArrLoBound || i >= t.ArrLoBound+t.ArrLen {
				return KindOther, "", false
			}
			t = t.Elem
		}
		if t == nil {
			return KindOther, "", false
		}
	}
	return kindOf(t), typeName(t), true
}

func memberType(t *ir.Type, name string) *ir.Type {
	switch {
	case t == nil:
	case t.Kind == ir.TypeStruct && t.Struct != nil:
		for _, f := range t.Struct.Fields {
			if strings.EqualFold(f.Name, name) {
				return f.Type
			}
		}
	case t.Kind == ir.TypeFB && t.FB != nil:
		for _, list := range [][]ir.FBSlot{t.FB.Inputs, t.FB.Outputs, t.FB.InOuts, t.FB.Internals} {
			for _, f := range list {
				if strings.EqualFold(f.Name, name) {
					return f.Type
				}
			}
		}
	}
	return nil
}

func kindOf(t *ir.Type) Kind {
	switch t.Kind {
	case ir.TypeBool:
		return KindBool
	case ir.TypeInt:
		return KindInt
	case ir.TypeReal:
		return KindReal
	case ir.TypeTime:
		return KindTime
	case ir.TypeString:
		return KindString
	case ir.TypeStruct:
		return KindStruct
	case ir.TypeArray:
		return KindArray
	case ir.TypeFB:
		return KindFB
	}
	return KindOther
}

// typeName renders a type the way runtime.Typed resolves it. Arrays need
// their bounds, which ir.Type.String leaves out.
func typeName(t *ir.Type) string {
	if t.Kind == ir.TypeArray && t.Elem != nil {
		return fmt.Sprintf("ARRAY[%d..%d] OF %s", t.ArrLoBound, t.ArrLoBound+t.ArrLen-1, typeName(t.Elem))
	}
	if t.Kind == ir.TypeStruct && t.Struct != nil {
		return t.Struct.Name
	}
	return t.String()
}
