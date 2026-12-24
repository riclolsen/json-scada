'use strict'
// Run: JS_TEST_MONGO_URI=mongodb://... node --test app/services/history-snapshot.test.js
const { test } = require('node:test')
const assert = require('node:assert/strict')
const { MongoClient } = require('mongodb')
const { lastSamplesAt } = require('./history-snapshot')

const uri = process.env.JS_TEST_MONGO_URI

test('last sample up to the instant, whatever its age', { skip: !uri && 'JS_TEST_MONGO_URI not set' }, async () => {
  const client = await MongoClient.connect(uri)
  const db = client.db('js_test_history_snapshot_' + process.pid)
  try {
    await db.createCollection('hist', {
      timeseries: { timeField: 'timeTag', metaField: 'tag', bucketMaxSpanSeconds: 3600, bucketRoundingSeconds: 3600 },
    })
    const hist = db.collection('hist')
    const at = new Date('2026-12-20T12:00:00Z')
    const before = (hours) => new Date(at.getTime() - hours * 3600 * 1000)
    await hist.insertMany([
      { tag: 'recent', timeTag: before(3), value: 1 },
      { tag: 'recent', timeTag: before(2), value: 2 },
      { tag: 'recent', timeTag: before(-1), value: 3 },
      { tag: 'week', timeTag: before(200), value: 1 },
      { tag: 'week', timeTag: before(170), value: 0, valueString: 'OPEN' },
      { tag: 'later', timeTag: before(-1), value: 1 },
      { tag: 'exact', timeTag: at, value: 7 },
    ])
    const many = Array.from({ length: 40 }, (_, i) => 'none' + i)
    const got = await lastSamplesAt(hist, ['recent', 'week', 'later', 'exact', ...many], at)
    assert.deepEqual([...got.keys()].sort(), ['exact', 'recent', 'week'])
    assert.equal(got.get('recent').value, 2)
    assert.equal(got.get('week').valueString, 'OPEN')
    assert.equal(got.get('exact').value, 7)
  } finally {
    await db.dropDatabase()
    await client.close()
  }
})
