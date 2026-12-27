/*
 * File transfer: collections, indexes and the one-time grant of the file rights
 * to the admin role of an upgraded database.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 */

'use strict'

const Log = require('../../simple-logger')

const RECORDS = 'fileRecords'
const REQUESTS = 'fileRequests'
const BUCKET = 'transferFiles'
const FILE_RIGHTS = ['retrieveFiles', 'deleteFiles', 'sendFiles']
const REQUEST_TTL_SECONDS = 30 * 24 * 60 * 60

// the same indexes as mongo_seed/b_create-db.js
const INDEXES = [
  [
    RECORDS,
    {
      protocolConnectionNumber: 1,
      direction: 1,
      sourcePath: 1,
      sourceTime: 1,
      size: 1,
    },
    {
      name: 'retrievedFileIndex',
      unique: true,
      partialFilterExpression: { direction: 'retrieved' },
    },
  ],
  [RECORDS, { status: 1, createdAt: -1 }, { name: 'statusIndex' }],
  [RECORDS, { group1: 1, createdAt: -1 }, { name: 'group1Index' }],
  [RECORDS, { recordKey: 1 }, { name: 'recordKeyIndex' }],
  [
    REQUESTS,
    {
      protocolDriver: 1,
      protocolDriverInstanceNumber: 1,
      status: 1,
      createdAt: 1,
    },
    { name: 'queueIndex' },
  ],
  [
    REQUESTS,
    { finishedAt: 1 },
    { name: 'finishedTtlIndex', expireAfterSeconds: REQUEST_TTL_SECONDS },
  ],
]

// Gives the file rights to the role named admin, only where the field is
// missing: a right switched off is stored as false and is never changed again.
async function grantAdminFileRights(mdb) {
  let changed = 0
  for (const right of FILE_RIGHTS) {
    const r = await mdb
      .collection('roles')
      .updateOne(
        { name: 'admin', [right]: { $exists: false } },
        { $set: { [right]: true } }
      )
    changed += r.modifiedCount
  }
  return changed
}

async function ensureFileTransfer(mdb) {
  for (const [coll, key, options] of INDEXES) {
    try {
      await mdb.collection(coll).createIndex(key, options)
    } catch (err) {
      Log.log('Could not create index ' + coll + '.' + options.name + ': ' + err.message)
    }
  }
  return grantAdminFileRights(mdb)
}

module.exports = {
  RECORDS,
  REQUESTS,
  BUCKET,
  FILE_RIGHTS,
  grantAdminFileRights,
  ensureFileTransfer,
}
