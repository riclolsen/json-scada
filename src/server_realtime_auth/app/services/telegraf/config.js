/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Validation of TELEGRAF connections before they are saved. It mirrors
// src/telegraf-go/internal/config, which checks them again when it applies
// them: src/telegraf-go/testdata/validation.json holds the cases both must
// agree on. The input profiles are read from the driver's own catalog.

'use strict'

const fs = require('node:fs')
const net = require('node:net')
const path = require('node:path')
const Policy = require('./policy')

const CATALOG_FILE = path.join(
  __dirname, '..', '..', '..', '..', 'telegraf-go', 'internal', 'catalog', 'catalog.json'
)

let catalog = null
function loadCatalog() {
  catalog ??= JSON.parse(fs.readFileSync(CATALOG_FILE, 'utf8'))
  return catalog
}

const own = (o, k) => Object.prototype.hasOwnProperty.call(o, k)
const isObject = (v) => v !== null && typeof v === 'object' && !Array.isArray(v)
const isText = (v) => typeof v === 'string'

const ROUTE_TAG = 'js_connection'
const ANY = '*'
const FIELD_KEYS = ['type', 'unit', 'trueValues', 'stateTextTrue', 'stateTextFalse', 'alarmState']
const LIMITS = {
  maxPoints: [1, 100000],
  maxNewPointsPerMinute: [1, 100000],
  staleAfterMs: [1000, 86400000],
  maxSampleAgeMs: [1000, 86400000],
}

class Invalid extends Error {}
function fail(message) {
  throw new Invalid(message)
}

function keys(value, allowed, where) {
  if (!isObject(value)) fail(where + ' must be an object')
  for (const k of Object.keys(value))
    if (!allowed.includes(k)) fail(`unknown field "${k}" in ${where}`)
}

function checkHostPort(value) {
  const m = /^(?:\[([^\]]+)\]|([^:[\]]+)):(\d{1,5})$/.exec(value)
  const port = m ? Number(m[3]) : 0
  return port >= 1 && port <= 65535 ? { host: m[1] ?? m[2], port } : null
}

// Entries "name=1.3.6.1..." of an oidList; gives the names.
function checkOids(v, bad) {
  if (!Array.isArray(v) || v.length < 1 || v.length > 64) bad('takes 1 to 64 entries')
  const names = new Set()
  for (const entry of v) {
    const m = isText(entry) ? /^([A-Za-z][A-Za-z0-9_]{0,63})=(\.?[0-2](?:\.[0-9]+){3,})$/.exec(entry) : null
    if (!m || m[2].length > 256) bad(`entry "${entry}" is not name=numeric.oid`)
    if (names.has(m[1])) bad(`name "${m[1]}" is used twice`)
    names.add(m[1])
  }
  return [...names]
}

function checkSetting(name, s, v) {
  const bad = (text) => fail(`setting "${name}": ${text}`)
  switch (s.type) {
    case 'bool':
      if (typeof v !== 'boolean') bad('must be of type bool')
      break
    case 'int':
      if (!Number.isInteger(v)) bad('must be an integer')
      if ((s.min !== undefined && v < s.min) || (s.max !== undefined && v > s.max))
        bad(`must be from ${s.min} to ${s.max}`)
      break
    case 'string':
      if (!isText(v) || v === '') bad('must be of type string')
      if (s.format === 'hostport' && !checkHostPort(v)) bad('must be host:port')
      break
    case 'secret':
      if (!isText(v) || !/^[A-Za-z0-9_.-]{1,64}$/.test(v)) bad('must be the name of a secret of the host')
      break
    case 'oidList':
      checkOids(v, bad)
      break
    case 'stringList':
      if (!Array.isArray(v) || v.some((x) => !isText(x) || x === '')) bad('must be a list of strings')
      break
    default:
      bad('unsupported type')
  }
  // telegraf replaces $NAME anywhere in its file
  if ([v].flat().some((x) => isText(x) && x.includes('$'))) bad('must not contain $')
}

