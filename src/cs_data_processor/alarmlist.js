'use strict'

/*
 * Alarm list (alarmsData collection): one document per alarm occurrence.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 *
 * Port of ../cs_data_processor-go/alarmlist.go: change both together and
 * keep alarmlist.test.js and alarmlist_test.go with the same expected values.
 * Contract in docs/schema.md (alarmsData).
 *
 * An alarm is "active" while its condition lasts (analog out of the range
 * that raised it, digital in its alarm state) and "unacknowledged" (ack 0)
 * until an operator acknowledges it; server_realtime_auth acknowledges.
 * A new condition of a point (range or state change) makes its earlier
 * active alarms inactive, then the new alarm (if any) is inserted, in this
 * order, through one ordered queue so the alarms of a point never swap.
 */

const { Double, ObjectId } = require('mongodb')
const { setTimeout: sleep } = require('node:timers/promises')
const Queue = require('queue-fifo')
const { idKey } = require('./rtcoalesce')
const { M, Counter } = require('./metrics')
const Log = require('./simple-logger')

const MaxPending = 20000 // alarm writes waiting for the database

// A digital alarm is active while the value is in the alarm state
// (alarmState 0 or 1); other alarm states alarm on any change, never active.
function digitalAlarmActive(alarmState, value) {
  if (alarmState === 0 || alarmState === 1) return value === alarmState
  return false
}

// the alarm text of a digital point: its event text, else the value text
function digitalAlarmText(fd, value, valueString) {
  const t = value !== 0 ? fd?.eventTextTrue : fd?.eventTextFalse
  return typeof t === 'string' && t.trim() !== '' ? t : valueString
}

// alarmsData document of a new alarm
function alarmDocument(fd, a) {
  const doc = {
    tag: fd.tag,
    pointKey: fd._id,
    group1: fd.group1,
    group2: fd.group2,
    description: fd.description,
    type: fd.type,
    priority: fd.priority,
    value: new Double(a.value),
    valueString: a.valueString,
    alarmText: a.alarmText,
    timeTag: a.timeTag,
    timeTagAtSource: a.timeTagAtSource ?? null,
    timeTagAtSourceOk: a.timeTagAtSourceOk ?? null,
    active: a.active,
    ack: 0,
    timeTagAck: null,
    ackUser: null,
    timeTagNormal: a.active ? null : a.timeTag,
  }
  if (fd.type === 'analog') doc.alarmRange = new Double(a.alarmRange)
  return doc
}

// bulk write operations: deactivate the earlier active alarms of the point,
// then insert the new alarm (doc may be null)
function alarmOps(pointKey, deactivate, doc, now) {
  const ops = []
  // Reuse this identity after a lost reply. A retry must neither end its
  // own occurrence nor overwrite an operator's acknowledgement.
  const id = doc ? new ObjectId() : null
  if (deactivate)
    ops.push({
      updateMany: {
        filter: { pointKey, active: true, ...(id && { _id: { $ne: id } }) },
        update: { $set: { active: false, timeTagNormal: now } },
      },
    })
  if (doc)
    ops.push({
      updateOne: {
        filter: { _id: id },
        update: { $setOnInsert: doc },
        upsert: true,
      },
    })
  return ops
}

// One ordered writer. Readers wait for space before admitting more changes.
class AlarmWriter {
  constructor(getCollection, maxPending = MaxPending) {
    this.getCollection = getCollection
    this.maxPending = maxPending
    this.queue = new Queue()
    this.flushing = null
    this.space = null
  }

  get pending() {
    return this.queue.size()
  }

  write(pointKey, deactivate, doc, now) {
    if (!deactivate && !doc) return
    this.queue.enqueue({ key: idKey(pointKey), ops: alarmOps(pointKey, deactivate, doc, now) })
    if (this.pending >= this.maxPending && !this.space)
      this.space = new Promise((resolve) => { this.resume = resolve })
    if (!this.flushing) this.flushing = this.flush()
  }

  async flush() {
    while (this.pending) {
      // A replay of an earlier change must not deactivate a later alarm.
      const seen = new Set()
      const batch = []
      while (this.pending && seen.size < 500) {
        const { key, ops } = this.queue.peek()
        if (seen.has(key)) break
        seen.add(key)
        batch.push(...ops)
        this.queue.dequeue()
      }
      if (this.space && this.pending < this.maxPending) {
        this.resume()
        this.space = this.resume = null
      }
      for (let delay = 100; ; delay = Math.min(delay * 2, 5000)) {
        try {
          const coll = this.getCollection()
          if (!coll) throw new Error('database disconnected')
          const options = { ordered: true }
          if (coll.writeConcern?.w === 0) options.writeConcern = { w: 1 }
          await coll.bulkWrite(batch, options)
          break
        } catch (err) {
          M.inc(Counter.Errors)
          Log.log('Alarm list - retrying ' + seen.size + ' changes in ' + delay + 'ms: ' + err, Log.levelMin)
          await sleep(delay)
        }
      }
    }
    this.flushing = null
  }
}

module.exports = {
  digitalAlarmActive,
  digitalAlarmText,
  alarmDocument,
  alarmOps,
  AlarmWriter,
}
