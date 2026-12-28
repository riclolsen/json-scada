'use strict'

const test = require('node:test')
const assert = require('node:assert/strict')
const { Worker } = require('node:worker_threads')
const http = require('node:http')
const { once } = require('node:events')
const { setTimeout: delay } = require('node:timers/promises')
const jwt = require('jsonwebtoken')
const WebSocket = require('ws')
const { mongoose, user, role } = require('../models')
const config = require('../config/auth.config')
const { attachDisplayStream } = require('./display-stream')

const uri = process.env.JS_TEST_MONGO_URI
const actual = !!process.env.JS_TEST_DISPLAY_GO
const stress = actual || process.env.JS_TEST_DISPLAY_STRESS === '1'
const { startProcessor, verifyProcessor } = require('./display-go-processor')

async function protocolLoad(t, db, phase) {
  const worker = new Worker(require.resolve('./display-protocol-load'), { workerData: db.databaseName })
  try {
    const [stats] = await once(worker, 'message')
    const { acknowledged, ...metrics } = stats
    if (!actual) assert.equal(acknowledged.length, 250)
    t.diagnostic(JSON.stringify({ phase, ...metrics }))
    assert.ok(stats.updatesPerSecond > 3000)
    return stats
  } finally {
    await worker.terminate()
  }
}

