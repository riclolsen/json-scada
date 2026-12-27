'use strict'

const test = require('node:test')
const assert = require('node:assert')
const { MongoClient, ObjectId } = require('mongodb')
const S = require('./alarm-incidents')

const all = { group1List: [] }
const oneStation = { group1List: ['S1'] }

const incident = (more) => ({
  _id: new ObjectId(), status: 'closed', kind: 'event', title: 'S2 / TR1', connection: '', group1List: ['S1', 'S2'],
  stations: [
    { group1: 'S1', protection: 0, breakers: 1, limits: 1, others: 0 },
    { group1: 'S2', protection: 1, breakers: 0, limits: 0, others: 1 },
  ],
  timeBegin: new Date(), timeLast: new Date(), alarmCount: 4, alarmIds: [], highestPriority: 0,
  causes: [
    { pointKey: 3, tag: 'P3', description: 'trip', group1: 'S2', confidence: 'high', explains: 2, reasons: [{ code: 'first', n: 38, of: 0 }] },
    { pointKey: 1, tag: 'P1', description: 'breaker', group1: 'S1', confidence: 'low', explains: 0, reasons: [] },
  ],
  protectionPoints: [3], breakerPoints: [1], mayHoldOthers: false, mergedInto: null, engineVersion: 't', ...more,
})

test('a restricted user gets the numbers of the own stations, and no cause of others', () => {
  const h = S.incidentHeader(incident(), ['S1'])
  assert.deepEqual([h.alarmCount, h.counts, h.title, h.causeOutside, h.causes, h.group1List],
    [2, { protection: 0, breakers: 1, limits: 1, others: 0 }, 'S1', true, [], ['S1']])
  assert.ok(!JSON.stringify(h).includes('S2') && !JSON.stringify(h).includes('P3'))
  const full = S.incidentHeader(incident(), [])
  assert.deepEqual([full.alarmCount, full.title, full.causeOutside, full.causes.length], [4, 'S2 / TR1', false, 2])
  // the second cause is elsewhere
  const c = incident().causes
  const own = S.incidentHeader(incident({ title: 'S1 / BAY', causes: [c[1], c[0]] }), ['S1'])
  assert.deepEqual([own.title, own.causeOutside, own.causes.map((x) => x.tag)], ['S1 / BAY', false, ['P1']])
  // a station whose name begins like another one
  assert.equal(S.incidentHeader(incident({ title: 'S10 / X', causes: [] }), ['S1']).title, 'S1')
})

// The rest needs a disposable MongoDB: every test uses a database of its own.
const uri = process.env.JS_TEST_MONGO_URI
S.timing.recheckMs = 30
const wait = (ms) => new Promise((r) => setTimeout(r, ms))

function dbTest(name, fn) {
  test(name, { skip: uri ? false : 'JS_TEST_MONGO_URI is not set' }, async () => {
    const client = await MongoClient.connect(uri)
    const db = client.db('jsalarm_test_' + new ObjectId())
    try {
      const group = { 1: 'S1', 2: 'S1', 3: 'S2', 4: 'S2', 5: 'S1' }
      for (const [k, g] of Object.entries(group))
        await db.collection('realtimeData').insertOne({
          _id: Number(k), tag: 'P' + k, type: k === '2' ? 'analog' : 'digital', group1: g, origin: 'supervised',
          alarmed: true, isEvent: k === '3', value: 1, stateTextFalse: 'NORMAL',
        })
      let n = 0
      const alarm = async (key, more) => {
        const _id = new ObjectId()
        await db.collection('alarmsData').insertOne({
          _id, pointKey: key, tag: 'P' + key, group1: group[key], type: key === 2 ? 'analog' : 'digital', priority: 1,
          timeTag: new Date(Date.now() + n++), active: true, ack: 0, ...more,
        })
        return _id
      }
      const a = {}
      for (const k of [1, 2, 3, 4, 5]) a[k] = await alarm(k)
      const doc = incident({ alarmIds: [a[1], a[2], a[3], a[4]] })
      await db.collection('alarmIncidents').insertOne(doc)
      await fn({
        db, a, alarm, id: String(doc._id),
        point: (k) => db.collection('realtimeData').findOne({ _id: k }),
        of: (id) => db.collection('alarmsData').findOne({ _id: id }),
        stored: () => db.collection('alarmIncidents').findOne({ _id: doc._id }),
      })
      await wait(60)
    } finally {
      await db.dropDatabase()
      await client.close()
    }
  })
}

