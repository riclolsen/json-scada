/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clockset

import (
	"syscall"
	"time"
)

// setSystem needs CAP_SYS_TIME.
func setSystem(u time.Time) error {
	tv := syscall.NsecToTimeval(u.UnixNano())
	return syscall.Settimeofday(&tv)
}

func otherSource() string { return "" }
