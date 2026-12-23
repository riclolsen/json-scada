'use strict'

const { deployedModels } = require('./configuration-prune')

async function modelTransaction(pool, mode, work) {
  const client = await pool.connect()
  try {
    await client.query(mode === 'read' ? 'BEGIN READ ONLY' : 'BEGIN')
    const result = await work(client)
    await client.query(mode === 'check' ? 'ROLLBACK' : 'COMMIT')
    return result
  } catch (err) {
    await client.query('ROLLBACK')
    throw err
  } finally {
    client.release()
  }
}

function exportModels(pool) {
  return modelTransaction(pool, 'read', deployedModels)
}

// Never take SQL from an uploaded project. Reuse the same compiler as MCP.
async function prepareModels(pool, specs) {
  if (!Array.isArray(specs)) throw new Error('Invalid equipment model list')
  if (!specs.length) return async () => {}
  const { validateModel, compileModel, ident, viewNames } =
    await import('../../../mcp-json-scada-db/dist/jsonscada/data-model.js')
  const existing = await exportModels(pool)
  const owned = new Set(existing.flatMap(m => viewNames(m).map(v => m.schema + '.' + v)))
  const { rows } = await pool.query(`SELECT EXISTS (
    SELECT 1 FROM pg_extension WHERE extname = 'timescaledb') AS timescaledb`)
  const plans = []
  const seen = new Set()
  for (const spec of specs) {
    const { model, errors } = validateModel(spec)
    if (!model || errors.length) throw new Error('Invalid equipment model: ' + JSON.stringify(errors[0]))
    const plan = compileModel(model, undefined, rows[0])
    const present = await pool.query(
      `SELECT relname FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
       WHERE n.nspname=$1 AND relname=ANY($2::text[])`,
      [model.schema, plan.views.map(v => v.name)])
    for (const { relname } of present.rows) {
      if (!owned.has(model.schema + '.' + relname))
        throw new Error('Equipment view conflicts with existing object: ' + relname)
    }
    for (const view of plan.views) {
      const key = model.schema + '.' + view.name
      if (seen.has(key)) throw new Error('Duplicate equipment view: ' + key)
      seen.add(key)
    }
    plans.push(plan)
  }
  async function deploy(client) {
    const grafana = await client.query("SELECT 1 FROM pg_roles WHERE rolname='grafana'")
    await client.query('SET LOCAL standard_conforming_strings = on')
    for (const { schema, views } of plans) {
      const found = await client.query('SELECT 1 FROM pg_namespace WHERE nspname=$1', [schema])
      if (!found.rowCount) await client.query('CREATE SCHEMA ' + ident(schema))
      for (const v of views) {
        await client.query(`CREATE OR REPLACE VIEW ${ident(schema)}.${ident(v.name)} AS ${v.query}`)
        if (grafana.rowCount && schema === 'models' && v.role !== 'model')
          await client.query(`GRANT SELECT ON models.${ident(v.name)} TO grafana`)
      }
    }
  }
  // Check permissions, column compatibility and historian dependencies before
  // replacing the core configuration. DDL is transactional in PostgreSQL.
  await modelTransaction(pool, 'check', deploy)
  return () => modelTransaction(pool, 'write', deploy)
}

module.exports = { exportModels, modelTransaction, prepareModels }
