// Points with their traffic or alarms suppressed (pointSuppressions), through
// the auth routes of server_realtime_auth (app/services/point-suppression.js).
import { userHasRight } from './viewerHelpers'

export async function call(route, body = {}) {
  const resp = await fetch('/Invoke/auth/' + route, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
    body: JSON.stringify(body),
  })
  const json = await resp.json().catch(() => null)
  if (!json || json.error || !resp.ok)
    throw new Error(json?.error || json?.message || 'HTTP ' + resp.status)
  return json
}

// level 1 limits the traffic, level 2 also disables the alarms, level 3 stops
// the scan. All stop alarms from being raised
export const canSuppress = (level) =>
  userHasRight('disableAlarms') && (level === 2 || userHasRight('controlScan'))
export const canSuppressAny = () => [1, 2, 3].some(canSuppress)
/** As releasePoint of the server. An item of listSuppressedPoints. */
export const canRelease = ({ level, shelved }) =>
  level >= 3
    ? userHasRight('controlScan') && (!shelved || userHasRight('disableAlarms'))
    : userHasRight('disableAlarms') || (level < 2 && userHasRight('controlScan'))
/** Name, color and hint (keys) of a level. */
export const levelOf = (level) =>
  level >= 3
    ? { text: 'suppression.scanOff', color: 'error', hint: 'suppression.scanOffHint' }
    : level === 2
      ? { text: 'suppression.shelved', color: 'warning', hint: 'suppression.shelveHint' }
      : { text: 'suppression.throttled', color: 'info', hint: 'suppression.throttleHint' }

/** Number of suppressed points the user may see, or null when unknown. */
export async function countSuppressed() {
  try {
    return (await call('listSuppressedPoints', { countOnly: true })).count
  } catch {
    return null
  }
}

/** "2 h 05 min" until a date; '' when it is over. */
export function timeLeft(until, now = Date.now()) {
  const min = Math.ceil((new Date(until).getTime() - now) / 60000)
  if (!(min > 0)) return ''
  if (min < 60) return min + ' min'
  return Math.floor(min / 60) + ' h ' + String(min % 60).padStart(2, '0') + ' min'
}
