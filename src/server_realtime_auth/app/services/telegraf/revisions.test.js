'use strict'

const test = require('node:test')
const assert = require('node:assert')

const uri = process.env.JS_TEST_MONGO_URI

test('a save is counted before and after it is written', { skip: !uri }, async (t) => {
  const db = require('../../models')
  const { updateProtocolConnection } = require('../../controllers/auth.controller')
  await db.mongoose.connect(uri, { dbName: 'tg_revisions_' + Date.now() })
  t.after(async () => {
    await db.mongoose.connection.dropDatabase()
    await db.mongoose.disconnect()
  })
  const instances = db.protocolDriverInstance.collection
  await instances.insertOne({
    protocolDriver: 'TELEGRAF', protocolDriverInstanceNumber: 1, enabled: true,
    configSavedRevision: 5, configRequestedRevision: 5,
    processManagement: { autoRestartOnConfigChange: false },
  })
  const saved = async () => (await instances.findOne({})).configSavedRevision
  const conn = await new db.protocolConnection({ protocolConnectionNumber: 7, name: 'A' }).save()

  // what a driver would read at the moment of the write
  let atWrite
  const update = db.protocolConnection.findOneAndUpdate
  t.after(() => { db.protocolConnection.findOneAndUpdate = update })
  db.protocolConnection.findOneAndUpdate = function (...args) {
    const query = update.apply(this, args)
    const exec = query.exec
    query.exec = async function (...a) {
      atWrite = await saved()
      return exec.apply(this, a)
    }
    return query
  }

  async function save(change) {
    let response
    const body = {
      _id: String(conn._id), protocolDriver: 'TELEGRAF', protocolDriverInstanceNumber: 1,
      protocolConnectionNumber: 7, name: 'A', enabled: true,
      options: JSON.stringify({
        version: 1, mode: 'managed', input: { plugin: 'mem', intervalMs: 10000 }, mapping: { namespace: 'N' },
      }),
      ...change,
    }
    await updateProtocolConnection({ body, token: { username: 'admin' } }, {
      status() { return this },
      send(result) { response = result },
    })
    return response
  }

  const first = await save({})
  assert.ok(!first.error, first.error)
  assert.strictEqual(atWrite, 6)
  assert.strictEqual(await saved(), 7)

  // a stale form is refused and leaves nothing pending
  assert.match((await save({ configRevision: 0 })).error, /changed or removed/)
  assert.strictEqual(await saved(), 7)
})
