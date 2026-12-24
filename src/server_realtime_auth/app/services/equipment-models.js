'use strict'

// Equipment models (JSON-SCADA data models): the specification stored in the
// deployed <name>_model view is the only copy, as for the MCP data model tools.
// Validation, compilation, tag checks and the deployment plan come from the
// built MCP server modules, so both editors follow the same rules. Never accept
// SQL from a request: only a validated specification is compiled.

const crypto = require('node:crypto')
const path = require('node:path')
const { deployedModels } = require('./configuration-prune')
const { modelTransaction } = require('./project-models')

const TEMPLATE_DIR = path.resolve(
  __dirname, '../../../../.agents/skills/json-scada-data-modelling/assets/library')
const MAX_PREVIEW_ROWS = 500
const MAX_PROPOSALS = 200

// An error meant for the administrator, answered as it is.
class ModelError extends Error {}

async function modules() {
  try {
    const [compiler, db] = await Promise.all([
      import('../../../mcp-json-scada-db/dist/jsonscada/data-model.js'),
      import('../../../mcp-json-scada-db/dist/jsonscada/data-model-db.js'),
    ])
    return { ...compiler, ...db }
  } catch (err) {
    if (err.code !== 'ERR_MODULE_NOT_FOUND') throw err
    throw new ModelError('The model compiler is not available: build src/mcp-json-scada-db (npm install && npm run build).')
  }
}

// jsonb returns object keys in a fixed order, so the text of a stored
// specification identifies its content.
const revisionOf = (spec) =>
  crypto.createHash('sha256').update(JSON.stringify(spec)).digest('hex')

// Content of a specification without its version, regardless of key order.
const contentOf = (spec) =>
  JSON.stringify({ ...spec, version: 0 }, (_, v) =>
    v && typeof v === 'object' && !Array.isArray(v)
      ? Object.fromEntries(Object.entries(v).sort(([a], [b]) => (a < b ? -1 : 1)))
      : v)

const findModel = async (client, schema, name) =>
  (await deployedModels(client)).find((m) => m.schema === schema && m.name === name)

async function listModels(pool) {
  const models = await modelTransaction(pool, 'read', deployedModels)
  return models.map((m) => ({
    schema: m.schema,
    name: m.name,
    version: m.version,
    description: m.description || '',
    instances: m.instances?.length ?? 0,
    attributes: m.attributes?.length ?? 0,
  }))
}

async function getModel(pool, schema, name) {
  const model = await modelTransaction(pool, 'read', (c) => findModel(c, schema, name))
  if (!model) throw new ModelError('Equipment model not found.')
  return { model, revision: revisionOf(model) }
}

async function listTemplates() {
  const { loadTemplates } = await modules()
  try {
    return (await loadTemplates(TEMPLATE_DIR)).flatMap((t) => (t.spec ? [t.spec] : []))
  } catch (err) {
    if (err.code === 'ENOENT') return [] // the library is optional
    throw err
  }
}

// Structure errors and warnings; for a valid model also the bound tags checked
// against the historian.
async function validate(pool, spec) {
  const m = await modules()
  const { model, errors, warnings } = m.validateModel(spec)
  if (!model) return { valid: false, errors, warnings, tagIssues: [] }
  const tagIssues = await modelTransaction(pool, 'read', async (c) => [
    ...(await m.checkUnsTopics(c, model)),
    ...(await m.checkTags(c, model)).issues,
  ])
  return { valid: true, errors, warnings, tagIssues }
}

// The model of a request that needs a valid one.
function validOrThrow(m, spec) {
  const { model, errors, warnings } = m.validateModel(spec)
  if (!model) throw new ModelError(`The model is not valid: ${errors[0].path} ${errors[0].message}`)
  return { model, warnings }
}

async function preview(pool, spec, options) {
  const m = await modules()
  const { model } = validOrThrow(m, spec)
  const { view, bucket, assetId } = options
  if (!['realtime', 'history', 'assets', 'aggregate'].includes(view)) throw new ModelError('Invalid view.')
  if (bucket !== undefined && !Object.hasOwn(m.BUCKETS, bucket)) throw new ModelError('Invalid bucket.')
  if (assetId !== undefined && typeof assetId !== 'string') throw new ModelError('Invalid asset.')
  return modelTransaction(pool, 'read', async (client) => {
    const { query } = m.previewQuery(model, { view, bucket, assetId }, await m.hasTimescaleDb(client))
    const { fields, rows } = await client.query(`${query}\nLIMIT ${MAX_PREVIEW_ROWS + 1}`)
    return {
      columns: fields.map((f) => f.name),
      rows: rows.slice(0, MAX_PREVIEW_ROWS),
      truncated: rows.length > MAX_PREVIEW_ROWS,
    }
  })
}

