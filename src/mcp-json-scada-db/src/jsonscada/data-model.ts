/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify it
 * under the terms of the GNU General Public License as published by the Free
 * Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but WITHOUT
 * ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or
 * FITNESS FOR A PARTICULAR PURPOSE. See the GNU General Public License for
 * more details.
 *
 * You should have received a copy of the GNU General Public License along
 * with this program. If not, see <http://www.gnu.org/licenses/>.
 */

// Deterministic compiler of JSON-SCADA data models (equipment types with
// tag-bound and derived attributes) into PostgreSQL views over the historian
// tables public.realtime_data and public.hist. Pure code without database
// access or imports, so it can be tested and reused on its own.

export const MODEL_FORMAT = 'json-scada-data-model/1'

export type PropertyType = 'number' | 'text' | 'boolean'
export type UnsCategory = 'telemetry' | 'state' | 'kpis'

export interface ModelProperty {
  name: string
  type: PropertyType
  description?: string
}

export interface ModelAttribute {
  name: string
  description?: string
  unit?: string
  // Discovery hints for matching points: description keywords and point units.
  hints?: { keywords?: string[]; units?: string[] }
  // Bound attributes read a tag; derived attributes compute an expression.
  expression?: string
  // Conversion of bound values: value * scale + offset.
  scale?: number
  offset?: number
  // Bound values older than this are treated as missing (realtime freshness
  // and history carry-forward limit). Defaults to the model's maxAgeSeconds.
  maxAgeSeconds?: number
  // A missing required bound attribute marks the row invalid. Default true.
  required?: boolean
  // A discrete state stored on change (position, running, mode): aggregates
  // carry in the value from before each bucket and count state changes.
  state?: boolean
  // A derived attribute that must stay near a constant, as the difference of
  // two sensors of the same quantity: the alarm-analytics service looks for
  // drift in it. The views do not change.
  residual?: boolean
  // Unified Namespace (src/uns-publisher): message that carries the attribute
  // (default "state" for states, else "telemetry"), smallest change published
  // in the attribute's unit, and false to leave the attribute out.
  category?: UnsCategory
  deadband?: number
  publish?: boolean
}

export interface ModelInstance {
  assetId: string
  parent?: string
  description?: string
  // Unified Namespace: ISA-95 path below the enterprise ("site/area/line") and
  // last topic segment (default the normalized assetId).
  unsPath?: string
  unsName?: string
  properties?: Record<string, number | string | boolean | null>
  bindings: Record<string, string>
}

export interface DataModel {
  format?: string
  name: string
  schema?: string
  version: number
  description?: string
  maxAgeSeconds?: number
  historyAnchor?: string
  // Bucket sizes of the aggregate views, e.g. ["15min", "1h", "1d"].
  aggregates?: string[]
  // Publish the instances to the Unified Namespace (src/uns-publisher).
  uns?: { enabled?: boolean }
  properties?: ModelProperty[]
  attributes: ModelAttribute[]
  instances: ModelInstance[]
}

export interface Issue {
  path: string
  message: string
}

export interface CompiledView {
  role: 'model' | 'assets' | 'realtime' | 'history' | 'aggregate'
  bucket?: string
  schema: string
  name: string
  query: string
  columns: string[]
}

export interface CompiledModel {
  schema: string
  name: string
  views: CompiledView[]
  anchor: string
}

const NAME = /^[a-z][a-z0-9_]*$/
const RESERVED = new Set(['asset_id', 'parent', 'description', 'time', 'invalid', 'missing'])
const FUNCTIONS: Record<string, [number, number]> = {
  abs: [1, 1], sqrt: [1, 1], ln: [1, 1], exp: [1, 1], power: [2, 2],
  sign: [1, 1], floor: [1, 1], ceil: [1, 1], least: [2, 16], greatest: [2, 16],
}
const SUFFIXES = ['_model', '_assets', '_realtime', '_history']
// Aggregate bucket names and their intervals. Buckets are aligned to UTC and
// use fixed durations: '1 day' would follow the session time zone's daylight
// saving changes in timestamptz arithmetic.
export const BUCKETS: Record<string, string> = {
  '1min': '1 minute', '5min': '5 minutes', '10min': '10 minutes', '15min': '15 minutes',
  '30min': '30 minutes', '1h': '1 hour', '1d': '24 hours',
}
const AGGREGATE_SUFFIXES = ['avg', 'min', 'max', 'last', 'seconds']
export const MAX_INSTANCES = 5000
// Derived attributes inline the SQL of the attributes they reference, so
// repeated references grow the SQL geometrically: cap each expression and view.
export const MAX_EXPRESSION_SQL = 100_000
export const MAX_VIEW_SQL = 2_000_000
const own = (o: object, key: string) => Object.hasOwn(o, key)
const DEFAULT_MAX_AGE = 300

// ---------- Unified Namespace topics ----------
// Topic rules shared with src/uns-publisher/lib/topics.js: change both together.

const UNS_CATEGORIES = ['telemetry', 'state', 'kpis']
const UNS_SEGMENT = /^[a-z0-9][a-z0-9_-]{0,63}$/
const UNS_RESERVED = new Set([
  'telemetry', 'state', 'kpis', 'alarms', 'events', 'meta', 'status', 'info', 'command', 'setpoint',
])
const UNS_MAX_LEVELS = 8
// Members of a message besides the attributes.
const UNS_RESERVED_ATTRIBUTES = new Set(['timestamp', 'historical'])

// Default last topic segment of an asset.
export const unsNameOf = (inst: Pick<ModelInstance, 'assetId' | 'unsName'>): string =>
  inst.unsName ?? inst.assetId.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase()
    .replace(/[^a-z0-9_-]+/g, '_').replace(/^[_-]+/, '').slice(0, 64)

function unsSegmentProblem(segment: string): string {
  if (!UNS_SEGMENT.test(segment)) return `segment "${segment}" must have lowercase letters, digits, "_" or "-", start with a letter or digit and have at most 64 characters`
  return UNS_RESERVED.has(segment) ? `segment "${segment}" is a reserved topic name` : ''
}

