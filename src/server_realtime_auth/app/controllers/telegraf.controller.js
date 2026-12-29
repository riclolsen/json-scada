/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Admin API of the TELEGRAF driver: the input catalog and the validation of a
// connection draft.

'use strict'

const Log = require('../../simple-logger')
const db = require('../models')
const UserActionsQueue = require('../../userActionsQueue')
const { checkToken } = require('../middlewares/authJwt')
const TelegrafConfig = require('../services/telegraf/config')

exports.catalog = async (req, res) => {
  try {
    res.status(200).send({ error: false, ...TelegrafConfig.loadCatalog() })
  } catch (err) {
    Log.log('telegraf catalog: ' + err.message)
    res.status(200).send({ error: 'The input catalog of the TELEGRAF driver is not available.' })
  }
}

exports.validate = async (req, res) => {
  try {
    const connection = req.body?.connection
    if (!connection || typeof connection !== 'object')
      return res.status(200).send({ error: 'No connection to validate!' })
    const ck = req.token || checkToken(req)
    UserActionsQueue.enqueue({
      username: ck?.username,
      action: 'validateTelegrafConnection',
      properties: {
        protocolConnectionNumber: Number(connection.protocolConnectionNumber),
        protocolDriverInstanceNumber: Number(connection.protocolDriverInstanceNumber),
      },
      timeTag: new Date(),
    })
    const others = await otherConnections(connection)
    // as a save stores it
    const stored = { ...connection, commandsEnabled: false }
    res.status(200).send({ error: false, ...TelegrafConfig.validateConnection(stored, others) })
  } catch (err) {
    Log.log('telegraf validate: ' + err.message)
    res.status(200).send({ error: 'Operation failed, see the server log.' })
  }
}

// The other connections of the instance of a draft.
async function otherConnections(connection) {
  const all = await db.protocolConnection
    .find({
      protocolDriver: 'TELEGRAF',
      protocolDriverInstanceNumber: Math.trunc(Number(connection.protocolDriverInstanceNumber)) || 1,
    })
    .lean()
    .exec()
  return all.filter((c) => String(c._id) !== String(connection._id))
}

exports.otherConnections = otherConnections
