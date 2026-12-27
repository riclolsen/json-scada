/*
 * Points whose traffic and alarms are suppressed (pointSuppressions): manual
 * shelving, scan off, release, list, log and policies. Also the points that
 * their drivers write most often.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 *
 * The alarm-analytics service (src/alarm-analytics) writes the same documents:
 * the steps of a shelving and of a release here are those of its
 * internal/store/release.go and mongo.go. Change both together. A point can be
 * released here when that service is stopped.
 */

'use strict'

const { Double, ObjectId } = require('mongodb')
const { requestRangeCheck } = require('./source-resend')

const COLL_ENTRIES = 'pointSuppressions'
const COLL_LOG = 'suppressionLog'
const COLL_POLICIES = 'alarmPolicies'
const COLL_REALTIME = 'realtimeData'
const COLL_ALARMS = 'alarmsData'
const SERVICE_DRIVER = 'ALARM-ANALYTICS'
const SETTINGS_ID = 'settings'
const AUTO_USER = 'auto'
const beepPointKey = -1

const STALE_RELEASE_MS = 30000
const SERVICE_STALE_MS = 60000
const RELEASE_ATTEMPTS = 5
const THROTTLE = 1
const SHELVE = 2
const SCAN_OFF = 3 // never automatic
const ACTIONS = { [THROTTLE]: 'throttle', [SHELVE]: 'shelve', [SCAN_OFF]: 'scanoff' }
const MAX_MINUTES = { [THROTTLE]: 7 * 24 * 60, [SHELVE]: 7 * 24 * 60, [SCAN_OFF]: 90 * 24 * 60 }
// the stats of a driver that stopped say nothing about now
const STATS_STALE_MS = 5 * 60000
const MAX_BUSIEST = 200
const ADDRESS_FIELDS = ['protocolSourceCommonAddress', 'protocolSourceObjectAddress']
const MAX_REASON = 200
const MAX_LOG_ROWS = 5000
const DAY_MS = 24 * 60 * 60 * 1000

// waits, changed by the tests
const timing = { settleMs: 500, recheckMs: 5000 }

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const num = (v, def = 0) =>
  v === null || v === undefined || isNaN(Number(v)) ? def : Number(v)

class SuppressionError extends Error {}
const TAKEN = 'The point is being changed by someone else, try again'

// ---- steps ----------------------------------------------------------------

/** Tells the driver of a connection that its entries changed. */
async function bump(mdb, connectionNumber) {
  const conn = await mdb.collection('protocolConnections').findOne(
    { protocolConnectionNumber: num(connectionNumber) },
    { projection: { protocolDriver: 1, protocolDriverInstanceNumber: 1 } }
  )
  if (!conn) return
  await mdb.collection('protocolDriverInstances').updateOne(
    {
      protocolDriver: conn.protocolDriver,
      protocolDriverInstanceNumber: num(conn.protocolDriverInstanceNumber, 1),
    },
    { $inc: { scanRevision: new Double(1) } }
  )
}

async function writeLog(mdb, entry, action, by, more = {}) {
  await mdb.collection(COLL_LOG).insertOne({
    pointKey: new Double(num(entry._id)),
    tag: entry.tag,
    group1: entry.group1,
    protocolSourceConnectionNumber: new Double(num(entry.protocolSourceConnectionNumber)),
    action,
    level: new Double(num(entry.level)),
    reason: entry.reason || '',
    policy: '',
    by,
    observed: false,
    timeTag: new Date(),
    ...more,
  })
}

/**
 * Must be called BEFORE an operator changes alarmDisabled of a point: from
 * then on neither the service nor a release touches it.
 */
async function operatorChangesAlarms(mdb, id, disabled) {
  await mdb.collection(COLL_ENTRIES).updateOne({ _id: id }, [
    {
      $set: {
        setAlarmDisabled: false,
        operatorSet: true,
        // a point whose scan is off stays off
        ...(disabled
          ? {}
          : { level: { $cond: [{ $gte: ['$level', SCAN_OFF] }, '$level', new Double(THROTTLE)] } }),
      },
    },
    { $unset: 'applying' },
  ])
}