export function unsPathProblem(path: string): string {
  const segments = path.split('/')
  if (segments.length > UNS_MAX_LEVELS) return `must have at most ${UNS_MAX_LEVELS} levels`
  return segments.map(unsSegmentProblem).find((p) => p) ?? ''
}

// Topic of an asset below the enterprise, or null when it has no usable path.
export function unsTopic(inst: ModelInstance): string | null {
  if (typeof inst.unsPath !== 'string' || unsPathProblem(inst.unsPath)) return null
  const name = unsNameOf(inst)
  return unsSegmentProblem(name) ? null : `${inst.unsPath}/${name}`
}

// ---------- SQL literals and identifiers ----------

export const ident = (name: string) => `"${name.replaceAll('"', '""')}"`
// Standard-conforming string literal (the PostgreSQL default since 9.1).
export const literal = (value: string) => `'${value.replaceAll("'", "''")}'`
const num = (value: number) => {
  if (!Number.isFinite(value)) throw new Error('non-finite number')
  return `${value}::double precision`
}

// ---------- expressions ----------

type Node =
  | { kind: 'num'; value: number }
  | { kind: 'ref'; name: string }
  | { kind: 'neg'; arg: Node }
  | { kind: 'bin'; op: '+' | '-' | '*' | '/' | '^'; left: Node; right: Node }
  | { kind: 'call'; name: string; args: Node[] }

function tokenize(text: string): string[] {
  const tokens: string[] = []
  const re = /\s*(?:(\d+(?:\.\d*)?(?:[eE][+-]?\d+)?|\.\d+(?:[eE][+-]?\d+)?)|([A-Za-z_][A-Za-z0-9_]*)|([-+*/^(),]))/y
  let pos = 0
  while (pos < text.length) {
    if (/^\s*$/.test(text.slice(pos))) break
    re.lastIndex = pos
    const m = re.exec(text)
    if (!m) throw new Error(`unexpected character at position ${pos + 1}`)
    tokens.push(m[1] ?? m[2] ?? m[3])
    pos = re.lastIndex
  }
  return tokens
}

export function parseExpression(text: string): Node {
  if (text.length > 2000) throw new Error('expression longer than 2000 characters')
  const tokens = tokenize(text)
  let i = 0
  const peek = () => tokens[i]
  const take = (expected?: string) => {
    const t = tokens[i]
    if (t === undefined) throw new Error('unexpected end of expression')
    if (expected !== undefined && t !== expected) throw new Error(`expected "${expected}" but found "${t}"`)
    i++
    return t
  }
  let depth = 0
  const nest = <T>(f: () => T): T => {
    if (++depth > 64) throw new Error('expression nested too deeply')
    try { return f() } finally { depth-- }
  }
  // expr := term (('+'|'-') term)*; term := unary (('*'|'/') unary)*
  // unary := '-' unary | power; power := primary ('^' unary)?
  const expr = (): Node => nest(() => {
    let left = term()
    while (peek() === '+' || peek() === '-') {
      const op = take() as '+' | '-'
      left = { kind: 'bin', op, left, right: term() }
    }
    return left
  })
  const term = (): Node => {
    let left = unary()
    while (peek() === '*' || peek() === '/') {
      const op = take() as '*' | '/'
      left = { kind: 'bin', op, left, right: unary() }
    }
    return left
  }
  const unary = (): Node => nest(() => {
    if (peek() === '-') { take(); return { kind: 'neg', arg: unary() } }
    if (peek() === '+') { take(); return unary() }
    const base = primary()
    if (peek() === '^') { take(); return { kind: 'bin', op: '^', left: base, right: unary() } }
    return base
  })
  const primary = (): Node => {
    const t = take()
    if (t === '(') { const e = expr(); take(')'); return e }
    if (/^[\d.]/.test(t)) {
      const value = Number(t)
      if (!Number.isFinite(value)) throw new Error(`invalid number "${t}"`)
      return { kind: 'num', value }
    }
    if (/^[A-Za-z_]/.test(t)) {
      if (peek() === '(') {
        const name = t.toLowerCase()
        const arity = own(FUNCTIONS, name) ? FUNCTIONS[name] : undefined
        if (!arity) throw new Error(`unknown function "${t}" (allowed: ${Object.keys(FUNCTIONS).join(', ')})`)
        take('(')
        const args: Node[] = []
        if (peek() !== ')') {
          args.push(expr())
          while (peek() === ',') { take(); args.push(expr()) }
        }
        take(')')
        if (args.length < arity[0] || args.length > arity[1]) {
          throw new Error(`${name} takes ${arity[0] === arity[1] ? arity[0] : `${arity[0]} to ${arity[1]}`} arguments`)
        }
        return { kind: 'call', name, args }
      }
      return { kind: 'ref', name: t }
    }
    throw new Error(`unexpected "${t}"`)
  }
  const node = expr()
  if (i < tokens.length) throw new Error(`unexpected "${tokens[i]}"`)
  return node
}

export function references(node: Node, out = new Set<string>()): Set<string> {
  switch (node.kind) {
    case 'ref': out.add(node.name); break
    case 'neg': references(node.arg, out); break
    case 'bin': references(node.left, out); references(node.right, out); break
    case 'call': node.args.forEach((a) => references(a, out)); break
  }
  return out
}

// Domain errors (sqrt or ln of a negative, fractional power of a negative,
// division by zero) and exp or power results beyond double precision would
// fail the whole query: they yield NULL (overflow) or 0 (underflow). Sums,
// differences, products and quotients beyond ±1.8e308 still raise an error.
function toSql(node: Node, env: Map<string, string>): string {
  const sql = toSqlRaw(node, env)
  if (sql.length > MAX_EXPRESSION_SQL) {
    throw new Error(`expression too complex: its SQL exceeds ${MAX_EXPRESSION_SQL} characters (each reference to a derived attribute repeats its SQL)`)
  }
  return sql
}

