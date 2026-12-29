/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Questions about the plugins of the Telegraf a driver instance runs: which
// there are and which settings they take. The executable is on the node of the
// active driver, so the question waits in the database for it, and the answer
// is written into the same document.

'use strict'

const Policy = require('./policy')

const COLLECTION = 'telegrafPluginJobs'
const WAIT_MS = 15 * 1000
const POLL_MS = 200
const KINDS = ['inputs', 'outputs']

const indexed = new WeakSet()

async function jobs(database) {
  const coll = database.collection(COLLECTION)
  if (!indexed.has(database)) {
    await coll.createIndex({ expiresAt: 1 }, { expireAfterSeconds: 0 })
    indexed.add(database)
  }
  return coll
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

// ask gives { error: false, ...answer }: the version and the names of a kind of
// plugin, or the description of one plugin.
async function ask(database, { instance, kind, plugin }, waitMs = WAIT_MS) {
  if (!KINDS.includes(kind)) return { error: 'kind must be inputs or outputs' }
  if (plugin) {
    let refused = ''
    Policy.checkPlugin(kind, plugin, (text) => (refused ||= text))
    if (refused) return { error: refused }
  }
  const coll = await jobs(database)
  const now = new Date()
  const { insertedId } = await coll.insertOne({
    protocolDriverInstanceNumber: Math.trunc(Number(instance)) || 1,
    kind,
    plugin: plugin || '',
    createdAt: now,
    expiresAt: new Date(now.getTime() + 2 * waitMs),
    status: 'pending',
  })
  try {
    for (const end = Date.now() + waitMs; Date.now() < end; await sleep(POLL_MS)) {
      const job = await coll.findOne({ _id: insertedId })
      if (!job) break
      if (job.status === 'failed') return { error: String(job.error) }
      if (job.status === 'done') return { error: false, ...job.result }
    }
    return {
      error: 'No active node of the driver answered: check that the instance is running, and its log.',
    }
  } finally {
    await coll.deleteOne({ _id: insertedId })
  }
}

module.exports = { COLLECTION, ask }
