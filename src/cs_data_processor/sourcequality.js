'use strict'

/*
 * Quality of a point as its source sent it, kept in realtimeData for the
 * protocol servers (port of ../cs_data_processor-go/sourcequality.go, change
 * both together).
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
 *
 * realtimeData.invalid is a summary: it is true for an invalid, not topical,
 * overflowed or transient value and for a lost link. A server that forwards
 * the point to another control centre needs to know which one it was, and
 * the four states of a double point, which value and transient cannot tell
 * apart.
 */

/**
 * The source quality of an update.
 * @param {object} fullDocument the point
 * @param {object} sdu its new sourceDataUpdate
 * @param {boolean} valueOk false when the update has no usable value
 * @returns {{invalidAtSource: boolean, notTopicalAtSource: boolean,
 *   substitutedAtSource: boolean, blockedAtSource: boolean,
 *   doublePointState: number|null}} doublePointState: 0 intermediate, 1 off,
 *   2 on, 3 faulty, in the sense of the point's value (kconv1 = -1 swaps off
 *   and on); null when the source did not send a double point
 */
function sourceQuality(fullDocument, sdu, valueOk) {
  return {
    invalidAtSource: sdu.invalidAtSource === true || !valueOk,
    notTopicalAtSource: sdu.notTopicalAtSource === true,
    substitutedAtSource: sdu.substitutedAtSource === true,
    blockedAtSource: sdu.blockedAtSource === true,
    doublePointState: doublePointState(fullDocument, sdu),
  }
}

function doublePointState(fullDocument, sdu) {
  if (fullDocument.type !== 'digital') return null
  let state = null
  if (typeof sdu.doublePointAtSource === 'number')
    // a driver whose valueAtSource is already 0/1 (DNP3, IEC 61850)
    state = sdu.doublePointAtSource
  else if (
    typeof sdu.asduAtSource === 'string' &&
    sdu.asduAtSource.startsWith('M_DP_') &&
    typeof sdu.valueAtSource === 'number'
  )
    // IEC 60870-5: valueAtSource is the state
    state = sdu.valueAtSource
  if (![0, 1, 2, 3].includes(state)) return null
  if (fullDocument.kconv1 === -1 && (state === 1 || state === 2))
    state = 3 - state
  return state
}

/**
 * Whether the source quality differs from the one stored in the point. A
 * point written before these fields existed counts as good, and its double
 * point state is written with its next change.
 */
function sourceQualityChanged(fullDocument, q) {
  for (const f of [
    'invalidAtSource',
    'notTopicalAtSource',
    'substitutedAtSource',
    'blockedAtSource',
  ])
    if (q[f] !== (fullDocument[f] === true)) return true
  const old = fullDocument.doublePointState ?? null
  return old !== null && q.doublePointState !== old
}

/**
 * The fields to write in the point. doublePointState is left out of a point
 * that never had one.
 * @param {Function} toDouble wraps a number as a BSON double
 */
function sourceQualityFields(fullDocument, q, toDouble) {
  const { doublePointState: state, ...fields } = q
  if (state !== null) fields.doublePointState = toDouble(state)
  else if ((fullDocument.doublePointState ?? null) !== null)
    fields.doublePointState = null
  return fields
}

module.exports = { sourceQuality, sourceQualityChanged, sourceQualityFields }
