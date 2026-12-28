'use strict'

// Optional integration fixture. The real processor gets a private database
// and SQL spool. The load generator writes only raw source updates.
const assert = require('node:assert/strict')
const { spawn } = require('node:child_process')
const { mkdtemp, writeFile, rm } = require('node:fs/promises')
const { join, resolve } = require('node:path')
const { tmpdir } = require('node:os')
const { once } = require('node:events')
const { setTimeout: delay } = require('node:timers/promises')

async function startProcessor(db) {
  await db.createCollection('hist', { timeseries: { timeField: 'timeTag', metaField: 'tag' } })
  const rt = db.collection('realtimeData')
  await rt.updateMany({}, { $set: {
    origin: 'supervised', kconv1: 1, kconv2: 0, updatesCnt: 0,
    historianPeriod: 0, historianDeadBand: 0, invalid: false, alarmDisabled: false,
    isEvent: false, alarmRange: 0, invalidDetectTimeout: 60000,
  } })
  await rt.insertOne({
    _id: 3002, tag: 'breaker', group1: 'A', type: 'digital', origin: 'supervised',
    value: 0, updatesCnt: 0, isEvent: false, invalid: false, alarmState: 2,
    alarmDisabled: false, historianPeriod: 0, eventTextTrue: 'ON', eventTextFalse: 'OFF',
    stateTextTrue: 'ON', stateTextFalse: 'OFF', timeTag: new Date(),
  })
  const dir = await mkdtemp(join(tmpdir(), 'display-go-'))
  const cfg = join(dir, 'json-scada.json')
  const nodeName = db.databaseName
  const port = process.env.JS_TEST_GO_METRICS_PORT || '18092'
  await writeFile(cfg, JSON.stringify({
    nodeName, mongoConnectionString: process.env.JS_TEST_MONGO_URI, mongoDatabaseName: db.databaseName,
  }), { mode: 0o600 })
  const child = spawn(resolve(process.env.JS_TEST_DISPLAY_GO), ['1', '1', cfg], {
    cwd: dir,
    env: {
      PATH: process.env.PATH,
      JS_CSDATAPROC_CS_BATCH_LOOKUP: process.env.JS_TEST_BATCH_LOOKUP === '1' ? 'true' : 'false',
      JS_CSDATAPROC_SQL_FILES_PATH: dir + '/', JS_CSDATAPROC_METRICS_PORT: port,
    },
  })
  let log = ''
  for (const output of [child.stdout, child.stderr])
    output.on('data', data => { log = (log + data).slice(-3000) })
  const closed = new Promise(done => child.once('close', done))
  const stop = async () => {
    child.kill()
    await closed
    await rm(dir, { recursive: true, force: true })
  }
  const metrics = async () => {
    const result = await fetch('http://127.0.0.1:' + port + '/metrics', { signal: AbortSignal.timeout(2000) })
    const m = await result.json()
    assert.equal(m.nodeName, nodeName)
    return m
  }
  try {
    await once(child, 'spawn')
    for (let i = 0; i < 100 && child.exitCode === null; i++) {
      await delay(200)
      const m = await metrics().catch(() => null)
      if (m?.processActive) return { stop, metrics }
    }
    throw new Error('Go processor did not activate: ' + log)
  } catch (err) {
    await stop()
    throw err
  }
}

async function verifyProcessor(t, db, processor, total) {
  let m
  for (let i = 0; i < 120; i++) {
    m = await processor.metrics()
    if (m.counters.histDocsWritten >= total && m.counters.soeInserted >= 50) break
    await delay(250)
  }
  const rt = db.collection('realtimeData')
  const wrong = await rt.countDocuments({ _id: { $gt: 0 }, 'sourceDataUpdate.batch': { $exists: true },
    $expr: { $ne: ['$value', '$sourceDataUpdate.valueAtSource'] } })
  const hist = await db.collection('hist').countDocuments({ tag: /^(P\d+|other\d+|breaker)$/ })
  const alarms = await db.collection('alarmsData').find({ tag: 'breaker' }).sort({ timeTagAtSource: 1 }).toArray()
  const soe = await db.collection('soeData').find({ tag: 'breaker' }).sort({ timeTagAtSource: 1 }).toArray()
  t.diagnostic(JSON.stringify({ processor: m.version, batch: process.env.JS_TEST_BATCH_LOOKUP === '1',
    counters: m.counters, endToEndMs: m.latencyMs.endToEnd, wrong, hist, alarms: alarms.length, soe: soe.length }))
  assert.equal(wrong, 0)
  assert.equal(hist, total)
  assert.equal(m.counters.droppedOnBackpressure, 0)
  assert.equal(m.counters.errors, 0)
  const states = Array.from({ length: 50 }, (_, i) => 1 - i % 2)
  assert.deepEqual(alarms.map(a => a.value), states)
  assert.deepEqual(soe.map(e => e.eventText), states.map(v => v ? 'ON' : 'OFF'))
}

module.exports = { startProcessor, verifyProcessor }
