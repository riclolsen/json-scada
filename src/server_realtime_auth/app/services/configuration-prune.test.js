'use strict'

const test = require('node:test')
const assert = require('node:assert/strict')
const { equipmentViews, plcPrograms, pruneData } = require('./configuration-prune')

test('only a matching deployment owns views and declared aggregate buckets', async () => {
  const format = 'json-scada-data-model/1'
  const schema = 'models'
  const spec = { format, schema, name: 'pump', aggregates: ['1h', 'unrelated'] }
  const drops = []
  const client = {
    release() {},
    async query(sql, params) {
      if (sql.includes('pg_class'))
        return { rows: [{ schema, view: 'pump_model' }, { schema, view: 'copy_model' }] }
      if (sql.includes('SELECT format'))
        return { rows: [{ format, name: 'pump', spec }] }
      if (sql.includes('pg_views')) {
        assert.deepEqual(params, [schema, ['pump_model', 'pump_assets', 'pump_realtime', 'pump_history', 'pump_1h']])
        return { rows: [{ viewname: 'pump_model' }, { viewname: 'pump_assets' }] }
      }
      if (sql.startsWith('DROP')) drops.push(sql)
    },
  }
  const pool = { connect: async () => client }
  assert.equal((await equipmentViews(pool, false)).count, 2)
  assert.deepEqual(drops, [])
  assert.equal((await equipmentViews(pool, true)).deleted, 2)
  assert.deepEqual(drops, ['DROP VIEW "models"."pump_model", "models"."pump_assets" RESTRICT'])
})

test('PLC preview accounts for connection removal and execution rechecks references', async () => {
  const deletes = []
  const db = {
    collection(collection) {
      return {
        async distinct(field, filter) {
          if (collection === 'protocolConnections') {
            assert.equal(field, 'projectName')
            assert.deepEqual(filter, { protocolDriver: 'IEC61131', projectSource: { $ne: 'file' } })
            return ['running']
          }
          return field === 'name' ? ['running', 'draft'] : ['running', 'orphan']
        },
        async countDocuments() { return 1 },
        async deleteMany(filter) {
          deletes.push([collection, filter])
          return { deletedCount: 1 }
        },
      }
    },
  }
  const warnings = []
  assert.equal((await plcPrograms(db, false, true, warnings)).count, 3)
  assert.deepEqual((await plcPrograms(db, false, false, warnings)).names, ['draft', 'orphan'])
  assert.match(warnings[0], /running/)
  assert.deepEqual(deletes, [])
  const result = await plcPrograms(db, true, true, warnings)
  assert.equal(result.history, 1)
  assert.deepEqual(deletes, [
    ['iec61131Projects', { name: { $in: ['draft', 'orphan'] } }],
    ['iec61131ProjectHistory', { projectName: { $in: ['draft', 'orphan'] } }],
  ])
})

test('data removal is opt-in and MongoDB targets are independent', async () => {
  const writes = []
  const db = {
    collection(name) {
      return {
        async countDocuments() { return name === 'hist' ? 5 : 3 },
        async deleteMany(filter) {
          writes.push([name, filter])
          return { deletedCount: 3 }
        },
      }
    },
  }
  const noPool = () => assert.fail('unexpected PostgreSQL access')
  assert.deepEqual(await pruneData(db, noPool, { mongoSoe: 'true', mongoAlarms: 'true', pgHistory: 1 }, true), {})
  assert.deepEqual(await pruneData(db, noPool, { mongoSoe: true, mongoHistory: true }, false),
    { mongoSoe: { count: 3 }, mongoHistory: { count: 5 } })
  assert.deepEqual(writes, [])
  assert.equal((await pruneData(db, noPool, { mongoSoe: true }, true)).mongoSoe.deleted, 3)
  assert.deepEqual(writes, [['soeData', {}]])
  await pruneData(db, noPool, { mongoHistory: true }, true)
  assert.deepEqual(writes[1], ['hist', {}])
  const alarms = { mongoAlarms: true }
  assert.deepEqual(await pruneData(db, noPool, alarms, false), { mongoAlarms: { count: 3 } })
  assert.equal(writes.length, 2)
  assert.equal((await pruneData(db, noPool, alarms, true)).mongoAlarms.deleted, 3)
  assert.deepEqual(writes.slice(2), [['alarmsData', {}], ['alarmIncidents', {}]])
})

test('PostgreSQL preview only counts and failed truncation rolls back both tables', async () => {
  const calls = []
  const client = {
    async query(sql) {
      calls.push(sql)
      if (sql.startsWith('TRUNCATE')) throw new Error('blocked')
      return { rows: [{ count: '42' }] }
    },
    release() { calls.push('release') },
  }
  const getPool = () => ({ connect: async () => client })
  const preview = await pruneData(null, getPool, { pgHistory: true }, false)
  assert.deepEqual(preview, { pgHistory: { count: 42 } })
  assert.deepEqual(calls, ['SELECT count(*) AS count FROM public.hist', 'release'])
  await assert.rejects(pruneData(null, getPool, { pgHistory: true, pgRealtime: true }, true), /blocked/)
  assert.deepEqual(calls.slice(-3), [
    'TRUNCATE TABLE public.hist, public.realtime_data RESTRICT', 'ROLLBACK', 'release',
  ])
})

test('the statistics of the sensor health go with the history', async () => {
  for (const stats of [true, false]) {
    const calls = []
    const client = {
      async query(sql) {
        calls.push(sql)
        return { rows: [{ count: '1', stats, refs: stats }] }
      },
      release() {},
    }
    const getPool = () => ({ connect: async () => client })
    await pruneData(null, getPool, { pgRealtime: true }, true)
    assert.ok(!calls.some((s) => s.includes('analytics')))
    await pruneData(null, getPool, { pgHistory: true }, true)
    assert.equal(calls.filter((s) => s.startsWith('TRUNCATE TABLE analytics.')).length, stats ? 2 : 0)
    assert.equal(calls.at(-1), 'COMMIT')
  }
})