function toSqlRaw(node: Node, env: Map<string, string>): string {
  switch (node.kind) {
    case 'num': return num(node.value)
    case 'ref': {
      const sql = env.get(node.name)
      if (sql === undefined) throw new Error(`unknown name "${node.name}"`)
      return sql
    }
    case 'neg': return `(-${toSql(node.arg, env)})`
    case 'bin': {
      const a = toSql(node.left, env)
      const b = toSql(node.right, env)
      if (node.op === '/') return `(${a} / NULLIF(${b}, 0))`
      if (node.op === '^') return powerSql(a, b)
      return `(${a} ${node.op} ${b})`
    }
    case 'call': {
      const args = node.args.map((a) => toSql(a, env))
      const [x] = args
      switch (node.name) {
        case 'sqrt': return `sqrt(CASE WHEN ${x} >= 0 THEN ${x} END)`
        case 'ln': return `ln(CASE WHEN ${x} > 0 THEN ${x} END)`
        case 'exp': return `(CASE WHEN ${x} > 709 THEN NULL WHEN ${x} < -708 THEN 0::double precision ELSE exp(${x}) END)`
        case 'power': return powerSql(args[0], args[1])
        case 'least': case 'greatest':
          // PostgreSQL ignores NULL arguments; a missing input must stay missing.
          return `CASE WHEN ${args.map((a) => `${a} IS NOT NULL`).join(' AND ')} THEN ${node.name}(${args.join(', ')}) END`
        default: return `${node.name}(${args.join(', ')})`
      }
    }
  }
}

// The magnitude test runs in numeric, where b * ln|a| cannot overflow.
const powerSql = (a: string, b: string) => {
  const magnitude = `${b}::numeric * ln(abs(${a}))::numeric`
  return `(CASE WHEN ${a} = 0 AND ${b} < 0 THEN NULL WHEN ${a} < 0 AND ${b} <> trunc(${b}) THEN NULL`
    + ` WHEN ${a} = 0 OR ${b} = 0 THEN ${a} ^ ${b} WHEN ${magnitude} > 709 THEN NULL`
    + ` WHEN ${magnitude} < -708 THEN 0::double precision ELSE ${a} ^ ${b} END)`
}

// ---------- validation ----------

const isObject = (v: unknown): v is Record<string, unknown> =>
  typeof v === 'object' && v !== null && !Array.isArray(v)

export interface ValidateOptions {
  // A library template: a model without instances, not compiled as is.
  template?: boolean
}

