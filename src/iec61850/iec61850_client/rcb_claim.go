/*
 * IEC 61850 MMS Client driver for {json:scada}, in Go.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

// Who holds a report control block. JSON-SCADA is often added beside an
// existing SCADA or gateway that already uses the IED's report blocks. An
// Edition 1 BRCB has no reservation: any client may write RptEna=false and
// take it, and the other client then silently stops receiving reports. So
// the driver reads the block's state before touching it and never disables
// a block it has no evidence of having enabled itself.

package main

import (
	"context"
	"net"
	"net/netip"

	"github.com/dscsystems/go-iec61850/client"
)

// rcbOccupancy is what a control block tells about who holds it.
type rcbOccupancy struct {
	enabledKnown bool // RptEna could be read
	enabled      bool // RptEna
	reserved     bool // URCB Resv, or BRCB ResvTms != 0
	hasResvTms   bool // a BRCB whose ResvTms could be read (Edition 2)
	// owner is the Owner attribute (IEC 61850-8-1: the holder's IP
	// address), nil when the IED has none or it is all zeros.
	owner []byte
}

// readRCBOccupancy reads RptEna, Resv or ResvTms, and Owner in one request.
// Edition 1 blocks lack Owner and ResvTms; their absence comes back per
// item. When the whole request is refused, RptEna is read alone.
func readRCBOccupancy(ctx context.Context, cli *client.Client, domain, item string, buffered bool) rcbOccupancy {
	var occ rcbOccupancy
	resv := "$Resv"
	if buffered {
		resv = "$ResvTms"
	}
	vals, err := cli.MMS().Read(ctx, domain, item+"$RptEna", item+resv, item+"$Owner")
	if err != nil || len(vals) == 0 {
		if vals, err = cli.MMS().Read(ctx, domain, item+"$RptEna"); err != nil || len(vals) == 0 {
			return occ
		}
	}
	if _, isErr := vals[0].AccessError(); !isErr {
		occ.enabledKnown = true
		occ.enabled = vals[0].Bool()
	}
	if len(vals) > 1 {
		if _, isErr := vals[1].AccessError(); !isErr {
			if buffered {
				occ.hasResvTms = true
				occ.reserved = vals[1].Int64() != 0
			} else {
				occ.reserved = vals[1].Bool()
			}
		}
	}
	if len(vals) > 2 {
		if _, isErr := vals[2].AccessError(); !isErr && !allZero(vals[2].Bytes()) {
			occ.owner = vals[2].Bytes()
		}
	}
	return occ
}

func allZero(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}

// ownerAddr parses an Owner value: 4 bytes IPv4 or 16 bytes IPv6.
func ownerAddr(owner []byte) (netip.Addr, bool) {
	a, ok := netip.AddrFromSlice(owner)
	if !ok {
		return netip.Addr{}, false
	}
	return a.Unmap(), true
}

// rcbClaim is what the driver may do with a block.
type rcbClaim struct {
	use        bool   // configure and enable it
	mayDisable bool   // write RptEna=false and retry when enabling fails
	reason     string // why it is skipped, or why it is taken over
}

// claimRCB decides whether the driver may use a block, and whether it may
// disable it to reconfigure it. Disabling is allowed only with evidence that
// the block is this client's own, left enabled by a previous association:
// its Owner is this host's address, or it is listed explicitly in topics,
// or this client holds a saved EntryID of it (it received buffered reports
// from it before). Without that evidence an enabled or reserved block
// belongs to another client and is left alone.
func claimRCB(occ rcbOccupancy, localIP netip.Addr, explicit, resumed bool) rcbClaim {
	busy := occ.enabled || occ.reserved
	if occ.owner != nil {
		owner, ok := ownerAddr(occ.owner)
		if ok && localIP.IsValid() && owner == localIP {
			return rcbClaim{use: true, mayDisable: busy || !occ.enabledKnown,
				reason: "Owner is this host"}
		}
		if busy {
			who := "unknown"
			if ok {
				who = owner.String()
			}
			return rcbClaim{reason: "held by another client (Owner " + who + ")"}
		}
		// A stale Owner on an idle block: enabling may still work, and
		// the IED refuses it otherwise. Never disable it.
		return rcbClaim{use: true}
	}
	evidence := ""
	switch {
	case explicit:
		evidence = "listed in topics"
	case resumed:
		evidence = "previously enabled by this client"
	}
	if busy {
		if evidence == "" {
			state := "enabled"
			if !occ.enabled {
				state = "reserved"
			}
			return rcbClaim{reason: state + " by another client"}
		}
		return rcbClaim{use: true, mayDisable: true, reason: evidence}
	}
	// Idle, or its state could not be read: use it, but a failure to enable
	// is a disable only for a block known to be this client's.
	return rcbClaim{use: true, mayDisable: !occ.enabledKnown && evidence != "", reason: evidence}
}

// routeLocalIP is the local address this host uses to reach addr
// ("host:port"), compared with a block's Owner. A UDP "connection" only
// selects the route: no packet is sent.
func routeLocalIP(addr string) netip.Addr {
	c, err := net.Dial("udp", addr)
	if err != nil {
		return netip.Addr{}
	}
	defer c.Close()
	ua, ok := c.LocalAddr().(*net.UDPAddr)
	if !ok {
		return netip.Addr{}
	}
	a, ok := netip.AddrFromSlice(ua.IP)
	if !ok {
		return netip.Addr{}
	}
	return a.Unmap()
}
