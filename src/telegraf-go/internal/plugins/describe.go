/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package plugins

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Types of a setting.
const (
	String  = "string"
	Int     = "int"
	Float   = "float"
	Bool    = "bool"
	List    = "list"    // of texts, numbers or lists
	Table   = "table"   // names and values
	Tables  = "tables"  // a list of tables
	Unknown = "unknown" // the sample names it without a value
)

// Setting is one parameter of a plugin, as the sample of telegraf shows it.
type Setting struct {
	Name string `bson:"name" json:"name"`
	Type string `bson:"type" json:"type"`
	// Item is the type of the entries of a list.
	Item string `bson:"item,omitempty" json:"item,omitempty"`
	Help string `bson:"help,omitempty" json:"help,omitempty"`
	// Sample is the value in the sample, as JSON. It is the default or an example.
	Sample string `bson:"sample,omitempty" json:"sample,omitempty"`
	// Active settings are not commented out in the sample: the plugin usually
	// needs them.
	Active bool `bson:"active,omitempty" json:"active,omitempty"`
	// Secret settings take the name of an entry of the secrets file.
	Secret bool `bson:"secret,omitempty" json:"secret,omitempty"`
	// Settings are those of a table.
	Settings []Setting `bson:"settings,omitempty" json:"settings,omitempty"`
}

// Description is what a plugin takes.
type Description struct {
	Kind   string `bson:"kind" json:"kind"`
	Plugin string `bson:"plugin" json:"plugin"`
	// Summary is the first line of the documentation.
	Summary string `bson:"summary" json:"summary"`
	// Service tells of an input that waits for data instead of asking for it
	// at each interval, or that may do so.
	Service  bool      `bson:"service" json:"service"`
	Settings []Setting `bson:"settings" json:"settings"`
}

// ParseList reads the output of "telegraf plugins inputs" (or outputs) and
// gives the names that may be used and how many were left out.
func ParseList(kind, out string) (names []string, refused int) {
	for line := range strings.Lines(out) {
		name, ok := strings.CutPrefix(strings.TrimSpace(line), kind+".")
		name, _, _ = strings.Cut(name, " ")
		if !ok || !pluginName.MatchString(name) {
			continue
		}
		if CheckPlugin(kind, name) != nil {
			refused++
			continue
		}
		names = append(names, name)
	}
	return names, refused
}

const (
	maxHelp   = 4000
	maxSample = 2000
)

var (
	header  = regexp.MustCompile(`^(\[{1,2})\s*([A-Za-z0-9_.\-" ]+?)\s*\]{1,2}\s*(?:#.*)?$`)
	keyLine = regexp.MustCompile(`^("[^"]+"|[A-Za-z][A-Za-z0-9_\-]*)\s*=\s*(.*)$`)
)

// line is a line of the sample without its comment marks.
type line struct {
	text   string
	column int // of the first character
	// commented is a setting that is commented out; help is documentation.
	commented, help bool
}

// split takes the comment marks off; a table that is commented out can have
// comments and settings with marks of their own.
func split(s string) line {
	var l line
	rest := s
	for {
		t := strings.TrimLeft(rest, " \t")
		l.column += len(rest) - len(t)
		rest = t
		if strings.HasPrefix(t, "##") {
			l.help = true
			rest = strings.TrimPrefix(strings.TrimLeft(t, "#"), " ")
			break
		}
		if !strings.HasPrefix(t, "#") {
			break
		}
		l.commented = true
		l.column++
		rest = t[1:]
	}
	l.text = strings.TrimRight(rest, " \t\r")
	return l
}

// open is a table being read.
type open struct {
	path      string
	column    int
	commented bool
	settings  *[]Setting
}

