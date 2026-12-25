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

// Report by exception: compares with the last published values.

function attributeChanged(attr, last, current) {
  if (!last || last.quality !== current.quality) return true
  // an event with the same state is a new event (protection trips)
  if (current.isEvent && last.time !== current.time) return true
  if (last.value === null || current.value === null)
    return last.value !== current.value
  if (attr.deadband > 0)
    // small tolerance: 10.1 - 10 is a little less than 0.1
    return (
      Math.abs(current.value - last.value) >= attr.deadband * (1 - 1e-9)
    )
  return last.value !== current.value
}

// Categories of the asset to publish.
function changedCategories(asset, last, current) {
  const changed = new Set()
  for (const attr of asset.attrs)
    if (
      !changed.has(attr.category) &&
      attributeChanged(attr, last?.[attr.name], current[attr.name])
    )
      changed.add(attr.category)
  return asset.categories.filter((c) => changed.has(c))
}

module.exports = { attributeChanged, changedCategories }
