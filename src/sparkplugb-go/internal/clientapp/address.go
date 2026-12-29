/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Addresses: topic filters, the protocolSourceObjectAddress of the tags
// (spBv1.0/group/node[/device]/metric, as MQTT-SPARKPLUG-B writes it) and that
// of the commands.

import (
	"errors"
	"fmt"
	"strings"

	"github.com/otfabric/go-sparkplugb/topic"
)

const namespace = topic.Namespace

// nodeControl starts the names of the node control metrics.
const nodeControl = "Node Control"

// metricSegment is the name of a metric as one segment of an address.
var metricSegment = strings.NewReplacer("/", "|", "+", "^", "#", "@")

// TopicStr makes a metric name one segment of an address.
func TopicStr(name string) string { return strings.TrimSpace(metricSegment.Replace(name)) }

// NodePath is spBv1.0/group/node; DevicePath adds the device, if any.
func NodePath(group, node string) string { return namespace + "/" + group + "/" + node }

// DevicePath is the path of the metrics of a device, or of the node itself
// when device is empty.
func DevicePath(group, node, device string) string {
	if device == "" {
		return NodePath(group, node)
	}
	return NodePath(group, node) + "/" + device
}

// SplitNode gives the edge node of a tag address.
func SplitNode(addr string) (group, node string, ok bool) {
	p := strings.SplitN(addr, "/", 4)
	if len(p) < 4 || p[0] != namespace || p[1] == "" || p[2] == "" {
		return "", "", false
	}
	return p[1], p[2], true
}

// Filter is one entry of topics. An empty level stands for any.
type Filter struct {
	Group, Node string
	Device      string // one device
	// NodeMetrics and Devices tell whether the metrics of the edge node and
	// those of its devices are received.
	NodeMetrics, Devices bool
}

// ParseFilter reads spBv1.0/group/type/node/device with the MQTT wildcards.
// Births, data and deaths go together, so the type level does not select.
func ParseFilter(s string) (Filter, error) {
	p := strings.Split(s, "/")
	if p[0] != namespace && s != "#" {
		return Filter{}, fmt.Errorf("%q is not a Sparkplug B topic (%s/...)", s, namespace)
	}
	f := Filter{NodeMetrics: true, Devices: true}
	if s == "#" || s == namespace {
		return f, nil
	}
	level := func(i int) (v string, rest bool, err error) {
		if i >= len(p) || p[i] == "#" && i == len(p)-1 {
			return "", true, nil
		}
		if p[i] == "+" {
			return "", false, nil
		}
		if p[i] == "" || strings.ContainsAny(p[i], "+#") {
			return "", false, fmt.Errorf("%q is not a valid topic filter", s)
		}
		return p[i], false, nil
	}
	if len(p) > 1 && p[1] == topic.STATE.String() || len(p) > 5 {
		return Filter{}, fmt.Errorf("%q is not a topic of an edge node", s)
	}
	var rest bool
	var err error
	if f.Group, rest, err = level(1); rest || err != nil {
		return f, err
	}
	typ, rest, err := level(2)
	if rest || err != nil {
		return f, err
	}
	if typ != "" {
		t, err := topic.ParseMessageType(typ)
		if err != nil {
			return Filter{}, fmt.Errorf("%q: %q is not a message type", s, typ)
		}
		if t == topic.STATE {
			return Filter{}, fmt.Errorf("%q is not a topic of an edge node", s)
		}
	}
	if f.Node, rest, err = level(3); rest || err != nil {
		return f, err
	}
	if len(p) == 4 { // without a device level: the edge node itself
		f.Devices = false
		return f, nil
	}
	if f.Device, rest, err = level(4); rest || err != nil {
		return f, err
	}
	f.NodeMetrics = false
	return f, nil
}

func (f Filter) matchesNode(group, node string) bool {
	return (f.Group == "" || f.Group == group) && (f.Node == "" || f.Node == node)
}

// matches reports whether the metrics of a device, or of the node itself with
// an empty device, are received.
func (f Filter) matches(group, node, device string) bool {
	if !f.matchesNode(group, node) {
		return false
	}
	if device == "" {
		return f.NodeMetrics
	}
	return f.Devices && (f.Device == "" || f.Device == device)
}

