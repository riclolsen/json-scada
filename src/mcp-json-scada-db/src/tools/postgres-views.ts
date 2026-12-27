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
import type { ConnectionManager } from '../jsonscada/connection-manager.js'
import { recordUserAction } from './user-actions.js'
import { errorResult, jsonResult, textResult } from './util.js'
import type { PgConnection } from '../jsonscada/pg-config.js'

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

const queryInput = z.object({
  query: z.string().trim().min(1).refine((value) => !value.includes('\0'))
    .describe('One read-only SELECT, WITH ... SELECT, VALUES or TABLE query, without a trailing semicolon'),
  maxRows: z.number().int().min(1).max(1000).default(100)
    .describe('Maximum rows returned (1-1000, default 100); the response says when more rows exist'),
  explain: z.boolean().default(false)
    .describe('Return the estimated plan (EXPLAIN without ANALYZE) instead of executing the query'),
  timeoutSeconds: z.number().int().min(1).max(60).default(10)
    .describe('Statement timeout in seconds (1-60, default 10)'),
})

type ViewInput = z.output<typeof viewInput>
type QueryInput = z.output<typeof queryInput>

// Runs one query in a read-only transaction that is always rolled back. A
// cursor accepts only a plain query (no data-modifying WITH), the named
// statement enforces one SQL statement and the read-only transaction refuses
// writes, row locks and sequence changes.
export async function withReadOnly<R>(
  connection: PgConnection,
  timeoutSeconds: number,
  failure: string,
  run: (client: pg.Client) => Promise<R>
): Promise<R | ReturnType<typeof textResult>> {
  let client: pg.Client | undefined
  let connected = false
  try {
    client = new pg.Client({
      ...connection,
      connectionTimeoutMillis: 5000,
      idle_in_transaction_session_timeout: 30000,
    })
    client.on('error', () => {})
    await client.connect()
    connected = true

    await client.query('BEGIN READ ONLY')
    await client.query(`SET LOCAL statement_timeout = ${Math.round(timeoutSeconds * 1000)}`)
    return await run(client)
  } catch (error) {
    // Connection errors can contain parts of the configured connection string.
    if (!connected) return textResult('Could not connect to the configured PostgreSQL database.', true)
    return errorResult(failure, error)
  } finally {
    // Closing the connection also discards the read-only transaction.
    await client?.end()
  }
}

// Fetch at most maxRows rows of one plain query through a cursor.
export async function fetchRows(client: pg.Client, query: string, maxRows: number) {
  await client.query({
    name: 'mcp-postgres-read-query',
    text: `DECLARE mcp_read NO SCROLL CURSOR FOR ${query}`,
  })
  const result = await client.query(`FETCH ${maxRows + 1} FROM mcp_read`)
  await client.query('CLOSE mcp_read')
  return {
    columns: result.fields.map((field) => field.name),
    rowCount: Math.min(result.rows.length, maxRows),
    truncated: result.rows.length > maxRows,
    rows: result.rows.slice(0, maxRows),
  }
}

export async function explainQuery(client: pg.Client, query: string) {
  const { rows } = await client.query<{ 'QUERY PLAN': string }>({
    name: 'mcp-postgres-explain',
    text: `EXPLAIN ${query}`,
  })
  return rows.map((row) => row['QUERY PLAN']).join('\n')
}

function readQuery(
  connection: PgConnection,
  { query, maxRows, explain, timeoutSeconds }: QueryInput
) {
  return withReadOnly(connection, timeoutSeconds, 'PostgreSQL query failed', async (client) =>
    explain
      ? jsonResult({ plan: await explainQuery(client, query) })
      : jsonResult(await fetchRows(client, query, maxRows)))
}
type Operation = 'create' | 'update' | 'delete'

async function changeView(
  connection: PgConnection,
  mgr: ConnectionManager,
  operation: Operation,
  { schema, name }: ViewInput,
  query?: string
) {
  const target = [schema, name].map(pg.escapeIdentifier).join('.')
  let client: pg.Client | undefined
  let connected = false
  try {
    client = new pg.Client({
      ...connection,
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

      else await client.query('BEGIN')

      const verb = operation === 'update' ? 'CREATE OR REPLACE VIEW' : 'CREATE VIEW'
      // A named statement uses the extended protocol, which accepts only one SQL statement.
      await client.query({
        name: 'mcp-postgres-view-definition',
        text: `${verb} ${target}${options} AS ${query}`,
      })
      // As the AdminUI deploy and the project import: Grafana reads every model
      // view but the specification (<name>_model).
      if (operation === 'create' && schema === 'models' && !name.endsWith('_model')) {
        const role = await client.query("SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'grafana'")
        if (role.rows.length) await client.query(`GRANT SELECT ON ${target} TO grafana`)
      }
      await client.query('COMMIT')
    }

    // Audited after the change succeeded (userActions: createPostgresqlView, ...).
    const warning = await recordUserAction(mgr, operation + 'PostgresqlView', { schema, name, ...(query ? { query } : {}) })
    return jsonResult({ operation, schema, name, ...(warning ? { warning } : {}) })
  } catch (error) {
    // Connection errors can contain parts of the configured connection string.
    if (!connected) return textResult('Could not connect to the configured PostgreSQL database.', true)
    return errorResult(`Could not ${operation} PostgreSQL view ${target}`, error)
  } finally {
    // Closing the connection also rolls back any unfinished edit transaction.
    await client?.end()
  }
}

export function registerPostgresViewTools(server: McpServer, connection: PgConnection, mgr: ConnectionManager) {
  server.registerTool('query_postgresql', {
    title: 'Query PostgreSQL (read-only)',
    description: 'Run one read-only query against the configured PostgreSQL database (JSON-SCADA historian: public.hist, public.realtime_data, views) inside a rolled-back READ ONLY transaction with a statement timeout. Use it to discover tags, inspect catalogs, preview view queries on bounded time windows, or check plans with explain. Always bound history by tag and time_tag.',
    inputSchema: queryInput,
    annotations: { readOnlyHint: true, openWorldHint: true },
  }, async (input) => readQuery(connection, input))

  server.registerTool('create_postgresql_view', {
    title: 'Create PostgreSQL view',
    description: 'Create a view in the configured PostgreSQL database. Fails if the name is already in use. In schema "models" the grafana role, when present, is granted SELECT (except on <name>_model specification views).',
    inputSchema: definitionInput,
    annotations: { readOnlyHint: false, destructiveHint: false, openWorldHint: true },
  }, async (input) => changeView(connection, mgr, 'create', input, input.query))

  server.registerTool('update_postgresql_view', {
    title: 'Update PostgreSQL view',
    description: 'Replace the defining query of an existing view. Keep existing column names, order and types. New columns may be appended.',
    inputSchema: definitionInput,
    annotations: { readOnlyHint: false, destructiveHint: true, openWorldHint: true },
  }, async (input) => changeView(connection, mgr, 'update', input, input.query))

  server.registerTool('delete_postgresql_view', {
    title: 'Delete PostgreSQL view',
    description: 'Drop a view from the configured PostgreSQL database. Fails if other objects depend on it.',
    inputSchema: viewInput,
    annotations: { readOnlyHint: false, destructiveHint: true, openWorldHint: true },
  }, async (input) => changeView(connection, mgr, 'delete', input))
}
