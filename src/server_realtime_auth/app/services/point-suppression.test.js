'use strict'

const test = require('node:test')
const assert = require('node:assert')
const { MongoClient, ObjectId, Double } = require('mongodb')
const S = require('./point-suppression')

test('policies and settings are checked', () => {
  const base = { name: ' p ', enabled: true, mode: 'enforce' }
  const { doc } = S.policyOf(base)
  assert.equal(doc.name, 'p')
  assert.equal(Number(doc.chatter.changes), 5)
  assert.ok(doc.throttleSeconds instanceof Double)
  for (const bad of [
    null, {}, { ...base, mode: 'on' }, { ...base, maxLevel: 3 }, { ...base, enabled: 1 },
    { ...base, match: { tags: 'A' } }, { ...base, match: { types: ['string'] } },
    { ...base, match: { connections: ['1'] } }, { ...base, chatter: { changes: 1 } },
    { ...base, chatter: { windowSeconds: 5 } }, { ...base, throttleSeconds: 61 }, { ...base, order: NaN },
  ])
    assert.ok(S.policyOf(bad).error, JSON.stringify(bad))
  assert.ok(S.settingsOf({ budgetPercent: 101 }).error)
  assert.ok(S.settingsOf({ protectedTags: [1] }).error)
  assert.equal(S.settingsOf({}).doc.protectForwarded, false)
})

// The rest needs a disposable MongoDB: every test uses a database of its own.
const uri = process.env.JS_TEST_MONGO_URI
const all = { disableAlarms: true, controlScan: true, group1List: [] }
S.timing.settleMs = 10
S.timing.recheckMs = 20
const wait = (ms) => new Promise((r) => setTimeout(r, ms))

function dbTest(name, fn) {
  test(name, { skip: uri ? false : 'JS_TEST_MONGO_URI is not set' }, async () => {
    const client = await MongoClient.connect(uri)
    const db = client.db('jsalarm_test_' + new ObjectId())
    try {
      const point = (more) =>
        db.collection('realtimeData').insertOne({
          _id: 7, tag: 'A', type: 'digital', origin: 'supervised', group1: 'S1', priority: 1, value: 1, valueString: 'ON',
          alarmState: 1, alarmDisabled: false, alarmed: false, eventTextTrue: 'TRIP', eventTextFalse: '',
          protocolSourceConnectionNumber: 1, protocolSourceCommonAddress: 1, protocolSourceObjectAddress: 100, ...more,
        })
      await db.collection('realtimeData').insertOne({ _id: -1, tag: '_System.Status.Beep', value: 0 })
      await db.collection('protocolConnections').insertOne({
        name: 'C', protocolConnectionNumber: 1, protocolDriver: 'D', protocolDriverInstanceNumber: 1,
        stats: { scanRevision: 1, suppressedPoints: [{ pointKey: 7, changes: 50, discarded: 40 }] },
      })
      await db.collection('protocolDriverInstances').insertMany([
        { protocolDriver: 'D', protocolDriverInstanceNumber: 1 },
        { protocolDriver: 'ALARM-ANALYTICS', protocolDriverInstanceNumber: 1, activeNodeKeepAliveTimeTag: new Date() },
      ])
      await fn({
        db, point,
        entry: () => db.collection('pointSuppressions').findOne({ _id: 7 }),
        now: () => db.collection('realtimeData').findOne({ _id: 7 }),
        alarms: () => db.collection('alarmsData').find({ pointKey: 7 }).toArray(),
        revision: async () => (await db.collection('protocolDriverInstances').findOne({ protocolDriver: 'D' })).scanRevision,
      })
      await wait(60) // the second check of a release
    } finally {
      await db.dropDatabase()
      await client.close()
    }
  })
}
const shelve = { pointKey: 7, level: 2, minutes: 15, reason: 'test' }

