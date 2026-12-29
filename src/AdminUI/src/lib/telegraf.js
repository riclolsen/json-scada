// Editing model of the options document of a TELEGRAF connection
// (src/telegraf-go/schema/options.schema.json). The form edits this model and
// writes the document back; what it does not show is kept.

import { postJson } from './adminList'

// A setting whose value is in the secrets file of the node: {"@secret": "name"}
export const SECRET_KEY = '@secret'

export const DEFAULT_OPTIONS = {
  version: 1,
  mode: 'managed',
  input: { plugin: 'mem', intervalMs: 10000 },
  mapping: { namespace: '' },
  limits: {},
}

const clone = (v) => JSON.parse(JSON.stringify(v))

// null when the text is not an options document
export function parseOptions(text) {
  if (!text) return clone(DEFAULT_OPTIONS)
  try {
    const o = JSON.parse(text)
    if (o === null || typeof o !== 'object' || Array.isArray(o)) return null
    if (o.mode === 'output') {
      o.output ??= { plugin: '' }
      o.source ??= newSource()
    } else o.mapping ??= { namespace: '' }
    o.limits ??= {}
    return o
  } catch {
    return null
  }
}

const newSource = () => ({ group1: [], tags: [], intervalMs: 5000, measurement: 'jsonscada' })

export function setMode(options, mode, catalog) {
  options.mode = mode
  if (mode === 'output') {
    delete options.input
    delete options.mapping
    options.limits = {}
    options.output = { plugin: '', config: {} }
    options.source = newSource()
    return
  }
  delete options.output
  delete options.source
  options.mapping ??= { namespace: '' }
  if (mode === 'managed') {
    setPlugin(options, catalog?.profiles[0]?.plugin || 'mem', catalog)
  } else {
    delete options.input
    options.mapping.rules = [newRule()]
  }
}

// another input has other settings, measurement and fields
export function setPlugin(options, plugin, catalog) {
  options.input = { plugin, intervalMs: options.input?.intervalMs || 10000 }
  delete options.mapping.rules
  const profile = profileOf(catalog, plugin)
  const settings = {}
  for (const [name, s] of Object.entries(profile?.settings || {}))
    if (s.required) settings[name] = s.type === 'oidList' ? [] : ''
  if (Object.keys(settings).length) options.input.settings = settings
}

// any plugin of the installed Telegraf, with its own settings
export function setAnyInput(options, plugin) {
  options.input = { plugin, intervalMs: options.input?.intervalMs || 10000, config: {} }
  delete options.mapping.rules
}

export const isAnyInput = (options) => options?.mode === 'managed' && options.input?.config != null

export function profileOf(catalog, plugin) {
  return catalog?.profiles.find((p) => p.plugin === plugin)
}

// an empty value removes the setting: the input then uses its default
export function setSetting(options, name, value) {
  const settings = { ...(options.input.settings || {}) }
  if (value === '' || value === null || value === undefined) delete settings[name]
  else settings[name] = value
  if (Object.keys(settings).length) options.input.settings = settings
  else delete options.input.settings
}

export function selectedFields(options, profile) {
  const rule = options.mapping.rules?.[0]
  return rule ? Object.keys(rule.fields) : profile?.defaultFields || []
}

// selecting exactly the default fields stores no rule
export function setFields(options, profile, names) {
  const old = options.mapping.rules?.[0]?.fields || {}
  const tags = options.mapping.rules?.[0]?.identityTags || profile.requiredIdentityTags
  const unchanged =
    names.length === profile.defaultFields.length &&
    profile.defaultFields.every((f) => names.includes(f)) &&
    Object.values(old).every((f) => Object.keys(f).length === 0) &&
    tags.length === profile.requiredIdentityTags.length
  if (unchanged || names.length === 0) {
    delete options.mapping.rules
    return
  }
  options.mapping.rules = [
    {
      measurement: profile.measurement,
      identityTags: tags,
      fields: Object.fromEntries(names.map((n) => [n, old[n] || {}])),
    },
  ]
}

export function newRule() {
  return { measurement: '', identityTags: ['host'], fields: {} }
}

// Mapping rules with the metrics of a preview: the types can then be changed
// and the tags that do not identify a point taken out.
export function rulesOf(rows) {
  const rules = {}
  const keys = {}
  for (const row of rows) {
    if (!row.type) continue
    const rule = (rules[row.measurement] ||= { measurement: row.measurement, identityTags: [], fields: {} })
    rule.fields[row.field] ||= { type: row.type }
    ;(keys[row.measurement] ||= new Set()).add(JSON.stringify(Object.keys(row.tags || {}).sort()))
  }
  // a metric without one of the tags would be left out
  for (const [name, sets] of Object.entries(keys))
    rules[name].identityTags = sets.size === 1 ? JSON.parse([...sets][0]) : ['*']
  return Object.values(rules)
}

// "1, 0" are numbers and "on, open" texts
export function parseTrueValues(text) {
  const items = String(text)
    .split(',')
    .map((s) => s.trim())
    .filter((s) => s !== '')
  if (items.length === 0) return undefined
  return items.every((s) => Number.isFinite(Number(s))) ? items.map(Number) : items
}