// The digital point when it is in its alarm state, and its alarm in the list.
async function missedAlarm(mdb, id) {
  const point = await mdb
    .collection(COLL_REALTIME)
    .findOne({ _id: id }, { projection: { sourceDataUpdate: 0 } })
  const value = num(point?.value)
  const state = num(point?.alarmState, -1)
  if (
    point?.type !== 'digital' ||
    point.alarmDisabled ||
    (state !== 0 && state !== 1) ||
    value !== state ||
    (point.isEvent && value === 0)
  )
    return {}
  const known = await mdb
    .collection(COLL_ALARMS)
    .findOne({ pointKey: id, active: true }, { sort: { timeTag: -1 } })
  return { point, known, value }
}

// fields of alarmsData as the data processors write them
function alarmDocument(p, value, now) {
  const text = String((value ? p.eventTextTrue : p.eventTextFalse) ?? '')
  return {
    tag: p.tag,
    pointKey: new Double(num(p._id)),
    group1: p.group1,
    group2: p.group2,
    description: p.description,
    type: p.type,
    priority: new Double(num(p.priority)),
    value: new Double(value),
    valueString: p.valueString ?? '',
    alarmText: text.trim() === '' ? (p.valueString ?? '') : text,
    timeTag: now,
    timeTagAtSource: p.timeTagAtSource ?? null,
    timeTagAtSourceOk: p.timeTagAtSourceOk ?? null,
    active: true,
    ack: 0,
    timeTagAck: null,
    ackUser: null,
    timeTagNormal: null,
  }
}

// Raises the alarm of a digital point that stayed in its alarm state. alarmId
// is the _id of the alarm, so that a repeated call inserts it once.
async function raiseDigital(mdb, id, alarmId) {
  const points = mdb.collection(COLL_REALTIME)
  const alarms = mdb.collection(COLL_ALARMS)
  for (let i = 0; i < RELEASE_ATTEMPTS; i++) {
    const { point, known, value } = await missedAlarm(mdb, id)
    if (!point) return false
    if (known) {
      if (num(known.ack, 1) === 0 && !point.alarmed)
        await points.updateOne(
          { _id: id, value, alarmed: { $ne: true } },
          { $set: { alarmed: true } }
        )
      return String(known._id) === String(alarmId)
    }
    // the processor writes the value and the alarm of a change separately: an
    // alarm that is not there yet must not be raised twice
    await sleep(timing.settleMs)
    const again = await missedAlarm(mdb, id)
    if (!again.point || again.known || again.value !== value) continue

    const now = new Date()
    const res = await points.updateOne(
      { _id: id, value, alarmDisabled: { $ne: true } },
      { $set: { alarmed: true, timeTagAlarm: now } }
    )
    if (!res.matchedCount) continue // it changed: the processor takes care
    const up = await alarms.updateOne(
      { _id: alarmId },
      { $setOnInsert: alarmDocument(point, value, now) },
      { upsert: true }
    )
    const priority = num(point.priority)
    if (up.upsertedCount && priority <= 1)
      await points.updateOne(
        { _id: beepPointKey },
        {
          $set: {
            value: new Double(1),
            valueString: 'Beep Active',
            timeTag: now,
            ...(priority === 0 ? { beepType: new Double(2) } : {}),
          },
          $addToSet: { beepGroup1List: point.group1 },
        }
      )
    // ends it when the point left the state meanwhile
    const last = await points.findOne(
      { _id: id },
      { projection: { value: 1, alarmState: 1 } }
    )
    if (!last || num(last.value) !== num(last.alarmState, -1))
      await alarms.updateOne(
        { _id: alarmId, active: true },
        { $set: { active: false, timeTagNormal: new Date() } }
      )
    return true
  }
  return false
}

const recheck = (mdb, entry, alarmId) =>
  entry.type === 'analog'
    ? requestRangeCheck(mdb.collection(COLL_REALTIME), entry._id).then(() => false)
    : raiseDigital(mdb, entry._id, alarmId)

/**
 * Ends an entry: alarms work again, and a point in alarm raises it. Every step
 * can be repeated, so an interrupted release is finished by the next call.
 * @returns {Promise<boolean>} true when an alarm was raised
 */
