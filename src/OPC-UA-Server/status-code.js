/*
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

'use strict'

const { StatusCodes } = require('node-opcua')

// The OPC UA status of a realtimeData point. Of a value substituted by the
// operator the source's flags say nothing. A frozen analog stays Good: the
// flag is set on any value that does not change for a while.
function statusCodeOf(point) {
  const substituted = !!point.substituted
  const blocked = !substituted && !!point.blockedAtSource
  const notTopical = !substituted && !!point.notTopicalAtSource
  if (point.invalid) {
    // blocked: scan off, or blocked at the source
    if (blocked) return StatusCodes.BadOutOfService
    if (notTopical) return StatusCodes.BadNoCommunication
    return StatusCodes.Bad
  }
  if (substituted || point.substitutedAtSource)
    return StatusCodes.GoodLocalOverride
  if (point.overflow) return StatusCodes.UncertainEngineeringUnitsExceeded
  if (point.transient) return StatusCodes.Uncertain
  if (blocked || notTopical) return StatusCodes.UncertainLastUsableValue
  return StatusCodes.Good
}

module.exports = { statusCodeOf }