// The outputs.http block of a stock agent. The password is never included.
export function agentOutput(connection, host) {
  const bind = String(connection.ipAddressLocalBind || '')
  const port = bind.slice(bind.lastIndexOf(':') + 1) || '51940'
  const tls = !!connection.localCertFilePath
  const quote = (s) => JSON.stringify(String(s || ''))
  return [
    '[[outputs.http]]',
    `  url = ${quote(`${tls ? 'https' : 'http'}://${host}:${port}/telegraf/v1/connections/${connection.protocolConnectionNumber}/write`)}`,
    '  method = "POST"',
    '  timeout = "5s"',
    `  username = ${quote(connection.username)}`,
    '  password = "${JSONSCADA_PASSWORD}"',
    ...(tls ? ['  tls_ca = "/etc/telegraf/jsonscada-ca.pem"'] : []),
    '  metric_batch_size = 100',
    '  data_format = "json"',
    '  json_timestamp_units = "1ms"',
    '  use_batch_format = true',
    '  non_retryable_statuscodes = [400, 413, 415, 422]',
    '',
  ].join('\n')
}

// What the driver told of the plugins, by instance, kind and name.
const answers = new Map()

// askPlugins gives { version, plugins, refused } of a kind of plugin, or the
// description of one, as the active driver node reads them from its Telegraf.
export async function askPlugins(instance, kind, plugin = '') {
  const key = [instance, kind, plugin].join('/')
  if (!answers.has(key)) {
    const json = await postJson('/Invoke/auth/telegrafPlugins', { protocolDriverInstanceNumber: instance, kind, plugin })
    if (json.error) throw new Error(String(json.error))
    answers.set(key, json)
  }
  return answers.get(key)
}
// the executable may be another one after an upgrade
export const forgetPlugins = () => answers.clear()

const isObject = (v) => v !== null && typeof v === 'object' && !Array.isArray(v)
const isSecretRef = (v) => isObject(v) && SECRET_KEY in v

// The control for a setting. A value the described type does not take, as one
// written by hand, is edited as JSON.
export function editorOf(setting, value) {
  if (isSecretRef(value)) return 'secret'
  const simple = (v) => ['string', 'number'].includes(typeof v) || isSecretRef(v)
  const unset = value === undefined
  switch (setting.type) {
    case 'table':
      return unset || isObject(value) ? 'table' : 'json'
    case 'tables':
      return unset || (Array.isArray(value) && value.every(isObject)) ? 'tables' : 'json'
    case 'list':
      if (!['string', 'int', 'float'].includes(setting.item)) return 'json'
      return unset || (Array.isArray(value) && value.every(simple)) ? 'list' : 'json'
    case 'bool':
      return unset || typeof value === 'boolean' ? 'bool' : 'json'
    case 'unknown':
      if (setting.secret && unset) return 'secret'
      return isObject(value) || Array.isArray(value) ? 'json' : 'value'
  }
  if (setting.secret && unset) return 'secret'
  if (!unset && !['string', 'number'].includes(typeof value)) return 'json'
  const long = (setting.sample || '').includes('\\n') || String(value ?? '').includes('\n')
  return setting.type === 'string' && long ? 'text' : 'value'
}

// Settings of a table that its description does not have. They are lists or
// tables as their values are.
export function otherSettings(settings, config, added) {
  const known = new Set(settings.map((s) => s.name))
  return [...new Set([...Object.keys(config), ...added])]
    .filter((name) => !known.has(name))
    .map((name) => ({ name, type: 'unknown', other: true }))
}

// a secret in a list is written @secret:name
export const itemText = (v) => (isSecretRef(v) ? `${SECRET_KEY}:${v[SECRET_KEY]}` : String(v))

// null when a list of numbers gets something else
export function parseItems(type, texts) {
  const items = texts.map((x) => {
    const text = String(x).trim()
    if (text.startsWith(SECRET_KEY + ':')) return { [SECRET_KEY]: text.slice(SECRET_KEY.length + 1).trim() }
    return type === 'string' ? text : text === '' ? NaN : Number(text)
  })
  return items.some((x) => Number.isNaN(x)) ? null : items
}

// A value without a known type is JSON when it reads as such, or else a text.
export function parseValue(type, text) {
  if (text === '') return undefined
  if (type === 'int' || type === 'float') return Number.isFinite(Number(text)) ? Number(text) : undefined
  if (type === 'string') return text
  try {
    return JSON.parse(text) ?? undefined
  } catch {
    return text
  }
}

export function looseText(value) {
  if (value === undefined) return ''
  if (typeof value !== 'string') return JSON.stringify(value)
  return parseValue('unknown', value) === value ? value : JSON.stringify(value)
}

export function sampleText(setting) {
  if (!setting.sample) return ''
  try {
    const v = JSON.parse(setting.sample)
    return Array.isArray(v) ? v.map(String).join(', ') : String(v)
  } catch {
    return ''
  }
}
