// Unit tests of the Beckhoff ADS checks. Run after `npm run build`: npm test
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { test } from 'node:test'
import {
  adsAddressProblem,
  adsConnectionProblems,
  adsStatsFindings,
  adsTagProblems,
  adsTypeSize,
} from '../dist/jsonscada/ads.js'
import { registerAdsTools } from '../dist/tools/ads.js'
import { registerHealthTools } from '../dist/tools/health.js'
import { loadSkillCatalog } from '../dist/skill-catalog.js'

const conn = {
  protocolDriver: 'ADS',
  protocolDriverInstanceNumber: 1,
  protocolConnectionNumber: 3801,
  name: 'PLC1',
  enabled: true,
  ipAddresses: ['192.168.0.10'],
  amsNetId: '192.168.0.10.1.1',
}

test('a plain connection has no problems', () => {
  assert.deepEqual(adsConnectionProblems(conn, [conn]), { errors: [], warnings: [] })
})

test('the settings the driver refuses are errors', () => {
  const bad = { ...conn, ipAddresses: [], amsNetId: '192.168.0.10', useSecurity: true }
  const { errors } = adsConnectionProblems(bad)
  assert.match(errors.join('\n'), /No valid address[\s\S]*amsNetId[\s\S]*localCertFilePath[\s\S]*one of the two/)
  const secure = { ...conn, useSecurity: true, localCertFilePath: 'c', privateKeyFilePath: 'k', rootCertFilePath: 'r' }
  assert.deepEqual(adsConnectionProblems(secure), { errors: [], warnings: [] })
  assert.match(adsConnectionProblems({ ...secure, ipAddresses: ['h:48898'] }).warnings.join(), /plain ADS port/)
})

test('one router is used by one connection', () => {
  const other = { ...conn, protocolConnectionNumber: 3802, name: 'PLC1b', ipAddresses: '192.168.0.10:48898' }
  assert.match(adsConnectionProblems(conn, [other]).errors.join(), /3802 PLC1b of the same instance/)
  assert.match(adsConnectionProblems(conn, [{ ...other, protocolDriverInstanceNumber: 2 }]).warnings.join(), /break each other/)
  assert.deepEqual(adsConnectionProblems(conn, [{ ...other, enabled: false }]).errors, [])
})

test('unfiltered automatic tags are warned', () => {
  const auto = { ...conn, autoCreateTags: true, autoCreateCommandTags: true }
  assert.equal(adsConnectionProblems(auto).warnings.length, 2)
  assert.deepEqual(adsConnectionProblems({ ...auto, topics: ['MAIN'] }).warnings, [])
})

test('tag addresses follow the driver', () => {
  for (const ok of [
    { objectAddress: 'MAIN.fbTank.fLevel' },
    { objectAddress: 'GVL.aTemp[3]', commonAddress: 852 },
    { objectAddress: '%MW10', asdu: 'INT' },
    { objectAddress: '%MX2.7', asdu: 'bool', command: true },
    { objectAddress: '16#4020:100', asdu: 'STRING(80)' },
  ])
    assert.equal(adsAddressProblem(ok), null, ok.objectAddress)
  for (const [bad, message] of [
    [{ objectAddress: '' }, /empty/],
    [{ objectAddress: 'MAIN.x', commonAddress: 70000 }, /AMS port/],
    [{ objectAddress: '%MW10' }, /needs its type/],
    [{ objectAddress: '%MW10', asdu: 'DINT' }, /holds 2 bytes/],
    [{ objectAddress: '%MX2', asdu: 'BOOL' }, /not a direct address/],
    [{ objectAddress: '16#4020:x', asdu: 'INT' }, /index group/],
    [{ objectAddress: '16#4020:0', asdu: 'ST_Tank' }, /elementary/],
    [{ objectAddress: '%QX0.0', asdu: 'BOOL', command: true }, /cannot be commanded/],
  ])
    assert.match(adsAddressProblem(bad), message)
  assert.equal(adsTypeSize('WSTRING(10)'), 22)
  assert.equal(adsTypeSize('constructor'), null)
})

