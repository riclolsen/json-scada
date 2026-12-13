'use strict'

// Redundancy (active/standby) tests (node --test): several driver nodes,
// each a separate module instance, share an in-memory instance collection.

const test = require('node:test')
const assert = require('node:assert/strict')
const path = require('path')

const MODULE = path.join(__dirname, '..', 'redundancy.js')

// fresh module instance = one driver process on one node
function loadNode(nodeName) {
  delete require.cache[require.resolve(MODULE)]
  const redundancy = require(MODULE)
  const config = {
    nodeName,
    Instance: 1,
    LogLevel: -1, // silence logs
    ProtocolDriverInstancesCollectionName: 'protocolDriverInstances',
  }
  return {
    name: nodeName,
    cycle: (db) => redundancy.ProcessRedundancy({}, db, config, { HintMongoIsConnected: true }),
    isActive: () => redundancy.ProcessStateIsActive(),
  }
}

// equality filter matching like MongoDB: null matches null or a missing field
const fieldMatches = (doc, key, expected) => {
  const actual = doc[key]
  if (expected === null) return actual === null || actual === undefined
  if (expected instanceof Date) return actual instanceof Date && actual.getTime() === expected.getTime()
  return actual === expected || (typeof actual === 'object' && actual !== null && Number(actual) === expected)
}

// in-memory instance collection; every call yields like a real driver call
function makeDb(initialDoc) {
  const docs = initialDoc ? [{ _id: 1, ...initialDoc }] : []
  const tick = () => new Promise((resolve) => setImmediate(resolve))
  const coll = {
    docs,
    async findOne(filter) {
      await tick()
      const doc = docs.find((d) => Object.keys(filter).every((k) => fieldMatches(d, k, filter[k])))
      return doc ? structuredClone(doc) : null
    },
    async insertOne(doc) {
      await tick()
      docs.push({ _id: docs.length + 1, ...doc })
    },
    async updateOne(filter, update) {
      await tick()
      const doc = docs.find((d) => Object.keys(filter).every((k) => fieldMatches(d, k, filter[k])))
      if (!doc) return { matchedCount: 0 }
      Object.assign(doc, update.$set)
      return { matchedCount: 1 }
    },
  }
  return { collection: () => coll, coll }
}

const instanceDoc = (activeNodeName, keepAlive = new Date(Date.now() - 60000)) => ({
  protocolDriver: 'ONVIF',
  protocolDriverInstanceNumber: 1,
  enabled: true,
  nodeNames: [],
  activeNodeName,
  activeNodeKeepAliveTimeTag: keepAlive,
})

test('the named active node stays active and refreshes its keep-alive', async () => {
  const db = makeDb(instanceDoc('A'))
  const before = db.coll.docs[0].activeNodeKeepAliveTimeTag
  const a = loadNode('A')
  await a.cycle(db)
  assert.equal(a.isActive(), true)
  assert.ok(db.coll.docs[0].activeNodeKeepAliveTimeTag > before)
})

test('a standby node stays inactive while the keep-alive is refreshed', async () => {
  const db = makeDb(instanceDoc('A'))
  const b = loadNode('B')
  for (let i = 0; i < 10; i++) {
    db.coll.docs[0].activeNodeKeepAliveTimeTag = new Date(Date.now() + i) // active node alive
    await b.cycle(db)
    assert.equal(b.isActive(), false)
  }
  assert.equal(db.coll.docs[0].activeNodeName, 'A')
})

test('a standby node takes over after the keep-alive stops', async () => {
  const db = makeDb(instanceDoc('A'))
  const b = loadNode('B')
  for (let i = 0; i < 5; i++) {
    await b.cycle(db)
    assert.equal(b.isActive(), false, `cycle ${i}`)
  }
  await b.cycle(db)
  assert.equal(b.isActive(), true)
  assert.equal(db.coll.docs[0].activeNodeName, 'B')
})

test('two standby nodes taking over at once: exactly one becomes active', async () => {
  const db = makeDb(instanceDoc('A'))
  const b = loadNode('B')
  const c = loadNode('C')
  for (let i = 0; i < 6; i++) await Promise.all([b.cycle(db), c.cycle(db)])

  assert.equal([b, c].filter((n) => n.isActive()).length, 1, 'one active node')
  const winner = b.isActive() ? b : c
  assert.equal(db.coll.docs[0].activeNodeName, winner.name)

  // the loser keeps observing the winner's keep-alive and stays inactive
  const loser = winner === b ? c : b
  for (let i = 0; i < 3; i++) {
    await Promise.all([winner.cycle(db), loser.cycle(db)])
    assert.equal(winner.isActive(), true)
    assert.equal(loser.isActive(), false)
  }
})

test('an active node whose ownership was taken deactivates', async () => {
  const db = makeDb(instanceDoc('A'))
  const a = loadNode('A')
  await a.cycle(db)
  assert.equal(a.isActive(), true)

  db.coll.docs[0].activeNodeName = 'B' // e.g. B took over during a network hiccup of A
  await a.cycle(db)
  assert.equal(a.isActive(), false)
  assert.equal(db.coll.docs[0].activeNodeName, 'B', 'A does not overwrite the new owner')
})

test('a missing instance is created and its node activates on the next cycle', async () => {
  const db = makeDb(null)
  const a = loadNode('A')
  await a.cycle(db)
  assert.equal(db.coll.docs.length, 1)
  assert.equal(db.coll.docs[0].activeNodeName, 'A')
  assert.equal(a.isActive(), false)
  await a.cycle(db)
  assert.equal(a.isActive(), true)
})

test('an instance without nodeNames or keep-alive fields is handled', async () => {
  const db = makeDb({ protocolDriver: 'ONVIF', protocolDriverInstanceNumber: 1, enabled: true })
  const b = loadNode('B')
  for (let i = 0; i < 6; i++) await b.cycle(db)
  assert.equal(b.isActive(), true)
  assert.equal(db.coll.docs[0].activeNodeName, 'B')
})
