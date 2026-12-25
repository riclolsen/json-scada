'use strict'
/*
 * Settings of the IEC 60870-5-101/103/104 connections that have no default in
 * the schema: a value not given (or not valid) is stored as null, and the
 * driver uses its own default.
 */

const LINK_CLIENTS = ['IEC60870-5-101', 'IEC60870-5-103']
const SERVERS = ['IEC60870-5-101_SERVER', 'IEC60870-5-104_SERVER']
const CLOCK_SYNC_MODES = ['ignore', 'reject', 'set']

function numberOrNull(body, key, max = Infinity) {
  if (!(key in body)) return
  const value = body[key]
  const n = value === null || value === '' ? NaN : Number(value)
  body[key] = Number.isFinite(n) && n >= 0 ? Math.min(max, n) : null
}

// Normalizes, in place, the settings of a connection received from the UI.
function iecConnectionSettings(body) {
  if (LINK_CLIENTS.includes(body?.protocolDriver)) {
    numberOrNull(body, 'linkMaxRetries', 255)
    if (body.linkMaxRetries) body.linkMaxRetries = Math.floor(body.linkMaxRetries)
  }
  if (SERVERS.includes(body?.protocolDriver)) {
    if (!CLOCK_SYNC_MODES.includes(body.clockSyncMode)) body.clockSyncMode = 'ignore'
    numberOrNull(body, 'clockSyncMaxStep')
    numberOrNull(body, 'clockSyncDeadband')
    numberOrNull(body, 'clockSyncMinInterval')
    body.localSelectConfirm = body.localSelectConfirm === true
  }
}

module.exports = { iecConnectionSettings }
