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

import type { McpServer } from '@modelcontextprotocol/server'
import pg from 'pg'
import { z } from 'zod'
import { errorResult, jsonResult, textResult } from './util.js'

const identifier = z.string().min(1).refine(
  (value) => !value.includes('\0') && Buffer.byteLength(value, 'utf8') <= 63,
  'Use a PostgreSQL identifier of at most 63 UTF-8 bytes without NUL characters.'
)

const viewInput = z.object({
  schema: identifier.default('public').describe('Schema name without SQL quoting'),
  name: identifier.describe('View name without SQL quoting'),
})

const definitionInput = viewInput.extend({
  query: z.string().trim().min(1).refine((value) => !value.includes('\0'))
    .describe('One PostgreSQL view-defining query, such as SELECT or WITH ... SELECT'),
})

type ViewInput = z.output<typeof viewInput>
type Operation = 'create' | 'update' | 'delete'

async function changeView(
  connectionString: string,
  operation: Operation,
  { schema, name }: ViewInput,
  query?: string
) {
  const target = [schema, name].map(pg.escapeIdentifier).join('.')
  let client: pg.Client | undefined
  let connected = false
  try {
    client = new pg.Client({
      connectionString,
      connectionTimeoutMillis: 5000,
      statement_timeout: 30000,
      idle_in_transaction_session_timeout: 30000,
    })
    // A disconnect between queries is also reported by the next awaited query.
    client.on('error', () => {})
    await client.connect()
    connected = true

    if (operation === 'delete') {
      await client.query(`DROP VIEW ${target} RESTRICT`)
    } else {
      let options = ''
      if (operation === 'update') {
        await client.query('BEGIN')
        // Keep concurrent drops and replacements from invalidating the catalog read.
        await client.query(`LOCK TABLE ${target} IN ACCESS SHARE MODE`)
        // CREATE OR REPLACE resets view options unless they are specified again.
        const { rows } = await client.query<{ options: string[] }>(
          `SELECT ARRAY(
             SELECT pg_catalog.format('%I = %L', option_name, option_value)
             FROM pg_catalog.pg_options_to_table(c.reloptions)
           ) AS options
           FROM pg_catalog.pg_class AS c
           JOIN pg_catalog.pg_namespace AS n ON n.oid = c.relnamespace
           WHERE n.nspname = $1 AND c.relname = $2 AND c.relkind = 'v'`,
          [schema, name]
        )
        if (!rows.length) return textResult(`${target} is not a PostgreSQL view.`, true)

        if (rows[0].options.length) options = ` WITH (${rows[0].options.join(', ')})`
      }

      const verb = operation === 'update' ? 'CREATE OR REPLACE VIEW' : 'CREATE VIEW'
      // A named statement uses the extended protocol, which accepts only one SQL statement.
      await client.query({
        name: 'mcp-postgres-view-definition',
        text: `${verb} ${target}${options} AS ${query}`,
      })
      if (operation === 'update') await client.query('COMMIT')
    }

    return jsonResult({ operation, schema, name })
  } catch (error) {
    // Connection errors can contain parts of the configured connection string.
    if (!connected) return textResult('Could not connect to the configured PostgreSQL database.', true)
    return errorResult(`Could not ${operation} PostgreSQL view ${target}`, error)
  } finally {
    // Closing the connection also rolls back any unfinished edit transaction.
    await client?.end()
  }
}

export function registerPostgresViewTools(server: McpServer, connectionString: string) {
  server.registerTool('create_postgresql_view', {
    title: 'Create PostgreSQL view',
    description: 'Create a view in the configured PostgreSQL database. Fails if the name is already in use.',
    inputSchema: definitionInput,
    annotations: { readOnlyHint: false, destructiveHint: false, openWorldHint: true },
  }, async (input) => changeView(connectionString, 'create', input, input.query))

  server.registerTool('update_postgresql_view', {
    title: 'Update PostgreSQL view',
    description: 'Replace the defining query of an existing view. Keep existing column names, order and types. New columns may be appended.',
    inputSchema: definitionInput,
    annotations: { readOnlyHint: false, destructiveHint: true, openWorldHint: true },
  }, async (input) => changeView(connectionString, 'update', input, input.query))

  server.registerTool('delete_postgresql_view', {
    title: 'Delete PostgreSQL view',
    description: 'Drop a view from the configured PostgreSQL database. Fails if other objects depend on it.',
    inputSchema: viewInput,
    annotations: { readOnlyHint: false, destructiveHint: true, openWorldHint: true },
  }, async (input) => changeView(connectionString, 'delete', input))
}
