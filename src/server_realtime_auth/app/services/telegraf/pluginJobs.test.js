'use strict'

const test = require('node:test')
const assert = require('node:assert')
const PluginJobs = require('./pluginJobs')

const uri = process.env.JS_TEST_MONGO_URI

test('a plugin that is not allowed is not asked for', async () => {
  // no database is needed for these
  assert.match((await PluginJobs.ask(null, { kind: 'inputs', plugin: 'exec' })).error, /not allowed/)
  assert.match((await PluginJobs.ask(null, { kind: 'inputs', plugin: { $ne: '' } })).error, /invalid plugin/)
  assert.match((await PluginJobs.ask(null, { kind: 'processors' })).error, /kind/)
})

test('the driver answers into the job, which is removed', { skip: !uri }, async () => {
  const { MongoClient } = require('mongodb')
  const client = await MongoClient.connect(uri)
  const database = client.db('tg_plugins_' + Date.now())
  const coll = database.collection(PluginJobs.COLLECTION)
  const answer = async (instance, set) => {
    for (let i = 0; i < 100; i++) {
      const job = await coll.findOneAndUpdate(
        { protocolDriverInstanceNumber: instance, status: 'pending' }, { $set: set })
      if (job) return job
      await new Promise((resolve) => setTimeout(resolve, 20))
    }
  }
  try {
    const [list, job] = await Promise.all([
      PluginJobs.ask(database, { instance: 2, kind: 'inputs' }),
      answer(2, { status: 'done', result: { version: '1.41.0', plugins: ['http'], refused: 9 } }),
    ])
    assert.deepStrictEqual(list, { error: false, version: '1.41.0', plugins: ['http'], refused: 9 })
    assert.strictEqual(job.plugin, '')
    const [failed] = await Promise.all([
      PluginJobs.ask(database, { instance: 1, kind: 'outputs', plugin: 'nope' }),
      answer(1, { status: 'failed', error: 'no such plugin' }),
    ])
    assert.deepStrictEqual(failed, { error: 'no such plugin' })
    assert.match((await PluginJobs.ask(database, { instance: 1, kind: 'inputs' }, 300)).error, /No active node/)
    assert.strictEqual(await coll.countDocuments(), 0)
  } finally {
    await database.dropDatabase()
    await client.close()
  }
})
