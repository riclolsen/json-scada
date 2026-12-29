/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Which Telegraf plugins and settings a connection may have. It mirrors
// src/telegraf-go/internal/plugins/policy.go and reads the driver's own
// policy.json. The plugins and settings that exist are not known here:
// Telegraf refuses the others.

'use strict'

const fs = require('node:fs')
const path = require('node:path')

const POLICY_FILE = path.join(
  __dirname, '..', '..', '..', '..', 'telegraf-go', 'internal', 'catalog', 'policy.json'
)
const SECRET_KEY = '@secret'
const MAX_DEPTH = 8
const PLUGIN_NAME = /^[a-z][a-z0-9_]{0,63}$/
const SECRET_NAME = /^[A-Za-z0-9_.-]{1,64}$/

const own = (o, k) => Object.prototype.hasOwnProperty.call(o, k)
const isObject = (v) => v !== null && typeof v === 'object' && !Array.isArray(v)

// a setting name as telegraf compares it
const normal = (name) => name.toLowerCase().replace(/[_\-. ]/g, '')

let policy = null
function load() {
  if (policy) return policy
  const p = JSON.parse(fs.readFileSync(POLICY_FILE, 'utf8'))
  const values = {}
  for (const [plugin, rules] of Object.entries(p.values))
    values[plugin] = Object.fromEntries(Object.entries(rules).map(([k, r]) => [normal(k), new RegExp(r.pattern)]))
  policy = {
    denied: p.denied,
    owned: new Set(p.ownedSettings.map(normal)),
    files: new Set(p.deniedSettings.map(normal)),
    secret: new RegExp(p.secretSettings),
    texts: p.secretTexts.map((r) => new RegExp(r)),
    values,
  }
  return policy
}

// checkPlugin calls fail for a plugin that runs commands or works with files.
function checkPlugin(kind, name, fail) {
  if (typeof name !== 'string' || !PLUGIN_NAME.test(name)) fail(`invalid plugin name "${name ?? ''}"`)
  const denied = load().denied[kind]
  if (!own(denied, name)) return
  const what = denied[name] === 'command' ? 'runs commands of the host' : 'works with files of the host'
  fail(`plugin ${kind}.${name} ${what} and is not allowed`)
}

// checkConfig calls fail with the first setting that may not be used.
function checkConfig(kind, plugin, config, fail) {
  checkPlugin(kind, plugin, fail)
  const { owned, files, secret, texts, values } = load()

  function table(t, rules, depth) {
    if (depth > MAX_DEPTH) fail('the settings are nested too deep')
    const seen = new Set()
    for (const [k, v] of Object.entries(t)) {
      // eslint-disable-next-line no-control-regex
      if (k === '' || Buffer.byteLength(k) > 128 || k[0] === '@' || k.includes('$') || /[\u0000-\u001f\u007f-\u009f]/.test(k))
        fail(`invalid setting name "${k}"`)
      const n = normal(k)
      if (depth === 1 && owned.has(n)) fail(`setting "${k}" is set by the driver`)
      if (files.has(n)) fail(`setting "${k}" names a file or program of the host and is not allowed`)
      if (depth === 1 && seen.has(n)) fail(`setting "${k}" is given twice`)
      seen.add(n)
      value(k, v, rules && own(rules, n) ? rules[n] : null, depth)
    }
  }

  function value(key, v, rule, depth) {
    if (typeof v === 'boolean') return
    if (typeof v === 'number') {
      if (!Number.isFinite(v)) fail(`setting "${key}": invalid number`)
      return
    }
    if (typeof v === 'string') {
      const low = v.toLowerCase()
      if (v !== '' && secret.test(normal(key)))
        fail(`setting "${key}" takes a secret of the host: {"${SECRET_KEY}": "name"}`)
      if (texts.some((r) => r.test(low)))
        fail(
          `setting "${key}" has a credential: put the whole text in the secrets file of the host and use {"${SECRET_KEY}": "name"}`
        )
      if (rule ? !rule.test(low) : low.trim().startsWith('file:'))
        fail(`setting "${key}": value "${v}" is not allowed`)
      return
    }
    if (Array.isArray(v)) {
      if (depth >= MAX_DEPTH) fail('the settings are nested too deep')
      for (const e of v) value(key, e, rule, depth + 1)
      return
    }
    if (!isObject(v)) fail(`setting "${key}" has no value`)
    if (own(v, SECRET_KEY)) {
      const name = v[SECRET_KEY]
      if (Object.keys(v).length !== 1 || typeof name !== 'string' || !SECRET_NAME.test(name))
        fail(
          `setting "${key}": a secret is {"${SECRET_KEY}": "name"}, the name of an entry of the secrets file of the host`
        )
      if (rule) fail(`setting "${key}" cannot be a secret`)
      return
    }
    table(v, null, depth + 1)
  }

  table(config, values[kind + '.' + plugin], 1)
}

module.exports = { checkPlugin, checkConfig }
