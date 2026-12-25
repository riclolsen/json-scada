/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package cs101util

import (
	"testing"

	"iec60870-5/internal/model"

	"github.com/riclolsen/go-iecp5/cs101"
)

func TestIsTCPAddress(t *testing.T) {
	cases := map[string]bool{
		"192.168.0.10:2404": true,
		"rtu-gw.local:4001": true,
		"[::1]:2404":        true,
		"COM1":              false,
		"/dev/ttyUSB0":      false,
		"/dev/serial/by-path/pci-0000:00:14.0-usb-0:1:1.0-port0": false,
		`\\.\COM10`:     false,
		"host:notaport": false,
		":2404":         false,
		"host:70000":    false,
	}
	for in, want := range cases {
		if got := IsTCPAddress(in); got != want {
			t.Errorf("IsTCPAddress(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestLinkRetries(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	for _, c := range []struct {
		in   *float64
		want int
	}{{nil, 6}, {f(0), cs101.NoRetries}, {f(3), 3}, {f(6), 6}, {f(1000), cs101.MaxRetriesMax}, {f(-1), 6}} {
		if got := LinkRetries(&model.ConnCfg{MaxRetries: c.in}); got != c.want {
			t.Errorf("maxRetries %v: got %d, want %d", c.in, got, c.want)
		}
	}
	cc := &model.ConnCfg{PortName: "COM9"}
	cfg, err := BuildConfig(cc, false)
	if err != nil || cfg.MaxRetries != 6 {
		t.Errorf("BuildConfig: err %v, MaxRetries %d", err, cfg.MaxRetries)
	}
}
