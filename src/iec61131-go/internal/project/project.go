/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package project is the IEC 61131-3 project model: the sources, tasks,
// input bindings, state variables and command outputs a connection runs, and
// the two places a project can live — the iec61131Projects collection (its
// "deployed" snapshot) or a directory under conf/iec61131.
package project

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

// Languages of a source. A program body is ST, FBD, LD or SFC; LIB is a
// library source (TYPE, FUNCTION, FUNCTION_BLOCK, VAR_GLOBAL) in any of the
// textual forms, composed ahead of every program.
const (
	LangST  = "ST"
	LangFBD = "FBD"
	LangLD  = "LD"
	LangSFC = "SFC"
	LangLIB = "LIB"
)

// Input fields a binding may read from realtimeData.
const (
	FieldValue       = "value"
	FieldValueString = "valueString"
	FieldValueJSON   = "valueJson"
	FieldInvalid     = "invalid"
	FieldTransient   = "transient"
	FieldAlarmed     = "alarmed"
)

// Command output modes.
const (
	ModeRisingEdge = "rising-edge"
	ModeChange     = "change"
)

// Limits.
const (
	MaxSourceBytes  = 4 << 20 // a whole project
	MaxInputs       = 20000
	MaxTasks        = 16
	MinScanMs       = 10.0
	MaxScanMs       = 3600000.0
	DefaultScanMs   = 100.0
	MaxSourceCount  = 500
	MaxVariableName = 128
)

// Source is one source file of a project.
type Source struct {
	Name     string `json:"name" bson:"name"`
	Language string `json:"language,omitempty" bson:"language"`
	Text     string `json:"text,omitempty" bson:"text"`
}

// Task is the main task or an additional one: which program it runs and how often.
type Task struct {
	Name     string  `json:"name,omitempty" bson:"name,omitempty"`
	Program  string  `json:"program" bson:"program"`
	ScanMs   float64 `json:"scanMs,omitempty" bson:"scanMs,omitempty"`
	Priority int     `json:"priority,omitempty" bson:"priority,omitempty"`
}

// Input binds a program variable to a realtimeData tag, read every scan.
type Input struct {
	Variable        string `json:"variable" bson:"variable"`
	Tag             string `json:"tag" bson:"tag"`
	Field           string `json:"field,omitempty" bson:"field,omitempty"`
	QualityVariable string `json:"qualityVariable,omitempty" bson:"qualityVariable,omitempty"`
}

// StateVar declares a variable the logic owns (not bound to a tag), with its
// initial value and whether it survives restarts and failovers.
type StateVar struct {
	Variable         string `json:"variable" bson:"variable"`
	Init             any    `json:"init,omitempty" bson:"init,omitempty"`
	Retain           bool   `json:"retain,omitempty" bson:"retain,omitempty"`
	OperatorWritable bool   `json:"operatorWritable,omitempty" bson:"operatorWritable,omitempty"`
}

// CommandOutput binds a program variable to the command tag of another
// driver: the PLC queues a command when the variable rises (or changes).
type CommandOutput struct {
	Variable      string   `json:"variable" bson:"variable"`
	CommandTag    string   `json:"commandTag" bson:"commandTag"`
	Mode          string   `json:"mode,omitempty" bson:"mode,omitempty"`
	Value         *float64 `json:"value,omitempty" bson:"value,omitempty"`
	MinIntervalMs float64  `json:"minIntervalMs,omitempty" bson:"minIntervalMs,omitempty"`
}

// Project is what a connection runs.
type Project struct {
	Name           string          `json:"name" bson:"name"`
	Description    string          `json:"description,omitempty" bson:"description,omitempty"`
	Version        int             `json:"version,omitempty" bson:"version,omitempty"`
	MainTask       Task            `json:"mainTask" bson:"mainTask"`
	Tasks          []Task          `json:"tasks,omitempty" bson:"tasks,omitempty"`
	Sources        []Source        `json:"sources" bson:"sources"`
	Inputs         []Input         `json:"inputs,omitempty" bson:"inputs,omitempty"`
	State          []StateVar      `json:"state,omitempty" bson:"state,omitempty"`
	CommandOutputs []CommandOutput `json:"commandOutputs,omitempty" bson:"commandOutputs,omitempty"`
}

