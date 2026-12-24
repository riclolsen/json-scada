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

// Reads the deployed models and, each cycle, the assets whose tags changed.
// One connection, read-only transactions, no work on MongoDB.

const { Client } = require('pg')
const AppDefs = require('../app-defs')
const { MODEL_FORMAT, buildModel, modelSelected } = require('./model-registry')

const ident = (name) => '"' + name.replaceAll('"', '""') + '"'

// An error reported by the server for this statement only (SQLSTATE): the
// connection is still good. Shutdowns (57P..), connection (08) and resource
// (53) errors are not.
function isStatementError(err) {
  const code = typeof err?.code === 'string' ? err.code : ''
  return /^[0-9A-Z]{5}$/.test(code) && !/^(08|53|57P)/.test(code)
}

class Poller {
  constructor({ config, log }) {
    this.config = config
    this.log = log
    this.client = null
  }

  async connect() {
    if (this.client) return
    const client = new Client(this.config)
    client.on('error', (err) => {
      if (this.client !== client) return
      this.log('PostgreSQL - Connection error: ' + err.message)
      this.client = null
    })
    try {
      await client.connect()
      // compiling the wide model views would cost more than running them
      await client.query('SET jit = off')
    } catch (err) {
      client.end().catch(() => {})
      throw err
    }
    this.client = client
    this.log('PostgreSQL - Connected')
  }

  close() {
    const client = this.client
    this.client = null
    if (client) client.end().catch(() => {})
  }

  // Deployed models selected by the connection. Unchanged ones are reused.
  // `failed` lists the ones that could not be read: these must not be taken as
  // removed, so the caller keeps what it knows about them.
  async loadModels(known, selection) {
    const { rows } = await this.client.query(
      `SELECT n.nspname AS schema, c.relname AS view
       FROM pg_catalog.pg_class AS c
       JOIN pg_catalog.pg_namespace AS n ON n.oid = c.relnamespace
       WHERE c.relkind = 'v' AND c.relname LIKE '%\\_model'
         AND (SELECT count(*) FROM pg_catalog.pg_attribute AS a
              WHERE a.attrelid = c.oid AND NOT a.attisdropped
                AND a.attname IN ('format', 'name', 'version', 'spec')) = 4
       ORDER BY 1, 2`
    )
    const models = new Map()
    const failed = []
    for (const { schema, view } of rows) {
      const name = view.slice(0, -'_model'.length)
      const key = schema + '.' + name
      if (!modelSelected(selection, schema, name)) continue
      const from = `FROM ${ident(schema)}.${ident(view)} LIMIT 1`
      let source
      try {
        const head = await this.client.query(
          `SELECT format, name, version || ':' || md5(spec::text) AS hash ${from}`
        )
        const found = head.rows[0]
        if (found?.format !== MODEL_FORMAT || found.name !== name) continue
        const old = known.get(key)
        if (old?.hash === found.hash) {
          models.set(key, old)
          continue
        }
        // the hash and the specification come from the same statement
        const res = await this.client.query(
          `SELECT version || ':' || md5(spec::text) AS hash, spec ${from}`
        )
        source = { schema, ...res.rows[0] }
      } catch (err) {
        if (!isStatementError(err)) throw err
        failed.push({ key, reason: err.message })
        if (known.has(key)) models.set(key, known.get(key))
        continue
      }
      try {
        models.set(key, buildModel(source))
      } catch (err) {
        failed.push({ key, reason: err.message })
        if (known.has(key)) models.set(key, known.get(key))
      }
    }
    return { models, failed }
  }

  // Probe the tags; read the assets of the changed ones and the ones already
  // marked `dirty` or due by age. Values and quality come from one snapshot.
  async readChanges(index, tokens) {
    const client = this.client
    const result = { points: new Map(), rows: new Map(), errors: [] }
    await client.query('BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY')
    try {
      const clock = await client.query(
        `SELECT (extract(epoch FROM CURRENT_TIMESTAMP(3)) * 1000)::double precision AS now`
      )
      result.now = Math.round(clock.rows[0].now)

      const probe = await client.query({
        text: `SELECT tag, xmin::text || ' ' || time_tag::text
               FROM public.realtime_data WHERE tag = ANY($1::text[])`,
        values: [[...index.tags.keys()]],
        rowMode: 'array',
      })
      const seen = new Map(probe.rows)
      for (const [tag, assets] of index.tags) {
        const token = seen.get(tag) ?? null
        if (tokens.get(tag) === token) continue
        tokens.set(tag, token)
        for (const a of assets) a.dirty = true
      }

      const byModel = new Map()
      const tags = new Set()
      for (const asset of index.topics.values()) {
        if (!asset.dirty && !(asset.nextCheck <= result.now)) continue
        if (asset.model.retryAt > Date.now()) continue
        if (!byModel.has(asset.model)) byModel.set(asset.model, [])
        byModel.get(asset.model).push(asset)
        for (const tag of asset.tags) tags.add(tag)
      }
      if (tags.size) await this.readPoints(tags, result.points)
      for (const [model, assets] of byModel)
        await this.readModel(model, assets, result)
      await client.query('COMMIT')
    } catch (err) {
      if (this.client === client) {
        try {
          await client.query('ROLLBACK')
        } catch {
          this.close()
        }
      }
      throw err
    }
    return result
  }

  // Quality, source time and alarm state, which the views do not have. The
  // current source time is the one in sourceDataUpdate: the top-level one
  // belongs to the previous update.
  async readPoints(tags, points) {
    const { rows } = await this.client.query(
      `SELECT tag,
         (extract(epoch FROM time_tag) * 1000)::double precision AS time,
         json_data->'invalid' AS invalid,
         CASE WHEN jsonb_typeof(json_data->'value') = 'number'
           THEN (json_data->>'value')::double precision END AS value,
         json_data->'sourceDataUpdate'->>'timeTagAtSource' AS "sourceTime",
         json_data->'sourceDataUpdate'->'timeTagAtSourceOk' AS "sourceTimeOk",
         json_data->'alarmed' AS alarmed,
         json_data->'isEvent' AS "isEvent",
         json_data->'priority' AS priority,
         json_data->>'description' AS description
       FROM public.realtime_data WHERE tag = ANY($1::text[])`,
      [[...tags]]
    )
    for (const r of rows) {
      r.time = Math.round(r.time)
      points.set(r.tag, r)
    }
  }

  async readModel(model, assets, result) {
    const all = assets.length > model.assets.length * AppDefs.FULL_READ_FRACTION
    const columns = ['asset_id', ...model.columns].map(ident).join(', ')
    const view = `${ident(model.schema)}.${ident(model.name + '_realtime')}`
    await this.client.query('SAVEPOINT model')
    try {
      const { rows } = await this.client.query(
        `SELECT ${columns} FROM ${view}` +
          (all ? '' : ' WHERE asset_id = ANY($1::text[])'),
        all ? [] : [assets.map((a) => a.assetId)]
      )
      const byId = new Map(rows.map((r) => [r.asset_id, r]))
      for (const a of assets) {
        const row = byId.get(a.assetId)
        if (row) result.rows.set(a, row)
      }
      if (byId.size < assets.length)
        result.errors.push({ model, message: 'the view does not match the specification' })
      await this.client.query('RELEASE SAVEPOINT model')
    } catch (err) {
      if (!isStatementError(err)) throw err
      // one bad model does not stop the others
      await this.client.query('ROLLBACK TO SAVEPOINT model')
      result.errors.push({ model, message: err.message })
    }
  }
}

module.exports = { Poller, isStatementError }
