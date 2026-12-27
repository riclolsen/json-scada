/*
 * File transfer: the daily sweep. Removes GridFS content without a catalog
 * entry, reports entries without content and applies the retention
 * (filesRetentionDays, 0 keeps everything). One server at a time, by a lease
 * in systemSettings. Files are never deleted on a device.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 */

'use strict'

const Log = require('../../simple-logger')
const { RECORDS, BUCKET } = require('./file-setup')
const Store = require('./file-store')

const DAY_MS = 24 * 60 * 60 * 1000
const CHECK_MS = 60 * 60 * 1000
const LEASE_KEY = 'filesSweep'

// true when this server takes the sweep of the day
async function takeLease(mdb, now) {
  try {
    const r = await mdb.collection('systemSettings').updateOne(
      {
        key: LEASE_KEY,
        $or: [{ nextRun: { $lte: now } }, { nextRun: null }],
      },
      { $set: { nextRun: new Date(now.getTime() + DAY_MS) } },
      { upsert: true }
    )
    return r.modifiedCount + r.upsertedCount > 0
  } catch (err) {
    if (err.code === 11000) return false // another server holds it
    throw err
  }
}

async function sweep(mdb, retentionDays, now = new Date()) {
  const records = mdb.collection(RECORDS)
  const files = mdb.collection(BUCKET + '.files')
  const chunks = mdb.collection(BUCKET + '.chunks')
  const old = new Date(now.getTime() - DAY_MS)
  const out = { orphans: 0, orphanChunks: 0, missing: 0, expired: 0 }

  await records.updateMany(
    { status: 'transferring', createdAt: { $lt: old } },
    { $set: { status: 'failed', error: 'transfer interrupted' } }
  )

  const referenced = new Set(
    (await records.find({ fileId: { $ne: null } }, { projection: { fileId: 1 } }).toArray()).map(
      (d) => String(d.fileId)
    )
  )
  const stored = new Set()
  for await (const f of files.find({}, { projection: { uploadDate: 1 } })) {
    stored.add(String(f._id))
    if (referenced.has(String(f._id)) || !(f.uploadDate < old)) continue
    await Store.bucketOf(mdb).delete(f._id)
    out.orphans++
  }
  // chunks of an interrupted write, which have no file document
  for await (const c of chunks.aggregate([{ $group: { _id: '$files_id' } }], {
    allowDiskUse: true,
  })) {
    if (stored.has(String(c._id)) || !(c._id?.getTimestamp?.() < old)) continue
    await chunks.deleteMany({ files_id: c._id })
    out.orphanChunks++
  }
  for await (const d of records.find(
    { fileId: { $ne: null }, createdAt: { $lt: old } },
    { projection: { fileId: 1 } }
  )) {
    if (stored.has(String(d.fileId))) continue
    await records.updateOne({ _id: d._id }, { $set: { error: 'content missing', verifiedAt: null } })
    out.missing++
  }
  if (retentionDays > 0) {
    const cutoff = new Date(now.getTime() - retentionDays * DAY_MS)
    for await (const d of records.find({
      status: { $in: ['stored', 'quarantine', 'failed'] },
      keep: { $ne: true },
      createdAt: { $lt: cutoff },
    })) {
      await Store.removeStored(mdb, d)
      out.expired++
    }
  }
  return out
}

// getDb returns the native database handle or null while disconnected
function start(getDb, getSettings) {
  const run = async () => {
    const mdb = getDb()
    if (!mdb) return
    try {
      await Store.housekeepRequests(mdb)
      if (!(await takeLease(mdb, new Date()))) return
      const settings = await getSettings()
      const r = await sweep(mdb, Number(settings.filesRetentionDays) || 0)
      if (r.orphans || r.orphanChunks || r.missing || r.expired)
        Log.log('File sweep: ' + JSON.stringify(r))
    } catch (err) {
      Log.log('File sweep: ' + err.message)
    }
  }
  setTimeout(run, 60 * 1000).unref()
  setInterval(run, CHECK_MS).unref()
}

module.exports = { takeLease, sweep, start }
