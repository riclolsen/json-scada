'use strict'

const test = require('node:test')
const assert = require('node:assert')
const fs = require('node:fs')
const path = require('node:path')
const { validateConnection, loadCatalog } = require('./config')
const Revisions = require('./revisions')

// the cases of the driver's own validation
const cases = require(path.join(__dirname, '../../../../telegraf-go/testdata/validation.json'))

// The server reads the catalog from the folder of the driver, which the
// deployments that do not copy the whole source tree have to add.
test('the packaged deployments carry the input catalog', () => {
  const fs = require('node:fs')
  const root = path.join(__dirname, '../../../../..')
  const read = (file) => fs.readFileSync(path.join(root, file), 'utf8')
  assert.ok(read('demo-docker/docker-compose.yaml').includes('../src/telegraf-go/internal/catalog:/telegraf-go/internal/catalog:ro'))
  assert.ok(read('platform-windows/json-scada.nsi').includes('"..\\src\\telegraf-go\\internal\\catalog\\catalog.json"'))
  assert.ok(read('platform-windows/json-scada.nsi').includes('"..\\src\\telegraf-go\\internal\\catalog\\policy.json"'))
})

test('agrees with the driver on every shared case', () => {
  for (const c of cases) {
    const { errors } = validateConnection(c.connection)
    assert.strictEqual(errors.length === 0, c.valid, `${c.name}: ${errors.join('; ')}`)
  }
})

test('reads the catalog of the driver', () => {
  assert.ok(loadCatalog().profiles.some((p) => p.plugin === 'mongodb'))
})

test('external connections of an instance share one listener', () => {
  const external = cases.find((c) => c.name === 'external').connection
  const other = { ...external, name: 'B', enabled: true, ipAddressLocalBind: '127.0.0.1:51999' }
  const { errors } = validateConnection(external, [other])
  assert.match(errors.join(), /must agree/)
  assert.deepStrictEqual(validateConnection(external, [{ ...other, enabled: false }]).errors, [])
})

test('pending is saved above requested', () => {
  assert.strictEqual(Revisions.isPending({}), false)
  assert.strictEqual(Revisions.isPending({ configSavedRevision: 2, configRequestedRevision: 1 }), true)
  assert.strictEqual(Revisions.isPending({ configSavedRevision: 2, configRequestedRevision: 2 }), false)
})

test('the examples of the demo databases are valid', () => {
  const seeds = path.join(__dirname, '../../../../../demo-docker/mongo_seed/files')
  for (const file of ['demo_connections.json', 'demo_connections_linux.json']) {
    const examples = fs
      .readFileSync(path.join(seeds, file), 'utf8')
      .split('\n')
      .filter((line) => line.includes('"protocolDriver":"TELEGRAF"'))
      .map((line) => JSON.parse(line))
    assert.ok(examples.length > 0, file)
    for (const example of examples) {
      assert.deepEqual(validateConnection(example, examples.filter((e) => e !== example)).errors, [], example.name)
    }
  }
})
