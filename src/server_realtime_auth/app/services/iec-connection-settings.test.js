'use strict'
// Run: node --test app/services/iec-connection-settings.test.js
const { test } = require('node:test')
const assert = require('node:assert/strict')
const { iecConnectionSettings } = require('./iec-connection-settings')
const ProtocolConnection = require('../models/protocolConnection.model')

const settle = (body) => {
  iecConnectionSettings(body)
  return body
}

test('server defaults: clock untouched, selects go to the source', () => {
  assert.deepEqual(settle({ protocolDriver: 'IEC60870-5-104_SERVER' }), {
    protocolDriver: 'IEC60870-5-104_SERVER',
    clockSyncMode: 'ignore',
    localSelectConfirm: false,
  })
})

test('values of the form are kept, emptied or invalid ones cleared', () => {
  const body = settle({
    protocolDriver: 'IEC60870-5-101_SERVER',
    clockSyncMode: 'set',
    clockSyncMaxStep: '60',
    clockSyncDeadband: '',
    clockSyncMinInterval: -1,
    localSelectConfirm: true,
  })
  assert.equal(body.clockSyncMode, 'set')
  assert.equal(body.clockSyncMaxStep, 60)
  assert.equal(body.clockSyncDeadband, null)
  assert.equal(body.clockSyncMinInterval, null)
  assert.equal(body.localSelectConfirm, true)
})

test('link retries: 0 is a choice, a missing one stays missing', () => {
  assert.equal(settle({ protocolDriver: 'IEC60870-5-101', linkMaxRetries: 0 }).linkMaxRetries, 0)
  assert.equal(settle({ protocolDriver: 'IEC60870-5-101', linkMaxRetries: '999.5' }).linkMaxRetries, 255)
  assert.equal('linkMaxRetries' in settle({ protocolDriver: 'IEC60870-5-101' }), false)
})

test('other drivers are left alone, and the schema adds no default', () => {
  assert.deepEqual(settle({ protocolDriver: 'DNP3' }), { protocolDriver: 'DNP3' })
  const Model = ProtocolConnection.modelName ? ProtocolConnection : ProtocolConnection.ProtocolConnection
  const doc = new Model({ protocolDriver: 'DNP3' }).toObject()
  for (const key of ['linkMaxRetries', 'clockSyncMode', 'clockSyncMaxStep', 'localSelectConfirm'])
    assert.equal(key in doc, false, key)
})
