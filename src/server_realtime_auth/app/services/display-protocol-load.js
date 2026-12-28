'use strict'

// Generate raw writes outside the viewer/server event loop. Simulate the
// processor only when the test has not started a Go processor.
const { workerData, parentPort } = require('node:worker_threads')
const { MongoClient } = require('mongodb')
const { setTimeout: delay } = require('node:timers/promises')
const assert = require('node:assert/strict')

function p95(values) {
  values.sort((a, b) => a - b)
  return values[Math.floor(values.length * 0.95)]
}

async function run() {
  const client = new MongoClient(process.env.JS_TEST_MONGO_URI)
  const collection = client.db(workerData).collection('realtimeData')
  const size = Number(process.env.JS_TEST_PROTOCOL_BATCH || 64)
  const batchLookup = process.env.JS_TEST_BATCH_LOOKUP === '1'
  const actual = !!process.env.JS_TEST_DISPLAY_GO
  const stream = actual ? null : collection.watch([{ $match: {
    operationType: 'update',
    'updateDescription.updatedFields.sourceDataUpdate': { $exists: true },
  } }, { $project: { documentKey: 1, 'updateDescription.updatedFields.sourceDataUpdate': 1,
    ...(batchLookup ? {} : { fullDocument: 1 }) } }], { ...(batchLookup ? {} : { fullDocument: 'updateLookup' }), maxAwaitTimeMS: 100, batchSize: 2000 })
  try {
    await stream?.tryNext()
    const writeMs = [], processedMs = []
    const start = performance.now()
    const sent = new Map()
    const acknowledged = []
    async function write(n) {
      await delay(Math.max(0, start + n * 20 - performance.now()))
      const now = Date.now()
      const writes = Array.from({ length: size }, (_, i) => {
        const id = i < 6 ? 1000 * (i % 3) + 2 * n + Math.floor(i / 3) + 1
          : 4000 + (n * (size - 6) + i - 6) % 10000
        const sourceDataUpdate = {
          valueAtSource: now, timeTag: new Date(now), invalidAtSource: false,
          valueStringAtSource: String(now), causeOfTransmissionAtSource: '3',
          batch: n,
        }
        return { updateOne: { filter: { _id: id }, update: { $set: { sourceDataUpdate } } } }
      })
      if (actual && n % 5 === 0) {
        const value = 1 - (n / 5) % 2
        writes.push({ updateOne: { filter: { _id: 3002 }, update: { $set: { sourceDataUpdate: {
          batch: n, valueAtSource: value, valueStringAtSource: String(value), invalidAtSource: false,
          timeTag: new Date(now), timeTagAtSource: new Date(now), timeTagAtSourceOk: true,
        } } } } })
      }
      const begin = performance.now()
      sent.set(n, begin)
      const raw = await collection.bulkWrite(writes, { ordered: false })
      writeMs.push(performance.now() - begin)
      assert.equal(raw.modifiedCount, writes.length)
    }

    async function processBatch() {
      const changes = new Map()
      const pending = []
      for (let i = 0; i < 250 * size; i++) {
        const change = await stream.next()
        const { _id } = change.documentKey
        const { batch, valueAtSource: value } = change.updateDescription.updatedFields.sourceDataUpdate
        if (!batchLookup) assert.equal(change.fullDocument.sourceDataUpdate.batch, batch, 'processor fell behind the next write to this point')
        if (!changes.has(batch)) changes.set(batch, [])
        const rows = changes.get(batch)
        rows.push({ updateOne: { filter: { _id }, update: { $set: {
          value, timeTag: new Date(value), valueString: String(value), invalid: false,
        } } } })
        if (rows.length === size) {
          changes.delete(batch)
          pending.push((async () => {
            if (batchLookup) {
              const docs = await collection.find({ _id: { $in: rows.map(r => r.updateOne.filter._id) } }).toArray()
              assert.equal(docs.length, size)
              assert.ok(docs.every(doc => doc.sourceDataUpdate.batch === batch))
            }
            const result = await collection.bulkWrite(rows, { ordered: false })
            acknowledged[batch] = Date.now()
            processedMs.push(performance.now() - sent.get(batch))
            return result.modifiedCount
          })())
        }
      }
      assert.equal((await Promise.all(pending)).reduce((a, b) => a + b, 0), 250 * size)
    }

    // One batch of raw writes every 20 ms. Let independent batches overlap, including
    // the wait for majority acknowledgement. Six visible points per batch.
    const jobs = Array.from({ length: 250 }, (_, i) => write(i))
    if (!actual) jobs.push(processBatch())
    await Promise.all(jobs)
    const seconds = (performance.now() - start) / 1000
    if (actual) return { seconds, total: size * 250 + 50, updatesPerSecond: Math.round((size * 250 + 50) / seconds), writeP95Ms: p95(writeMs) }
    return { acknowledged, seconds, updatesPerSecond: Math.round(size * 250 / seconds),
      writeP95Ms: p95(writeMs), rawToProcessedP95Ms: p95(processedMs) }
  } finally {
    await stream?.close()
    await client.close()
  }
}

run().then(result => parentPort.postMessage(result))
