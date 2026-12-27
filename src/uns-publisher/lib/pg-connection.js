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

// PostgreSQL connection options: JS_MQTTUNS_PG_CONNECTION_STRING, else PG*
// variables over postgresqlConnectionString of json-scada.json (pg-config.js).

const AppDefs = require('../app-defs')
const { pgConnectionOptions, pgpassLookup } = require('./pg-config')

function connectionConfig(configured, env = process.env) {
  const common = {
    application_name: 'uns-publisher',
    connectionTimeoutMillis: 10000,
    keepAlive: true,
    statement_timeout: AppDefs.PG_STATEMENT_TIMEOUT_MS,
    // the server may be gone and never answer
    query_timeout: AppDefs.PG_STATEMENT_TIMEOUT_MS + 5000,
  }
  const connectionString = env[AppDefs.ENV_PREFIX + 'PG_CONNECTION_STRING']
  if (connectionString) return { ...common, connectionString }
  return { ...pgConnectionOptions(configured, { env }), ...common }
}

module.exports = { connectionConfig, pgpassLookup }
