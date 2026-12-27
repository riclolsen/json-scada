/*
 * Alarm incidents (alarmIncidents) for the Alarms Viewer: the cards with the
 * open alarms, the members of an incident, the acknowledgement of a list of
 * alarms, and taking an alarm out of an incident.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 *
 * The alarm-analytics service (src/alarm-analytics) writes the incidents. Here
 * only `alarmIds`, `alarmCount` and `removed` are changed, when an operator
 * takes an alarm out. Contract in docs/schema.md (alarmIncidents).
 */

'use strict'

const { Double, ObjectId } = require('mongodb')
const { listAlarms, alarmRow } = require('./alarm-list')
const { serviceState } = require('./point-suppression')

const COLL_INCIDENTS = 'alarmIncidents'
const COLL_ALARMS = 'alarmsData'
const COLL_REALTIME = 'realtimeData'
const COLL_SUPPRESSED = 'pointSuppressions'

const MAX_INCIDENTS = 200
const MAX_ACK_IDS = 10000
const KINDS = ['protection', 'breakers', 'limits', 'others']

// waits, changed by the tests
const timing = { recheckMs: 1000 }

class IncidentError extends Error {}

const num = (v) => (Number.isFinite(Number(v)) ? Number(v) : 0)
const oid = (v, what) => {
  if (typeof v !== 'string' || !/^[0-9a-f]{24}$/i.test(v)) throw new IncidentError(what + ' is not valid')
  return new ObjectId(v)
}
const stationsOf = (rights) => (Array.isArray(rights?.group1List) ? rights.group1List : [])

// kind of an alarm of an incident
function kindOf(row, incident) {
  const key = num(row.pointKey)
  if (incident.protection.has(key)) return 'protection'
  if (incident.breakers.has(key)) return 'breakers'
  return row.type === 'analog' ? 'limits' : 'others'
}

const pointSets = (d) => ({
  protection: new Set((d.protectionPoints || []).map(num)),
  breakers: new Set((d.breakerPoints || []).map(num)),
})

/**
 * What a user may see of an incident. stations: the user's group1List ([] =
 * all): the numbers are those of these stations, and a cause elsewhere is only
 * told as `causeOutside`.
 */
function incidentHeader(d, stations) {
  const all = stations.length === 0
  const mine = (g) => all || stations.includes(g)
  const counts = Object.fromEntries(KINDS.map((k) => [k, 0]))
  for (const s of d.stations || [])
    if (mine(s.group1)) for (const k of KINDS) counts[k] += num(s[k])
  const group1List = (d.group1List || []).filter(mine)
  const causes = (d.causes || []).map((c) => ({
    tag: c.tag,
    pointKey: num(c.pointKey),
    description: c.description,
    group1: c.group1,
    confidence: c.confidence,
    explains: num(c.explains),
    reasons: (c.reasons || []).map((r) => ({ code: r.code, n: num(r.n), of: num(r.of) })),
  }))
  const causeOutside = causes.length > 0 && !mine(causes[0].group1)
  return {
    _id: String(d._id),
    status: d.status,
    kind: d.kind,
    // the title names the place of the cause
    title: causeOutside || (d.kind === 'event' && !group1List.some((g) => d.title === g || d.title?.startsWith(g + ' / ')))
      ? group1List.join(', ')
      : d.title,
    connection: d.connection || '',
    group1List,
    timeBegin: d.timeBegin,
    timeLast: d.timeLast,
    alarmCount: all ? num(d.alarmCount) : KINDS.reduce((n, k) => n + counts[k], 0),
    counts,
    highestPriority: num(d.highestPriority),
    mayHoldOthers: d.mayHoldOthers === true,
    causeOutside,
    causes: causeOutside ? [] : causes.filter((c) => mine(c.group1)),
  }
}

/**
 * The open alarms (as listAlarms, mode realtime) with the incident of each,
 * and the headers of these incidents. Alarms outside incidents have
 * incidentId null. params: those of the alarm list.
 */