func (f Filter) covers(o Filter) bool {
	return (f.Group == "" || f.Group == o.Group) && (f.Node == "" || f.Node == o.Node)
}

func (f Filter) overlaps(o Filter) bool {
	return (f.Group == "" || o.Group == "" || f.Group == o.Group) && (f.Node == "" || o.Node == "" || f.Node == o.Node)
}

// Subscriptions are the MQTT filters that bring all the messages of the edge
// nodes of the filters. They never overlap: a broker may send a message once
// for each filter that matches it, which would break the sequence numbers.
func Subscriptions(filters []Filter) []string {
	all := []string{namespace + "/#"}
	var kept []Filter
next:
	for _, f := range filters {
		for i := 0; i < len(kept); {
			switch {
			case kept[i].covers(f):
				continue next
			case f.covers(kept[i]):
				kept = append(kept[:i], kept[i+1:]...)
			case f.overlaps(kept[i]):
				return all
			default:
				i++
			}
		}
		kept = append(kept, f)
	}
	var out []string
	any := func(s string) string {
		if s == "" {
			return "+"
		}
		return s
	}
	for _, f := range kept {
		switch {
		case f.Group == "" && f.Node == "":
			return all
		case f.Node == "":
			out = append(out, namespace+"/"+f.Group+"/#")
		default:
			out = append(out, namespace+"/"+any(f.Group)+"/+/"+f.Node+"/#")
		}
	}
	if len(out) == 0 {
		return all
	}
	return out
}

// CommandAddress is what a command writes to. Device is empty for an NCMD.
type CommandAddress struct{ Group, Node, Device, Metric string }

func (a CommandAddress) String() string {
	if a.Device == "" {
		return strings.Join([]string{namespace, a.Group, "NCMD", a.Node, a.Metric}, "/")
	}
	return strings.Join([]string{namespace, a.Group, "DCMD", a.Node, a.Device, a.Metric}, "/")
}

// ParseCommandAddress reads the address of a command:
//
//	spBv1.0/group/NCMD/node/metric
//	spBv1.0/group/DCMD/node/device/metric
//	spBv1.0/group/node/metric
//	spBv1.0/group/node/device/metric
//
// The metric may have slashes, except in the third form, where only those of
// "Node Control/" are allowed: more levels name a device.
func ParseCommandAddress(s string) (CommandAddress, error) {
	bad := func(why string) (CommandAddress, error) {
		return CommandAddress{}, fmt.Errorf("invalid command address %q: %s", s, why)
	}
	p := strings.Split(s, "/")
	if p[0] != namespace {
		return bad("it does not start with " + namespace + "/")
	}
	var a CommandAddress
	var rest []string
	switch {
	case len(p) >= 5 && p[2] == topic.NCMD.String():
		a.Group, a.Node, rest = p[1], p[3], p[4:]
	case len(p) >= 6 && p[2] == topic.DCMD.String():
		a.Group, a.Node, a.Device, rest = p[1], p[3], p[4], p[5:]
		if a.Device == "" {
			return bad("no device")
		}
	case len(p) >= 3 && isMessageType(p[2]):
		return bad("incomplete, or of a message type that is not NCMD or DCMD")
	case len(p) == 4, len(p) > 4 && p[3] == nodeControl:
		a.Group, a.Node, rest = p[1], p[2], p[3:]
	case len(p) >= 5:
		a.Group, a.Node, a.Device, rest = p[1], p[2], p[3], p[4:]
		if a.Device == "" {
			return bad("no device")
		}
	default:
		return bad("incomplete")
	}
	a.Metric = strings.Join(rest, "/")
	if a.Group == "" || a.Node == "" || strings.TrimSpace(a.Metric) == "" {
		return bad("incomplete")
	}
	if strings.ContainsAny(a.Group+a.Node+a.Device, "+#") {
		return bad("wildcards are not allowed")
	}
	return a, nil
}

func isMessageType(s string) bool {
	_, err := topic.ParseMessageType(s)
	return err == nil
}

var errNoMetric = errors.New("the edge node has no such metric")