function checkField(f, where) {
  keys(f, FIELD_KEYS, where)
  const bad = (text) => fail(`${where}: ${text}`)
  const type = f.type ?? ''
  if (!['', 'analog', 'digital', 'string'].includes(type)) bad(`unknown type "${type}"`)
  for (const k of ['unit', 'stateTextTrue', 'stateTextFalse'])
    if (f[k] !== undefined && !isText(f[k])) bad(k + ' must be a text')
  if (f.unit && type !== '' && type !== 'analog') bad('unit is only for analog fields')
  const digitalOnly = f.trueValues != null || f.stateTextTrue || f.stateTextFalse || f.alarmState != null
  if (type !== 'digital' && digitalOnly) bad('trueValues, state texts and alarmState need type "digital"')
  if (f.alarmState != null && (!Number.isInteger(f.alarmState) || f.alarmState < -1 || f.alarmState > 3))
    bad('alarmState must be -1 to 3')
  if (f.trueValues == null) return
  if (!Array.isArray(f.trueValues) || f.trueValues.length === 0) bad('trueValues is empty')
  const kinds = new Set(f.trueValues.map((x) => typeof x))
  if ([...kinds].some((k) => k !== 'number' && k !== 'string')) bad('trueValues takes numbers or strings')
  if (kinds.size > 1) bad('trueValues mixes numbers and strings')
}

// The values a connection sets over those of the profile.
function merge(base, f) {
  if (f.type && f.type !== base.type) return f
  const out = { ...base }
  for (const [k, v] of Object.entries(f)) if (v !== '' && v != null) out[k] = v
  return out
}

// A connection that publishes tags through an output plugin.
function checkOutput(o, mapping) {
  if (o.input != null || mapping.namespace || mapping.quality || mapping.groups?.length || mapping.rules?.length)
    fail('an output connection has no input and no mapping')
  const { output, source } = o
  if (output == null || source == null) fail('an output connection needs output and source')
  keys(output, ['plugin', 'config'], 'output')
  if (output.config != null && !isObject(output.config)) fail('output.config must be an object')
  Policy.checkConfig('outputs', output.plugin, output.config ?? {}, fail)
  keys(source, ['group1', 'tags', 'intervalMs', 'measurement'], 'source')
  if (!Number.isInteger(source.intervalMs) || source.intervalMs < 1000 || source.intervalMs > 3600000)
    fail('source.intervalMs must be from 1000 to 3600000')
  for (const [k, most] of [['group1', 200], ['tags', 1000]]) {
    const list = source[k] ?? []
    if (!Array.isArray(list) || list.length > most || list.some((x) => !isText(x) || x === ''))
      fail(`source.${k} must be a list of at most ${most} names`)
  }
  const name = source.measurement || 'jsonscada'
  if (!isText(name) || !/^[A-Za-z][A-Za-z0-9_.-]{0,63}$/.test(name))
    fail('source.measurement takes letters, digits, and _ . - after the first letter')
}

