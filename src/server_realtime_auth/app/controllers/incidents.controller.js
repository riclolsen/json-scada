/*
 * Alarm incidents of the Alarms Viewer (app/services/alarm-incidents.js).
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 */

'use strict'

const Log = require('../../simple-logger')
const db = require('../models')
const UserActionsQueue = require('../../userActionsQueue')
const Incidents = require('../services/alarm-incidents')

function nativeDb() {
  const conn = db.mongoose.connection
  return conn.readyState === 1 ? conn.db : null
}
const logError = (err) => Log.log('alarm incidents error: ' + err.message)

const handler = (run, audit) => async (req, res) => {
  try {
    const mdb = nativeDb()
    if (!mdb) {
      res.status(200).send({ error: 'Database unavailable', unavailable: true })
      return
    }
    const username = req.token?.username || 'unknown'
    const r = await run(mdb, req.body || {}, username, req.rights)
    if (audit) UserActionsQueue.enqueue({ username, ...audit(req.body || {}, r), timeTag: new Date() })
    res.status(200).send({ error: false, ...r })
  } catch (err) {
    if (err instanceof Incidents.IncidentError) {
      res.status(200).send({ error: err.message })
      return
    }
    logError(err)
    res.status(200).send({ error: 'Database error' })
  }
}

exports.listAlarmIncidents = handler((mdb, body, _user, rights) => Incidents.listIncidents(mdb, body, rights))
exports.getAlarmIncident = handler((mdb, body, _user, rights) => Incidents.getIncident(mdb, body, rights))
exports.ackAlarmList = handler(
  (mdb, body, user, rights) => Incidents.ackAlarmList(mdb, body, user, rights, logError),
  Incidents.ackAudit
)
exports.removeAlarmFromIncident = handler(
  (mdb, body, user, rights) => Incidents.removeAlarm(mdb, body, user, rights),
  Incidents.removeAudit
)
