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

// Generates long analog histories with sensor faults (simrun signals), loads
// them into a disposable TimescaleDB and measures the query of the
// hourly statistics.
//
//   node load-signals.js [--pairs 50] [--days 30] [--seed 1] [--keep]

'use strict'

const { execFile } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const { promisify, parseArgs } = require('node:util')
const { docker, remove, startPostgres } = require('./containers')

const execFileP = promisify(execFile)
const HERE = path.resolve(__dirname, '..')
const NAME = 'jsalarm_signals'
const OUT = path.join(HERE, 'work', 'signals')

const { values: opts } = parseArgs({
  options: {
    pairs: { type: 'string', default: '50' },
    days: { type: 'string', default: '30' },
    seed: { type: 'string', default: '1' },
    keep: { type: 'boolean', default: false },
  },
})

const psql = (sql) =>
  docker('exec', NAME, 'psql', '-U', 'postgres', '-d', 'json_scada', '-At', '-v', 'ON_ERROR_STOP=1', '-c', sql)

async function timed(what, sql) {
  const t = Date.now()
  const r = await psql(sql)
  console.log(`${what}: ${((Date.now() - t) / 1000).toFixed(1)} s${r ? ', ' + r : ''}`)
}

// the statistics of one hour, as the service makes them
const hourSQL = fs.readFileSync(path.join(HERE, 'internal', 'health', 'hour.sql'), 'utf8')
const tablesSQL = fs.readFileSync(path.join(HERE, 'internal', 'store', 'analytics.sql'), 'utf8')
const summary = (hour) =>
  hourSQL
    .replaceAll('$1', 'ARRAY(SELECT DISTINCT tag FROM hist)')
    .replaceAll('$2', `'${hour}'::timestamptz`)
    .replaceAll('$3', `('${hour}'::timestamptz + interval '1 hour')`)

async function main() {
  const r = await execFileP(
    'go',
    ['run', './cmd/simrun', 'signals', '-out', OUT, '-pairs', opts.pairs, '-days', opts.days, '-seed', opts.seed],
    { cwd: HERE }
  )
  console.log(r.stdout.trim())
  await startPostgres({ name: NAME, ddl: path.resolve(HERE, '..', '..', 'sql'), mounts: [`${OUT}:/data:ro`] })
  try {
    await timed(
      'load',
      "COPY hist (tag, time_tag, value, value_json, time_tag_at_source, flags) FROM '/data/hist.csv' (FORMAT csv)"
    )
    await psql('ANALYZE hist')
    await psql(tablesSQL)
    const hour = await psql("SELECT date_trunc('hour', max(time_tag)) - interval '1 hour' FROM hist")
    await timed('statistics of an hour', summary(hour))
    await timed('rows', 'SELECT count(*) FROM analytics.signal_stats')
    console.log('table: ' + (await psql("SELECT pg_size_pretty(hypertable_size('hist'))")))
  } finally {
    if (opts.keep) console.log(`kept: docker exec -it ${NAME} psql -U postgres json_scada`)
    else await remove(NAME)
  }
}

main().catch((e) => {
  console.error('failed: ' + e.message)
  process.exitCode = 1
})
