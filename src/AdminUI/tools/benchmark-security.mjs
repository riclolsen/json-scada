// Production-build checks with simulated security events. See benchmark-events.mjs
// for Chromium setup. RESIZE=1 also exercises the shared divider checks.
import assert from 'node:assert/strict'
import { benchmark, scrollGrid } from './benchmark-grid.mjs'

await benchmark('sec', () => {
  const events = Array.from({ length: 5000 }, (_, i) => ({
    _id: String(i), timeTag: new Date(Date.UTC(2026, 1, 1) - i * 1500).toISOString(),
    severity: 'warning', severityLevel: 2, kind: 'Event ' + i, category: 'peer',
    protocolDriver: 'DNP3', protocolDriverInstanceNumber: 1, protocolConnectionNumber: 10,
    connectionName: 'Station', peerAddress: '192.0.2.12', peerMac: '01:23:45:67:89:AB',
    objectRef: 'Tag ' + i, action: 'blocked', source: 'driver', detail: 'Details ' + i, count: 2,
  }))
  let release
  const slow = new Promise((resolve) => { release = resolve })
  let query
  async function respond(route, path, req) {
    if (path !== '/Invoke/auth/listSecEvents') return
    const body = req.postDataJSON()
    query = body
    if (body.text === 'slow') await slow
    const first = { ...events[0], kind: body.text || 'Event 0' }
    await route.fulfill({ json: {
      events: [first, ...events.slice(1)], total: 6000, truncated: true, bySeverity: { warning: 6000 },
    } })
    return true
  }
  async function exercise({ page, grid, frame, taskMs }) {
    const search = page.locator('.sec-search input')
    await search.fill('latest')
    const start = await taskMs()
    await search.press('Enter')
    await grid.getByText('latest', { exact: true }).waitFor()
    await frame()
    const refreshMs = await taskMs() - start
    const scrollMs = await scrollGrid(grid, frame, taskMs, 'latest')
    await grid.evaluate((el) => { el.scrollTop = 0 })
    await page.setViewportSize({ width: 390, height: 700 })
    await frame()
    const toggle = page.locator('.sec-filters-toggle')
    await toggle.click()
    await page.locator('.sec-filters .v-select').last().click()
    await page.getByRole('option', { name: 'peer', exact: true }).click()
    await page.keyboard.press('Escape')
    await toggle.click()
    assert.ok(await grid.evaluate((el) => el.clientHeight > 350 && el.scrollWidth > el.clientWidth))
    await search.fill('slow')
    await Promise.all([page.waitForRequest('**/listSecEvents'), search.press('Enter')])
    await search.fill('newest')
    await search.press('Enter')
    await grid.getByText('newest', { exact: true }).waitFor()
    release()
    await frame()
    assert.deepEqual(query.categories, ['peer'])
    await grid.getByText('newest', { exact: true }).click()
    await page.locator('.sec-json').waitFor()
    assert.equal(JSON.parse(await page.locator('.sec-json').innerText()).kind, 'newest')
    return { refreshMs, scrollMs }
  }
  return { respond, exercise, firstText: 'Event 0', rowSelector: '.sev-chip', routeName: 'sec-events' }
})
