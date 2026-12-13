/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package commands

import (
	"context"
	"sync/atomic"
	"testing"

	"iec61131-go/internal/project"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// A command queued while allowed is not inserted once the node lost the
// right to command (Cmd is nil: an insert would panic).
func TestIssueRechecksAllowed(t *testing.T) {
	o := &Outbound{Allowed: func() bool { return false }}
	tg := &target{spec: project.CommandOutput{Variable: "Start", CommandTag: "T"}, doc: bson.M{"tag": "T"}, gen: new(atomic.Uint64)}
	o.issue(context.Background(), job{t: tg, value: 1, str: "1"})
	if s := o.Stats(); s.Refused != 1 || s.Issued != 0 {
		t.Fatalf("stats %+v, want 1 refused, 0 issued", s)
	}
}
