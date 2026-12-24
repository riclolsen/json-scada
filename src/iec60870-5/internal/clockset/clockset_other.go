//go:build !windows && !linux

/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clockset

import (
	"errors"
	"time"
)

func setSystem(time.Time) error { return errors.ErrUnsupported }

func otherSource() string { return "" }
