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

const iso = (ms) => new Date(ms).toISOString()

function member(attr, current) {
  const out = { value: current.value }
  if (attr.unit) out.unit = attr.unit
  out.quality = current.quality
  out.timestamp = current.time === null ? null : iso(current.time)
  if (current.fromServer) out.timestampSource = 'server'
  return out
}

// telemetry, state and kpis: all the attributes of the category, so that a
// retained message is always complete.
function categoryPayload(asset, category, values, now) {
  const members = {}
  let newest = null
  for (const attr of asset.attrs) {
    if (attr.category !== category) continue
    const current = values[attr.name]
    if (current.time !== null && (newest === null || current.time > newest))
      newest = current.time
    members[attr.name] = member(attr, current)
  }
  return { timestamp: iso(newest ?? now), ...members }
}

function alarmPayload(attr, current, point, now) {
  const m = member(attr, current)
  const out = {
    timestamp: m.timestamp ?? iso(now),
    attribute: attr.name,
    active: point.alarmed === true,
  }
  if (Number.isFinite(point.priority)) out.priority = point.priority
  const description = point.description || attr.description
  if (description) out.description = description
  out.value = m.value
  if (m.unit) out.unit = m.unit
  out.quality = m.quality
  if (m.timestampSource) out.timestampSource = m.timestampSource
  return out
}

function metaPayload(asset, publisherId) {
  const attributes = {}
  for (const a of asset.attrs) {
    attributes[a.name] = { category: a.category }
    if (a.unit) attributes[a.name].unit = a.unit
    if (a.description) attributes[a.name].description = a.description
  }
  const out = {
    model: asset.model.name,
    modelVersion: asset.model.version,
    assetId: asset.assetId,
  }
  if (asset.parent) out.parent = asset.parent
  if (asset.description) out.description = asset.description
  return {
    ...out,
    properties: asset.properties,
    attributes,
    publisher: publisherId,
  }
}

module.exports = { categoryPayload, alarmPayload, metaPayload }
