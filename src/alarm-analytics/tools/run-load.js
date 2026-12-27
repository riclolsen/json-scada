/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

// Load and failure test of the chatter control on the real chain, in real
// time (about 13 minutes for all parts): the service and the driver gate with nothing wrong,
// chattering points observed and enforced, the driver and the service killed,
// entries that expire, and the release. Uses only its own disposable
// containers, on loopback ports. See ../README.md.
//
//   node run-load.js [--parts baseline,observe,enforce,expiry] [--points 10000] [--repeat 4] [--rates 1000,2500] [--queue] [--keep]

'use strict'

const fs = require('node:fs')
const path = require('node:path')
const { parseArgs } = require('node:util')

const { Chain, HERE, WORK, MONGO, docker, tagDoc, sleep, waitFor } = require('./chain')

const { values: opts } = parseArgs({
  options: {
    points: { type: 'string', default: '10000' },
    repeat: { type: 'string', default: '4' },
    rates: { type: 'string', default: '1000,2500' },
    parts: { type: 'string', default: 'baseline,observe,enforce,expiry' },
    queue: { type: 'boolean', default: false },
    keep: { type: 'boolean', default: false },
  },
})

const ANALOG = Number(opts.points)
const DIGITAL = 41
const NORMAL = 2000 // values per second beside the chattering
const PER_POINT = 50 // changes per second of a chattering point
const GROUP = 10 // chattering points at a time
const WARMUP = 5
const MEASURE = 10
const PROTECTED = ANALOG + DIGITAL // chatters too, with priority 0

// digital points of the parts of the test
const set = (n) => Array.from({ length: GROUP }, (_, i) => ANALOG + 1 + n * GROUP + i)
const OBSERVED = set(0)
const ENFORCED = set(1)
const EXPIRING = set(2).slice(0, 1)

const tagOf = (id) => `LOAD-${id}`
const chain = new Chain(path.join(WORK, 'load-' + opts.parts.replaceAll(',', '-') + (opts.queue ? '-queue' : '')), { queue: opts.queue })
const rows = []
const checks = []
const facts = {}

function check(what, ok, detail = '') {
  checks.push({ what, ok: !!ok, detail })
  console.log(`${ok ? 'ok    ' : 'FAILED'} ${what}${detail === '' ? '' : ': ' + detail}`)
}

function points() {
  const out = []
  for (let i = 1; i <= ANALOG + DIGITAL; i++) {
    const digital = i > ANALOG
    out.push({ id: i, ioa: i, tag: tagOf(i), digital, group1: 'LOAD' + (i % 20), initial: digital ? 0 : 100,
      priority: i === PROTECTED ? 0 : 4, alarmState: digital ? 1 : -1 })
  }
  return out
}

// script makes the points toggle for some seconds. Those of on end in 1.
function script(ids, seconds, perSecond, on = [], start = 0) {
  const out = []
  const step = 1000 / perSecond
  ids.forEach((ioa, k) => {
    const n = Math.floor(seconds * perSecond / 2) * 2 + (on.includes(ioa) ? 1 : 0)
    for (let i = 0; i < n; i++) {
      const ms = start + Math.round(i * step + (k * step) / ids.length)
      out.push({ ms, src: ms, ioa, v: i % 2 ? 0 : 1 })
    }
  })
  return out
}

async function play(events) {
  events.sort((a, b) => a.ms - b.ms)
  const r = await chain.control('/play', events.map((e) => JSON.stringify(e)).join('\n'))
  return new Date(r.start)
}

const played = (seconds) => waitFor('the end of the script', async () => !(await chain.control('/stats')).playing, seconds)

async function setPolicy(mode, quietMinutes = 1) {
  await chain.db.collection('alarmPolicies').replaceOne({ name: 'load' }, {
    name: 'load', enabled: true, order: 1, match: {}, mode, maxLevel: 2,
    chatter: { changes: 5, analogChanges: 60, windowSeconds: 60, quietMinutes }, throttleSeconds: 10,
  }, { upsert: true })
}

async function startService(mode) {
  await setPolicy(mode)
  chain.startService()
  await sleep(6000)
  chain.check()
}

// changeStreams counts the open ones of the server.
async function changeStreams() {
  const r = await chain.client.db('admin').aggregate([
    { $currentOp: { allUsers: true, idleCursors: true } },
    { $match: { 'cursor.originatingCommand.pipeline.0.$changeStream': { $exists: true } } },
  ]).toArray()
  return r.length
}

// mongoCpu is the CPU time used by the container so far, in seconds.
async function mongoCpu() {
  const t = await docker('exec', MONGO.name, 'cat', '/sys/fs/cgroup/cpu.stat')
  return Number(/usage_usec (\d+)/.exec(t)[1]) / 1e6
}

