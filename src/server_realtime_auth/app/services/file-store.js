/*
 * File transfer: the catalog (fileRecords), the content (GridFS bucket
 * transferFiles) and the work queue of the drivers (fileRequests).
 * The contract is in docs/schema.md; the drivers' side is in
 * src/go-common/jsfiles.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 */

'use strict'

const crypto = require('crypto')
const path = require('path')
const { pipeline } = require('stream/promises')
const { Transform, Writable } = require('stream')
const { GridFSBucket, ObjectId } = require('mongodb')
const { RECORDS, REQUESTS, BUCKET } = require('./file-setup')
const { SERVER_DRIVERS } = require('./file-settings')
const { parseComtradeHeader, MAX_HEADER_BYTES } = require('./comtrade-header')

const CONNECTIONS = 'protocolConnections'
const RECORD_EXTENSIONS = new Set(['.cfg', '.dat', '.hdr', '.inf', '.cff'])
const DEFAULT_MAX_TOTAL_MB = 5120
const MAX_PENDING_PER_USER = 20
const MAX_IDS = 500
const MAX_ZIP_BYTES = 500 * 1024 * 1024
const UNCLAIMED_MS = 60 * 1000
const PAGE_MAX = 500

class FileError extends Error {
  constructor(message, status = 400) {
    super(message)
    this.name = 'FileError'
    this.status = status
  }
}
const notFound = () => new FileError('File not found', 404)

const bucketOf = (mdb) =>
  new GridFSBucket(mdb, {
    bucketName: BUCKET,
    writeConcern: { w: 'majority' },
  })

function objectId(v) {
  if (typeof v !== 'string' || !/^[0-9a-fA-F]{24}$/.test(v))
    throw new FileError('Invalid id!')
  return new ObjectId(v)
}

function objectIds(list) {
  if (!Array.isArray(list) || !list.length || list.length > MAX_IDS)
    throw new FileError('Invalid list of ids!')
  return list.map(objectId)
}

// only the stations of the user's roles; an empty list is unrestricted
function stationFilter(rights) {
  const list = rights?.group1List || []
  return list.length ? { group1: { $in: list } } : {}
}

// files in quarantine are seen only with sendFiles
function visibleFilter(rights) {
  return {
    ...stationFilter(rights),
    ...(rights?.sendFiles ? {} : { status: { $ne: 'quarantine' } }),
  }
}

// the records of the ids the user may see; all of them or "not found"
async function visibleRecords(mdb, rights, ids) {
  const oids = objectIds(ids)
  const docs = await mdb
    .collection(RECORDS)
    .find({ $and: [{ _id: { $in: oids } }, visibleFilter(rights)] })
    .toArray()
  if (docs.length !== new Set(oids.map(String)).size) throw notFound()
  return docs
}

