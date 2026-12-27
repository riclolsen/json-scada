/*
 * File transfer API (/Invoke/auth/files/*): the catalog of files retrieved by
 * the drivers, downloads and exports, and the requests the drivers execute.
 * Rights are checked in auth.routes.js; req.rights holds the fresh rights of
 * the user, whose group1List limits every answer. Every change and download is
 * logged as a user action.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 */

'use strict'

const fs = require('fs')
const yazl = require('yazl')
const Log = require('../../simple-logger')
const db = require('../models')
const UserActionsQueue = require('../../userActionsQueue')
const Store = require('../services/file-store')
const SystemSettings = require('../services/system-settings')

const MAX_UPLOAD_BYTES = 100 * 1024 * 1024

const mdb = () => db.mongoose.connection.db
const user = (req) => req.token?.username || ''

function audit(req, action, properties) {
  UserActionsQueue.enqueue({
    username: user(req),
    properties,
    action: 'files:' + action,
    timeTag: new Date(),
  })
}

// wraps a handler: its result is the answer; unexpected errors only in the log
const handle = (fn) => async (req, res) => {
  try {
    if (!mdb()) return res.status(503).send({ error: 'Database disconnected!' })
    const out = await fn(req, res)
    if (out !== undefined) res.status(200).send({ error: false, ...out })
  } catch (err) {
    if (err instanceof Store.FileError)
      return res.status(err.status).send({ error: err.message })
    Log.log('files ' + req.path + ': ' + (err.stack || err))
    if (res.headersSent) return res.destroy()
    res.status(500).send({ error: 'File request failed, see the server log.' })
  }
}

const settingsOf = async () => {
  const s = await SystemSettings.getSettings()
  return {
    filesRetentionDays: s.filesRetentionDays,
    filesMaxTotalMB: s.filesMaxTotalMB,
  }
}

exports.listFiles = handle(async (req) => {
  const out = await Store.listFiles(mdb(), req.body, req.rights)
  const settings = await settingsOf()
  const total = await Store.storageTotal(mdb())
  return {
    ...out,
    storage: {
      ...total,
      maxBytes: settings.filesMaxTotalMB * 1024 * 1024,
    },
  }
})

exports.getRecord = handle(async (req) =>
  Store.getRecord(mdb(), req.body?.id, req.rights)
)

