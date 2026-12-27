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

// Disposable containers of the tools in this folder. A container is removed
// only when it has our label: an unknown one with the same name stops the tool.

'use strict'

const { execFile } = require('node:child_process')
const { promisify } = require('node:util')

const execFileP = promisify(execFile)
const LABEL = 'json-scada.alarm-analytics'

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

const docker = async (...args) => (await execFileP('docker', args, { maxBuffer: 256 << 20 })).stdout.trim()

async function remove(name) {
  const found = await docker('ps', '-a', '--filter', `name=^${name}$`, '--format', `{{.Label "${LABEL}"}}|{{.Names}}`)
  if (!found) return
  if (!found.startsWith('tools|')) throw new Error(`container ${name} exists and is not from this tool: remove or rename it`)
  await docker('rm', '-f', '-v', name)
}

// run starts a container; args go before the image, command after it.
async function run(name, image, args, command = []) {
  await remove(name)
  await docker('run', '-d', '--name', name, '--label', `${LABEL}=tools`, ...args, image, ...command)
}

async function waitFor(what, fn, seconds) {
  const end = Date.now() + seconds * 1000
  while (!(await fn().catch(() => false))) {
    if (Date.now() > end) throw new Error('timeout waiting for ' + what)
    await sleep(500)
  }
}

// startPostgres runs TimescaleDB with the tables of sql/create_tables.sql, on
// a loopback port when one is given.
async function startPostgres({ name, port, ddl, mounts = [] }) {
  await run(name, 'timescale/timescaledb:latest-pg17', [
    ...(port ? ['-p', `127.0.0.1:${port}:5432`] : ['--network', 'none']),
    '-e', 'POSTGRES_HOST_AUTH_METHOD=trust',
    ...[`${ddl}:/ddl:ro`, ...mounts].flatMap((m) => ['-v', m]),
  ])
  // the image starts a temporary server first: TCP answers only on the final one
  await waitFor('PostgreSQL', () => docker('exec', name, 'pg_isready', '-h', '127.0.0.1', '-U', 'postgres'), 90)
  await docker('exec', name, 'psql', '-q', '-U', 'postgres', '-f', '/ddl/create_tables.sql')
}

module.exports = { docker, remove, run, waitFor, sleep, startPostgres }
