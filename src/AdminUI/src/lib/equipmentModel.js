// Editing helpers of equipment models (JSON-SCADA data models) and calls to
// the auth/equipmentModels/* routes. The page edits the specification itself,
// so fields this UI does not show (attribute hints) are kept. The server
// validates and compiles: src/mcp-json-scada-db/src/jsonscada/data-model.ts.

export const FORMAT = 'json-scada-data-model/1'
export const DEFAULT_MAX_AGE = 300
export const BUCKETS = ['1min', '5min', '10min', '15min', '30min', '1h', '1d']
export const PROPERTY_TYPES = ['number', 'text', 'boolean']
export const UNS_CATEGORIES = ['telemetry', 'state', 'kpis']
const NAME = /^[a-z][a-z0-9_]*$/

export const isIdentifier = (v, max = 50) => NAME.test(v || '') && v.length <= max
export const isBound = (a) => a.expression === undefined
export const clone = (v) => JSON.parse(JSON.stringify(v))

export async function modelApi(route, body = {}) {
  const res = await fetch('/Invoke/auth/equipmentModels/' + route, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  const json = await res.json().catch(() => ({}))
  if (!res.ok || json.error) throw new Error(json.error || json.message || 'HTTP ' + res.status)
  return json
}

export const newModel = (template) => ({
  schema: 'models',
  description: '',
  ...clone(template || { name: '', attributes: [] }),
  version: 1,
  properties: clone(template?.properties || []),
  instances: [],
})

// The editable form of a specification from a file, or null when it is not one.
export function parseModel(text) {
  let m
  try {
    m = JSON.parse(text.replace(/^\uFEFF/, ''))
  } catch {
    return null
  }
  const isObject = (v) => !!v && typeof v === 'object' && !Array.isArray(v)
  const objects = (v) => Array.isArray(v) && v.every(isObject)
  if (!isObject(m) || (m.format !== undefined && m.format !== FORMAT) || !objects(m.attributes)) return null
  m.properties ??= []
  m.instances ??= []
  if (!objects(m.properties) || !objects(m.instances)) return null
  if (!m.instances.every((i) => isObject(i.bindings ?? {}) && isObject(i.properties ?? {}))) return null
  for (const i of m.instances) i.bindings ??= {}
  m.schema ??= 'models'
  return m
}

// Drops the fields left empty in a form.
export const compact = (o) =>
  Object.fromEntries(Object.entries(o).filter(([, v]) => v !== '' && v !== null && v !== undefined))

const renameKey = (o, from, to) => {
  if (!o || !Object.hasOwn(o, from)) return
  const v = o[from]
  delete o[from]
  if (to) o[to] = v
}

// Names in an expression are whole words not followed by "(" (functions).
// Exponents such as 1e3 are no names: the word starts after a digit.
const renameInExpressions = (model, from, to) => {
  const re = new RegExp('(?<![A-Za-z0-9_.])' + from + '(?![A-Za-z0-9_]|\\s*\\()', 'g')
  for (const a of model.attributes)
    if (typeof a.expression === 'string') a.expression = a.expression.replace(re, to)
}

// Replaces (or with index -1 appends) an attribute. A new name follows in
// bindings, history anchor and expressions; an attribute that becomes derived
// loses its bindings.
export function setAttribute(model, index, next) {
  const old = model.attributes[index]
  if (!old) return void model.attributes.push(next)
  model.attributes[index] = next
  if (old.name && old.name !== next.name) {
    for (const i of model.instances) renameKey(i.bindings, old.name, next.name)
    if (model.historyAnchor === old.name) model.historyAnchor = next.name
    renameInExpressions(model, old.name, next.name)
  }
  if (!isBound(next)) unbind(model, next.name)
}

function unbind(model, name) {
  for (const i of model.instances) delete i.bindings[name]
  if (model.historyAnchor === name) delete model.historyAnchor
}

export function removeAttribute(model, index) {
  const [old] = model.attributes.splice(index, 1)
  unbind(model, old.name)
}

// Same for a property; values that do not fit a new type are dropped.
export function setProperty(model, index, next) {
  const old = model.properties[index]
  if (!old) return void model.properties.push(next)
  model.properties[index] = next
  if (old.name && old.name !== next.name) {
    for (const i of model.instances) renameKey(i.properties, old.name, next.name)
    renameInExpressions(model, old.name, next.name)
  }
  if (old.type !== next.type)
    for (const i of model.instances) {
      if (!i.properties || !Object.hasOwn(i.properties, next.name)) continue
      const v = propertyValue(next.type, i.properties[next.name])
      if (v === undefined) delete i.properties[next.name]
      else i.properties[next.name] = v
    }
}

export function removeProperty(model, index) {
  const [old] = model.properties.splice(index, 1)
  for (const i of model.instances) renameKey(i.properties, old.name)
}

// A property value of the given type, undefined when empty or not convertible.
export function propertyValue(type, v) {
  if (v === null || v === undefined || v === '') return undefined
  if (type === 'text') return String(v)
  if (type === 'boolean') return typeof v === 'boolean' ? v : { true: true, false: false }[String(v)]
  const n = typeof v === 'boolean' ? NaN : Number(v)
  return Number.isFinite(n) ? n : undefined
}

// Columns an attribute or property may not be named after.
const RESERVED = ['asset_id', 'parent', 'description', 'time', 'invalid', 'missing']
export const nameProblem = (model, name, self) =>
  !isIdentifier(name) ? 'identifier'
  : RESERVED.includes(name) ? 'reserved'
  : [...model.attributes, ...model.properties].some((x) => x !== self && x.name === name) ? 'duplicate'
  : ''