// Throws Invalid on the first error of the options document.
function checkOptions(text) {
  if (!isText(text) || text.trim() === '') fail('options is empty')
  let o
  try {
    o = JSON.parse(text)
  } catch {
    fail('options is not valid JSON')
  }
  keys(o, ['version', 'mode', 'input', 'output', 'source', 'mapping', 'limits'], 'options')
  if (o.version !== 1) fail(`unsupported options version ${o.version}`)

  const limits = o.limits ?? {}
  keys(limits, Object.keys(LIMITS), 'limits')
  const l = {
    maxPoints: limits.maxPoints || 500,
    maxNewPointsPerMinute: limits.maxNewPointsPerMinute || 100,
    staleAfterMs: limits.staleAfterMs || 60000,
  }
  l.maxSampleAgeMs = limits.maxSampleAgeMs || l.staleAfterMs
  for (const [k, [lo, hi]] of Object.entries(LIMITS))
    if (!Number.isInteger(l[k]) || l[k] < lo || l[k] > hi) fail(`limits.${k} must be from ${lo} to ${hi}`)

  const mapping = o.mapping ?? {}
  keys(mapping, ['namespace', 'groups', 'quality', 'rules'], 'mapping')
  if (o.mode === 'output') {
    checkOutput(o, mapping)
    return o
  }
  if (o.output != null || o.source != null) fail('output and source are only for an output connection')
  if (!isText(mapping.namespace) || mapping.namespace === '') fail('mapping.namespace is required')
  const groups = mapping.groups ?? []
  if (!Array.isArray(groups) || groups.length > 3 || groups.some((g) => !isText(g)))
    fail('mapping.groups takes at most 3 names')
  if (mapping.quality && mapping.quality !== 'assumeGood') fail(`unsupported mapping.quality "${mapping.quality}"`)
  let rules = mapping.rules ?? []
  if (!Array.isArray(rules)) fail('mapping.rules must be a list')
  for (const r of rules) keys(r, ['measurement', 'identityTags', 'fields'], 'a mapping rule')

  let open = false // an input without a profile: nothing is known of its metrics
  if (o.mode === 'managed') {
    const input = o.input
    if (!input) fail('a managed connection needs an input')
    keys(input, ['plugin', 'intervalMs', 'settings', 'config'], 'input')
    open = input.config != null
    const profile = loadCatalog().profiles.find((p) => p.plugin === input.plugin)
    if (!open && !profile) fail(`unsupported input plugin "${input.plugin ?? ''}" without a config`)
    if (!Number.isInteger(input.intervalMs) || input.intervalMs < 1000 || input.intervalMs > 3600000)
      fail('input.intervalMs must be from 1000 to 3600000')
    if (l.staleAfterMs < 3 * input.intervalMs)
      fail('limits.staleAfterMs must be at least three times input.intervalMs')
  }
  if (open) {
    if (o.input.settings != null) fail('input takes settings or config, not both')
    if (!isObject(o.input.config)) fail('input.config must be an object')
    Policy.checkConfig('inputs', o.input.plugin, o.input.config, fail)
  } else if (o.mode === 'managed') {
    const input = o.input
    const profile = loadCatalog().profiles.find((p) => p.plugin === input.plugin)
    const settings = input.settings ?? {}
    keys(settings, Object.keys(profile.settings), 'settings of input ' + profile.plugin)
    for (const [name, s] of Object.entries(profile.settings)) {
      if (!own(settings, name)) {
        if (s.required) fail(`input ${profile.plugin} needs setting "${name}"`)
        continue
      }
      checkSetting(name, s, settings[name])
    }
    // the fields of the profile, or those the engineer declares
    const declared = profile.fieldsSetting
      ? Object.fromEntries(checkOids(settings[profile.fieldsSetting], fail).map((n) => [n, {}]))
      : profile.fields
    rules = rules.map((r) => {
      if (r.measurement !== profile.measurement)
        fail(`input ${profile.plugin} has no measurement "${r.measurement ?? ''}"`)
      const tags = r.identityTags ?? []
      for (const t of profile.requiredIdentityTags)
        if (!tags.includes(t)) fail(`measurement ${r.measurement} needs identity tag "${t}"`)
      for (const t of tags)
        if (profile.volatileTags.includes(t))
          fail(`tag "${t}" of ${r.measurement} changes and cannot identify a point`)
      const fields = {}
      for (const [name, f] of Object.entries(r.fields ?? {})) {
        if (!own(declared, name)) fail(`input ${profile.plugin} has no supported field "${name}"`)
        if (!isObject(f)) fail(`field ${name} of ${r.measurement} must be an object`)
        fields[name] = merge(declared[name], f)
      }
      return { ...r, fields }
    })
  } else if (o.mode === 'external') {
    if (o.input !== undefined && o.input !== null) fail('an external connection has no input')
    if (rules.length === 0) fail('an external connection needs mapping.rules')
  } else fail(`unsupported mode "${o.mode ?? ''}"`)

  const seen = new Set()
  for (const r of rules) {
    if (!isText(r.measurement) || r.measurement === '') fail('a mapping rule has no measurement')
    if (seen.has(r.measurement)) fail(`measurement "${r.measurement}" has two rules`)
    seen.add(r.measurement)
    const tags = r.identityTags ?? []
    if (!Array.isArray(tags) || tags.some((t) => !isText(t) || t === '') || new Set(tags).size !== tags.length)
      fail(`measurement ${r.measurement}: empty or repeated identity tag`)
    if (r.measurement === ANY && !open) fail('a mapping rule for any measurement needs an input with a config')
    if (tags.includes(ANY) && (!open || tags.length > 1))
      fail(`measurement ${r.measurement}: identity tag "${ANY}" stands alone and needs an input with a config`)
    if (tags.includes(ROUTE_TAG)) fail(`tag "${ROUTE_TAG}" is reserved`)
    const fields = isObject(r.fields) ? Object.entries(r.fields) : []
    if (fields.length === 0) fail(`measurement ${r.measurement} has no fields`)
    for (const [name, f] of fields) {
      if (name === '' || (name === ANY && o.mode !== 'external' && !open))
        fail(`measurement ${r.measurement}: unsupported field name "${name}"`)
      checkField(f, `field ${name} of ${r.measurement}`)
    }
  }
  return o
}

