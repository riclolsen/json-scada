// The custom development guide and the API reference parsed from the templates. Run after `npm run build`: npm test
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { apiMarkdown, CUSTOM_DEV_GUIDE, parseApi, readApiLibrary } from '../dist/jsonscada/custom-dev.js'

test('the API reference has the live subscription and its types', async () => {
  const { file, text } = await readApiLibrary()
  const api = parseApi(text, file)
  const live = api.functions.find((f) => f.name === 'subscribeRealtimeData')
  assert.match(live.signature, /^subscribeRealtimeData\(request: RealtimeSubscription, onUpdate: .*onStatus\?: .*\): \(\) => void$/)
  assert.match(live.doc, /ends the subscription/)
  assert.ok(api.functions.some((f) => f.name === 'getRealTimeData'))
  for (const type of ['DataPoint', 'RealtimeSubscription', 'RealtimeUpdate', 'RealtimeStatus'])
    assert.ok(api.types[type], type)
  assert.match(apiMarkdown(api), /'connecting' \| 'live' \| 'error'/)
})

test('every API function named in the guide exists', async () => {
  const { file, text } = await readApiLibrary()
  const names = new Set(parseApi(text, file).functions.map((f) => f.name))
  assert.match(CUSTOM_DEV_GUIDE, /subscribeRealtimeData/)
  for (const [, name] of CUSTOM_DEV_GUIDE.matchAll(/scadaOpcApi\.([a-z]\w+)\(/g)) assert.ok(names.has(name), name)
})