export function validateModel(input: unknown, options: ValidateOptions = {}): { model?: DataModel; errors: Issue[]; warnings: Issue[] } {
  const errors: Issue[] = []
  const warnings: Issue[] = []
  const err = (path: string, message: string): void => { errors.push({ path, message }) }
  const warn = (path: string, message: string): void => { warnings.push({ path, message }) }
  if (!isObject(input)) return { errors: [{ path: '', message: 'the model must be a JSON object' }], warnings }
  const m = input as unknown as DataModel

  if (m.format !== undefined && m.format !== MODEL_FORMAT) err('format', `must be "${MODEL_FORMAT}"`)
  const schema = m.schema ?? 'models'
  if (typeof schema !== 'string' || !NAME.test(schema) || schema.length > 63) {
    err('schema', 'must be a lowercase identifier (letters, digits, underscore; starting with a letter)')
  } else if (schema === 'public' || schema.startsWith('pg_') || schema === 'information_schema') {
    err('schema', 'use a dedicated schema such as "models", not a system or the public schema')
  }
  if (typeof m.name !== 'string' || !NAME.test(m.name) || m.name.length > 63 - '_realtime'.length) {
    err('name', `must be a lowercase identifier of at most ${63 - '_realtime'.length} characters`)
  }
  if (!Number.isInteger(m.version) || m.version < 1) err('version', 'must be a positive integer')
  if (m.description !== undefined && typeof m.description !== 'string') err('description', 'must be a string')
  const ageOk = (v: unknown) => v === undefined || (Number.isInteger(v) && (v as number) >= 1 && (v as number) <= 31 * 86400)
  if (!ageOk(m.maxAgeSeconds)) err('maxAgeSeconds', 'must be a whole number of seconds from 1 to 2678400 (31 days)')

  if (m.uns !== undefined && (!isObject(m.uns) || (m.uns.enabled !== undefined && typeof m.uns.enabled !== 'boolean'))) {
    err('uns', 'must be an object with an optional boolean "enabled"')
  }
  const unsEnabled = isObject(m.uns) && m.uns.enabled === true

  const columns = new Set<string>()
  const claim = (path: string, column: string) => {
    if (RESERVED.has(column)) err(path, `"${column}" is a reserved column name`)
    else if (columns.has(column)) err(path, `column "${column}" is defined twice`)
    columns.add(column)
  }

  const props = m.properties ?? []
  if (!Array.isArray(props)) err('properties', 'must be an array')
  const propTypes = new Map<string, PropertyType>()
  if (Array.isArray(props)) props.forEach((p, i) => {
    const path = `properties[${i}]`
    if (!isObject(p) || typeof p.name !== 'string' || !NAME.test(p.name) || p.name.length > 50) {
      return err(path, 'needs a lowercase identifier "name" of at most 50 characters')
    }
    if (!['number', 'text', 'boolean'].includes(p.type)) return err(`${path}.type`, 'must be number, text or boolean')
    claim(`${path}.name`, p.name)
    propTypes.set(p.name, p.type)
  })

  if (!Array.isArray(m.attributes) || m.attributes.length === 0) {
    err('attributes', 'must be a non-empty array')
  }
  const attrs = Array.isArray(m.attributes) ? m.attributes : []
  const bound: ModelAttribute[] = []
  const known = new Map<string, 'bound' | 'derived'>()
  for (const [name, type] of propTypes) if (type === 'number') known.set(name, 'bound')
  attrs.forEach((a, i) => {
    const path = `attributes[${i}]`
    if (!isObject(a) || typeof a.name !== 'string' || !NAME.test(a.name) || a.name.length > 50) {
      return err(path, 'needs a lowercase identifier "name" of at most 50 characters')
    }
    claim(`${path}.name`, a.name)
    if (!ageOk(a.maxAgeSeconds)) err(`${path}.maxAgeSeconds`, 'must be a whole number of seconds from 1 to 2678400 (31 days)')
    for (const key of ['scale', 'offset'] as const) {
      if (a[key] !== undefined && (typeof a[key] !== 'number' || !Number.isFinite(a[key]))) err(`${path}.${key}`, 'must be a finite number')
    }
    if (a.required !== undefined && typeof a.required !== 'boolean') err(`${path}.required`, 'must be a boolean')
    if (a.state !== undefined && typeof a.state !== 'boolean') err(`${path}.state`, 'must be a boolean')
    if (a.residual !== undefined && typeof a.residual !== 'boolean') err(`${path}.residual`, 'must be a boolean')
    else if (a.residual && a.expression === undefined) err(`${path}.residual`, 'applies only to derived attributes')
    if (a.unit !== undefined && typeof a.unit !== 'string') err(`${path}.unit`, 'must be a string')
    if (a.category !== undefined && !UNS_CATEGORIES.includes(a.category)) err(`${path}.category`, `must be one of ${UNS_CATEGORIES.join(', ')}`)
    if (a.deadband !== undefined && !(typeof a.deadband === 'number' && Number.isFinite(a.deadband) && a.deadband >= 0)) err(`${path}.deadband`, 'must be a number not below 0')
    if (a.publish !== undefined && typeof a.publish !== 'boolean') err(`${path}.publish`, 'must be a boolean')
    if (unsEnabled && a.publish !== false && UNS_RESERVED_ATTRIBUTES.has(a.name)) {
      err(`${path}.name`, `"${a.name}" is reserved in Unified Namespace messages: rename it or set "publish" to false`)
    }
    if (a.hints !== undefined) {
      const list = (v: unknown) => v === undefined || (Array.isArray(v) && v.every((x) => typeof x === 'string' && x.length > 0))
      if (!isObject(a.hints) || !list(a.hints.keywords) || !list(a.hints.units)) {
        err(`${path}.hints`, 'must be an object with optional "keywords" and "units" string arrays')
      }
    }
    if (a.expression === undefined) {
      bound.push(a)
      claim(`${path}.name`, `${a.name}_time`)
      claim(`${path}.name`, `${a.name}_tag`)
      for (const suffix of AGGREGATE_SUFFIXES) claim(`${path}.name`, `${a.name}_${suffix}`)
      if (a.state) claim(`${path}.name`, `${a.name}_changes`)
      known.set(a.name, 'bound')
      return
    }
    if (typeof a.expression !== 'string') return err(`${path}.expression`, 'must be a string')
    if (a.state) err(`${path}.state`, 'applies only to tag-bound attributes')
    for (const key of ['scale', 'offset', 'maxAgeSeconds', 'required'] as const) {
      if (a[key] !== undefined) warn(`${path}.${key}`, 'is ignored on a derived attribute')
    }
    try {
      const refs = references(parseExpression(a.expression))
      for (const ref of refs) {
        if (!known.has(ref)) {
          const kind = propTypes.has(ref) ? 'a non-numeric property' : 'not a bound attribute, numeric property or earlier derived attribute'
          err(`${path}.expression`, `"${ref}" is ${kind}`)
        }
      }
    } catch (e) {
      err(`${path}.expression`, (e as Error).message)
    }
    known.set(a.name, 'derived')
  })
  if (attrs.length && bound.length === 0) err('attributes', 'at least one attribute must be bound to tags')

  if (m.aggregates !== undefined) {
    if (!Array.isArray(m.aggregates)) err('aggregates', 'must be an array of bucket names')
    else m.aggregates.forEach((b, i) => {
      if (typeof b !== 'string' || !own(BUCKETS, b)) err(`aggregates[${i}]`, `must be one of ${Object.keys(BUCKETS).join(', ')}`)
      else if (m.aggregates!.indexOf(b) !== i) err(`aggregates[${i}]`, `bucket "${b}" is listed twice`)
    })
  }

  const anchor = m.historyAnchor ?? bound.find((a) => a.required !== false)?.name ?? bound[0]?.name
  if (m.historyAnchor !== undefined && !bound.some((a) => a.name === m.historyAnchor)) {
    err('historyAnchor', 'must name a bound attribute')
  }

  if (options.template) {
    if (m.instances !== undefined && (!Array.isArray(m.instances) || m.instances.length)) err('instances', 'a template has no instances')
  } else if (!Array.isArray(m.instances) || m.instances.length === 0) err('instances', 'must be a non-empty array')
  const instances = Array.isArray(m.instances) ? m.instances : []
  if (instances.length > MAX_INSTANCES) err('instances', `at most ${MAX_INSTANCES} instances per model`)
  const ids = new Set<string>()
  const tagUse = new Map<string, string>()
  const topics = new Map<string, string>()
  instances.forEach((inst, i) => {
    const path = `instances[${i}]`
    if (!isObject(inst)) return err(path, 'must be an object')
    const str = (v: unknown) => typeof v === 'string' && v.length > 0 && v.length <= 200 && !v.includes('\0')
    if (!str(inst.assetId)) return err(`${path}.assetId`, 'must be a non-empty string of at most 200 characters')
    if (ids.has(inst.assetId)) err(`${path}.assetId`, `duplicate asset "${inst.assetId}"`)
    ids.add(inst.assetId)
    if (inst.parent !== undefined && !str(inst.parent)) err(`${path}.parent`, 'must be a non-empty string')
    if (inst.description !== undefined && (typeof inst.description !== 'string' || inst.description.includes('\0'))) {
      err(`${path}.description`, 'must be a string')
    }
    if (inst.unsPath !== undefined) {
      const problem = typeof inst.unsPath === 'string' ? unsPathProblem(inst.unsPath) : 'must be a string'
      if (problem) err(`${path}.unsPath`, problem)
    } else if (unsEnabled) warn(`${path}.unsPath`, 'missing: the asset is not published to the Unified Namespace')
    if (inst.unsName !== undefined && typeof inst.unsName !== 'string') err(`${path}.unsName`, 'must be a string')
    else if (inst.unsName !== undefined || inst.unsPath !== undefined) {
      const problem = unsSegmentProblem(unsNameOf(inst))
      if (problem) err(`${path}.unsName`, problem)
      const topic = unsTopic(inst)
      const other = topic && topics.get(topic)
      if (other) err(`${path}.unsPath`, `topic "${topic}" is already used by asset "${other}"`)
      else if (topic) topics.set(topic, inst.assetId)
    }
    const values = inst.properties ?? {}
    if (!isObject(values)) err(`${path}.properties`, 'must be an object')
    else for (const [key, v] of Object.entries(values)) {
      const type = propTypes.get(key)
      if (!type) { err(`${path}.properties.${key}`, 'is not a declared property'); continue }
      if (v === null) continue
      const ok = type === 'text' ? typeof v === 'string' && !v.includes('\0')
        : type === 'number' ? typeof v === 'number' && Number.isFinite(v) : typeof v === 'boolean'
      if (!ok) err(`${path}.properties.${key}`, `must be a ${type} or null`)
    }
    if (!isObject(inst.bindings)) return err(`${path}.bindings`, 'must be an object of attribute name to tag')
    for (const [key, tag] of Object.entries(inst.bindings)) {
      const kind = known.get(key)
      if (kind !== 'bound' || propTypes.has(key)) { err(`${path}.bindings.${key}`, 'is not a bound attribute'); continue }
      if (!str(tag)) { err(`${path}.bindings.${key}`, 'must be a tag name'); continue }
      const other = tagUse.get(tag)
      if (other) warn(`${path}.bindings.${key}`, `tag "${tag}" is also bound by ${other}`)
      else tagUse.set(tag, `${inst.assetId}.${key}`)
    }
    for (const a of bound) {
      if (!(a.name in inst.bindings)) {
        warn(`${path}.bindings`, `no tag for ${a.required === false ? 'optional' : 'required'} attribute "${a.name}"${a.required === false ? '' : ': rows will be invalid'}`)
      }
    }
    if (anchor && !(anchor in inst.bindings)) warn(path, `no tag for the history anchor "${anchor}": the asset has no history rows`)
  })

  if (errors.length) return { errors, warnings }
  const model = { ...m, format: MODEL_FORMAT, schema, historyAnchor: anchor, instances: m.instances ?? [] }
  try {
    for (const view of compileModel(model).views) {
      if (view.query.length > MAX_VIEW_SQL) err('attributes', `view ${view.name} compiles to more than ${MAX_VIEW_SQL} characters of SQL`)
    }
  } catch (e) {
    err('attributes', (e as Error).message)
  }
  if (errors.length) return { errors, warnings }
  return { model, errors, warnings }
}

