// Editing model of the options document of a TELEGRAF connection
// (src/telegraf-go/schema/options.schema.json). The form edits this model and
// writes the document back; what it does not show is kept.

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
    o.mapping ??= { namespace: '' }
    o.limits ??= {}
    return o
  } catch {
    return null
  }
}

export function setMode(options, mode, catalog) {
  options.mode = mode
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
