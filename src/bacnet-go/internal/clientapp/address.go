/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Object addresses: <type>:<instance>[/<property>][[<index>]][@<priority>],
// e.g. "analog-input:1", "AV:12@10", "multi-state-value:3/state-text[2]",
// "8:1001/system-status". Types and properties are standard names or numbers.

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/otfabric/go-bacnet"
)

// Address is a parsed protocolSourceObjectAddress.
type Address struct {
	Object   bacnet.ObjectIdentifier
	Property bacnet.PropertyIdentifier
	Index    int64 // array index, -1 for none
	Priority int   // command priority 1 to 16, 0 for the connection's
}

var typeAliases = map[string]bacnet.ObjectType{
	"AI": 0, "AO": 1, "AV": 2, "BI": 3, "BO": 4, "BV": 5,
	"MI": 13, "MSI": 13, "MO": 14, "MSO": 14, "MV": 19, "MSV": 19,
	"DEV": 8, "ACC": 23, "LAV": 46, "IV": 45, "PIV": 48, "CSV": 40,
}

func parseObjectType(s string) (bacnet.ObjectType, error) {
	s = strings.TrimSpace(s)
	if t, ok := typeAliases[strings.ToUpper(s)]; ok {
		return t, nil
	}
	if n, err := strconv.ParseUint(s, 10, 16); err == nil {
		if n > 1023 {
			return 0, fmt.Errorf("object type %s out of range (0 to 1023)", s)
		}
		return bacnet.ObjectType(n), nil
	}
	if t, ok := bacnet.ParseObjectType(strings.ReplaceAll(strings.ToLower(s), "_", "-")); ok {
		return t, nil
	}
	return 0, fmt.Errorf("unknown object type %q", s)
}

// typeName is the standard name of an object type, its number without one.
func typeName(t bacnet.ObjectType) string {
	n := t.String()
	if strings.HasPrefix(n, "ObjectType(") {
		return strconv.Itoa(int(t))
	}
	return n
}

func propertyName(p bacnet.PropertyIdentifier) string {
	n := p.String()
	if strings.HasPrefix(n, "PropertyIdentifier(") {
		return strconv.FormatUint(uint64(p), 10)
	}
	return n
}

// ParseAddress reads an object address.
func ParseAddress(s string) (Address, error) {
	a := Address{Property: bacnet.PropertyPresentValue, Index: -1}
	rest := strings.TrimSpace(s)
	bad := func(why string) (Address, error) {
		return Address{}, fmt.Errorf("invalid object address %q: %s", s, why)
	}
	if r, p, ok := strings.Cut(rest, "@"); ok {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 1 || n > 16 {
			return bad("the priority must be 1 to 16")
		}
		a.Priority, rest = n, r
	}
	obj, prop, hasProp := strings.Cut(rest, "/")
	if hasProp {
		if p, idx, ok := strings.Cut(prop, "["); ok {
			idx, closed := strings.CutSuffix(strings.TrimSpace(idx), "]")
			n, err := strconv.ParseUint(strings.TrimSpace(idx), 10, 32)
			if !closed || err != nil || uint32(n) == bacnet.ArrayAll {
				return bad("the array index must be [n]")
			}
			a.Index, prop = int64(n), p
		}
		prop = strings.TrimSpace(prop)
		if n, err := strconv.ParseUint(prop, 10, 22); err == nil {
			a.Property = bacnet.PropertyIdentifier(n)
		} else if p, ok := bacnet.ParsePropertyIdentifier(strings.ReplaceAll(strings.ToLower(prop), "_", "-")); ok {
			a.Property = p
		} else {
			return bad(fmt.Sprintf("unknown property %q", prop))
		}
	}
	t, inst, ok := strings.Cut(obj, ":")
	if !ok {
		return bad("want <type>:<instance>")
	}
	ot, err := parseObjectType(t)
	if err != nil {
		return bad(err.Error())
	}
	n, err := strconv.ParseUint(strings.TrimSpace(inst), 10, 32)
	if err != nil || n >= bacnet.MaxObjectInstance {
		return bad("the instance must be 0 to 4194302")
	}
	a.Object = bacnet.ObjectIdentifier{Type: ot, Instance: uint32(n)}
	return a, nil
}

// Key is the canonical address without the priority: what is read.
func (a Address) Key() string {
	s := fmt.Sprintf("%s:%d", typeName(a.Object.Type), a.Object.Instance)
	if a.Property != bacnet.PropertyPresentValue || a.Index >= 0 {
		s += "/" + propertyName(a.Property)
	}
	if a.Index >= 0 {
		s += fmt.Sprintf("[%d]", a.Index)
	}
	return s
}

// String is the canonical address.
func (a Address) String() string {
	if a.Priority > 0 {
		return fmt.Sprintf("%s@%d", a.Key(), a.Priority)
	}
	return a.Key()
}

// Ref is the property reference of the address.
func (a Address) Ref() bacnet.PropertyReference {
	r := bacnet.PropertyReference{Identifier: a.Property}
	if a.Index >= 0 {
		i := uint32(a.Index)
		r.ArrayIndex = &i
	}
	return r
}

// PresentValue reports whether the address is an object's whole present value,
// what change-of-value notifications and Status_Flags apply to.
func (a Address) PresentValue() bool {
	return a.Property == bacnet.PropertyPresentValue && a.Index < 0
}
