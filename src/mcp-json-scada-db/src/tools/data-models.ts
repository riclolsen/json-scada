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
import { readdir, readFile } from 'node:fs/promises'
import path from 'node:path'
import type pg from 'pg'
import { z } from 'zod'
import {
  assetFromTag,
  bindingTemplates,
  boundTags,
  BUCKETS,
  compileModel,
  type CompiledView,
  type DataModel,
  ident,
  type Issue,
  likePattern,
  literal,
  MODEL_FORMAT,
  tagFor,
  validateModel,
  viewNames,
} from '../jsonscada/data-model.js'
import { srcDir } from '../jsonscada/drivers.js'
import { explainQuery, fetchRows, withReadOnly } from './postgres-views.js'
import { jsonResult, textResult } from './util.js'

const MODEL_HELP =
  `A JSON-SCADA data model ("${MODEL_FORMAT}"): { "name", "schema" (default "models"), "version",`
  + ' "description", "maxAgeSeconds" (default 300), "historyAnchor" (bound attribute, default first required),'
  + ` "aggregates" (bucket views, any of ${Object.keys(BUCKETS).join(', ')}),`
  + ' "properties": [{ "name", "type": number|text|boolean }],'
  + ' "attributes": [{ "name", "unit", "scale", "offset", "maxAgeSeconds", "required", "state" (discrete value stored on change) } for tag-bound values'
  + ' or { "name", "unit", "expression" } for derived values (+ - * / ^, parentheses, abs sqrt ln exp power sign floor ceil least greatest,'
  + ' over bound attributes, numeric properties and earlier derived attributes)],'
  + ' "instances": [{ "assetId", "parent", "description", "properties": {...}, "bindings": { "<attribute>": "<tag>" } }] }.'
  + ' Lowercase identifiers. The json-scada-data-modelling skill explains the semantics.'

const modelArg = z.record(z.string(), z.unknown()).describe(MODEL_HELP)

type Role = CompiledView['role']
type Step = { tool: string; arguments: Record<string, string> }

// Self-contained query of one compiled view: the assets view becomes a CTE
// named like the view, so it runs before (or without) deployment.
function standalone(model: DataModel, name: string, timescaledb: boolean) {
  const cte = (r: Role) => ident(`${model.name}_${r}`)
  const compiled = compileModel(model, cte, { timescaledb })
  const view = compiled.views.find((v) => v.name === name)!
  if (view.role === 'model' || view.role === 'assets') return view.query
  const assets = compiled.views.find((v) => v.role === 'assets')!
  return `WITH ${cte('assets')} AS (\n${assets.query}\n)\n${view.query}`
}

const hasTimescaleDb = async (client: pg.Client) =>
  (await client.query(`SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_extension WHERE extname = 'timescaledb') AS e`)).rows[0].e as boolean

const invalidResult = (errors: Issue[], warnings: Issue[]) =>
  textResult(JSON.stringify({ valid: false, errors, warnings }, null, 2), true)