async function releaseEntry(mdb, entry, by, reason, onError = () => {}) {
  const entries = mdb.collection(COLL_ENTRIES)
  let e = entry
  if (!e.releasing) {
    const releasing = { id: new ObjectId(), at: new Date(), by, reason }
    e = await entries.findOneAndUpdate(
      { _id: entry._id, releasing: null },
      { $set: { releasing } },
      { returnDocument: 'after' }
    )
    if (!e) throw new SuppressionError(TAKEN)
  } else if (Date.now() - e.releasing.at.getTime() < STALE_RELEASE_MS)
    throw new SuppressionError(TAKEN)
  let raised = false
  if (e.setAlarmDisabled) {
    await mdb
      .collection(COLL_REALTIME)
      .updateOne({ _id: e._id, alarmDisabled: true }, { $set: { alarmDisabled: false } })
    raised = await recheck(mdb, e, e.releasing.id)
    // once more: the processor may have been handling a change with the
    // alarms still disabled
    setTimeout(
      () => recheck(mdb, e, new ObjectId()).catch(onError),
      timing.recheckMs
    ).unref()
  }
  await entries.deleteOne({ _id: e._id, 'releasing.id': e.releasing.id })
  await bump(mdb, e.protocolSourceConnectionNumber)
  await writeLog(mdb, e, 'release', by, { reason, since: e.since, alarmRaised: raised })
  return raised
}

/**
 * Sets alarmDisabled for an entry that already says so. Both documents are
 * written in one transaction: a release or an operator that comes between would
 * otherwise leave the alarms disabled without an entry.
 */
async function finishShelve(mdb, id) {
  await mdb.client.withSession((session) =>
    session.withTransaction(async () => {
      const r = await mdb.collection(COLL_ENTRIES).updateOne(
        { _id: id, setAlarmDisabled: true, releasing: null },
        { $unset: { applying: '' } },
        { session }
      )
      if (!r.matchedCount) throw new SuppressionError(TAKEN)
      await mdb.collection(COLL_REALTIME).updateOne(
        { _id: id, alarmDisabled: { $ne: true } },
        { $set: { alarmDisabled: true } },
        { session }
      )
    })
  )
}

// ---- requests -------------------------------------------------------------

const allowedGroup = (group1List, group1) =>
  !group1List?.length || group1List.includes(group1)

function pointFilter(params) {
  if (typeof params?.pointKey === 'number') return { _id: params.pointKey }
  if (typeof params?.tag === 'string' && params.tag) return { tag: params.tag }
  return null
}

/** Is the service that ends the entries running? */
async function serviceState(mdb) {
  const inst = await mdb.collection('protocolDriverInstances').findOne(
    { protocolDriver: SERVICE_DRIVER, enabled: { $ne: false } },
    { projection: { activeNodeKeepAliveTimeTag: 1, protocolDriverInstanceNumber: 1, stats: 1 } }
  )
  if (!inst) return { installed: false, running: false }
  const alive = await mdb.collection(COLL_REALTIME).findOne(
    { tag: `_System.Driver.${SERVICE_DRIVER}.${num(inst.protocolDriverInstanceNumber, 1)}.Alive` },
    { projection: { value: 1, invalid: 1 } }
  )
  const keepAlive = inst.activeNodeKeepAliveTimeTag
  const fresh =
    keepAlive instanceof Date && Date.now() - keepAlive.getTime() < SERVICE_STALE_MS
  return {
    installed: true,
    // the status tag is the first to be believed: it does not depend on the
    // clocks of the nodes
    running: alive && !alive.invalid ? num(alive.value) === 1 : fresh,
    historianLagSeconds: num(inst.stats?.historianLagSeconds),
    error: String(inst.stats?.error || ''),
    incidentsError: String(inst.stats?.incidentsError || ''),
    healthError: String(inst.stats?.healthError || ''),
    referenceError: String(inst.stats?.referenceError || ''),
    findingsHidden: num(inst.stats?.findingsHidden),
  }
}

async function protection(mdb, p) {
  if (num(p.priority) === 0) return 'priority 0'
  if (p.type === 'digital' && p.isEvent) return 'protection event'
  if (num(p.commandOfSupervised) !== 0) return 'has a command'
  // what the service found out: inputs of calculations, protected list...
  const report = await mdb.collection(COLL_LOG).findOne(
    { pointKey: p._id, action: 'report', reason: /^protected: / },
    { sort: { timeTag: -1 } }
  )
  return report ? report.reason.slice('protected: '.length) : ''
}

