'use strict'

/*
 * Batched application of replicated point records (live updates and
 * integrity snapshots) for mongowr.
 *
 * {json:scada} - Copyright (c) 2020-2024 - Ricardo L. Olsen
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

const MAX_SEGMENT = 1000
const WRITE_PARTS = 4 // concurrent bulk writes for the independent points of a batch

// Unordered bulk write split into WRITE_PARTS concurrent parts (a single bulk
// write runs serially on one connection). Waits for every part, then throws
// the first error, so a caller retrying one by one never races a part.
async function parallelBulkWrite(collection, operations, options) {
  const size = Math.ceil(operations.length / WRITE_PARTS)
  const parts = []
  for (let i = 0; i < operations.length; i += size) parts.push(operations.slice(i, i + size))
  const results = await Promise.allSettled(parts.map((part) =>
    collection.bulkWrite(part, { ...options, ordered: false })))
  const failure = results.find((result) => result.status === 'rejected')
  if (failure) throw failure.reason
}

// a plain (non-upsert) point update group
function isPlainUpdate(group) {
  const change = group.revision && group.operations.length === 1 && group.operations[0].updateOne
  return !!change && !change.upsert
}

// Removes the update groups whose effect a later group of the same batch
// fully replaces: a plain update immediately followed (for that point) by a
// plain update with a higher revision that sets every field it sets. Applied
// one by one, the later update overwrites all those fields whenever it
// applies, and when it does not apply, the earlier one could not either.
function coalesceGroups(groups) {
  const lastIndex = new Map() // sourceId -> index of its previous group
  const drop = new Set()
  groups.forEach((group, index) => {
    if (!group.revision) return
    const previousIndex = lastIndex.get(group.sourceId)
    lastIndex.set(group.sourceId, index)
    if (previousIndex === undefined) return
    const previous = groups[previousIndex]
    if (!isPlainUpdate(previous) || !isPlainUpdate(group) || !(group.revision > previous.revision))
      return
    const laterKeys = group.operations[0].updateOne.update.$set
    const earlierKeys = previous.operations[0].updateOne.update.$set
    if (Object.keys(earlierKeys).every((key) => Object.hasOwn(laterKeys, key))) drop.add(previousIndex)
  })
  return drop.size ? groups.filter((_, index) => !drop.has(index)) : groups
}

const tagOf = (change) => change.filter?.$or?.[1]?.tag

// A point record that can join a batch: an update or integrity upsert with a
// revision. Revisioned deletions keep the one-by-one path.
function isBatchable(group) {
  return !!(group.revision && group.operations.length === 1 && group.operations[0].updateOne)
}

// Keys of the points a group writes (by source id and by tag, since a filter
// may name either), so that a batch never holds two groups of one point.
function pointKeys(group) {
  if (group.securityEvent) return []
  const keys = []
  for (const operation of group.operations) {
    const filter = (operation.updateOne ?? operation.deleteOne)?.filter ?? {}
    const sid = filter.replicatedSourceId ?? filter.$or?.[0]?.replicatedSourceId
    const tag = filter.tag ?? filter.$or?.[1]?.tag
    if (sid !== undefined) keys.push('id:' + sid)
    if (tag !== undefined) keys.push('tag:' + tag)
  }
  if (group.revision) keys.push('id:' + group.sourceId)
  return keys
}

// Number of leading groups from start that form one batch, up to
// MAX_SEGMENT: batchable point records plus the groups without a revision
// (historical values, security events), with no point written twice. Order
// only matters per point, and each point appears once.
function segmentLength(groups, start) {
  const seen = new Set()
  let index = start
  while (index < groups.length && index - start < MAX_SEGMENT) {
    const group = groups[index]
    if (group.revision && !isBatchable(group)) break
    const keys = pointKeys(group)
    if (keys.some((key) => seen.has(key))) break
    for (const key of keys) seen.add(key)
    index++
  }
  return index - start
}

// Writes the groups without a revision of a segment (historical values,
// security events): one ordered bulk write per collection. Both kinds are
// idempotent ($set of the historical value, insert-only upsert of the event),
// so on an error the caller applies them again one by one.
async function applyOthersBatch(realtime, secEvents, groups, active, durable) {
  const points = groups.filter((group) => !group.securityEvent).flatMap((group) => group.operations)
  const events = groups.filter((group) => group.securityEvent).flatMap((group) => group.operations)
  if (points.length && active()) await realtime.bulkWrite(points, { ...durable, ordered: true })
  if (events.length && active()) await secEvents.bulkWrite(events, { ...durable, ordered: true })
  return active()
}

// Applies a segment of batchable groups of distinct points with one point
// lookup, one revision $max, one revision read and one realtimeData bulk
// write. Returns the groups that need the one-by-one path: a point that does
// not exist yet for an update (deferred value), a pending deferred value, an
// ambiguous tag adoption. Every step is idempotent, so on an error the caller
// can apply the whole segment again one by one.
async function applyPointsBatch(realtime, revisions, groups, active, durable) {
  const fallback = []
  const sids = groups.map((group) => group.sourceId)
  const tags = [...new Set(groups.map((group) => tagOf(group.operations[0].updateOne)).filter(Boolean))]
  const points = await realtime.find(
    { $or: [
      { replicatedSourceId: { $in: sids } },
      { tag: { $in: tags }, replicatedSourceId: { $exists: false } },
    ] },
    { projection: { replicationRevision: 1, replicatedSourceId: 1, tag: 1 }, timeoutMS: 5000 }
  ).toArray()
  if (!active()) return null
  const bySid = new Map()
  const byTag = new Map()
  for (const point of points) {
    if (point.replicatedSourceId !== undefined && point.replicatedSourceId !== null)
      bySid.set(point.replicatedSourceId, point)
    else byTag.set(point.tag, point)
  }
  const tagClaims = new Map()
  for (const group of groups) {
    const tag = tagOf(group.operations[0].updateOne)
    if (!bySid.has(group.sourceId) && byTag.has(tag)) tagClaims.set(tag, (tagClaims.get(tag) ?? 0) + 1)
  }

  const ready = []
  for (const group of groups) {
    const change = group.operations[0].updateOne
    const tag = tagOf(change)
    const point = bySid.get(group.sourceId) ?? byTag.get(tag)
    if ((!bySid.has(group.sourceId) && tagClaims.get(tag) > 1) || (!change.upsert && !point)) {
      fallback.push(group)
      continue
    }
    ready.push({ group, change, point })
  }
  if (!ready.length) return fallback

  await parallelBulkWrite(revisions, ready.map(({ group }) => ({
    updateOne: { filter: { _id: group.sourceId }, update: { $max: { revision: group.revision } }, upsert: true },
  })), durable)
  if (!active()) return null
  const states = new Map((await revisions.find(
    { _id: { $in: ready.map(({ group }) => group.sourceId) } }, { timeoutMS: 5000 }
  ).toArray()).map((state) => [state._id, state]))
  if (!active()) return null

  const writes = []
  for (const { group, change, point } of ready) {
    const state = states.get(group.sourceId)
    if (!state || state.deferred) {
      fallback.push(group) // the one-by-one path owns deferred values
      continue
    }
    if (state.revision !== group.revision) continue // superseded
    if (point?.replicationRevision && point.replicationRevision >= group.revision) continue
    writes.push({
      updateOne: {
        filter: { $and: [point ? { _id: point._id } : change.filter, {
          $or: [
            { replicationRevision: { $exists: false } },
            { replicationRevision: { $lt: group.revision } },
          ],
        }] },
        update: { ...change.update, $set: { ...change.update.$set, replicationRevision: group.revision } },
        upsert: !!change.upsert && !point,
      },
    })
  }
  if (writes.length && active()) await parallelBulkWrite(realtime, writes, durable)
  return active() ? fallback : null
}

module.exports = { coalesceGroups, segmentLength, applyPointsBatch, applyOthersBatch, parallelBulkWrite, MAX_SEGMENT }
