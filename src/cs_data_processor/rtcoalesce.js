'use strict'

/*
 * Latest-value coalescing of realtimeData updates (port of
 * ../cs_data_processor-go/rtcoalesce.go, change both together).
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
 * realtimeData holds the latest state of each point, so an update still
 * waiting to be written absorbs the next update of the same point: newer
 * fields replace older ones (fields only the older one set are kept) and
 * $addToSet documents accumulate. One pending update per point: memory is
 * bounded by the number of points, not by the update rate. SOE, alarms and
 * the historian still get every value.
 *
 * An update is a plain object: _id, the fields to $set, an optional
 * $addToSet document, and symbol keys (latency timestamps, never sent).
 */

// $addToSet documents of updates coalesced into this one
const MORE_ADDS = Symbol('moreAdds')

// pending key of a point _id (numbers, strings and ObjectIds)
function idKey(id) {
  if (id === null || id === undefined) return String(id)
  if (typeof id === 'object' && typeof id.toHexString === 'function')
    return 'o:' + id.toHexString()
  return typeof id + ':' + String(id)
}

// applies the newer update src over dst; the symbol keys in newestKeys are
// taken from src (e.g. the source time, latency is measured for the value
// actually written), the other symbol keys of dst are kept (e.g. the
// enqueue time, the linger the point really waited)
function mergeRt(dst, src, newestKeys = []) {
  for (const k of Object.keys(src)) {
    if (k === '_id' || k === '$addToSet') continue
    dst[k] = src[k] // an existing key keeps its position, a new one is appended
  }
  const adds = dst[MORE_ADDS] || []
  if (src.$addToSet !== undefined) adds.push(src.$addToSet)
  if (src[MORE_ADDS]) adds.push(...src[MORE_ADDS])
  if (adds.length) dst[MORE_ADDS] = adds
  for (const s of newestKeys) {
    if (src[s] !== undefined) dst[s] = src[s]
    else delete dst[s]
  }
}

// $addToSet documents of an update, in arrival order
function addToSetDocs(upd) {
  const adds = []
  if (upd.$addToSet !== undefined) adds.push(upd.$addToSet)
  if (upd[MORE_ADDS]) adds.push(...upd[MORE_ADDS])
  return adds
}

class RtPending {
  constructor(newestKeys = []) {
    this.m = new Map() // insertion order = arrival of the first pending update
    this.newestKeys = newestKeys
  }

  get size() {
    return this.m.size
  }

  // adds an update; true when it was merged into a pending one
  put(upd) {
    const k = idKey(upd._id)
    const cur = this.m.get(k)
    if (cur) {
      mergeRt(cur, upd, this.newestKeys)
      return true
    }
    this.m.set(k, upd)
    return false
  }

  // removes and returns every pending update, oldest first
  takeAll() {
    const batch = [...this.m.values()]
    this.m.clear()
    return batch
  }

  // returns a batch whose write failed, under any newer pending update
  putBack(batch) {
    const newer = this.m
    this.m = new Map()
    for (const upd of batch) {
      const k = idKey(upd._id)
      const n = newer.get(k)
      if (n) {
        mergeRt(upd, n, this.newestKeys)
        newer.delete(k)
      }
      this.m.set(k, upd)
    }
    for (const [k, upd] of newer) this.m.set(k, upd)
  }
}

module.exports = { RtPending, mergeRt, addToSetDocs, idKey, MORE_ADDS }
