'use strict'

const { BSON } = require('mongodb')
const { createHash } = require('node:crypto')
const { exportFiles, prepareFiles } = require('./project-files')
const { exportModels, prepareModels } = require('./project-models')
const { exportGrafana, prepareGrafana } = require('./project-grafana')

const CORE = ['roles', 'users', 'processInstances', 'protocolDriverInstances', 'protocolConnections', 'realtimeData']
const EXTRA = ['iec61131ProjectHistory', 'iec61131Projects', 'cimMeasurementBindings',
  'cimContingencyLists', 'cimModels', 'systemSettings']
// Alarm analytics (src/alarm-analytics), absent from projects saved before 0.81.
// Of the sensor findings only what a person decided: the service finds the rest.
const ALARMS = {
  alarmPolicies: {},
  pointSuppressions: {},
  sensorFindings: { status: { $in: ['accepted', 'ignored'] } },
}
const FILES = 'cimArtifacts.files'
const CHUNKS = 'cimArtifacts.chunks'
const SETTINGS = ['global', 'ldap', 'mcpServer']
const MANIFEST = 'project/manifest.json'
const FORMAT = 'json-scada-project/2'
const mongoPath = name => 'project/mongodb/' + name + '.json'
const coreEntry = name => CORE.some(c => name === c + '.json') ||
  name === 'screen_list.js' || /^[^/\\:]+\.svg$/.test(name)

function connections(zip) {
  return zip.readAsText('protocolConnections.json').split(/\r?\n/).filter(s => s.trim()).map(s => JSON.parse(s))
}

function portableSettings(doc) {
  if (!SETTINGS.includes(doc.key)) throw new Error('Unexpected project settings')
  const { bindCredentials, adminPassword, ...settings } = doc
  return settings
}

function artifactIds(models) {
  return [...new Set(models.map(m => m.sourceArtifactId).filter(Boolean).map(String))]
    .map(id => new BSON.ObjectId(id))
}

function verifyArtifacts(data) {
  const ids = new Set(artifactIds(data.cimModels).map(String))
  const chunks = new Map()
  for (const chunk of data[CHUNKS]) {
    const id = String(chunk.files_id)
    if (!ids.has(id)) throw new Error('Unexpected CIM package chunk')
    if (!chunks.has(id)) chunks.set(id, [])
    chunks.get(id).push(chunk)
  }
  for (const file of data[FILES]) {
    const id = String(file._id)
    const parts = chunks.get(id) || []
    let length = 0
    for (const [index, part] of parts.entries()) {
      if (Number(part.n) !== index || !(part.data instanceof BSON.Binary))
        throw new Error('Invalid CIM package chunk')
      length += part.data.length()
    }
    if (!(file._id instanceof BSON.ObjectId) || !ids.delete(id) || length !== Number(file.length)) throw new Error('Invalid CIM source package')
  }
  if (ids.size) throw new Error('Missing CIM source package')
}

function readSuppressions(db) {
  return db.collection('pointSuppressions').find({}, { promoteValues: false }).toArray()
}

async function exportMongo(zip, db, suppressed) {
  const data = {}
  for (const [name, filter] of Object.entries(ALARMS))
    data[name] = await db.collection(name).find(filter, { promoteValues: false }).toArray()
  // An entry released since the tags were exported is still needed: the exported
  // tag has its alarms disabled, and only the entry enables them again.
  const present = new Set(data.pointSuppressions.map(e => String(e._id)))
  data.pointSuppressions.push(...suppressed.filter(e => !present.has(String(e._id))))
  for (const name of EXTRA) {
    const filter = name === 'systemSettings' ? { key: { $in: SETTINGS } } : {}
    data[name] = await db.collection(name).find(filter, { promoteValues: false }).toArray()
  }
  data.systemSettings = data.systemSettings.map(portableSettings)
  const ids = { $in: artifactIds(data.cimModels) }
  data[FILES] = await db.collection(FILES).find({ _id: ids }, { promoteValues: false }).toArray()
  data[CHUNKS] = await db.collection(CHUNKS).find({ files_id: ids }, { promoteValues: false })
    .sort({ files_id: 1, n: 1 }).toArray()
  verifyArtifacts(data)
  for (const [name, docs] of Object.entries(data))
    zip.addFile(mongoPath(name), Buffer.from(BSON.EJSON.stringify(docs, { relaxed: false })))
}

async function restoreAlarms(db, data) {
  const now = new Date()
  for (const name of Object.keys(ALARMS)) {
    if (!data[name]) continue
    let docs = data[name]
    if (name === 'pointSuppressions') {
      // Ended since the export: enable the alarms here, as the service that
      // would do it may not run on this system.
      const ended = docs.filter(e => e.until <= now)
      docs = docs.filter(e => !ended.includes(e))
      const ids = ended.filter(e => e.setAlarmDisabled).map(e => e._id)
      if (ids.length)
        await db.collection('realtimeData').updateMany({ _id: { $in: ids } }, { $set: { alarmDisabled: false } })
    }
    const coll = db.collection(name)
    await coll.deleteMany({})
    // upsert: the running service can write the same documents meanwhile
    if (docs.length)
      await coll.bulkWrite(docs.map(d => ({ replaceOne: { filter: { _id: d._id }, replacement: d, upsert: true } })))
  }
}

