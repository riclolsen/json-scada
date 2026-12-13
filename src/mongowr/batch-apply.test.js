'use strict'

const test = require('node:test')
const assert = require('node:assert/strict')
const { coalesceGroups, segmentLength, applyPointsBatch, applyOthersBatch, parallelBulkWrite } = require('./batch-apply')

const update = (sourceId, revision, set, tag = 'T' + sourceId) => ({
  sourceId,
  revision,
  operations: [{
    updateOne: {
      filter: { $or: [{ replicatedSourceId: sourceId }, { tag, replicatedSourceId: { $exists: false } }] },
      update: { $set: set },
    },
  }],
})
const integrity = (sourceId, revision, set, tag = 'T' + sourceId) => {
  const group = update(sourceId, revision, { ...set, tag, replicatedSourceId: sourceId }, tag)
  group.operations[0].updateOne.upsert = true
  group.operations[0].updateOne.update.$setOnInsert = { _id: sourceId }
  return group
}
const deletion = (sourceId, revision) => ({
  sourceId, revision, operations: [{ deleteOne: { filter: { replicatedSourceId: sourceId } } }],
})

test('coalesceGroups drops an update fully replaced by the next one of its point', () => {
  const a1 = update(1, '1', { sourceDataUpdate: 1 })
  const b1 = update(2, '2', { sourceDataUpdate: 1 })
  const a2 = update(1, '3', { sourceDataUpdate: 2 })
  assert.deepEqual(coalesceGroups([a1, b1, a2]), [b1, a2])
})

test('coalesceGroups keeps updates that are not fully replaced', () => {
  // the later update does not set every field
  const a1 = update(1, '1', { sourceDataUpdate: 1, extra: 1 })
  const a2 = update(1, '2', { sourceDataUpdate: 2 })
  assert.deepEqual(coalesceGroups([a1, a2]), [a1, a2])
  // an older revision after a newer one
  const b1 = update(2, '5', { sourceDataUpdate: 1 })
  const b2 = update(2, '4', { sourceDataUpdate: 2 })
  assert.deepEqual(coalesceGroups([b1, b2]), [b1, b2])
  // another record of the point in between
  const c1 = update(3, '1', { sourceDataUpdate: 1 })
  const ci = integrity(3, '2', { description: 'x' })
  const c2 = update(3, '3', { sourceDataUpdate: 2 })
  assert.deepEqual(coalesceGroups([c1, ci, c2]), [c1, ci, c2])
  // groups without a revision (security events, historical values)
  const h = { operations: [{ updateOne: { filter: {}, update: { $set: {} } } }] }
  assert.deepEqual(coalesceGroups([h, h]), [h, h])
})

test('segmentLength stops at a repeated point or an unbatchable group', () => {
  const groups = [update(1, '1', {}), integrity(2, '2', {}), update(1, '3', {}), deletion(4, '4'), update(5, '5', {})]
  assert.equal(segmentLength(groups, 0), 2)
  assert.equal(segmentLength(groups, 2), 1)
  assert.equal(segmentLength(groups, 3), 0)
  assert.equal(segmentLength(groups, 4), 1)
})

const historical = (sourceId, tag = 'T' + sourceId) => ({
  securityEvent: false,
  operations: [{
    updateOne: {
      filter: { $or: [{ replicatedSourceId: sourceId }, { tag, replicatedSourceId: { $exists: false } }] },
      update: { $set: { sourceDataUpdate: { isHistorical: true } } },
    },
  }],
})
const secEvent = () => ({ securityEvent: true, operations: [{ updateOne: { filter: { _id: 'e' }, update: {}, upsert: true } }] })

test('segmentLength takes historical values and events of points not in the batch', () => {
  const groups = [update(1, '1', {}), historical(2), secEvent(), update(3, '3', {}), historical(3), update(4, '4', {})]
  assert.equal(segmentLength(groups, 0), 4) // stops at the second record of point 3
  assert.equal(segmentLength(groups, 4), 2)
  // a historical value naming the point only by tag still collides
  assert.equal(segmentLength([update(5, '5', {}, 'X'), historical(6, 'X')], 0), 1)
})

// minimal in-memory collection: find by $in / tag adoption, bulk updateOne
function fakeCollection(docs = []) {
  const store = new Map(docs.map((doc) => [doc._id, { ...doc }]))
  const matches = (doc, filter) => {
    if (filter.$and) return filter.$and.every((f) => matches(doc, f))
    if (filter.$or) return filter.$or.some((f) => matches(doc, f))
    return Object.entries(filter).every(([key, cond]) => {
      const value = doc[key]
      if (cond && typeof cond === 'object') {
        if ('$in' in cond) return cond.$in.includes(value)
        if ('$exists' in cond) return (value !== undefined) === cond.$exists
        if ('$lt' in cond) return value !== undefined && value < cond.$lt
      }
      return value === cond
    })
  }
  return {
    store,
    calls: [],
    find(filter) {
      this.calls.push('find')
      return { toArray: async () => [...store.values()].filter((doc) => matches(doc, filter)).map((doc) => ({ ...doc })) }
    },
    async bulkWrite(operations) {
      this.calls.push('bulkWrite')
      for (const { updateOne } of operations) {
        let doc = [...store.values()].find((d) => matches(d, updateOne.filter))
        if (!doc) {
          if (!updateOne.upsert) continue
          const id = updateOne.update.$setOnInsert?._id ?? updateOne.filter._id
          doc = { _id: id, ...updateOne.update.$setOnInsert }
          store.set(id, doc)
        }
        if (updateOne.update.$set) Object.assign(doc, updateOne.update.$set)
        if (updateOne.update.$max)
          for (const [key, value] of Object.entries(updateOne.update.$max))
            if (doc[key] === undefined || value > doc[key]) doc[key] = value
      }
    },
  }
}

