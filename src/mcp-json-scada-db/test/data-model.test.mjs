// Unit tests of the data model compiler. Run after `npm run build`: npm test
import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  compileModel,
  literal,
  parseExpression,
  references,
  unsNameOf,
  unsTopic,
  validateModel,
} from '../dist/jsonscada/data-model.js'

const model = () => ({
  name: 'power_transformer',
  version: 1,
  properties: [{ name: 'rated_mva', type: 'number' }, { name: 'maker', type: 'text' }],
  attributes: [
    { name: 'mw', unit: 'MW' },
    { name: 'mvar', unit: 'MVAr', maxAgeSeconds: 60 },
    { name: 'oil_temp', unit: '°C', required: false },
    { name: 'mva', unit: 'MVA', expression: 'sqrt(mw^2 + mvar^2)' },
    { name: 'loading_pct', unit: '%', expression: 'mva / rated_mva * 100' },
  ],
  instances: [
    { assetId: 'SE01_TR01', parent: 'SE01', properties: { rated_mva: 50, maker: "O'Brien" }, bindings: { mw: 'SE01_TR01_P', mvar: 'SE01_TR01_Q' } },
  ],
})

test('parses precedence and unary minus', () => {
  const node = parseExpression('-a + b * c ^ 2')
  assert.deepEqual([...references(node)].sort(), ['a', 'b', 'c'])
  assert.equal(node.kind, 'bin')
  assert.equal(node.op, '+')
})

test('rejects unknown functions, SQL and trailing tokens', () => {
  assert.throws(() => parseExpression('pg_sleep(1)'), /unknown function/)
  assert.throws(() => parseExpression("mw; DROP TABLE hist"), /unexpected character/)
  assert.throws(() => parseExpression('mw mvar'), /unexpected "mvar"/)
  assert.throws(() => parseExpression("mw || 'x'"), /unexpected character/)
  assert.throws(() => parseExpression('sqrt(1, 2)'), /takes 1 arguments/)
  assert.throws(() => parseExpression('('.repeat(100) + '1' + ')'.repeat(100)), /nested too deeply/)
})

test('valid model normalizes defaults and warns on missing bindings', () => {
  const { model: m, errors, warnings } = validateModel(model())
  assert.deepEqual(errors, [])
  assert.equal(m.schema, 'models')
  assert.equal(m.historyAnchor, 'mw')
  assert.equal(m.format, 'json-scada-data-model/1')
  assert.ok(warnings.some((w) => /optional attribute "oil_temp"/.test(w.message)))
})

test('reports structural errors', () => {
  const bad = model()
  bad.name = 'Bad-Name'
  bad.schema = 'public'
  bad.attributes.push({ name: 'invalid' }, { name: 'mw' }, { name: 'x', expression: 'later + 1' }, { name: 'later', expression: 'mw' })
  bad.attributes.push({ name: 'y', expression: 'maker * 2' }, { name: 'z', maxAgeSeconds: 0.5 })
  bad.instances.push({ assetId: 'SE01_TR01', bindings: { mva: 'T1', nope: 'T2' }, properties: { rated_mva: 'big' } })
  const { model: m, errors } = validateModel(bad)
  assert.equal(m, undefined)
  const text = errors.map((e) => `${e.path}: ${e.message}`).join('\n')
  for (const expected of [/^name:/m, /^schema:/m, /reserved column name/, /column "mw" is defined twice/,
    /"later" is not a bound attribute/, /"maker" is a non-numeric property/, /maxAgeSeconds: must be a whole number/,
    /duplicate asset/, /bindings.mva: is not a bound attribute/, /bindings.nope/, /properties.rated_mva: must be a number/]) {
    assert.match(text, expected)
  }
})