// Reads point metadata and recent history of every bound tag.
async function checkTags(client: pg.Client, model: DataModel) {
  const tags = boundTags(model)
  const list = [...tags.keys()]
  const units = new Map<string, string>()
  const maxAge = new Map<string, number>()
  const states = new Set<string>()
  for (const a of model.attributes) {
    if (a.expression !== undefined) continue
    if (a.unit) units.set(a.name, a.unit)
    if (a.state) states.add(a.name)
    maxAge.set(a.name, a.maxAgeSeconds ?? model.maxAgeSeconds ?? 300)
  }
  const { rows } = await client.query<{ tag: string; type: string | null; unit: string | null; origin: string | null; description: string | null; time_tag: Date; invalid: boolean | null; age: number }>(
    `SELECT tag, json_data->>'type' AS type, json_data->>'unit' AS unit, json_data->>'origin' AS origin,
            json_data->>'description' AS description, time_tag, (json_data->'invalid')::boolean AS invalid,
            extract(epoch FROM CURRENT_TIMESTAMP - time_tag)::double precision AS age
     FROM public.realtime_data WHERE tag = ANY($1::text[])`, [list])
  const found = new Map(rows.map((r) => [r.tag, r]))
  const hist = await client.query<{ tag: string; last: Date | null }>(
    `SELECT t.tag, (SELECT max(h.time_tag) FROM public.hist AS h
                    WHERE h.tag = t.tag AND h.time_tag >= now() - interval '7 days') AS last
     FROM unnest($1::text[]) AS t(tag)`, [list])
  const last = new Map(hist.rows.map((r) => [r.tag, r.last]))

  const issues: Issue[] = []
  const points: Record<string, unknown>[] = []
  const norm = (u: string) => u.trim().toLowerCase().replaceAll('º', '°')
  for (const [tag, uses] of tags) {
    const path = uses.join(', ')
    const point = found.get(tag)
    if (!point) {
      issues.push({ path, message: `tag "${tag}" is not in public.realtime_data (unknown tag, or realtime updates to PostgreSQL disabled)` })
    } else {
      if (point.type === 'string' || point.type === 'json') issues.push({ path, message: `tag "${tag}" is a ${point.type} point without a numeric value` })
      if (point.origin === 'command') issues.push({ path, message: `tag "${tag}" is a command point, not a measurement or state` })
      if (point.invalid !== false) issues.push({ path, message: `tag "${tag}" currently has invalid quality` })
      const limit = Math.min(...uses.map((use) => maxAge.get(use.slice(use.lastIndexOf('.') + 1)) ?? Infinity))
      if (point.age > limit) issues.push({ path, message: `tag "${tag}" was last updated ${Math.round(point.age)} s ago, beyond its ${limit} s age limit` })
      for (const use of uses) {
        const attr = use.slice(use.lastIndexOf('.') + 1)
        if (point.type === 'digital' && !states.has(attr)) {
          issues.push({ path: use, message: `tag "${tag}" is a digital point: declare the attribute with "state": true so aggregates carry its value into each bucket` })
        } else if (point.type === 'analog' && states.has(attr)) {
          issues.push({ path: use, message: `tag "${tag}" is an analog point bound to a state attribute` })
        }
        const unit = units.get(attr)
        if (unit && point.unit && norm(unit) !== norm(point.unit)) {
          issues.push({ path: use, message: `attribute unit "${unit}" differs from the point unit "${point.unit}": check scale/offset` })
        }
      }
    }
    // States are stored on change, so a quiet week is normal for them.
    const stateOnly = uses.every((use) => states.has(use.slice(use.lastIndexOf('.') + 1)))
    if (!last.get(tag) && !stateOnly) issues.push({ path, message: `tag "${tag}" has no history in the last 7 days` })
    points.push({ tag, usedBy: uses, description: point?.description ?? null, type: point?.type ?? null, unit: point?.unit ?? null, lastUpdate: point?.time_tag ?? null, lastHistory: last.get(tag) ?? null })
  }
  return { issues, points }
}

// Result column names and type OIDs of a query, without running it.
async function describe(client: pg.Client, query: string) {
  const result = await client.query(`SELECT * FROM (\n${query}\n) AS v LIMIT 0`)
  return result.fields.map((f) => ({ name: f.name, type: f.dataTypeID }))
}

async function viewColumns(client: pg.Client, schema: string, names: string[]) {
  const { rows } = await client.query<{ relname: string; attname: string; atttypid: number }>(
    `SELECT c.relname, a.attname, a.atttypid::integer AS atttypid
     FROM pg_catalog.pg_attribute AS a
     JOIN pg_catalog.pg_class AS c ON c.oid = a.attrelid
     JOIN pg_catalog.pg_namespace AS n ON n.oid = c.relnamespace
     WHERE n.nspname = $1 AND c.relname = ANY($2::text[]) AND a.attnum > 0 AND NOT a.attisdropped
     ORDER BY c.relname, a.attnum`, [schema, names])
  return rows
}

// The deployed specification of a model, located by name (and schema).
async function loadDeployed(client: pg.Client, name: string, schema?: string) {
  const { rows } = await client.query<{ schema: string }>(
    `SELECT n.nspname AS schema FROM pg_catalog.pg_class AS c
     JOIN pg_catalog.pg_namespace AS n ON n.oid = c.relnamespace
     WHERE c.relkind = 'v' AND c.relname = $1 || '_model' AND ($2::text IS NULL OR n.nspname = $2)`, [name, schema ?? null])
  if (!rows.length) return `No deployed data model named "${name}"${schema ? ` in schema "${schema}"` : ''}.`
  if (rows.length > 1) return `Data model "${name}" is deployed in several schemas (${rows.map((r) => r.schema).join(', ')}): pass schema.`
  const found = rows[0].schema
  const res = await client.query(`SELECT format, name, spec FROM ${ident(found)}.${ident(`${name}_model`)}`)
  if (res.rows[0]?.format !== MODEL_FORMAT || res.rows[0]?.name !== name) return `${found}.${name}_model is not a data model view.`
  return { schema: found, spec: res.rows[0].spec as unknown }
}

