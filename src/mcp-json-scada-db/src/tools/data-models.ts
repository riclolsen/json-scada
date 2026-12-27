/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify it
 * under the terms of the GNU General Public License as published by the Free
 * Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but WITHOUT
 * ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or
 * FITNESS FOR A PARTICULAR PURPOSE. See the GNU General Public License for
 * more details.
 *
 * You should have received a copy of the GNU General Public License along
 * with this program. If not, see <http://www.gnu.org/licenses/>.
 */

// Data model tools: validate, compile and preview JSON-SCADA data models and
// list deployed ones. All database access is read-only; deployment is left to
// the create/update/delete_postgresql_view tools through the compiled plan.

import type { McpServer } from '@modelcontextprotocol/server'
import path from 'node:path'
import { z } from 'zod'
import {
  boundTags,
  BUCKETS,
  compileModel,
  type DataModel,
  ident,
  type Issue,
  MODEL_FORMAT,
  validateModel,
  viewNames,
} from '../jsonscada/data-model.js'
import {
  checkTags,
  checkUnsTopics,
  describe,
  findCandidates,
  hasTimescaleDb,
  loadDeployed,
  loadTemplates,
  planDeployment,
  previewQuery,
  standalone,
  viewColumns,
} from '../jsonscada/data-model-db.js'
import { srcDir } from '../jsonscada/drivers.js'
import { explainQuery, fetchRows, withReadOnly } from './postgres-views.js'
import { jsonResult, textResult } from './util.js'
import type { PgConnection } from '../jsonscada/pg-config.js'

const MODEL_HELP =
  `A JSON-SCADA data model ("${MODEL_FORMAT}"): { "name", "schema" (default "models"), "version",`
  + ' "description", "maxAgeSeconds" (default 300), "historyAnchor" (bound attribute, default first required),'
  + ` "aggregates" (bucket views, any of ${Object.keys(BUCKETS).join(', ')}),`
  + ' "properties": [{ "name", "type": number|text|boolean }],'
  + ' "attributes": [{ "name", "unit", "scale", "offset", "maxAgeSeconds", "required", "state" (discrete value stored on change) } for tag-bound values'
  + ' or { "name", "unit", "expression", "residual" (must stay constant, as the difference of two sensors: drift is looked for) } for derived values (+ - * / ^, parentheses, abs sqrt ln exp power sign floor ceil least greatest,'
  + ' over bound attributes, numeric properties and earlier derived attributes)],'
  + ' "instances": [{ "assetId", "parent", "description", "properties": {...}, "bindings": { "<attribute>": "<tag>" } }] }.'
  + ' Lowercase identifiers. Optional Unified Namespace publishing over MQTT (driver MQTT-UNS): model "uns": { "enabled": true },'
  + ' instance "unsPath" ("site/area/line") and "unsName", attribute "category" (telemetry|state|kpis), "deadband" and "publish".'
  + ' The json-scada-data-modelling skill explains the semantics.'

const modelArg = z.record(z.string(), z.unknown()).describe(MODEL_HELP)

const invalidResult = (errors: Issue[], warnings: Issue[]) =>
  textResult(JSON.stringify({ valid: false, errors, warnings }, null, 2), true)

// Library templates ship with the data modelling skill; read at request time.
const libraryDir = () => path.resolve(srcDir(), '..', '.agents', 'skills', 'json-scada-data-modelling', 'assets', 'library')

const timestamp = z.string().refine((v) => !Number.isNaN(Date.parse(v)), 'Use an ISO 8601 timestamp')