async function listIncidents(mdb, params, rights) {
  const stations = stationsOf(rights)
  const [service, docs, throttled] = await Promise.all([
    serviceState(mdb),
    mdb.collection(COLL_INCIDENTS)
      .find(
        {
          status: { $in: ['open', 'closed'] },
          ...(stations.length ? { group1List: { $in: stations } } : {}),
        },
        { projection: { removed: 0 } }
      )
      .sort({ timeBegin: -1 })
      .limit(MAX_INCIDENTS)
      .toArray(),
    mdb.collection(COLL_SUPPRESSED)
      .find(stations.length ? { group1: { $in: stations } } : {}, { projection: { _id: 1 } })
      .limit(10000)
      .toArray(),
  ])
  // after the incidents: an alarm that arrives in between is a row of its own
  const r = await listAlarms(mdb, { ...params, mode: 'realtime' }, stations, { existingPointsOnly: true })
  if (r.error) throw new IncidentError(r.error)
  if (r.limited) {
    // those of priority 0 must never be known by the card only
    const top = await listAlarms(mdb, { ...params, mode: 'realtime', priorityMax: 0 }, stations, { existingPointsOnly: true })
    const listed = new Set(r.alarms.map((a) => a._id))
    // older than all the others: the order stays newest first
    r.alarms.push(...top.alarms.filter((a) => !listed.has(a._id)))
  }

  const incidentOf = new Map()
  const byId = new Map()
  for (const d of docs) {
    const header = { ...incidentHeader(d, stations), active: 0, unacked: 0 }
    byId.set(header._id, { header, ...pointSets(d), ids: d.alarmIds || [] })
    for (const id of d.alarmIds || []) incidentOf.set(String(id), header._id)
  }
  const alarms = r.alarms.map((a) => {
    const incidentId = incidentOf.get(a._id) ?? null
    const incident = byId.get(incidentId)
    if (!incident) return { ...a, incidentId: null, kind: null }
    if (a.active) incident.header.active++
    if (num(a.ack) === 0) incident.header.unacked++
    return { ...a, incidentId, kind: kindOf(a, incident) }
  })
  if (r.limited)
    // the rows do not hold every alarm: count them
    await Promise.all(
      [...byId.values()].map(async ({ header, ids }) => {
        const q = { _id: { $in: ids }, ...(stations.length ? { group1: { $in: stations } } : {}) }
        const count = (more) => mdb.collection(COLL_ALARMS).countDocuments({ ...q, ...more })
        ;[header.active, header.unacked] = await Promise.all([count({ active: true }), count({ ack: 0 })])
      })
    )
  return {
    service,
    incidents: [...byId.values()].map((i) => i.header).filter((h) => h.active > 0 || h.unacked > 0),
    alarms,
    limited: r.limited,
    throttled: throttled.map((p) => num(p._id)),
  }
}

/** An incident with all the alarms the user may see, by event time. */
async function getIncident(mdb, params, rights) {
  const stations = stationsOf(rights)
  const d = await mdb.collection(COLL_INCIDENTS).findOne({
    _id: oid(params?.incidentId, 'incidentId'),
    ...(stations.length ? { group1List: { $in: stations } } : {}),
  })
  if (!d) throw new IncidentError('Incident not found')
  const docs = await mdb.collection(COLL_ALARMS)
    .find({ _id: { $in: d.alarmIds || [] }, ...(stations.length ? { group1: { $in: stations } } : {}) })
    .toArray()
  const sets = pointSets(d)
  const at = (a) => (a.timeTagAtSourceOk && a.timeTagAtSource ? a.timeTagAtSource : a.timeTag)?.getTime?.() ?? 0
  const incident = {
    ...incidentHeader(d, stations),
    active: docs.filter((a) => a.active === true).length,
    unacked: docs.filter((a) => num(a.ack) === 0).length,
  }
  return {
    incident,
    alarms: docs
      .sort((a, b) => at(a) - at(b) || String(a._id).localeCompare(String(b._id)))
      .map((a) => ({ ...alarmRow(a), incidentId: incident._id, kind: kindOf(a, sets) })),
  }
}

/**
 * Acknowledges the alarms with these ids, and no other: those that arrived
 * after the list was shown stay unacknowledged. As AckOneAlarm of /Invoke/
 * for each point: `alarmed` is cleared when no other alarm of the point waits,
 * and a digital event returns to its normal state.
 */
