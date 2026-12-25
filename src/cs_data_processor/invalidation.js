'use strict'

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

// Invalidation of points that stopped being updated: marks them in
// realtimeData and queues the same change for the PostgreSQL realtime_data
// table, whose rows are otherwise written only when a value is processed.
// Ported to ../cs_data_processor-go/invalidation.go: change both together.

const CHUNK = 5000 // points per update and SQL statement

const tagsOf = (points) =>
  points.map((p) => p.tag).filter((t) => typeof t === 'string' && t !== '')

// Marks invalid the points matching `filter` and queues an entry
// { tags, before } per chunk of points actually marked. Nothing is written
// when no point matches. The filter is applied again by the update, so a
// point refreshed in the meantime stays valid.
async function invalidatePoints(collection, filter, queue) {
  const points = await collection
    .find(filter, { projection: { _id: 1 } })
    .toArray()
  for (let i = 0; i < points.length; i += CHUNK) {
    const ids = points.slice(i, i + CHUNK).map((p) => p._id)
    // rows written after this instant carry a newer value than the invalidation
    const before = new Date()
    await collection.updateMany(
      { $and: [{ _id: { $in: ids } }, filter] },
      { $set: { invalid: true } }
    )
    const done = await collection
      .find(
        { _id: { $in: ids }, invalid: true },
        { projection: { _id: 0, tag: 1 } }
      )
      .toArray()
    const tags = tagsOf(done)
    if (tags.length > 0) queue.push({ tags, before })
  }
}

// Queues every supervised point that is invalid now: run once when the node
// becomes active, for invalidations that never reached PostgreSQL.
async function queueInvalidPoints(collection, queue) {
  const before = new Date()
  const points = await collection
    .find(
      { origin: 'supervised', invalid: true },
      { projection: { _id: 0, tag: 1 } }
    )
    .toArray()
  const tags = tagsOf(points)
  for (let i = 0; i < tags.length; i += CHUNK)
    queue.push({ tags: tags.slice(i, i + CHUNK), before })
}

// Statement for one queue entry. time_tag is kept (it is the time of the last
// value) and protects the rows written after the invalidation.
function invalidationSql({ tags, before }) {
  return (
    "UPDATE realtime_data SET json_data = jsonb_set(json_data, '{invalid}', 'true')\n" +
    'WHERE tag IN (' +
    tags.map((t) => "'" + t.replaceAll("'", "''") + "'").join(',') +
    ")\n  AND time_tag <= '" +
    before.toISOString() +
    "'\n  AND jsonb_typeof(json_data) = 'object'" +
    "\n  AND json_data->'invalid' IS DISTINCT FROM 'true'::jsonb;\n"
  )
}

module.exports = { invalidatePoints, queueInvalidPoints, invalidationSql }