// Proposes instances for assets whose tags follow the naming of the existing
// instances but are not in the model yet.
async function findCandidates(client: pg.Client, model: DataModel, max: number) {
  const templates = bindingTemplates(model)
  const bound = model.attributes.filter((a) => a.expression === undefined)
  const byAttr = new Map(templates.map((t) => [t.attribute, t]))
  const noTemplate = bound.filter((a) => !byAttr.has(a.name)).map((a) => a.name)
  // Search with the anchor's template, else the first required attribute that has one.
  const seed = byAttr.get(model.historyAnchor!)
    ?? templates.find((t) => bound.find((a) => a.name === t.attribute)?.required !== false) ?? templates[0]
  if (!seed) return { templates, noTemplate, proposals: [], truncated: false }
  const known = new Set(model.instances.map((i) => i.assetId))
  const { rows } = await client.query<{ tag: string }>(
    `SELECT tag FROM public.realtime_data WHERE tag LIKE $1 ESCAPE '\\' ORDER BY tag LIMIT 5001`, [likePattern(seed)])
  const assets = [...new Set(rows.map((r) => assetFromTag(seed, r.tag)).filter((a): a is string => a !== null && !known.has(a)))]
  // Check every found asset's tags (in batches) before ranking, so incomplete
  // candidates never displace complete ones under the limit.
  const exists = new Set<string>()
  for (let i = 0; i < assets.length; i += 500) {
    const wanted = assets.slice(i, i + 500).flatMap((asset) => templates.map((t) => tagFor(t, asset)))
    const { rows: hit } = await client.query<{ tag: string }>('SELECT tag FROM public.realtime_data WHERE tag = ANY($1::text[])', [wanted])
    for (const r of hit) exists.add(r.tag)
  }
  const ranked = assets.map((assetId) => {
    const bindings: Record<string, string> = {}
    const missingRequired: string[] = []
    const missingOptional: string[] = []
    for (const a of bound) {
      const t = byAttr.get(a.name)
      const tag = t && tagFor(t, assetId)
      if (tag && exists.has(tag)) bindings[a.name] = tag
      else (a.required === false ? missingOptional : missingRequired).push(a.name)
    }
    return { assetId, complete: missingRequired.length === 0, bindings, missingRequired, missingOptional }
  }).sort((x, y) => Number(y.complete) - Number(x.complete) || x.assetId.localeCompare(y.assetId))
  return { templates, noTemplate, proposals: ranked.slice(0, max), truncated: ranked.length > max || rows.length > 5000 }
}

// Deployed state of the views a plan touches: definitions, options, grants
// and dependents outside the model.
async function deployedState(client: pg.Client, schema: string, names: string[]) {
  const defs = await client.query<{ relname: string; definition: string; options: string[] | null; owned: boolean }>(
    `SELECT c.relname, pg_catalog.pg_get_viewdef(c.oid, true) AS definition, c.reloptions AS options,
            pg_catalog.pg_has_role(c.relowner, 'USAGE') AS owned
     FROM pg_catalog.pg_class AS c JOIN pg_catalog.pg_namespace AS n ON n.oid = c.relnamespace
     WHERE n.nspname = $1 AND c.relname = ANY($2::text[]) AND c.relkind = 'v'`, [schema, names])
  const grants = await client.query<{ relname: string; grantee: string; privilege: string; grantable: boolean }>(
    `SELECT c.relname, CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE pg_catalog.quote_ident(pg_catalog.pg_get_userbyid(a.grantee)) END AS grantee,
            a.privilege_type AS privilege, a.is_grantable AS grantable
     FROM pg_catalog.pg_class AS c JOIN pg_catalog.pg_namespace AS n ON n.oid = c.relnamespace
     CROSS JOIN LATERAL pg_catalog.aclexplode(c.relacl) AS a
     WHERE n.nspname = $1 AND c.relname = ANY($2::text[]) AND a.grantee <> c.relowner
     ORDER BY c.relname, grantee, privilege`, [schema, names])
  const deps = await client.query<{ relname: string; dependent: string }>(
    `SELECT DISTINCT src.relname, pg_catalog.quote_ident(dn.nspname) || '.' || pg_catalog.quote_ident(dep.relname) AS dependent
     FROM pg_catalog.pg_depend AS d
     JOIN pg_catalog.pg_rewrite AS r ON r.oid = d.objid
     JOIN pg_catalog.pg_class AS dep ON dep.oid = r.ev_class
     JOIN pg_catalog.pg_namespace AS dn ON dn.oid = dep.relnamespace
     JOIN pg_catalog.pg_class AS src ON src.oid = d.refobjid
     JOIN pg_catalog.pg_namespace AS sn ON sn.oid = src.relnamespace
     WHERE d.classid = 'pg_catalog.pg_rewrite'::regclass AND d.refclassid = 'pg_catalog.pg_class'::regclass
       AND sn.nspname = $1 AND src.relname = ANY($2::text[]) AND dep.oid <> src.oid
       AND NOT (dn.nspname = $1 AND dep.relname = ANY($2::text[]))`, [schema, names])
  const priv = await client.query<{ create: boolean; usage: boolean }>(
    `SELECT pg_catalog.has_schema_privilege(n.oid, 'CREATE') AS create, pg_catalog.has_schema_privilege(n.oid, 'USAGE') AS usage
     FROM pg_catalog.pg_namespace AS n WHERE n.nspname = $1`, [schema])
  const grantSql = grants.rows.map((g) =>
    `GRANT ${g.privilege} ON ${ident(schema)}.${ident(g.relname)} TO ${g.grantee}${g.grantable ? ' WITH GRANT OPTION' : ''};`)
  return {
    defs: new Map(defs.rows.map((r) => [r.relname, r])),
    grantSql: (only: Set<string>) => grantSql.filter((_, i) => only.has(grants.rows[i].relname)),
    dependents: deps.rows,
    canCreate: priv.rows[0]?.create === true && priv.rows[0]?.usage === true,
  }
}