// a file name without folders or characters a file system or header refuses
function cleanName(name) {
  const base = String(name || '')
    .replace(/\\/g, '/')
    .split('/')
    .pop()
  // eslint-disable-next-line no-control-regex
  const s = base.replace(/[\u0000-\u001f\u007f<>:"|?*]/g, '_').slice(0, 200)
  return s === '' || s === '.' || s === '..' ? 'file' : s
}

const extensionOf = (name) => path.extname(name).toLowerCase()

function contentOf(name) {
  const ext = extensionOf(name)
  if (!RECORD_EXTENSIONS.has(ext)) return { type: 'file', part: ext.slice(1) }
  return { type: 'comtrade', part: ext.slice(1) }
}

// ---------------------------------------------------------------------------
// Catalog

async function readHead(mdb, fileId, max) {
  const chunks = []
  let length = 0
  const stream = bucketOf(mdb).openDownloadStream(fileId)
  for await (const chunk of stream) {
    chunks.push(chunk)
    length += chunk.length
    if (length >= max) break
  }
  return Buffer.concat(chunks).subarray(0, max)
}

// fills content with the COMTRADE header the first time a record is listed
async function addHeaders(mdb, docs) {
  for (const d of docs) {
    const part = d.content?.part
    if (!d.fileId || (part !== 'cfg' && part !== 'cff') || d.content.header !== undefined)
      continue
    let header = null
    try {
      header = parseComtradeHeader(await readHead(mdb, d.fileId, MAX_HEADER_BYTES))
    } catch (e) {
      continue // content missing: the sweep reports it
    }
    d.content.header = header
    await mdb
      .collection(RECORDS)
      .updateOne({ _id: d._id }, { $set: { 'content.header': header } })
  }
}

const escapeRegex = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

function dateOf(v) {
  const d = new Date(v)
  return Number.isNaN(d.getTime()) ? null : d
}

function listQuery(params, rights) {
  const p = params || {}
  const and = [visibleFilter(rights)]
  const str = (v) => (typeof v === 'string' ? v.trim().slice(0, 200) : '')
  if (str(p.status)) and.push({ status: str(p.status) })
  else and.push({ status: { $ne: 'deleted' } })
  if (str(p.group1)) and.push({ group1: str(p.group1) })
  if (str(p.direction)) and.push({ direction: str(p.direction) })
  if (str(p.type)) and.push({ 'content.type': str(p.type) })
  if (Number(p.connectionNumber) > 0)
    and.push({ protocolConnectionNumber: Number(p.connectionNumber) })
  if (Number(p.publishedTo) > 0) and.push({ publishedTo: Number(p.publishedTo) })
  if (p.published === true) and.push({ 'publishedTo.0': { $exists: true } })
  if (str(p.text)) {
    const re = { $regex: escapeRegex(str(p.text)), $options: 'i' }
    and.push({
      $or: [
        { name: re },
        { connectionName: re },
        { sourcePath: re },
        { 'content.header.station': re },
        { 'content.header.recorder': re },
      ],
    })
  }
  const begin = dateOf(p.begin)
  const end = dateOf(p.end)
  if (p.begin && begin) and.push({ createdAt: { $gte: begin } })
  if (p.end && end) and.push({ createdAt: { $lte: end } })
  return { $and: and }
}

async function storageTotal(mdb) {
  const [t] = await mdb
    .collection(RECORDS)
    .aggregate([
      { $match: { fileId: { $ne: null } } },
      { $group: { _id: null, bytes: { $sum: '$size' }, files: { $sum: 1 } } },
    ])
    .toArray()
  return { bytes: t?.bytes || 0, files: t?.files || 0 }
}

// a page of records (the files of a COMTRADE record together), newest first
async function listFiles(mdb, params, rights) {
  const limit = Math.min(Math.max(parseInt(params?.limit, 10) || 100, 1), PAGE_MAX)
  const page = Math.max(parseInt(params?.page, 10) || 1, 1)
  const coll = mdb.collection(RECORDS)
  const [res] = await coll
    .aggregate(
      [
        { $match: listQuery(params, rights) },
        {
          $group: {
            _id: { $ifNull: ['$recordKey', '$_id'] },
            time: { $max: { $ifNull: ['$sourceTime', '$createdAt'] } },
          },
        },
        { $sort: { time: -1, _id: 1 } },
        {
          $facet: {
            page: [{ $skip: (page - 1) * limit }, { $limit: limit }],
            total: [{ $count: 'n' }],
          },
        },
      ],
      { allowDiskUse: true }
    )
    .toArray()
  const keys = (res?.page || []).map((g) => g._id)
  const docs = await coll
    .find({
      $and: [
        listQuery({ status: params?.status }, rights),
        { $or: [{ recordKey: { $in: keys } }, { _id: { $in: keys } }] },
      ],
    })
    .sort({ name: 1, _id: 1 })
    .toArray()
  await addHeaders(mdb, docs)
  const byKey = new Map(keys.map((k) => [String(k), []]))
  for (const d of docs) byKey.get(String(d.recordKey ?? d._id))?.push(d)
  return {
    records: keys.map((k) => ({
      recordKey: String(k),
      parts: byKey.get(String(k)),
    })),
    total: res?.total?.[0]?.n || 0,
  }
}

// a record with its parts, and the requests that concern its device
async function getRecord(mdb, id, rights) {
  const [first] = await visibleRecords(mdb, rights, [id])
  const parts = await mdb
    .collection(RECORDS)
    .find({
      $and: [
        first.recordKey ? { recordKey: first.recordKey } : { _id: first._id },
        visibleFilter(rights),
      ],
    })
    .sort({ name: 1, _id: 1 })
    .toArray()
  await addHeaders(mdb, parts)
  return { recordKey: first.recordKey, parts }
}

// ---------------------------------------------------------------------------
// Content

// reads a stored file completely and returns its size and SHA-256
async function hashStored(mdb, fileId) {
  const hash = crypto.createHash('sha256')
  let size = 0
  await pipeline(
    bucketOf(mdb).openDownloadStream(fileId),
    new Writable({
      write(chunk, enc, cb) {
        hash.update(chunk)
        size += chunk.length
        cb()
      },
    })
  )
  return { size, sha256: hash.digest('hex') }
}

// stores a stream and reads it back: resolves only when the stored copy matches
async function storeStream(mdb, source, name, metadata, maxBytes) {
  const up = bucketOf(mdb).openUploadStream(name, { metadata })
  const hash = crypto.createHash('sha256')
  let size = 0
  const meter = new Transform({
    transform(chunk, enc, cb) {
      size += chunk.length
      if (maxBytes && size > maxBytes) return cb(new FileError('File too large!', 413))
      hash.update(chunk)
      cb(null, chunk)
    },
  })
  try {
    await pipeline(source, meter, up)
    const sha256 = hash.digest('hex')
    const back = await hashStored(mdb, up.id)
    if (back.size !== size || back.sha256 !== sha256)
      throw new FileError('The stored copy does not match the file!', 500)
    await mdb
      .collection(BUCKET + '.files')
      .updateOne({ _id: up.id }, { $set: { 'metadata.sha256': sha256 } })
    return { fileId: up.id, size, sha256 }
  } catch (err) {
    await up.abort().catch(() => {})
    await bucketOf(mdb).delete(up.id).catch(() => {})
    throw err
  }
}

async function verify(mdb, ids, rights) {
  const docs = await visibleRecords(mdb, rights, ids)
  const out = []
  for (const d of docs) {
    if (!d.fileId) continue
    let ok = false
    try {
      const back = await hashStored(mdb, d.fileId)
      ok = back.size === d.size && back.sha256 === d.sha256
    } catch (e) {
      ok = false
    }
    await mdb.collection(RECORDS).updateOne(
      { _id: d._id },
      {
        $set: ok
          ? { verifiedAt: new Date(), error: '' }
          : { verifiedAt: null, error: 'verification failed' },
      }
    )
    out.push({ id: String(d._id), name: d.name, ok })
  }
  return out
}

// removes the stored copy; the catalog entry stays while the source still has
// the file, so that automatic retrieval does not fetch it again
async function removeStored(mdb, doc) {
  if (doc.fileId)
    await bucketOf(mdb)
      .delete(doc.fileId)
      .catch((e) => {
        if (!/not found/i.test(e.message)) throw e
      })
  if (doc.direction === 'retrieved' && !doc.sourceDeletedAt)
    await mdb.collection(RECORDS).updateOne(
      { _id: doc._id },
      {
        $set: {
          status: 'deleted',
          fileId: null,
          publishedTo: [],
          keep: false,
          verifiedAt: null,
          error: '',
        },
      }
    )
  else await mdb.collection(RECORDS).deleteOne({ _id: doc._id })
}

async function deleteFiles(mdb, ids, rights) {
  const docs = await visibleRecords(mdb, rights, ids)
  for (const d of docs) await removeStored(mdb, d)
  return docs.map((d) => ({ id: String(d._id), name: d.name }))
}

async function setKeep(mdb, ids, keep, rights) {
  const docs = await visibleRecords(mdb, rights, ids)
  await mdb
    .collection(RECORDS)
    .updateMany({ _id: { $in: docs.map((d) => d._id) } }, { $set: { keep: !!keep } })
  return docs.map((d) => d.name)
}

// files uploaded in the AdminUI: { name, stream() } each, stored as "imported"
async function importFiles(
  mdb,
  uploads,
  { group1, user, rights, maxBytes, maxTotalBytes }
) {
  const list = rights?.group1List || []
  const station = String(group1 || '').trim().slice(0, 100)
  if (list.length && !list.includes(station))
    throw new FileError('Choose one of your stations!', 403)
  const batch = new ObjectId().toHexString()
  const out = []
  for (const u of uploads) {
    const name = cleanName(u.name)
    // what is left of the total limit; a person may go 10% over, as in the drivers
    let limit = maxBytes
    if (maxTotalBytes) {
      const room = Math.floor(maxTotalBytes * 1.1) - (await storageTotal(mdb)).bytes
      const full = new FileError('The storage limit of transferred files is reached!', 413)
      if (room <= 0 || u.size > room) throw full
      limit = Math.min(limit || room, room)
    }
    const stored = await storeStream(mdb, u.stream(), name, { by: user }, limit)
    const ext = extensionOf(name)
    const stem = RECORD_EXTENSIONS.has(ext) ? name.slice(0, -ext.length) : name
    const _id = new ObjectId()
    await mdb.collection(RECORDS).insertOne({
      _id,
      name,
      direction: 'imported',
      status: 'stored',
      protocolDriver: '',
      protocolConnectionNumber: 0,
      connectionName: '',
      group1: station,
      sourcePath: name,
      sourceTime: null,
      sourceDeletedAt: null,
      size: stored.size,
      sha256: stored.sha256,
      fileId: stored.fileId,
      recordKey: 'i|' + batch + '|' + stem.toLowerCase(),
      content: contentOf(name),
      verifiedAt: new Date(),
      publishedTo: [],
      keep: false,
      createdAt: new Date(),
      createdBy: user,
      error: '',
    })
    out.push({ id: String(_id), name, size: stored.size })
  }
  return out
}

async function releaseQuarantine(mdb, ids, rights) {
  const docs = await visibleRecords(mdb, rights, ids)
  await mdb
    .collection(RECORDS)
    .updateMany(
      { _id: { $in: docs.map((d) => d._id) }, status: 'quarantine' },
      { $set: { status: 'stored' } }
    )
  return docs.map((d) => d.name)
}

// ---------------------------------------------------------------------------
// Download

// the files of a download: ids, or a record (all its parts)
async function downloadSet(mdb, query, rights) {
  let docs
  if (query?.record) {
    docs = (await getRecord(mdb, String(query.record), rights)).parts
  } else {
    const ids = String(query?.ids || query?.id || '')
      .split(',')
      .filter(Boolean)
    docs = await visibleRecords(mdb, rights, ids)
  }
  docs = docs.filter((d) => d.fileId)
  if (!docs.length) throw notFound()
  if (docs.reduce((s, d) => s + (d.size || 0), 0) > MAX_ZIP_BYTES && docs.length > 1)
    throw new FileError('The selection is over 500 MB!', 413)
  return docs
}

// the path of every file inside a zip: station/device/name, never repeated
function zipPaths(docs) {
  const used = new Set()
  return docs.map((d) => {
    const dir = [d.group1 || '_', d.connectionName || d.direction]
      .map((s) => cleanName(String(s).replace(/[/\\]/g, '_')))
      .join('/')
    let p = dir + '/' + cleanName(d.name)
    for (let i = 2; used.has(p.toLowerCase()); i++) p = dir + '/' + i + '/' + cleanName(d.name)
    used.add(p.toLowerCase())
    return p
  })
}

function manifestOf(docs, paths) {
  return docs.map((d, i) => ({
    path: paths[i],
    name: d.name,
    station: d.group1,
    device: d.connectionName,
    protocol: d.protocolDriver,
    direction: d.direction,
    sourcePath: d.sourcePath,
    sourceTime: d.sourceTime,
    storedAt: d.createdAt,
    size: d.size,
    sha256: d.sha256,
  }))
}

// ---------------------------------------------------------------------------
// Connections and requests

async function listConnections(mdb, rights) {
  const list = rights?.group1List || []
  const q = { 'fileTransfer.enabled': true }
  if (list.length) q['fileTransfer.group1'] = { $in: list }
  const conns = await mdb
    .collection(CONNECTIONS)
    .find(q)
    .sort({ protocolConnectionNumber: 1 })
    .toArray()
  return conns.map((c) => ({
    connectionNumber: Number(c.protocolConnectionNumber),
    name: c.name,
    protocolDriver: c.protocolDriver,
    enabled: !!c.enabled,
    server: SERVER_DRIVERS.includes(c.protocolDriver),
    group1: c.fileTransfer.group1 || '',
    directories: c.fileTransfer.directories || [],
    allowDelete: !!c.fileTransfer.allowDelete,
    allowSend: !!c.fileTransfer.allowSend,
    allowUpload: !!c.fileTransfer.allowUpload,
    // written by the driver; not under stats, which drivers replace whole
    capabilities: c.fileTransferState?.capabilities || null,
    isConnected: c.stats?.isConnected ?? null,
  }))
}

// the connection of a request: enabled for files and of the user's stations
async function connectionFor(mdb, connectionNumber, rights) {
  const n = Number(connectionNumber)
  if (!Number.isInteger(n) || n <= 0) throw new FileError('Invalid connection!')
  const conn = await mdb
    .collection(CONNECTIONS)
    .findOne({ protocolConnectionNumber: n, 'fileTransfer.enabled': true })
  const list = rights?.group1List || []
  if (!conn || (list.length && !list.includes(conn.fileTransfer.group1 || '')))
    throw new FileError('Connection not found', 404)
  if (!conn.enabled) throw new FileError('The connection is disabled!')
  return conn
}

// a device path with "/" separators and no ".." (the driver checks it again)
function devicePath(v) {
  if (typeof v !== 'string' || v.length > 1024 || v.includes('\u0000'))
    throw new FileError('Invalid path!')
  const p = v.replace(/\\/g, '/').replace(/\/{2,}/g, '/')
  if (p.split('/').includes('..')) throw new FileError('Invalid path!')
  return p
}

// is the path one of the configured folders or below one of them?
function inDirectories(conn, p) {
  const dirs = conn.fileTransfer.directories || []
  if (!dirs.length) return true
  const strip = (s) => String(s).replace(/\\/g, '/').replace(/^\/+|\/+$/g, '')
  const s = strip(p)
  return dirs.map(strip).some((d) => d === '' || s === d || s.startsWith(d + '/'))
}

function devicePaths(conn, list) {
  if (!Array.isArray(list) || !list.length || list.length > MAX_IDS)
    throw new FileError('Invalid list of files!')
  return list.map((v) => {
    const p = devicePath(v)
    if (!inDirectories(conn, p))
      throw new FileError('The file is outside the folders of the connection!', 403)
    return p
  })
}

async function addRequest(mdb, conn, type, params, user) {
  const coll = mdb.collection(REQUESTS)
  const pending = await coll.countDocuments({ status: 'pending', createdBy: user })
  if (pending >= MAX_PENDING_PER_USER)
    throw new FileError('Too many pending requests, wait for them to be processed!', 429)
  const r = await coll.insertOne({
    type,
    protocolDriver: conn.protocolDriver,
    protocolDriverInstanceNumber: Number(conn.protocolDriverInstanceNumber),
    protocolConnectionNumber: Number(conn.protocolConnectionNumber),
    params,
    status: 'pending',
    progress: null,
    createdBy: user,
    createdAt: new Date(),
    leaseUntil: null,
    node: '',
    result: null,
    error: '',
  })
  return String(r.insertedId)
}

// requests no driver takes expire, and a lost lease is not left "running"
async function housekeepRequests(mdb, now = new Date()) {
  const coll = mdb.collection(REQUESTS)
  const old = new Date(now.getTime() - UNCLAIMED_MS)
  await coll.updateMany(
    {
      status: 'pending',
      createdAt: { $lt: old },
      $or: [{ seenAt: null }, { seenAt: { $lt: old } }],
    },
    {
      $set: {
        status: 'expired',
        finishedAt: now,
        error: 'no driver took the request: it is not running or not connected',
      },
    }
  )
  // what may have changed the device is not repeated
  await coll.updateMany(
    {
      status: 'running',
      leaseUntil: { $lt: now },
      $or: [
        { type: { $in: ['deleteSource', 'send'] } },
        { type: 'retrieve', 'params.deleteSource': true },
      ],
    },
    {
      $set: {
        status: 'unknown',
        finishedAt: now,
        error: 'the driver stopped during the operation: list the folder to check',
      },
    }
  )
  await coll.updateMany(
    { status: 'running', leaseUntil: { $lt: now } },
    { $set: { status: 'pending', leaseUntil: null, seenAt: now } }
  )
}

async function visibleConnectionNumbers(mdb, rights) {
  return (await listConnections(mdb, rights)).map((c) => c.connectionNumber)
}

async function listRequests(mdb, params, rights) {
  await housekeepRequests(mdb)
  const q = {}
  if (rights?.group1List?.length)
    q.protocolConnectionNumber = { $in: await visibleConnectionNumbers(mdb, rights) }
  if (params?.id) q._id = objectId(params.id)
  const limit = Math.min(Math.max(parseInt(params?.limit, 10) || 50, 1), 200)
  return mdb
    .collection(REQUESTS)
    // a listing result can be large: only for the request asked by id
    .find(q, params?.id ? {} : { projection: { 'result.entries': 0 } })
    .sort({ createdAt: -1 })
    .limit(limit)
    .toArray()
}

async function cancelRequest(mdb, id, rights) {
  const coll = mdb.collection(REQUESTS)
  const req = await coll.findOne({ _id: objectId(id) })
  if (
    !req ||
    (rights?.group1List?.length &&
      !(await visibleConnectionNumbers(mdb, rights)).includes(req.protocolConnectionNumber))
  )
    throw new FileError('Request not found', 404)
  const r = await coll.updateOne(
    { _id: req._id, status: 'pending' },
    { $set: { status: 'cancelled', finishedAt: new Date() } }
  )
  if (!r.modifiedCount)
    await coll.updateOne({ _id: req._id, status: 'running' }, { $set: { cancel: true } })
  return req
}

// entries of a listing request marked with what the catalog already has
async function markStored(mdb, request) {
  const entries = request?.result?.entries
  if (!['list', 'test'].includes(request?.type) || !Array.isArray(entries) || !entries.length) return request
  const docs = await mdb
    .collection(RECORDS)
    .find(
      {
        protocolConnectionNumber: request.protocolConnectionNumber,
        direction: 'retrieved',
        sourcePath: { $in: entries.map((e) => e.path) },
      },
      { projection: { sourcePath: 1, size: 1, status: 1, sourceTime: 1, verifiedAt: 1 } }
    )
    .toArray()
  // the same file as for the drivers: the path, the time (both unknown is a
  // match) and the size, unless the device does not tell it and gives a time
  const time = (t) => {
    const ms = t ? new Date(t).getTime() : 0
    return ms > 0 ? ms : 0
  }
  for (const e of entries) {
    const d = docs.find(
      (d) =>
        d.sourcePath === e.path &&
        time(d.sourceTime) === time(e.time) &&
        (d.size === e.size || (e.size < 0 && time(e.time) > 0))
    )
    if (d) e.stored = { status: d.status, verified: !!d.verifiedAt }
  }
  return request
}

async function publish(mdb, ids, connectionNumber, on, rights) {
  const conn = await connectionFor(mdb, connectionNumber, rights)
  if (!SERVER_DRIVERS.includes(conn.protocolDriver))
    throw new FileError('Only server connections publish files!')
  const docs = await visibleRecords(mdb, rights, ids)
  if (on && docs.some((d) => d.status !== 'stored'))
    throw new FileError('Only stored files can be published!')
  const n = Number(conn.protocolConnectionNumber)
  await mdb
    .collection(RECORDS)
    .updateMany(
      { _id: { $in: docs.map((d) => d._id) } },
      on ? { $addToSet: { publishedTo: n } } : { $pull: { publishedTo: n } }
    )
  return { connection: conn.name, files: docs.map((d) => d.name) }
}

module.exports = {
  FileError,
  DEFAULT_MAX_TOTAL_MB,
  SERVER_DRIVERS,
  bucketOf,
  cleanName,
  contentOf,
  visibleFilter,
  visibleRecords,
  storageTotal,
  listFiles,
  getRecord,
  hashStored,
  storeStream,
  verify,
  removeStored,
  deleteFiles,
  setKeep,
  importFiles,
  releaseQuarantine,
  downloadSet,
  zipPaths,
  manifestOf,
  listConnections,
  connectionFor,
  devicePath,
  inDirectories,
  devicePaths,
  addRequest,
  housekeepRequests,
  listRequests,
  cancelRequest,
  markStored,
  publish,
}