// Assets whose tags are named like those of the model's instances.
async function findInstances(pool, spec) {
  const m = await modules()
  const { model } = validOrThrow(m, spec)
  const { proposals, truncated } = await modelTransaction(pool, 'read', (c) =>
    m.findCandidates(c, model, MAX_PROPOSALS))
  return { proposals, truncated }
}

// CREATE OR REPLACE resets view options (security_barrier, ...) unless they are
// given again.
async function viewOptions(client, target) {
  const { rows } = await client.query(
    `SELECT format('%I = %L', option_name, option_value) AS o
     FROM pg_catalog.pg_class AS c, pg_catalog.pg_options_to_table(c.reloptions)
     WHERE c.oid = $1::regclass`, [target])
  return rows.length ? ` WITH (${rows.map((r) => r.o).join(', ')})` : ''
}

// Deploys a model in one transaction, or with execute false runs the same
// statements and rolls them back. `revision` is the one of the deployed model
// the caller edited, null for a new model: anything else deployed under the
// name is never overwritten.
async function deploy(pool, spec, revision, execute) {
  const m = await modules()
  const { model, warnings } = validOrThrow(m, spec)
  const { schema, name } = model
  const { ident } = m
  return modelTransaction(pool, execute ? 'write' : 'check', async (client) => {
    // serializes deployments and deletions of a model until the transaction ends
    await lockModel(client, schema, name)
    await client.query('SET LOCAL standard_conforming_strings = on')
    const current = await findModel(client, schema, name)
    if (!current && revision) throw new ModelError('The model was deleted since it was opened. Export it and import it as a new one.')
    if (current && !revision) throw new ModelError(`A model named ${schema}.${name} is already deployed.`)
    if (current && revisionOf(current) !== revision)
      throw new ModelError('The model was changed by someone else since it was opened. Reload it and apply the changes again.')
    const unchanged = !!current && contentOf(current) === contentOf(model)
    if (current) model.version = unchanged ? current.version : current.version + 1

    const grafana = (await client.query("SELECT 1 FROM pg_roles WHERE rolname = 'grafana'")).rowCount > 0
    const found = await client.query('SELECT 1 FROM pg_namespace WHERE nspname = $1', [schema])
    if (!found.rowCount) {
      await client.query('CREATE SCHEMA ' + ident(schema))
      if (grafana && schema === 'models') await client.query('GRANT USAGE ON SCHEMA models TO grafana')
    }

    const plan = await m.planDeployment(client, model, { atomic: true })
    const summary = {
      schema, name, unchanged, warnings,
      version: model.version,
      previousVersion: current?.version ?? null,
      action: plan.action,
      blockers: plan.blockers,
      notes: plan.notes,
      views: Object.keys(plan.columns),
    }
    if (plan.blocked) {
      if (execute) throw new ModelError(plan.blockers.join('; '))
      return summary
    }
    for (const { tool, arguments: a } of plan.steps) {
      const target = `${ident(a.schema)}.${ident(a.name)}`
      if (tool === 'delete_postgresql_view') await client.query(`DROP VIEW ${target} RESTRICT`)
      else if (tool === 'update_postgresql_view')
        await client.query(`CREATE OR REPLACE VIEW ${target}${await viewOptions(client, target)} AS ${a.query}`)
      else await client.query(`CREATE VIEW ${target} AS ${a.query}`)
    }
    for (const sql of plan.restoreGrants) await client.query(sql)
    // As the project import: Grafana reads every view but the specification.
    if (grafana && schema === 'models')
      for (const view of summary.views)
        if (view !== `${name}_model`) await client.query(`GRANT SELECT ON models.${ident(view)} TO grafana`)
    return summary
  })
}

const lockModel = (client, schema, name) =>
  client.query('SELECT pg_advisory_xact_lock(hashtext($1))', [`json-scada-model:${schema}.${name}`])

// Drops the views a deployed model owns, never what depends on them.
async function remove(pool, schema, name, revision) {
  const { ident, viewNames } = await modules()
  return modelTransaction(pool, 'write', async (client) => {
    await lockModel(client, schema, name)
    const current = await findModel(client, schema, name)
    if (!current) throw new ModelError('Equipment model not found.')
    if (revisionOf(current) !== revision)
      throw new ModelError('The model was changed by someone else since it was opened. Reload it first.')
    const { rows } = await client.query(
      'SELECT viewname FROM pg_catalog.pg_views WHERE schemaname = $1 AND viewname = ANY($2::text[])',
      [schema, viewNames(current)])
    const views = rows.map((r) => r.viewname)
    await client.query(`DROP VIEW ${views.map((v) => `${ident(schema)}.${ident(v)}`).join(', ')} RESTRICT`)
    return { views, version: current.version }
  })
}

module.exports = {
  ModelError, listModels, getModel, listTemplates, validate, preview, findInstances, deploy, remove,
}
