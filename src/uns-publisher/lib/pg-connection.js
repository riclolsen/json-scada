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

// PostgreSQL connection options, as in src/process_pg_sql: libpq PG* variables,
// a pgpass file or a connection string in JS_MQTTUNS_PG_CONNECTION_STRING.

const fs = require('fs')
const os = require('os')
const path = require('path')
const AppDefs = require('../app-defs')

function connectionConfig(env = process.env) {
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
  const host = env.PGHOST || env.PGHOSTADDR || '127.0.0.1'
  const port = parseInt(env.PGPORT) || 5432
  const database = env.PGDATABASE || 'json_scada'
  const user = env.PGUSER || 'json_scada'
  return {
    ...common,
    host,
    port,
    database,
    user,
    // only called when the server asks for a password
    password: async () =>
      env.PGPASSWORD ?? pgpassLookup(env, [host, String(port), database, user]) ?? '',
  }
}

// PGPASSFILE, ~/.pgpass or %APPDATA%\postgresql\pgpass.conf
function pgpassLookup(env, want) {
  const file =
    env.PGPASSFILE ||
    (process.platform === 'win32' ?
      path.join(env.APPDATA || '', 'postgresql', 'pgpass.conf')
    : path.join(os.homedir(), '.pgpass'))
  let text
  try {
    text = fs.readFileSync(file, 'utf8')
  } catch {
    return undefined
  }
  for (const line of text.split(/\r?\n/)) {
    if (!line || line.startsWith('#')) continue
    const fields = ['']
    for (let i = 0; i < line.length; i++) {
      if (line[i] === '\\' && i + 1 < line.length)
        fields[fields.length - 1] += line[++i]
      else if (line[i] === ':' && fields.length < 5) fields.push('')
      else fields[fields.length - 1] += line[i]
    }
    if (
      fields.length === 5 &&
      want.every((v, i) => fields[i] === '*' || fields[i] === v)
    )
      return fields[4]
  }
  return undefined
}

module.exports = { connectionConfig, pgpassLookup }
