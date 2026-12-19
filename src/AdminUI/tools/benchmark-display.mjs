// Run from src/AdminUI after npm run build. Optional tools only:
// npm install --prefix /tmp/viewer-tools playwright-core
// NODE_PATH=/tmp/viewer-tools/node_modules node tools/benchmark-display.mjs [baseline-dist] [dist]
// Set REVISIT=1 to also time a fresh load of the same screen in the same engine.
// REPLAY=1 runs the Time Machine regression check instead of timings.
// Playwright handles every request locally. No running server or login is used.
import { createRequire } from 'node:module'
import { existsSync, readFileSync } from 'node:fs'
import { resolve, sep } from 'node:path'
import assert from 'node:assert/strict'

const { chromium } = createRequire(import.meta.url)('playwright-core')
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM || '/usr/bin/chromium' })
const builds = process.argv.slice(2)
if (!builds.length) builds.push('dist')
const runs = Number(process.env.RUNS || 5)
const origin = 'http://viewer.test'

function readResponse({ RequestHeader, NodesToRead = [] }) {
  return {
    ServiceId: 632,
    Body: {
      ResponseHeader: {
        RequestHandle: RequestHeader.RequestHandle,
        ServiceResult: 0,
        Timestamp: new Date().toISOString(),
      },
      Results: NodesToRead.map(({ NodeId: { Id } }, i) => ({
        NodeId: { IdType: 1, Id: String(Id) },
        Value: { Type: 11, Body: Id === -1 ? 0 : 42, Quality: 0 },
        _Properties: { _id: typeof Id === 'number' ? Id : 1000000 + i, type: 'analog' },
      })),
    },
  }
}

