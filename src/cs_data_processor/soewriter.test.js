'use strict'

const test = require('node:test')
const assert = require('node:assert')
const { SoeWriter } = require('./soewriter')

// soeData events are counted when queued and written in batches, as the Go
// soeWriter.
test('soe writer batches inserts', async () => {
  const counters = {}
  const inserted = []
  const coll = { insertMany: async (docs) => inserted.push(docs.length) }
  const w = new SoeWriter({
    getCollection: () => coll,
    writeConcern: { w: 1 },
    Metrics: { inc: (c, n = 1) => (counters[c] = (counters[c] || 0) + n), stage: () => ({ observeSince() {} }) },
    Counter: { SoeInserted: 'soe', Errors: 'errors' },
    Stage: { SoeWrite: 'soeWrite' },
    Log: { log() {} },
    lingerMs: 10,
    maxBatch: 4,
  })
  for (let i = 0; i < 6; i++) w.add({ i })
  await new Promise((r) => setTimeout(r, 50))
  assert.strictEqual(counters.soe, 6)
  assert.deepStrictEqual(inserted, [4, 2])
})