dbTest('the cards and the rows', async ({ db, a, id }) => {
  await db.collection('alarmsData').updateOne({ _id: a[2] }, { $set: { active: false } })
  await db.collection('pointSuppressions').insertOne({ _id: 5, group1: 'S1' })
  const r = await S.listIncidents(db, {}, all)
  assert.equal(r.service.installed, false)
  assert.equal(r.incidents.length, 1)
  assert.deepEqual([r.incidents[0].active, r.incidents[0].unacked], [3, 4])
  assert.deepEqual(r.alarms.map((x) => [x.tag, x.incidentId, x.kind]),
    [['P5', null, null], ['P4', id, 'others'], ['P3', id, 'protection'], ['P2', id, 'limits'], ['P1', id, 'breakers']])
  assert.deepEqual(r.throttled, [5])

  const mine = await S.listIncidents(db, {}, oneStation)
  assert.deepEqual([mine.incidents[0].active, mine.incidents[0].unacked, mine.alarms.length], [1, 2, 3])
  assert.equal((await S.listIncidents(db, {}, { group1List: ['S9'] })).incidents.length, 0)

  // the numbers are right also when the rows are limited
  const few = await S.listIncidents(db, { limit: 1 }, all)
  assert.deepEqual([few.alarms.length, few.limited, few.incidents[0].active, few.incidents[0].unacked], [1, true, 3, 4])
  // and no alarm of priority 0 is left out
  await db.collection('alarmsData').updateOne({ _id: a[1] }, { $set: { priority: 0 } })
  const top = await S.listIncidents(db, { limit: 1 }, all)
  assert.deepEqual(top.alarms.map((x) => x.tag), ['P5', 'P1'])

  const one = await S.getIncident(db, { incidentId: id }, oneStation)
  assert.deepEqual(one.alarms.map((x) => x.tag), ['P1', 'P2'])
  await assert.rejects(S.getIncident(db, { incidentId: id }, { group1List: ['S9'] }), /not found/)
  await assert.rejects(S.getIncident(db, { incidentId: { $ne: 1 } }, all), S.IncidentError)
})

dbTest('acknowledges only the alarms of the list', async ({ db, a, alarm, point, of }) => {
  const ids = [a[1], a[2], a[3], a[4]].map(String)
  const later = await alarm(1) // arrived after the card was shown
  const r = await S.ackAlarmList(db, { alarmIds: ids }, 'op', all)
  assert.equal(r.acknowledged, 4)
  assert.equal((await of(later)).ack, 0)
  assert.deepEqual([(await of(a[1])).ack, (await of(a[1])).ackUser, (await of(a[5])).ack], [1, 'op', 0])
  assert.equal((await point(1)).alarmed, true) // another alarm waits
  assert.equal((await point(2)).alarmed, false)
  assert.equal((await point(5)).alarmed, true)
  const event = await point(3)
  assert.deepEqual([event.alarmed, event.value, event.valueString], [false, 0, 'NORMAL'])
  assert.equal((await point(4)).value, 1) // not an event
  // finished incidents are not shown
  await db.collection('alarmsData').updateMany({ _id: { $in: [a[1], a[2], a[3], a[4]] } }, { $set: { active: false } })
  assert.equal((await S.listIncidents(db, {}, all)).incidents.length, 0)
  for (const bad of [undefined, [], ['x'], [{ $gt: '' }], Array(10001).fill(String(a[1]))])
    await assert.rejects(S.ackAlarmList(db, { alarmIds: bad }, 'op', all), S.IncidentError)
})

dbTest('a restricted user acknowledges only the own stations', async ({ db, a, point, of }) => {
  const r = await S.ackAlarmList(db, { alarmIds: Object.values(a).map(String) }, 'op', oneStation)
  assert.equal(r.acknowledged, 3)
  assert.equal((await of(a[3])).ack, 0)
  assert.equal((await point(3)).alarmed, true)
})

dbTest('an alarm written during the acknowledgement keeps the point alarmed', async ({ db, a, alarm, point }) => {
  await S.ackAlarmList(db, { alarmIds: [String(a[1])] }, 'op', all)
  assert.equal((await point(1)).alarmed, false)
  await alarm(1) // the processor had set `alarmed` just before, and it was cleared
  await wait(100)
  assert.equal((await point(1)).alarmed, true)
})

dbTest('takes an alarm out of an incident', async ({ db, a, id, stored }) => {
  await assert.rejects(S.removeAlarm(db, { incidentId: id, alarmId: String(a[3]) }, 'op', oneStation), /not found/)
  await assert.rejects(S.removeAlarm(db, { incidentId: id, alarmId: String(a[5]) }, 'op', all), /not in this incident/)
  const r = await S.removeAlarm(db, { incidentId: id, alarmId: String(a[2]) }, 'op', all)
  assert.deepEqual([r.ok, r.pointKey, r.tag], [true, 2, 'P2'])
  const d = await stored()
  assert.deepEqual([d.alarmIds.length, d.alarmCount, d.removed.map(String)], [3, 3, [String(a[2])]])
  const row = (await S.listIncidents(db, {}, all)).alarms.find((x) => x.tag === 'P2')
  assert.equal(row.incidentId, null)
})