// Hold the first seek until the next one has rendered, including its plots.
async function checkReplay(page) {
  const held = []
  const date = page.locator('.tm-fields input[type=date]')
  const time = page.locator('.tm-fields input[type=time]')
  await page.route('**/Invoke/', async (route) => {
    const body = route.request().postDataJSON().Body
    if (!body.HistoryReadDetails) return route.fallback()
    const { StartTime, EndTime } = body.HistoryReadDetails.ParameterData
    const end = Date.parse(EndTime)
    const value = new Date(end).getSeconds()
    const snapshot = StartTime === EndTime
    const response = {
      ServiceId: 665,
      Body: {
        ResponseHeader: { RequestHandle: body.RequestHeader.RequestHandle, ServiceResult: 0 },
        Results: body.NodesToRead.map(({ NodeId }) => ({
          NodeId,
          StatusCode: 0,
          HistoryData: (snapshot ? [0] : [-300000, 0]).map((offset) => ({
            Value: { Type: 11, Body: value, Quality: 0 },
            ServerTimestamp: new Date(end + offset).toISOString(),
          })),
        })),
      },
    }
    if (end === new Date(2024, 0, 1, 12, 34, 14).getTime()) response.Body.Results = []
    if (end === new Date(2024, 0, 1, 12, 34, 15).getTime())
      response.Body.ResponseHeader.ServiceResult = 0x80000000
    if (end === new Date(2024, 0, 1, 12, 34, 12).getTime()) {
      held.push({ route, response, snapshot, newest: body._NewestFirst, span: end - Date.parse(StartTime) })
      return
    }
    await route.fulfill({ json: response })
  })
  await page.locator('[title="Time Machine"]').first().click()
  assert.ok(await page.locator('.display-datetime').isVisible())
  await date.fill('2024-01-01')
  await time.fill('12:34:12')
  const count = await page.evaluate(() => window.engine.plotBindings.length)
  assert.ok(count)
  for (let i = 0; i < 100 && held.length < count + 1; i++) await page.waitForTimeout(25)
  assert.equal(held.length, count + 1)
  assert.equal(await page.locator('.dd-date').textContent(), '2024-01-01')
  assert.equal(await page.locator('.dd-time').textContent(), '12:34:12')
  assert.ok(await page.locator('.tm-pending').evaluate((container) =>
    [container, container.querySelector('svg')].every((el) => {
      const style = getComputedStyle(el)
      return style.filter === 'none' && style.opacity === '1'
    })
  ), 'Seeking should keep the display sharp and at full opacity')
  for (const request of held.filter((r) => !r.snapshot)) {
    assert.equal(request.newest, true)
    assert.equal(request.span, 600000)
  }
  await page.locator('.tm-steps button').nth(2).click()
  assert.ok(await page.evaluate(() => window.engine.plotBindings.every(
    (b) => !b.vals.length && !b.times.length && !b.poly.hasAttribute('points')
  )))
  await page.waitForFunction(() => !document.querySelector('.tm-pending'))
  await Promise.all(held.map(async ({ route, response }) => {
    await route.fulfill({ json: response })
    await (await route.request().response()).finished()
  }))
  await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))))
  assert.ok(await page.evaluate(() => {
    const engine = window.engine
    const end = new Date(2024, 0, 1, 12, 34, 13).getTime()
    return [...engine.valueByKey.values()].every((st) => st.value === 13) &&
      engine.plotBindings.every((b) => b.times.length === 2 && b.times[1] === end &&
        b.vals.every((v) => v === 13) && b.poly.getAttribute('points'))
  }))
  for (const label of ['No data', 'Error!']) {
    await page.locator('.tm-steps button').nth(2).click()
    await page.waitForFunction((text) => document.querySelector('.tm-status').innerText === text, label)
    assert.ok(await page.evaluate(() => window.engine.plotBindings.every((b) => !b.times.length)))
  }
  await time.fill('00:00:00')
  await page.locator('.tm-steps button').nth(1).click()
  assert.equal(await date.inputValue(), '2023-12-31')
  assert.equal(await time.inputValue(), '23:59:59')
  await page.setViewportSize({ width: 360, height: 760 })
  await page.waitForFunction(() => {
    const bar = document.querySelector('.tm-bar')
    return bar.scrollWidth <= bar.clientWidth
  })
  await page.locator('.tm-track input').press('ArrowLeft')
  assert.equal(await time.inputValue(), '23:59:58')
  const play = page.locator('.tm-play')
  const step = page.locator('.tm-playback input')
  await step.fill('0')
  assert.ok(await play.isDisabled())
  await step.fill('7')
  await page.locator('.tm-playback select').selectOption('0.5')
  await play.click()
  await page.waitForFunction(() => document.querySelector('.tm-fields input[type=time]').value === '00:00:12')
  await play.click()
  assert.equal(await date.inputValue(), '2024-01-01')
  await page.waitForTimeout(750)
  assert.equal(await time.inputValue(), '00:00:12')
  assert.equal(await page.locator('.dd-date').textContent(), '2024-01-01')
  assert.equal(await page.locator('.dd-time').textContent(), '00:00:12')
  assert.equal(await play.getAttribute('aria-label'), 'Play')
  await play.click()
  await page.locator('.tm-track input').press('ArrowLeft')
  assert.equal(await play.getAttribute('aria-label'), 'Play')
  await page.locator('.tm-live').click()
  await page.waitForFunction(() => [...window.engine.valueByKey.values()].every((st) => st.value === 42))
}