test('compiles four views with escaped literals and guarded math', () => {
  const { model: m } = validateModel(model())
  const c = compileModel(m)
  assert.deepEqual(c.views.map((v) => v.name), ['power_transformer_model', 'power_transformer_assets', 'power_transformer_realtime', 'power_transformer_history'])
  const [spec, assets, realtime, history] = c.views
  assert.match(spec.query, /'json-scada-data-model\/1'::text AS format/)
  assert.match(assets.query, /'O''Brien'::text/)
  assert.deepEqual(assets.columns, ['asset_id', 'parent', 'description', 'rated_mva', 'maker', 'mw_tag', 'mvar_tag', 'oil_temp_tag'])
  assert.match(realtime.query, /FROM "models"\."power_transformer_assets" AS a/)
  assert.match(realtime.query, /sqrt\(CASE WHEN .* >= 0 THEN/)
  assert.match(realtime.query, /NULLIF\(b\."rated_mva", 0\)/)
  assert.match(realtime.query, /interval '60 seconds'/)
  assert.match(history.query, /JOIN public\.hist AS p ON p\.tag = a\."mw_tag"/)
  assert.match(history.query, /x\.time_tag <= p\.time_tag/)
  assert.deepEqual(history.columns, ['asset_id', 'parent', 'time', 'invalid', 'missing', 'rated_mva', 'maker',
    'mw', 'mw_time', 'mvar', 'mvar_time', 'oil_temp', 'oil_temp_time', 'mva', 'loading_pct'])
  // invalid depends on required attributes only
  assert.match(realtime.query, /\(b\."mw" IS NULL OR b\."mvar" IS NULL\) AS invalid/)
  assert.equal(literal("a'b"), "'a''b'")
})

test('a model view embeds its specification as escaped JSON', () => {
  const src = model()
  src.description = "it's ; DROP VIEW x; --"
  const { model: m } = validateModel(src)
  const q = compileModel(m).views[0].query
  assert.ok(q.includes(`it''s ; DROP VIEW x; --`))
  assert.equal((q.match(/(?<!')'(?!')/g) ?? []).length % 2, 0)
})

test('appending an attribute only appends columns', () => {
  const before = compileModel(validateModel(model()).model)
  const next = model()
  next.attributes.push({ name: 'pf', expression: 'mw / mva' }, { name: 'tap', required: false })
  next.instances[0].bindings.tap = 'SE01_TR01_TAP'
  const after = compileModel(validateModel(next).model)
  for (const [i, view] of before.views.entries()) {
    assert.deepEqual(after.views[i].columns.slice(0, view.columns.length), view.columns, view.name)
  }
})

test('the bundled example model is valid', async () => {
  const { readFile } = await import('node:fs/promises')
  const url = new URL('../../../.agents/skills/json-scada-data-modelling/assets/transformer-model.json', import.meta.url)
  const { model: m, errors } = validateModel(JSON.parse(await readFile(url, 'utf8')))
  assert.deepEqual(errors, [])
  assert.deepEqual(compileModel(m).views.map((v) => v.name),
    ['power_transformer_model', 'power_transformer_assets', 'power_transformer_realtime', 'power_transformer_history', 'power_transformer_1h', 'power_transformer_1d'])
})

test('aggregates: bucket names, column claims and compiled columns', () => {
  const bad = model()
  bad.aggregates = ['1h', '2h', '1h']
  bad.attributes.push({ name: 'mw_avg', expression: 'mw' })
  const text = validateModel(bad).errors.map((e) => `${e.path}: ${e.message}`).join('\n')
  assert.match(text, /aggregates\[1\]: must be one of/)
  assert.match(text, /aggregates\[2\]: bucket "1h" is listed twice/)
  assert.match(text, /column "mw_avg" is defined twice/)

  const good = model()
  good.aggregates = ['15min', '1d']
  const views = compileModel(validateModel(good).model).views
  assert.deepEqual(views.map((v) => v.name).slice(4), ['power_transformer_15min', 'power_transformer_1d'])
  const agg = views[4]
  assert.equal(agg.role, 'aggregate')
  assert.deepEqual(agg.columns.slice(0, 12), ['asset_id', 'parent', 'time', 'invalid', 'missing', 'rated_mva', 'maker',
    'mw_avg', 'mw_min', 'mw_max', 'mw_last', 'mw_seconds'])
  assert.deepEqual(agg.columns.slice(-2), ['mva', 'loading_pct'])
  assert.match(agg.query, /time_bucket\(interval '15 minutes', h\.time_tag\)/)
  assert.match(agg.query, /sqrt\(CASE WHEN .*g\."mw_avg" \^ 2/)
  assert.doesNotMatch(agg.query, /LATERAL/)
  const plain = compileModel(validateModel(good).model, undefined, { timescaledb: false }).views[5]
  assert.match(plain.query, /date_bin\(interval '24 hours', h\.time_tag, timestamptz '2000-01-01 00:00:00\+00'\)/)
  assert.doesNotMatch(plain.query, /time_bucket/)
})

test('viewNames includes aggregate views', async () => {
  const { viewNames } = await import('../dist/jsonscada/data-model.js')
  assert.deepEqual(viewNames({ name: 'm', aggregates: ['1h'] }), ['m_model', 'm_assets', 'm_realtime', 'm_history', 'm_1h'])
})

test('binding templates learn tag naming and propose tags', async () => {
  const { bindingTemplates, assetFromTag, tagFor, likePattern } = await import('../dist/jsonscada/data-model.js')
  const m = validateModel({
    name: 'tr', version: 1,
    attributes: [{ name: 'mw' }, { name: 'mvar' }, { name: 'temp', required: false }, { name: 'mva', expression: 'mw + mvar' }],
    instances: [
      { assetId: 'SE01_TR01', bindings: { mw: 'SE01_TR01_P', mvar: 'SE01_TR01_Q', temp: 'TEMP.SE01_TR01' } },
      { assetId: 'SE02_TR01', bindings: { mw: 'SE02_TR01_P', mvar: 'SE02_TR01_Q', temp: 'SE02-T1-oil' } },
      { assetId: 'SE03_TR01', bindings: { mw: 'SE03_TR01_P', mvar: 'X_SE03_Q' } },
    ],
  }).model
  const t = Object.fromEntries(bindingTemplates(m).map((x) => [x.attribute, x]))
  assert.deepEqual([t.mw.prefix, t.mw.suffix, t.mw.support, t.mw.total], ['', '_P', 3, 3])
  assert.deepEqual([t.mvar.suffix, t.mvar.support, t.mvar.total], ['_Q', 2, 3])
  assert.deepEqual([t.temp.prefix, t.temp.support, t.temp.total], ['TEMP.', 1, 2])
  assert.equal(t.mva, undefined)
  assert.equal(assetFromTag(t.mw, 'SE04_TR02_P'), 'SE04_TR02')
  assert.equal(assetFromTag(t.mw, 'SE04_TR02_Q'), null)
  assert.equal(assetFromTag(t.mw, '_P'), null)
  assert.equal(tagFor(t.temp, 'SE04_TR02'), 'TEMP.SE04_TR02')
  assert.equal(likePattern({ prefix: 'A_%', suffix: '\\_P' }), 'A\\_\\%%\\\\\\_P')

  // fewer than half of the bindings follow any one form: no template
  const sparse = validateModel({ name: 'x', version: 1, attributes: [{ name: 'a' }],
    instances: [{ assetId: 'K1', bindings: { a: 'K1.A' } }, { assetId: 'K2', bindings: { a: 'Z9' } }, { assetId: 'K3', bindings: { a: 'Y8' } }] }).model
  assert.deepEqual(bindingTemplates(sparse), [])
})

test('library templates validate as templates and compile with an instance', async () => {
  const { readdir, readFile } = await import('node:fs/promises')
  const dir = new URL('../../../.agents/skills/json-scada-data-modelling/assets/library/', import.meta.url)
  const files = (await readdir(dir)).filter((f) => f.endsWith('.json'))
  assert.ok(files.length >= 10)
  for (const file of files) {
    const spec = JSON.parse(await readFile(new URL(file, dir), 'utf8'))
    const t = validateModel(spec, { template: true })
    assert.deepEqual(t.errors, [], file)
    assert.equal(`${t.model.name}.json`, file)
    assert.match(validateModel(spec).errors.map((e) => e.message).join(), /non-empty array/, file)
    for (const a of spec.attributes) if (a.expression === undefined) assert.ok(a.hints?.keywords?.length, `${file} ${a.name} has hints`)
    const bindings = Object.fromEntries(spec.attributes.filter((a) => a.expression === undefined).map((a) => [a.name, `X_${a.name}`]))
    const properties = Object.fromEntries((spec.properties ?? []).map((p) => [p.name, 1]))
    const { model, errors } = validateModel({ ...spec, instances: [{ assetId: 'X', properties, bindings }] })
    assert.deepEqual(errors, [], file)
    assert.equal(compileModel(model).views.length, 4 + (spec.aggregates?.length ?? 0), file)
  }
})

test('template mode and hints rules', () => {
  const base = { name: 'x', version: 1, attributes: [{ name: 'a', hints: { keywords: ['k'], units: ['V'] } }] }
  assert.deepEqual(validateModel({ ...base, instances: [] }, { template: true }).errors, [])
  assert.deepEqual(validateModel(base, { template: true }).model.instances, [])
  assert.match(validateModel({ ...base, instances: [{ assetId: 'A', bindings: {} }] }, { template: true }).errors[0].message, /no instances/)
  const bad = validateModel({ ...base, attributes: [{ name: 'a', hints: { keywords: 'k' } }] }, { template: true })
  assert.match(bad.errors[0].message, /"keywords" and "units" string arrays/)
})

test('state attributes: validation, changes column and carried-in aggregates', () => {
  const m = model()
  m.aggregates = ['1h']
  m.attributes.push({ name: 'fan_on', state: true, required: false })
  const { model: ok, errors } = validateModel(m)
  assert.deepEqual(errors, [])
  const agg = compileModel(ok).views.find((v) => v.role === 'aggregate')
  const i = agg.columns.indexOf('fan_on_avg')
  assert.deepEqual(agg.columns.slice(i), ['fan_on_avg', 'fan_on_min', 'fan_on_max', 'fan_on_last', 'fan_on_seconds', 'fan_on_changes'])
  assert.ok(!agg.columns.includes('mw_changes'))
  assert.match(agg.query, /LEFT JOIN LATERAL \(\n  SELECT x\.time_tag/)
  assert.match(agg.query, /x\.time_tag < g\."time"/)
  // Non-state attributes keep the set-based form without carry-in.
  assert.equal((agg.query.match(/LEFT JOIN LATERAL/g) ?? []).length, 1)
  const noState = compileModel(validateModel(model()).model).views
  assert.ok(noState.every((v) => !/LATERAL/.test(v.query) || v.role === 'history'))

  const bad = model()
  bad.attributes.push({ name: 'x', expression: 'mw', state: true }, { name: 'y', state: 'yes' }, { name: 'mw_changes' })
  bad.attributes[0].state = true
  const errs = validateModel(bad).errors.map((e) => `${e.path}: ${e.message}`)
  assert.ok(errs.some((e) => /state: applies only to tag-bound/.test(e)))
  assert.ok(errs.some((e) => /y.*state: must be a boolean|state: must be a boolean/.test(e)))
  assert.ok(errs.some((e) => /"mw_changes" is defined twice/.test(e)))
})

test('daily buckets use a fixed duration, not calendar days', () => {
  const m = model()
  m.aggregates = ['1d']
  m.attributes.push({ name: 'on', state: true, required: false })
  const agg = compileModel(validateModel(m).model).views[4]
  assert.doesNotMatch(agg.query, /'1 day'/)
  assert.match(agg.query, /g\."time" \+ interval '24 hours'/)
})

test('allowlists ignore inherited object properties', () => {
  const m = model()
  m.aggregates = ['constructor', 'toString']
  const text = validateModel(m).errors.map((e) => `${e.path}: ${e.message}`).join('\n')
  assert.match(text, /aggregates\[0\]: must be one of/)
  assert.match(text, /aggregates\[1\]: must be one of/)
  assert.throws(() => parseExpression('constructor(1)'), /unknown function/)
  assert.throws(() => parseExpression('hasOwnProperty(1)'), /unknown function/)
})

test('derived expressions that expand geometrically are rejected', () => {
  const m = model()
  m.attributes = [{ name: 'x' }]
  for (let i = 1; i <= 24; i++) m.attributes.push({ name: `y${i}`, expression: `${i === 1 ? 'x' : `y${i - 1}`} + ${i === 1 ? 'x' : `y${i - 1}`}` })
  m.instances = [{ assetId: 'A', bindings: { x: 'X' } }]
  const started = Date.now()
  const { errors } = validateModel(m)
  assert.ok(Date.now() - started < 2000)
  assert.match(errors.map((e) => e.message).join('\n'), /attribute "y\d+": expression too complex/)
  m.attributes = m.attributes.slice(0, 9)
  assert.deepEqual(validateModel(m).errors, [])
})

test('exp and power guard overflow and underflow', () => {
  const m = model()
  m.attributes.push({ name: 'e', expression: 'exp(mw)' }, { name: 'p', expression: 'mw ^ mvar' })
  const rt = compileModel(validateModel(m).model).views[2].query
  assert.match(rt, /WHEN b\."mw" > 709 THEN NULL WHEN b\."mw" < -708 THEN 0::double precision ELSE exp\(b\."mw"\)/)
  assert.match(rt, /b\."mvar"::numeric \* ln\(abs\(b\."mw"\)\)::numeric > 709 THEN NULL/)
})

test('state changes require continuity within the age limit', () => {
  const m = model()
  m.aggregates = ['1h']
  m.attributes.push({ name: 'on', state: true, required: false })
  const agg = compileModel(validateModel(m).model).views[4].query
  assert.match(agg, /h\.time_tag <= lag\(h\.time_tag\) OVER w \+ b\.max_age AS changed/)
  assert.match(agg, /"S\d first_t" <= c\d\.time_tag \+ interval/)
})

test('Unified Namespace fields: paths, names, categories', () => {
  const m = model()
  const check = () => validateModel(m)
  const messages = (list) => list.map((e) => `${e.path}: ${e.message}`).join('\n')
  m.uns = { enabled: true }
  assert.match(messages(check().warnings), /instances\[0\]\.unsPath: missing/)
  m.instances[0].unsPath = 'sao_paulo/norte/se01'
  assert.deepEqual(check().errors, [])
  assert.equal(unsTopic(m.instances[0]), 'sao_paulo/norte/se01/se01_tr01')
  // the fields travel in the deployed specification
  assert.match(compileModel(check().model).views[0].query, /"unsPath":"sao_paulo\/norte\/se01"/)

  for (const [path, problem] of [
    ['', /segment ""/], ['a//b', /segment ""/], ['/a', /segment ""/], ['a/+', /segment "\+"/], ['a/#', /segment "#"/],
    ['$sys/a', /segment "\$sys"/], ['Site/a', /segment "Site"/], ['a/telemetry', /reserved topic/], ['a/b/c/d/e/f/g/h/i', /at most 8 levels/],
  ]) {
    m.instances[0].unsPath = path
    assert.match(messages(check().errors), problem, path)
    assert.equal(unsTopic(m.instances[0]), null)
  }

  m.instances[0].unsPath = 'a'
  m.instances.push({ assetId: 'Se01 Tr01', unsPath: 'a', bindings: {} })
  assert.match(messages(check().errors), /topic "a\/se01_tr01" is already used by asset "SE01_TR01"/)
  m.instances[1].unsName = 'tr02'
  assert.deepEqual(check().errors, [])

  m.attributes[0].category = 'alarms'
  m.attributes[1].deadband = -1
  m.attributes.push({ name: 'historical', required: false })
  assert.match(messages(check().errors), /attributes\[0\]\.category.*\n.*attributes\[1\]\.deadband.*\n.*attributes\[5\]\.name: "historical" is reserved/)
  m.attributes[0].category = 'kpis'
  m.attributes[1].deadband = 0.5
  m.attributes[5].publish = false
  assert.deepEqual(check().errors, [])
})

test('a residual is a derived attribute', () => {
  const m = {
    name: 'pair', version: 1,
    attributes: [{ name: 'a' }, { name: 'b' }, { name: 'diff', expression: 'a - b', residual: true }],
    instances: [{ assetId: 'T1', bindings: { a: 'A', b: 'B' } }],
  }
  assert.deepEqual(validateModel(m).errors, [])
  const messages = (list) => list.map((e) => `${e.path}: ${e.message}`).join('\n')
  m.attributes[0].residual = true
  m.attributes[2].residual = 'yes'
  assert.match(messages(validateModel(m).errors), /attributes\[0\]\.residual.*derived.*\n.*attributes\[2\]\.residual.*boolean/)
})

test('default Unified Namespace names drop accents and other characters', () => {
  assert.equal(unsNameOf({ assetId: 'Subestação Óleo #1' }), 'subestacao_oleo_1')
  assert.equal(unsNameOf({ assetId: 'KAW2~TR1' }), 'kaw2_tr1')
  assert.equal(unsNameOf({ assetId: 'X', unsName: 'filler' }), 'filler')
})
