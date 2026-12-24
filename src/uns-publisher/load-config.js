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

const fs = require('fs')
const { ReadPreference } = require('mongodb')
const Log = require('./simple-logger')
const AppDefs = require('./app-defs')

// Arguments: [instance] [logLevel] [configFile]
function LoadConfig() {
  const [instanceArg, logLevelArg, configFileArg] = process.argv.slice(2)
  const configFile =
    configFileArg || process.env.JS_CONFIG_FILE || '../../conf/json-scada.json'
  Log.log('Config - Config File: ' + configFile)

  let configObj
  try {
    configObj = JSON.parse(fs.readFileSync(configFile, 'utf8'))
  } catch (err) {
    Log.log('Config - Cannot read the config file: ' + err.message)
    process.exit(1)
  }
  if (!configObj.mongoConnectionString || !configObj.mongoDatabaseName) {
    Log.log('Config - Missing mongoConnectionString or mongoDatabaseName')
    process.exit(1)
  }

  const level = parseInt(
    logLevelArg ?? process.env[AppDefs.ENV_PREFIX + 'LOGLEVEL']
  )
  Log.levelCurrent = Number.isFinite(level) ? level : Log.levelNormal
  configObj.LogLevel = Log.levelCurrent
  configObj.Instance =
    parseInt(instanceArg) ||
    parseInt(process.env[AppDefs.ENV_PREFIX + 'INSTANCE']) ||
    1
  configObj.ProtocolDriverInstancesCollectionName = 'protocolDriverInstances'
  configObj.ProtocolConnectionsCollectionName = 'protocolConnections'

  Log.log('Config - ' + AppDefs.MSG + ' Version ' + AppDefs.VERSION)
  Log.log('Config - Instance: ' + configObj.Instance)
  Log.log('Config - Log level: ' + Log.levelCurrent)

  configObj.MongoConnectionOptions = getMongoConnectionOptions(configObj)
  return configObj
}

function getMongoConnectionOptions(configObj) {
  const options = {
    appname: `${AppDefs.NAME} Version:${AppDefs.VERSION} Instance:${configObj.Instance}`,
    maxPoolSize: 5,
    readPreference: ReadPreference.PRIMARY,
  }
  if (
    typeof configObj.tlsCaPemFile === 'string' &&
    configObj.tlsCaPemFile.trim() !== ''
  ) {
    options.tls = true
    options.tlsCAFile = configObj.tlsCaPemFile
    options.tlsCertificateKeyFile = configObj.tlsClientPemFile
    options.tlsCertificateKeyFilePassword = configObj.tlsClientKeyPassword || ''
    options.tlsAllowInvalidHostnames = configObj.tlsAllowInvalidHostnames || false
    options.tlsInsecure = configObj.tlsInsecure || false
  }
  return options
}

module.exports = LoadConfig