// detection runs the query of the service and gives its time in ms.
async function detection() {
  const sql = fs.readFileSync(path.join(HERE, 'internal', 'chatter', 'batches.sql'), 'utf8')
    .replace(/--.*$/gm, '').replaceAll('$1', "(now() - interval '10 s')").replaceAll('$2', 'now()')
  return JSON.parse(await chain.psql('-c', `EXPLAIN (ANALYZE, FORMAT JSON) ${sql}`))[0]['Execution Time']
}

async function measure(name, rate) {
  await chain.control('/rate?v=' + rate)
  await sleep(WARMUP * 1000)
  const sent = (await chain.control('/stats')).sent
  await chain.metrics('/metrics/reset')
  const t0 = Date.now()
  const cpu0 = await mongoCpu()
  await sleep(MEASURE * 1000)
  const cpu = (await mongoCpu()) - cpu0
  const m = await chain.metrics()
  const seconds = (Date.now() - t0) / 1000
  const row = {
    case: name,
    'sent/s': Math.round(((await chain.control('/stats')).sent - sent) / seconds),
    'processed/s': Math.round(m.counters.changesProcessed / m.windowSec),
    'p50 ms': m.latencyMs.endToEnd.p50Ms, 'p90 ms': m.latencyMs.endToEnd.p90Ms, 'p99 ms': m.latencyMs.endToEnd.p99Ms,
    'mongod CPU %': Math.round(cpu * 100 / seconds), 'detection ms': Math.round(await detection()),
    'SQL files waiting': chain.waitingSql(), dropped: m.counters.droppedOnBackpressure || 0,
  }
  rows.push(row)
  console.log(JSON.stringify(row))
  return row
}

// passed is the number of hist rows of the points between two times.
async function passed(ids, from, to) {
  await waitFor('the historian', async () => (await chain.psql('-c',
    `SELECT max(time_tag) > '${to.toISOString()}'::timestamptz + interval '1 s' FROM hist`)) === 't', 60)
  const tags = ids.map((i) => `'${tagOf(i)}'`).join(',')
  return Number(await chain.psql('-c', `SELECT count(*) FROM hist WHERE tag IN (${tags})
    AND time_tag > '${from.toISOString()}' AND time_tag <= '${to.toISOString()}'`))
}

const entries = (ids, filter = {}) => chain.db.collection('pointSuppressions').find({ _id: { $in: ids }, ...filter }).toArray()

async function valuesEqual(ids) {
  const sent = await chain.control('/values')
  const docs = await chain.db.collection('realtimeData').find({ _id: { $in: ids } }).project({ value: 1 }).toArray()
  return docs.length === ids.length && docs.every((d) => Number(d.value) === sent[String(d._id)])
}

const after = (ms) => sleep(Math.max(0, ms - Date.now()))

// drained waits until the processor has no backlog, so that one part does not
// slow down the next.
async function drained() {
  await chain.control('/rate?v=0')
  const processed = async () => {
    const [m, s] = [await chain.metrics(), await chain.control('/stats')]
    return m.counters.changesProcessed + '/' + s.sent
  }
  let last = ''
  for (let same = 0; same < 3; await sleep(1000)) {
    const now = await processed()
    same = now === last ? same + 1 : 0
    last = now
  }
  await chain.loaded()
}

async function nothingWrong() {
  for (let i = 0; i < Number(opts.repeat); i++)
    // the order changes, so that a slow drift of the machine is not taken for a difference
    for (const on of i % 2 ? [true, false] : [false, true]) {
      if (on) await startService('enforce')
      facts[on ? 'streamsOn' : 'streamsOff'] = await changeStreams()
      for (const rate of opts.rates.split(',').map(Number)) await measure(`service ${on ? 'on' : 'off'}, ${rate}/s`, rate)
      if (on) await chain.stop(chain.service)
    }
  check('change streams with the service on = off', facts.streamsOn === facts.streamsOff, `${facts.streamsOn}, ${facts.streamsOff}`)
  const acts = await chain.db.collection('suppressionLog').countDocuments({})
  check('nothing found when nothing is wrong', acts === 0, `${acts} actions`)
}

async function observed() {
  await startService('observe')
  await measure(`no chattering, ${NORMAL}/s`, NORMAL)
  await play(script(OBSERVED, 40, PER_POINT))
  await sleep(20000)
  await measure('10 chattering, observe', NORMAL)
  await played(30)
  check('observe: no entry', (await entries(OBSERVED)).length === 0)
  const log = await chain.db.collection('suppressionLog').distinct('pointKey', { action: 'throttle', observed: true })
  check('observe: every point is reported', OBSERVED.every((i) => log.includes(i)), `${log.length}`)
  await chain.stop(chain.service)
}

