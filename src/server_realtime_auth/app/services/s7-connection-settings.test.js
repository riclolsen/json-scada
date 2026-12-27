'use strict'
// Run: node --test app/services/s7-connection-settings.test.js
const { test } = require('node:test')
const assert = require('node:assert/strict')
const { s7CommandDefault } = require('./s7-connection-settings')

const enabled = (protocolDriver, stored) =>
  s7CommandDefault({ protocolDriver, commandsEnabled: true }, stored)
    .commandsEnabled

test('a connection that becomes S7 starts with commands off', () => {
  assert.equal(enabled('S7', 'IEC60870-5-104'), false)
  assert.equal(enabled('S7', ''), false)
  assert.equal(enabled('S7', undefined), false) // stored document not read
})

test('an S7 connection keeps the commands the user enabled', () => {
  assert.equal(enabled('S7', 'S7'), true)
  assert.equal('commandsEnabled' in s7CommandDefault({ protocolDriver: 'S7' }, 'S7'), false)
})

test('other drivers are not touched', () => {
  assert.equal(enabled('MODBUS', 'S7'), true)
})
