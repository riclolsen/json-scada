// Unit tests of the driver and process log name lookup. Run after `npm run build`: npm test
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { existingLogHint, serviceLogNames } from '../dist/tools/health.js'

const hint = (n) => (process.platform === 'win32' ? `${n}.out.log` : `${n}.log`)

test('instance 1 drivers also match the Linux installer log names', () => {
  assert.deepEqual(serviceLogNames('OPC-UA'), ['opcuaclient', 'opcua_client'])
  assert.deepEqual(serviceLogNames('ICCP_SERVER'), ['iccpserver', 'iccp_server'])
  assert.deepEqual(serviceLogNames('MQTT-SPARKPLUG-B'), ['mqttsparkplugclient', 'mqtt-sparkplug'])
  assert.deepEqual(serviceLogNames('DNP3'), ['dnp3client'])
  assert.deepEqual(serviceLogNames('OPC-UA', 2), ['opcuaclient_2'])
})

test('hint names the current file of any spelling, skipping rotated files', () => {
  const files = [{ file: 'opcua_client.log.1' }, { file: 'opcua_client.log' }, { file: 'iccpclient.out.log' }]
  assert.equal(existingLogHint(serviceLogNames('OPC-UA'), files), 'opcua_client.log')
  assert.equal(existingLogHint(serviceLogNames('ICCP'), files), 'iccpclient.out.log')
  assert.equal(existingLogHint(serviceLogNames('OPC-UA_SERVER'), files), hint('opcuaserver'))
  assert.equal(existingLogHint(['process_pg_hist'], [{ file: 'process_pg_hist.log' }]), 'process_pg_hist.log')
})