const withoutDisplays = actual && process.env.JS_TEST_GO_BASELINE === '1'
test(withoutDisplays ? 'Go processor without display subscriptions' : '50 viewers × 3 displays × 1000 tags, 100 changes/s per display',
  { skip: !uri, timeout: stress ? 90000 : 40000 }, async t => {
    await mongoose.connect(uri, { dbName: 'display_test_' + Date.now(), monitorCommands: true })
    const db = mongoose.connection.db
    const collection = db.collection('realtimeData')
    const server = http.createServer()
    let processor
    const clients = []
    const closeStream = attachDisplayStream(server, () => collection)
    t.after(async () => {
      for (const ws of clients) ws.terminate()
      closeStream()
      server.close()
      await processor?.stop()
      await db.dropDatabase()
      await mongoose.disconnect()
    })
    const roleId = (await role.collection.insertOne({ name: 'view', group1List: ['A'] })).insertedId
    const users = Array.from({ length: 50 }, (_, i) => ({ username: 'user' + i, roles: [roleId] }))
    await user.collection.insertMany(users)
    const docs = Array.from({ length: 3000 }, (_, i) => ({
      _id: i + 1, tag: 'P' + (i + 1), group1: 'A', type: 'analog',
      value: 0, valueJson: '{"ok":true}', timeTag: new Date(),
    }))
    await collection.createIndex({ tag: 1 }, { unique: true })
    await collection.insertMany([...docs, { _id: 3001, tag: 'secret', group1: 'B' }])
    let baseline, loadAt
    if (stress) {
      await collection.insertMany(Array.from({ length: 10000 }, (_, i) => ({
        _id: i + 4000, tag: 'other' + i, group1: 'A', type: 'analog', value: 0,
      })))
      if (actual) {
        processor = await startProcessor(db)
        // Start at the same point in the processor's periodic write cycle.
        loadAt = Date.now() + 5000
        if (withoutDisplays) {
          await delay(loadAt - Date.now())
          const loaded = await protocolLoad(t, db, 'without displays')
          return verifyProcessor(t, db, processor, loaded.total)
        }
      } else {
        baseline = await protocolLoad(t, db, 'without displays')
        await collection.updateMany({ _id: { $lte: 3000 } }, { $set: { value: 0 } })
      }
    }
    let reads = 0, polls = 0, streams = 0
    mongoose.connection.getClient().on('commandStarted', e => {
      if (e.command.find === collection.collectionName) e.command.hint ? polls++ : reads++
      if (e.command.aggregate && e.command.pipeline[0]?.$changeStream) streams++
    })
    server.listen(0, '127.0.0.1')
    await once(server, 'listening')
    const host = '127.0.0.1:' + server.address().port
    const url = 'ws://' + host + '/Invoke/display'
    const headers = i => ({
      cookie: 'x-access-token=' + jwt.sign({ id: users[i]._id }, config.secret, { expiresIn: 60 }),
      origin: 'http://' + host,
    })
    for (const h of [{}, { ...headers(0), origin: 'https://elsewhere.test' }]) {
      const denied = new WebSocket(url, { headers: h })
      await once(denied, 'error')
    }
    const latencies = [], received = []
    const start = Date.now()
    await Promise.all(Array.from({ length: 150 }, async (_, i) => {
      const offset = (i % 3) * 1000
      const keys = docs.slice(offset, offset + 1000).map(d => d.tag)
      keys[0] = String(offset + 1)
      keys.push('secret')
      const ws = new WebSocket(url, { headers: headers(Math.floor(i / 3)) })
      clients.push(ws)
      ws.updates = new Set()
      ws.frames = 0
      ws.on('open', () => ws.send(JSON.stringify({ keys, jsonKeys: [keys[0]] })))
      const [data] = await once(ws, 'message')
      const msg = JSON.parse(data)
      assert.equal(msg.type, 'snapshot')
      assert.equal(msg.points.length, 1000)
      for (const { _Properties: p } of msg.points) {
        assert.ok(p._id > offset && p._id <= offset + 1000)
        assert.equal(p.valueJson, p._id === offset + 1 ? '{"ok":true}' : undefined)
      }
      ws.on('message', data => {
        const msg = JSON.parse(data)
        if (msg.type === 'heartbeat') return
        ws.frames++
        for (const p of msg.points) {
          ws.updates.add(p._Properties._id - offset)
          const now = Date.now()
          latencies.push(now - p.Value.Body)
          if (stress && !actual) received.push([Math.floor((p._Properties._id - offset - 1) / 2), now])
        }
        if (msg.removed.length) ws.removed = msg.removed
      })
    }))
    const startupMs = Date.now() - start
    // One shared snapshot per display, then one whole read per second.
    assert.ok(reads <= 3 * Math.ceil(1 + startupMs / 1000), 'viewers of a display must share its reads')
    if (!actual) {
      const frames = clients.map(ws => ws.frames)
      await collection.updateOne({ _id: 1 }, { $set: { sourceDataUpdate: { valueAtSource: 12 } } })
      await delay(1500)
      assert.deepEqual(clients.map(ws => ws.frames), frames, 'raw driver writes must not reach the viewers')
    }
    const checkBrowser = process.env.JS_TEST_DISPLAY_BROWSER &&
      await require('../../../AdminUI/tools/display-stream.cjs')(t, server, 'http://' + host, headers(0).cookie.split('=')[1])
    if (actual) await delay(Math.max(0, loadAt - Date.now()))
    const loaded = stress ? await protocolLoad(t, db, 'with displays') : null
    const begin = Date.now()
    // Four distinct changes per display every 40 ms. Check every delivery,
    // including the final batch, before testing station reassignment.
    for (let n = 0; !stress && n < 125; n++) {
      await delay(Math.max(0, begin + n * 40 - Date.now()))
      const value = Date.now()
      await collection.bulkWrite(Array.from({ length: 12 }, (_, i) => ({
        updateOne: {
          filter: { _id: 1000 * Math.floor(i / 4) + 4 * n + i % 4 + 1 },
          update: { $set: { value, timeTag: new Date(value) } },
        },
      })))
    }
    for (let i = 0; i < (actual ? 1500 : 100) && clients.some(ws => ws.updates.size < 500); i++) await delay(20)
    const seconds = (loaded?.seconds || 0) + (Date.now() - begin) / 1000
    const fps = Math.min(...clients.map(ws => ws.frames)) / seconds
    latencies.sort((a, b) => a - b)
    t.diagnostic(JSON.stringify({ startupMs, seconds, minBatchesPerSecond: fps,
      p95Ms: latencies[Math.floor(latencies.length * 0.95)], deliveries: latencies.length, reads, polls }))
    for (const ws of clients) {
      assert.equal(ws.updates.size, 500)
      assert.ok([...ws.updates].every(id => id >= 1 && id <= 500))
    }
    assert.equal(latencies.length, 75000)
    if (checkBrowser) await checkBrowser(seconds, collection, loaded?.acknowledged)
    if (actual) await verifyProcessor(t, db, processor, loaded.total)
    if (stress && !actual) {
      assert.ok(loaded.rawToProcessedP95Ms < baseline.rawToProcessedP95Ms + 10, 'processor delay increased by 10 ms or more')
      const afterWrite = received.map(([batch, now]) => now - loaded.acknowledged[batch]).sort((a, b) => a - b)
      const displayP95Ms = afterWrite[Math.floor(afterWrite.length * 0.95)]
      t.diagnostic(JSON.stringify({ displayAfterAckP95Ms: displayP95Ms }))
      assert.ok(displayP95Ms < 100, 'display delivery took more than one 10 Hz frame after write acknowledgement')
    }
    assert.ok(fps >= 10)
    assert.equal(streams, 0)
    await collection.updateOne({ _id: 1 }, { $set: { group1: 'B' } })
    for (let i = 0; i < 100 && !clients[0].removed; i++) await delay(20)
    assert.deepEqual(clients[0].removed, [1])
    assert.equal(clients[1].removed, undefined)

    // Changes the timeTag poll cannot see arrive with the next whole read:
    // an acknowledgement, and a write older than the overlap. A timeTag in
    // the future must not delay the changes of the other points.
    const seen = clients[1]
    const until = async (id, check, ms) => {
      const signal = AbortSignal.timeout(ms)
      for (;;) {
        const [data] = await once(seen, 'message', { signal })
        const row = JSON.parse(data).points?.find(p => p._Properties._id === id)
        if (row && check(row)) return
      }
    }
    const change = async (id, set, check, ms) => {
      const received = until(id, check, ms)
      const begin = Date.now()
      await collection.updateOne({ _id: id }, { $set: set })
      await received
      return Date.now() - begin
    }
    const ackMs = await change(1800, { alarmed: true }, p => p._Properties.alarmed, 2000)
    const lateMs = await change(1801, { value: 7, timeTag: new Date(Date.now() - 60000) }, p => p.Value.Body === 7, 2000)
    await change(1802, { value: 8, timeTag: new Date(Date.now() + 3600000) }, p => p.Value.Body === 8, 2000)
    const quick = []
    for (let i = 1; i <= 10; i++)
      quick.push(await change(1803, { value: i, timeTag: new Date() }, p => p.Value.Body === i, 2000))
    t.diagnostic(JSON.stringify({ ackMs, lateMs, quickMaxMs: Math.max(...quick) }))
    assert.ok(Math.max(...quick) < 500, 'a future timeTag hid later changes')

    // Join while the feed runs. Include a tag which will only become visible
    // after a rename.
    const late = new WebSocket(url, { headers: headers(1) })
    clients.push(late)
    late.on('open', () => late.send(JSON.stringify({ keys: ['P888', 'new-name'] })))
    const next = async () => JSON.parse((await once(late, 'message'))[0])
    const snapshot = await next()
    assert.equal(snapshot.type, 'snapshot')
    assert.deepEqual(snapshot.points.map(p => p.NodeId.Id), ['P888'])
    const renamed = next()
    await collection.updateOne({ _id: 3001 }, { $set: { group1: 'A', tag: 'new-name' } })
    assert.equal((await renamed).points[0].NodeId.Id, 'new-name')
    const changed = next()
    await collection.updateOne({ _id: 3001 }, { $set: { value: 456 } })
    assert.equal((await changed).points[0].Value.Body, 456)
    const deleted = next()
    await collection.deleteOne({ _id: 3001 })
    assert.deepEqual((await deleted).removed, [3001])

    // A change of permissions must invalidate all three subscriptions of
    // that session, without disturbing another viewer of the same displays.
    const closed = Promise.all(clients.slice(0, 3).map(ws => once(ws, 'close')))
    await user.collection.updateOne({ _id: users[0]._id }, { $inc: { tokenVersion: 1 } })
    await closed
    assert.equal(clients[3].readyState, WebSocket.OPEN)
  })
