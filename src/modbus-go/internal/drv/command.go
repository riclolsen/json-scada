/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package drv

import (
	"context"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/riclolsen/json-scada/src/go-common/jscommands"
)

// CommandNumber is a numeric command field. ok is false for a missing, empty,
// non-numeric or non-finite value: a command never defaults to zero.
func CommandNumber(v any) (float64, bool) {
	if v == nil {
		return 0, false
	}
	if s, isStr := v.(string); isStr && strings.TrimSpace(s) == "" {
		return 0, false
	}
	f := JSNumber(v, true)
	return f, !math.IsNaN(f) && !math.IsInf(f, 0)
}

// CommandUnit is the unit id of a command, an integer 0 to 255. A missing or
// unusable value is refused, never defaulted, so only an explicit 0 broadcasts.
func CommandUnit(v any) (int, bool) {
	f, ok := CommandNumber(v)
	if _, isBool := v.(bool); isBool || !ok || f != math.Trunc(f) || f < 0 || f > 255 {
		return 0, false
	}
	return int(f), true
}

// CommandDeadline is the last moment a command stamped ts and received now may
// be sent. A timestamp from a clock ahead of this one does not extend it.
func CommandDeadline(ts, now time.Time) time.Time {
	d := ts.Add(jscommands.DefaultExpiry)
	if latest := now.Add(jscommands.DefaultExpiry); d.After(latest) {
		return latest
	}
	return d
}

// Owner tracks the node's terms as the active one. A command keeps the term it
// was received in; Revoke ends it, so a failover and back does not revive it.
type Owner struct {
	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
}

// Term is the current term; it is done once revoked.
func (o *Owner) Term() context.Context {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.ctx == nil {
		o.ctx, o.cancel = context.WithCancel(context.Background())
	}
	return o.ctx
}

// Revoke ends the current term.
func (o *Owner) Revoke() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.cancel != nil {
		o.cancel()
		o.ctx, o.cancel = nil, nil
	}
}
