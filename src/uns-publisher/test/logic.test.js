/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

'use strict'

const test = require('node:test')
const assert = require('node:assert/strict')
const topics = require('../lib/topics')
const {
  expressionNames,
  buildModel,
  buildIndex,
  modelSelected,
} = require('../lib/model-registry')
const { evaluateAsset } = require('../lib/quality')
const { attributeChanged, changedCategories } = require('../lib/rbe')
const payloads = require('../lib/payloads')
const { DEFAULTS, parseOptions, publisherSettings } = require('../lib/options')
const { pgpassLookup } = require('../lib/pg-connection')
const { isStatementError } = require('../lib/poller')

const NOW = Date.parse('2026-12-23T12:00:00Z')

const spec = (over = {}) => ({
  name: 'pump',
  schema: 'models',
  version: 3,
  uns: { enabled: true },
  attributes: [
    { name: 'running', state: true, maxAgeSeconds: 2678400 },
    { name: 'pressure', unit: 'bar', scale: 0.1, deadband: 0.5 },
    { name: 'flow', unit: 'm3/h', required: false },
    { name: 'power', unit: 'kW', expression: 'pressure * flow / 36', category: 'kpis' },
    { name: 'load', expression: 'max(power, 1e3) + rated', category: 'kpis' },
    { name: 'secret', publish: false },
  ],
  instances: [
    {
      assetId: 'P-101',
      description: 'Feed pump',
      unsPath: 'plant1/water',
      properties: { rated: 5 },
      bindings: { running: 'P101.RUN', pressure: 'P101.PRS', flow: 'P101.FLW', secret: 'P101.SEC' },
    },
    { assetId: 'P-102', unsPath: 'plant1/water', bindings: { running: 'P102.RUN', pressure: 'P102.PRS' } },
    { assetId: 'P-103', bindings: { running: 'P103.RUN' } },
  ],
  ...over,
})
const build = (s = spec()) => buildModel({ schema: 'models', hash: 'h', spec: s })
const point = (value, over = {}) => ({ value, invalid: false, time: NOW - 1000, ...over })

test('topics: names, paths and reserved words', () => {
  const t = (i) => topics.assetTopic(i)
  assert.equal(t({ assetId: 'Bomba Nº 1 (São)', unsPath: 'a/b' }).topic, 'a/b/bomba_n_1_sao_')
  assert.equal(t({ assetId: 'x', unsName: 'n-1', unsPath: 'a' }).topic, 'a/n-1')
  for (const unsPath of ['', 'a//b', '/a', 'A', 'a/#', '+', 'a/meta', '$sys', '1/2/3/4/5/6/7/8/9'])
    assert.ok(t({ assetId: 'x', unsPath }).problem, unsPath)
  assert.ok(t({ assetId: 'state', unsPath: 'a' }).problem)
  assert.ok(t({ assetId: '***', unsPath: 'a' }).problem)
  assert.equal(topics.metaFilters('acme')[0], 'acme/+/+/meta')
  assert.equal(topics.metaFilters('acme').length, 8)
  for (const root of ['', 'a/', 'a/+', '$x', undefined]) assert.ok(topics.enterpriseProblem(root))
  assert.equal(topics.enterpriseProblem('ACME/br'), '')
})

test('registry: attributes, dependencies and skipped assets', () => {
  assert.deepEqual([...expressionNames('sqrt(a_1*2e3) + B/.5e-2 - abs (c)')], ['a_1', 'B', 'c'])
  const m = build()
  assert.deepEqual(m.columns, ['running', 'pressure', 'flow', 'power', 'load'])
  const [p1, p2] = m.assets
  assert.deepEqual(p1.categories, ['telemetry', 'state', 'kpis'])
  assert.deepEqual(p1.attrs.find((a) => a.name === 'load').deps, ['pressure', 'flow'])
  assert.deepEqual(p1.tags, ['P101.RUN', 'P101.PRS', 'P101.FLW'])
  // unbound attributes, and the ones computed from them, are left out
  assert.deepEqual(p2.attrs.map((a) => a.name), ['running', 'pressure'])
  assert.deepEqual(p2.categories, ['telemetry', 'state'])
  assert.match(m.skipped[0].reason, /unsPath/)
  assert.equal(build(spec({ uns: undefined })).assets.length, 0)
  assert.throws(() => build({ name: 'x' }))
})