// The right that a change to an entry needs, as a text, or '' when the user may.
function missingRight(rights, level, old) {
  const alarms = level === SHELVE || (old?.setAlarmDisabled && !old.releasing)
  if (alarms && !rights?.disableAlarms) return 'disableAlarms'
  const scan = level !== SHELVE || num(old?.level) === SCAN_OFF
  return scan && !rights?.controlScan ? 'controlScan' : ''
}

/**
 * Throttles (level 1) or shelves (level 2) a point, or stops its scan (level
 * 3), for some time. All need disableAlarms; levels 1 and 3 need controlScan too. A shelved point stays shelved with its scan off. Called again
 * for a suppressed point it changes the level, the reason and the end.
 * @param {object} params { pointKey | tag, level, minutes, reason,
 *   intervalSeconds?, confirmed? }
 * @returns {Promise<object>} { ok } or { confirm: reason of the protection };
 *   throws SuppressionError with a text for the user
 */
async function suppressPoint(mdb, params, user, rights, onError) {
  const filter = pointFilter(params)
  if (!filter) throw new SuppressionError('No valid point')
  const level = params.level
  if (![THROTTLE, SHELVE, SCAN_OFF].includes(level))
    throw new SuppressionError('level must be 1, 2 or 3')
  const minutes = params.minutes
  if (typeof minutes !== 'number' || !(minutes >= 1 && minutes <= MAX_MINUTES[level]))
    throw new SuppressionError(`minutes must be from 1 to ${MAX_MINUTES[level]}`)
  const reason = typeof params.reason === 'string' ? params.reason.trim() : ''
  if (!reason || reason.length > MAX_REASON)
    throw new SuppressionError(`A reason of up to ${MAX_REASON} characters is needed`)
  const asked = params.intervalSeconds ?? (level === SHELVE ? 60 : 10)
  if (typeof asked !== 'number' || !(asked >= 1 && asked <= 3600))
    throw new SuppressionError('intervalSeconds must be from 1 to 3600')
  // every level stops alarms from being raised: a shelving disables them, a
  // throttled point loses changes and a point with its scan off has no values
  if (!rights?.disableAlarms) throw new SuppressionError('Require the disableAlarms right!')
  const mayNot = (old) => {
    const right = missingRight(rights, level, old)
    if (right) throw new SuppressionError(`Require the ${right} right!`)
  }
  mayNot(null)

  const p = await mdb
    .collection(COLL_REALTIME)
    .findOne(filter, { projection: { sourceDataUpdate: 0 } })
  if (!p || !allowedGroup(rights.group1List, p.group1))
    throw new SuppressionError('Point not found')
  if (String(p.tag).startsWith('_System.') || !['digital', 'analog'].includes(p.type) || p.origin === 'command')
    throw new SuppressionError('This point cannot be suppressed')
  const conn = await mdb.collection('protocolConnections').findOne(
    { protocolConnectionNumber: num(p.protocolSourceConnectionNumber) },
    { projection: { 'stats.scanRevision': 1, 'stats.scanOff': 1 } }
  )
  if (level === SCAN_OFF && (p.origin !== 'supervised' || conn?.stats?.scanOff !== true))
    throw new SuppressionError('The driver of this point cannot stop its scan')
  if (level === THROTTLE && (p.origin !== 'supervised' || conn?.stats?.scanRevision === undefined))
    throw new SuppressionError('The driver of this point cannot limit its traffic')
  if (!(await serviceState(mdb)).running)
    throw new SuppressionError('The alarm-analytics service is not running: nothing would end the suppression')
  if (params.confirmed !== true) {
    const why = await protection(mdb, p)
    if (why) return { ok: false, confirm: why }
  }

  const entries = mdb.collection(COLL_ENTRIES)
  let old = await entries.findOne({ _id: p._id })
  mayNot(old)
  if (old && (old.releasing || (level === THROTTLE && old.setAlarmDisabled))) {
    // the alarms come back: as in a release
    await releaseEntry(mdb, old, user, 'changed by ' + user, onError)
    old = null
    p.alarmDisabled = false
  }
  const now = new Date()
  const timeout = num(p.invalidDetectTimeout)
  const set = {
    level: new Double(level),
    scanMode: level === SCAN_OFF ? 'off' : 'throttled',
    intervalSeconds: new Double(timeout > 0 ? Math.min(asked, timeout / 3) : asked),
    by: user === AUTO_USER ? 'user ' + user : user,
    reason,
    policy: '',
    until: new Date(now.getTime() + minutes * 60000),
    needsReview: false,
  }
  // alarmDisabled is set only when it was not, after the entry says so
  const disable = level === SHELVE && !old?.setAlarmDisabled && !p.alarmDisabled
  if (disable) Object.assign(set, { setAlarmDisabled: true, applying: true, operatorSet: false })
  if (old) {
    const r = await entries.updateOne(
      { _id: p._id, releasing: null, setAlarmDisabled: old.setAlarmDisabled },
      { $set: set }
    )
    if (!r.matchedCount) throw new SuppressionError(TAKEN)
  } else {
    try {
      await entries.insertOne({
        _id: p._id,
        tag: p.tag,
        description: p.description ?? '',
        type: p.type,
        group1: p.group1 ?? '',
        protocolSourceConnectionNumber: new Double(num(p.protocolSourceConnectionNumber)),
        protocolSourceCommonAddress: p.protocolSourceCommonAddress ?? null,
        protocolSourceObjectAddress: p.protocolSourceObjectAddress ?? null,
        setAlarmDisabled: false,
        operatorSet: false,
        changes: new Double(0),
        since: now,
        ...set,
      })
    } catch (err) {
      if (err.code === 11000) throw new SuppressionError(TAKEN)
      throw err
    }
  }
  if (disable) await finishShelve(mdb, p._id)
  await bump(mdb, p.protocolSourceConnectionNumber)
  await writeLog(mdb, { ...p, level, reason }, ACTIONS[level], set.by, {
    since: old?.since ?? now,
    until: set.until,
  })
  return { ok: true, pointKey: num(p._id), tag: p.tag, until: set.until }
}

