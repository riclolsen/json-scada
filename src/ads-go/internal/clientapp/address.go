/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// Addresses: protocolSourceObjectAddress is the name of a symbol, or a direct
// address (%MW10, or index group and offset).

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/otfabric/go-ads/adscodec"
)

// Address is what a tag reads.
type Address struct {
	// Name of a symbol; empty for a direct address.
	Name string
	// Group, Offset of a direct address. Size is what its form says, 0 for
	// group:offset, where the type tells.
	Group, Offset uint32
	Size          int
	// text is the address as configured.
	text string
}

func (a Address) String() string { return a.text }

// Direct reports an address that is not a symbol.
func (a Address) Direct() bool { return a.Name == "" }

// id is what tells one variable from another: names are not case sensitive.
func (a Address) id() string {
	if a.Direct() {
		return fmt.Sprintf("@%x:%x", a.Group, a.Offset)
	}
	return strings.ToLower(a.Name)
}

// ParseAddress reads a protocolSourceObjectAddress.
func ParseAddress(s string) (Address, error) {
	s = strings.TrimSpace(s)
	a := Address{text: s}
	if s == "" {
		return a, errors.New("empty address")
	}
	if strings.HasPrefix(s, "%") {
		p, err := adscodec.ParseAddress(s)
		if err != nil {
			return a, fmt.Errorf("address %q: %w", s, err)
		}
		a.Group, a.Offset, a.Size = p.Group, p.Offset, p.Size
		return a, nil
	}
	if g, o, found := strings.Cut(s, ":"); found {
		group, ok1 := parseUint(g)
		offset, ok2 := parseUint(o)
		if !ok1 || !ok2 {
			return a, fmt.Errorf("address %q: want index group and offset, as 16#4020:100", s)
		}
		a.Group, a.Offset = group, offset
		return a, nil
	}
	a.Name = s
	return a, nil
}

// parseUint reads 123, 16#7B or 0x7B.
func parseUint(s string) (uint32, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	base := 10
	for _, prefix := range []string{"16#", "0x"} {
		if rest, ok := strings.CutPrefix(s, prefix); ok {
			s, base = rest, 16
			break
		}
	}
	n, err := strconv.ParseUint(s, base, 32)
	return uint32(n), err == nil
}

// parseAmsPort reads a protocolSourceCommonAddress; empty and 0 take def.
func parseAmsPort(s string, def uint16) (uint16, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return def, nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f != math.Trunc(f) || f < 0 || f > math.MaxUint16 {
		return 0, fmt.Errorf("common address %q: want an AMS port", s)
	}
	if f == 0 {
		return def, nil
	}
	return uint16(f), nil
}
