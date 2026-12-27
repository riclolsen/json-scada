/*
 * Sensor findings of the Sensor Health page (app/services/sensor-findings.js).
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 */

'use strict'

const Log = require('../../simple-logger')
const db = require('../models')
const UserActionsQueue = require('../../userActionsQueue')
const { getPgPool } = require('../../pg-pool')
const Findings = require('../services/sensor-findings')

const handler = (run, action) => async (req, res) => {
  try {
    const conn = db.mongoose.connection
    if (conn.readyState !== 1) {
      res.status(200).send({ error: 'Database unavailable', unavailable: true })
      return
    }
    const username = req.token?.username || 'unknown'
    const r = await run(conn.db, req.body || {}, username, req.rights)
    if (action)
      UserActionsQueue.enqueue({
        username, pointKey: r.pointKey, tag: r.tag, action, properties: req.body, timeTag: new Date(),
      })
    res.status(200).send({ error: false, ...r })
  } catch (err) {
    if (err instanceof Findings.FindingError) {
      res.status(200).send({ error: err.message })
      return
    }
    Log.log('sensor findings error: ' + err.message)
    res.status(200).send({ error: 'Database error' })
  }
}

exports.listSensorFindings = handler((mdb, body, _user, rights) => Findings.listFindings(mdb, body, rights))
exports.getSensorTrend = handler((mdb, body, _user, rights) => Findings.findingTrend(mdb, getPgPool, body, rights))
exports.setSensorFinding = handler(Findings.setFinding, 'setSensorFinding')
