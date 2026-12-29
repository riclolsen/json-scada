// Unit tests of the TELEGRAF driver tools. Run after `npm run build`: npm test
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { test } from 'node:test'
import { telegrafFindings, telegrafInputs, telegrafRevisions, telegrafSettled } from '../dist/jsonscada/telegraf.js'
import { registerTelegrafTools } from '../dist/tools/telegraf.js'
import { loadDriverSkillFiles } from '../dist/driver-configuration-skills.js'

const catalog = JSON.parse(await readFile(new URL('../../telegraf-go/internal/catalog/catalog.json', import.meta.url)))
const managed = { mode: 'managed', version: 1, input: { plugin: 'mem', intervalMs: 10000 }, mapping: { namespace: 'N' } }

function toolsWith(answers) {
  const tools = {}
  const calls = []
  const api = {
    call: async (endpoint, body) => {
      calls.push([endpoint, body])
      const a = answers[endpoint]
      return structuredClone(typeof a === 'function' ? a(body) : a)
    },
  }
  registerTelegrafTools({ registerTool: (name, _, run) => (tools[name] = run) }, api)
  return { tools, calls }
}
const textOf = (r) => r.content[0].text

test('findings tell what keeps a connection from collecting', () => {
  const instance = { configSavedRevision: 4, configRequestedRevision: 3 }
  const conn = { enabled: true, autoCreateTags: true, options: JSON.stringify(managed), stats: { configAppliedRevision: 3 } }
  assert.deepEqual(telegrafRevisions(instance), { saved: 4, requested: 3, unrequestedChanges: true })
  assert.match(telegrafFindings(instance, conn, true).join(), /telegraf_apply_configuration/)
  instance.configRequestedRevision = 4
  assert.equal(telegrafSettled(instance, conn), false)
  assert.match(telegrafFindings(instance, conn, true).join(), /not in force yet/)
  conn.stats.configAppliedRevision = 4
  assert.deepEqual(telegrafFindings(instance, conn, true), [])
  conn.stats.configError = conn.stats.lastError = 'bad namespace'
  assert.deepEqual(telegrafFindings(instance, conn, true), ['Configuration not applied: bad namespace'])
  const external = { enabled: true, autoCreateTags: false, options: '{"mode":"external"}', username: 'u', password: '', stats: null }
  assert.match(telegrafFindings({}, external, true).join(), /route .* closed.*autoCreateTags is off/)
  assert.deepEqual(telegrafFindings({}, { ...external, options: '{"mode":"output"}' }, true), [])
})

test('the catalog is listed without the field lists', () => {
  const list = telegrafInputs(catalog.profiles)
  assert.ok(list.every((p) => p.plugin && p.settings && p.fields === undefined))
  assert.ok(JSON.stringify(list).length < 8000)
  assert.equal(telegrafInputs(catalog.profiles, 'mem').fields.used_percent.unit, '%')
  assert.equal(telegrafInputs(catalog.profiles, 'nope'), undefined)
})

test('the plugins are asked of the driver instance', async () => {
  const { tools, calls } = toolsWith({ telegrafPlugins: { error: false, version: '1.41.0', plugins: ['modbus'], refused: 3 } })
  const r = await tools.telegraf_list_plugins({ kind: 'inputs', protocolDriverInstanceNumber: 2 })
  assert.deepEqual(JSON.parse(textOf(r)), { version: '1.41.0', plugins: ['modbus'], refused: 3 })
  assert.deepEqual(calls, [['telegrafPlugins', { kind: 'inputs', plugin: undefined, protocolDriverInstanceNumber: 2 }]])
})

test('a draft keeps the identity and revision of the stored connection', async () => {
  const stored = { _id: 'x', protocolDriver: 'TELEGRAF', protocolDriverInstanceNumber: 2, protocolConnectionNumber: 7, configRevision: 5, stats: {}, options: '' }
  const { tools, calls } = toolsWith({ listProtocolConnections: [stored], validateTelegrafConnection: { errors: [], warnings: [] } })
  const r = await tools.telegraf_check_connection({ protocolConnectionNumber: 7, settings: { options: managed, configRevision: 1, _id: 'y' } })
  assert.equal(JSON.parse(textOf(r)).valid, true)
  const { connection } = calls.at(-1)[1]
  assert.deepEqual(JSON.parse(connection.options), managed)
  assert.deepEqual([connection._id, connection.configRevision, connection.protocolDriverInstanceNumber, connection.stats], ['x', 5, 2, undefined])
})

test('a preview returns its result and frees the instance when it is given up', async () => {
  let status = 'running'
  const answers = {
    getProtocolConnectionModel: { protocolConnection: { _id: 'n', protocolConnectionNumber: 9 } },
    previewTelegrafConnection: { id: 'job' },
    getTelegrafPreview: () => ({ status, message: 'device silent', result: { rows: [] } }),
    cancelTelegrafPreview: {},
  }
  const run = (waitSeconds) => {
    const { tools, calls } = toolsWith(answers)
    return tools.telegraf_preview_connection({ settings: { options: managed }, waitSeconds }).then((r) => [r, calls.map((c) => c[0])])
  }
  let [r, calls] = await run(1)
  assert.ok(r.isError && calls.includes('cancelTelegrafPreview'))
  status = 'done'
  ;[r, calls] = await run(5)
  assert.deepEqual(JSON.parse(textOf(r)), { rows: [] })
  assert.ok(!calls.includes('cancelTelegrafPreview'))
  status = 'failed'
  ;[r] = await run(5)
  assert.ok(r.isError && /device silent/.test(textOf(r)))
})

test('apply reports each enabled connection of the instance', async () => {
  const instance = { protocolDriver: 'TELEGRAF', protocolDriverInstanceNumber: 1, configSavedRevision: 2, configRequestedRevision: 1 }
  const conn = (n, extra) => ({ protocolDriver: 'TELEGRAF', protocolDriverInstanceNumber: 1, protocolConnectionNumber: n, enabled: true, autoCreateTags: true, options: JSON.stringify(managed), stats: { configAppliedRevision: 2 }, ...extra })
  const { tools } = toolsWith({
    listProtocolDriverInstances: () => [instance],
    applyProtocolDriverInstance: () => ((instance.configRequestedRevision = 2), {}),
    listProtocolConnections: [conn(1), conn(2, { enabled: false }), conn(3, { protocolDriverInstanceNumber: 2 })],
  })
  const r = JSON.parse(textOf(await tools.telegraf_apply_configuration({ protocolDriverInstanceNumber: 1, waitSeconds: 0 })))
  assert.equal(r.applied, true)
  assert.deepEqual(r.connections.map((c) => [c.protocolConnectionNumber, c.findings]), [[1, []]])
})

test('the configuration skill names the inputs and only the current driver', async () => {
  const files = await loadDriverSkillFiles()
  const skill = files['configure-telegraf/SKILL.md']
  for (const p of catalog.profiles) assert.ok(skill.includes(p.plugin), p.plugin)
  assert.ok(files['configure-telegraf/references/driver.md'])
  assert.ok(!Object.keys(files).some((f) => /listener/i.test(f)))
  assert.ok(!Object.entries(files).some(([f, text]) => f.endsWith('/SKILL.md') && /telegraf-listener/i.test(String(text))))
})
