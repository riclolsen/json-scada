'use strict'

// Needs a disposable MongoDB; every test uses a database of its own.
const test = require('node:test')
const assert = require('node:assert')
const { MongoClient, ObjectId, Double } = require('mongodb')
const F = require('./sensor-findings')

const uri = process.env.JS_TEST_MONGO_URI
const finding = (more) => ({
  _id: 'noise|A', kind: 'noise', pointKey: new Double(7), tag: 'A', description: 'Voltage', group1List: ['S1'],
  protocolSourceConnectionNumber: new Double(1), points: new Double(1), value: 5, usual: 1,
  since: new Date(), lastSeen: new Date(), status: 'open', ignoredUntil: null, resolvedAt: null, by: '', note: '',
  byTime: null, ...more,
})

function dbTest(name, fn) {
  test(name, { skip: uri ? false : 'JS_TEST_MONGO_URI is not set' }, async () => {
    const client = await MongoClient.connect(uri)
    const db = client.db('jsalarm_test_' + new ObjectId())
    try {
      await db.collection('realtimeData').insertOne({ _id: 7, tag: 'A', unit: 'kV' })
      await db.collection('protocolConnections').insertOne({ name: 'C', protocolConnectionNumber: 1 })
      await db.collection('sensorFindings').insertMany([
        finding(),
        finding({ _id: 'clock|1|1', kind: 'clock', tag: 'B', group1List: ['S2', 'S1'] }),
        finding({ _id: 'spikes|A', kind: 'spikes', status: 'resolved', resolvedAt: new Date() }),
        finding({ _id: 'noise|N', tag: 'N', group1List: null }),
      ])
      await fn(db, (id) => db.collection('sensorFindings').findOne({ _id: id }))
    } finally {
      await db.dropDatabase()
      await client.close()
    }
  })
}

dbTest('a user sees the findings of the own stations only', async (db) => {
  const all = await F.listFindings(db, {}, { group1List: [] })
  assert.equal(all.findings.length, 4)
  assert.equal(all.service.installed, false)
  const a = all.findings.find((f) => f._id === 'noise|A')
  assert.deepEqual([a.unit, a.connection, a.pointKey, a.value], ['kV', 'C', 7, 5])
  const s1 = await F.listFindings(db, {}, { group1List: ['S1'] })
  assert.deepEqual(s1.findings.map((f) => f._id).sort(), ['clock|1|1', 'noise|A', 'spikes|A'])
  // the first point of the device is in the other station
  const clock = s1.findings.find((f) => f.kind === 'clock')
  assert.deepEqual([clock.tag, clock.description, clock.pointKey, clock.group1List], ['', '', null, ['S1']])
})

dbTest('decisions are stored and checked', async (db, stored) => {
  const s1 = { group1List: ['S1'] }
  const r = await F.setFinding(db, { id: 'noise|A', action: 'ignore', days: 30, note: ' to be replaced ' }, 'ann', s1)
  assert.deepEqual(r, { ok: true, pointKey: 7, tag: 'A' })
  let d = await stored('noise|A')
  assert.equal(d.status, 'ignored')
  assert.ok(Math.abs(d.ignoredUntil - Date.now() - 30 * 86400000) < 60000)
  assert.deepEqual([d.by, d.note, d.value], ['ann', 'to be replaced', 5])
  await F.setFinding(db, { id: 'noise|A', action: 'ignore' }, 'ann', s1)
  assert.equal((await stored('noise|A')).ignoredUntil, null)
  await F.setFinding(db, { id: 'noise|A', action: 'accept' }, 'ann', s1)
  assert.equal((await stored('noise|A')).status, 'accepted')
  await F.setFinding(db, { id: 'noise|A', action: 'reopen' }, 'ann', s1)
  d = await stored('noise|A')
  assert.deepEqual([d.status, d.note], ['open', ''])

  for (const [bad, rights] of [
    [{ id: 'noise|A', action: 'resolve' }],
    [{ id: 'noise|A', action: 'ignore', days: 0 }],
    [{ id: 'noise|A', action: 'ignore', days: '5' }],
    [{ id: 'noise|A', action: 'accept', note: 5 }],
    [{ id: { $ne: '' }, action: 'accept' }],
    [{ id: 'spikes|A', action: 'accept' }], // resolved
    [{ id: 'noise|A', action: 'accept' }, { group1List: ['S2'] }],
    [{ id: 'noise|N', action: 'accept' }, s1],
  ])
    await assert.rejects(F.setFinding(db, bad, 'ann', rights || {}), F.FindingError, JSON.stringify(bad))
})

dbTest('trend', async (db) => {
  const calls = []
  const pool = () => ({
    query: async (sql, params) => (calls.push([sql, params]), { rows: [{ time: new Date(1000), value: 2 }] }),
  })
  assert.deepEqual(await F.findingTrend(db, pool, { id: 'noise|A' }, {}), { rows: [[1000, 2]] })
  assert.match(calls[0][0], /noise/)
  assert.equal(calls[0][1][0], 'A')
  const drift = finding({ _id: 'drift|cim|5|A', kind: 'drift', reference: { source: 'cim|5', item: 'A', name: 'Net', unit: 'MW' } })
  await db.collection('sensorFindings').insertOne(drift)
  await F.findingTrend(db, pool, { id: drift._id }, {})
  assert.match(calls[1][0], /reference_stats/)
  assert.deepEqual([calls[1][1][0], calls[1][1][2]], ['A', 'cim|5'])
  const listed = (await F.listFindings(db, {}, {})).findings.find((f) => f.kind === 'drift')
  assert.deepEqual([listed.unit, listed.reference], ['MW', 'Net'])
  // its tag is in a station the user may not see
  await assert.rejects(F.findingTrend(db, pool, { id: 'clock|1|1' }, { group1List: ['S1'] }), F.FindingError)
  const down = () => ({ query: async () => { throw new Error('refused') } })
  await assert.rejects(F.findingTrend(db, down, { id: 'noise|A' }, {}), /Historian error: refused/)
})
