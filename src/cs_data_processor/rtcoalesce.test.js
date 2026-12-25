'use strict'

// Mirrors ../cs_data_processor-go/rtcoalesce_test.go (same cases).
const test = require('node:test')
const assert = require('node:assert')
const { ObjectId } = require('mongodb')
const {
  RtPending,
  addToSetDocs,
  idKey,
  SEPARATE,
  MAX_STATES,
} = require('./rtcoalesce')

test('state changes are written one by one, in order', () => {
  const pd = new RtPending()
  const state = (value) => ({ _id: 1, value, [SEPARATE]: true })
  pd.put(state(0))
  pd.put(state(1))
  pd.put({ _id: 1, updatesCnt: 3 }) // same state: merged
  pd.put(state(0))
  pd.put({ _id: 2, value: 9 })

  const first = pd.takeAll()
  assert.deepStrictEqual(first.map((u) => u._id), [1, 2])
  pd.putBack(first) // the write failed
  const got = []
  let merged
  while (pd.size) {
    for (const u of pd.takeAll()) {
      if (u._id !== 1) continue
      got.push(u.value)
      if (u.value === 1) merged = u.updatesCnt
    }
  }
  assert.deepStrictEqual(got, [0, 1, 0])
  assert.strictEqual(merged, 3)
  for (let i = 0; i < 2 * MAX_STATES; i++) pd.put(state(i))
  let n = 0
  while (pd.takeAll().length) n++
  assert.strictEqual(n, MAX_STATES)
})

const SOURCE_TIME = Symbol('sourceTime')
const ENQUEUED_AT = Symbol('enqueuedAt')

// A newer update overwrites the fields it sets, keeps the older ones it
// does not set, accumulates $addToSet and carries the newest source time.
test('coalesces updates of a point', () => {
  const pd = new RtPending([SOURCE_TIME])
  const a = {
    _id: 1,
    value: 1,
    timeTagAlarm: 'A',
    $addToSet: { beepGroup1List: 'G1' },
    [SOURCE_TIME]: 100,
    [ENQUEUED_AT]: 10,
  }
  const b = {
    _id: 1,
    value: 2,
    updatesCnt: 7,
    $addToSet: { beepGroup1List: 'G2' },
    [SOURCE_TIME]: 200,
    [ENQUEUED_AT]: 20,
  }
  assert.strictEqual(pd.put(a), false)
  assert.strictEqual(pd.put({ _id: 2, value: 9 }), false)
  assert.strictEqual(pd.put(b), true)

  assert.strictEqual(pd.size, 2)
  const batch = pd.takeAll()
  assert.deepStrictEqual(
    batch.map((u) => u._id),
    [1, 2],
    'points in arrival order'
  )
  const u = batch[0]
  assert.deepStrictEqual(Object.keys(u), [
    '_id',
    'value',
    'timeTagAlarm',
    '$addToSet',
    'updatesCnt',
  ])
  assert.strictEqual(u.value, 2)
  assert.strictEqual(u.updatesCnt, 7)
  assert.strictEqual(u.timeTagAlarm, 'A')
  assert.deepStrictEqual(addToSetDocs(u), [
    { beepGroup1List: 'G1' },
    { beepGroup1List: 'G2' },
  ])
  assert.strictEqual(u[SOURCE_TIME], 200, 'latency of the newest value')
  assert.strictEqual(u[ENQUEUED_AT], 10, 'linger since the first update')
  assert.strictEqual(pd.size, 0, 'takeAll drains the buffer')
})

// A failed batch goes back under the newer pending update of its point.
test('putBack keeps the newer value', () => {
  const pd = new RtPending([SOURCE_TIME])
  pd.put({ _id: 1, value: 1, historianLastValue: 1 })
  pd.put({ _id: 3, value: 3 })
  const failed = pd.takeAll()
  pd.put({ _id: 2, value: 5 }) // new point during the failed write
  pd.put({ _id: 1, value: 2 }) // arrived during the failed write
  pd.putBack(failed)

  const batch = pd.takeAll()
  assert.deepStrictEqual(
    batch.map((u) => u._id),
    [1, 3, 2],
    'retried points first'
  )
  assert.strictEqual(batch[0].value, 2, 'the newer value wins')
  assert.strictEqual(batch[0].historianLastValue, 1, 'retried fields kept')
})

// Points are keyed by type and value: ObjectIds by their hex value, and a
// number does not collide with the same digits as a string.
test('point keys', () => {
  const oid = new ObjectId()
  assert.strictEqual(idKey(oid), idKey(new ObjectId(oid.toHexString())))
  assert.notStrictEqual(idKey(1), idKey('1'))
  const pd = new RtPending()
  pd.put({ _id: oid, value: 1 })
  pd.put({ _id: new ObjectId(oid.toHexString()), value: 2 })
  assert.strictEqual(pd.size, 1)
  assert.strictEqual(pd.takeAll()[0].value, 2)
})