async function enforced() {
  await startService('enforce')
  const db = chain.db
  await measure(`no chattering, ${NORMAL}/s`, NORMAL)
  const on = ENFORCED.slice(0, 5)
  const seconds = 240
  const t0 = await play([...script(ENFORCED, seconds, PER_POINT, on), ...script([PROTECTED], seconds, 1)])
  await waitFor('the throttling', async () => (await entries(ENFORCED)).length === GROUP, 60)
  const last = Math.max(...(await entries(ENFORCED)).map((e) => e.since.getTime()))
  facts.throttleSeconds = (last - t0) / 1000
  check('all are throttled within 30 s', facts.throttleSeconds <= 30, `${facts.throttleSeconds.toFixed(1)} s`)
  await waitFor('the driver to apply them', async () => {
    const c = await db.collection('protocolConnections').findOne({})
    return c.stats?.suppressedPoints?.length === GROUP
  }, 30)
  // what came before the throttling is still waiting in the processor
  await waitFor('the normal latency', async () => {
    await chain.metrics('/metrics/reset')
    await sleep(2000)
    return (await chain.metrics()).latencyMs.endToEnd.p50Ms < 1000
  }, 150)
  facts.recoverySeconds = (Date.now() - last) / 1000
  console.log(`latency back to normal ${Math.round(facts.recoverySeconds)} s after the throttling`)
  const calm = new Date()
  await measure('10 chattering, throttled', NORMAL)
  let to = new Date(calm.getTime() + 15000)
  let n = await passed(ENFORCED, calm, to)
  check('throttled: 7,500 changes in 15 s become about 15', n <= 30, `${n}`)
  n = await passed(ENFORCED, t0, to)
  facts.floodSeconds = n / (GROUP * PER_POINT)
  check('the flood is cut within 30 s', facts.floodSeconds <= 30, `${facts.floodSeconds.toFixed(1)} s of changes passed`)

  console.log('killing the driver')
  await chain.stop(chain.driver, 'SIGKILL')
  await chain.startDriver()
  const back = new Date()
  await sleep(20000)
  n = await passed(ENFORCED, back, new Date(back.getTime() + 20000))
  check('a new driver throttles from its start', n <= 60, `${n} in 20 s`)

  await waitFor('the shelving', async () => (await entries(ENFORCED, { level: 2, applying: { $ne: true } })).length === GROUP, 200)
  facts.shelveSeconds = (Date.now() - t0) / 1000
  const disabled = await db.collection('realtimeData').countDocuments({ _id: { $in: ENFORCED }, alarmDisabled: true })
  check('all are shelved, alarms disabled', disabled === GROUP, `after ${Math.round(facts.shelveSeconds)} s`)
  await measure('10 chattering, shelved', NORMAL)
  const alarmsAt = new Date()

  console.log('killing the service')
  await chain.stop(chain.service, 'SIGKILL')
  await after(t0.getTime() + seconds * 1000 + 1000)
  to = new Date()
  n = await passed(ENFORCED, new Date(to - 20000), to)
  check('the drivers go on without the service', n <= 15, `${n} in 20 s`)
  chain.startService()

  await waitFor('the release', async () => (await entries(ENFORCED)).length === 0, 400)
  facts.releaseSeconds = (Date.now() - t0) / 1000 - seconds
  console.log(`released ${Math.round(facts.releaseSeconds)} s after the end`)
  await sleep(6000)
  check('the final values arrived', await valuesEqual(ENFORCED))
  const pts = await db.collection('realtimeData').find({ _id: { $in: ENFORCED } }).toArray()
  check('alarms are enabled again', pts.every((p) => p.alarmDisabled === false))
  check('the points left in alarm are alarmed', pts.filter((p) => on.includes(p._id)).every((p) => p.alarmed))
  const alarms = db.collection('alarmsData')
  const raised = await alarms.find({ pointKey: { $in: ENFORCED }, active: true }).toArray()
  check('one active alarm for each of them, none for the others',
    raised.length === on.length && on.every((i) => raised.some((a) => Number(a.pointKey) === i)), `${raised.length}`)
  const during = await alarms.countDocuments({ pointKey: { $in: ENFORCED }, timeTag: { $gt: alarmsAt }, _id: { $nin: raised.map((a) => a._id) } })
  check('no other alarm since the shelving', during === 0, `${during}`)

  // the alarm of the service against the one of the processor
  const other = await alarms.findOne({ pointKey: on[0], active: false, value: 1 })
  const shape = (d) => Object.entries(d).filter(([k]) => k !== '_id' && !/^(timeTag|ack|active|ended|end)/i.test(k))
    .map(([k, v]) => `${k}:${v instanceof Date ? 'date' : JSON.stringify(v)}`).sort().join(' ')
  const mine = raised.find((a) => Number(a.pointKey) === on[0])
  check('the raised alarm is like those of the processor', mine && other && shape(mine) === shape(other))
  if (mine && other && shape(mine) !== shape(other)) console.log(shape(mine) + '\n' + shape(other))

  check('the protected point is not touched', (await entries([PROTECTED])).length === 0)
  const reports = await db.collection('suppressionLog').countDocuments({ pointKey: PROTECTED, action: 'report' })
  check('the protected point is reported', reports > 0, `${reports}`)
  n = await db.collection('soeData').countDocuments({ tag: tagOf(PROTECTED),
    timeTagAtSource: { $gte: t0, $lt: new Date(t0.getTime() + 20000) } })
  check('every change of the protected point is in the event list', n === 20, `${n} in 20 s`)
  await chain.stop(chain.service)
}

