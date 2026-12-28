// Writes compat.json: what the code of src/mqtt-sparkplug makes of these payloads and
// JSONPath expressions. TestCompat compares the Go driver with it.
// Run after "npm install" in src/mqtt-sparkplug: node compat.mjs
import { createRequire } from 'node:module'
import { writeFileSync, readFileSync } from 'node:fs'
import zlib from 'node:zlib'
const require = createRequire(new URL('../../../../mqtt-sparkplug/index.js', import.meta.url))
const RJSON = require('relaxed-json')
const { JSONPath } = require('jsonpath-plus')

// the functions of the old driver, taken from its source
const src = readFileSync(new URL('../../../../mqtt-sparkplug/index.js', import.meta.url), 'utf8')
const cut = (name) => {
  const i = src.indexOf('function ' + name + '(')
  return src.slice(i, src.indexOf('\n}\n', i) + 3)
}
const queue = []
const make = new Function('RJSON', 'zlib', 'Log', 'ValuesQueue',
  cut('TryPayloadAsRJson') + cut('EnqueueJsonValue') + 'return { TryPayloadAsRJson, EnqueueJsonValue }')
const old = make(RJSON, zlib, { log() {} }, { enqueue: (v) => queue.push(v) })
const result = (v, addr) => {
  queue.length = 0
  old.EnqueueJsonValue(v, addr)
  if (!queue.length) return null
  const q = queue[0]
  return { addr, num: Number.isFinite(q.value) ? q.value : 0, str: q.valueString, json: q.valueJson, type: q.type, asdu: q.asduAtSource }
}

const texts = [
  '1', '-1.5', '1e3', '1e21', '1e-7', '0.1', '9007199254740993', '-0', ' 5 ', 'true', 'false', 'null', '"abc"', '"12.5 V"',
  'abc', 'ON', '23.5 °C', '12abc', '+5', '.5', '5.', '0x10', '007', '', ' ', 'hello world', 'a,b', '1,2,3', '2024-01-01',
  '2024-01-01T00:00:00Z', '10:30', 'NaN', 'Infinity', "'single'", "'it\\'s \"x\"'", '{a:1}', "{a:'b', c:[1,2,],}", '{"a":1,}',
  '{a:1 /* c */, // d\n b:2}', '[1,2,]', '[,]', '{,}', '{a:b}', '{a b}', '{"a":1}x', 'true1', 'nullx', 'a\\b', '{"z":1,"a":{"y":[1,"2",null],"b":true}}',
  '[]', '{}', '[1.0,2.50]', '"é\\u00e9\\n"', '{"a":"<&>"}', '\u2028', '{"a":1,"a":2}', 'x=1', '@x', '$.a', '-', '--1', '1 2', '{"":1}',
]
const parse = texts.map((t) => ({ text: t, hex: Buffer.from(t).toString('hex'), want: result(old.TryPayloadAsRJson(Buffer.from(t)), 'x') }))
for (const b of [zlib.gzipSync('{"a":1}', { level: 0 }), zlib.gzipSync('text'), Buffer.from([0xff, 0x41])])
  parse.push({ text: 'binary', hex: b.toString('hex'), want: result(old.TryPayloadAsRJson(b), 'x') })

const doc = {
  5: 'five', temp: 21.5, on: true, name: 'pump', none: null, 'a-b': 7, 'with space': 8, 'dot.key': 9,
  nested: { z: 1, a: { deep: 'x' }, list: [10, 20, 30, 40] },
  sensors: [
    { id: 's1', v: 1, unit: 'C', ok: true }, { id: 's2', v: 2.5, unit: 'V', ok: false }, { id: 's3', v: 30, unit: 'C' },
  ],
  matrix: [[1, 2], [3, 4]], empty: {}, noitems: [],
}
const paths = [
  '$.temp', '$.on', '$.name', '$.none', '$.missing', '$.a-b', "$.['with space']", "$.['dot.key']", '$.5', '$..a-b', '$.nested["list"]', '$.nested', '$.nested.a.deep',
  '$.nested.list', '$.nested.list[0]', '$.nested.list[-1:]', '$.nested.list[1:3]', '$.nested.list[:2]', '$.nested.list[::2]', '$.nested.list[0,2]',
  '$.nested.list.1', '$.nested.list[9]', '$.nested.list[*]', '$.nested.*', '$.sensors[*].v', '$.sensors[0].v', '$.sensors[1]', '$.sensors.*.id',
  '$.sensors[?(@.v>2)].id', '$.sensors[?(@.v>2 && @.unit=="C")].id', "$.sensors[?(@.id=='s2')].v", "$.sensors[?(@.id==='s2')].v", '$.sensors[?(@.id=="nope")].v', '$.sensors[?(@.ok)].id',
  "$.sensors[?(@.unit!='C')].id", '$.sensors[?(@.v<=2.5 || @.v==30)].v', '$.sensors[?(!@.ok)].id',
  '$..v', '$..id', '$..deep', '$..list', '$.sensors..v', '$.matrix[*][0]', '$.matrix[1][0]', '$.matrix', '$.empty', '$.noitems', '$.noitems[*]', '$.empty.*',
  "$.nested['z','a']", "$.sensors[*]['id','v']", '$.nested.a', '$.temp.x', '$.*',
  '$.*~', '$.nested.*~', '$.nested.a.*~', '$.sensors[0].*~', '$.sensors[*].*~', '$.nested.list.*~', '$.empty.*~', '$.temp.*~', '$.missing.*~',
  '$.sensors[(@.length-1)].v', '$.sensors[?(@.id.match(/s[12]/))].id', '$.nested.a^', '$.nested.*@number()',
]
const run = (payload, jsonPath) => {
  const topic = 't/x'
  if (jsonPath.endsWith('*~')) {
    const names = JSONPath({ path: jsonPath, json: payload, wrap: true })
    const out = []
    for (const n of names) {
      const p = jsonPath.replace('*~', n)
      if (String(n).includes('.')) continue // the old driver finds nothing, the new one its value
      const r = result(JSONPath({ path: p, json: payload, wrap: false }), topic + '/' + p.replace('$.', ''))
      if (r) out.push(r)
    }
    return out
  }
  const r = result(JSONPath({ path: jsonPath, json: payload, wrap: false }), topic + '/' + jsonPath)
  return r ? [r] : []
}
const paths2 = []
for (const [json, list] of [[doc, paths], [[1, { a: 2 }], ['$.[0]', '$.[1].a', '$.*', '$.1.a', '$.*~', '$..a']], ['text', ['$.a', '$.*~', '$..a']], [5, ['$.a']], [null, ['$.a']]])
  for (const p of list) {
    let want
    try { want = run(json, p) } catch (e) { want = [{ error: e.message }] }
    paths2.push({ payload: JSON.stringify(json), path: p, want })
  }
writeFileSync(new URL('./compat.json', import.meta.url), JSON.stringify({ parse, paths: paths2 }, null, 1) + '\n')