// Parse reads the sample configuration of one plugin, the output of "telegraf
// config --section-filter inputs --input-filter <plugin>". The sample is
// documentation, so what cannot be read is left out: a setting that is missing
// here can still be used by its name.
func Parse(kind, plugin, sample string) (Description, error) {
	d := Description{Kind: kind, Plugin: plugin, Settings: []Setting{},
		Service: kind == Inputs && strings.Contains(sample, "SERVICE INPUT PLUGINS")}
	root := kind + "." + plugin
	lines := strings.Split(sample, "\n")
	start := -1
	for i, s := range lines {
		if strings.TrimSpace(s) == "[["+root+"]]" {
			start = i
			break
		}
		if l := split(s); l.commented && strings.HasPrefix(s, "# ") {
			// the comment block next to the header; the first line of it
			if i == 0 || strings.TrimSpace(lines[i-1]) == "" {
				d.Summary = l.text
			}
		}
	}
	if start < 0 {
		return d, fmt.Errorf("telegraf has no plugin %s", root)
	}

	stack := []open{{path: root, settings: &d.Settings}}
	var help []string
	blank := false // an empty line since the last setting
	used := false  // a setting has taken the help
	document := func(s string) {
		if used {
			help, used = nil, false
		}
		help = append(help, s)
	}
	for i := start + 1; i < len(lines); i++ {
		l := split(lines[i])
		if l.text == "" {
			if !l.help {
				help, blank = nil, blank || !l.commented
			}
			continue
		}
		if l.help {
			document(l.text)
			continue
		}
		if m := header.FindStringSubmatch(l.text); m != nil {
			path := strings.ReplaceAll(strings.ReplaceAll(m[2], `"`, ""), " ", "")
			if !strings.HasPrefix(path, root+".") {
				if path == root { // a second example of the whole plugin
					break
				}
				continue
			}
			for len(stack) > 1 && !strings.HasPrefix(path, stack[len(stack)-1].path+".") {
				stack = stack[:len(stack)-1]
			}
			parent := stack[len(stack)-1]
			names := strings.Split(strings.TrimPrefix(path, parent.path+"."), ".")
			for n, name := range names {
				typ := Table
				if n == len(names)-1 && m[1] == "[[" {
					typ = Tables
				}
				s := add(parent.settings, Setting{Name: name, Type: typ, Help: text(help), Active: !l.commented})
				if s == nil {
					break
				}
				parent = open{path: parent.path + "." + name, column: l.column, commented: l.commented, settings: &s.Settings}
				stack = append(stack, parent)
			}
			help, blank = nil, false
			continue
		}
		m := keyLine.FindStringSubmatch(l.text)
		if m == nil {
			if l.commented {
				document(l.text) // prose with a single mark
			}
			continue
		}
		// a table that is commented out ends where its indentation does
		for len(stack) > 1 {
			t := stack[len(stack)-1]
			if t.commented && !l.commented || l.column < t.column || t.commented && l.column == t.column && blank {
				stack = stack[:len(stack)-1]
				continue
			}
			break
		}
		blank = false
		value, end := read(lines, i, m[2], l.commented)
		i = end
		s := Setting{Name: strings.Trim(m[1], `"`), Help: text(help), Active: !l.commented}
		s.describe(value)
		add(stack[len(stack)-1].settings, s)
		used = true // by the settings that follow without a comment too
	}
	prune(&d.Settings, true)
	for name, r := range policy.Values[root] {
		for i := range d.Settings {
			if normal(d.Settings[i].Name) == normal(name) && r.Default != "" {
				d.Settings[i].Sample = strconv.Quote(r.Default)
			}
		}
	}
	return d, nil
}

func text(help []string) string {
	s := strings.TrimSpace(strings.Join(help, "\n"))
	return strings.ToValidUTF8(s[:min(len(s), maxHelp)], "")
}

// add puts a setting in a list and gives it. One that is there already, as
// another example, only completes it. It is nil for a setting that is not a
// table and is used as one.
func add(list *[]Setting, s Setting) *Setting {
	for i := range *list {
		old := &(*list)[i]
		if normal(old.Name) != normal(s.Name) {
			continue
		}
		table := func(t string) bool { return t == Table || t == Tables }
		switch {
		case table(s.Type) && !table(old.Type) && old.Sample != "" && old.Sample != "[]" && old.Sample != "{}":
			return nil
		case table(s.Type) && !table(old.Type):
			old.Type, old.Item, old.Sample = s.Type, "", ""
		case old.Type == Unknown && s.Type != Unknown, s.Active && !old.Active && !table(old.Type):
			help := old.Help
			nested := old.Settings
			*old = s
			if old.Help == "" {
				old.Help = help
			}
			if old.Settings == nil {
				old.Settings = nested
			}
		}
		for _, x := range s.Settings {
			add(&old.Settings, x)
		}
		old.Active = old.Active || s.Active
		return old
	}
	*list = append(*list, s)
	return &(*list)[len(*list)-1]
}

