/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

package clientapp

// The change to single requests of a device without sum commands. ADS does not
// tell what a device supports: it is found out by asking. The library takes the
// choice when it dials, so the session ends and the next one asks one by one.
// What was found is kept for the endpoint until the driver ends.

import (
	"errors"
	"fmt"

	"github.com/otfabric/go-ads/adscodec"
	"github.com/riclolsen/json-scada/src/go-common/jslog"
)

// errSingle ends a session to start one with single requests.
var errSingle = errors.New("changing to single requests")

// sums is what is known of the sum commands of an endpoint.
type sums struct {
	worked bool // a grouped request was answered
	none   bool // ask one by one
}

func (c *Connection) sumsOf(e Endpoint) sums {
	c.sumMu.Lock()
	defer c.sumMu.Unlock()
	return c.sums[e]
}

func (c *Connection) setSums(e Endpoint, f func(*sums)) {
	c.sumMu.Lock()
	defer c.sumMu.Unlock()
	s := c.sums[e]
	f(&s)
	c.sums[e] = s
}

// grouped notes that the device answered a grouped request.
func (r *runtime) grouped() {
	if !r.s.single {
		r.c.setSums(r.s.e, func(s *sums) { s.worked = true })
	}
}

// groupError is the failure of a grouped request. A device without the command
// answers with a code of its own choice, or not at all. Silence is taken as
// that only from a device that never answered a grouped request: on another it
// is a fault of the link.
func (r *runtime) groupError(what string, err error) error {
	if !r.s.single {
		switch returnCode(err) {
		case adscodec.CodeDeviceError, adscodec.CodeServiceNotSupported, adscodec.CodeInvalidIndexGroup:
			return r.changeToSingle(what, err)
		}
		if isTimeout(err) && !r.c.sumsOf(r.s.e).worked {
			return r.changeToSingle(what, err)
		}
	}
	return fmt.Errorf("%s: %w", what, err)
}

func (r *runtime) changeToSingle(what string, err error) error {
	r.c.setSums(r.s.e, func(s *sums) { s.none = true })
	jslog.Log(jslog.LevelBasic, "%s: %s: no grouped request at %s (%v): one request for each variable from now on",
		r.c.Cfg.Name, what, r.s.e, err)
	// not wrapped: the code of the refusal must not be taken for another
	return fmt.Errorf("%w: %s: %v", errSingle, what, err)
}
