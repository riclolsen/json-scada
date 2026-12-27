'use strict'

const { test } = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const path = require('node:path')
const os = require('node:os')
const { BSON } = require('mongodb')
const AdmZip = require('adm-zip')
const { extendArchive, prepareArchive } = require('./project-archive')
const { prepareFiles } = require('./project-files')

function legacy() {
  const zip = new AdmZip()
  for (const name of ['users', 'roles', 'protocolDriverInstances', 'processInstances', 'realtimeData', 'protocolConnections'])
    zip.addFile(name + '.json', Buffer.alloc(0))
  return zip
}

async function fixture(t) {
  const root = await fs.mkdtemp(path.join(os.tmpdir(), 'project-'))
  t.after(() => fs.rm(root, { recursive: true, force: true }))
  const config = process.env.JS_CONFIG_FILE
  process.env.JS_CONFIG_FILE = path.join(root, 'conf', 'json-scada.json')
  t.after(() => {
    if (config === undefined) delete process.env.JS_CONFIG_FILE
    else process.env.JS_CONFIG_FILE = config
  })
  const rows = {}
  const db = {
    collection(name) {
      return {
        find() { return { sort() { return this }, async toArray() { return rows[name] || [] } } },
        async findOne({ key }) { return rows[name]?.find(d => d.key === key) },
        async deleteMany() { rows[name] = [] },
        async insertMany(docs) { rows[name].push(...docs) },
        async updateMany({ _id }, { $set }) {
          for (const d of rows[name]) if (_id.$in.some(id => Number(id) === d._id)) Object.assign(d, $set)
        },
        async bulkWrite(ops) {
          for (const { replaceOne: { filter, replacement } } of ops)
            rows[name] = [...rows[name].filter(d => String(d._id) !== String(filter._id)), replacement]
        },
        async replaceOne({ key }, doc) {
          rows[name] = [...(rows[name] || []).filter(d => d.key !== key), doc]
        },
      }
    },
  }
  return { db, root, rows, options: { equipment: false, grafana: false } }
}

test('legacy archives leave newer components alone and require all six files', async () => {
  const zip = legacy()
  await (await prepareArchive(zip, {}))()
  zip.deleteFile('roles.json')
  await assert.rejects(prepareArchive(zip, {}), /roles.json/)
})

test('extended archive round trips PLC files and versions, CIM BSON, settings and app assets', async t => {
  const ctx = await fixture(t)
  const { root, rows } = ctx
  const zip = legacy()
  const put = async (name, text) => {
    const file = path.join(root, name)
    await fs.mkdir(path.dirname(file), { recursive: true })
    await fs.writeFile(file, text)
  }
  const connection = { _id: 1, protocolDriver: 'IEC61131', projectSource: 'file', projectName: 'pump', projectDir: 'site' }
  zip.updateFile('protocolConnections.json', Buffer.from(JSON.stringify(connection)))
  await put('conf/site/project.json', JSON.stringify({ sources: [{ name: 'main.st' }] }))
  await put('conf/site/main.st', 'PROGRAM pump END_PROGRAM')
  await put('svg/assets/style.css', 'svg {}')
  await put('src/custom-developments/example/dist/index.html', 'demo')
  await put('src/custom-developments/example/src/app.js', 'demo')
  await put('src/custom-developments/example/node_modules/foo/index.js', 'excluded')
  await put('src/custom-developments/example/.env', 'excluded')
  const id = new BSON.ObjectId()
  rows.iec61131Projects = [{ _id: 'p', deployed: { version: 2 } }]
  rows.iec61131ProjectHistory = [{ _id: 'h', projectName: 'p', version: 2 }]
  rows.cimModels = [{ _id: 'm', sourceArtifactId: id }]
  rows['cimArtifacts.files'] = [{ _id: id, length: 3 }]
  rows['cimArtifacts.chunks'] = [{ _id: 'part', files_id: id, n: 0, data: new BSON.Binary(Buffer.from('abc')) }]
  rows.systemSettings = [{ _id: 1, key: 'global', histRetentionDays: 8 },
    { _id: 2, key: 'ldap', bindDN: 'svc', bindCredentials: 'excluded', enabled: true },
    { _id: 3, key: 'mcpServer', adminPassword: 'excluded' }]
  await extendArchive(zip, ctx)
  const saved = new AdmZip(zip.toBuffer())
  assert.equal(saved.getEntry('project/models.json'), null)
  assert.equal(saved.getEntry('project/grafana.json'), null)
  assert(!saved.getEntries().some(e => e.entryName.includes('node_modules') || e.entryName.includes('.env')))
  assert(!saved.readAsText('project/mongodb/systemSettings.json').includes('excluded'))
  for (const k of Object.keys(rows)) delete rows[k]
  await fs.rm(path.join(root, 'src/custom-developments'), { recursive: true })
  await fs.unlink(path.join(root, 'svg/assets/style.css'))
  const restore = await prepareArchive(saved, ctx)
  assert.deepEqual(rows, {})
  await restore()
  assert.equal(String(rows.cimModels[0].sourceArtifactId), String(id))
  assert.equal(rows['cimArtifacts.chunks'][0].data.buffer.toString(), 'abc')
  assert.equal(Number(rows.iec61131Projects[0].deployed.version), 2)
  assert.equal(rows.iec61131ProjectHistory[0].projectName, 'p')
  assert.equal(Number(rows.systemSettings[0].histRetentionDays), 8)
  assert.equal(rows.systemSettings[1].enabled, false)
  assert.equal(await fs.readFile(path.join(root, 'conf/iec61131/pump/main.st'), 'utf8'), 'PROGRAM pump END_PROGRAM')
  assert.equal(await fs.readFile(path.join(root, 'svg/assets/style.css'), 'utf8'), 'svg {}')
  assert.equal(await fs.readFile(path.join(root, 'src/custom-developments/example/dist/index.html'), 'utf8'), 'demo')
  saved.deleteFile('project/mongodb/cimModels.json')
  await assert.rejects(prepareArchive(saved, ctx), /checksum/)
})

