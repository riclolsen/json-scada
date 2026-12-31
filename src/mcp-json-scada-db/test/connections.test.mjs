// Unit tests of the protocol connection tools. Run after `npm run build`: npm test
import assert from 'node:assert/strict'
import { test } from 'node:test'
import server from '../../server_realtime_auth/app/services/command-default.js'
import { registerConnectionTools } from '../dist/tools/connections.js'

// An admin API that saves a connection as the server does: with the defaults of
// its model, then those of the driver it gets.
function create() {
  let tool
  let doc = null
  const api = {
    call: async (endpoint, body) => {
      switch (endpoint) {
        case 'listProtocolConnections':
          return doc ? [structuredClone(doc)] : []
        case 'createProtocolConnection':
          doc = { _id: 'a', protocolConnectionNumber: 1, protocolDriver: 'UNDEFINED',
            commandsEnabled: true, autoCreateTags: true, chainValidation: false,
            autoAcceptUntrustedCertificates: true }
          return { _id: 'a' }
        case 'updateProtocolConnection':
          doc = server.commandDefault(structuredClone(body), doc.protocolDriver)
          return {}
        default:
          return []
      }
    },
  }
  registerConnectionTools({ registerTool: (name, _, run) => {
    if (name === 'create_protocol_connection') tool = run
  } }, api)
  return async (protocolDriver, settings) => {
    doc = null
    const r = await tool({ protocolDriver, protocolDriverInstanceNumber: 1, name: 'c', settings })
    assert.ok(!r.isError)
    return doc
  }
}

test('a new connection has the driver defaults and what was asked', async () => {
  const run = create()
  for (const commandsEnabled of [undefined, true, false]) {
    for (const autoCreateTags of [undefined, true, false]) {
      const settings = JSON.parse(JSON.stringify({ commandsEnabled, autoCreateTags }))
      const doc = await run('ADS', settings)
      assert.equal(doc.commandsEnabled, commandsEnabled === true)
      assert.equal(doc.autoCreateTags, autoCreateTags === true)
    }
  }
  assert.equal((await run('MQTT', { commandsEnabled: true })).chainValidation, true)
  assert.equal((await run('MQTT', { chainValidation: false })).chainValidation, false)
  assert.equal((await run('MODBUS_SERVER', {})).chainValidation, true)
  assert.equal((await run('MODBUS_SERVER', { chainValidation: false })).chainValidation, false)
  const accept = async (settings) => (await run('ICCP', settings)).autoAcceptUntrustedCertificates
  assert.equal(await accept({}), false)
  assert.equal(await accept({ autoAcceptUntrustedCertificates: true }), true)
})
