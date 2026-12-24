/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Package clockset steps the computer clock, for a clock synchronisation
// from a master (clockSyncMode "set" on a server connection).
package clockset

import (
	"os"
	"time"
)

// DryRunEnv set to "1" makes Step change nothing (lab tests): the driver
// then behaves as if the clock was set.
const DryRunEnv = "JS_CLOCKSYNC_DRYRUN"

// DryRun reports whether Step only pretends.
func DryRun() bool { return os.Getenv(DryRunEnv) == "1" }

// Step moves the system clock by offset (positive: forward). The new time is
// computed at the last moment, so the time spent before the call is kept.
func Step(offset time.Duration) error {
	if DryRun() {
		return nil
	}
	return setSystem(time.Now().Add(offset).UTC())
}

// OtherSource describes another service that also sets this clock (the
// Windows time service synchronising from NTP or the domain), "" when none
// is known.
func OtherSource() string { return otherSource() }
