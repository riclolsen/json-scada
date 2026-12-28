/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Entries of topics: an MQTT topic filter and, after it, an optional JSONPath
// that takes a value from the payload: "plant/+/$.temp". One that ends in
// ".*~" gives a value for each property: "plant/pump1/$.*~".

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ohler55/ojg/jp"
)

// TopicFilter is one entry of topics.
type TopicFilter struct {
	Topic string // MQTT topic filter
	Path  string // JSONPath text, "" for the whole payload
	expr  jp.Expr
	// properties asks for each property of what expr matches
	properties bool
	// list tells that the path may match more than one value, so that the
	// result is always an array
	list bool
}

// ParseTopicFilter reads an entry of topics.
func ParseTopicFilter(s string) (f TopicFilter, err error) {
	f.Topic = strings.TrimSpace(s)
	if i := strings.Index(f.Topic, "/$"); i >= 0 && strings.HasPrefix(f.Topic[i+2:], ".") ||
		i >= 0 && strings.HasPrefix(f.Topic[i+2:], "[") {
		f.Topic, f.Path = f.Topic[:i], f.Topic[i+1:]
	}
	if err := checkFilter(f.Topic); err != nil {
		return f, err
	}
	if f.Path == "" {
		return f, nil
	}
	path := f.Path
	if p, ok := strings.CutSuffix(path, "*~"); ok {
		f.properties = true
		path = strings.TrimSuffix(p, ".")
	}
	f.expr, f.list, err = parsePath(path)
	return f, err
}

// checkFilter checks an MQTT topic filter.
func checkFilter(s string) error {
	if s == "" {
		return errors.New("empty topic")
	}
	levels := strings.Split(s, "/")
	for i, l := range levels {
		if l == "#" && i == len(levels)-1 || l == "+" {
			continue
		}
		if strings.ContainsAny(l, "#+") {
			return fmt.Errorf("%q: # must be the last level, and # and + must be alone in theirs", s)
		}
	}
	return nil
}

// topicMatches tests a topic against an MQTT topic filter. A wildcard does not
// match a first level that starts with $, as the brokers do.
func topicMatches(topic, filter string) bool {
	if topic == filter {
		return true
	}
	if strings.HasPrefix(topic, "$") && !strings.HasPrefix(filter, "$") {
		return false
	}
	t, f := strings.Split(topic, "/"), strings.Split(filter, "/")
	for i, l := range f {
		if l == "#" {
			return i == len(f)-1
		}
		if i >= len(t) || l != "+" && l != t[i] {
			return false
		}
	}
	return len(t) == len(f)
}

// parsePath compiles a JSONPath; list tells whether it may match more than one
// value.
func parsePath(path string) (expr jp.Expr, list bool, err error) {
	if bad := unsupported(path); bad != "" {
		return nil, false, fmt.Errorf("JSONPath %q: %s of JSONPath-Plus is not supported", path, bad)
	}
	expr, err = jp.ParseString(normalizePath(path))
	if err != nil {
		return nil, false, fmt.Errorf("JSONPath %q: %w", path, err)
	}
	for i, x := range expr {
		if c, ok := x.(jp.Child); ok {
			// $.list.0 is an index in an array, and a key in an object
			if n, err := strconv.Atoi(string(c)); err == nil && n >= 0 && strconv.Itoa(n) == string(c) {
				expr[i] = jp.Union{string(c), int64(n)}
			}
			continue
		}
		switch x.(type) {
		case jp.Wildcard, jp.Descent, jp.Slice, jp.Union, *jp.Filter:
			list = true
		}
	}
	return expr, list, nil
}

// outsideQuotes calls f with each part of a path, telling the quoted ones.
func outsideQuotes(path string, f func(part string, quoted bool)) {
	for path != "" {
		i := strings.IndexAny(path, `'"`)
		if i < 0 {
			f(path, false)
			return
		}
		if i > 0 {
			f(path[:i], false)
		}
		q, end := path[i], i+1
		for end < len(path) && path[end] != q {
			if path[end] == '\\' {
				end++
			}
			end++
		}
		end = min(end+1, len(path))
		f(path[i:end], true)
		path = path[end:]
	}
}

// unsupported names what a path has that only JSONPath-Plus knows, or "".
func unsupported(path string) (what string) {
	outsideQuotes(path, func(p string, quoted bool) {
		switch {
		case quoted:
		case strings.Contains(p, "^"):
			what = "the parent operator ^"
		case strings.Contains(p, "~"):
			what = "the operator ~, other than in a final .*~,"
		case strings.Contains(p, "[("):
			what = "a script [(...)]"
		case strings.Contains(p, "()"):
			what = "a type selector"
		}
	})
	return what
}

var plainName = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*|\*)$`)

// normalizePath rewrites the forms of JSONPath-Plus that have an equivalent:
// names with any character after a dot, "===", and a dot before a bracket.
func normalizePath(path string) string {
	var b strings.Builder
	depth := 0
	outsideQuotes(path, func(p string, quoted bool) {
		if quoted {
			b.WriteString(p)
			return
		}
		for p != "" {
			switch c := p[0]; {
			case depth > 0 && strings.HasPrefix(p, "==="), depth > 0 && strings.HasPrefix(p, "!=="):
				b.WriteString(p[:2])
				p = p[3:]
				continue
			case c == '[':
				depth++
			case c == ']':
				depth--
			case c == '.' && depth == 0:
				if strings.HasPrefix(p, ".[") {
					p = p[1:]
					continue
				}
				n := strings.IndexAny(p[1:], ".[")
				if n < 0 {
					n = len(p) - 1
				}
				if name := p[1 : n+1]; name != "" && !plainName.MatchString(name) {
					if strings.HasSuffix(b.String(), ".") {
						b.WriteByte('.') // the second dot of a descent
					}
					b.WriteString("['" + strings.ReplaceAll(name, `\`, `\\`) + "']")
					p = p[n+1:]
					continue
				}
			}
			b.WriteByte(p[0])
			p = p[1:]
		}
	})
	return b.String()
}

// match is a value taken from a payload; the address is what follows the topic.
type match struct {
	address string
	value   any
}

// find takes the values of the entry from a payload, none when nothing matches.
func (f TopicFilter) find(payload any) []match {
	if f.Path == "" {
		return []match{{"", payload}}
	}
	if !f.properties {
		if v, ok := evaluate(f.expr, f.list, payload); ok {
			return []match{{"/" + f.Path, v}}
		}
		return nil
	}
	// the properties, once each, of all the values that the path matches
	base := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSuffix(f.Path, "*~"), "$"), ".")
	parents := []any{payload}
	if len(f.expr) > 1 {
		parents = f.expr.Get(payload)
	}
	var out []match
	index := map[string]int{}
	add := func(name string, v any) {
		i, seen := index[name]
		if !seen {
			i = len(out)
			index[name] = i
			if f.list {
				out = append(out, match{"/" + base + name, []any{}})
			} else {
				out = append(out, match{"/" + base + name, nil})
			}
		}
		if f.list {
			out[i].value = append(out[i].value.([]any), v)
		} else {
			out[i].value = v
		}
	}
	for _, p := range parents {
		switch x := p.(type) {
		case *Object:
			for _, k := range x.keys {
				add(k, x.vals[k])
			}
		case []any:
			for i, v := range x {
				add(strconv.Itoa(i), v)
			}
		}
	}
	return out
}

func evaluate(expr jp.Expr, list bool, payload any) (any, bool) {
	got := expr.Get(payload)
	switch {
	case len(got) == 0:
		return nil, false
	case list:
		return got, true
	}
	return got[0], true
}