function prepareMongo(zip, db) {
  const data = {}
  const alarms = Object.keys(ALARMS).filter(name => zip.getEntry(mongoPath(name)))
  for (const name of [...EXTRA, FILES, CHUNKS, ...alarms]) {
    const docs = BSON.EJSON.parse(zip.readAsText(mongoPath(name)), { relaxed: false })
    if (!Array.isArray(docs) || docs.some(d => !d || d._id == null))
      throw new Error('Invalid project collection: ' + name)
    data[name] = docs
  }
  data.systemSettings = data.systemSettings.map(portableSettings)
  verifyArtifacts(data)
  return async () => {
    // First: the imported tags already have the alarms of shelved points disabled.
    await restoreAlarms(db, data)
    // Keep study outputs, pending requests and unrelated GridFS files intact.
    const ids = { $in: artifactIds(data.cimModels) }
    for (const name of [CHUNKS, FILES, ...EXTRA]) {
      const coll = db.collection(name)
      if (name === 'systemSettings') {
        for (const { _id, ...doc } of data[name]) {
          const prior = await coll.findOne({ key: doc.key })
          if (doc.key === 'ldap' && !doc.useStartupPassword && doc.bindDN) {
            if (prior && prior.url === doc.url && prior.bindDN === doc.bindDN && prior.rejectUnauthorized === doc.rejectUnauthorized)
              doc.bindCredentials = prior.bindCredentials
            if (!doc.bindCredentials) doc.enabled = false
          }
          if (doc.key === 'mcpServer' && prior?.adminUrl === doc.adminUrl && prior?.adminUsername === doc.adminUsername && prior?.adminPassword)
            doc.adminPassword = prior.adminPassword
          await coll.replaceOne({ key: doc.key }, doc, { upsert: true })
        }
        continue
      }
      const filter = name === CHUNKS ? { files_id: ids } : name === FILES ? { _id: ids } : {}
      await coll.deleteMany(filter)
      if (data[name].length) await coll.insertMany(data[name])
    }
  }
}

function digest(entry) {
  return createHash('sha256').update(entry.getData()).digest('hex')
}

function inventory(zip) {
  return Object.fromEntries(zip.getEntries().filter(e => !e.isDirectory && e.entryName !== MANIFEST)
    .map(e => [e.entryName, digest(e)]))
}

function requireCore(zip) {
  for (const name of CORE)
    if (!zip.getEntry(name + '.json')) throw new Error('Missing project file: ' + name + '.json')
}

// suppressed: readSuppressions() from before the tags were exported
async function extendArchive(zip, { db, root, getPool, suppressed = [], options = {} }) {
  requireCore(zip)
  await exportMongo(zip, db, suppressed)
  await exportFiles(zip, root, connections(zip))
  await prepareFiles(zip, root, connections(zip))
  for (const [key, file, read] of [
    ['equipment', 'models', () => exportModels(getPool())],
    ['grafana', 'grafana', exportGrafana],
  ]) {
    if (options[key] === false) continue
    try {
      zip.addFile('project/' + file + '.json', Buffer.from(JSON.stringify(await read())))
    } catch (err) {
      throw new Error('Cannot export ' + file + ': ' + (err.cause?.message || err.message))
    }
  }
  const manifest = { format: FORMAT, createdAt: new Date().toISOString(), sha256: inventory(zip) }
  zip.addFile(MANIFEST, Buffer.from(JSON.stringify(manifest, null, 2)))
}

async function prepareArchive(zip, { db, root, getPool, equipment = true, grafana = true }) {
  requireCore(zip)
  if (!zip.getEntry(MANIFEST)) {
    if (zip.getEntries().some(e => e.entryName.startsWith('project/')))
      throw new Error('Missing project manifest')
    return async () => {}
  }
  const { format, sha256 } = JSON.parse(zip.readAsText(MANIFEST))
  if (format !== FORMAT) throw new Error('Unsupported project format')
  const actual = inventory(zip)
  if (Object.keys(actual).length !== Object.keys(sha256).length ||
      Object.keys(actual).some(name => sha256[name] !== actual[name]))
    throw new Error('Project file checksum mismatch')
  for (const name of CORE) {
    for (const line of zip.readAsText(name + '.json').split(/\r?\n/)) {
      if (line.trim() && JSON.parse(line)?._id == null)
        throw new Error('Invalid record in ' + name + '.json')
    }
  }
  const mongo = prepareMongo(zip, db)
  const files = await prepareFiles(zip, root, connections(zip))
  const models = equipment && zip.getEntry('project/models.json') &&
    await prepareModels(getPool(), JSON.parse(zip.readAsText('project/models.json')))
  const dashboards = grafana && zip.getEntry('project/grafana.json') &&
    await prepareGrafana(JSON.parse(zip.readAsText('project/grafana.json')))
  return async () => {
    await mongo()
    if (models) await models()
    await files()
    if (dashboards) await dashboards()
  }
}

module.exports = { extendArchive, prepareArchive, coreEntry, readSuppressions }
