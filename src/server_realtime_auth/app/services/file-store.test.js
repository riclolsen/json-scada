// Run with a disposable MongoDB:
//   JS_TEST_MONGO_URI=mongodb://127.0.0.1:27017/?directConnection=true \
//   node --test app/services/file-store.test.js
'use strict'

const { test, before, after } = require('node:test')
const assert = require('node:assert/strict')
const { Readable } = require('stream')
const { MongoClient, ObjectId } = require('mongodb')
const Setup = require('./file-setup')
const Store = require('./file-store')
const Maintenance = require('./file-maintenance')
const { parseComtradeHeader } = require('./comtrade-header')

const URI = process.env.JS_TEST_MONGO_URI
const opts = { skip: URI ? false : 'JS_TEST_MONGO_URI not set' }
const CFG = [
  'KAW2,F1,1999',
  '2,1A,1D',
  '1,IA,A,,A,0.1,0,0,-32767,32767,200,1,P',
  '1,TRIP,,,0',
  '60',
  '1',
  '960,3',
  '27/12/2026,10:00:00.000000',
  '27/12/2026,10:00:00.001042',
  'ASCII',
  '1',
].join('\r\n')

const all = { group1List: [], sendFiles: true }
const kaw = { group1List: ['KAW2'] }
let client
let mdb

before(async () => {
  if (!URI) return
  client = await MongoClient.connect(URI)
  mdb = client.db('jsft_server_test_' + process.pid)
})
after(async () => {
  if (!client) return
  await mdb.dropDatabase()
  await client.close()
})

const upload = (name, text) => ({ name, stream: () => Readable.from([Buffer.from(text)]) })

test('COMTRADE header', () => {
  const h = parseComtradeHeader(Buffer.from(CFG))
  assert.equal(h.station, 'KAW2')
  assert.equal(h.analogs, 1)
  assert.equal(h.digitals, 1)
  assert.equal(h.samples, 3)
  assert.equal(h.triggerTime, '27/12/2026,10:00:00.001042')
  assert.equal(h.dataType, 'ASCII')
  assert.equal(parseComtradeHeader(Buffer.from('not a record')), null)
})

test('admin gets the file rights only where they are missing', opts, async () => {
  await mdb.collection('roles').insertMany([
    { name: 'admin', isAdmin: true, sendFiles: false },
    { name: 'other', isAdmin: true },
  ])
  await Setup.ensureFileTransfer(mdb)
  await Setup.ensureFileTransfer(mdb)
  const admin = await mdb.collection('roles').findOne({ name: 'admin' })
  assert.equal(admin.retrieveFiles, true)
  assert.equal(admin.deleteFiles, true)
  assert.equal(admin.sendFiles, false)
  assert.equal((await mdb.collection('roles').findOne({ name: 'other' })).retrieveFiles, undefined)
})

test('import, list, verify, stations and delete', opts, async () => {
  await assert.rejects(
    Store.importFiles(mdb, [upload('a.cfg', CFG)], { group1: 'KOR1', user: 'u', rights: kaw }),
    /stations/
  )
  const files = await Store.importFiles(
    mdb,
    [upload('../../REC.cfg', CFG), upload('REC.dat', '1,0,1,0\n')],
    { group1: 'KAW2', user: 'u', rights: kaw }
  )
  assert.equal(files[0].name, 'REC.cfg')
  const list = await Store.listFiles(mdb, {}, kaw)
  assert.equal(list.total, 1)
  assert.equal(list.records[0].parts.length, 2)
  assert.equal(list.records[0].parts[0].content.header.station, 'KAW2')
  assert.equal((await Store.listFiles(mdb, {}, { group1List: ['KOR1'] })).total, 0)
  await assert.rejects(
    Store.getRecord(mdb, files[0].id, { group1List: ['KOR1'] }),
    /not found/
  )
  const ids = files.map((f) => f.id)
  assert.deepEqual((await Store.verify(mdb, ids, kaw)).map((r) => r.ok), [true, true])

  const docs = await Store.downloadSet(mdb, { record: ids[1] }, kaw)
  assert.deepEqual(Store.zipPaths(docs), ['KAW2/imported/REC.cfg', 'KAW2/imported/REC.dat'])

  await assert.rejects(Store.storeStream(mdb, Readable.from([Buffer.alloc(10)]), 'big', {}, 5), /large/)
  assert.equal(await mdb.collection('transferFiles.files').countDocuments(), 2)

  await Store.deleteFiles(mdb, ids, kaw)
  assert.equal(await mdb.collection('fileRecords').countDocuments(), 0)
  assert.equal(await mdb.collection('transferFiles.chunks').countDocuments(), 0)
})

test('a retrieved file keeps its entry, quarantine needs sendFiles', opts, async () => {
  const _id = new ObjectId()
  const stored = await Store.storeStream(mdb, Readable.from([Buffer.from('x')]), 'r.dat', {})
  await mdb.collection('fileRecords').insertOne({
    _id, name: 'r.dat', direction: 'retrieved', status: 'quarantine', group1: 'KAW2',
    protocolConnectionNumber: 1, sourcePath: '/r.dat', sourceTime: new Date(),
    sourceDeletedAt: null, size: 1, sha256: stored.sha256, fileId: stored.fileId,
    createdAt: new Date(), content: { type: 'comtrade', part: 'dat' },
  })
  await assert.rejects(Store.deleteFiles(mdb, [String(_id)], kaw), /not found/)
  await Store.deleteFiles(mdb, [String(_id)], all)
  const d = await mdb.collection('fileRecords').findOne({ _id })
  assert.equal(d.status, 'deleted')
  assert.equal(d.fileId, null)
})