// read gives the value that starts on a line, which may go on in the next
// ones, and its last line. It is nil when it cannot be read.
func read(lines []string, i int, first string, commented bool) (any, int) {
	const most = 60
	value := first
	for end := i; end < len(lines) && end < i+most; end++ {
		if end > i {
			l := split(lines[end])
			if commented && !l.commented && !l.help {
				break
			}
			switch {
			case !commented:
				value += "\n" + lines[end]
			case l.help:
				value += "\n#" + l.text
			default:
				value += "\n" + l.text
			}
		}
		var doc map[string]any
		if _, err := toml.Decode("v = "+value+"\n", &doc); err == nil {
			return doc["v"], end
		}
		if !strings.ContainsAny(first, "[{") && !strings.Contains(first, `"""`) && !strings.Contains(first, "'''") {
			break
		}
	}
	return nil, i
}

// describe sets the type and the sample of a value.
func (s *Setting) describe(v any) {
	s.Type = typeOf(v)
	switch x := v.(type) {
	case nil:
		return
	case map[string]any:
		s.Settings = nested(x)
	case []map[string]any:
		s.Settings = nested(x...)
	case []any:
		s.Item = String
		if len(x) > 0 {
			s.Item = typeOf(x[0])
		}
		if s.Item == Table {
			var tables []map[string]any
			for _, e := range x {
				if t, ok := e.(map[string]any); ok {
					tables = append(tables, t)
				}
			}
			s.Type, s.Item, s.Settings = Tables, "", nested(tables...)
		}
	}
	if b, err := json.Marshal(plain(v)); err == nil && len(b) <= maxSample {
		s.Sample = string(b)
	}
}

func typeOf(v any) string {
	switch v.(type) {
	case string, time.Time:
		return String
	case int64:
		return Int
	case float64:
		return Float
	case bool:
		return Bool
	case []any:
		return List
	case map[string]any:
		return Table
	case []map[string]any:
		return Tables
	}
	return Unknown
}

// plain is a value for JSON, in which a float keeps its point.
func plain(v any) any {
	switch x := v.(type) {
	case float64:
		t := strconv.FormatFloat(x, 'f', -1, 64)
		if !strings.Contains(t, ".") {
			t += ".0"
		}
		return json.RawMessage(t)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = plain(e)
		}
		return out
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			out[k] = plain(e)
		}
		return out
	}
	return v
}

// nested are the settings the tables of an example show.
func nested(tables ...map[string]any) []Setting {
	var out []Setting
	for _, t := range tables {
		for _, k := range slices.Sorted(maps.Keys(t)) {
			s := Setting{Name: k}
			s.describe(t[k])
			s.Active = true
			add(&out, s)
		}
	}
	return out
}

// prune takes out the settings a connection may not have and marks those that
// take a secret, whose samples are not shown.
func prune(list *[]Setting, top bool) {
	kept := (*list)[:0]
	for _, s := range *list {
		if usable(s.Name, top) != nil {
			continue
		}
		prune(&s.Settings, false)
		if IsSecret(s.Name) && (s.Type == String || s.Type == Unknown || s.Type == List && s.Item == String) {
			s.Secret, s.Sample = true, ""
		}
		kept = append(kept, s)
	}
	*list = kept
}

// Coerce gives the whole numbers of a configuration as floats where the
// plugin has a float, as telegraf refuses an integer there and JSON makes no
// difference.
func (d Description) Coerce(config map[string]any) map[string]any {
	out, _ := coerce(config, Setting{Type: Table, Settings: d.Settings}).(map[string]any)
	return out
}

func coerce(v any, s Setting) any {
	switch x := v.(type) {
	case json.Number:
		if s.Type == Float || s.Type == List && s.Item == Float {
			if !strings.ContainsAny(x.String(), ".eE") {
				return json.Number(x.String() + ".0")
			}
		}
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = coerce(e, s)
		}
		return out
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			var known Setting
			for _, c := range s.Settings {
				if normal(c.Name) == normal(k) {
					known = c
				}
			}
			out[k] = coerce(e, known)
		}
		return out
	}
	return v
}