// GET ?id= (one file), ?ids=a,b (zip) or ?record=<id of a part> (zip)
exports.download = handle(async (req, res) => {
  const docs = await Store.downloadSet(mdb(), req.query, req.rights)
  const single = docs.length === 1 && !req.query?.record
  const name = single
    ? Store.cleanName(docs[0].name)
    : Store.cleanName(
        (req.query?.record ? docs[0].name.replace(/\.[^.]*$/, '') : 'files') + '.zip'
      )
  audit(req, docs.length > 1 ? 'export' : 'download', {
    files: docs.map((d) => ({ name: d.name, sha256: d.sha256 })),
  })
  res.type('application/octet-stream')
  res.setHeader(
    'Content-Disposition',
    'attachment; filename="' +
      name.replace(/[^\x20-\x7e]|["\\]/g, '_') +
      '"; filename*=UTF-8\'\'' +
      encodeURIComponent(name)
  )
  res.setHeader('X-Content-Type-Options', 'nosniff')
  res.setHeader('Cache-Control', 'no-store')
  const bucket = Store.bucketOf(mdb())
  const fail = (e) => {
    Log.log('files download: ' + e.message)
    res.destroy()
  }
  if (single) {
    res.setHeader('Content-Length', docs[0].size)
    bucket.openDownloadStream(docs[0].fileId).on('error', fail).pipe(res)
    return
  }
  const zip = new yazl.ZipFile()
  const paths = Store.zipPaths(docs)
  zip.on('error', fail)
  zip.outputStream.pipe(res)
  docs.forEach((d, i) =>
    zip.addReadStreamLazy(paths[i], {}, (cb) => {
      const stream = bucket.openDownloadStream(d.fileId)
      stream.on('error', fail)
      cb(null, stream)
    })
  )
  zip.addBuffer(
    Buffer.from(JSON.stringify(Store.manifestOf(docs, paths), null, 2)),
    'manifest.json'
  )
  zip.end()
})

exports.verify = handle(async (req) => {
  const results = await Store.verify(mdb(), req.body?.ids, req.rights)
  audit(req, 'verify', { results })
  return { results }
})

exports.setKeep = handle(async (req) => {
  const files = await Store.setKeep(mdb(), req.body?.ids, req.body?.keep === true, req.rights)
  audit(req, 'keep', { keep: req.body?.keep === true, files })
  return {}
})

// with the user's current rights: what the page offers (the cookie of a session
// signed in before a role change is older)
exports.listConnections = handle(async (req) => ({
  connections: await Store.listConnections(mdb(), req.rights),
  rights: {
    isAdmin: !!req.rights.isAdmin,
    retrieveFiles: !!req.rights.retrieveFiles,
    deleteFiles: !!req.rights.deleteFiles,
    sendFiles: !!req.rights.sendFiles,
  },
}))

exports.listRequests = handle(async (req) => {
  const requests = await Store.listRequests(mdb(), req.body, req.rights)
  if (req.body?.id && requests.length) await Store.markStored(mdb(), requests[0])
  return { requests }
})

exports.requestList = handle(async (req) => {
  const conn = await Store.connectionFor(mdb(), req.body?.connectionNumber, req.rights)
  let path = Store.devicePath(req.body?.path || '')
  if (!path) path = conn.fileTransfer.directories?.[0] || ''
  if (!Store.inDirectories(conn, path))
    throw new Store.FileError('The folder is not one of the connection!', 403)
  const requestId = await Store.addRequest(mdb(), conn, 'list', { path }, user(req))
  return { requestId }
})

exports.requestTest = handle(async (req) => {
  const conn = await Store.connectionFor(mdb(), req.body?.connectionNumber, req.rights)
  const requestId = await Store.addRequest(mdb(), conn, 'test', {}, user(req))
  return { requestId }
})

exports.requestRetrieve = handle(async (req) => {
  const conn = await Store.connectionFor(mdb(), req.body?.connectionNumber, req.rights)
  const paths = Store.devicePaths(conn, req.body?.paths)
  const deleteSource = req.body?.deleteSource === true
  if (deleteSource && !(req.rights.deleteFiles && conn.fileTransfer.allowDelete))
    throw new Store.FileError('Deleting on the device is not allowed!', 403)
  const params = { paths, deleteSource }
  const requestId = await Store.addRequest(mdb(), conn, 'retrieve', params, user(req))
  audit(req, 'retrieve', { connection: conn.name, ...params })
  return { requestId }
})

exports.cancelRequest = handle(async (req) => {
  const r = await Store.cancelRequest(mdb(), req.body?.id, req.rights)
  audit(req, 'cancel', { type: r.type, params: r.params })
  return {}
})

exports.deleteFiles = handle(async (req) => {
  const files = await Store.deleteFiles(mdb(), req.body?.ids, req.rights)
  audit(req, 'deleteStored', { files })
  return { files }
})

exports.requestDeleteSource = handle(async (req) => {
  const conn = await Store.connectionFor(mdb(), req.body?.connectionNumber, req.rights)
  if (!conn.fileTransfer.allowDelete)
    throw new Store.FileError('Deleting on this device is not allowed!', 403)
  const paths = Store.devicePaths(conn, req.body?.paths)
  const requestId = await Store.addRequest(mdb(), conn, 'deleteSource', { paths }, user(req))
  audit(req, 'deleteSource', { connection: conn.name, paths })
  return { requestId }
})

exports.requestSend = handle(async (req) => {
  const conn = await Store.connectionFor(mdb(), req.body?.connectionNumber, req.rights)
  if (!conn.fileTransfer.allowSend)
    throw new Store.FileError('Sending to this device is not allowed!', 403)
  const docs = await Store.visibleRecords(mdb(), req.rights, req.body?.ids)
  if (docs.some((d) => d.status !== 'stored' || !d.fileId))
    throw new Store.FileError('Only stored files can be sent!')
  const dir = Store.devicePath(req.body?.directory || '')
  const files = docs.map((d) => ({
    recordId: String(d._id),
    path: (dir ? dir.replace(/\/+$/, '') + '/' : '') + Store.cleanName(d.name),
  }))
  Store.devicePaths(conn, files.map((f) => f.path))
  const requestId = await Store.addRequest(mdb(), conn, 'send', { files }, user(req))
  audit(req, 'send', { connection: conn.name, files })
  return { requestId }
})

// multipart: files (one or more), group1
exports.upload = handle(async (req) => {
  const uploads = [req.files?.files || []].flat()
  if (!uploads.length) throw new Store.FileError('No file uploaded!')
  if (uploads.some((u) => u.truncated))
    throw new Store.FileError('File too large!', 413)
  const { filesMaxTotalMB } = await settingsOf()
  const files = await Store.importFiles(
    mdb(),
    uploads.map((u) => ({
      name: u.name,
      size: u.size,
      stream: () => fs.createReadStream(u.tempFilePath),
    })),
    {
      group1: req.body?.group1,
      user: user(req),
      rights: req.rights,
      maxBytes: MAX_UPLOAD_BYTES,
      maxTotalBytes: (filesMaxTotalMB || Store.DEFAULT_MAX_TOTAL_MB) * 1024 * 1024,
    }
  )
  audit(req, 'upload', { files })
  return { files }
})

const publication = (on) =>
  handle(async (req) => {
    const out = await Store.publish(
      mdb(),
      req.body?.ids,
      req.body?.connectionNumber,
      on,
      req.rights
    )
    audit(req, on ? 'publish' : 'unpublish', out)
    return {}
  })
exports.publish = publication(true)
exports.unpublish = publication(false)

exports.releaseQuarantine = handle(async (req) => {
  const files = await Store.releaseQuarantine(mdb(), req.body?.ids, req.rights)
  audit(req, 'release', { files })
  return {}
})

exports.getSettings = handle(async () => ({ settings: await settingsOf() }))

exports.saveSettings = handle(async (req) => {
  await SystemSettings.updateSettings({
    filesRetentionDays: req.body?.filesRetentionDays,
    filesMaxTotalMB: req.body?.filesMaxTotalMB,
  })
  const settings = await settingsOf()
  audit(req, 'saveSettings', settings)
  return { settings }
})