dbTest('shelving and release in alarm', async ({ db, point, entry, now, alarms, revision }) => {
  await point()
  assert.ok((await S.suppressPoint(db, shelve, 'ann', all)).ok)
  let e = await entry()
  assert.equal(e.setAlarmDisabled, true)
  assert.equal(e.applying, undefined)
  assert.equal(e.by, 'ann')
  assert.equal(e.level, 2)
  assert.equal((await now()).alarmDisabled, true)
  assert.equal(await revision(), 1)

  // longer: alarmDisabled is still ours to clear
  assert.ok((await S.suppressPoint(db, { ...shelve, minutes: 60 }, 'bob', all)).ok)
  e = await entry()
  assert.equal(e.setAlarmDisabled, true)
  assert.equal(e.by, 'bob')

  const list = await S.listSuppressed(db, {}, all)
  assert.equal(list.points[0].discarded, 40)
  assert.equal(list.points[0].inAlarmState, true)
  assert.equal((await S.listSuppressed(db, { countOnly: true }, { group1List: ['S2'] })).count, 0)

  const r = await S.releasePoint(db, { pointKey: 7 }, 'ann', all)
  assert.equal(r.alarmRaised, true)
  await wait(60)
  assert.equal(await entry(), null)
  assert.equal((await now()).alarmed, true)
  assert.equal((await now()).alarmDisabled, false)
  const list2 = await alarms()
  assert.equal(list2.length, 1)
  assert.equal(list2[0].alarmText, 'TRIP')
  assert.equal((await db.collection('realtimeData').findOne({ _id: -1 })).value, 1)
  assert.deepEqual((await S.listLog(db, {}, all)).rows.map((x) => x.action), ['release', 'shelve', 'shelve'])
})

dbTest('shelving becomes throttling', async ({ db, point, entry, now, alarms }) => {
  await point()
  await S.suppressPoint(db, shelve, 'ann', all)
  await S.suppressPoint(db, { ...shelve, level: 1 }, 'ann', all)
  assert.equal((await entry()).level, 1)
  assert.equal((await entry()).setAlarmDisabled, false)
  assert.equal((await now()).alarmDisabled, false)
  assert.equal((await alarms()).length, 1)
  // and back
  await S.suppressPoint(db, shelve, 'ann', all)
  assert.equal((await entry()).setAlarmDisabled, true)
  assert.equal((await now()).alarmDisabled, true)
})

dbTest('alarms disabled by an operator stay disabled', async ({ db, point, entry, now }) => {
  await point({ alarmDisabled: true })
  await S.suppressPoint(db, shelve, 'ann', all)
  assert.equal((await entry()).setAlarmDisabled, false)
  await S.releasePoint(db, { pointKey: 7 }, 'ann', all)
  assert.equal((await now()).alarmDisabled, true)
})

dbTest('an operator enables the alarms of a shelved point', async ({ db, point, entry }) => {
  await point()
  await S.suppressPoint(db, shelve, 'ann', all)
  await S.operatorChangesAlarms(db, 7, false)
  const e = await entry()
  assert.equal(e.setAlarmDisabled, false)
  assert.equal(e.operatorSet, true)
  assert.equal(e.level, 1)
})

dbTest('protected points need a confirmation', async ({ db, point, entry }) => {
  await point({ priority: 0 })
  const r = await S.suppressPoint(db, shelve, 'ann', all)
  assert.equal(r.confirm, 'priority 0')
  assert.equal(await entry(), null)
  assert.ok((await S.suppressPoint(db, { ...shelve, confirmed: true }, 'ann', all)).ok)
})

dbTest('refusals', async ({ db, point, entry }) => {
  await point({ invalidDetectTimeout: 30 })
  const refused = (params, rights = all) =>
    assert.rejects(S.suppressPoint(db, { ...shelve, ...params }, 'ann', rights), S.SuppressionError)
  await refused({ minutes: 0 })
  await refused({ minutes: 1e9 })
  await refused({ reason: ' ' })
  await refused({ level: 4 })
  await refused({ level: 3 }) // the driver does not say that it can
  await refused({ pointKey: { $ne: 1 } })
  await refused({}, { ...all, disableAlarms: false })
  await refused({ level: 1 }, { ...all, controlScan: false })
  await refused({}, { ...all, group1List: ['S2'] })
  await refused({ pointKey: -1 })
  // no gate in the driver
  await db.collection('protocolConnections').updateOne({}, { $unset: { 'stats.scanRevision': '' } })
  await refused({ level: 1 })
  assert.ok((await S.suppressPoint(db, shelve, 'auto', all)).ok)
  assert.notEqual((await entry()).by, 'auto')
  assert.equal((await entry()).intervalSeconds, 10) // a third of the timeout
  await assert.rejects(S.releasePoint(db, { pointKey: 7 }, 'ann', { ...all, group1List: ['S2'] }))
  await assert.rejects(S.releasePoint(db, { pointKey: 7 }, 'ann', { controlScan: true }))
  // service stopped: no new shelving, but release works
  await db.collection('protocolDriverInstances').updateOne(
    { protocolDriver: 'ALARM-ANALYTICS' }, { $set: { activeNodeKeepAliveTimeTag: new Date(Date.now() - 120000) } })
  await refused({})
  assert.ok((await S.releasePoint(db, { tag: 'A' }, 'ann', all)).ok)
})