test('registry: a topic used twice publishes neither asset', () => {
  const other = buildModel({ schema: 's2', hash: 'h', spec: spec({ name: 'other' }) })
  const index = buildIndex([build(), other])
  assert.equal(index.topics.size, 0)
  assert.equal(index.tags.size, 0)
  assert.equal(index.skipped.filter((s) => /more than one/.test(s.reason)).length, 4)
  assert.ok(modelSelected([], 's', 'a') && modelSelected(['s.a'], 's', 'a'))
  assert.ok(!modelSelected(['b'], 's', 'a'))
})

test('quality: Good, Uncertain and Bad', () => {
  const [asset] = build().assets
  const row = { running: 1, pressure: 7, flow: 36, power: 7, load: 1005 }
  const points = new Map([
    ['P101.RUN', point(1)],
    ['P101.PRS', point(70, { sourceTime: '2026-12-23T11:59:58.500Z', sourceTimeOk: true })],
    ['P101.FLW', point(36)],
  ])
  let { attrs, nextCheck } = evaluateAsset(asset, points, NOW, row)
  assert.deepEqual(
    [attrs.pressure.value, attrs.pressure.quality, attrs.pressure.time, attrs.pressure.fromServer],
    [7, 'Good', NOW - 1500, false]
  )
  assert.equal(attrs.power.quality, 'Good')
  assert.equal(attrs.power.time, NOW - 1000) // newest input
  assert.equal(nextCheck, NOW - 1000 + 300000 + 2)

  // a source time not marked OK is not used
  points.get('P101.PRS').sourceTimeOk = false
  attrs = evaluateAsset(asset, points, NOW, row).attrs
  assert.ok(attrs.pressure.fromServer)

  // aged: last known value; derived without value
  points.get('P101.FLW').time = NOW - 400000
  attrs = evaluateAsset(asset, points, NOW, { ...row, flow: null, power: null, load: null }).attrs
  assert.deepEqual([attrs.flow.value, attrs.flow.quality], [36, 'Uncertain'])
  assert.deepEqual([attrs.power.value, attrs.power.quality], [null, 'Uncertain'])

  // invalid and unknown
  points.get('P101.PRS').invalid = true
  points.delete('P101.RUN')
  attrs = evaluateAsset(asset, points, NOW, {}).attrs
  assert.deepEqual([attrs.pressure.value, attrs.pressure.quality], [null, 'Bad'])
  assert.deepEqual([attrs.running.quality, attrs.running.time], ['Bad', null])
  assert.equal(attrs.power.quality, 'Bad') // the worst input
})

test('quality: values still age without PostgreSQL', () => {
  const [asset] = build().assets
  const row = { running: 1, pressure: 7, flow: 36, power: 7, load: 1005 }
  const points = new Map([
    ['P101.RUN', point(1)],
    ['P101.PRS', point(70)],
    ['P101.FLW', point(36, { time: NOW - 200000 })],
  ])
  const first = evaluateAsset(asset, points, NOW, row)
  const later = evaluateAsset(asset, points, first.nextCheck, undefined, first.attrs)
  assert.deepEqual([later.attrs.pressure.value, later.attrs.pressure.quality], [7, 'Good'])
  assert.equal(later.attrs.flow.quality, 'Uncertain')
  assert.deepEqual([later.attrs.power.value, later.attrs.power.quality], [null, 'Uncertain'])
  // division by zero: good inputs, no number
  assert.equal(evaluateAsset(asset, points, NOW, { ...row, power: null }).attrs.power.quality, 'Bad')
})

test('rbe: deadband against the last published value, quality and events', () => {
  const v = (value, over) => ({ value, quality: 'Good', time: 1, isEvent: false, ...over })
  const attr = { deadband: 0.1 }
  assert.ok(attributeChanged(attr, undefined, v(1)))
  assert.ok(!attributeChanged(attr, v(10), v(10.05, { time: 2 })))
  assert.ok(attributeChanged(attr, v(10), v(10.1)))
  assert.ok(attributeChanged(attr, v(10), v(10, { quality: 'Uncertain' })))
  assert.ok(attributeChanged(attr, v(null), v(0)))
  assert.ok(!attributeChanged(attr, v(null), v(null)))
  assert.ok(!attributeChanged({ deadband: 0 }, v(1), v(1, { time: 2 })))
  assert.ok(attributeChanged({ deadband: 0 }, v(1), v(1, { time: 2, isEvent: true })))
  const [asset] = build().assets
  const values = (p) => Object.fromEntries(asset.attrs.map((a) => [a.name, v(a.name === 'pressure' ? p : 1)]))
  // slow drift: each step is below the deadband, their sum is not
  assert.deepEqual(changedCategories(asset, values(1), values(1.4)), [])
  assert.deepEqual(changedCategories(asset, values(1), values(1.5)), ['telemetry'])
})

