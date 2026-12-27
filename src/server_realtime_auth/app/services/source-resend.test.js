'use strict'

const test = require('node:test')
const assert = require('node:assert')
const { requestRangeCheck } = require('./source-resend')

// collection double: `docs` are the successive reads, `matched` the results
function collection(docs, matched = [1]) {
  const writes = []
  return {
    writes,
    aggregate: () => ({ toArray: async () => (docs.length > 1 ? [docs.shift()] : [docs[0]]) }),
    updateOne: async (filter, update) => {
      writes.push({ filter, set: update.$set })
      return { matchedCount: matched.length > 1 ? matched.shift() : matched[0] }
    },
  }
}
const timeTag = new Date()
const source = { timeTag, valueAtSource: 5, invalidAtSource: false }
const point = { _id: 1, invalid: false, sourceDataUpdate: source, queued: [] }

test('range check replaces the whole source update', async () => {
  const c = collection([point])
  await requestRangeCheck(c, 1)
  assert.equal(c.writes.length, 1)
  const { filter, set } = c.writes[0]
  assert.deepEqual(Object.keys(set), ['sourceDataUpdate'])
  assert.equal(set.sourceDataUpdate.valueAtSource, 5)
  assert.equal(set.sourceDataUpdate.invalidAtSource, false)
  assert.ok(set.sourceDataUpdate.rangeCheck > 0)
  assert.equal(filter['sourceDataUpdate.timeTag'], timeTag)
})

test('an invalidated point stays invalid', async () => {
  const c = collection([{ ...point, invalid: true }])
  await requestRangeCheck(c, 1)
  assert.equal(c.writes[0].set.sourceDataUpdate.invalidAtSource, true)
})

test('reads again when the driver wrote meanwhile', async () => {
  const newer = { ...source, timeTag: new Date(timeTag.getTime() + 1), valueAtSource: 6 }
  const c = collection([point, { ...point, sourceDataUpdate: newer }], [0, 1])
  await requestRangeCheck(c, 1)
  assert.equal(c.writes.length, 2)
  assert.equal(c.writes[1].set.sourceDataUpdate.valueAtSource, 6)
})

test('nothing to check again', async () => {
  for (const doc of [
    undefined,
    { ...point, sourceDataUpdate: null },
    { ...point, substituted: true },
    { ...point, sourceDataUpdate: { ...source, isHistorical: true } },
    { ...point, queued: [{ _id: 1 }] }, // source queue: the stored update can be old
  ]) {
    const c = collection([doc])
    await requestRangeCheck(c, 1)
    assert.equal(c.writes.length, 0)
  }
})
