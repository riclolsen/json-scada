/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */


// Equipment models edited in the AdminUI: POST auth/equipmentModels/* (isAdmin,
// auth.routes.js). The models live in PostgreSQL (services/equipment-models.js).
// Answers carry an `error` field on failure. Deploys and deletions are logged as
// user actions.

'use strict'

const Log = require('../../simple-logger')
const { getPgPool } = require('../../pg-pool')
const UserActionsQueue = require('../../userActionsQueue')
const models = require('../services/equipment-models')

function registerUserAction(req, action, properties) {
  UserActionsQueue.enqueue({
    username: req.token ? req.token.username : '',
    properties,
    action,
    timeTag: new Date(),
  })
}

// What the administrator may read of a failure: our own messages and those of
// the database about the statement; connection problems and others are logged.
function errorText(err) {
  if (err instanceof models.ModelError) return err.message
  if (err?.severity && /^[0-9A-Z]{5}$/.test(err.code || ''))
    return ['PostgreSQL: ' + err.message, err.detail].filter(Boolean).join(' - ')
  Log.log('Equipment models: ' + (err?.stack || err))
  return 'The equipment model request failed: check that PostgreSQL is running and see the server log.'
}

const isText = (v) => typeof v === 'string' && v !== ''

// Wraps a handler that returns the answer or throws.
const route = (work) => async (req, res) => {
  try {
    res.send(await work(req.body || {}, req))
  } catch (err) {
    res.status(200).send({ error: errorText(err) })
  }
}

function target({ schema, name }) {
  if (!isText(schema) || !isText(name)) throw new models.ModelError('Invalid equipment model name.')
  return [schema, name]
}

exports.listModels = route(async () => ({ models: await models.listModels(getPgPool()) }))

exports.listTemplates = route(async () => ({ templates: await models.listTemplates() }))

exports.getModel = route((body) => models.getModel(getPgPool(), ...target(body)))

exports.validateModel = route((body) => models.validate(getPgPool(), body.model))

exports.previewModel = route((body) =>
  models.preview(getPgPool(), body.model, {
    view: body.view,
    bucket: body.bucket || undefined,
    assetId: body.assetId || undefined,
  }))

exports.findInstances = route((body) => models.findInstances(getPgPool(), body.model))

// Dry run of deployModel: everything is executed and rolled back.
exports.planModel = route(async (body) => ({
  plan: await models.deploy(getPgPool(), body.model, body.revision, false),
}))

exports.deployModel = route(async (body, req) => {
  const plan = await models.deploy(getPgPool(), body.model, body.revision, true)
  const { schema, name, version, action } = plan
  registerUserAction(req, 'deployEquipmentModel', { schema, name, version, action })
  return { plan }
})

exports.deleteModel = route(async (body, req) => {
  const [schema, name] = target(body)
  const { views, version } = await models.remove(getPgPool(), schema, name, body.revision)
  registerUserAction(req, 'deleteEquipmentModel', { schema, name, version })
  return { views }
})
