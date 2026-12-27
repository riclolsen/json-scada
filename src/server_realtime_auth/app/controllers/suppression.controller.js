/*
 * Suppressed points and their policies (app/services/point-suppression.js).
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 */

'use strict'

const Log = require('../../simple-logger')
const db = require('../models')
const UserActionsQueue = require('../../userActionsQueue')
const Suppression = require('../services/point-suppression')

function nativeDb() {
  const conn = db.mongoose.connection
  return conn.readyState === 1 ? conn.db : null
}

// action: name in userActions, for the calls that change something
const handler = (run, action) => async (req, res) => {
  try {
    const mdb = nativeDb()
    if (!mdb) {
      res.status(200).send({ error: 'Database unavailable', unavailable: true })
      return
    }
    const username = req.token?.username || 'unknown'
    const r = await run(mdb, req.body || {}, username, req.rights)
    if (action && r.ok)
      UserActionsQueue.enqueue({
        username,
        ...(r.pointKey !== undefined ? { pointKey: r.pointKey, tag: r.tag } : {}),
        action,
        properties: req.body,
        timeTag: new Date(),
      })
    res.status(200).send({ error: false, ...r })
  } catch (err) {
    if (err instanceof Suppression.SuppressionError) {
      res.status(200).send({ error: err.message })
      return
    }
    Log.log('point suppression error: ' + err.message)
    res.status(200).send({ error: 'Database error' })
  }
}
const logError = (err) => Log.log('point suppression recheck error: ' + err.message)

exports.listSuppressedPoints = handler((mdb, body, _user, rights) =>
  Suppression.listSuppressed(mdb, body, rights)
)
exports.listBusiestPoints = handler((mdb, body, _user, rights) =>
  Suppression.listBusiest(mdb, body, rights)
)
exports.listSuppressionLog = handler((mdb, body, _user, rights) =>
  Suppression.listLog(mdb, body, rights)
)
exports.suppressPoint = handler(
  (mdb, body, user, rights) => Suppression.suppressPoint(mdb, body, user, rights, logError),
  'suppressPoint'
)
exports.releasePoint = handler(
  (mdb, body, user, rights) => Suppression.releasePoint(mdb, body, user, rights, logError),
  'releasePoint'
)
exports.listAlarmPolicies = handler((mdb) => Suppression.listPolicies(mdb))
exports.saveAlarmPolicy = handler((mdb, body) => Suppression.savePolicy(mdb, body), 'saveAlarmPolicy')
exports.deleteAlarmPolicy = handler((mdb, body) => Suppression.deletePolicy(mdb, body), 'deleteAlarmPolicy')
exports.saveAlarmPolicySettings = handler(
  (mdb, body) => Suppression.savePolicySettings(mdb, body),
  'saveAlarmPolicySettings'
)