/** Releases a point, also when the service is stopped. */
async function releasePoint(mdb, params, user, rights, onError) {
  const filter = pointFilter(params)
  if (!filter) throw new SuppressionError('No valid point')
  const e = await mdb.collection(COLL_ENTRIES).findOne(filter)
  if (!e || !allowedGroup(rights?.group1List, e.group1))
    throw new SuppressionError('The point is not suppressed')
  if (
    num(e.level) === THROTTLE
      ? !rights?.controlScan && !rights?.disableAlarms
      : missingRight(rights, num(e.level), e)
  )
    throw new SuppressionError('No right to release this point')
  const alarmRaised = await releaseEntry(mdb, e, user, 'released by ' + user, onError)
  return { ok: true, pointKey: num(e._id), tag: e.tag, alarmRaised }
}

/** The suppressed points with their current value and traffic. */
async function listSuppressed(mdb, params, rights) {
  const filter = rights?.group1List?.length ? { group1: { $in: rights.group1List } } : {}
  const entries = mdb.collection(COLL_ENTRIES)
  if (params?.countOnly === true) return { count: await entries.countDocuments(filter) }
  const docs = await entries.find(filter).sort({ since: -1 }).toArray()
  const [points, conns, service] = await Promise.all([
    mdb.collection(COLL_REALTIME).find(
      { _id: { $in: docs.map((d) => d._id) } },
      {
        projection: {
          value: 1, valueString: 1, invalid: 1, alarmed: 1, alarmDisabled: 1, timeTag: 1, unit: 1,
          priority: 1, stateTextTrue: 1, stateTextFalse: 1, alarmState: 1, description: 1,
        },
      }
    ).toArray(),
    mdb.collection('protocolConnections').find(
      { protocolConnectionNumber: { $in: [...new Set(docs.map((d) => num(d.protocolSourceConnectionNumber)))] } },
      { projection: { name: 1, protocolConnectionNumber: 1, 'stats.suppressedPoints': 1, 'stats.scanRevision': 1 } }
    ).toArray(),
    serviceState(mdb),
  ])
  const pointOf = new Map(points.map((p) => [num(p._id), p]))
  const connOf = new Map(conns.map((c) => [num(c.protocolConnectionNumber), c]))
  const traffic = new Map()
  for (const c of conns)
    for (const t of c.stats?.suppressedPoints || []) traffic.set(num(t.pointKey), t)
  return {
    service,
    points: docs.map((d) => {
      const p = pointOf.get(num(d._id))
      const c = connOf.get(num(d.protocolSourceConnectionNumber))
      const t = traffic.get(num(d._id))
      return {
        pointKey: num(d._id),
        tag: d.tag,
        description: p?.description ?? d.description ?? '',
        type: d.type,
        group1: d.group1,
        connection: c?.name ?? '',
        throttled: c?.stats?.scanRevision !== undefined,
        level: num(d.level),
        scanOff: d.scanMode === 'off',
        shelved: !!d.setAlarmDisabled, // a release enables the alarms
        connectionNumber: num(d.protocolSourceConnectionNumber),
        intervalSeconds: num(d.intervalSeconds),
        auto: d.by === AUTO_USER,
        by: d.by,
        reason: d.reason,
        policy: d.policy || '',
        since: d.since,
        until: d.until,
        needsReview: !!d.needsReview,
        changes: t ? num(t.changes) : null,
        discarded: t ? num(t.discarded) : null,
        exists: !!p,
        value: num(p?.value),
        valueString: p?.valueString ?? '',
        valueTime: p?.timeTag ?? null,
        invalid: !!p?.invalid,
        alarmDisabled: !!p?.alarmDisabled,
        // what the operator cannot see in the alarm list
        inAlarmState: p?.type !== 'analog' && !!p && num(p.value) === num(p.alarmState, -1),
        priority: num(p?.priority),
      }
    }),
  }
}

