/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package engine

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"iec61131-go/internal/project"

	nio "github.com/joyautomation/nautilus/io"
	"github.com/joyautomation/nautilus/retain"
	"github.com/joyautomation/nautilus/runtime"
)

// Role is how a variable enters and leaves the tag store.
type Role int

// Roles.
const (
	RoleState    Role = iota // owned by the logic (declared or internal)
	RoleInput                // read from realtimeData each scan
	RoleOutput               // published to realtimeData
	RoleSetpoint             // operator-writable, published as its read-back
)

func (r Role) String() string {
	switch r {
	case RoleInput:
		return "input"
	case RoleOutput:
		return "output"
	case RoleSetpoint:
		return "setpoint"
	}
	return "state"
}

// Binding says which variables the driver feeds and publishes.
type Binding struct {
	// Inputs are the root names the driver delivers (bound inputs and their
	// quality variables).
	Inputs []string
	// Outputs are the variable paths published to realtimeData.
	Outputs []string
	// Setpoints are the root names operators command, with their initial
	// value (nil for the type's zero).
	Setpoints map[string]any
}

// Options build a Resource.
type Options struct {
	Analysis *Analysis
	Binding  Binding
	Driver   nio.Driver
	Retain   retain.Store // nil: nothing survives a restart
	// Leader gates the scans; nil means always run.
	Leader func() bool
	// MainScan overrides the main task scan when > 0.
	MainScan time.Duration
	// Clock replaces the wall clock (tests).
	Clock runtime.Clock
}

// Resource is one running (or runnable) PLC resource.
type Resource struct {
	rt       *runtime.Runtime
	analysis *Analysis
	roles    map[string]Role // lower-case root name → role
}

type leaderFunc func() bool

func (f leaderFunc) IsLeader() bool { return f() }

// zeroInit is the seed of a scalar of kind k.
func zeroInit(k Kind) any {
	switch k {
	case KindBool:
		return false
	case KindInt, KindTime:
		return int64(0)
	case KindReal:
		return float64(0)
	case KindString:
		return ""
	}
	return nil
}

// stateInit is the seed of a logic-owned variable: its declared init, else
// the zero of its type (nil for composites, which seed from their type).
func stateInit(v *Var, decl map[string]project.StateVar, k string) (any, error) {
	if s, ok := decl[k]; ok && s.Init != nil && v.Kind.Scalar() {
		c, err := Coerce(v, s.Init)
		if err != nil && !errors.Is(err, ErrClamped) {
			return nil, fmt.Errorf("state variable %q init: %v", s.Variable, err)
		}
		return c, nil
	}
	return zeroInit(v.Kind), nil
}

