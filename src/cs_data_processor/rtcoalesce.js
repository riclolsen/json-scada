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
 * $addToSet documents accumulate. Memory is bounded by the number of points,
 * not by the update rate. SOE, alarms and the historian still get every
 * value.
 *
 * A state change of a digital point (SEPARATE) is not merged: the protocol
 * servers must see each state, so it waits behind the pending update of the
 * point, up to MAX_STATES of them. A batch takes at most one update per
 * point.
 *
 * An update is a plain object: _id, the fields to $set, an optional
 * $addToSet document, and symbol keys (never sent).
 */

// $addToSet documents of updates coalesced into this one
const MORE_ADDS = Symbol('moreAdds')
// marks a state change of a digital point: not merged into the pending update
const SEPARATE = Symbol('separate')
// bound of the pending updates of one point (a chattering input under
// overload); further states are merged into the last one
const MAX_STATES = 32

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
    // pending updates of each point, oldest first; insertion order = arrival
    // of the first pending update
    this.m = new Map()
    this.newestKeys = newestKeys
  }

  // points with a pending update
  get size() {
    return this.m.size
  }

  // adds an update; true when it was merged into a pending one
  put(upd) {
    const k = idKey(upd._id)
    const chain = this.m.get(k)
    if (chain) {
      if (upd[SEPARATE] && chain.length < MAX_STATES) {
        chain.push(upd)
        return false
      }
      mergeRt(chain[chain.length - 1], upd, this.newestKeys)
      return true
    }
    this.m.set(k, [upd])
    return false
  }

  // removes and returns the oldest update of every point, oldest first
  takeAll() {
    const batch = []
    for (const [k, chain] of this.m) {
      batch.push(chain.shift())
      if (chain.length === 0) this.m.delete(k)
    }
    return batch
  }

  // returns a batch whose write failed, ahead of the newer pending updates
  putBack(batch) {
    const newer = this.m
    this.m = new Map()
    for (const upd of batch) {
      const k = idKey(upd._id)
      const chain = newer.get(k) || []
      newer.delete(k)
      if (chain.length && !chain[0][SEPARATE])
        mergeRt(upd, chain.shift(), this.newestKeys)
      this.m.set(k, [upd, ...chain])
    }
    for (const [k, chain] of newer) this.m.set(k, chain)
  }
}

module.exports = {
  RtPending,
  mergeRt,
  addToSetDocs,
  idKey,
  MORE_ADDS,
  SEPARATE,
  MAX_STATES,
}
