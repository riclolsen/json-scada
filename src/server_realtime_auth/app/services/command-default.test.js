'use strict'
// Run: node --test app/services/command-default.test.js
const { test } = require('node:test')
const assert = require('node:assert/strict')
const {
  commandDefault,
  COMMANDS_OFF,
  AUTOTAGS_OFF,
} = require('./command-default')

const enabled = (protocolDriver, stored) =>
  commandDefault({ protocolDriver, commandsEnabled: true }, stored)
    .commandsEnabled

for (const driver of COMMANDS_OFF) {
  test(`a connection that becomes ${driver} starts with commands off`, () => {
    assert.equal(enabled(driver, 'IEC60870-5-104'), false)
    assert.equal(enabled(driver, ''), false)
    assert.equal(enabled(driver, undefined), false) // stored document not read
  })

  test(`a connection of ${driver} keeps the commands the user enabled`, () => {
    assert.equal(enabled(driver, driver), true)
    assert.equal('commandsEnabled' in commandDefault({ protocolDriver: driver }, driver), false)
  })
}

test('a change between two of these drivers starts with commands off', () => {
  assert.equal(enabled('SPARKPLUG-B', 'S7'), false)
})

test('a connection that becomes SPARKPLUG-B or MQTT validates certificates', () => {
  const chain = (protocolDriver, stored) =>
    commandDefault({ protocolDriver, chainValidation: false }, stored)
      .chainValidation
  assert.equal(chain('SPARKPLUG-B', 'MQTT-SPARKPLUG-B'), true)
  assert.equal(chain('SPARKPLUG-B', 'SPARKPLUG-B'), false)
  assert.equal(chain('MQTT', 'MQTT-SPARKPLUG-B'), true)
  assert.equal(chain('MQTT', 'MQTT'), false)
  assert.equal(chain('S7', ''), false)
})

for (const driver of AUTOTAGS_OFF) {
  test(`a connection that becomes ${driver} starts without automatic tags`, () => {
    const tags = (stored) =>
      commandDefault({ protocolDriver: driver, autoCreateTags: true }, stored)
        .autoCreateTags
    assert.equal(tags('IEC60870-5-104'), false)
    assert.equal(tags(driver), true) // the user enabled it
  })
}

test('other drivers are not touched', () => {
  assert.equal(enabled('MODBUS', 'S7'), true)
  assert.equal(enabled('MQTT-SPARKPLUG-B', 'SPARKPLUG-B'), true)
})