/**
 * The points that their drivers write most often, from the stats of the
 * connections. Many writes with few changes are values sent again without need.
 */
async function listBusiest(mdb, params, rights) {
  const conns = await mdb.collection('protocolConnections').find(
    { 'stats.busiestPoints.0': { $exists: true }, 'stats.timeTag': { $gte: new Date(Date.now() - STATS_STALE_MS) } },
    { projection: { name: 1, protocolDriver: 1, protocolConnectionNumber: 1, 'stats.busiestPoints': 1, 'stats.scanOff': 1 } }
  ).toArray()
  const busy = conns
    .flatMap((c) => c.stats.busiestPoints.map((b) => ({ c, b })))
    .sort((x, y) => num(y.b.writes) - num(x.b.writes))
    .slice(0, MAX_BUSIEST)
  if (!busy.length) return { points: [] }
  // drivers know a point by its key or by its address
  const address = (o) =>
    JSON.stringify([
      num(o.protocolSourceConnectionNumber),
      ...ADDRESS_FIELDS.map((k) => (o[k] === undefined || o[k] === null ? '' : String(o[k]))),
    ])
  const whereOf = ({ c, b }) =>
    b.pointKey !== undefined
      ? { _id: num(b.pointKey) }
      : {
          protocolSourceConnectionNumber: num(c.protocolConnectionNumber),
          ...Object.fromEntries(ADDRESS_FIELDS.filter((k) => b[k] !== undefined).map((k) => [k, b[k]])),
        }
  const where = busy.map(whereOf)
  const [points, entries] = await Promise.all([
    mdb.collection(COLL_REALTIME).find(
      { $or: where, origin: 'supervised' },
      {
        projection: {
          tag: 1, description: 1, type: 1, group1: 1, protocolSourceConnectionNumber: 1,
          ...Object.fromEntries(ADDRESS_FIELDS.map((k) => [k, 1])),
        },
      }
    ).toArray(),
    mdb.collection(COLL_ENTRIES).find({}, { projection: { level: 1 } }).toArray(),
  ])
  const levelOf = new Map(entries.map((e) => [num(e._id), num(e.level)]))
  const byKey = new Map()
  for (const p of points)
    for (const k of [
      num(p._id),
      address(p),
      // drivers without a common address
      address({ ...p, protocolSourceCommonAddress: undefined }),
    ])
      byKey.set(k, [...(byKey.get(k) || []), p])
  return {
    points: busy.flatMap(({ c, b }, i) =>
      (byKey.get(where[i]._id ?? address(where[i])) || [])
        .filter((p) => allowedGroup(rights?.group1List, p.group1))
        .map((p) => ({
          pointKey: num(p._id),
          tag: p.tag,
          description: p.description ?? '',
          type: p.type,
          group1: p.group1,
          connection: c.name ?? '',
          driver: c.protocolDriver,
          writes: num(b.writes),
          changes: num(b.changes),
          canScanOff: c.stats.scanOff === true,
          level: levelOf.get(num(p._id)) ?? 0,
        }))
    ),
  }
}