async function ackAlarmList(mdb, params, user, rights, onError = () => {}) {
  const ids = params?.alarmIds
  if (!Array.isArray(ids) || ids.length === 0) throw new IncidentError('alarmIds must be a list of alarms')
  if (ids.length > MAX_ACK_IDS) throw new IncidentError('At most ' + MAX_ACK_IDS + ' alarms at once')
  const stations = stationsOf(rights)
  const alarms = mdb.collection(COLL_ALARMS)
  const points = mdb.collection(COLL_REALTIME)
  const filter = {
    _id: { $in: ids.map((id) => oid(id, 'alarmIds')) },
    ...(stations.length ? { group1: { $in: stations } } : {}),
  }
  // the points also of alarms already acknowledged, by a call that stopped
  // before it cleared them
  const keys = await alarms.distinct('pointKey', filter)
  const res = await alarms.updateMany(
    { ...filter, ack: 0 },
    { $set: { ack: 1, timeTagAck: new Date(), ackUser: user } }
  )
  const waiting = () => alarms.distinct('pointKey', { pointKey: { $in: keys }, ack: 0 })
  const left = await waiting()
  const restriction = stations.length ? { group1: { $in: stations } } : {}
  const clear = { _id: { $in: keys, $nin: left }, ...restriction }
  await points.updateMany({ ...clear, alarmed: true }, { $set: { alarmed: false } })
  await points.updateMany(
    {
      ...clear,
      type: 'digital',
      isEvent: true,
      value: { $ne: 0 },
      origin: { $in: ['supervised', 'calculated'] },
    },
    [{ $set: { value: new Double(0), valueString: '$stateTextFalse', timeTagAtSource: null, timeTagAtSourceOk: null } }]
  )
  // the processor writes the point and the alarm separately: a new alarm of a
  // point just cleared makes it alarmed again
  setTimeout(async () => {
    try {
      const again = (await waiting()).filter((k) => !left.includes(k))
      if (again.length)
        await points.updateMany({ _id: { $in: again }, alarmed: { $ne: true } }, { $set: { alarmed: true } })
    } catch (err) {
      onError(err)
    }
  }, timing.recheckMs).unref()
  return { ok: true, acknowledged: res.modifiedCount }
}

/** Takes an alarm out of its incident. The service respects it. */
async function removeAlarm(mdb, params, _user, rights) {
  const incidentId = oid(params?.incidentId, 'incidentId')
  const alarmId = oid(params?.alarmId, 'alarmId')
  const stations = stationsOf(rights)
  const alarm = await mdb.collection(COLL_ALARMS).findOne(
    { _id: alarmId, ...(stations.length ? { group1: { $in: stations } } : {}) },
    { projection: { pointKey: 1, tag: 1 } }
  )
  if (!alarm) throw new IncidentError('Alarm not found')
  const r = await mdb.collection(COLL_INCIDENTS).updateOne(
    { _id: incidentId, status: { $in: ['open', 'closed'] }, alarmIds: alarmId },
    { $pull: { alarmIds: alarmId }, $addToSet: { removed: alarmId }, $inc: { alarmCount: new Double(-1) } }
  )
  if (!r.matchedCount) throw new IncidentError('The alarm is not in this incident')
  return { ok: true, pointKey: num(alarm.pointKey), tag: alarm.tag }
}

// what the user actions keep: not thousands of ids
const ackAudit = (params, r) => ({
  action: 'Ack Alarm List',
  properties: {
    ...(typeof params.incidentId === 'string' ? { incidentId: params.incidentId.slice(0, 24) } : {}),
    requested: params.alarmIds.length,
    acknowledged: r.acknowledged,
    alarmIds: params.alarmIds.slice(0, 100),
  },
})
const removeAudit = (params, r) => ({
  action: 'Remove Alarm From Incident',
  pointKey: r.pointKey,
  tag: r.tag,
  properties: { incidentId: params.incidentId, alarmId: params.alarmId },
})

module.exports = {
  ackAudit,
  removeAudit,
  IncidentError,
  incidentHeader,
  listIncidents,
  getIncident,
  ackAlarmList,
  removeAlarm,
  timing,
  MAX_ACK_IDS,
}