test('applyPointsBatch applies updates and upserts with one round of writes', async () => {
  const realtime = fakeCollection([
    { _id: 10, tag: 'T1', replicatedSourceId: 1, replicationRevision: '1' },
    { _id: 20, tag: 'T2' }, // adopted by tag
  ])
  const revisions = fakeCollection([{ _id: 1, revision: '1' }])
  const groups = [
    update(1, '5', { sourceDataUpdate: { valueAtSource: 7 } }),
    integrity(2, '6', { description: 'two' }),
    integrity(3, '7', { description: 'three' }), // new point
  ]
  const fallback = await applyPointsBatch(realtime, revisions, groups, () => true, {})
  assert.deepEqual(fallback, [])
  assert.equal(realtime.store.get(10).sourceDataUpdate.valueAtSource, 7)
  assert.equal(realtime.store.get(10).replicationRevision, '5')
  assert.equal(realtime.store.get(20).replicatedSourceId, 2)
  assert.equal(realtime.store.get(20).description, 'two')
  assert.equal(realtime.store.get(3).description, 'three')
  assert.equal(revisions.store.get(3).revision, '7')
  // 3 writes in parts of one (4 parts at most)
  assert.deepEqual(realtime.calls, ['find', 'bulkWrite', 'bulkWrite', 'bulkWrite'])
  assert.deepEqual(revisions.calls, ['bulkWrite', 'bulkWrite', 'bulkWrite', 'find'])
})

test('applyPointsBatch skips superseded records and hands over deferred cases', async () => {
  const realtime = fakeCollection([
    { _id: 10, tag: 'T1', replicatedSourceId: 1, replicationRevision: '9' },
    { _id: 40, tag: 'T4', replicatedSourceId: 4 },
  ])
  const revisions = fakeCollection([
    { _id: 1, revision: '9' },
    { _id: 4, revision: '1', deferred: { revision: '8' } },
  ])
  const stale = update(1, '5', { sourceDataUpdate: 1 })
  const missing = update(2, '6', { sourceDataUpdate: 1 }) // point not created yet
  const deferred = integrity(4, '7', { description: 'four' })
  const fallback = await applyPointsBatch(realtime, revisions, [stale, missing, deferred], () => true, {})
  assert.deepEqual(fallback, [missing, deferred])
  assert.equal(realtime.store.get(10).sourceDataUpdate, undefined)
  assert.equal(realtime.store.get(40).description, undefined)
  // a stopped writer reports nothing done
  assert.equal(await applyPointsBatch(realtime, revisions, [stale], () => false, {}), null)
})

test('applyPointsBatch leaves an ambiguous tag adoption to the one-by-one path', async () => {
  const realtime = fakeCollection([{ _id: 20, tag: 'SAME' }])
  const revisions = fakeCollection()
  const a = integrity(1, '1', {}, 'SAME')
  const b = integrity(2, '2', {}, 'SAME')
  const fallback = await applyPointsBatch(realtime, revisions, [a, b], () => true, {})
  assert.deepEqual(fallback, [a, b])
})

test('applyOthersBatch writes historical values and events in one bulk each', async () => {
  const realtime = fakeCollection([{ _id: 20, tag: 'T2', replicatedSourceId: 2 }])
  const secEvents = fakeCollection()
  assert.equal(await applyOthersBatch(realtime, secEvents, [historical(2), secEvent(), historical(9)], () => true, {}), true)
  assert.equal(realtime.store.get(20).sourceDataUpdate.isHistorical, true)
  assert.deepEqual(realtime.calls, ['bulkWrite'])
  assert.deepEqual(secEvents.calls, ['bulkWrite'])
})

test('parallelBulkWrite waits for every part and reports the first error', async () => {
  const settled = []
  const collection = {
    async bulkWrite(part) {
      await new Promise((resolve) => setTimeout(resolve, part[0] === 0 ? 5 : 20))
      settled.push(part[0])
      if (part[0] === 0) throw new Error('part 0 failed')
    },
  }
  await assert.rejects(parallelBulkWrite(collection, [0, 1, 2, 3, 4, 5, 6, 7], {}), /part 0 failed/)
  assert.deepEqual(settled.sort(), [0, 2, 4, 6]) // all four parts finished first
})
