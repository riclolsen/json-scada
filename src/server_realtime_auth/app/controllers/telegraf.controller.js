/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Admin API of the TELEGRAF driver: the input catalog, the plugins of the
// installed Telegraf, and the validation and preview of a connection draft.

'use strict'

const Log = require('../../simple-logger')
const db = require('../models')
const UserActionsQueue = require('../../userActionsQueue')
const { checkToken } = require('../middlewares/authJwt')
const TelegrafConfig = require('../services/telegraf/config')
const Previews = require('../services/telegraf/previews')
const PluginJobs = require('../services/telegraf/pluginJobs')

const database = () => db.protocolConnection.db.db

function audit(req, action, properties) {
  const ck = req.token || checkToken(req)
  UserActionsQueue.enqueue({ username: ck?.username, action, properties, timeTag: new Date() })
  return ck?.username
}

const numbersOf = (connection) => ({
  protocolConnectionNumber: Number(connection.protocolConnectionNumber),
  protocolDriverInstanceNumber: Number(connection.protocolDriverInstanceNumber),
})

// An admin request that a driver node answers; failures are logged, not sent.
const previewRoute = (name, run) => async (req, res) => {
  try {
    res.status(200).send(await run(req))
  } catch (err) {
    Log.log(name + ': ' + err.message)
    res.status(200).send({ error: 'Operation failed, see the server log.' })
  }
}

// A managed preview contacts the device, so it is asked for explicitly.
exports.preview = previewRoute('telegraf preview', async (req) => {
  const connection = req.body?.connection
  if (!connection || typeof connection !== 'object') return { error: 'No connection to preview!' }
  const stored = { ...connection, commandsEnabled: false }
  const { errors } = TelegrafConfig.validateConnection(stored, await otherConnections(connection))
  if (errors.length) {
    audit(req, 'previewTelegrafConnection', { ...numbersOf(connection), outcome: 'invalid' })
    return { error: errors.join('; ') }
  }
  const ck = req.token || checkToken(req)
  const result = await Previews.submit(database(), stored, ck?.username)
  audit(req, 'previewTelegrafConnection', { ...numbersOf(connection), outcome: result.error ? 'busy' : 'submitted' })
  return result
})

exports.getPreview = previewRoute('telegraf preview read', (req) => {
  const ck = req.token || checkToken(req)
  return Previews.read(database(), req.body?.id, ck?.username)
})

exports.cancelPreview = previewRoute('telegraf preview cancel', (req) => {
  const ck = req.token || checkToken(req)
  return Previews.cancel(database(), req.body?.id, ck?.username)
})

// The plugins of the Telegraf of an instance, or the settings of one of them.
exports.plugins = previewRoute('telegraf plugins', (req) =>
  PluginJobs.ask(database(), {
    instance: req.body?.protocolDriverInstanceNumber,
    kind: req.body?.kind,
    plugin: req.body?.plugin,
  })
)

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
