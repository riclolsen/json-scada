'use strict'

/*
 * EXPERIMENTAL consumer of the sourceDataQueue collection (port of the
 * polling consumer of ../cs_data_processor-go/sourcequeue.go, change both
 * together).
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
 * Drivers in queue mode (JS_IEC104_SOURCE_DATA_QUEUE) insert their values
 * into sourceDataQueue ({ timeTag, pointKey, sourceDataUpdate }) instead of
 * updating realtimeData. This consumer polls it on timeTag (its TTL index),
 * re-reading a
 * window of QUEUE_POLL_LAG_MS to catch values committed late, resolves the
 * point documents of each batch with one _id $in query and hands each value
 * to the change handler as an update event, in acquisition order. A value
 * older than the watermark of the previous polls (committed late, so handed
 * over after newer values) is counted as queueLate; one committed later than
 * the whole window is not seen at all.
 *
 * The point document read may not reflect the processor's own last update of
 * the point yet (still pending or in flight), so the last $set emitted for
 * the point is overlaid on it when the document's timeTag is older.
 */

const { idKey } = require('./rtcoalesce')

const SourceDataQueueCollectionName = 'sourceDataQueue'

// how long a recorded $set may be ahead of the stored document. Writes land
// in far less; past it the document is taken as it is (e.g. replaced or
// restored by another program, with a lower updatesCnt)
const OverlayMaxAgeMs = 60000

// a BSON Double (or other wrapped number) as the plain number a document
// read from MongoDB carries
function plain(v) {
  if (v !== null && typeof v === 'object' && v._bsontype === 'Double')
    return v.valueOf()
  return v
}

// last realtimeData $set emitted for each point
class PointOverlay {
  constructor() {
    this.m = new Map()
  }

  // set: the update object queued for realtimeData (_id, fields, $addToSet),
  // stored over the earlier ones: a field only an earlier update set (e.g.
  // historianLastValue) stays in the overlay
  record(id, timeTag, set) {
    const k = idKey(id)
    const fields = this.m.get(k)?.fields || {}
    for (const f of Object.keys(set)) {
      if (f === '_id' || f === '$addToSet') continue
      fields[f] = plain(set[f])
    }
    this.m.set(k, {
      timeTagMs: timeTag instanceof Date ? timeTag.getTime() : 0,
      at: Date.now(),
      fields,
    })
  }

  // the point document with the pending $set merged in, when the document
  // does not reflect it yet; returns whether it was overlaid
  apply(doc) {
    const e = this.m.get(idKey(doc._id))
    if (!e || Date.now() - e.at > OverlayMaxAgeMs) return false
    // updatesCnt: only the processor increments it, once per update, so it
    // tells exactly whether the stored document has the update (time tags of
    // two updates can fall in the same millisecond)
    const cnt = plain(doc.updatesCnt)
    const ecnt = e.fields.updatesCnt
    if (Number.isFinite(cnt) && Number.isFinite(ecnt)) {
      if (cnt >= ecnt) return false // our write (or a newer one) is already there
    } else if (
      doc.timeTag instanceof Date &&
      doc.timeTag.getTime() >= e.timeTagMs
    )
      return false
    for (const k of Object.keys(e.fields)) doc[k] = e.fields[k]
    return true
  }

