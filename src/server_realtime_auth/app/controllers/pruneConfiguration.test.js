'use strict'

const test = require('node:test')
const assert = require('node:assert/strict')
const { pruneConfiguration } = require('./auth.controller')
const { mongoose } = require('../models')
const queue = require('../../userActionsQueue')

test('audit clean-up is opt-in, independent and queues its own action after deletion', async (t) => {
  const previous = mongoose.connection.db
  t.after(() => { mongoose.connection.db = previous })
  const writes = []
  mongoose.connection.db = {
    collection(name) {
      return {
        async countDocuments() { return name === 'secEvents' ? 3 : 5 },
        async deleteMany(filter) {
          writes.push({ name, filter, queued: queue.size() })
          return { deletedCount: name === 'secEvents' ? 3 : 5 }
        },
      }
    },
  }
  async function prune(options) {
    const body = { connections: false, tags: false, displays: false, cimModels: false, ...options }
    let response
    await pruneConfiguration({ body, token: { username: 'admin' } }, {
      status() { return this },
      send(result) { response = result },
    })
    assert.equal(response.error, false)
    return response
  }
  const preview = await prune({ mongoSecEvents: true, mongoUserActions: true })
  assert.equal(preview.mongoSecEvents.count, 3)
  assert.equal(preview.mongoUserActions.count, 5)
  assert.equal(queue.size(), 0)
  await prune({ confirm: true, mongoSecEvents: 'true', mongoUserActions: 1 })
  assert.deepEqual(writes, [])
  assert.equal((await prune({ confirm: true, mongoSecEvents: true })).mongoSecEvents.deleted, 3)
  assert.equal((await prune({ confirm: true, mongoUserActions: true })).mongoUserActions.deleted, 5)
  assert.deepEqual(writes, [
    { name: 'secEvents', filter: {}, queued: 1 },
    { name: 'userActions', filter: {}, queued: 2 },
  ])
  assert.equal(queue.size(), 3)
  assert.equal(queue.peekMany(3)[2].action, 'pruneConfiguration')
})
