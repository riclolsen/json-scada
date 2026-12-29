//go:build !linux && !windows

/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package child

import (
	"os"
	"os/exec"
)

// Other systems are for development: nothing kills the process when the
// manager dies.
func prepare(*exec.Cmd) {}

func attach(*exec.Cmd) (func(), error) { return func() {}, nil }

func terminate(cmd *exec.Cmd) { _ = cmd.Process.Signal(os.Interrupt) }

func kill(cmd *exec.Cmd) { _ = cmd.Process.Kill() }
