'use strict'

// Mirrors TestPointOverlayApply of ../cs_data_processor-go/sourcequeue_test.go.
const test = require('node:test')
const assert = require('node:assert')
const { Double, ObjectId } = require('mongodb')
const {
  PointOverlay,
  compareQueued,
  lookupItemFrom,
  isQueueEntry,
  submitQueued,
} = require('./sourcequeue')

// The overlay replaces the fields of the pending $set only while the stored
// document is older than it, keeping the field order and adding new fields.
test('overlay applies the pending update', () => {
  const t0 = new Date(Date.UTC(2026, 0, 1))
  const doc = { _id: 10, tag: 'A', value: 1, alarmed: false, timeTag: t0 }
  const o = new PointOverlay()
  assert.strictEqual(o.apply(doc), false, 'no entry: unchanged')

  const t1 = new Date(t0.getTime() + 1000)
  o.record(10, t1, {
    _id: 10,
    value: new Double(2),
    alarmed: true,
    timeTag: t1,
    updatesCnt: new Double(5),
    $addToSet: { beepGroup1List: 'G1' },
  })
  assert.strictEqual(o.apply(doc), true)
  assert.strictEqual(doc.value, 2, 'Double unwrapped to a number')
  assert.strictEqual(doc.alarmed, true)
  assert.strictEqual(doc.updatesCnt, 5, 'added field')
  assert.strictEqual(doc.tag, 'A', 'untouched field kept')
  assert.deepStrictEqual(Object.keys(doc).slice(0, 3), ['_id', 'tag', 'value'])
  assert.ok(!('$addToSet' in doc))

  // the stored document already has our write (same timeTag): no overlay
  const current = { _id: 10, value: 3, alarmed: false, timeTag: t1 }
  assert.strictEqual(o.apply(current), false)
  assert.strictEqual(current.value, 3)

  // a later update keeps the fields only an earlier pending one set
  const t2 = new Date(t1.getTime() + 1000)
  o.record(10, t2, { _id: 10, value: new Double(4), timeTag: t2 })
  assert.strictEqual(o.apply(current), true)
  assert.strictEqual(current.value, 4)
  assert.strictEqual(current.updatesCnt, 5, 'kept from the earlier update')
})

// Acquisition order: time tag, then the driver's ObjectId.
test('queued values order', () => {
  const t = new Date()
  const a = { _id: new ObjectId('000000000000000000000002'), timeTag: t }
  const b = { _id: new ObjectId('000000000000000000000001'), timeTag: t }
  const c = { _id: new ObjectId('000000000000000000000000'), timeTag: new Date(t.getTime() + 1) }
  assert.deepStrictEqual([c, a, b].sort(compareQueued), [b, a, c])
})

// The batch lookup mode takes the point key from documentKey and the source
// update from updatedFields; other events are skipped.
test('lookup item from a change event', () => {
  const it = lookupItemFrom({
    _id: { _data: 'x' },
    operationType: 'update',
    documentKey: { _id: 42 },
    updateDescription: {
      updatedFields: { sourceDataUpdate: { valueAtSource: 7 } },
    },
  })
  assert.strictEqual(it.pointKey, 42)
  assert.strictEqual(it.sourceDataUpdate.valueAtSource, 7)
  assert.strictEqual(
    lookupItemFrom({
      operationType: 'update',
      documentKey: { _id: 42 },
      updateDescription: { updatedFields: { value: 1 } },
    }),
    null
  )
})

// Two updates of a point in the same millisecond: the stored document has
// the first one, so updatesCnt (not the equal time tags) decides that the
// second is still pending.
test('overlay decides by updatesCnt', () => {
  const tt = new Date(Date.UTC(2026, 0, 1))
  const o = new PointOverlay()
  o.record(10, tt, { _id: 10, value: new Double(2), updatesCnt: new Double(6), timeTag: tt })
  const stored = { _id: 10, value: 1, updatesCnt: 5, timeTag: tt }
  assert.strictEqual(o.apply(stored), true)
  assert.strictEqual(stored.value, 2, 'the pending value')
  const written = { _id: 10, value: 3, updatesCnt: 6, timeTag: tt }
  assert.strictEqual(o.apply(written), false)
  assert.strictEqual(written.value, 3, 'update already written')
})