// executable is the part of a project that decides what runs; Hash covers
// exactly this, so a description edit is not a new build.
type executable struct {
	MainTask       Task            `json:"mainTask"`
	Tasks          []Task          `json:"tasks"`
	Sources        []Source        `json:"sources"`
	Inputs         []Input         `json:"inputs"`
	State          []StateVar      `json:"state"`
	CommandOutputs []CommandOutput `json:"commandOutputs"`
}

// Hash identifies the executable content of a project: "sha256:<hex>".
func (p *Project) Hash() string {
	b, _ := json.Marshal(executable{p.MainTask, p.Tasks, p.Sources, p.Inputs, p.State, p.CommandOutputs})
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Source returns the named source.
func (p *Project) Source(name string) (Source, bool) {
	for _, s := range p.Sources {
		if s.Name == name {
			return s, true
		}
	}
	return Source{}, false
}

// AllTasks is the main task followed by the additional ones.
func (p *Project) AllTasks() []Task {
	out := make([]Task, 0, 1+len(p.Tasks))
	out = append(out, p.MainTask)
	return append(out, p.Tasks...)
}

// Libraries are the LIB sources, in project order.
func (p *Project) Libraries() []Source {
	var out []Source
	for _, s := range p.Sources {
		if s.Language == LangLIB {
			out = append(out, s)
		}
	}
	return out
}

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*|\[[0-9]+\])*$`)

// ValidVariablePath reports whether s is a variable path the runtime can
// address: an identifier with optional .member and [index] parts.
func ValidVariablePath(s string) bool {
	return len(s) <= MaxVariableName && identRe.MatchString(s)
}

// RootName is the tag-store name of a variable path ("P101.Speed" → "P101").
func RootName(path string) string {
	if i := strings.IndexAny(path, ".["); i >= 0 {
		return path[:i]
	}
	return path
}

// LanguageFromName infers a language from a file extension; "" when unknown.
func LanguageFromName(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".st", ".iec":
		return LangST
	case ".fbd":
		return LangFBD
	case ".ld":
		return LangLD
	case ".sfc":
		return LangSFC
	}
	return ""
}

// Normalize fills defaults: languages from names, the LIB role of sources no
// task runs, field and mode defaults, and the main task scan. It does not
// validate; call Validate after it.
func (p *Project) Normalize() {
	programs := map[string]bool{}
	for _, t := range p.AllTasks() {
		programs[t.Program] = true
	}
	for i := range p.Sources {
		s := &p.Sources[i]
		s.Language = strings.ToUpper(strings.TrimSpace(s.Language))
		if s.Language == "" {
			s.Language = LanguageFromName(s.Name)
		}
		// a source no task runs is a library, whatever its body language
		if !programs[s.Name] && s.Language != "" {
			s.Language = LangLIB
		}
	}
	if p.MainTask.ScanMs <= 0 {
		p.MainTask.ScanMs = DefaultScanMs
	}
	if p.MainTask.Name == "" {
		p.MainTask.Name = "main"
	}
	for i := range p.Tasks {
		if p.Tasks[i].ScanMs <= 0 {
			p.Tasks[i].ScanMs = DefaultScanMs
		}
		if p.Tasks[i].Name == "" {
			p.Tasks[i].Name = strings.TrimSuffix(p.Tasks[i].Program, path.Ext(p.Tasks[i].Program))
		}
	}
	for i := range p.Inputs {
		if p.Inputs[i].Field == "" {
			p.Inputs[i].Field = FieldValue
		}
	}
	for i := range p.CommandOutputs {
		if p.CommandOutputs[i].Mode == "" {
			p.CommandOutputs[i].Mode = ModeRisingEdge
		}
	}
}

// Validate checks the structure of a normalized project (not the program
// semantics, which the compiler checks). It returns every problem found.
func (p *Project) Validate() []error {
	var errs []error
	add := func(f string, a ...any) { errs = append(errs, fmt.Errorf(f, a...)) }

	if strings.TrimSpace(p.Name) == "" {
		add("project has no name")
	}
	if len(p.Sources) == 0 {
		add("project has no sources")
	}
	if len(p.Sources) > MaxSourceCount {
		add("project has %d sources, more than %d", len(p.Sources), MaxSourceCount)
	}
	total := 0
	names := map[string]bool{}
	for _, s := range p.Sources {
		total += len(s.Text)
		if s.Name == "" || strings.ContainsAny(s.Name, `/\`) || s.Name == "." || s.Name == ".." {
			add("invalid source name %q", s.Name)
		}
		if names[s.Name] {
			add("duplicate source name %q", s.Name)
		}
		names[s.Name] = true
		switch s.Language {
		case LangST, LangFBD, LangLD, LangSFC, LangLIB:
		case "IL":
			add("source %q: Instruction List (IL) is not supported", s.Name)
		default:
			add("source %q: unknown language %q", s.Name, s.Language)
		}
	}
	if total > MaxSourceBytes {
		add("project sources total %d bytes, more than %d", total, MaxSourceBytes)
	}

	if len(p.Tasks)+1 > MaxTasks {
		add("project has %d tasks, more than %d", len(p.Tasks)+1, MaxTasks)
	}
	taskNames := map[string]bool{}
	for _, t := range p.AllTasks() {
		s, ok := p.Source(t.Program)
		switch {
		case t.Program == "":
			add("task %q has no program", t.Name)
		case !ok:
			add("task %q: program source %q not found", t.Name, t.Program)
		case s.Language == LangLIB:
			add("task %q: source %q is a library", t.Name, t.Program)
		}
		if t.ScanMs < MinScanMs || t.ScanMs > MaxScanMs {
			add("task %q: scanMs %v out of range [%v, %v]", t.Name, t.ScanMs, MinScanMs, MaxScanMs)
		}
		if taskNames[strings.ToLower(t.Name)] {
			add("duplicate task name %q", t.Name)
		}
		taskNames[strings.ToLower(t.Name)] = true
	}

	if len(p.Inputs) > MaxInputs {
		add("project has %d inputs, more than %d", len(p.Inputs), MaxInputs)
	}
	vars := map[string]string{}
	claim := func(v, what string) {
		k := strings.ToLower(v)
		if prev, ok := vars[k]; ok {
			add("variable %q is used as %s and as %s", v, prev, what)
			return
		}
		vars[k] = what
	}
	for _, in := range p.Inputs {
		if !identRe.MatchString(in.Variable) || strings.ContainsAny(in.Variable, ".[") {
			add("input %q: variable must be a plain identifier", in.Variable)
		}
		if strings.TrimSpace(in.Tag) == "" {
			add("input %q: no tag", in.Variable)
		}
		switch in.Field {
		case FieldValue, FieldValueString, FieldValueJSON, FieldInvalid, FieldTransient, FieldAlarmed:
		default:
			add("input %q: unknown field %q", in.Variable, in.Field)
		}
		claim(in.Variable, "an input")
		if in.QualityVariable != "" {
			if !identRe.MatchString(in.QualityVariable) || strings.ContainsAny(in.QualityVariable, ".[") {
				add("input %q: qualityVariable %q must be a plain identifier", in.Variable, in.QualityVariable)
			}
			claim(in.QualityVariable, "a quality variable")
		}
	}
	for _, s := range p.State {
		if !identRe.MatchString(s.Variable) || strings.ContainsAny(s.Variable, ".[") {
			add("state %q: variable must be a plain identifier", s.Variable)
		}
		claim(s.Variable, "a state variable")
	}
	cmdTags := map[string]bool{}
	for _, c := range p.CommandOutputs {
		if !ValidVariablePath(c.Variable) {
			add("command output %q: invalid variable path", c.Variable)
		}
		if strings.TrimSpace(c.CommandTag) == "" {
			add("command output %q: no commandTag", c.Variable)
		}
		if cmdTags[c.CommandTag] {
			add("command output %q: command tag %q is driven by more than one variable", c.Variable, c.CommandTag)
		}
		cmdTags[c.CommandTag] = true
		switch c.Mode {
		case ModeRisingEdge, ModeChange:
		default:
			add("command output %q: unknown mode %q", c.Variable, c.Mode)
		}
		if c.MinIntervalMs < 0 {
			add("command output %q: negative minIntervalMs", c.Variable)
		}
	}
	return errs
}

// SortedSourceNames lists the source names in order, for stable output.
func (p *Project) SortedSourceNames() []string {
	out := make([]string, 0, len(p.Sources))
	for _, s := range p.Sources {
		out = append(out, s.Name)
	}
	sort.Strings(out)
	return out
}
