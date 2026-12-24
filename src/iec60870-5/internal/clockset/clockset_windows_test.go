/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clockset

import (
	"os"
	"testing"
)

// Run by hand from a normal (not elevated) account with
// JS_CLOCKSET_UNPRIVILEGED_TEST=1: setting the clock must fail without
// SeSystemtimePrivilege (a zero step: even if it worked nothing moves).
func TestStepWithoutPrivilegeFails(t *testing.T) {
	if os.Getenv("JS_CLOCKSET_UNPRIVILEGED_TEST") != "1" {
		t.Skip("set JS_CLOCKSET_UNPRIVILEGED_TEST=1 in a non-elevated shell")
	}
	err := Step(0)
	if err == nil {
		t.Fatal("the clock was set without privilege")
	}
	t.Logf("refused as expected: %v", err)
	t.Logf("other source: %q", OtherSource())
}
