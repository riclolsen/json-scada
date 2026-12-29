/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Preview jobs of TELEGRAF connections. The server cannot reach the node that
// collects, so a job waits in the database for the active driver, which
// writes its result into it. Jobs are short lived, never part of a backup,
// and read only by the user who asked for them.

'use strict'

const { ObjectId } = require('mongodb')

const COLLECTION = 'telegrafPreviews'
const JOB_LIFE_MS = 2 * 60 * 1000
const CLAIM_MS = 20 * 1000

// What the driver needs of a draft. Credentials of senders are not among it:
// a preview of an external connection uses the route that is in force.
const DRAFT_FIELDS = [
  'protocolConnectionNumber', 'name', 'options', 'autoCreateTags',
  'ipAddressLocalBind', 'ipAddresses', 'localCertFilePath', 'privateKeyFilePath', 'allowTLSv12', 'allowTLSv13',
]

function draftOf(connection) {
  const draft = { commandsEnabled: false }
  for (const k of DRAFT_FIELDS) if (connection[k] !== undefined) draft[k] = connection[k]
  return draft
}

const indexed = new WeakSet()

const ACTIVE = { $in: ['pending', 'running'] }

// Installations made before the preview have no index yet.
async function jobs(database) {
  const coll = database.collection(COLLECTION)
  if (!indexed.has(database)) {
    await coll.createIndex({ expiresAt: 1 }, { expireAfterSeconds: 0 })
    // one job at a time per instance, however many ask at once
    await coll.createIndex(
      { protocolDriverInstanceNumber: 1 },
      { unique: true, partialFilterExpression: { status: ACTIVE } }
    )
    indexed.add(database)
  }
  return coll
}

const idOf = (id) => (typeof id === 'string' && /^[0-9a-f]{24}$/i.test(id) ? new ObjectId(id) : null)

async function submit(database, connection, username, now = new Date()) {
  const coll = await jobs(database)
  const instance = Math.trunc(Number(connection.protocolDriverInstanceNumber)) || 1
  // an expired job that was not removed yet does not hold the instance
  await coll.deleteMany({ protocolDriverInstanceNumber: instance, status: ACTIVE, expiresAt: { $lte: now } })
  try {
    const { insertedId } = await coll.insertOne({
      protocolDriverInstanceNumber: instance,
      connection: draftOf(connection),
      requestedBy: String(username ?? ''),
      createdAt: now,
      expiresAt: new Date(now.getTime() + JOB_LIFE_MS),
      status: 'pending',
    })
    return { error: false, id: String(insertedId) }
  } catch (err) {
    if (err.code !== 11000) throw err
    return { error: 'Another preview of this driver instance is running, try again later.' }
  }
}

const GONE = { error: 'The preview is gone, run it again.' }

async function read(database, id, username, now = new Date()) {
  const _id = idOf(id)
  if (!_id) return GONE
  const coll = await jobs(database)
  const job = await coll.findOne({ _id, requestedBy: String(username ?? '') })
  // the index removes expired jobs only now and then
  if (!job || job.expiresAt <= now) return GONE
  if (job.status === 'pending' && now - job.createdAt > CLAIM_MS) {
    const error = 'No active node of the driver took the request: check that the instance is running.'
    const done = await coll.updateOne({ _id, status: 'pending' }, { $set: { status: 'failed', error } })
    if (done.modifiedCount) return { error: false, status: 'failed', message: error }
    return { error: false, status: 'running' }
  }
  return { error: false, status: job.status, message: job.error || '', result: job.result }
}

async function cancel(database, id, username, now = new Date()) {
  const _id = idOf(id)
  if (!_id) return GONE
  const coll = await jobs(database)
  await coll.updateOne(
    { _id, requestedBy: String(username ?? ''), status: { $in: ['pending', 'running'] } },
    { $set: { status: 'cancelled', expiresAt: new Date(now.getTime() + JOB_LIFE_MS) } }
  )
  return { error: false }
}

module.exports = { COLLECTION, CLAIM_MS, draftOf, submit, read, cancel }
