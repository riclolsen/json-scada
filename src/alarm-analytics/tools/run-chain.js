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

// Plays a simulated scenario through the real chain, in real time: IEC 104
// load generator -> iec104client -> MongoDB -> cs_data_processor (Go) ->
// process_pg_sql -> TimescaleDB. Then compares alarmsData and hist with the
// memory model (simrun check). Uses only its own disposable containers, on
// loopback ports; it takes no address of a server. See ../README.md.
//
//   node run-chain.js [--site demo] [--scenario trip-chatter] [--seed 1] [--keep]
//     [--service]  run the alarm-analytics service too, and compare its incidents
//     [--kill]     and kill it when it has written an incident, for 15 s
// JSALARM_SLOT=1, 2, ... in the environment lets several runs go at once.

'use strict'

const fs = require('node:fs')
const path = require('node:path')
const { parseArgs } = require('node:util')

const { Chain, HERE, WORK, CONNECTION, tagDoc, sleep, waitFor } = require('./chain')

const { values: opts } = parseArgs({
  options: {
    site: { type: 'string', default: 'demo' },
    scenario: { type: 'string', default: 'trip-chatter' },
    seed: { type: 'string', default: '1' },
    keep: { type: 'boolean', default: false },
    service: { type: 'boolean', default: false },
    kill: { type: 'boolean', default: false },
  },
})

async function main() {
  const run = path.join(WORK, `${opts.scenario}-${opts.site}-${opts.seed}`)
  const chain = new Chain(run)
  process.on('SIGINT', async () => {
    await chain.close(opts.keep)
    process.exit(130)
  })
  const service = opts.service || opts.kill
  await chain.build('simrun', ...(service ? ['alarm-analytics'] : []))
  const simrun = (...args) => chain.exec('simrun', args, { cwd: HERE })
  console.log(await simrun('export', '-site', opts.site, '-scenario', opts.scenario, '-seed', opts.seed, '-out', run))
  const lines = (f) => fs.readFileSync(path.join(run, f), 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l))
  const points = lines('points.jsonl')
  const { lengthMs } = lines('answer.json')[0]
  try {
    const db = await chain.startDatabases()
    await db.collection('realtimeData').insertMany(points.map(tagDoc))
    const analog = points.filter((p) => !p.digital).length
    await chain.startLoadgen(analog, points.length - analog)
    await chain.control('/initial', JSON.stringify(Object.fromEntries(points.map((p) => [p.ioa, p.initial]))))
    await chain.startProcessing()
    await chain.startDriver()
    await sleep(5000)
    const early = await db.collection('alarmsData').countDocuments({})
    if (early) console.log(`${early} alarms from the interrogation, ignored`)

    const { start: t0text, events } = await chain.control('/play', fs.readFileSync(path.join(run, 'samples.jsonl')))
    const t0 = new Date(t0text)
    console.log(`playing ${events} samples in ${Math.round(lengthMs / 1000)} s of real time`)
    let killed = !opts.kill
    if (service) chain.startService()
    await waitFor('the end of the script', async () => {
      if (!killed && (await db.collection('alarmIncidents').countDocuments({}))) {
        killed = true
        await chain.stop(chain.service, 'SIGKILL')
        console.log('service killed after its first incident')
        await sleep(15000)
        chain.startService()
      }
      chain.check()
      return !(await chain.control('/stats')).playing
    }, lengthMs / 1000 + 60)
    const { played } = await chain.control('/stats')
    if (played !== events) throw new Error(`only ${played} of ${events} samples were sent`)
    await sleep(5000)
    await chain.loaded()
    await sleep(2000)

    const ms = (d) => (d ? d.getTime() - t0.getTime() : undefined)
    const alarms = await db.collection('alarmsData').find({ timeTag: { $gte: t0 } }).sort({ timeTag: 1, _id: 1 }).toArray()
    const write = (f, rows) => fs.writeFileSync(path.join(run, f), rows.map((r) => JSON.stringify(r) + '\n').join(''))
    write('real-alarms.jsonl', alarms.map((a) => ({
      point: Number(a.pointKey), value: Number(a.value), range: Number(a.alarmRange || 0), active: a.active,
      ms: ms(a.timeTag), src: ms(a.timeTagAtSource),
    })))
    const at = new Map(alarms.map((a, i) => [String(a._id), i]))
    write('real-start.jsonl', [{ start: t0text }])
    if (service)
      write('real-incidents.jsonl', (await db.collection('alarmIncidents').find({ status: { $ne: 'merged' }, kind: 'event' }).toArray())
        .map((d) => ({
          title: d.title, flood: d.mayHoldOthers, alarms: d.alarmIds.map((id) => at.get(String(id)) ?? -1),
          causes: d.causes.map((c) => ({ point: Number(c.pointKey), confidence: c.confidence })),
        })))
    const end = new Date().toISOString()
    write('real-hist.jsonl', (await chain.psql('-c', `SELECT json_build_object('tag', tag,
      'us', round(extract(epoch FROM time_tag - '${t0text}'::timestamptz) * 1000000)::bigint, 'v', value,
      'src', round(extract(epoch FROM time_tag_at_source - '${t0text}'::timestamptz) * 1000)::bigint, 'flags', flags::int)
      FROM hist WHERE time_tag > '${t0text}' AND time_tag <= '${end}' ORDER BY time_tag, tag`)).split('\n').filter(Boolean).map((l) => JSON.parse(l)))
    const sql = fs.readFileSync(path.join(HERE, 'internal', 'chatter', 'batches.sql'), 'utf8')
    const out = await chain.psql('-q', '-c', `PREPARE q(timestamptz, timestamptz) AS SELECT row_to_json(x) FROM (${sql}) x`,
      '-c', `EXECUTE q('${t0text}', '${end}')`)
    write('real-batches.jsonl', out.split('\n').filter(Boolean).map((l) => JSON.parse(l)))
    write('final-values.jsonl', (await db.collection('realtimeData').find({ protocolSourceConnectionNumber: CONNECTION })
      .project({ value: 1, alarmed: 1, alarmRange: 1 }).toArray()).map((d) => ({ point: d._id, value: Number(d.value) })))
  } finally {
    await chain.close(opts.keep)
  }
  try {
    console.log(await simrun('check', '-dir', run))
  } catch (e) {
    console.log((e.stdout || '') + (e.stderr || e.message))
    process.exitCode = 1
  }
}

main().catch((e) => {
  console.error('failed: ' + e.message + `\nlogs in ${WORK}`)
  process.exitCode = 1
})