// An entry that nobody renews ends in the driver by itself.
async function expiry() {
  const db = chain.db
  const src = await db.collection('realtimeData').findOne({ _id: EXPIRING[0] })
  const until = new Date(Date.now() + 25000)
  await db.collection('pointSuppressions').insertOne({
    _id: src._id, tag: src.tag, type: 'digital', group1: src.group1,
    protocolSourceConnectionNumber: src.protocolSourceConnectionNumber,
    protocolSourceCommonAddress: src.protocolSourceCommonAddress,
    protocolSourceObjectAddress: src.protocolSourceObjectAddress, level: 1, scanMode: 'throttled', intervalSeconds: 10,
    setAlarmDisabled: false, operatorSet: false, by: 'auto', reason: 'test', policy: '', changes: 0,
    since: new Date(), until, needsReview: false,
  })
  await db.collection('protocolDriverInstances').updateOne({ protocolDriver: 'IEC60870-5-104' }, { $inc: { scanRevision: 1 } })
  await sleep(9000)
  const t0 = await play(script(EXPIRING, 40, 10))
  await played(60)
  const before = await passed(EXPIRING, t0, new Date(until - 1000))
  const afterwards = await passed(EXPIRING, new Date(until.getTime() + 2000), new Date(until.getTime() + 12000))
  check('an entry limits the traffic until it expires, without the service', before <= 5 && afterwards >= 90,
    `${before} before, ${afterwards} in 10 s after`)
  await db.collection('pointSuppressions').deleteOne({ _id: src._id })
}

async function main() {
  process.on('SIGINT', async () => {
    await chain.close(opts.keep)
    process.exit(130)
  })
  await chain.build('alarm-analytics')
  try {
    const db = await chain.startDatabases()
    const all = points()
    for (let i = 0; i < all.length; i += 5000) await db.collection('realtimeData').insertMany(all.slice(i, i + 5000).map(tagDoc))
    await chain.startLoadgen(ANALOG, DIGITAL, '-rate-analog-only')
    await chain.control('/initial', JSON.stringify(Object.fromEntries(all.map((p) => [p.ioa, p.initial]))))
    await chain.startProcessing()
    await chain.startDriver()
    await sleep(5000)
    const parts = { baseline: nothingWrong, observe: observed, enforce: enforced, expiry }
    for (const part of opts.parts.split(',')) {
      await parts[part]()
      await drained()
    }
    chain.check()
    check('all final values are right', await valuesEqual(all.map((p) => p.id)))
    check('nothing was dropped', rows.every((r) => r.dropped === 0))
    check('the detection query stays below 1 s', rows.every((r) => r['detection ms'] < 1000))
  } finally {
    await chain.close(opts.keep)
  }
  const keys = Object.keys(rows[0] || {})
  const table = [keys, keys.map(() => '---'), ...rows.map((r) => keys.map((k) => r[k]))].map((r) => `| ${r.join(' | ')} |`).join('\n')
  console.log('\n' + table)
  fs.writeFileSync(path.join(chain.dir, 'results.json'), JSON.stringify({ options: opts, rows, checks, facts }, null, 2))
  fs.writeFileSync(path.join(chain.dir, 'results.md'), table + '\n')
  if (checks.some((c) => !c.ok)) process.exitCode = 1
}

main().catch((e) => {
  console.error(`failed: ${e.message}\nlogs in ${chain.dir}`)
  process.exitCode = 1
})