// ---------- compilation ----------

// Columns of a value read from realtime_data: valid status, numeric value and freshness.
function realtimeValue(alias: string, maxAge: number) {
  const j = `${alias}.json_data`
  return `CASE WHEN ${j}->'invalid' = 'false'::jsonb`
    + ` AND jsonb_typeof(${j}->'value') = 'number'`
    + ` AND ${alias}.time_tag >= CURRENT_TIMESTAMP(3) - interval '${maxAge} seconds'`
    + ` AND ${alias}.time_tag <= CURRENT_TIMESTAMP(3)`
    + ` THEN (${j}->>'value')::double precision END`
}

const derivedSql = (a: ModelAttribute, env: Map<string, string>) => {
  try {
    return toSql(parseExpression(a.expression!), env)
  } catch (e) {
    throw new Error(`attribute "${a.name}": ${(e as Error).message}`)
  }
}

const convert = (sql: string, a: ModelAttribute) => {
  let out = sql
  if (a.scale !== undefined && a.scale !== 1) out = `${out} * ${num(a.scale)}`
  if (a.offset !== undefined && a.offset !== 0) out = `${out} + ${num(a.offset)}`
  return out === sql ? sql : `(${out})`
}

/**
 * Compile a validated model. `ref(role)` names another view of the model in
 * SQL: schema-qualified for deployment, a CTE name for previews.
 */
export interface CompileOptions {
  // time_bucket with TimescaleDB (chunk exclusion for bucket filters), else date_bin.
  timescaledb?: boolean
}