/** Newest actions of the log. params: { days, tag, action, limit } */
async function listLog(mdb, params, rights) {
  const p = params || {}
  const days = Math.min(Math.max(num(p.days, 7), 0.01), 90)
  const q = { timeTag: { $gte: new Date(Date.now() - days * DAY_MS) } }
  if (rights?.group1List?.length) q.group1 = { $in: rights.group1List }
  if (typeof p.tag === 'string' && p.tag) q.tag = p.tag
  if (typeof p.action === 'string' && p.action) q.action = p.action
  const limit = Math.min(Math.max(Math.floor(num(p.limit, 500)), 1), MAX_LOG_ROWS)
  const rows = await mdb.collection(COLL_LOG).find(q).sort({ timeTag: -1 }).limit(limit).toArray()
  const plain = ['pointKey', 'protocolSourceConnectionNumber', 'level', 'changes', 'discarded']
  return {
    rows: rows.map((r) => ({
      ...r,
      ...Object.fromEntries(plain.filter((k) => k in r).map((k) => [k, num(r[k])])),
    })),
    truncated: rows.length === limit,
  }
}

// ---- policies -------------------------------------------------------------

const inRange = (v, lo, hi) => typeof v === 'number' && v >= lo && v <= hi
const isTextList = (v, max = 1000) =>
  Array.isArray(v) &&
  v.length <= max &&
  v.every((s) => typeof s === 'string' && s.trim() && s.length <= 200)

/** Checks a policy of the API. Returns { doc } to store or { error }. */
function policyOf(b) {
  const p = b && typeof b === 'object' ? b : {}
  const bad = (error) => ({ error })
  const m = p.match ?? {}
  const c = p.chatter ?? {}
  const name = typeof p.name === 'string' ? p.name.trim() : ''
  if (!name || name.length > 100) return bad('A name of up to 100 characters is needed')
  if (typeof p.enabled !== 'boolean') return bad('enabled must be true or false')
  if (!inRange(p.order ?? 0, -1e6, 1e6)) return bad('order must be a number')
  if (!['off', 'observe', 'enforce'].includes(p.mode)) return bad('mode must be off, observe or enforce')
  if (![1, 2].includes(p.maxLevel ?? 2)) return bad('maxLevel must be 1 or 2')
  if (!isTextList(m.group1 ?? []) || !isTextList(m.tags ?? [])) return bad('group1 and tags must be lists of names')
  if (!Array.isArray(m.types ?? []) || !(m.types ?? []).every((t) => t === 'digital' || t === 'analog'))
    return bad('types can have digital and analog')
  if (!inRange(m.priorityMin ?? 0, 0, 9)) return bad('priorityMin must be from 0 to 9')
  if (!Array.isArray(m.connections ?? []) || !(m.connections ?? []).every((n) => Number.isInteger(n)))
    return bad('connections must be a list of connection numbers')
  // the same ranges as ParseSettings of the service
  for (const [v, key, lo, hi] of [
    [c.changes ?? 5, 'changes', 2, 1e6],
    [c.analogChanges ?? 60, 'analogChanges', 2, 1e6],
    [c.windowSeconds ?? 60, 'windowSeconds', 20, 600],
    [c.quietMinutes ?? 10, 'quietMinutes', 1, 1440],
    [p.throttleSeconds ?? 10, 'throttleSeconds', 1, 60],
  ])
    if (!inRange(v, lo, hi)) return bad(`${key} must be from ${lo} to ${hi}`)
  const d = (v) => new Double(v)
  return {
    doc: {
      name,
      enabled: p.enabled,
      order: d(p.order ?? 0),
      match: {
        group1: (m.group1 ?? []).map((s) => s.trim()),
        tags: (m.tags ?? []).map((s) => s.trim()),
        types: [...new Set(m.types ?? [])],
        priorityMin: d(m.priorityMin ?? 0),
        connections: (m.connections ?? []).map(d),
      },
      mode: p.mode,
      maxLevel: d(p.maxLevel ?? 2),
      chatter: {
        changes: d(c.changes ?? 5),
        analogChanges: d(c.analogChanges ?? 60),
        windowSeconds: d(c.windowSeconds ?? 60),
        quietMinutes: d(c.quietMinutes ?? 10),
      },
      throttleSeconds: d(p.throttleSeconds ?? 10),
    },
  }
}

