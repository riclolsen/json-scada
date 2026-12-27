/*
 * Sensor findings (sensorFindings): analog points with more noise than usual,
 * spikes, a wrong clock or drift, found by the alarm-analytics service
 * (src/alarm-analytics).
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 *
 * Here only `status`, `ignoredUntil`, `by`, `note` and `byTime` are changed,
 * by a person. Contract in docs/schema.md (sensorFindings).
 */

'use strict'

const { serviceState } = require('./point-suppression')

const COLL_FINDINGS = 'sensorFindings'
const COLL_REALTIME = 'realtimeData'
const DAY_MS = 24 * 3600 * 1000
const MAX_FINDINGS = 2000
const MAX_NOTE = 1000
const STATS_DAYS = 60 // kept by the service

class FindingError extends Error {}

const num = (v) => (Number.isFinite(Number(v)) ? Number(v) : 0)
const stationsOf = (rights) => (Array.isArray(rights?.group1List) ? rights.group1List : [])

// a finding of a device can be in stations the user may not see: the tag is
// of the first one
const seesTag = (d, stations) => !stations.length || stations.includes(d.group1List?.[0])
const visible = (stations) => (stations.length ? { group1List: { $in: stations } } : {})

async function findOne(mdb, id, stations) {
  if (typeof id !== 'string' || !id) throw new FindingError('id is not valid')
  const d = await mdb.collection(COLL_FINDINGS).findOne({ _id: id, ...visible(stations) })
  if (!d) throw new FindingError('Finding not found')
  return d
}

/** All the findings, the resolved ones of the last 90 days too. */
async function listFindings(mdb, _params, rights) {
  const stations = stationsOf(rights)
  const [service, docs] = await Promise.all([
    serviceState(mdb),
    mdb.collection(COLL_FINDINGS).find(visible(stations)).sort({ since: -1 }).limit(MAX_FINDINGS).toArray(),
  ])
  const [points, conns] = await Promise.all([
    mdb.collection(COLL_REALTIME)
      .find({ _id: { $in: docs.map((d) => d.pointKey) } }, { projection: { unit: 1 } })
      .toArray(),
    mdb.collection('protocolConnections')
      .find(
        { protocolConnectionNumber: { $in: [...new Set(docs.map((d) => num(d.protocolSourceConnectionNumber)))] } },
        { projection: { name: 1, protocolConnectionNumber: 1 } }
      )
      .toArray(),
  ])
  const unitOf = new Map(points.map((p) => [num(p._id), p.unit || '']))
  const connOf = new Map(conns.map((c) => [num(c.protocolConnectionNumber), c.name]))
  return {
    service,
    findings: docs.map((d) => {
      const mine = seesTag(d, stations)
      return {
        _id: d._id,
        kind: d.kind,
        pointKey: mine ? num(d.pointKey) : null,
        tag: mine ? d.tag : '',
        description: mine ? d.description : '',
        unit: d.reference ? d.reference.unit || '' : (unitOf.get(num(d.pointKey)) ?? ''),
        reference: (mine && d.reference?.name) || '',
        group1List: (d.group1List || []).filter((g) => !stations.length || stations.includes(g)),
        connection: connOf.get(num(d.protocolSourceConnectionNumber)) ?? '',
        points: num(d.points),
        value: num(d.value),
        usual: num(d.usual),
        since: d.since,
        lastSeen: d.lastSeen,
        status: d.status,
        ignoredUntil: d.ignoredUntil ?? null,
        resolvedAt: d.resolvedAt ?? null,
        by: d.by || '',
        note: d.note || '',
        byTime: d.byTime ?? null,
      }
    }),
  }
}

/**
 * What a person decided about a finding.
 * params: { id, action: 'accept' | 'ignore' | 'reopen', days (ignore: null =
 * for ever), note }
 */
async function setFinding(mdb, params, user, rights) {
  const { id, action, days = null, note = '' } = params
  if (typeof note !== 'string' || note.length > MAX_NOTE) throw new FindingError('note is not valid')
  const set = { note: note.trim(), by: user, byTime: new Date(), ignoredUntil: null }
  if (action === 'accept') set.status = 'accepted'
  else if (action === 'reopen') set.status = 'open'
  else if (action === 'ignore') {
    set.status = 'ignored'
    if (days !== null) {
      if (typeof days !== 'number' || !(days >= 1 && days <= 3650)) throw new FindingError('days is not valid')
      set.ignoredUntil = new Date(Date.now() + days * DAY_MS)
    }
  } else throw new FindingError('action is not valid')
  const d = await findOne(mdb, id, stationsOf(rights))
  // the service may resolve it at any time
  const r = await mdb.collection(COLL_FINDINGS).updateOne({ _id: d._id, status: { $ne: 'resolved' } }, { $set: set })
  if (!r.matchedCount) throw new FindingError('The finding is already resolved')
  return { ok: true, pointKey: num(d.pointKey), tag: d.tag }
}

// what each kind is judged on: by hour, the spikes and the drift by day
const TREND_SQL = {
  noise: 'SELECT hour AS time, noise AS value FROM analytics.signal_stats WHERE tag = $1 AND hour >= $2 ORDER BY 1',
  spikes: `SELECT to_timestamp(floor(extract(epoch FROM hour) / 86400) * 86400) AS time, sum(spikes)::int AS value
    FROM analytics.signal_stats WHERE tag = $1 AND hour >= $2 GROUP BY 1 ORDER BY 1`,
  clock: `SELECT hour AS time, clock_offset AS value FROM analytics.signal_stats
    WHERE tag = $1 AND hour >= $2 AND clock_offset IS NOT NULL ORDER BY 1`,
  drift: `SELECT to_timestamp(floor(extract(epoch FROM hour) / 86400) * 86400) AS time,
      percentile_cont(0.5) WITHIN GROUP (ORDER BY value) AS value
    FROM analytics.reference_stats WHERE item = $1 AND hour >= $2 AND source = $3 GROUP BY 1 ORDER BY 1`,
}

/** The statistics behind a finding, of the last weeks. params: { id } */
async function findingTrend(mdb, getPool, params, rights) {
  const stations = stationsOf(rights)
  const d = await findOne(mdb, params.id, stations)
  if (!seesTag(d, stations)) throw new FindingError('Finding not found')
  const sql = TREND_SQL[d.kind]
  if (!sql) return { rows: [] }
  const from = new Date((Math.floor(Date.now() / DAY_MS) - STATS_DAYS) * DAY_MS)
  try {
    const { rows } = await getPool().query(sql, d.reference ? [d.reference.item, from, d.reference.source] : [d.tag, from])
    return { rows: rows.map((r) => [r.time.getTime(), r.value]) }
  } catch (err) {
    throw new FindingError('Historian error: ' + err.message)
  }
}

module.exports = { FindingError, listFindings, setFinding, findingTrend }