export function compileModel(
  model: DataModel,
  ref: (role: CompiledView['role']) => string = (role) => `${ident(model.schema!)}.${ident(`${model.name}_${role}`)}`,
  options: CompileOptions = {}
): CompiledModel {
  const schema = model.schema!
  const props = model.properties ?? []
  const bound = model.attributes.filter((a) => a.expression === undefined)
  const anchor = model.historyAnchor!
  const maxAge = (a: ModelAttribute) => a.maxAgeSeconds ?? model.maxAgeSeconds ?? DEFAULT_MAX_AGE
  const view = (role: CompiledView['role'], query: string, columns: string[]): CompiledView =>
    ({ role, schema, name: `${model.name}_${role}`, query, columns })

  // Model view: the specification itself, so the deployed views carry their source.
  const spec = JSON.stringify(model)
  const modelView = view('model',
    `SELECT ${literal(MODEL_FORMAT)}::text AS format, ${literal(model.name)}::text AS name,`
    + ` ${model.version}::integer AS version, ${literal(spec)}::jsonb AS spec`,
    ['format', 'name', 'version', 'spec'])

  // Assets view: one row per instance with its properties and bound tags.
  const propSql = (p: ModelProperty, v: unknown) => {
    const type = p.type === 'number' ? 'double precision' : p.type
    if (v === undefined || v === null) return `NULL::${type}`
    if (p.type === 'number') return num(v as number)
    if (p.type === 'boolean') return `${v ? 'true' : 'false'}::boolean`
    return `${literal(v as string)}::text`
  }
  const opt = (v: string | undefined) => (v === undefined ? 'NULL::text' : `${literal(v)}::text`)
  const assetColumns = ['asset_id', 'parent', 'description', ...props.map((p) => p.name), ...bound.map((a) => `${a.name}_tag`)]
  const rows = model.instances.map((inst) => '(' + [
    `${literal(inst.assetId)}::text`, opt(inst.parent), opt(inst.description),
    ...props.map((p) => propSql(p, inst.properties?.[p.name])),
    ...bound.map((a) => opt(inst.bindings[a.name])),
  ].join(', ') + ')')
  const assetsView = view('assets',
    `SELECT * FROM (VALUES\n  ${rows.join(',\n  ')}\n) AS v(${assetColumns.map(ident).join(', ')})`,
    assetColumns)

  // The outer query over the inner one (aliased "b") computes derived
  // attributes and status. Column order keeps the common change, a new
  // attribute appended to the model, a pure column append that
  // update_postgresql_view accepts: lead columns, properties, then every
  // attribute in declaration order (bound value and its time, or derived value).
  const env = new Map<string, string>()
  for (const p of props) if (p.type === 'number') env.set(p.name, `b.${ident(p.name)}`)
  for (const a of bound) env.set(a.name, `b.${ident(a.name)}`)
  const attrSql: string[] = []
  const attrNames: string[] = []
  for (const a of model.attributes) {
    if (a.expression === undefined) {
      attrSql.push(`b.${ident(a.name)}`, `b.${ident(`${a.name}_time`)}`)
      attrNames.push(a.name, `${a.name}_time`)
    } else {
      const sql = derivedSql(a, env)
      env.set(a.name, `(${sql})`)
      attrSql.push(`${sql} AS ${ident(a.name)}`)
      attrNames.push(a.name)
    }
  }
  const required = bound.filter((a) => a.required !== false)
  const missing = `ARRAY_REMOVE(ARRAY[${bound.map((a) =>
    `CASE WHEN b.${ident(a.name)} IS NULL THEN ${literal(a.name)} END`).join(', ')}]::text[], NULL)`
  const invalid = required.length
    ? required.map((a) => `b.${ident(a.name)} IS NULL`).join(' OR ')
    : 'false'
  const outer = (lead: string[], inner: string) => {
    const cols = [...lead.map((c) => `b.${ident(c)}`), `(${invalid}) AS invalid`, `${missing} AS missing`,
      ...props.map((p) => `b.${ident(p.name)}`), ...attrSql]
    return {
      query: `SELECT ${cols.join(',\n  ')}\nFROM (\n${inner}\n) AS b`,
      columns: [...lead, 'invalid', 'missing', ...props.map((p) => p.name), ...attrNames],
    }
  }
  const baseSql = ['asset_id', 'parent', ...props.map((p) => p.name)].map((c) => `a.${ident(c)}`)

  // Realtime: one row per asset, each bound value checked for quality and age.
  const rtCols: string[] = []
  const rtJoins: string[] = []
  bound.forEach((a, i) => {
    const alias = `r${i}`
    rtJoins.push(`LEFT JOIN public.realtime_data AS ${alias} ON ${alias}.tag = a.${ident(`${a.name}_tag`)}`)
    rtCols.push(`${convert(realtimeValue(alias, maxAge(a)), a)} AS ${ident(a.name)}`, `${alias}.time_tag AS ${ident(`${a.name}_time`)}`)
  })
  const rt = outer(['asset_id', 'parent'],
    `SELECT ${[...baseSql, ...rtCols].join(',\n  ')}\nFROM ${ref('assets')} AS a\n${rtJoins.join('\n')}`)
  const realtimeView = view('realtime', rt.query, rt.columns)

  // History: one row per anchor sample; other attributes carry forward the
  // latest sample at or before it within their age limit (never a later one).
  // An invalid latest sample yields NULL rather than an older valid value.
  const anchorAttr = bound.find((a) => a.name === anchor)!
  const valid = (alias: string) => `CASE WHEN get_bit(${alias}.flags, 0) = 0 THEN ${alias}.value END`
  const hCols = [`p.time_tag AS "time"`, `${convert(valid('p'), anchorAttr)} AS ${ident(anchor)}`,
    `p.time_tag AS ${ident(`${anchor}_time`)}`]
  const hJoins: string[] = []
  bound.forEach((a, i) => {
    if (a.name === anchor) return
    const alias = `h${i}`
    hJoins.push(`LEFT JOIN LATERAL (\n  SELECT x.time_tag, x.flags, x.value FROM public.hist AS x\n  WHERE x.tag = a.${ident(`${a.name}_tag`)}`
      + ` AND x.time_tag <= p.time_tag AND x.time_tag >= p.time_tag - interval '${maxAge(a)} seconds'\n  ORDER BY x.time_tag DESC LIMIT 1\n) AS ${alias} ON true`)
    hCols.push(`${convert(valid(alias), a)} AS ${ident(a.name)}`, `${alias}.time_tag AS ${ident(`${a.name}_time`)}`)
  })
  const hist = outer(['asset_id', 'parent', 'time'],
    `SELECT ${[...baseSql, ...hCols].join(',\n  ')}\nFROM ${ref('assets')} AS a\nJOIN public.hist AS p ON p.tag = a.${ident(`${anchor}_tag`)}\n${hJoins.join('\n')}`)
  const historyView = view('history', hist.query, hist.columns)

  const aggregateViews = (model.aggregates ?? []).map((bucket) =>
    aggregateView(model, bucket, ref('assets'), options.timescaledb !== false))

  return { schema, name: model.name, anchor, views: [modelView, assetsView, realtimeView, historyView, ...aggregateViews] }
}

