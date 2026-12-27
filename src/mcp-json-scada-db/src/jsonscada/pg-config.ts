/*
 * PostgreSQL connection options of {json:scada}.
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

// TypeScript version of src/server_realtime_auth/pg-config.js. Change them
// together: see docs/postgresql_connection.md.

import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import pg from 'pg'
import connectionStringParser from 'pg-connection-string'

const { parse } = connectionStringParser

export type PgConnection = pg.ClientConfig

// Each field comes from the libpq PG* variable, else from the URI
// (postgresqlConnectionString of json-scada.json), else from the default.
// The password, when in neither, comes from the password file.
export function pgConnectionOptions(
  configured: string | undefined,
  { env = process.env, defaultPassword = '' } = {}
): PgConnection {
  const uri = typeof configured === 'string' ? configured.trim() : ''
  const {
    host: uriHost,
    port: uriPort,
    database: uriDatabase,
    user: uriUser,
    password: uriPassword,
    ...options
  }: Record<string, any> = uri ? parse(uri) : {}
  const host = env['PGHOST'] || env['PGHOSTADDR'] || uriHost || '127.0.0.1'
  const port = parseInt(env['PGPORT'] ?? '') || parseInt(uriPort) || 5432
  const database = env['PGDATABASE'] || uriDatabase || 'json_scada'
  const user = env['PGUSER'] || uriUser || 'json_scada'
  // pg reads PGSSLMODE only when no ssl option is given
  if (env['PGSSLMODE']) delete options['ssl']
  return {
    ...options,
    host,
    port,
    database,
    user,
    // only called when the server asks for a password
    password: async () =>
      env['PGPASSWORD'] ??
      (uriPassword || undefined) ??
      pgpassLookup(env, [host, String(port), database, user]) ??
      defaultPassword,
  }
}

// Minimal libpq password file lookup:
// PGPASSFILE, ~/.pgpass or %APPDATA%\postgresql\pgpass.conf
function pgpassLookup(
  env: NodeJS.ProcessEnv,
  want: string[]
): string | undefined {
  const file =
    env['PGPASSFILE'] ||
    (process.platform === 'win32'
      ? path.join(env['APPDATA'] || '', 'postgresql', 'pgpass.conf')
      : path.join(os.homedir(), '.pgpass'))
  let text: string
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