// Build declares every global of the analysis with its role and creates the
// runtime. The returned diagnostics are warnings (or the errors that made
// the build fail).
func Build(o Options) (*Resource, []Diagnostic, error) {
	a := o.Analysis
	if a == nil || !a.OK() {
		return nil, nil, fmt.Errorf("project has errors")
	}
	p := a.Project
	var diags []Diagnostic
	warn := func(f string, args ...any) {
		diags = append(diags, Diagnostic{Severity: SevWarning, Message: fmt.Sprintf(f, args...)})
	}
	fail := func(f string, args ...any) {
		diags = append(diags, Diagnostic{Severity: SevError, Message: fmt.Sprintf(f, args...)})
	}

	roles := map[string]Role{}
	setRole := func(name string, r Role) {
		k := strings.ToLower(name)
		if prev, ok := roles[k]; ok && prev != r {
			fail("variable %q is bound as %s and as %s", name, prev, r)
			return
		}
		roles[k] = r
	}

	for _, in := range o.Binding.Inputs {
		v, ok := a.Var(in)
		if !ok {
			warn("input %q is not declared by any program (VAR_EXTERNAL); it is not read", in)
			continue
		}
		if !v.Kind.Scalar() {
			fail("input %q is %s; inputs must be BOOL, an integer, REAL, TIME or STRING", in, v.TypeName)
			continue
		}
		setRole(v.Name, RoleInput)
	}
	for name := range o.Binding.Setpoints {
		v, ok := a.Var(name)
		if !ok {
			warn("setpoint %q is not declared by any program (VAR_EXTERNAL); its commands are refused", name)
			continue
		}
		setRole(v.Name, RoleSetpoint)
	}
	outRoots := map[string]bool{}
	for _, path := range o.Binding.Outputs {
		root := project.RootName(path)
		v, ok := a.Var(root)
		if !ok {
			warn("output %q is not declared by any program (VAR_EXTERNAL); it is not published", path)
			continue
		}
		outRoots[strings.ToLower(root)] = true
		if r, ok := roles[strings.ToLower(v.Name)]; ok && r == RoleSetpoint {
			continue // the read-back of a setpoint
		}
		setRole(v.Name, RoleOutput)
	}
	stateDecl := map[string]project.StateVar{}
	for _, s := range p.State {
		v, ok := a.Var(s.Variable)
		if !ok {
			warn("state variable %q is not declared by any program (VAR_EXTERNAL)", s.Variable)
			continue
		}
		if r, ok := roles[strings.ToLower(v.Name)]; ok {
			switch {
			case r == RoleSetpoint && s.OperatorWritable:
				continue // declared writable and commanded: a setpoint
			case r == RoleInput:
				fail("state variable %q is also bound as an input", s.Variable)
				continue
			}
			// an output keeps the declared init and retention
		}
		stateDecl[strings.ToLower(v.Name)] = s
	}
	if HasErrors(diags) {
		return nil, diags, fmt.Errorf("binding errors")
	}

	var tags []runtime.TagDef
	var inputs, outputs []string
	names := make([]string, 0, len(a.Vars))
	for k := range a.Vars {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		v := a.Vars[k]
		role := roles[k]
		var opts []runtime.TagOpt
		var nrole runtime.TagRole
		switch role {
		case RoleInput:
			nrole = runtime.RoleInput
			opts = append(opts, runtime.Comms())
			if z := zeroInit(v.Kind); z != nil {
				opts = append(opts, runtime.Init(z))
			}
			inputs = append(inputs, v.Name)
		case RoleOutput:
			nrole = runtime.RoleOutput
			if s, ok := stateDecl[k]; ok && s.Retain {
				// nautilus retains only logic-owned state: a retained
				// variable stays State and is still handed to the driver
				nrole = runtime.RoleState
			}
			init, err := stateInit(v, stateDecl, k)
			if err != nil {
				return nil, append(diags, Diagnostic{Severity: SevError, Message: err.Error()}), fmt.Errorf("binding errors")
			}
			if init != nil {
				opts = append(opts, runtime.Init(init))
			}
			if nrole == runtime.RoleState {
				opts = append(opts, runtime.Retained())
			}
		case RoleSetpoint:
			nrole = runtime.RoleSetpoint
			init := o.Binding.Setpoints[v.Name]
			if init == nil {
				for n, val := range o.Binding.Setpoints {
					if strings.EqualFold(n, v.Name) {
						init = val
					}
				}
			}
			if init != nil && v.Kind.Scalar() {
				if c, err := Coerce(v, init); err == nil {
					opts = append(opts, runtime.Init(c))
				}
			} else if z := zeroInit(v.Kind); z != nil {
				opts = append(opts, runtime.Init(z))
			}
		default:
			nrole = runtime.RoleState
			s, declared := stateDecl[k]
			init, err := stateInit(v, stateDecl, k)
			if err != nil {
				return nil, append(diags, Diagnostic{Severity: SevError, Message: err.Error()}), fmt.Errorf("binding errors")
			}
			if init != nil {
				opts = append(opts, runtime.Init(init))
			}
			if declared && s.Retain {
				opts = append(opts, runtime.Retained())
			}
		}
		if outRoots[k] {
			outputs = append(outputs, v.Name)
		}
		tags = append(tags, runtime.Typed(v.Name, nrole, v.TypeName, opts...))
	}

	main := p.MainTask
	scan := time.Duration(main.ScanMs * float64(time.Millisecond))
	if o.MainScan > 0 {
		scan = o.MainScan
	}
	var tasks []runtime.Task
	for _, t := range p.Tasks {
		tasks = append(tasks, runtime.Task{
			Name:      t.Name,
			Program:   a.Programs[t.Name],
			Libraries: a.Libraries,
			Scan:      time.Duration(t.ScanMs * float64(time.Millisecond)),
		})
	}
	ro := runtime.Options{
		Program:   a.Programs[main.Name],
		Libraries: a.Libraries,
		Driver:    o.Driver,
		Scan:      scan,
		Inputs:    inputs,
		Outputs:   outputs,
		Tags:      tags,
		Tasks:     tasks,
		Retain:    o.Retain,
		Clock:     o.Clock,
	}
	if o.Leader != nil {
		ro.Coordinator = leaderFunc(o.Leader)
	}
	rt, err := newRuntime(ro)
	if err != nil {
		return nil, append(diags, Diagnostic{Severity: SevError, Message: err.Error()}), err
	}
	return &Resource{rt: rt, analysis: a, roles: roles}, diags, nil
}