dbTest('a release or an operator overtakes the shelving', async ({ db, point, entry, now }) => {
  await point()
  // calls fn once, after the entry is written and before the alarms are disabled
  const between = (fn) => ({
    client: db.client,
    collection(name) {
      const c = db.collection(name)
      if (name === 'pointSuppressions') {
        const insertOne = c.insertOne.bind(c)
        c.insertOne = async (...a) => {
          await insertOne(...a)
          await fn()
        }
      }
      return c
    },
  })
  const releases = between(() => S.releasePoint(db, { pointKey: 7 }, 'bob', all))
  await assert.rejects(S.suppressPoint(releases, shelve, 'ann', all), /try again/)
  assert.equal(await entry(), null)
  assert.equal((await now()).alarmDisabled, false)

  const enables = between(() => S.operatorChangesAlarms(db, 7, false))
  await assert.rejects(S.suppressPoint(enables, shelve, 'ann', all), /try again/)
  assert.equal((await now()).alarmDisabled, false)
  assert.equal((await entry()).operatorSet, true)
})

dbTest('an interrupted release is finished', async ({ db, point, entry, now, alarms }) => {
  await point()
  await S.suppressPoint(db, shelve, 'ann', all)
  const set = (at) =>
    db.collection('pointSuppressions').updateOne({ _id: 7 }, { $set: { releasing: { id: new ObjectId(), at, by: 'x', reason: '' } } })
  await set(new Date())
  await assert.rejects(S.releasePoint(db, { pointKey: 7 }, 'ann', all), /try again/)
  await set(new Date(Date.now() - 60000))
  await S.releasePoint(db, { pointKey: 7 }, 'ann', all)
  assert.equal(await entry(), null)
  assert.equal((await now()).alarmDisabled, false)
  assert.equal((await alarms()).length, 1)
})

dbTest('analog points have their limits checked', async ({ db, point, now }) => {
  await point({ type: 'analog', invalid: false, sourceDataUpdate: { valueAtSource: 5, timeTag: new Date() } })
  await S.suppressPoint(db, shelve, 'ann', all)
  await S.releasePoint(db, { pointKey: 7 }, 'ann', all)
  assert.ok((await now()).sourceDataUpdate.rangeCheck)
})

dbTest('policies are stored', async ({ db }) => {
  const p = { name: 'aux', enabled: true, mode: 'enforce' }
  const { _id } = await S.savePolicy(db, p)
  await assert.rejects(S.savePolicy(db, p), /another policy/)
  await S.savePolicy(db, { ...p, _id, mode: 'off' })
  await S.savePolicySettings(db, { protectedTags: ['K*'], budgetPercent: 3 })
  await db.collection('suppressionLog').insertMany([1, 1, 2].map((k) => ({
    pointKey: k, policy: 'aux', action: 'throttle', observed: true, by: 'auto', timeTag: new Date() })))
  const r = await S.listPolicies(db)
  assert.equal(r.policies.length, 1)
  assert.equal(r.policies[0].mode, 'off')
  assert.equal(r.settings.budgetPercent, 3)
  assert.deepEqual(r.use, [{ policy: 'aux', action: 'throttle', observed: true, points: 2, times: 3 }])
  await S.deletePolicy(db, { _id })
  await assert.rejects(S.deletePolicy(db, { _id }))
  await assert.rejects(S.deletePolicy(db, { _id: { $ne: null } }))
})

const off = { ...shelve, level: 3, minutes: 60 * 24 * 30 }
const canStop = (db) => db.collection('protocolConnections').updateOne({}, { $set: { 'stats.scanOff': true } })

