'use strict'

const test = require('node:test')
const assert = require('node:assert')
const Previews = require('./previews')

test('a draft carries no credentials and no runtime fields', () => {
  const draft = Previews.draftOf({
    _id: 'x', protocolConnectionNumber: 3, name: 'A', options: '{}', commandsEnabled: true,
    username: 'u', password: 'p', stats: {}, configRevision: 4,
  })
  assert.deepStrictEqual(draft, { commandsEnabled: false, protocolConnectionNumber: 3, name: 'A', options: '{}' })
})

const uri = process.env.JS_TEST_MONGO_URI

test('a job belongs to its requester, one per instance, and expires', { skip: !uri }, async () => {
  const { MongoClient } = require('mongodb')
  const client = await MongoClient.connect(uri)
  const database = client.db('tg_previews_' + Date.now())
  try {
    const now = new Date()
    const connection = { protocolDriverInstanceNumber: 1, protocolConnectionNumber: 3, name: 'A', options: '{}' }
    const { id } = await Previews.submit(database, connection, 'ann', now)
    assert.ok(id)
    assert.match((await Previews.submit(database, connection, 'bob', now)).error, /Another preview/)
    assert.strictEqual((await Previews.read(database, id, 'ann', now)).status, 'pending')
    assert.match((await Previews.read(database, id, 'bob', now)).error, /gone/)
    assert.match((await Previews.read(database, 'nonsense', 'ann', now)).error, /gone/)
    const late = new Date(now.getTime() + Previews.CLAIM_MS + 1000)
    assert.strictEqual((await Previews.read(database, id, 'ann', late)).status, 'failed')
    const next = await Previews.submit(database, connection, 'bob', late)
    await Previews.cancel(database, next.id, 'ann', late)
    assert.strictEqual((await Previews.read(database, next.id, 'bob', late)).status, 'pending')
    await Previews.cancel(database, next.id, 'bob', late)
    assert.strictEqual((await Previews.read(database, next.id, 'bob', late)).status, 'cancelled')
    const much = new Date(now.getTime() + 60 * 60 * 1000)
    assert.match((await Previews.read(database, id, 'ann', much)).error, /gone/)

    // asked at the same time, one of the two is taken
    await database.command({ ping: 1 })
    for (let instance = 2; instance < 12; instance++) {
      const draft = { ...connection, protocolDriverInstanceNumber: instance }
      const both = await Promise.all(['ann', 'bob'].map((user) => Previews.submit(database, draft, user)))
      assert.strictEqual(both.filter((o) => o.error === false).length, 1)
    }
  } finally {
    await database.dropDatabase()
    await client.close()
  }
})