// Names of the views a deployed specification owns (tolerating a malformed one).
const ownedNames = (spec: DataModel) => viewNames({
  name: spec.name,
  aggregates: Array.isArray(spec.aggregates) ? spec.aggregates.filter((b) => typeof b === 'string' && Object.hasOwn(BUCKETS, b)) : [],
})

async function planDeployment(client: pg.Client, model: DataModel) {
  const schema = model.schema!
  const timescaledb = await hasTimescaleDb(client)
  const compiled = compileModel(model, undefined, { timescaledb })
  const compiledNames = new Set(compiled.views.map((v) => v.name))
  // Every name a version of this model could use; ownership is decided below.
  const names = viewNames({ name: model.name, aggregates: Object.keys(BUCKETS) })
  const blockers: string[] = []
  const notes: string[] = []

  const schemaExists = (await client.query('SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_namespace WHERE nspname = $1) AS e', [schema])).rows[0].e
  const rel = await client.query<{ relname: string; relkind: string }>(
    `SELECT c.relname, c.relkind FROM pg_catalog.pg_class AS c
     JOIN pg_catalog.pg_namespace AS n ON n.oid = c.relnamespace
     WHERE n.nspname = $1 AND c.relname = ANY($2::text[])`, [schema, names])
  const found = new Map(rel.rows.map((r) => [r.relname, r.relkind]))

  // An existing model view must hold this model; it defines which views the deployment owns.
  let previous: DataModel | undefined
  const modelName = `${model.name}_model`
  if (found.get(modelName) === 'v') {
    await client.query('SAVEPOINT model_read')
    try {
      const { rows } = await client.query(`SELECT format, name, spec FROM ${ident(schema)}.${ident(modelName)}`)
      if (rows[0]?.format === MODEL_FORMAT && rows[0]?.name === model.name) previous = rows[0].spec
      else blockers.push(`${schema}.${modelName} is not the model view of "${model.name}"`)
    } catch {
      await client.query('ROLLBACK TO SAVEPOINT model_read')
      blockers.push(`${schema}.${modelName} exists but is not a readable data model view`)
    }
  }
  const owned = new Set(previous ? ownedNames(previous).filter((n) => found.get(n) === 'v') : [])
  // Views the model would create under names it does not own belong to something else.
  const foreign = [...compiledNames].filter((n) => found.has(n) && !owned.has(n) && !(n === modelName && blockers.length))
  for (const n of foreign) {
    blockers.push(found.get(n) !== 'v' ? `${schema}.${n} exists and is not a view`
      : previous ? `${schema}.${n} exists and is not part of the deployed model "${model.name}": rename or remove it, or choose another model name or bucket`
      : `${schema}.${n} exists without its model view ${schema}.${modelName}, so it belongs to something else: rename or remove it, or choose another model name`)
  }
  if (previous && previous.version >= model.version && JSON.stringify(previous) !== JSON.stringify(model)) {
    notes.push(`the deployed model has version ${previous.version}; increase "version" when changing it`)
  }

  // Compare deployed columns with the compiled ones: replacement keeps names, order and types.
  const cols = await viewColumns(client, schema, [...owned])
  let compatible = true
  for (const view of compiled.views) {
    // Compiling against the live tables also checks that the generated SQL is valid here.
    const next = await describe(client, standalone(model, view.name, timescaledb))
    const before = cols.filter((c) => c.relname === view.name)
    if (!before.length) continue
    const fits = before.length <= next.length
      && before.every((c, i) => c.attname === next[i].name && c.atttypid === next[i].type)
    if (!fits) {
      compatible = false
      notes.push(`${schema}.${view.name} changes existing columns, so the model views must be deleted and recreated`)
    }
  }

  const state = await deployedState(client, schema, [...owned])
  const call = (tool: string, name: string, query?: string): Step =>
    ({ tool, arguments: query === undefined ? { schema, name } : { schema, name, query } })
  // Views of the deployed model that are no longer compiled (removed aggregates).
  const stale = [...owned].filter((n) => !compiledNames.has(n))
  const present = compiled.views.filter((v) => owned.has(v.name))
  const deleted = new Set([...stale, ...(compatible ? [] : present.map((v) => v.name))])
  const steps: Step[] = stale.map((name) => call('delete_postgresql_view', name))
  if (stale.length) notes.push(`views no longer in the model are deleted: ${stale.join(', ')}`)
  if (!compatible) {
    for (const v of [...present].reverse()) steps.push(call('delete_postgresql_view', v.name))
    for (const v of compiled.views) steps.push(call('create_postgresql_view', v.name, v.query))
  } else {
    for (const v of compiled.views) steps.push(call(owned.has(v.name) ? 'update_postgresql_view' : 'create_postgresql_view', v.name, v.query))
  }

  // Preflight: everything the view tools would fail on, before any step runs.
  if (schemaExists && !state.canCreate && steps.some((x) => x.tool === 'create_postgresql_view')) {
    blockers.push(`the MCP database role lacks CREATE or USAGE on schema "${schema}"`)
  }
  for (const n of owned) {
    if (state.defs.get(n)?.owned === false) blockers.push(`${schema}.${n} is owned by another role, so the MCP role cannot replace or delete it`)
  }
  const outside = state.dependents.filter((d) => deleted.has(d.relname))
  for (const d of outside) blockers.push(`${d.dependent} depends on ${schema}.${d.relname}, which this deployment deletes: delete or change it first`)
  const kept = state.dependents.filter((d) => !deleted.has(d.relname))
  if (kept.length) notes.push(`objects outside the model depend on its views (${[...new Set(kept.map((d) => d.dependent))].join(', ')}): the rollback cannot delete those views until they are removed`)
  for (const n of deleted) {
    if (state.defs.get(n)?.options?.length) notes.push(`${schema}.${n} has view options (${state.defs.get(n)!.options!.join(', ')}) that deleting it loses`)
  }

  const adminSql: string[] = []
  if (!schemaExists) {
    blockers.push(`schema "${schema}" does not exist; a database administrator must create it`)
    adminSql.push(`CREATE SCHEMA ${ident(schema)} AUTHORIZATION <mcp role>;`)
  }
  // Deleting a view drops its grants: restore them on the recreated views.
  const restored = state.grantSql(new Set([...deleted].filter((n) => compiledNames.has(n))))
  if (restored.length) notes.push('recreated views lose their grants: run the restoring GRANT statements in adminSql after the steps')
  adminSql.push(...restored)
  adminSql.push(
    `GRANT USAGE ON SCHEMA ${ident(schema)} TO grafana;`,
    `GRANT SELECT ON ${compiled.views.filter((v) => v.role !== 'model').map((v) => `${ident(schema)}.${ident(v.name)}`).join(', ')} TO grafana;`)

  // Rollback from the definitions actually deployed, not a recompilation:
  // delete every view the deployment may have created or changed, then
  // recreate the saved definitions in dependency order and restore grants.
  const rollback = previous
    ? {
        previousVersion: previous.version,
        steps: [
          ...[...compiled.views].reverse().map((v) => call('delete_postgresql_view', v.name)),
          ...ownedNames(previous).filter((n) => owned.has(n)).map((n) => call('create_postgresql_view', n, state.defs.get(n)!.definition.trim().replace(/;$/, ''))),
        ],
        adminSql: state.grantSql(owned),
        instructions: 'skip deletes of views that do not exist (a deployment that stopped early); then run adminSql to restore grants',
      }
    : { steps: [...compiled.views].reverse().map((v) => call('delete_postgresql_view', v.name)), instructions: 'skip deletes of views that do not exist' }

  return {
    schema,
    name: model.name,
    version: model.version,
    historyAnchor: compiled.anchor,
    action: previous ? (compatible ? 'update' : 'recreate') : 'create',
    blocked: blockers.length > 0,
    blockers,
    notes,
    steps,
    onFailure: 'The view tools run one step each, so a deployment is not atomic: stop at the first failing step, run the rollback, then check_data_model.',
    rollback,
    adminSql,
    columns: Object.fromEntries(compiled.views.map((v) => [v.name, v.columns])),
    exampleQuery: `SELECT * FROM ${ident(schema)}.${ident(`${model.name}_history`)} WHERE asset_id = ${literal(model.instances[0].assetId)} AND "time" >= now() - interval '1 hour' AND "time" < now() ORDER BY "time"`,
  }
}