  // forgets every entry: the collection was replaced, what was written to
  // the old one says nothing about its documents
  clear() {
    this.m.clear()
  }
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

// acquisition order: time tag, then the driver's ObjectId (its counter grows
// with every value of one driver process)
function compareQueued(a, b) {
  const d = a.timeTag.getTime() - b.timeTag.getTime()
  if (d !== 0) return d
  const x = a._id.toHexString()
  const y = b._id.toHexString()
  return x < y ? -1 : x > y ? 1 : 0
}

/**
 * Polls sourceDataQueue until the process ends.
 * @param {object} o
 * @param {Function} o.connect async () => MongoClient, a dedicated client
 * @param {string} o.dbName database name
 * @param {string} o.rtCollectionName realtimeData collection name
 * @param {Function} o.getHandler () => change handler, or null while the
 *   main connection is not ready
 * @param {PointOverlay} o.overlay
 * @param {number} o.pollMs poll period
 * @param {number} o.lagMs re-read window
 * @param {number} o.batchSize values per point lookup
 * @param {object} o.Metrics @param {object} o.Counter @param {object} o.Stage
 * @param {object} o.Log
 */
async function runSourceQueuePoller(o) {
  const { Metrics, Counter, Stage, Log } = o
  // like a change stream: values queued before reading started are skipped;
  // polling starts before the queue exists, so a new queue is read whole
  let wm = new Date()
  const seen = new Map() // ObjectId hex -> timeTag ms, inside the window
  for (;;) {
    let client = null
    try {
      client = await o.connect()
      const db = client.db(o.dbName)
      // the driver creates it
      while (
        (await db
          .listCollections({ name: SourceDataQueueCollectionName })
          .toArray()).length === 0
      )
        await sleep(2000)
      const q = db.collection(SourceDataQueueCollectionName)
      const rt = db.collection(o.rtCollectionName)
      Log.log(
        `Source queue - Polling ${SourceDataQueueCollectionName} every ${o.pollMs}ms, window ${o.lagMs}ms`
      )
      for (;;) {
        const start = Date.now()
        const handler = o.getHandler()
        if (handler) {
          const from = new Date(wm.getTime() - o.lagMs)
          const docs = await q.find({ timeTag: { $gt: from } }).toArray()
          const rows = []
          for (const d of docs) {
            if (!d._id || typeof d._id.toHexString !== 'function') continue
            const k = d._id.toHexString()
            if (seen.has(k)) continue
            if (!(d.timeTag instanceof Date) || !isQueueEntry(d)) continue
            seen.set(k, d.timeTag.getTime())
            rows.push(d)
          }
          rows.sort(compareQueued)
          const prevWm = wm
          for (const r of rows) {
            Metrics.inc(Counter.ChangesReceived)
            if (r.timeTag < prevWm) Metrics.inc(Counter.QueueLate)
            if (r.timeTag > wm) wm = r.timeTag
          }
          const so = { ...o, waitForHandler: true }
          for (let i = 0; i < rows.length; i += o.batchSize)
            await submitQueued(so, rt, rows.slice(i, i + o.batchSize))

          const cutoff = wm.getTime() - 2 * o.lagMs
          for (const [k, tt] of seen) if (tt < cutoff) seen.delete(k)
        }
        const d = o.pollMs - (Date.now() - start)
        if (d > 0) await sleep(d)
      }
    } catch (err) {
      Metrics.inc(Counter.Errors)
      Log.log('Source queue - Error polling! ' + (err?.message || err))
    }
    if (client) client.close().catch(() => {})
    await sleep(2000)
  }
}

// a queue document with a point key and a source update document (as Go's
// queueItemFrom)
function isQueueEntry(d) {
  const sdu = d?.sourceDataUpdate
  return (
    d?.pointKey !== undefined &&
    d.pointKey !== null &&
    sdu !== null &&
    typeof sdu === 'object' &&
    !Array.isArray(sdu)
  )
}

// resolves the point documents of a batch with one $in query and hands the
// values, in order, to the change handler. A failed lookup is retried: the
// values are already taken from the queue (or the change stream moves past
// them), so giving up would lose them. With o.waitForHandler (polling) it
// waits while the main connection is not ready; otherwise (batch lookup mode,
// whose stream is reopened from the last handled batch) it stops and returns
// false.
async function submitQueued(o, rt, batch) {
  const { Metrics, Counter, Stage } = o
  if (batch.length === 0) return true
  const start = process.hrtime.bigint()
  const ids = new Map()
  for (const r of batch) ids.set(idKey(r.pointKey), r.pointKey)
  let docs
  for (;;) {
    try {
      docs = new Map()
      for (const d of await rt.find({ _id: { $in: [...ids.values()] } }).toArray())
        docs.set(idKey(d._id), d)
      break
    } catch (err) {
      if (!o.waitForHandler && !o.getHandler()) return false
      Metrics.inc(Counter.Errors)
      o.Log?.log('Source queue - Error on lookup! ' + (err?.message || err))
      await sleep(1000)
    }
  }
  Metrics.stage(Stage.QueueLookup).observeSince(start)
  for (const r of batch) {
    const fd = docs.get(idKey(r.pointKey))
    if (!fd) {
      Metrics.inc(Counter.QueueUnknownPoint)
      continue
    }
    if (!('value' in fd)) continue // as the fullDocument.value filter of the change stream
    while (o.alarmWriter?.space) await o.alarmWriter.space
    let handler = o.getHandler()
    while (!handler && o.waitForHandler) {
      await sleep(100)
      handler = o.getHandler()
    }
    if (!handler) return false
    // each value gets its own copy of the stored document, with the point's
    // pending update overlaid (values of one point share the stored one)
    const doc = { ...fd }
    if (o.overlay.apply(doc)) Metrics.inc(Counter.QueueOverlays)
    handler(
      {
        operationType: 'update',
        fullDocument: doc,
        updateDescription: {
          updatedFields: { sourceDataUpdate: r.sourceDataUpdate },
        },
      },
      true
    )
    o.onHandled?.(r)
  }
  return true
}

// the point key and source update of a realtimeData change event of the
// batch lookup mode (no fullDocument), or null for other events
function lookupItemFrom(ev) {
  const id = ev?.documentKey?._id
  const sdu = ev?.updateDescription?.updatedFields?.sourceDataUpdate
  if (id === undefined || !sdu || typeof sdu !== 'object') return null
  return { pointKey: id, sourceDataUpdate: sdu }
}

module.exports = {
  submitQueued,
  lookupItemFrom,
  SourceDataQueueCollectionName,
  PointOverlay,
  runSourceQueuePoller,
  compareQueued,
  isQueueEntry,
}
