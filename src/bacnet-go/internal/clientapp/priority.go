/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Writes by others: the priority arrays of the commandable objects with tags
// are read periodically, and a change this driver did not make is reported as
// a security event.

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/otfabric/go-bacnet"
	"github.com/otfabric/go-bacnet/service"
	"github.com/riclolsen/json-scada/src/go-common/jslog"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const (
	prioritySlots = 16
	// priorityMinOnOff is written by the device itself (Minimum_On_Time,
	// Minimum_Off_Time).
	priorityMinOnOff = 6
	priorityChunk    = 16 // objects per read request group
)

// priorityState is what is known of the priority array of one object. The
// command and the device goroutines share it, under device.mu.
type priorityState struct {
	known       bool // slots holds an array read before
	unsupported bool // the object has no priority array
	slots       [prioritySlots]string
	held        [prioritySlots]bool // the driver's last write there was a value
	adopt       [prioritySlots]bool // written by the driver since the last read
	writing     bool
	gen         uint64 // changes when a write starts and when it ends
}

func (s *priorityState) written() bool { return s.adopt != [prioritySlots]bool{} }

// priorityOf returns the state of an object; d.mu is held.
func (d *device) priorityOf(o bacnet.ObjectIdentifier) *priorityState {
	s := d.prios[o]
	if s == nil {
		s = &priorityState{}
		d.prios[o] = s
	}
	return s
}

// resetPriorities forgets the arrays: the next ones read are the reference.
func (d *device) resetPriorities() {
	d.mu.Lock()
	d.prios = map[bacnet.ObjectIdentifier]*priorityState{}
	d.mu.Unlock()
}

// writeStarts tells that the driver is about to write a present value; the
// returned function takes the result of the write.
func (d *device) writeStarts(o bacnet.ObjectIdentifier, prio *uint8, release bool) func(error) {
	if d.c.Cfg.PriorityCheckInterval == 0 {
		return func(error) {}
	}
	slot := prioritySlots - 1 // where a write without a priority goes
	if prio != nil {
		slot = int(*prio) - 1
	}
	d.mu.Lock()
	s := d.priorityOf(o)
	s.gen++
	s.writing = true
	d.mu.Unlock()
	return func(err error) {
		d.mu.Lock()
		s.gen++
		s.writing = false
		// without an answer the write may have been executed
		done := err == nil || !isAnswer(err)
		if done {
			s.adopt[slot], s.held[slot] = true, !release
		}
		d.mu.Unlock()
		if done {
			d.prioWritten.Store(true)
			d.poke()
		}
	}
}

// checkPriorities reads the priority arrays (only those the driver has just
// written, with writtenOnly) and reports the changes made by others.
func (d *device) checkPriorities(ctx context.Context, writtenOnly bool) error {
	if d.c.Active != nil && !d.c.Active() {
		// the commands of the active node would look like those of others
		d.resetPriorities()
		return nil
	}
	type item struct {
		b   *binding // the first tag of the object
		s   *priorityState
		gen uint64
	}
	seen := map[bacnet.ObjectIdentifier]bool{}
	var order []item
	for _, b := range d.c.deviceBindings(d.inst) {
		o := b.Addr.Object
		if !b.Addr.PresentValue() || !typeInfos[o.Type].command || seen[o] {
			continue
		}
		seen[o] = true
		d.mu.Lock()
		s := d.priorityOf(o)
		skip := s.unsupported || writtenOnly && !s.written()
		d.mu.Unlock()
		if !skip {
			order = append(order, item{b: b, s: s})
		}
	}
	ref := bacnet.PropertyReference{Identifier: bacnet.PropertyPriorityArray}
	for len(order) > 0 {
		chunk := order[:min(priorityChunk, len(order))]
		order = order[len(chunk):]
		specs := make([]service.ReadAccessSpecification, 0, len(chunk))
		d.mu.Lock()
		for i := range chunk {
			chunk[i].gen = chunk[i].s.gen
			specs = append(specs, service.ReadAccessSpecification{Object: chunk[i].b.Addr.Object, Properties: []bacnet.PropertyReference{ref}})
		}
		d.mu.Unlock()
		res, err := d.read(ctx, specs)
		if err != nil {
			return err
		}
		for _, it := range chunk {
			d.priorityRead(it.b, it.s, it.gen, res[readKey(it.b.Addr.Object, ref)])
		}
	}
	return nil
}

// priorityRead compares an array with the one before it.
func (d *device) priorityRead(b *binding, s *priorityState, gen uint64, r result) {
	slots, ok := prioritySlotTexts(r.v)
	d.mu.Lock()
	defer d.mu.Unlock()
	if r.err != nil || !ok {
		// a missing answer, or a type without an array: most value objects
		// are commandable only if their maker wanted
		if !linkError(r.err) && !s.unsupported {
			s.unsupported = true
			d.c.log.Info(fmt.Sprintf("device %d %s has no priority array, writes by others are not detected", d.inst, b.Addr.Key()))
		}
		return
	}
	if s.writing || s.gen != gen {
		// a command crossed the read; its end asks for another one
		return
	}
	limit := d.c.Cfg.CommandPriority
	if limit == 0 {
		limit = prioritySlots
	}
	for i, now := range slots {
		old, p := s.slots[i], i+1
		if s.known && !s.adopt[i] && now != old {
			switch {
			case s.held[i]:
				d.c.secForeignWrite(d, b, KindCmdOverwritten, p, old, now)
			case p <= limit && p != priorityMinOnOff:
				d.c.secForeignWrite(d, b, KindCmdForeignWrite, p, old, now)
			}
		}
		if now == "null" {
			s.held[i] = false
		}
	}
	s.slots, s.known, s.adopt = slots, true, [prioritySlots]bool{}
}

// prioritySlotTexts are the values of a priority array as JSON.
func prioritySlotTexts(v bacnet.ApplicationValue) (out [prioritySlots]string, ok bool) {
	if v.Kind != bacnet.ValueConstructed || len(v.Elements) != prioritySlots {
		return out, false
	}
	for i, el := range v.Elements {
		b, err := json.Marshal(jsonValue(el.Value))
		if err != nil {
			return out, false
		}
		out[i] = string(b)
	}
	return out, true
}

func (c *Connection) secForeignWrite(d *device, b *binding, kind string, prio int, old, now string) {
	// d.mu is held: no device.event here
	e := c.deviceEvent(kind, d.inst, d.target)
	e.Tag, e.ObjectRef, e.Previous, e.Value = b.Tag, b.Addr.Key(), old, now
	e.Fields = bson.M{"deviceInstance": int(d.inst), "priority": prio}
	switch {
	case kind == KindCmdOverwritten && now == "null":
		e.Detail = fmt.Sprintf("the command of this driver at priority %d was released by another host, or lost in a restart of the device", prio)
	case kind == KindCmdOverwritten:
		e.Detail = fmt.Sprintf("the command of this driver at priority %d was replaced by another host", prio)
	case now == "null":
		e.Detail = fmt.Sprintf("another host, or the device, released the command at priority %d", prio)
	default:
		e.Detail = fmt.Sprintf("another host, or the device, wrote at priority %d", prio)
	}
	jslog.Log(jslog.LevelDetailed, "%s: device %d %s: %s (%s -> %s)", c.Cfg.Name, d.inst, b.Addr.Key(), e.Detail, old, now)
	c.secRepeat(fmt.Sprintf("prio|%d|%s|%d", d.inst, b.Addr.Key(), prio), e)
}
