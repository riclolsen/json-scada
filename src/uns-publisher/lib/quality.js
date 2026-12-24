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

// Value, quality and time of each published attribute of an asset.
//
// Good:      the realtime view returns a value
// Uncertain: valid, but older than its age limit: last known value
// Bad:       invalid, unknown tag, or no number: null

const RANK = { Good: 0, Uncertain: 1, Bad: 2 }

const finite = (v) => typeof v === 'number' && Number.isFinite(v)

// `row` is the asset's row of the realtime view, `points` the bound points by
// tag and `now` the database time (ms) of both. Without a row (PostgreSQL is
// not reachable), `previous` attributes are kept until their age limit.
function evaluateAsset(asset, points, now, row, previous) {
  const inputs = new Map()
  let nextCheck = Infinity // when a value expires, or a future one starts to count

  for (const { attr, tag } of asset.inputs) {
    const p = points.get(tag)
    if (!p || p.invalid !== false || !finite(p.value)) {
      inputs.set(attr.name, {
        quality: 'Bad',
        value: null,
        ...timeOf(p),
      })
      continue
    }
    const expires = p.time + attr.maxAgeMs
    const fresh = p.time <= now && expires >= now
    if (fresh) nextCheck = Math.min(nextCheck, expires + 2)
    else if (p.time > now) nextCheck = Math.min(nextCheck, p.time + 2)
    inputs.set(attr.name, {
      quality: fresh ? 'Good' : 'Uncertain',
      value: p.value * attr.scale + attr.offset,
      ...timeOf(p),
    })
  }

  const attrs = {}
  for (const attr of asset.attrs) {
    if (!attr.derived) {
      const input = inputs.get(attr.name)
      const viewValue = row?.[attr.name]
      // the view's own result, unless it has none
      attrs[attr.name] =
        input.quality === 'Good' && finite(viewValue) ?
          { ...input, value: viewValue }
        : input
      continue
    }
    const used = attr.deps.map((d) => inputs.get(d))
    let quality = 'Good'
    let newest = null
    let isEvent = false
    for (const i of used) {
      if (RANK[i.quality] > RANK[quality]) quality = i.quality
      if (i.time !== null && (newest === null || i.time > newest.time)) newest = i
      isEvent ||= i.isEvent
    }
    const value = row ? row[attr.name] : previous?.[attr.name]?.value
    const known = quality === 'Good' && finite(value)
    attrs[attr.name] = {
      // good inputs without a result (division by zero): there is no number
      quality: quality === 'Good' && !known ? 'Bad' : quality,
      value: known ? value : null,
      time: newest?.time ?? null,
      fromServer: newest?.fromServer ?? false,
      isEvent,
    }
  }
  return { attrs, nextCheck }
}

// Source time when present and marked OK, else the server time.
function timeOf(p) {
  if (!p) return { time: null, fromServer: false, isEvent: false }
  const source = p.sourceTimeOk === true ? Date.parse(p.sourceTime ?? '') : NaN
  const ok = Number.isFinite(source) && source > 0
  return {
    time: ok ? source : p.time,
    fromServer: !ok,
    isEvent: p.isEvent === true,
  }
}

module.exports = { evaluateAsset }