// newRuntime guards runtime.New against panics on unexpected input.
func newRuntime(o runtime.Options) (rt *runtime.Runtime, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("runtime creation failed: %v", r)
		}
	}()
	return runtime.New(o)
}

// Run scans until ctx ends. It returns once every scan loop has stopped.
func (r *Resource) Run(ctx context.Context) { r.rt.Run(ctx) }

// Analysis returns what the resource was built from.
func (r *Resource) Analysis() *Analysis { return r.analysis }

// RoleOf returns the role of the root of a variable path.
func (r *Resource) RoleOf(path string) (Role, *Var, bool) {
	v, ok := r.analysis.Var(project.RootName(path))
	if !ok {
		return 0, nil, false
	}
	return r.roles[strings.ToLower(v.Name)], v, true
}

// Write sets a variable path between scans, attributed to by.
func (r *Resource) Write(path string, value any, by string) error {
	errs := r.rt.Tags().WriteAs([]runtime.WriteOp{{Path: path, Value: value}}, by)
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

// WriteAll sets several variable paths at once (one tag-store update, so a
// scan sees all of them or none), attributed to by.
func (r *Resource) WriteAll(paths []string, values []any, by string) error {
	ops := make([]runtime.WriteOp, len(paths))
	for i := range paths {
		ops[i] = runtime.WriteOp{Path: paths[i], Value: values[i]}
	}
	for i, e := range r.rt.Tags().WriteAs(ops, by) {
		if e != nil {
			return fmt.Errorf("%s: %w", paths[i], e)
		}
	}
	return nil
}

// OnScan registers fn to run after every main-task scan, with a reader of
// the committed tag store. fn runs on the scan goroutine: it must not block
// and must not write. The returned func unregisters it.
func (r *Resource) OnScan(fn func(read func(path string) (any, bool))) func() {
	return r.rt.OnScan(func(t *runtime.Tags) { fn(t.ReadPath) })
}

// HasVar reports whether a program declares the variable (case-insensitive).
func (r *Resource) HasVar(name string) bool {
	_, ok := r.analysis.Var(name)
	return ok
}

// Read returns the current value of a variable path, in plain form.
func (r *Resource) Read(path string) (any, bool) { return r.rt.Tags().ReadPath(path) }

// Scans is the number of main-task scans so far.
func (r *Resource) Scans() uint64 { return r.rt.Stats().Count }

// SaveRetained saves the retained state now (before a planned stop).
func (r *Resource) SaveRetained(ctx context.Context) error {
	if !r.rt.Leading() {
		return nil
	}
	return r.rt.SaveRetained(ctx)
}

// Leading reports whether the resource currently owns the scan loop.
func (r *Resource) Leading() bool { return r.rt.Leading() }

// Stats is the scan health the driver publishes.
type Stats struct {
	Count       uint64
	TargetMs    float64
	LastMs      float64
	AvgMs       float64
	MaxMs       float64
	ReadMs      float64
	ExecUs      float64
	WriteMs     float64
	JitterMs    float64
	LateScans   uint64
	Overruns    uint64
	IOErrors    uint64
	LogicErrors uint64
	DivZero     uint64
	Faulting    bool
	IOHealthy   bool
	LastError   string
	LastIOError string
	RetainErrs  uint64
	RetainError string
}

// Stats returns the current scan health.
func (r *Resource) Stats() Stats {
	s := r.rt.Stats()
	return Stats{
		Count: s.Count, TargetMs: s.TargetMs, LastMs: s.LastMs, AvgMs: s.AvgMs, MaxMs: s.MaxMs,
		ReadMs: s.ReadMs, ExecUs: s.ExecUs, WriteMs: s.WriteMs, JitterMs: s.JitterMs,
		LateScans: s.Lateness.Late, Overruns: s.Lateness.Overruns,
		IOErrors: s.IOErrors, LogicErrors: s.LogicErrors, DivZero: s.DivZero,
		Faulting: s.Faulting, IOHealthy: s.IOHealthy, LastError: s.LastError, LastIOError: s.LastIOError,
		RetainErrs: s.RetainErrors, RetainError: s.LastRetainError,
	}
}