// Library templates ship with the data modelling skill; read at request time.
const libraryDir = () => path.resolve(srcDir(), '..', '.agents', 'skills', 'json-scada-data-modelling', 'assets', 'library')

async function loadTemplates() {
  const dir = libraryDir()
  const files = (await readdir(dir)).filter((f) => f.endsWith('.json')).sort()
  const templates: { file: string; spec?: DataModel; errors?: Issue[] }[] = []
  for (const file of files) {
    try {
      const { model, errors } = validateModel(JSON.parse(await readFile(path.join(dir, file), 'utf8')), { template: true })
      templates.push(model ? { file, spec: model } : { file, errors })
    } catch (e) {
      templates.push({ file, errors: [{ path: '', message: (e as Error).message }] })
    }
  }
  return templates
}

const timestamp = z.string().refine((v) => !Number.isNaN(Date.parse(v)), 'Use an ISO 8601 timestamp')

export function registerDataModelTools(server: McpServer, connectionString: string) {
  server.registerTool('validate_data_model', {
    title: 'Validate data model',
    description: 'Check a JSON-SCADA data model (equipment type with tag-bound and derived attributes and its instances). '
      + 'Reports structural errors and warnings; with checkDatabase (default) also checks every bound tag in PostgreSQL: '
      + 'presence in realtime_data, point type, unit against the attribute unit and history in the last 7 days.',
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
    const db = await withReadOnly(connectionString, 30, 'Tag check failed', (client) => checkTags(client, m))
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
    const plan = await withReadOnly(connectionString, 30, 'Data model compilation failed', (client) => planDeployment(client, m))
    if ('content' in plan) return plan
    return jsonResult({ ...plan, warnings })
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
    const size = bucket ?? valid.aggregates?.[0] ?? '1h'
    const m = view === 'aggregate' ? { ...valid, aggregates: [size] } : valid
    const name = `${m.name}_${view === 'aggregate' ? size : view}`
    const where: string[] = []
    if (assetId !== undefined) where.push(`asset_id = ${literal(assetId)}`)
    let window: { from: string; to: string } | undefined
    if (view === 'history' || view === 'aggregate') {
      const end = to ? new Date(to) : new Date()
      const start = from ? new Date(from) : new Date(end.getTime() - (view === 'history' ? 3600_000 : 86400_000))
      if (start >= end) return textResult('"from" must be before "to".', true)
      window = { from: start.toISOString(), to: end.toISOString() }
      where.push(`"time" >= ${literal(window.from)}::timestamptz`, `"time" < ${literal(window.to)}::timestamptz`)
    }
    const order = window ? 'asset_id, "time"' : 'asset_id'
    return withReadOnly(connectionString, 30, 'Data model preview failed', async (client) => {
      const timescaledb = await hasTimescaleDb(client)
      const query = `SELECT * FROM (\n${standalone(m, name, timescaledb)}\n) AS v${where.length ? `\nWHERE ${where.join(' AND ')}` : ''}\nORDER BY ${order}`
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
    withReadOnly(connectionString, 30, 'Listing data models failed', async (client) => {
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
    withReadOnly(connectionString, 60, 'Data model check failed', async (client) => {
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
      templates = await loadTemplates()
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
