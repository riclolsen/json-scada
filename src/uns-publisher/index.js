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

'use strict'

// Unified Namespace publisher: polls the equipment model views of PostgreSQL
// and publishes the model instances to an MQTT broker. See README.md.
//
// MongoDB is used only for the connection document, the redundancy keep-alive
// and the connection stats. No change streams, no reads of realtimeData.

const path = require('path')
const { MongoClient } = require('mongodb')
const Log = require('./simple-logger')
const AppDefs = require('./app-defs')
const LoadConfig = require('./load-config')
const Redundancy = require('./redundancy')
const { Engine } = require('./lib/engine')
const { Poller } = require('./lib/poller')
const { Publisher } = require('./lib/publisher')
const { Spool } = require('./lib/spool')
const { connectionConfig } = require('./lib/pg-connection')
const { publisherSettings } = require('./lib/options')

const log = (msg, level) => Log.log(msg, level)
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

process.on('uncaughtException', (err) =>
  log('Uncaught Exception: ' + (err.stack || err))
)
process.on('unhandledRejection', (err) =>
  log('Unhandled Rejection: ' + (err?.stack || err))
)

const configObj = LoadConfig()
const MongoStatus = { HintMongoIsConnected: false }
let settings = null
let connectionNumber = null
let connections = null // MongoDB collection
let running = null // { engine, publisher, poller } while this node is active
let lastStats = { isConnected: null, time: 0 }

const spoolDir =
  process.env[AppDefs.ENV_PREFIX + 'SPOOL_DIR'] ||
  path.join(__dirname, '..', '..', 'log', 'uns-spool')

function activate() {
  const { options } = settings
  const dir = path.join(spoolDir, 'instance-' + configObj.Instance)
  let spool
  try {
    spool = new Spool({
      dir,
      maxBytes: options.spoolMaxMB * 1048576,
      maxAgeMs: options.spoolMaxHours * 3600000,
      log,
    })
  } catch (err) {
    if (!['EACCES', 'EPERM', 'EROFS'].includes(err.code)) throw err
    throw Object.assign(
      new Error(
        `The offline storage folder ${dir} is not writable (${err.code}). Give it to the service user, or set ${AppDefs.ENV_PREFIX}SPOOL_DIR to another folder.`
      ),
      { stack: null }
    )
  }
  const publisher = new Publisher({
    urls: settings.urls,
    mqttOptions: {
      ...settings.mqtt,
      keepalive: AppDefs.MQTT_KEEPALIVE,
      connectTimeout: AppDefs.MQTT_CONNECT_TIMEOUT * 1000,
      reconnectPeriod: AppDefs.MQTT_RECONNECT_PERIOD * 1000,
    },
    enterprise: settings.enterprise,
    id: settings.id,
    spool,
    replayRate: options.replayMessagesPerSecond,
    onLive: (found) => engine.onLive(found),
    log,
  })
  const poller = new Poller({
    config: connectionConfig(configObj.postgresqlConnectionString),
    log,
  })
  const engine = new Engine({
    poller,
    publisher,
    options,
    nodeName: configObj.nodeName,
    log,
  })
  running = { engine, publisher }
  publisher.start()
  engine.run()
}

async function deactivate() {
  const { engine, publisher } = running
  running = null
  await engine.stop()
  await publisher.stop()
  lastStats = { isConnected: null, time: 0 }
  // unless the node that took over already wrote its own
  await connections
    .updateOne(
      {
        protocolConnectionNumber: connectionNumber,
        'stats.nodeName': configObj.nodeName,
      },
      { $set: { 'stats.isConnected': false } },
      { timeoutMS: 3000 }
    )
    .catch((err) => log('MongoDB - Stats not updated: ' + err.message))
}

// The connection document of this instance, read once.
async function loadSettings(db) {
  connections = db.collection(configObj.ProtocolConnectionsCollectionName)
  const found = await connections
    .find({
      protocolDriver: AppDefs.NAME,
      protocolDriverInstanceNumber: configObj.Instance,
    })
    .toArray()
  if (found.length === 0) fatal('No protocol connection found for this instance!')
  if (found.length > 1)
    log('Connection - Only the first connection of the instance is used')
  const connection = found[0]
  if (connection.enabled === false) fatal('Connection disabled, exiting!')
  connectionNumber = connection.protocolConnectionNumber
  settings = publisherSettings(connection, configObj.Instance, log)
  if (settings.problem) fatal('Connection - ' + settings.problem)
  log(
    `Connection - ${connectionNumber} (${connection.name}), ` +
      `enterprise "${settings.enterprise}", publisher id "${settings.id}"`
  )
}

function fatal(message) {
  log(message)
  process.exit(1)
}

async function updateStats() {
  if (!running) return
  const isConnected = running.publisher.connected
  if (
    isConnected === lastStats.isConnected &&
    Date.now() - lastStats.time < AppDefs.STATS_INTERVAL_MS
  )
    return
  lastStats = { isConnected, time: Date.now() }
  const { engine, publisher } = running
  const stats = {
    isConnected,
    nodeName: configObj.nodeName,
    timeTag: new Date(),
    source: engine.source,
    assets: engine.index.topics.size,
    skippedAssets: engine.index.skipped.length,
    published: publisher.counters.published,
    spoolPending: publisher.spool.pending,
    spoolDropped: publisher.spool.dropped,
    lastCycleMs: engine.lastCycleMs,
  }
  try {
    await connections.updateOne(
      { protocolConnectionNumber: connectionNumber },
      { $set: { stats } }
    )
  } catch (err) {
    log('MongoDB - Stats not updated: ' + err.message)
  }
}

async function mongoLoop() {
  let client = null
  while (true) {
    try {
      if (client === null) {
        log('MongoDB - Connecting...')
        client = await MongoClient.connect(
          configObj.mongoConnectionString,
          configObj.MongoConnectionOptions
        )
        log('MongoDB - Connected')
        MongoStatus.HintMongoIsConnected = true
        const db = client.db(configObj.mongoDatabaseName)
        if (settings === null) await loadSettings(db)
        else
          connections = db.collection(configObj.ProtocolConnectionsCollectionName)
        Redundancy.Start(5000, client, db, configObj, MongoStatus)
      }
      await sleep(5000)
      await client.db('admin').command({ ping: 1 }, { timeoutMS: 10000 })
    } catch (err) {
      log('MongoDB - ' + err.message)
      MongoStatus.HintMongoIsConnected = false
      if (client) client.close().catch(() => {})
      client = null
      await sleep(5000)
    }
  }
}

// Follow the redundancy state.
async function activityLoop() {
  while (!stopping) {
    try {
      const active = Redundancy.ProcessStateIsActive() && settings !== null
      if (active && !running) activate()
      else if (!active && running) await deactivate()
      await updateStats()
    } catch (err) {
      log('Error: ' + (err.stack || err.message || err))
      await sleep(5000)
    }
    await sleep(500)
  }
}

let stopping = false
async function shutdown(signal) {
  if (stopping) return
  stopping = true
  log(`Received ${signal}, stopping...`)
  try {
    if (running) await deactivate()
  } catch (err) {
    log('Error: ' + err.message)
  }
  process.exit(0)
}
process.on('SIGINT', () => shutdown('SIGINT'))
process.on('SIGTERM', () => shutdown('SIGTERM'))

mongoLoop()
activityLoop()
