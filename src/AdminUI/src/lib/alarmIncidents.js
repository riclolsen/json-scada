// Alarm incidents (alarmIncidents) of the Alarms Viewer, through the auth
// routes of server_realtime_auth (app/services/alarm-incidents.js).
import { call } from './suppression'

export const INCIDENT_KINDS = ['protection', 'breakers', 'limits', 'others']
const MAX_ACK_IDS = 10000 // of the server

/** All the alarms of an incident, by event time: { incident, alarms }. */
export const readIncident = (incidentId) => call('getAlarmIncident', { incidentId })

/** Acknowledges these alarms and no other. */
export const ackAlarms = (alarmIds, incidentId) =>
  call('ackAlarmList', { alarmIds: alarmIds.slice(0, MAX_ACK_IDS), ...(incidentId ? { incidentId } : {}) })

export const removeFromIncident = (incidentId, alarmId) =>
  call('removeAlarmFromIncident', { incidentId, alarmId })

/**
 * The repeated alarms of a point that chatters as one row: the newest, with
 * their number in `repeats` and their ids in `ids`. Rows of priority 0 stay.
 */
export function collapseChattering(rows, throttled) {
  if (!throttled.size) return rows
  const groups = new Map()
  for (const r of rows)
    if (r.priority !== 0 && throttled.has(r.pointKey)) {
      const g = groups.get(r.pointKey)
      if (g) g.push(r)
      else groups.set(r.pointKey, [r])
    }
  const out = []
  for (const r of rows) {
    const g = groups.get(r.pointKey)
    if (!g || g.length < 2 || r.priority === 0) out.push(r)
    else if (g[0] === r)
      // keeps the formatted times of the row, which are getters
      out.push(Object.create(r, Object.getOwnPropertyDescriptors({
        rowId: 'chattering' + r.pointKey,
        repeats: g.length,
        ids: g.filter((a) => !a.acked).map((a) => a._id),
        acked: g.every((a) => a.acked),
        active: g.some((a) => a.active),
      })))
  }
  return out
}

/**
 * What the Incidents mode shows. rows: alarms outside incidents and every
 * alarm of priority 0, which must never be inside a card only: these come
 * first, not to be out of sight in a long list. cards: the
 * incidents with at least an alarm that passes the filters, those with alarms
 * to acknowledge first. `ackIds` are the alarms that a card acknowledges:
 * those it was showing, without the ones of priority 0, which have their row.
 * limited: the list does not hold every open alarm, so a card can have none.
 */
export function splitIncidents(alarms, incidents, throttled, passes, limited = false) {
  const critical = []
  const rows = []
  const cards = new Map(incidents.map((i) => [i._id, { ...i, ackIds: [], critical: 0, shown: 0, loaded: 0 }]))
  for (const a of alarms) {
    const card = cards.get(a.incidentId)
    const ok = passes(a)
    if (ok && a.priority === 0) critical.push(a)
    else if (ok && !card) rows.push(a)
    if (card) card.loaded++
    if (!card || !ok) continue
    card.shown++
    if (a.priority === 0) card.critical++
    else if (!a.acked) card.ackIds.push(a._id)
  }
  return {
    rows: critical.concat(collapseChattering(rows, throttled)),
    cards: [...cards.values()]
      .filter((c) => c.shown > 0 || (limited && !c.loaded))
      .sort((a, b) => (b.unacked > 0) - (a.unacked > 0) || String(b.timeBegin).localeCompare(String(a.timeBegin))),
  }
}

/** The reasons of a cause in the language of the user. */
export function reasonText(reasons, t) {
  return (reasons || [])
    .map(({ code, n, of }) => t('alarmsViewer.incidents.reasons.' + (code === 'first' && n > 0 ? 'firstBy' : code), { n, of }))
    .join(', ')
}
