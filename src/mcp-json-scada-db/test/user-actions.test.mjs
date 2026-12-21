// Unit tests of the MCP-side userActions records. Run after `npm run build`: npm test
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { auditProperties, mcpUsername, recordUserAction } from '../dist/tools/user-actions.js'
import { isWriteTool } from '../dist/tools/grafana.js'

const fakeMgr = (insertOne) => ({ db: {}, getUserActionsCollection: () => ({ insertOne }) })

test('records the action under the MCP account', async () => {
  const docs = []
  const warning = await recordUserAction(fakeMgr(async (d) => docs.push(d)), 'createPostgresqlView', { schema: 's', name: 'v' })
  assert.equal(warning, '')
  assert.equal(docs.length, 1)
  assert.equal(docs[0].username, mcpUsername())
  assert.match(docs[0].username, /^MCP:/)
  assert.equal(docs[0].action, 'createPostgresqlView')
  assert.deepEqual(docs[0].properties, { schema: 's', name: 'v' })
  assert.ok(docs[0].timeTag instanceof Date)
})

test('a failed record returns a warning and never throws', async () => {
  const w1 = await recordUserAction(fakeMgr(async () => { throw new Error('down') }), 'x', {})
  assert.match(w1, /audit record \(userActions\) could not be written: down/)
  const w2 = await recordUserAction({ db: undefined }, 'x', {})
  assert.match(w2, /MongoDB is not connected/)
})

test('audit properties mask secrets and summarize bulky arguments', () => {
  assert.deepEqual(auditProperties({ name: 'ds', secureJsonData: { password: 'p' }, apiKey: 'k' }),
    { name: 'ds', secureJsonData: { password: '*****' }, apiKey: '*****' })
  const big = auditProperties({ uid: 'abc', dashboard: { panels: Array(2000).fill({ title: 'x' }) }, tags: [1, 2], overwrite: true })
  assert.deepEqual(big, { truncated: true, uid: 'abc', dashboard: '{…}', tags: '[2 items]', overwrite: true })
})

test('Grafana tools: annotation first, else read-style names are reads', () => {
  assert.equal(isWriteTool('update_dashboard', undefined), true)
  assert.equal(isWriteTool('create_alert_rule', undefined), true)
  assert.equal(isWriteTool('get_dashboard_by_uid', undefined), false)
  assert.equal(isWriteTool('grafana_list_datasources', undefined), false)
  assert.equal(isWriteTool('get_something', false), true)
  assert.equal(isWriteTool('update_dashboard', true), false)
})