function settingsOf(b) {
  const s = b && typeof b === 'object' ? b : {}
  if (!isTextList(s.protectedTags ?? [], 10000)) return { error: 'protectedTags must be a list of names' }
  if (typeof (s.protectForwarded ?? false) !== 'boolean') return { error: 'protectForwarded must be true or false' }
  if (!inRange(s.budgetPercent ?? 2, 0, 100)) return { error: 'budgetPercent must be from 0 to 100' }
  if (!inRange(s.budgetPoints ?? 5, 0, 1e6)) return { error: 'budgetPoints must be from 0 to 1000000' }
  return {
    doc: {
      protectedTags: (s.protectedTags ?? []).map((x) => x.trim()),
      protectForwarded: s.protectForwarded ?? false,
      budgetPercent: new Double(s.budgetPercent ?? 2),
      budgetPoints: new Double(s.budgetPoints ?? 5),
    },
  }
}

/** Policies, site settings, and what each policy did in the last 7 days. */
async function listPolicies(mdb) {
  const [docs, use, service] = await Promise.all([
    mdb.collection(COLL_POLICIES).find({}).sort({ order: 1, name: 1 }).toArray(),
    mdb.collection(COLL_LOG).aggregate([
      { $match: { timeTag: { $gte: new Date(Date.now() - 7 * DAY_MS) }, by: AUTO_USER,
        action: { $in: ['throttle', 'shelve', 'report'] } } },
      { $group: { _id: { policy: '$policy', action: '$action', observed: '$observed', point: '$pointKey' }, n: { $sum: 1 } } },
      { $group: { _id: { policy: '$_id.policy', action: '$_id.action', observed: '$_id.observed' },
        points: { $sum: 1 }, times: { $sum: '$n' } } },
    ]).toArray(),
    serviceState(mdb),
  ])
  const settings = docs.find((d) => d._id === SETTINGS_ID) || {}
  return {
    service,
    policies: docs.filter((d) => d._id !== SETTINGS_ID),
    settings: {
      protectedTags: settings.protectedTags ?? [],
      protectForwarded: !!settings.protectForwarded,
      budgetPercent: num(settings.budgetPercent, 2),
      budgetPoints: num(settings.budgetPoints, 5),
    },
    use: use.map((u) => ({ policy: u._id.policy || '', action: u._id.action, observed: !!u._id.observed,
      points: u.points, times: u.times })),
  }
}

const objectId = (v) => {
  if (typeof v !== 'string' || !ObjectId.isValid(v)) throw new SuppressionError('No valid _id')
  return new ObjectId(v)
}

async function savePolicy(mdb, body) {
  const { doc, error } = policyOf(body)
  if (error) throw new SuppressionError(error)
  const coll = mdb.collection(COLL_POLICIES)
  const _id = body._id ? objectId(body._id) : new ObjectId()
  if (await coll.findOne({ name: doc.name, _id: { $ne: _id } }))
    throw new SuppressionError('There is another policy with this name')
  if (body._id) {
    const r = await coll.replaceOne({ _id }, doc)
    if (!r.matchedCount) throw new SuppressionError('The policy does not exist')
  } else await coll.insertOne({ _id, ...doc })
  return { ok: true, _id: String(_id) }
}

async function deletePolicy(mdb, body) {
  const r = await mdb.collection(COLL_POLICIES).deleteOne({ _id: objectId(body?._id) })
  if (!r.deletedCount) throw new SuppressionError('The policy does not exist')
  return { ok: true }
}

async function savePolicySettings(mdb, body) {
  const { doc, error } = settingsOf(body)
  if (error) throw new SuppressionError(error)
  await mdb.collection(COLL_POLICIES).replaceOne({ _id: SETTINGS_ID }, doc, { upsert: true })
  return { ok: true }
}

module.exports = {
  SuppressionError,
  operatorChangesAlarms,
  suppressPoint,
  releasePoint,
  listSuppressed,
  listBusiest,
  listLog,
  listPolicies,
  savePolicy,
  deletePolicy,
  savePolicySettings,
  policyOf,
  settingsOf,
  serviceState,
  timing,
}