test('alarm policies, suppressed points and decisions on findings are restored', async t => {
  const ctx = await fixture(t)
  const { rows } = ctx
  const entry = (_id, minutes, setAlarmDisabled = true) =>
    ({ _id, setAlarmDisabled, until: new Date(Date.now() + minutes * 60000) })
  rows.alarmPolicies = [{ _id: 'settings', protectedTags: ['A'] }, { _id: new BSON.ObjectId(), name: 'p' }]
  rows.pointSuppressions = [entry(1, 60), entry(2, -60), entry(3, -60, false)]
  rows.sensorFindings = [{ _id: 'noise|A', status: 'accepted', note: 'known' }]
  const zip = legacy()
  // 4 was released while the tags were being exported
  await extendArchive(zip, { ...ctx, suppressed: [entry(1, 60), entry(4, 60)] })
  const saved = new AdmZip(zip.toBuffer())
  rows.realtimeData = [1, 2, 3, 4].map(_id => ({ _id, alarmDisabled: true }))
  rows.alarmPolicies = [{ _id: 'other' }]
  rows.pointSuppressions = [entry(9, 60)]
  rows.sensorFindings = []
  await (await prepareArchive(saved, ctx))()
  assert.deepEqual(rows.alarmPolicies.map(p => p.name || p._id), ['settings', 'p'])
  assert.deepEqual(rows.pointSuppressions.map(e => Number(e._id)), [1, 4])
  assert(rows.pointSuppressions[0].until instanceof Date)
  // the ended entry enables the alarms again, except those that an operator disabled
  assert.deepEqual(rows.realtimeData.map(p => p.alarmDisabled), [true, false, true, true])
  assert.equal(rows.sensorFindings[0].note, 'known')
})

test('projects saved without the alarm collections leave them alone', async t => {
  const ctx = await fixture(t)
  const zip = legacy()
  await extendArchive(zip, ctx)
  const manifest = JSON.parse(zip.readAsText('project/manifest.json'))
  for (const name of ['alarmPolicies', 'pointSuppressions', 'sensorFindings']) {
    zip.deleteFile('project/mongodb/' + name + '.json')
    delete manifest.sha256['project/mongodb/' + name + '.json']
    ctx.rows[name] = [{ _id: 1 }]
  }
  zip.updateFile('project/manifest.json', Buffer.from(JSON.stringify(manifest)))
  await (await prepareArchive(zip, ctx))()
  for (const name of ['alarmPolicies', 'pointSuppressions', 'sensorFindings'])
    assert.deepEqual(ctx.rows[name], [{ _id: 1 }])
})

test('reject missing CIM source packages, executable display files and linked targets', async t => {
  const { root, ...ctx } = await fixture(t)
  ctx.rows.cimModels = [{ _id: 'm', sourceArtifactId: new BSON.ObjectId() }]
  await assert.rejects(extendArchive(legacy(), { root, ...ctx }), /Missing CIM/)
  const zip = legacy()
  zip.addFile('project/displays/bad.php', Buffer.from('bad'))
  await assert.rejects(prepareFiles(zip, root, []), /Invalid project asset/)
  if (process.platform === 'win32') return
  await fs.mkdir(path.join(root, 'svg'))
  await fs.symlink(root, path.join(root, 'svg', 'link'))
  const linked = legacy()
  linked.addFile('project/displays/link/image.png', Buffer.from('bad'))
  await assert.rejects(prepareFiles(linked, root, []), /Invalid project directory/)
})