test('requests: paths, limits and housekeeping', opts, async () => {
  await mdb.collection('protocolConnections').insertOne({
    protocolConnectionNumber: 1, protocolDriver: 'IEC61850', protocolDriverInstanceNumber: 1,
    name: 'F1', enabled: true,
    fileTransfer: { enabled: true, group1: 'KAW2', directories: ['/COMTRADE'] },
  })
  const conn = await Store.connectionFor(mdb, 1, kaw)
  await assert.rejects(Store.connectionFor(mdb, 1, { group1List: ['KOR1'] }), /not found/)
  assert.deepEqual(Store.devicePaths(conn, ['\\COMTRADE\\a.cfg']), ['/COMTRADE/a.cfg'])
  assert.throws(() => Store.devicePaths(conn, ['/COMTRADE/../etc/passwd']), /Invalid path/)
  assert.throws(() => Store.devicePaths(conn, ['/etc/passwd']), /outside/)
  assert.throws(() => Store.devicePaths(conn, ['/COMTRADE2/a']), /outside/)

  const later = new Date(Date.now() + 2 * 60 * 1000)
  await Store.addRequest(mdb, conn, 'list', {}, 'u')
  await mdb.collection('fileRequests').insertOne({
    type: 'deleteSource', status: 'running', leaseUntil: new Date(), createdAt: new Date(),
  })
  await mdb.collection('fileRequests').insertOne({
    type: 'retrieve', status: 'running', leaseUntil: new Date(), createdAt: new Date(),
  })
  await Store.housekeepRequests(mdb, later)
  const states = Object.fromEntries(
    (await mdb.collection('fileRequests').find().toArray()).map((r) => [r.type, r.status])
  )
  assert.deepEqual(states, { list: 'expired', deleteSource: 'unknown', retrieve: 'pending' })
})

test('an import stops at the total storage limit', opts, async () => {
  const used = (await Store.storageTotal(mdb)).bytes
  const file = { ...upload('limit.txt', 'x'.repeat(100)), size: 100 }
  const options = { user: 'u', rights: all, maxTotalBytes: used + 50 }
  const before = await mdb.collection('transferFiles.files').countDocuments()
  await assert.rejects(Store.importFiles(mdb, [file], options), /storage limit/)
  // a size not declared does not get past it either
  await assert.rejects(Store.importFiles(mdb, [upload('limit.txt', 'x'.repeat(100))], options), /large/)
  assert.equal(await mdb.collection('transferFiles.files').countDocuments(), before)
  const [stored] = await Store.importFiles(mdb, [file], { ...options, maxTotalBytes: used + 100 })
  await Store.deleteFiles(mdb, [stored.id], all)
})

test('a retrieval that deletes is not repeated after a lost lease', opts, async () => {
  const { insertedId } = await mdb.collection('fileRequests').insertOne({
    type: 'retrieve', params: { deleteSource: true }, status: 'running',
    leaseUntil: new Date(0), createdAt: new Date(),
  })
  await Store.housekeepRequests(mdb)
  assert.equal((await mdb.collection('fileRequests').findOne({ _id: insertedId })).status, 'unknown')
})

test('a listed file is stored only with the same size and time', opts, async () => {
  const time = new Date('2026-12-01T10:00:00Z')
  await mdb.collection('fileRecords').insertOne({
    protocolConnectionNumber: 9, direction: 'retrieved', sourcePath: '/s.dat',
    size: 5, sourceTime: time, status: 'stored', verifiedAt: time,
  })
  const entry = (size, t) => ({ path: '/s.dat', size, time: t })
  const request = {
    type: 'list', protocolConnectionNumber: 9,
    result: {
      entries: [
        entry(5, time),
        entry(5, new Date('2026-12-02T10:00:00Z')),
        entry(6, time),
        entry(-1, time),
        entry(5, undefined),
      ],
    },
  }
  await Store.markStored(mdb, request)
  assert.deepEqual(
    request.result.entries.map((e) => !!e.stored),
    [true, false, false, true, false]
  )
})

test('sweep: one server a day, orphans and retention', opts, async () => {
  const now = new Date()
  assert.equal(await Maintenance.takeLease(mdb, now), true)
  await mdb.collection('systemSettings').createIndex({ key: 1 }, { unique: true })
  assert.equal(await Maintenance.takeLease(mdb, now), false)

  await Store.storeStream(mdb, Readable.from([Buffer.from('orphan')]), 'o', {})
  const kept = await Store.importFiles(mdb, [upload('k.txt', 'k')], { user: 'u', rights: all })
  await Store.setKeep(mdb, [kept[0].id], true, all)
  await Store.importFiles(mdb, [upload('old.txt', 'o')], { user: 'u', rights: all })
  const later = new Date(now.getTime() + 3 * 24 * 60 * 60 * 1000)
  const r = await Maintenance.sweep(mdb, 1, later)
  assert.equal(r.orphans, 1)
  assert.equal(r.expired, 1)
  const names = (await mdb.collection('fileRecords').find({ fileId: { $ne: null } }).toArray()).map((d) => d.name)
  assert.deepEqual(names, ['k.txt'])
})