export function registerDataModelTools(server: McpServer, connection: PgConnection) {
  server.registerTool('validate_data_model', {
    title: 'Validate data model',
    description: 'Check a JSON-SCADA data model (equipment type with tag-bound and derived attributes and its instances). '
      + 'Reports structural errors and warnings; with checkDatabase (default) also checks every bound tag in PostgreSQL: '
      + 'presence in realtime_data, point type, unit against the attribute unit and history in the last 7 days, '
      + 'and Unified Namespace topics used by other deployed models.',
    inputSchema: z.object({
      model: modelArg,
      checkDatabase: z.boolean().default(true).describe('Also check the bound tags in PostgreSQL'),
    }),
    annotations: { readOnlyHint: true, openWorldHint: true },
  }, async ({ model, checkDatabase }) => {
    const { model: m, errors, warnings } = validateModel(model)
    if (!m) return invalidResult(errors, warnings)
    const summary = {
      valid: true,
      name: m.name, schema: m.schema, version: m.version, historyAnchor: m.historyAnchor,
      instances: m.instances.length, tags: boundTags(m).size,
      warnings,
    }
    if (!checkDatabase) return jsonResult(summary)
    const db = await withReadOnly(connection, 30, 'Tag check failed', async (client) => {
      const topics = await checkUnsTopics(client, m)
      const { issues, points } = await checkTags(client, m)
      return { issues: [...topics, ...issues], points }
    })
    if ('content' in db) return jsonResult({ ...summary, databaseCheck: { error: db.content[0].text } })
    return jsonResult({ ...summary, tagIssues: db.issues, points: db.points })
  })

  server.registerTool('compile_data_model', {
    title: 'Compile data model to views',
    description: 'Compile a data model into PostgreSQL views <schema>.<name>_model (the specification), _assets (instances, properties, bound tags), '
      + '_realtime (one row per asset, quality- and age-checked values), _history (one row per anchor sample, other attributes carried forward) '
      + 'and one _<bucket> view per aggregate (time-weighted average, min, max, last and valid seconds per attribute and bucket). '
      + 'Read-only: compares with the deployed views and returns the ordered create/update/delete_postgresql_view calls to deploy it, '
      + 'a rollback, blockers and administrator SQL (schema creation, grants). Run the steps only when deployment is authorized.',
    inputSchema: z.object({ model: modelArg }),
    annotations: { readOnlyHint: true, openWorldHint: true },
  }, async ({ model }) => {
    const { model: m, errors, warnings } = validateModel(model)
    if (!m) return invalidResult(errors, warnings)
    const plan = await withReadOnly(connection, 30, 'Data model compilation failed', (client) => planDeployment(client, m))
    if ('content' in plan) return plan
    const { restoreGrants: _, ...result } = plan // already in adminSql
    return jsonResult({ ...result, warnings })
  })

  server.registerTool('preview_data_model', {
    title: 'Preview data model',
    description: 'Run a compiled view of a data model without deploying it (read-only, bounded): realtime, history, assets, '
      + 'or aggregate with a bucket. History defaults to the last hour and aggregates to the last day; filter by assetId to keep it fast. '
      + 'explain returns the plan instead of rows.',
    inputSchema: z.object({
      model: modelArg,
      view: z.enum(['realtime', 'history', 'assets', 'aggregate']).default('realtime'),
      bucket: z.enum(Object.keys(BUCKETS) as [string, ...string[]]).optional()
        .describe('Aggregate bucket (default the first of the model\'s aggregates, else 1h)'),
      assetId: z.string().min(1).optional().describe('Only this asset'),
      from: timestamp.optional().describe('History or aggregate start (inclusive, ISO 8601; default one hour, or one day for aggregates, before "to")'),
      to: timestamp.optional().describe('History or aggregate end (exclusive, ISO 8601; default now)'),
      maxRows: z.number().int().min(1).max(1000).default(100),
      explain: z.boolean().default(false),
    }),
    annotations: { readOnlyHint: true, openWorldHint: true },
  }, async ({ model, view, bucket, assetId, from, to, maxRows, explain }) => {
    const { model: valid, errors, warnings } = validateModel(model)
    if (!valid) return invalidResult(errors, warnings)
    return withReadOnly(connection, 30, 'Data model preview failed', async (client) => {
      const { name, window, query } = previewQuery(valid, { view, bucket, assetId, from, to }, await hasTimescaleDb(client))
      return jsonResult(explain
        ? { view: name, window, plan: await explainQuery(client, query) }
        : { view: name, window, ...(await fetchRows(client, query, maxRows)) })
    })
  })

  server.registerTool('list_data_models', {
    title: 'List data models',
    description: 'List the data models deployed in PostgreSQL (views <name>_model holding a JSON-SCADA model specification) with version, '
      + 'instance count and which of their views exist. With name, return the full deployed model specification.',
    inputSchema: z.object({
      schema: z.string().min(1).optional().describe('Only this schema'),
      name: z.string().min(1).optional().describe('Return the full specification of this model'),
    }),
    annotations: { readOnlyHint: true, openWorldHint: true },
  }, async ({ schema, name }) =>
    withReadOnly(connection, 30, 'Listing data models failed', async (client) => {
      const { rows } = await client.query<{ schema: string; relname: string }>(
        `SELECT n.nspname AS schema, c.relname FROM pg_catalog.pg_class AS c
         JOIN pg_catalog.pg_namespace AS n ON n.oid = c.relnamespace
         WHERE c.relkind = 'v' AND c.relname LIKE '%\\_model'
           AND n.nspname NOT IN ('pg_catalog', 'information_schema')
           AND ($1::text IS NULL OR n.nspname = $1) AND ($2::text IS NULL OR c.relname = $2 || '_model')
           AND EXISTS (SELECT 1 FROM pg_catalog.pg_attribute AS a WHERE a.attrelid = c.oid AND a.attname = 'spec')
         ORDER BY 1, 2`, [schema ?? null, name ?? null])
      const models: Record<string, unknown>[] = []
      for (const r of rows) {
        await client.query('SAVEPOINT model_read')
        try {
          const res = await client.query(`SELECT format, name, version, spec FROM ${ident(r.schema)}.${ident(r.relname)}`)
          const row = res.rows[0]
          if (row?.format !== MODEL_FORMAT) continue
          const spec = row.spec as DataModel
          const present = await client.query<{ relname: string }>(
            `SELECT c.relname FROM pg_catalog.pg_class AS c JOIN pg_catalog.pg_namespace AS n ON n.oid = c.relnamespace
             WHERE n.nspname = $1 AND c.relname = ANY($2::text[]) AND c.relkind = 'v'`, [r.schema, viewNames({ name: row.name, aggregates: spec.aggregates })])
          models.push({
            schema: r.schema, name: row.name, version: row.version, description: spec.description ?? null,
            instances: spec.instances?.length ?? 0,
            attributes: spec.attributes?.map((a) => a.name) ?? [],
            views: present.rows.map((p) => p.relname),
            ...(name ? { model: spec } : {}),
          })
        } catch (e) {
          await client.query('ROLLBACK TO SAVEPOINT model_read')
          models.push({ schema: r.schema, view: r.relname, error: (e as Error).message })
        }
      }
      if (name && !models.length) return textResult(`No deployed data model named "${name}".`, true)
      return jsonResult({ models })
    }))

  server.registerTool('check_data_model', {
    title: 'Check deployed data model',
    description: 'Audit a deployed data model: missing views or views whose columns differ from the compiled specification, '
      + 'bound tags that are unknown, non-numeric, command points, invalid, older than their age limit or without history in 7 days, '
      + 'and (candidates) new assets whose tags follow the naming of the existing instances (prefix + assetId + suffix per attribute), '
      + 'proposed as instances to add. Read-only; apply changes by editing the model and running compile_data_model.',
    inputSchema: z.object({
      name: z.string().min(1).describe('Model name'),
      schema: z.string().min(1).optional().describe('Schema, when the model is deployed in several'),
      candidates: z.boolean().default(true).describe('Look for new assets following the tag naming of the instances'),
      maxCandidates: z.number().int().min(1).max(500).default(50),
    }),
    annotations: { readOnlyHint: true, openWorldHint: true },
  }, async ({ name, schema, candidates, maxCandidates }) =>
    withReadOnly(connection, 60, 'Data model check failed', async (client) => {
      const found = await loadDeployed(client, name, schema)
      if (typeof found === 'string') return textResult(found, true)
      const { model: m, errors } = validateModel(found.spec)
      if (!m) return jsonResult({ schema: found.schema, name, specErrors: errors, note: 'the deployed specification no longer validates; fix it and redeploy' })

      const timescaledb = await hasTimescaleDb(client)
      const compiled = compileModel(m, undefined, { timescaledb })
      const cols = await viewColumns(client, found.schema, compiled.views.map((v) => v.name))
      const views = []
      for (const view of compiled.views) {
        const before = cols.filter((c) => c.relname === view.name)
        if (!before.length) { views.push({ name: view.name, state: 'missing' }); continue }
        const next = await describe(client, standalone(m, view.name, timescaledb))
        const same = before.length === next.length && before.every((c, i) => c.attname === next[i].name && c.atttypid === next[i].type)
        views.push({ name: view.name, state: same ? 'current' : 'differs' })
      }
      const drift = views.some((v) => v.state !== 'current')
      const tags = await checkTags(client, m)
      const discovery = candidates ? await findCandidates(client, m, maxCandidates) : undefined
      return jsonResult({
        schema: found.schema, name, version: m.version, instances: m.instances.length,
        views,
        ...(drift ? { viewAction: 'pass the deployed model (list_data_models with name) to compile_data_model and run its steps' } : {}),
        tagIssues: tags.issues,
        ...(discovery ? {
          discovery: {
            templates: discovery.templates.map((t) => ({ attribute: t.attribute, pattern: `${t.prefix}{assetId}${t.suffix}`, support: `${t.support}/${t.total}` })),
            attributesWithoutPattern: discovery.noTemplate,
            proposals: discovery.proposals,
            truncated: discovery.truncated,
            next: 'review proposals (names can match unrelated tags), add properties and parent, append them to "instances", increase "version", validate_data_model, compile_data_model',
          },
        } : {}),
      })
    }))

  server.registerTool('get_data_model_templates', {
    title: 'Get data model templates',
    description: 'Library of reusable data model templates (power transformer, circuit breaker, feeder, three-phase meter, PV inverter, '
      + 'battery storage, generator, pump, tank, weather station). Without name, lists them with their attributes, units and properties; '
      + 'with name, returns the template to copy: add instances with bindings, adjust units, scale and age limits to the site, then validate_data_model. '
      + 'Attribute "hints" (description keywords, point units) help match points with search_points or query_postgresql.',
    inputSchema: z.object({ name: z.string().min(1).optional().describe('Template name, e.g. power_transformer') }),
    annotations: { readOnlyHint: true },
  }, async ({ name }) => {
    let templates
    try {
      templates = await loadTemplates(libraryDir())
    } catch (e) {
      return textResult(`The data model template library is not installed (${libraryDir()}): ${(e as Error).message}`, true)
    }
    if (name) {
      const found = templates.find((t) => t.spec?.name === name)
      if (!found) return textResult(`No template named "${name}". Available: ${templates.flatMap((t) => (t.spec ? [t.spec.name] : [])).join(', ')}`, true)
      return jsonResult(found.spec)
    }
    return jsonResult({
      templates: templates.map((t) => t.spec
        ? {
            name: t.spec.name, description: t.spec.description ?? null,
            properties: (t.spec.properties ?? []).map((p) => p.name),
            attributes: t.spec.attributes.map((a) => `${a.name}${a.unit ? ` [${a.unit}]` : ''}${a.expression !== undefined ? ' (derived)' : a.required === false ? ' (optional)' : ''}${a.state ? ' (state)' : ''}`),
            aggregates: t.spec.aggregates ?? [],
          }
        : { file: t.file, errors: t.errors }),
    })
  })
}