const listenerKey = (c) =>
  JSON.stringify([
    c.ipAddressLocalBind ?? '',
    c.localCertFilePath ?? '',
    c.privateKeyFilePath ?? '',
    c.allowTLSv12 !== false,
    c.allowTLSv13 !== false,
  ])

function checkListener(c, warnings) {
  const bind = checkHostPort(c.ipAddressLocalBind ?? '')
  if (!bind || !net.isIP(bind.host))
    fail(`ipAddressLocalBind must be an IP address and port, not "${c.ipAddressLocalBind ?? ''}"`)
  if (!c.localCertFilePath !== !c.privateKeyFilePath) fail('localCertFilePath and privateKeyFilePath go together')
  const loopback = bind.host === '::1' || bind.host.startsWith('127.')
  if (!c.localCertFilePath && !loopback)
    warnings.push(
      'A listener that is not on loopback needs a certificate and key, unless the node allows plain HTTP behind a TLS proxy.'
    )
  if (c.localCertFilePath && c.allowTLSv12 === false && c.allowTLSv13 === false)
    fail('TLS 1.2 or 1.3 must be allowed')
  for (const a of c.ipAddresses ?? [])
    if (!isText(a) || !net.isIP(a)) fail(`ipAddresses: "${a}" is not an IP address`)
  if (!c.username || !c.password)
    warnings.push('The route stays closed while the user name or the password is empty.')
}

// validateConnection checks a connection document. others are the other
// connections of the same driver instance. It returns the errors the driver
// would refuse it for, and warnings.
function validateConnection(connection, others = []) {
  const errors = []
  const warnings = []
  try {
    const c = connection
    if (!Number.isInteger(c.protocolConnectionNumber) || c.protocolConnectionNumber < 1)
      fail('protocolConnectionNumber must be a whole number above zero')
    if (c.commandsEnabled === true) fail('commandsEnabled must be false: this driver has no commands')
    const o = checkOptions(c.options)
    if (o.mode === 'external') {
      checkListener(c, warnings)
      for (const other of others) {
        if (other.enabled !== true || !isExternal(other)) continue
        if (listenerKey(other) !== listenerKey(c))
          fail(
            `the external connections of an instance must agree on the bind address and TLS settings: "${other.name}" differs`
          )
      }
    }
    for (const other of others) {
      if (o.mapping?.namespace && namespaceOf(other) === o.mapping.namespace)
        warnings.push(`Connection "${other.name}" uses the same namespace "${o.mapping.namespace}".`)
    }
  } catch (err) {
    if (!(err instanceof Invalid)) throw err
    errors.push(err.message)
  }
  return { errors, warnings }
}

function optionsOf(c) {
  try {
    const o = JSON.parse(c.options)
    return isObject(o) ? o : {}
  } catch {
    return {}
  }
}
const isExternal = (c) => optionsOf(c).mode === 'external'
const namespaceOf = (c) => optionsOf(c).mapping?.namespace

module.exports = { loadCatalog, validateConnection }