dbTest('scan off', async ({ db, point, entry, now, revision }) => {
  await point()
  await canStop(db)
  await assert.rejects(S.suppressPoint(db, off, 'ann', { ...all, controlScan: false }), /controlScan/)
  await assert.rejects(S.suppressPoint(db, { ...off, minutes: 60 * 24 * 91 }, 'ann', all), /minutes/)
  for (const level of [1, 2, 3])
    await assert.rejects(S.suppressPoint(db, { ...off, level, minutes: 15 }, 'ann', { ...all, disableAlarms: false }), /disableAlarms/)
  assert.ok((await S.suppressPoint(db, off, 'ann', all)).ok)
  const e = await entry()
  assert.equal(e.level, 3)
  assert.equal(e.scanMode, 'off')
  assert.equal(e.setAlarmDisabled, false)
  assert.equal((await now()).alarmDisabled, false)
  assert.equal(await revision(), 1)
  assert.equal((await S.listSuppressed(db, {}, all)).points[0].scanOff, true)
  // an operator who enables the alarms does not start the scan
  await S.operatorChangesAlarms(db, 7, false)
  assert.equal((await entry()).level, 3)
  // who may not control the scan may not start it again, in either way
  const noScan = { ...all, controlScan: false }
  await assert.rejects(S.suppressPoint(db, shelve, 'ann', noScan), /controlScan/)
  await assert.rejects(S.releasePoint(db, { pointKey: 7 }, 'ann', noScan), /right/)
  await S.releasePoint(db, { pointKey: 7 }, 'ann', { ...all, disableAlarms: false })
  assert.equal(await entry(), null)
  assert.equal(await revision(), 2)
  assert.deepEqual((await S.listLog(db, {}, all)).rows.map((x) => x.action), ['release', 'scanoff'])
})

dbTest('the scan of a shelved point stops, its alarms stay off', async ({ db, point, entry, now, alarms }) => {
  await point()
  await canStop(db)
  await S.suppressPoint(db, shelve, 'ann', all)
  const noAlarms = { ...all, disableAlarms: false }
  await assert.rejects(S.suppressPoint(db, off, 'ann', noAlarms), /disableAlarms/)
  await S.suppressPoint(db, off, 'ann', all)
  assert.equal((await entry()).level, 3)
  assert.equal((await entry()).setAlarmDisabled, true)
  assert.equal((await now()).alarmDisabled, true)
  await assert.rejects(S.releasePoint(db, { pointKey: 7 }, 'ann', noAlarms), /right/)
  await S.releasePoint(db, { pointKey: 7 }, 'ann', all)
  assert.equal((await now()).alarmDisabled, false)
  assert.equal((await alarms()).length, 1)
})

dbTest('busiest points, by key and by address', async ({ db, point }) => {
  await point()
  const stats = (busiestPoints, timeTag = new Date()) => ({ timeTag, scanOff: true, busiestPoints })
  await db.collection('realtimeData').insertMany([
    { _id: 8, tag: 'B', origin: 'supervised', group1: 'S2', protocolSourceConnectionNumber: 2, protocolSourceCommonAddress: 'x', protocolSourceObjectAddress: 'LD/a.b' },
    { _id: 9, tag: 'B cmd', origin: 'command', group1: 'S2', protocolSourceConnectionNumber: 2, protocolSourceObjectAddress: 'LD/a.b' },
  ])
  await db.collection('protocolConnections').updateOne({}, { $set: { stats: stats([
    { protocolSourceCommonAddress: 1, protocolSourceObjectAddress: new Double(100), writes: 60, changes: 2 },
    { protocolSourceCommonAddress: 1, protocolSourceObjectAddress: 999, writes: 70, changes: 2 },
  ]) } })
  await db.collection('protocolConnections').insertMany([
    { name: 'M', protocolConnectionNumber: 2, stats: stats([{ protocolSourceObjectAddress: 'LD/a.b', writes: 90, changes: 90 }]) },
    { name: 'K', protocolConnectionNumber: 3, stats: stats([{ pointKey: 7, writes: 10, changes: 1 }]) },
    { name: 'old', protocolConnectionNumber: 4, stats: stats([{ pointKey: 7, writes: 1000, changes: 1 }], new Date(0)) },
  ])
  const r = await S.listBusiest(db, {}, all)
  assert.deepEqual(r.points.map((p) => [p.tag, p.connection, p.writes, p.changes]), [['B', 'M', 90, 90], ['A', 'C', 60, 2], ['A', 'K', 10, 1]])
  assert.equal((await S.listBusiest(db, {}, { group1List: ['S1'] })).points.length, 2)
})
