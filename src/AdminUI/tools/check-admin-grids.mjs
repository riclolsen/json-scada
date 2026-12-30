// Run after npm run build with the same Chromium setup as benchmark-grid.mjs.
// All reads and writes are intercepted, including automatic refreshes.
import { createRequire } from 'node:module'
import { existsSync } from 'node:fs'
import { resolve, sep } from 'node:path'
import assert from 'node:assert/strict'

const { chromium } = createRequire(import.meta.url)('playwright-core')
const origin = 'http://admin.test'
const role = { _id: 'r1', name: 'Operators' }
const driver = { protocolDriver: 'TELEGRAF', protocolDriverInstanceNumber: 1, enabled: true }
const fixtures = {
  listUsers: [{ _id: 'u1', username: 'Alpha', roles: [role] }, { _id: 'u2', username: 'Beta', roles: [] }],
  listRoles: [role, { _id: 'r2', name: 'Maintenance' }],
  listGroup1: [],
  listDisplays: [],
  listNodes: [],
  getCimEmsService: { environment: { state: 'ready', packages: [{ name: 'numpy', installed: '2' }] } },
  previewTelegrafConnection: { id: 'preview' },
  getTelegrafPreview: {
    status: 'done',
    result: {
      errors: [], counts: {}, rows: [{ measurement: 'cpu', field: 'usage', outcome: 'new', tags: {} }],
      tags: [{ tag: 'CPU', value: 3, time: Date.now() }], tagCount: 1,
    },
  },
  listDriverProcessStatus: { processes: [] },
  listProtocolDriverInstances: [{ ...driver, _id: 'd1', nodeNames: [] }],
  listProtocolConnections: [{ ...driver, _id: 'c1', name: 'Demo', protocolConnectionNumber: 1, ipAddresses: [] }],
  listTags: { tags: [{ _id: 1, tag: 'DEMO', type: 'analog', value: 10, origin: 'calculated', formula: 1, parcels: [2, 3] }], countTotal: 26 },
  listUserActions: { userActions: [{ _id: 'a1', username: 'Alpha', action: 'login', timeTag: new Date().toISOString() }], countTotal: 26 },
}
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM || '/usr/bin/chromium' })
try {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  page.setDefaultTimeout(5000)
  const errors = []
  page.on('pageerror', (e) => errors.push(e.message))
  await page.context().addCookies([{
    url: origin, name: 'json-scada-user',
    value: encodeURIComponent(JSON.stringify({ username: 'test', rights: { isAdmin: true } })),
  }])
  await page.route('**/*', (route) => {
    const url = new URL(route.request().url())
    if (url.origin !== origin) return route.abort()
    const path = url.pathname
    if (path.startsWith('/Invoke/'))
      return route.fulfill({ json: fixtures[path.split('/').pop()] ?? { ok: true } })
    const file = resolve('dist', path === '/' ? 'index.html' : '.' + path)
    if (!file.startsWith(resolve('dist') + sep) || !existsSync(file))
      return route.fulfill({ status: 404, body: '' })
    return route.fulfill({ path: file })
  })

  const grid = page.locator('.admin-table:visible')
  const ready = async () => {
    await grid.locator('tbody tr.v-data-table__tr, tbody tr .matrix-cell').first().waitFor()
    await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))))
    assert.deepEqual(errors, [])
  }
  for (const [tab, key] of Object.entries({
    users: 'username', roles: 'name', matrix: 'role-r2', drivers: 'protocolDriver',
    connections: 'name', tags: 'tag', userActions: 'timeTag',
  })) {
    if (tab === 'matrix') await page.locator('.mdi-table-check').click()
    else await page.goto(origin + '/#/admin?tab=' + tab)
    const grip = grid.locator(`.column-grip[data-column="${key}"]`)
    const header = grip.locator('..')
    const width = async () => (await header.boundingBox()).width
    await grip.click({ trial: true })
    await ready()
    if (tab === 'drivers') assert.equal(await grid.locator('[data-column="logLevel"]').count(), 0)
    const initial = await width()
    const sort = await header.getAttribute('aria-sort')
    const pos = await grip.boundingBox()
    const x = pos.x + pos.width / 2
    const y = pos.y + pos.height / 2
    await page.mouse.move(x, y)
    await page.mouse.down()
    await page.mouse.move(x + 68, y + 35, { steps: 5 })
    await page.mouse.up()
    assert.equal(await width(), Math.round(initial + 68), tab)
    assert.equal(await header.getAttribute('aria-sort'), sort)
    await grip.press('ArrowLeft')
    const expected = Math.round(initial + 58)
    assert.equal(await width(), expected)
    await page.reload()
    await ready()
    assert.equal(await width(), expected, tab)
    await page.setViewportSize({ width: 430, height: 680 })
    await ready()
    assert.equal(await width(), expected)
    assert.ok(await header.evaluate((th) =>
      th.offsetWidth === th.closest('table').tBodies[0].rows[0].cells[th.cellIndex].offsetWidth))
    await page.setViewportSize({ width: 1440, height: 900 })
    if (tab === 'tags' || tab === 'userActions') {
      const api = tab === 'tags' ? '/listTags' : '/listUserActions'
      const sortKey = tab === 'tags' ? 'tag' : 'username'
      const sorted = (req) => req.url().endsWith(api) && req.postDataJSON().sortBy.some((s) => s.key === sortKey)
      await Promise.all([
        page.waitForRequest(sorted),
        grid.locator(`th:has([data-column="${sortKey}"])`).click(),
      ])
      await Promise.all([
        page.waitForRequest((req) => sorted(req) && req.postDataJSON().page === 2),
        grid.locator('.v-pagination__next button').click(),
      ])
      await ready()
      assert.equal(await width(), expected)
    }
    await grip.dblclick()
    assert.equal(await grid.locator('table[data-sized]').count(), 0)
    await grip.press('ArrowRight')
    await grip.press('Enter')
    assert.equal(await grid.locator('table[data-sized]').count(), 0)
    if (tab === 'users') {
      await header.click()
      await grid.locator('tbody tr').first().getByText('Beta').waitFor()
      await grid.locator('tbody tr').first().locator('td:last-child button').click()
      await grid.locator('tbody td[colspan]').waitFor()
    }
    console.log(tab, 'passed')
  }
  async function checkBody(selector) {
    const table = page.locator(selector)
    const grip = table.locator('.column-grip').first()
    await grip.click({ trial: true })
    await grip.press('ArrowRight')
    await table.locator('table[data-sized]').waitFor()
    await grip.press('Enter')
    assert.equal(await table.locator('table[data-sized]').count(), 0)
    assert.equal(await table.locator('.v-data-table-footer').count(), 0)
    assert.deepEqual(errors, [])
    console.log(selector, 'passed')
  }
  await page.goto(origin + '/#/admin?tab=system')
  await page.locator('#sys-integrations').click()
  await checkBody('.cim-packages')
  await page.goto(origin + '/#/admin?tab=tags')
  await grid.locator('.mdi-pencil-outline').click()
  const editor = page.locator('.tag-editor')
  const name = editor.locator('.tag-body input').first()
  await name.fill('DEMO_EDIT')
  await editor.locator('.mdi-function-variant').click()
  await checkBody('.calc-table')
  await editor.locator('.mdi-text-box-outline').click()
  assert.equal(await name.inputValue(), 'DEMO_EDIT')
  await editor.locator('.v-card-actions button').first().click()
  await editor.waitFor({ state: 'hidden' })
  await grid.locator('.mdi-pencil-outline').click()
  assert.equal(await name.inputValue(), 'DEMO')
  await page.keyboard.press('Escape')
  await editor.waitFor({ state: 'hidden' })
  await page.goto(origin + '/#/admin?tab=connections')
  await page.reload()
  await grid.locator('.mdi-pencil-outline').click()
  await page.locator('.v-dialog .mdi-eye-outline').first().click()
  await checkBody('.v-dialog .admin-grid:has([data-column="field"])')
  await checkBody('.v-dialog .admin-grid:not(:has([data-column="field"]))')
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
}