test('payloads: complete messages', () => {
  const [asset] = build().assets
  const v = (value, time, over) => ({ value, quality: 'Good', time, fromServer: false, ...over })
  const values = {
    running: v(1, NOW), pressure: v(7, NOW - 5000), flow: v(null, null, { quality: 'Bad' }),
    power: v(1, NOW), load: v(1, NOW),
  }
  assert.deepEqual(payloads.categoryPayload(asset, 'telemetry', values, NOW), {
    timestamp: '2026-12-23T11:59:55.000Z',
    pressure: { value: 7, unit: 'bar', quality: 'Good', timestamp: '2026-12-23T11:59:55.000Z' },
    flow: { value: null, unit: 'm3/h', quality: 'Bad', timestamp: null },
  })
  const attr = asset.attrs[1]
  const alarm = payloads.alarmPayload(attr, v(9, NOW, { fromServer: true }), { alarmed: true, priority: 1, description: 'P' }, NOW)
  assert.deepEqual(alarm, {
    timestamp: '2026-12-23T12:00:00.000Z', attribute: 'pressure', active: true, priority: 1,
    description: 'P', value: 9, unit: 'bar', quality: 'Good', timestampSource: 'server',
  })
  const meta = payloads.metaPayload(asset, 'me')
  assert.equal(meta.publisher, 'me')
  assert.deepEqual(meta.attributes.pressure, { category: 'telemetry', unit: 'bar' })
})

test('options: defaults, wrong values and TLS', () => {
  const logged = []
  assert.deepEqual(parseOptions('', (m) => logged.push(m)), DEFAULTS)
  assert.deepEqual(parseOptions('{bad', (m) => logged.push(m)), DEFAULTS)
  assert.equal(parseOptions('{"pollIntervalMs":250,"x":1,"telemetryRetain":"no"}', (m) => logged.push(m)).pollIntervalMs, 250)
  assert.equal(logged.length, 3)

  const conn = {
    endpointURLs: ['mqtt://broker.example'], publishTopicRoot: 'acme/', topics: [' pump ', ''],
    useSecurity: true, chainValidation: true, allowTLSv12: true, username: 'u', password: 'p',
  }
  const s = publisherSettings(conn, 2)
  assert.deepEqual(s.urls, ['mqtts://broker.example'])
  assert.deepEqual([s.enterprise, s.id, s.options.models], ['acme', 'json-scada-uns-2', ['pump']])
  assert.deepEqual([s.mqtt.rejectUnauthorized, s.mqtt.minVersion, s.mqtt.maxVersion], [true, 'TLSv1.2', 'TLSv1.2'])
  const warnings = []
  publisherSettings({ ...conn, useSecurity: false }, 1, (m) => warnings.push(m))
  assert.match(warnings.join(), /not encrypted/)
  assert.ok(publisherSettings({ ...conn, publishTopicRoot: '' }, 1).problem)
  assert.ok(publisherSettings({ ...conn, endpointURLs: ['http://x'] }, 1).problem)
})

test('postgresql: pgpass lookup and error classes', () => {
  const fs = require('fs')
  const file = require('path').join(fs.mkdtempSync(require('os').tmpdir() + '/uns-'), 'pgpass')
  fs.writeFileSync(file, '# c\nother:5432:*:*:no\n*:5432:json_scada:*:pa\\:ss\n')
  assert.equal(pgpassLookup({ PGPASSFILE: file }, ['h', '5432', 'json_scada', 'u']), 'pa:ss')
  assert.equal(pgpassLookup({ PGPASSFILE: file }, ['h', '1', 'json_scada', 'u']), undefined)
  assert.ok(isStatementError({ code: '42P01' }) && isStatementError({ code: '57014' }))
  assert.ok(!isStatementError({ code: '57P01' }) && !isStatementError({ code: 'ECONNRESET' }) && !isStatementError(new Error('x')))
})

test('certificate files apply to an mqtts URL without useSecurity', () => {
  const settings = (extra) =>
    publisherSettings({
      publishTopicRoot: 'acme',
      endpointURLs: ['mqtts://broker'],
      rootCertFilePath: __filename,
      chainValidation: false,
      ...extra,
    }, 1).mqtt
  assert.ok(settings().ca.length > 0)
  assert.equal(settings().rejectUnauthorized, true)
  assert.equal(settings({ useSecurity: true }).rejectUnauthorized, false)
  const plain = settings({ endpointURLs: ['mqtt://127.0.0.1'] })
  assert.equal('ca' in plain, false)
})