// Aggregate view: one row per asset and populated bucket, computed from each
// bound tag's own samples in one set-based pass (no per-row carry-forward, so
// bucket filters prune chunks and stay fast over long ranges). A valid sample
// counts from its time until the next sample of the same tag, the bucket end
// or its age limit, whichever comes first; invalid samples and time before the
// first sample in the bucket are uncovered. Derived attributes are computed
// from the time-weighted averages. State attributes also carry in their latest
// sample from before the bucket (one indexed lookup per asset, bucket and state
// attribute, after the bucket filter) and count value changes.
function aggregateView(model: DataModel, bucket: string, assets: string, timescaledb: boolean): CompiledView {
  const interval = `interval '${BUCKETS[bucket]}'`
  const bucketOf = (t: string) => timescaledb
    ? `time_bucket(${interval}, ${t})`
    : `date_bin(${interval}, ${t}, timestamptz '2000-01-01 00:00:00+00')`
  const props = model.properties ?? []
  const bound = model.attributes.filter((a) => a.expression === undefined)
  const maxAge = (a: ModelAttribute) => a.maxAgeSeconds ?? model.maxAgeSeconds ?? DEFAULT_MAX_AGE

  const branches = bound.map((a) => `SELECT asset_id, ${literal(a.name)}::text AS attr, ${ident(`${a.name}_tag`)} AS tag,`
    + ` ${num(a.scale ?? 1)} AS scale, ${num(a.offset ?? 0)} AS "offset", interval '${maxAge(a)} seconds' AS max_age FROM ${assets}`)
  const samples = `SELECT b.asset_id, b.attr, ${bucketOf('h.time_tag')} AS bucket, h.time_tag,
    CASE WHEN get_bit(h.flags, 0) = 0 THEN h.value * b.scale + b."offset" END AS v,
    extract(epoch FROM least(lead(h.time_tag) OVER w, ${bucketOf('h.time_tag')} + ${interval}, h.time_tag + b.max_age) - h.time_tag)::double precision AS span,
    -- A change counts only between valid samples within the earlier one's age limit.
    (CASE WHEN get_bit(h.flags, 0) = 0 THEN h.value * b.scale + b."offset" END)
      <> lag(CASE WHEN get_bit(h.flags, 0) = 0 THEN h.value * b.scale + b."offset" END) OVER w
      AND h.time_tag <= lag(h.time_tag) OVER w + b.max_age AS changed
  FROM (\n    ${branches.join('\n    UNION ALL ')}\n  ) AS b
  JOIN public.hist AS h ON h.tag = b.tag
  WINDOW w AS (PARTITION BY b.asset_id, b.attr, ${bucketOf('h.time_tag')} ORDER BY h.time_tag)`

  const grouped: string[] = []
  // Per-state internal columns: quoted names with spaces and capitals cannot
  // collide with model columns, which are lowercase identifiers.
  const st = (i: number, part: string) => ident(`S${i} ${part}`)
  const joins: string[] = []
  const stateCols = new Map<string, Record<string, string>>()
  bound.forEach((a, i) => {
    const is = `s.attr = ${literal(a.name)}`
    const ok = `${is} AND s.v IS NOT NULL`
    if (a.state) {
      grouped.push(
        `sum(s.v * s.span) FILTER (WHERE ${ok}) AS ${st(i, 'vs')}`,
        `sum(s.span) FILTER (WHERE ${ok}) AS ${st(i, 's')}`,
        `min(s.v) FILTER (WHERE ${is}) AS ${st(i, 'min')}`,
        `max(s.v) FILTER (WHERE ${is}) AS ${st(i, 'max')}`,
        `(array_agg(s.v ORDER BY s.time_tag DESC) FILTER (WHERE ${is}))[1] AS ${st(i, 'last')}`,
        `min(s.time_tag) FILTER (WHERE ${is}) AS ${st(i, 'first_t')}`,
        `(array_agg(s.v ORDER BY s.time_tag) FILTER (WHERE ${is}))[1] AS ${st(i, 'first_v')}`,
        `count(*) FILTER (WHERE ${is} AND s.changed) AS ${st(i, 'changes')}`)
      const c = `c${i}`
      const age = `interval '${maxAge(a)} seconds'`
      joins.push(`LEFT JOIN LATERAL (
  SELECT x.time_tag, ${convert(`CASE WHEN get_bit(x.flags, 0) = 0 THEN x.value END`, a)} AS v FROM public.hist AS x
  WHERE x.tag = a.${ident(`${a.name}_tag`)} AND x.time_tag < g."time" AND x.time_tag >= g."time" - ${age}
  ORDER BY x.time_tag DESC LIMIT 1
) AS ${c} ON true`)
      // Covered seconds of the carried-in valid sample: from the bucket start
      // to the first sample in the bucket (or its end), within its age limit.
      const cs = `(CASE WHEN ${c}.v IS NOT NULL THEN greatest(0::double precision, extract(epoch FROM least(coalesce(g.${st(i, 'first_t')}, g."time" + ${interval}), ${c}.time_tag + ${age}) - g."time")::double precision) END)`
      const g = (part: string) => `g.${st(i, part)}`
      stateCols.set(a.name, {
        avg: `((coalesce(${g('vs')}, 0) + coalesce(${c}.v * ${cs}, 0)) / NULLIF(coalesce(${g('s')}, 0) + coalesce(${cs}, 0), 0))`,
        min: `least(${g('min')}, CASE WHEN ${cs} > 0 THEN ${c}.v END)`,
        max: `greatest(${g('max')}, CASE WHEN ${cs} > 0 THEN ${c}.v END)`,
        last: `CASE WHEN ${g('first_t')} IS NOT NULL THEN ${g('last')} WHEN ${cs} > 0 THEN ${c}.v END`,
        seconds: `CASE WHEN ${g('s')} IS NOT NULL OR ${cs} > 0 THEN coalesce(${g('s')}, 0) + coalesce(${cs}, 0) END`,
        changes: `(${g('changes')} + CASE WHEN ${g('first_v')} <> ${c}.v AND ${g('first_t')} <= ${c}.time_tag + ${age} THEN 1 ELSE 0 END)`,
      })
      return
    }
    grouped.push(
      `sum(s.v * s.span) FILTER (WHERE ${ok}) / NULLIF(sum(s.span) FILTER (WHERE ${ok}), 0) AS ${ident(`${a.name}_avg`)}`,
      `min(s.v) FILTER (WHERE ${is}) AS ${ident(`${a.name}_min`)}`,
      `max(s.v) FILTER (WHERE ${is}) AS ${ident(`${a.name}_max`)}`,
      `(array_agg(s.v ORDER BY s.time_tag DESC) FILTER (WHERE ${is}))[1] AS ${ident(`${a.name}_last`)}`,
      `sum(s.span) FILTER (WHERE ${ok}) AS ${ident(`${a.name}_seconds`)}`)
  })
  const col = (a: ModelAttribute, suffix: string) => stateCols.get(a.name)?.[suffix] ?? `g.${ident(`${a.name}_${suffix}`)}`

  const env = new Map<string, string>()
  for (const p of props) if (p.type === 'number') env.set(p.name, `a.${ident(p.name)}`)
  for (const a of bound) env.set(a.name, col(a, 'avg'))
  const cols: string[] = []
  const names: string[] = []
  for (const a of model.attributes) {
    if (a.expression === undefined) {
      for (const suffix of a.state ? [...AGGREGATE_SUFFIXES, 'changes'] : AGGREGATE_SUFFIXES) {
        const sql = col(a, suffix)
        cols.push(stateCols.has(a.name) ? `${sql} AS ${ident(`${a.name}_${suffix}`)}` : sql)
        names.push(`${a.name}_${suffix}`)
      }
    } else {
      const sql = derivedSql(a, env)
      env.set(a.name, `(${sql})`)
      cols.push(`${sql} AS ${ident(a.name)}`)
      names.push(a.name)
    }
  }
  const required = bound.filter((a) => a.required !== false)
  const invalid = required.length ? required.map((a) => `${col(a, 'avg')} IS NULL`).join(' OR ') : 'false'
  const missing = `ARRAY_REMOVE(ARRAY[${bound.map((a) =>
    `CASE WHEN ${col(a, 'avg')} IS NULL THEN ${literal(a.name)} END`).join(', ')}]::text[], NULL)`

  const query = `SELECT ${['g.asset_id', 'a.parent', 'g."time"', `(${invalid}) AS invalid`, `${missing} AS missing`,
    ...props.map((p) => `a.${ident(p.name)}`), ...cols].join(',\n  ')}
FROM (
  SELECT s.asset_id, s.bucket AS "time",\n    ${grouped.join(',\n    ')}
  FROM (\n  ${samples}\n  ) AS s
  GROUP BY s.asset_id, s.bucket
) AS g
JOIN ${assets} AS a ON a.asset_id = g.asset_id${joins.length ? `\n${joins.join('\n')}` : ''}`
  return {
    role: 'aggregate', bucket, schema: model.schema!, name: `${model.name}_${bucket}`, query,
    columns: ['asset_id', 'parent', 'time', 'invalid', 'missing', ...props.map((p) => p.name), ...names],
  }
}