// Entries without a point key or a source update document are skipped, as
// Go's queueItemFrom does.
test('queue entry validation', () => {
  assert.strictEqual(isQueueEntry({ pointKey: 1, sourceDataUpdate: { valueAtSource: 1 } }), true)
  assert.strictEqual(isQueueEntry({ sourceDataUpdate: { valueAtSource: 1 } }), false)
  assert.strictEqual(isQueueEntry({ pointKey: 1 }), false)
  assert.strictEqual(isQueueEntry({ pointKey: 1, sourceDataUpdate: 5 }), false)
  assert.strictEqual(isQueueEntry({ pointKey: 1, sourceDataUpdate: [] }), false)
})

function submitOptions(handler, extra = {}) {
  const counters = {}
  return {
    counters,
    o: {
      getHandler: () => handler.current,
      overlay: new PointOverlay(),
      Metrics: { inc: (c) => (counters[c] = (counters[c] || 0) + 1), stage: () => ({ observeSince() {} }) },
      Counter: { Errors: 'errors', QueueUnknownPoint: 'unknown', QueueOverlays: 'overlays' },
      Stage: { QueueLookup: 'lookup' },
      ...extra,
    },
  }
}

// A failed point lookup is retried instead of losing the batch (Go's
// submitQueued does the same); unknown points are counted and skipped.
test('submitQueued retries a failed lookup', async () => {
  const handled = []
  const handler = { current: (ev) => handled.push(ev.updateDescription.updatedFields.sourceDataUpdate.v) }
  const { o, counters } = submitOptions(handler, { waitForHandler: true })
  let calls = 0
  const rt = {
    find: () => ({
      toArray: async () => {
        if (calls++ === 0) throw new Error('not primary')
        return [{ _id: 1, value: 0 }]
      },
    }),
  }
  const ok = await submitQueued(o, rt, [
    { pointKey: 1, sourceDataUpdate: { v: 'a' } },
    { pointKey: 2, sourceDataUpdate: { v: 'b' } },
  ])
  assert.strictEqual(ok, true)
  assert.deepStrictEqual(handled, ['a'])
  assert.strictEqual(counters.errors, 1)
  assert.strictEqual(counters.unknown, 1)
})

// Polling waits for the main connection; the batch lookup mode stops (its
// change stream is reopened from the last handled batch).
test('submitQueued waits for or stops without a handler', async () => {
  const handled = []
  const handler = { current: null }
  const rt = { find: () => ({ toArray: async () => [{ _id: 1, value: 0 }] }) }
  const batch = [{ pointKey: 1, sourceDataUpdate: { v: 'a' } }]
  assert.strictEqual(await submitQueued(submitOptions(handler).o, rt, batch), false)
  setTimeout(() => (handler.current = () => handled.push(1)), 150)
  assert.strictEqual(await submitQueued(submitOptions(handler, { waitForHandler: true }).o, rt, batch), true)
  assert.deepStrictEqual(handled, [1])
})

test('alarm backpressure pauses a batch and checkpoints only handled events', async () => {
  const handled = []
  const writer = {}
  let resume
  const handler = { current() {
    writer.space = new Promise(resolve => { resume = resolve })
  } }
  const { o } = submitOptions(handler, {
    alarmWriter: writer,
    onHandled: item => handled.push(item.token),
  })
  const rt = { find: () => ({ toArray: async () => [{ _id: 1, value: 0 }] }) }
  const result = submitQueued(o, rt, [1, 2].map(token => ({ pointKey: 1, token, sourceDataUpdate: {} })))
  await new Promise(resolve => setImmediate(resolve))
  assert.deepStrictEqual(handled, [1])
  handler.current = null // reconnect while waiting
  writer.space = null
  resume()
  assert.strictEqual(await result, false)
  assert.deepStrictEqual(handled, [1])
})

test('a cleared overlay does not touch the documents of a restored collection', () => {
  const o = new PointOverlay()
  const at = new Date()
  o.record(1, at, { _id: 1, value: 50, updatesCnt: 3 })
  const restored = () => ({ _id: 1, value: 0, updatesCnt: 0, timeTag: null })
  assert.equal(o.apply(restored()), true)
  o.clear()
  assert.equal(o.apply(restored()), false)
})
