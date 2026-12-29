/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Object addresses (protocolSourceObjectAddress) in the Siemens notation:
// DB1.DBX10.3, DB1.DBW4, M10.2, MW20, IB0 (or EB0), Q0.1 (or A0.1), T1, C1
// (or Z1), with an optional leading %.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/otfabric/go-s7comm/model"
	"github.com/otfabric/go-s7comm/wire"
)

// Address is where a tag is in the memory of the PLC.
type Address struct {
	Area model.Area
	DB   int
	// Start is a byte offset, or the number of a timer or counter.
	Start int
	Bit   int
	// Width is the letter of the address: X (bit), B, W, D, L, T (timer) or
	// C (counter).
	Width byte
}

var (
	reDB      = regexp.MustCompile(`^DB(\d+)\.DB([XBWDL])(\d+)(?:\.(\d+))?$`)
	reArea    = regexp.MustCompile(`^([IEQAM])([XBWDL]?)(\d+)(?:\.(\d+))?$`)
	reElement = regexp.MustCompile(`^([TCZ])(\d+)$`)
)

var areaLetters = map[string]model.Area{"I": model.AreaInputs, "E": model.AreaInputs, "Q": model.AreaOutputs,
	"A": model.AreaOutputs, "M": model.AreaMerkers}

// ParseAddress reads an object address.
func ParseAddress(s string) (Address, error) {
	t := strings.ToUpper(strings.Join(strings.Fields(s), ""))
	t = strings.TrimPrefix(t, "%")
	refuse := func(why string) (Address, error) {
		return Address{}, fmt.Errorf("invalid object address %q: %s", s, why)
	}
	num := func(d string, limit int) (int, bool) {
		n, err := strconv.Atoi(d)
		return n, err == nil && n <= limit
	}
	if m := reElement.FindStringSubmatch(t); m != nil {
		n, ok := num(m[2], 65535)
		if !ok {
			return refuse("number over 65535")
		}
		if m[1] == "T" {
			return Address{Area: model.AreaTimer, Start: n, Width: 'T'}, nil
		}
		return Address{Area: model.AreaCounter, Start: n, Width: 'C'}, nil
	}
	var a Address
	var width, start, bit string
	if m := reDB.FindStringSubmatch(t); m != nil {
		n, ok := num(m[1], wire.MaxS7AnyDBNumber)
		if !ok || n == 0 {
			return refuse(fmt.Sprintf("the data block must be 1 to %d", wire.MaxS7AnyDBNumber))
		}
		a.Area, a.DB = model.AreaDB, n
		width, start, bit = m[2], m[3], m[4]
	} else if m := reArea.FindStringSubmatch(t); m != nil {
		a.Area = areaLetters[m[1]]
		width, start, bit = m[2], m[3], m[4]
		if width == "" {
			width = "X"
		}
	} else {
		return refuse("want for example DB1.DBX10.3, DB1.DBW4, M10.2, MW20, IB0, Q0.1, T1 or C1")
	}
	a.Width = width[0]
	var ok bool
	if a.Start, ok = num(start, wire.MaxS7AnyByteOffset); !ok {
		return refuse(fmt.Sprintf("byte offset over %d", wire.MaxS7AnyByteOffset))
	}
	switch {
	case a.Width == 'X' && bit == "":
		return refuse("a bit address needs the bit number, as in DB1.DBX10.3 or M10.2")
	case a.Width != 'X' && bit != "":
		return refuse("only bit addresses have a bit number")
	case bit != "":
		if a.Bit, ok = num(bit, 7); !ok {
			return refuse("the bit must be 0 to 7")
		}
	}
	return a, nil
}

// element reports an address of the timer or counter area, which holds
// numbered elements and not bytes.
func (a Address) element() bool { return a.Area == model.AreaTimer || a.Area == model.AreaCounter }

func (a Address) String() string {
	pos := strconv.Itoa(a.Start)
	if a.Width == 'X' {
		pos += "." + strconv.Itoa(a.Bit)
	}
	letter := ""
	switch a.Area {
	case model.AreaTimer:
		return "T" + pos
	case model.AreaCounter:
		return "C" + pos
	case model.AreaDB:
		return fmt.Sprintf("DB%d.DB%c%s", a.DB, a.Width, pos)
	case model.AreaInputs:
		letter = "I"
	case model.AreaOutputs:
		letter = "Q"
	case model.AreaMerkers:
		letter = "M"
	}
	if a.Width != 'X' {
		letter += string(a.Width)
	}
	return letter + pos
}
