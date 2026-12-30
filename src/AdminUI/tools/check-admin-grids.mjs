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
  getSystemSettings: { processManagementEnabled: true, localNode: 'demo' },
  getSettings: { settings: { filesRetentionDays: 30, filesMaxTotalMB: 5120 } },
  getLdapSettings: { settings: { attributes: {}, groups: [] } },
  pruneConfiguration: { dryRun: true, warnings: [] },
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
  const editor = page.locator('.admin-editor')
  const saveButton = editor.locator('.v-card-actions button').last()
  async function openEditor() {
    await grid.locator('.mdi-pencil-outline').first().click()
    await saveButton.click({ trial: true })
    await checkEditorFit()
  }
  async function checkEditorFit() {
    assert.ok(await editor.locator('.editor-body').evaluate((el) => el.scrollWidth <= el.clientWidth))
    const box = await saveButton.boundingBox()
    assert.ok(box.y + box.height <= page.viewportSize().height)
    assert.deepEqual(errors, [])
  }
  // The marker is at the bottom of the tab: a squeezed tab bar hides it.
  async function checkTabs(dialog) {
    for (const tab of await dialog.getByRole('tab').all()) {
      await tab.click()
      const label = await tab.innerText()
      assert.ok(await tab.evaluate((el) => {
        const bar = el.closest('.v-tabs').getBoundingClientRect()
        const slider = el.querySelector('.v-tab__slider').getBoundingClientRect()
        return slider.height > 0 && slider.bottom <= bar.bottom + 0.5
      }), 'clipped marker: ' + label)
    }
    await dialog.getByRole('tab').first().click()
  }
  async function saveEditor(route) {
    const [req] = await Promise.all([page.waitForRequest('**/' + route), saveButton.click()])
    await editor.waitFor({ state: 'hidden' })
    return req.postDataJSON()
  }
  async function checkAccount(tab) {
    await openEditor()
    await page.setViewportSize({ width: 390, height: 670 })
    await checkEditorFit()
    if (tab === 'users') {
      const email = editor.locator('input[type=email]')
      await email.fill('invalid')
      await saveButton.click()
      await editor.locator('.v-input--error').first().waitFor()
      await email.fill('test@example.org')
      await editor.locator('input[type=checkbox]').press('Space')
      assert.equal(await editor.locator('input[type=password]').count(), 0)
      const user = await saveEditor('updateUser')
      assert.equal(user.email, 'test@example.org')
      assert.equal(user.isLDAPUser, true)
      assert.ok(!('password' in user))
    } else {
      await checkTabs(editor)
      const allowed = await editor.locator('.role-right input').nth(2).isChecked()
      await editor.locator('.role-right input').nth(2).press('Space')
      await editor.getByRole('tab').last().click()
      const group = editor.locator('.role-scope input:visible').first()
      await group.fill('Station')
      await group.press('Enter')
      const role = await saveEditor('updateRole')
      assert.equal(role.sendCommands, !allowed)
      assert.deepEqual(role.group1List, ['Station'])
    }
    await page.setViewportSize({ width: 1440, height: 900 })
  }
  async function checkInstanceEditor() {
    const editor = page.locator('.instance-editor')
    const open = () => grid.locator('.mdi-pencil-outline').click()
    const save = editor.locator('.v-card-actions button').last()
    const managed = editor.locator('.instance-service input[type=checkbox]').first()
    const restart = editor.locator('.instance-service input[type=checkbox]').last()
    const number = editor.locator('.instance-fields > :nth-child(2) input').first()
    const checkFit = async () => {
      assert.ok(await editor.locator('.instance-body').evaluate((body) => body.scrollWidth <= body.clientWidth))
      const box = await save.boundingBox()
      assert.ok(box.y + box.height <= page.viewportSize().height)
    }
    await open()
    await save.click({ trial: true })
    await checkFit()
    assert.equal(await number.inputValue(), '1')
    assert.equal(await number.isEditable(), false)
    assert.ok(await managed.isChecked())
    await managed.press('Space')
    assert.ok(await restart.isDisabled())
    await editor.locator('.v-card-actions button').first().click()
    await editor.waitFor({ state: 'hidden' })
    await open()
    assert.ok(await managed.isChecked())
    await editor.locator('.instance-fields .v-select:not(.v-autocomplete, .v-combobox) .v-field').click()
    await page.getByRole('option').nth(2).click()
    await editor.locator('.instance-nodes input').first().fill('node-a')
    await editor.locator('.instance-nodes input').first().press('Enter')
    const [request] = await Promise.all([
      page.waitForRequest('**/updateProtocolDriverInstance'), save.click(),
    ])
    const body = request.postDataJSON()
    assert.equal(body.logLevel, 2)
    assert.deepEqual(body.nodeNames, ['node-a'])
    assert.equal(body.processManagement.startMode, 'auto')
    await editor.waitFor({ state: 'hidden' })
    await page.setViewportSize({ width: 390, height: 670 })
    await page.locator('.driver-instances-tab .admin-toolbar .mdi-plus').click()
    await editor.locator('.v-autocomplete input:visible').first().fill('TELEGRAF')
    await page.getByRole('option', { name: 'TELEGRAF', exact: true }).click()
    assert.equal(await number.inputValue(), '2')
    await checkFit()
    await page.keyboard.press('Escape')
    await editor.waitFor({ state: 'hidden' })
    await page.setViewportSize({ width: 1440, height: 900 })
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
    if (tab === 'users' || tab === 'roles') await checkAccount(tab)
    if (tab === 'drivers') await checkInstanceEditor()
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
  const panel = page.locator('.sys-content .v-window-item:visible')
  await page.locator('#panel-services:visible').waitFor()
  assert.equal(await panel.locator('.sys-counts dd').count(), 6)
  assert.equal(await page.locator('.cim-packages').count(), 0)
  const selectSystem = async (key) => {
    await page.locator('#sys-' + key).click()
    await page.locator('#panel-' + key + ':visible').waitFor()
    assert.equal(await panel.count(), 1)
  }
  await selectSystem('backup')
  const project = panel.locator('input[type=text]').first()
  await project.fill('test-project')
  await selectSystem('retention')
  const days = panel.locator('input[type=number]').first()
  await days.fill('45')
  await selectSystem('files')
  await selectSystem('cleanup')
  const execute = panel.locator('.mdi-delete-sweep-outline').locator('xpath=ancestor::button')
  assert.ok(await execute.isDisabled())
  const [preview] = await Promise.all([
    page.waitForRequest('**/pruneConfiguration'), panel.locator('.mdi-eye-outline').click(),
  ])
  assert.equal(preview.postDataJSON().confirm, false)
  await execute.click()
  assert.ok(await page.locator('.v-dialog .v-card-actions button').last().isDisabled())
  await page.keyboard.press('Escape')
  await page.locator('.v-dialog').waitFor({ state: 'hidden' })
  await selectSystem('backup')
  assert.equal(await project.inputValue(), 'test-project')
  await selectSystem('retention')
  assert.equal(await days.inputValue(), '45')
  await selectSystem('restarts')
  await panel.locator('button').first().click()
  await page.locator('.v-dialog .v-card-actions button').first().click()
  await selectSystem('mcp')
  const settingsHeader = panel.locator('.v-expansion-panel-title').first()
  await settingsHeader.click()
  const port = panel.locator('input[type=number]').first()
  await port.fill('6101')
  await settingsHeader.click()
  await selectSystem('ldap')
  await settingsHeader.click()
  const hours = panel.locator('input[type=number]').first()
  await hours.fill('12')
  await selectSystem('mcp')
  await settingsHeader.click()
  assert.equal(await port.inputValue(), '6101')
  await selectSystem('ldap')
  assert.equal(await hours.inputValue(), '12')
  await selectSystem('cim')
  await checkBody('.cim-packages')
  await page.setViewportSize({ width: 390, height: 700 })
  const picker = page.locator('.sys-picker .v-field')
  await picker.click()
  await page.getByRole('option').first().click()
  await page.locator('#panel-services:visible').waitFor()
  assert.ok(await page.locator('.sys-nav').isHidden())
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto(origin + '/#/admin?tab=tags')
  await grid.locator('.mdi-pencil-outline').click()
  const tagEditor = page.locator('.tag-editor')
  await checkTabs(tagEditor)
  const name = tagEditor.locator('.tag-body input').first()
  await name.fill('DEMO_EDIT')
  await tagEditor.locator('.mdi-function-variant').click()
  await checkBody('.calc-table')
  await tagEditor.locator('.mdi-text-box-outline').click()
  assert.equal(await name.inputValue(), 'DEMO_EDIT')
  await tagEditor.locator('.v-card-actions button').first().click()
  await tagEditor.waitFor({ state: 'hidden' })
  await grid.locator('.mdi-pencil-outline').click()
  assert.equal(await name.inputValue(), 'DEMO')
  await page.keyboard.press('Escape')
  await tagEditor.waitFor({ state: 'hidden' })
  await page.goto(origin + '/#/admin?tab=connections')
  await page.reload()
  await openEditor()
  await checkTabs(editor)
  const connectionName = editor.locator('.connection-general input').first()
  await connectionName.fill('Edited')
  await editor.getByRole('tab').nth(1).click()
  await editor.locator('.mdi-eye-outline').first().click()
  await checkBody('.v-dialog .admin-grid:has([data-column="field"])')
  await checkBody('.v-dialog .admin-grid:not(:has([data-column="field"]))')
  await editor.getByRole('tab').first().click()
  assert.equal((await saveEditor('updateProtocolConnection')).name, 'Edited')
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
}
