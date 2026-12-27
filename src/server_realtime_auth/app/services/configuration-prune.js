'use strict'

// Match the compiler's viewNames and BUCKETS in mcp-json-scada-db/src/jsonscada/data-model.ts.
const MODEL_FORMAT = 'json-scada-data-model/1'
const BUCKETS = new Set(['1min', '5min', '10min', '15min', '30min', '1h', '1d'])
const ident = (s) => '"' + s.replaceAll('"', '""') + '"'

// Caller supplies a read-only transaction when inspecting arbitrary catalog views.
async function deployedModels(client) {
  const models = []
  const { rows } = await client.query(`
    SELECT n.nspname AS schema, c.relname AS view
    FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
    WHERE c.relkind = 'v' AND right(c.relname, 6) = '_model'
      AND n.nspname NOT IN ('public', 'information_schema') AND left(n.nspname, 3) <> 'pg_'
      AND (SELECT count(*) FROM pg_catalog.pg_attribute a WHERE a.attrelid = c.oid
           AND a.attname IN ('format', 'name', 'spec') AND NOT a.attisdropped) = 3
    ORDER BY 1, 2`)
  for (const { schema, view } of rows) {
    const result = await client.query(
      `SELECT format, name, spec FROM ${ident(schema)}.${ident(view)} LIMIT 2`
    )
    if (result.rows.length !== 1) continue
    const { format, name, spec } = result.rows[0]
    if (format !== MODEL_FORMAT || spec?.format !== format || spec.schema !== schema ||
        spec.name !== name || view !== name + '_model') continue
    models.push(spec)
  }
  return models
}

async function equipmentViews(pool, execute) {
  const client = await pool.connect()
  const names = []
  const targets = []
  try {
    await client.query('BEGIN READ ONLY')
    for (const spec of await deployedModels(client)) {
      const { schema, name } = spec
      const suffixes = ['model', 'assets', 'realtime', 'history']
      if (Array.isArray(spec.aggregates))
        suffixes.push(...spec.aggregates.filter((b) => BUCKETS.has(b)))
      const present = await client.query(
        `SELECT viewname FROM pg_catalog.pg_views
         WHERE schemaname = $1 AND viewname = ANY($2::text[]) ORDER BY viewname`,
        [schema, suffixes.map((s) => name + '_' + s)]
      )
      for (const { viewname } of present.rows) {
        names.push(schema + '.' + viewname)
        targets.push(ident(schema) + '.' + ident(viewname))
      }
    }
    await client.query('COMMIT')
    // One atomic statement permits dependencies within the set, never outside it.
    if (execute && targets.length)
      await client.query('DROP VIEW ' + targets.join(', ') + ' RESTRICT')
    return { names, count: names.length, ...(execute && { deleted: names.length }) }
  } catch (err) {
    await client.query('ROLLBACK')
    throw err
  } finally {
    client.release()
  }
}

async function plcPrograms(db, execute, removingConnections, warnings) {
  const projects = db.collection('iec61131Projects')
  const history = db.collection('iec61131ProjectHistory')
  // On execution the selected connections have already been removed. Recheck
  // for connections created since the preview, including disabled ones.
  const used = removingConnections && !execute ? [] :
    await db.collection('protocolConnections').distinct('projectName', {
      protocolDriver: 'IEC61131', projectSource: { $ne: 'file' },
    })
  const all = new Set([...await projects.distinct('name'), ...await history.distinct('projectName')])
  for (const name of used) {
    if (all.delete(name)) warnings.push('Kept SoftPLC program used by a connection: ' + name)
  }
  const names = [...all].sort()
  const filter = { $in: names }
  const report = { names, count: names.length, history: await history.countDocuments({ projectName: filter }) }
  if (execute) {
    await projects.deleteMany({ name: filter })
    report.history = (await history.deleteMany({ projectName: filter })).deletedCount
    report.deleted = names.length
  }
  return report
}

// Only server-defined identifiers can reach SQL or collection lookups.
const PG_TABLES = { pgHistory: 'public.hist', pgRealtime: 'public.realtime_data' }
const MONGO_COLLECTIONS = {
  mongoSoe: 'soeData',
  mongoAlarms: 'alarmsData',
  mongoHistory: 'hist',
  mongoSecEvents: 'secEvents',
  mongoUserActions: 'userActions',
}

async function pruneData(db, getPool, selection, execute) {
  const report = {}
  const tables = Object.entries(PG_TABLES).filter(([key]) => selection[key] === true)
  if (tables.length) {
    const client = await getPool().connect()
    const targets = tables.map(([, table]) => table).join(', ')
    try {
      if (execute) {
        await client.query('BEGIN')
        // Keep the counts consistent with the truncate while writers are active.
        await client.query('LOCK TABLE ' + targets + ' IN ACCESS EXCLUSIVE MODE')
      }
      for (const [key, table] of tables) {
        const { rows } = await client.query('SELECT count(*) AS count FROM ' + table)
        const count = Number(rows[0].count)
        report[key] = execute ? { count, deleted: count } : { count }
      }
      if (execute) {
        await client.query('TRUNCATE TABLE ' + targets + ' RESTRICT')
        if (selection.pgHistory === true) {
          // the sensor health compares with statistics of this history
          const { rows } = await client.query(
            "SELECT to_regclass('analytics.signal_hours') IS NOT NULL AS stats, to_regclass('analytics.reference_stats') IS NOT NULL AS refs"
          )
          if (rows[0].stats)
            await client.query('TRUNCATE TABLE analytics.signal_stats, analytics.signal_hours RESTRICT')
          if (rows[0].refs) await client.query('TRUNCATE TABLE analytics.reference_stats RESTRICT')
        }
        await client.query('COMMIT')
      }
    } catch (err) {
      if (execute) await client.query('ROLLBACK')
      throw err
    } finally {
      client.release()
    }
  }
  for (const [key, name] of Object.entries(MONGO_COLLECTIONS)) {
    if (selection[key] !== true) continue
    const collection = db.collection(name)
    if (execute) {
      const { deletedCount } = await collection.deleteMany({})
      // incidents only list alarms
      if (key === 'mongoAlarms') await db.collection('alarmIncidents').deleteMany({})
      report[key] = { count: deletedCount, deleted: deletedCount }
    } else {
      report[key] = { count: await collection.countDocuments({}) }
    }
  }
  return report
}

module.exports = { deployedModels, equipmentViews, plcPrograms, pruneData }
