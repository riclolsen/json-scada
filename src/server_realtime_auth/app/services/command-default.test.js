'use strict'
// Run: node --test app/services/command-default.test.js
const { test } = require('node:test')
const assert = require('node:assert/strict')
const {
  commandDefault,
  hasDriverDefaults,
  COMMANDS_OFF,
  AUTOTAGS_OFF,
  VALIDATION_ON,
  AUTO_ACCEPT_OFF,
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

const chain = (protocolDriver, stored) =>
  commandDefault({ protocolDriver, chainValidation: false }, stored)
    .chainValidation

for (const driver of [
  'SPARKPLUG-B',
  'MQTT',
  'MODBUS',
  'SUNSPEC',
  'MODBUS_SERVER',
]) {
  test(`a connection that becomes ${driver} validates certificates`, () => {
    assert.equal(chain(driver, 'MQTT-SPARKPLUG-B'), true)
    assert.equal(chain(driver, ''), true)
    assert.equal(chain(driver, undefined), true)
    assert.equal(chain(driver, driver), false) // the user turned it off
  })
}

test('a driver without that default keeps chainValidation', () => {
  assert.equal(chain('S7', ''), false)
})

test('a connection that becomes ICCP does not accept untrusted certificates', () => {
  const accept = (protocolDriver, stored) =>
    commandDefault(
      { protocolDriver, autoAcceptUntrustedCertificates: true },
      stored
    ).autoAcceptUntrustedCertificates
  assert.equal(accept('ICCP', ''), false)
  assert.equal(accept('ICCP', undefined), false)
  assert.equal(accept('ICCP', 'ICCP'), true) // the user turned it on
  assert.equal(accept('OPC-UA', ''), true)
})

// updateProtocolConnection reads the stored driver only for these
test('every driver of the lists has driver defaults', () => {
  for (const driver of [
    ...COMMANDS_OFF,
    ...AUTOTAGS_OFF,
    ...VALIDATION_ON,
    ...AUTO_ACCEPT_OFF,
  ])
    assert.equal(hasDriverDefaults(driver), true, driver)
  assert.equal(hasDriverDefaults('IEC60870-5-104'), false)
  assert.equal(hasDriverDefaults(undefined), false)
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

test('commands of other drivers are not touched', () => {
  assert.equal(enabled('MODBUS', 'S7'), true)
  assert.equal(enabled('MQTT-SPARKPLUG-B', 'SPARKPLUG-B'), true)
})