test('the tags of a connection are summarized', () => {
  const r = adsTagProblems(conn, [
    { tag: 'a', protocolSourceObjectAddress: 'MAIN.a', invalidDetectTimeout: 60 },
    { tag: 'b', origin: 'command', protocolSourceObjectAddress: '%MW0' },
  ])
  assert.deepEqual([r.checked, r.commandTags, r.invalidCount, r.invalid[0].tag], [2, 1, 1, 'b'])
  assert.match(r.warnings.join(), /commandsEnabled is off[\s\S]*invalidDetectTimeout/)
})

test('statistics are turned into findings', () => {
  const stats = {
    status: 'disconnected',
    endpoint: '192.168.0.10:48898',
    localAmsNetId: '192.168.0.50.1.1',
    lastError: 'no answer from the AMS router: add a route on the PLC',
    runtimes: { 851: { state: 'Run' }, 852: { state: 'Stop' } },
    tagsRefused: 1,
    refusedReasons: ['MAIN.x: not found'],
  }
  const text = adsStatsFindings({ ...conn, stats }, true).join('\n')
  assert.match(text, /static route[\s\S]*status is 'disconnected'[\s\S]*192\.168\.0\.50\.1\.1[\s\S]*852 is 'Stop'[\s\S]*MAIN\.x/)
  assert.doesNotMatch(text, /port 851/)
  assert.equal(adsStatsFindings({ ...conn, stats }, false).length, 1)
})

test('the tool checks a stored connection with a draft over it, and addresses', async () => {
  let tool
  const mgr = {
    status: { HintMongoIsConnected: true },
    getProtocolConnectionsCollection: () => ({ findOne: async () => conn, find: () => ({ toArray: async () => [conn] }) }),
    getRealtimeDataCollection: () => ({ find: () => ({ limit: () => ({ toArray: async () => [] }) }) }),
  }
  registerAdsTools({ registerTool: (_name, _meta, run) => (tool = run) }, mgr)
  const r = await tool({ connectionNumber: 3801, settings: { amsNetId: 'x' }, addresses: [{ objectAddress: '%MW1' }] })
  const out = JSON.parse(r.content[0].text)
  assert.match(out.connection.errors.join(), /amsNetId/)
  assert.equal(out.tags.checked, 0)
  assert.equal(out.addresses[0].ok, false)
})

test('diagnose_connection explains an ADS connection', async () => {
  const stats = { status: 'disconnected', lastError: 'dial: connection refused' }
  const tags = [{ tag: 'bad', protocolSourceObjectAddress: '%MW1' }]
  const cursor = (rows) => ({ sort: () => cursor(rows), limit: () => cursor(rows), toArray: async () => rows })
  const mgr = {
    status: { HintMongoIsConnected: true },
    getProtocolConnectionsCollection: () => ({ findOne: async () => ({ ...conn, stats }), find: () => cursor([conn]) }),
    getProtocolDriverInstancesCollection: () => ({ findOne: async () => null }),
    getRealtimeDataCollection: () => ({ find: () => cursor(tags), aggregate: () => cursor([]) }),
    getCommandsQueueCollection: () => ({ find: () => cursor([]) }),
  }
  const tools = {}
  registerHealthTools({ registerTool: (name, _meta, run) => (tools[name] = run) }, mgr)
  const r = await tools.diagnose_connection({ connectionNumber: 3801, logSinceMinutes: 1, samples: 1 })
  const findings = JSON.parse(r.content[0].text).findings.join('\n')
  assert.match(findings, /connection refused -> TwinCAT is not running/)
  assert.match(findings, /1 tags have an address the driver skips, e\.g\. bad: direct address %MW1 needs its type/)
})

test('the ADS skills are published and the examples parse', async () => {
  await loadSkillCatalog()
  const text = await readFile(new URL('../../../.agents/skills/ads-configuration/SKILL.md', import.meta.url), 'utf8')
  assert.match(text, /^---\nname: ads-configuration\ndescription: .{40,}\n---\n/)
  for (const m of text.matchAll(/```json\n([\s\S]*?)```/g)) {
    const example = JSON.parse(m[1])
    assert.deepEqual(adsConnectionProblems({ ...conn, ...example }), { errors: [], warnings: [] })
  }
})
