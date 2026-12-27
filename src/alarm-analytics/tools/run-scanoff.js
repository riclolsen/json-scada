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


// Checks that a point with its scan off stays off, in the real chain with
// autoCreateTags: through a restart of the driver and a takeover by another
// node, and that it returns with its current value as the same tag. The
// suppression is requested with the code of server_realtime_auth. Uses only
// its own disposable containers. See ../README.md. Takes about 3 minutes.
//
//   node run-scanoff.js [--keep]

'use strict'

const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')

const { Chain, WORK, CONNECTION, sleep, waitFor } = require('./chain')

const SERVER = path.resolve(__dirname, '..', '..', 'server_realtime_auth')
const { MongoClient } = require(path.join(SERVER, 'node_modules', 'mongodb'))
const Suppression = require(path.join(SERVER, 'app', 'services', 'point-suppression.js'))

const ANALOG = 20
const DIGITAL = 20
const RATE = 80 // values per second: 2 of each point
const RIGHTS = { controlScan: true, disableAlarms: true, group1List: [] }
const INSTANCE = { protocolDriver: 'IEC60870-5-104' }
const step = (text) => console.log(new Date().toISOString().slice(11, 19), text)

async function main() {
  const chain = new Chain(path.join(WORK, 'scanoff'))
  let client
  const close = async () => {
    if (client) await client.close()
    await chain.close(process.argv.includes('--keep'))
  }
  process.on('SIGINT', () => close().finally(() => process.exit(130)))
  await chain.build('alarm-analytics')
  try {
    const db = await chain.startDatabases()
    const tags = db.collection('realtimeData')
    const ofSim = { protocolSourceConnectionNumber: CONNECTION }
    await db.collection('protocolConnections').updateOne({}, { $set: { autoCreateTags: true } })
    await db.collection('protocolDriverInstances').updateOne(INSTANCE, { $set: { nodeNames: ['mainNode', 'secondNode'] } })
    const second = path.join(chain.dir, 'second.json')
    fs.writeFileSync(second, JSON.stringify({ ...JSON.parse(fs.readFileSync(chain.cfg, 'utf8')), nodeName: 'secondNode' }))

    await chain.startLoadgen(ANALOG, DIGITAL)
    await chain.startProcessing()
    chain.startService()
    await chain.startDriver()
    await waitFor('the tags', async () => (await tags.countDocuments({ ...ofSim, invalid: false })) === ANALOG + DIGITAL, 60)
    await chain.control('/rate?v=' + RATE)
    const names = async () => (await tags.find(ofSim, { projection: { tag: 1 } }).sort({ _id: 1 }).toArray()).map((d) => [d._id, d.tag])
    const created = await names()
    const point = (ioa) => tags.findOne({ ...ofSim, protocolSourceObjectAddress: ioa })
    // one of each type, and one that stays on
    const off = [await point(1), await point(ANALOG + 1)]
    const on = await point(2)
    step(`${created.length} tags created by the driver, scan off: ${off.map((p) => p.tag).join(', ')}`)

    client = await MongoClient.connect(chain.mongoUrl)
    const serverDb = client.db(db.databaseName)
    await waitFor('the service', async () => (await Suppression.serviceState(serverDb)).running, 60)
    // the driver tells that it can
    await waitFor('the stats', async () => (await db.collection('protocolConnections').findOne({})).stats?.scanOff === true, 60)
    for (const p of off) {
      const ask = { pointKey: p._id, level: 3, minutes: 60, reason: 'test' }
      // the driver creates its tags with priority 0
      assert.equal((await Suppression.suppressPoint(serverDb, ask, 'ann', RIGHTS)).confirm, 'priority 0')
      assert.equal((await Suppression.suppressPoint(serverDb, { ...ask, confirmed: true }, 'ann', RIGHTS)).ok, true)
    }

    const isOff = async () => (await tags.countDocuments({ _id: { $in: off.map((p) => p._id) }, invalid: true })) === off.length
    await waitFor('the scan off', isOff, 30)
    await sleep(8000) // the driver repeats the mark
    const state = async () => (await tags.find({ _id: { $in: off.map((p) => p._id) } }).sort({ _id: 1 }).toArray())
      .map((d) => ({ value: d.value, invalid: d.invalid, updatesCnt: d.updatesCnt, timeTag: d.timeTag }))
    const frozen = await state()
    step('the points are invalid')

    // stays checks that nothing arrives for the points for some seconds,
    // while the others go on
    const stays = async (when) => {
      const before = await point(on.protocolSourceObjectAddress)
      await sleep(10000)
      chain.check()
      assert.deepEqual((await state()).map((s) => [s.value, s.invalid]), frozen.map((s) => [s.value, s.invalid]), when)
      const after = await point(on.protocolSourceObjectAddress)
      assert.ok(!after.invalid && after.updatesCnt - before.updatesCnt >= 5,
        `${when}: ${on.tag} got ${after.updatesCnt - before.updatesCnt} updates in 10 s`)
      assert.deepEqual(await names(), created, when + ': other tags')
      step(`${when}: still off, ${on.tag} got ${after.updatesCnt - before.updatesCnt} updates, no new tag`)
    }
    const written = (await state()).map((s) => s.updatesCnt)
    await stays('in service')
    assert.deepEqual((await state()).map((s) => s.updatesCnt), written, 'the points are still written')

    await chain.stop(chain.driver)
    const interrogations = (await chain.control('/stats')).giCount
    chain.driver = chain.start('driver', path.join(WORK, 'bin', 'iec104client'), ['1', '1', chain.cfg])
    await waitFor('the interrogation', async () => (await chain.control('/stats')).giCount > interrogations, 90)
    await waitFor('the other points', async () => !(await point(on.protocolSourceObjectAddress)).invalid, 30)
    await stays('after a restart')

    chain.start('driver2', path.join(WORK, 'bin', 'iec104client'), ['1', '1', second])
    await sleep(6000)
    await chain.stop(chain.driver, 'SIGKILL')
    await waitFor('the takeover', async () =>
      (await db.collection('protocolDriverInstances').findOne(INSTANCE)).activeNodeName === 'secondNode', 90)
    await waitFor('the second interrogation', async () => (await chain.control('/stats')).giCount > interrogations + 1, 90)
    await waitFor('the other points', async () => !(await point(on.protocolSourceObjectAddress)).invalid, 30)
    await stays('after a takeover')

    // the drivers count over a whole minute
    let busiest
    await waitFor('the busiest points', async () =>
      (busiest = (await Suppression.listBusiest(serverDb, {}, RIGHTS)).points).length > 0, 90)
    assert.ok(busiest.every((p) => created.some(([, tag]) => tag === p.tag) && !off.some((o) => o.tag === p.tag) && p.writes >= 60),
      JSON.stringify(busiest))
    step(`busiest point: ${busiest[0].tag}, ${busiest[0].writes} writes and ${busiest[0].changes} changes per minute`)

    await chain.control('/rate?v=0')
    await sleep(2000)
    const values = await chain.control('/values')
    const valueOf = (ioa) => values[ioa]
    for (const p of off) await Suppression.releasePoint(serverDb, { pointKey: p._id }, 'ann', RIGHTS)
    const t0 = Date.now()
    await waitFor('the return', async () => (await tags.countDocuments({ _id: { $in: off.map((p) => p._id) }, invalid: false })) === off.length, 30)
    const took = Date.now() - t0
    for (const p of off) {
      const now = await point(p.protocolSourceObjectAddress)
      assert.ok(Math.abs(now.value - valueOf(p.protocolSourceObjectAddress)) < 1e-3,
        `${p.tag}: ${now.value}, sent ${valueOf(p.protocolSourceObjectAddress)}`)
    }
    assert.deepEqual(await names(), created, 'after the return: other tags')
    step(`both are back in ${took} ms with their current values, as the same tags`)
    console.log('PASS')
  } finally {
    await close()
  }
}

main().catch((err) => {
  console.error('FAIL', err)
  process.exitCode = 1
})