async function measure(build, screen) {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  const errors = []
  page.on('pageerror', (error) => errors.push(error.message))
  await page.context().addCookies([{
    url: origin,
    name: 'json-scada-user',
    value: encodeURIComponent(JSON.stringify({ username: 'test', rights: { isAdmin: true } })),
  }])
  let jsBytes = 0
  await page.route('**/*', async (route) => {
    const req = route.request()
    const url = new URL(req.url())
    if (url.origin !== origin) return route.abort()
    const path = url.pathname
    if (!path.startsWith('/assets/')) await new Promise((done) => setTimeout(done, 40))
    if (path === '/Invoke/') return route.fulfill({ json: readResponse(req.postDataJSON().Body) })
    if (path.startsWith('/Invoke/'))
      return route.fulfill({ json: path.endsWith('/listDisplays') ? [screen + '.svg'] : { ok: true } })
    if (path === '/svg/' + screen + '.svg') return route.fulfill({ path: '../../svg/' + screen + '.svg' })
    const file = resolve(build, path === '/' ? 'index.html' : '.' + path)
    if (!file.startsWith(resolve(build) + sep) || !existsSync(file))
      return route.fulfill({ status: 404, body: '' })
    if (!path.endsWith('.js')) return route.fulfill({ path: file })
    const source = readFileSync(file, 'utf8')
    jsBytes += Buffer.byteLength(source)
    // Instrument only the response, leaving production files untouched. Two
    // frames give the first bound SVG a paint opportunity before sampling.
    const body = source.replace('applyBindings(){', `applyBindings(){
      if (!window.engine) {
        window.engine = this
        requestAnimationFrame(() => requestAnimationFrame(() => window.boundFrame = performance.now()))
      }`)
    return route.fulfill({ contentType: 'application/javascript', body })
  })
  await page.goto(origin + '/#/display-viewer?screen=' + screen)
  await page.waitForFunction(() => window.boundFrame, null, { timeout: 10000 })
  if (screen === 'plc_level_control') {
    await checkReplay(page)
    await page.close()
    assert.deepEqual(errors, [])
    console.log(build, 'Time Machine passed')
    return
  }
  if (screen === 'kor1')
    await page.waitForFunction(() => window.engine.svgEl.querySelectorAll('[id^="vg_"]').length === 2)
  const revisit = process.env.REVISIT === '1'
  const metrics = await page.evaluate(async (url) => {
    const engine = window.engine
    clearTimeout(engine.refreshTimer)
    const timings = {}
    if (url) {
      const start = performance.now()
      const count = engine.bindings.length
      const points = engine.valueByKey.size
      await engine.loadScreen(url)
      clearTimeout(engine.refreshTimer)
      await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)))
      timings.revisitMs = performance.now() - start
      if (count !== engine.bindings.length || points !== engine.valueByKey.size)
        throw new Error('Revisit changed the binding or point count')
    }
    const observer = new MutationObserver(() => {})
    observer.observe(engine.svgEl, { subtree: true, attributes: true, childList: true })
    function loop(change) {
      const start = performance.now()
      for (let n = 0; n < 60; n++) {
        if (change) for (const state of engine.valueByKey.values()) state.value = 42 + n % 2
        engine.applyBindings()
        engine.updateAnnotations()
        engine.svgEl.getBoundingClientRect() // include synchronous style/layout
      }
      return { ms: (performance.now() - start) / 60, mutations: observer.takeRecords().length / 60 }
    }
    const stable = loop(false)
    const changing = loop(true)
    observer.disconnect()
    return {
      ...timings, boundFrameMs: window.boundFrame, points: engine.valueByKey.size, bindings: engine.bindings.length,
      stableMs: stable.ms, stableWrites: stable.mutations, changingMs: changing.ms,
    }
  }, revisit ? '/svg/' + screen + '.svg' : null)
  await page.close()
  assert.deepEqual(errors, [])
  assert(metrics.points && metrics.bindings, 'Expected live points and bindings')
  return { jsBytes, ...metrics }
}

try {
  if (process.env.REPLAY === '1') {
    for (const build of builds) await measure(build, 'plc_level_control')
  } else for (const screen of ['kaw2', 'svedala-overview', 'kor1']) {
    const samples = Object.fromEntries(builds.map((build) => [build, []]))
    for (let i = 0; i < runs; i++)
      for (const build of i % 2 ? [...builds].reverse() : builds)
        samples[build].push(await measure(build, screen))
    for (const [build, rows] of Object.entries(samples)) {
      const median = {}
      for (const key of Object.keys(rows[0])) {
        const values = rows.map((row) => row[key]).sort((a, b) => a - b)
        const mid = Math.floor(values.length / 2)
        median[key] = +((values[mid] + values[values.length - 1 - mid]) / 2).toFixed(2)
      }
      console.log(screen, build, median)
    }
  }
} finally {
  await browser.close()
}