// Names of every view a model compiles to.
export const viewNames = (model: Pick<DataModel, 'name' | 'aggregates'>) =>
  [...SUFFIXES.map((s) => `${model.name}${s}`), ...(model.aggregates ?? []).map((b) => `${model.name}_${b}`)]

// All tags bound by the model, with the bindings that use each.
export function boundTags(model: DataModel): Map<string, string[]> {
  const tags = new Map<string, string[]>()
  for (const inst of model.instances) {
    for (const [attr, tag] of Object.entries(inst.bindings)) {
      tags.set(tag, [...(tags.get(tag) ?? []), `${inst.assetId}.${attr}`])
    }
  }
  return tags
}

// ---------- binding templates (instance discovery) ----------

export interface BindingTemplate {
  attribute: string
  prefix: string
  suffix: string
  // Instances whose tag for this attribute is prefix + assetId + suffix.
  support: number
  // Instances that bind the attribute at all.
  total: number
}

// Learn how each bound attribute's tag is named from the asset ID, as
// prefix + assetId + suffix. The most common form wins and must cover at
// least half of the instances that bind the attribute.
export function bindingTemplates(model: DataModel): BindingTemplate[] {
  const templates: BindingTemplate[] = []
  for (const a of model.attributes) {
    if (a.expression !== undefined) continue
    const counts = new Map<string, number>()
    let total = 0
    for (const inst of model.instances) {
      const tag = inst.bindings[a.name]
      if (tag === undefined) continue
      total++
      const at = tag.indexOf(inst.assetId)
      if (at < 0) continue
      const key = `${tag.slice(0, at)}\0${tag.slice(at + inst.assetId.length)}`
      counts.set(key, (counts.get(key) ?? 0) + 1)
    }
    let best: [string, number] | undefined
    for (const entry of counts) if (!best || entry[1] > best[1]) best = entry
    if (!best || best[1] * 2 < total) continue
    const [prefix, suffix] = best[0].split('\0')
    templates.push({ attribute: a.name, prefix, suffix, support: best[1], total })
  }
  return templates
}

// The asset ID a tag stands for under a template, or null.
export function assetFromTag(t: Pick<BindingTemplate, 'prefix' | 'suffix'>, tag: string): string | null {
  if (tag.length <= t.prefix.length + t.suffix.length) return null
  if (!tag.startsWith(t.prefix) || !tag.endsWith(t.suffix)) return null
  return tag.slice(t.prefix.length, tag.length - t.suffix.length)
}

export const tagFor = (t: Pick<BindingTemplate, 'prefix' | 'suffix'>, assetId: string) => `${t.prefix}${assetId}${t.suffix}`

// LIKE pattern (ESCAPE '\') matching any tag of a template.
export const likePattern = (t: Pick<BindingTemplate, 'prefix' | 'suffix'>) => {
  const esc = (v: string) => v.replace(/[\\%_]/g, '\\$&')
  return `${esc(t.prefix)}%${esc(t.suffix)}`
}
