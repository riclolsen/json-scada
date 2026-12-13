// From src/AdminUI after npm run build, using an optional local Playwright install:
// npm install --prefix /tmp/viewer-tools playwright-core
// NODE_PATH=/tmp/viewer-tools/node_modules node tools/benchmark-events.mjs [baseline-dist] [dist]
// All requests are intercepted. No running server, credentials or live writes.
import { createRequire } from 'node:module'
import { existsSync, readFileSync } from 'node:fs'
import { resolve, sep } from 'node:path'
import assert from 'node:assert/strict'

const { chromium } = createRequire(import.meta.url)('playwright-core')
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM || '/usr/bin/chromium' })
const builds = process.argv.slice(2)
if (!builds.length) builds.push('dist')
const origin = 'http://viewer.test'
const runs = Number(process.env.RUNS || 5)
const stations = Array.from({ length: 30 }, (_, i) => 'Station ' + i)

function events(count, offset) {
  return Array.from({ length: count }, (_, i) => {
    const id = i - offset
    const station = stations[(id + stations.length) % stations.length]
    const time = new Date(Date.UTC(2026, 1, 1) - id * 1543).toISOString()
    return {
      NodeId: { Id: 'TAG' + id },
      _Properties: { event_id: 'id' + id, pointKey: 10000 + id, priority: (id + 5) % 5,
        group1: station, description: station + '~Measurement ' + id },
      HistoryData: [{ SourceTimestamp: time, ServerTimestamp: time, SourceTimestampOk: true,
        Acknowledge: (id + 2) % 2, Value: { Body: 'Value ' + id, Quality: 0 } }],
    }
  })
}

async function measure(build) {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  const errors = []
  page.on('pageerror', (e) => errors.push(e.message))
  await page.context().addCookies([{
    url: origin, name: 'json-scada-user',
    value: encodeURIComponent(JSON.stringify({ username: 'test', rights: { ackEvents: true } })),
  }])
  const cdp = await page.context().newCDPSession(page)
  await cdp.send('Performance.enable')
  async function taskMs() {
    const { metrics } = await cdp.send('Performance.getMetrics')
    return metrics.find((m) => m.name === 'TaskDuration').value * 1000
  }
  let jsBytes = 0
  let offset = 0
  await page.route('**/*', async (route) => {
    const req = route.request()
    const url = new URL(req.url())
    if (url.origin !== origin) return route.abort()
    const path = url.pathname
    if (!path.startsWith('/assets/')) await new Promise((done) => setTimeout(done, 40))
    if (path === '/Invoke/') {
      const { ServiceId, Body } = req.postDataJSON()
      const Results = ServiceId === 662 ? events(Body.HistoryReadDetails.ParameterData.NumValuesPerNode, offset)
        : ServiceId === 100000001 ? stations.map((Body) => ({ Value: { Body } })) : []
      return route.fulfill({ json: {
        ServiceId: ServiceId === 662 ? 665 : ServiceId === 100000001 ? 100000002 : 632,
        Body: { ResponseHeader: { RequestHandle: Body.RequestHeader.RequestHandle, ServiceResult: 0 }, Results },
      } })
    }
    if (path.startsWith('/Invoke/')) return route.fulfill({ json: { ok: true } })
    const file = resolve(build, path === '/' ? 'index.html' : '.' + path)
    if (!file.startsWith(resolve(build) + sep) || !existsSync(file))
      return route.fulfill({ status: 404, body: '' })
    if (path.endsWith('.js')) jsBytes += readFileSync(file).length
    return route.fulfill({ path: file })
  })
  const frame = () => page.evaluate(() => new Promise((done) =>
    requestAnimationFrame(() => requestAnimationFrame(() => done(performance.now())))))
  // Wait for the response before sampling two frames, even for an unchanged feed.
  async function query(trigger) {
    const start = await taskMs()
    const response = page.waitForResponse((r) =>
      r.url() === origin + '/Invoke/' && r.request().postDataJSON().ServiceId === 662)
    await trigger()
    await (await response).finished()
    await frame()
    return await taskMs() - start
  }
  // Timestamp the first populated grid inside Chromium, independent of how
  // often the test runner polls. Allow a paint between the two callbacks.
  await page.addInitScript(() => {
    const observer = new MutationObserver(() => {
      if (!document.querySelector('.events-grid tbody .qualif')) return
      observer.disconnect()
      requestAnimationFrame(() => requestAnimationFrame(() => {
        window.firstEventFrame = performance.now()
      }))
    })
    observer.observe(document, { childList: true, subtree: true })
  })
  await page.goto(origin + '/#/events-viewer')
  const grid = page.locator('.events-grid .v-table__wrapper')
  await page.waitForFunction(() => window.firstEventFrame)
  const firstFrameMs = await page.evaluate(() => window.firstEventFrame)
  await grid.getByText('Measurement 0', { exact: true }).waitFor()
  const firstLoadTaskMs = await taskMs()
  const initialJs = jsBytes
  const repeatMs = await query(() => page.keyboard.press('1'))
  offset = 1
  const updateMs = await query(() => page.keyboard.press('1'))
  await grid.getByText('Measurement -1', { exact: true }).waitFor()
  const before = await taskMs()
  await grid.evaluate(async (el) => {
    for (let i = 1; i <= 20; i++) {
      el.scrollTop = i * 300
      await new Promise(requestAnimationFrame)
    }
  })
  await frame()
  const scrollMs = await taskMs() - before
  assert(await grid.evaluate((el) => el.scrollTop >= 5900 && !el.textContent.includes('Measurement -1')))
  await page.keyboard.press('5')
  await frame()
  const historyMs = await query(() => page.locator('.viewer-query button').click())
  await page.locator('.events-root').getByText('2500', { exact: true }).waitFor()
  await page.close()
  assert.deepEqual(errors, [])
  return { firstFrameMs, firstLoadTaskMs, initialJs, repeatMs, updateMs, scrollMs, historyMs }
}

try {
  const samples = Object.fromEntries(builds.map((build) => [build, []]))
  for (let i = 0; i < runs; i++)
    for (const build of i % 2 ? [...builds].reverse() : builds)
      samples[build].push(await measure(build))
  for (const [build, rows] of Object.entries(samples)) {
    const median = {}
    for (const key of Object.keys(rows[0])) {
      const values = rows.map((row) => row[key]).sort((a, b) => a - b)
      const mid = Math.floor(values.length / 2)
      median[key] = +((values[mid] + values[values.length - 1 - mid]) / 2).toFixed(2)
    }
    console.log(build, median)
  }
} finally {
  await browser.close()
}
