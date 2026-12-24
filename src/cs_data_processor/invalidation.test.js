'use strict'

const test = require('node:test')
const assert = require('node:assert')
const {
  invalidatePoints,
  queueInvalidPoints,
  invalidationSql,
} = require('./invalidation')

// Minimal collection: `match` decides which points a filter selects.
function fakeCollection(points, match, onUpdate = () => {}) {
  const calls = { updates: 0 }
  const select = (f) => {
    if (f.$and) return points.filter((p) => f.$and[0]._id.$in.includes(p._id) && match(p))
    if (f._id) return points.filter((p) => f._id.$in.includes(p._id) && p.invalid)
    if (f.invalid === true) return points.filter((p) => p.invalid)
    return points.filter(match)
  }
  return {
    calls,
    find: (f) => ({ toArray: async () => select(f).map((p) => ({ ...p })) }),
    updateMany: async (f, u) => {
      calls.updates++
      onUpdate()
      for (const p of select(f)) Object.assign(p, u.$set)
    },
  }
}

test('invalidation SQL keeps newer rows and quotes tags', () => {
  assert.strictEqual(
    invalidationSql({
      tags: ['A', "B'1"],
      before: new Date('2026-12-23T21:15:02.340Z'),
    }),
    "UPDATE realtime_data SET json_data = jsonb_set(json_data, '{invalid}', 'true')\n" +
      "WHERE tag IN ('A','B''1')\n" +
      "  AND time_tag <= '2026-12-23T21:15:02.340Z'\n" +
      "  AND jsonb_typeof(json_data) = 'object'\n" +
      "  AND json_data->'invalid' IS DISTINCT FROM 'true'::jsonb;\n"
  )
})

test('no matching point writes nothing', async () => {
  const c = fakeCollection([{ _id: 1, tag: 'A', invalid: false }], () => false)
  const queue = []
  await invalidatePoints(c, {}, queue)
  assert.strictEqual(c.calls.updates, 0)
  assert.deepStrictEqual(queue, [])
})

test('only points really invalidated are queued', async () => {
  const points = [
    { _id: 1, tag: 'A', invalid: false, old: true },
    { _id: 2, tag: 'B', invalid: false, old: true },
    { _id: 3, tag: 'C', invalid: false, old: false },
  ]
  // B is refreshed between the search and the update
  const c = fakeCollection(points, (p) => p.old && !p.invalid, () => {
    points[1].old = false
  })
  const queue = []
  await invalidatePoints(c, {}, queue)
  assert.deepStrictEqual(points.map((p) => p.invalid), [true, false, false])
  assert.deepStrictEqual(queue.map((q) => q.tags), [['A']])
  assert.ok(queue[0].before instanceof Date)
})

test('points already invalid are queued on activation', async () => {
  const c = fakeCollection(
    [
      { _id: 1, tag: 'A', invalid: true },
      { _id: 2, tag: 'B', invalid: false },
    ],
    () => false
  )
  const queue = []
  await queueInvalidPoints(c, queue)
  assert.deepStrictEqual(queue.map((q) => q.tags), [['A']])
  assert.strictEqual(c.calls.updates, 0)
})
