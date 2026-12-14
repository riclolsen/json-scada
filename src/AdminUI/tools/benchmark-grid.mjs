// Shared production-build harness for the virtual grid viewers.
import { createRequire } from 'node:module'
import { existsSync, readFileSync } from 'node:fs'
import { resolve, sep } from 'node:path'
import assert from 'node:assert/strict'

const { chromium } = createRequire(import.meta.url)('playwright-core')
const builds = process.argv.slice(2)
if (!builds.length) builds.push('dist')
export const origin = 'http://viewer.test'
const runs = Number(process.env.RUNS || 5)
export const stations = Array.from({ length: 30 }, (_, i) => 'Station ' + i)

async function measure(browser, build, viewer, fixture) {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  const errors = []
  page.on('pageerror', (e) => errors.push(e.message))
  await page.context().addCookies([{
    url: origin, name: 'json-scada-user',
    value: encodeURIComponent(JSON.stringify({ username: 'test', rights: { ackEvents: true, ackAlarms: true } })),
  }])
  const cdp = await page.context().newCDPSession(page)
  await cdp.send('Performance.enable')
  async function taskMs() {
    const { metrics } = await cdp.send('Performance.getMetrics')
    return metrics.find((m) => m.name === 'TaskDuration').value * 1000
  }
  let jsBytes = 0
  const { respond, exercise, query = '', firstText = 'Measurement 0' } = fixture()
  await page.route('**/*', async (route) => {
    const req = route.request()
    const url = new URL(req.url())
    if (url.origin !== origin) return route.abort()
    const path = url.pathname
    if (!path.startsWith('/assets/')) await new Promise((done) => setTimeout(done, 40))
    if (path.startsWith('/Invoke/') && await respond(route, path, req)) return
    if (path.startsWith('/Invoke/')) return route.fulfill({ json: { ok: true } })
    const file = resolve(build, path === '/' ? 'index.html' : '.' + path)
    if (!file.startsWith(resolve(build) + sep) || !existsSync(file))
      return route.fulfill({ status: 404, body: '' })
    if (path.endsWith('.js')) jsBytes += readFileSync(file).length
    return route.fulfill({ path: file })
  })
  const frame = () => page.evaluate(() => new Promise((done) =>
    requestAnimationFrame(() => requestAnimationFrame(() => done(performance.now())))))
  // Timestamp the first populated grid inside Chromium, independent of how
  // often the test runner polls. Allow a paint between the two callbacks.
  await page.addInitScript((viewer) => {
    const observer = new MutationObserver(() => {
      if (!document.querySelector('.' + viewer + '-grid tbody .qualif')) return
      observer.disconnect()
      requestAnimationFrame(() => requestAnimationFrame(() => {
        window.firstGridFrame = performance.now()
      }))
    })
    observer.observe(document, { childList: true, subtree: true })
  }, viewer)
  await page.goto(origin + '/#/' + viewer + '-viewer' + query)
  const grid = page.locator('.' + viewer + '-grid .v-table__wrapper')
  await page.waitForFunction(() => window.firstGridFrame)
  const firstFrameMs = await page.evaluate(() => window.firstGridFrame)
  await grid.getByText(firstText, { exact: true }).waitFor()
  const firstLoadTaskMs = await taskMs()
  const initialJs = jsBytes
  // Collect garbage only in a separate run so it cannot skew refresh timings.
  let metrics
  if (process.env.HEAP_ONLY === '1') {
    await cdp.send('HeapProfiler.collectGarbage')
    const { usedSize } = await cdp.send('Runtime.getHeapUsage')
    metrics = { heapMiB: usedSize / 1048576 }
  } else {
    metrics = await exercise({ page, grid, frame, taskMs })
  }
  await page.close()
  assert.deepEqual(errors, [])
  return { firstFrameMs, firstLoadTaskMs, initialJs, ...metrics }
}

export async function scrollGrid(grid, frame, taskMs, first = 'Measurement -1') {
  const before = await taskMs()
  await grid.evaluate(async (el) => {
    for (let i = 1; i <= 20; i++) {
      el.scrollTop = i * 300
      await new Promise(requestAnimationFrame)
    }
  })
  await frame()
  const scrollMs = await taskMs() - before
  assert(await grid.evaluate((el) => el.scrollTop >= 5900))
  assert.equal(await grid.getByText(first, { exact: true }).count(), 0)
  return scrollMs
}

export async function benchmark(viewer, fixture) {
  const browser = await chromium.launch({ executablePath: process.env.CHROMIUM || '/usr/bin/chromium' })
  try {
    const samples = Object.fromEntries(builds.map((build) => [build, []]))
    for (let i = 0; i < runs; i++)
      for (const build of i % 2 ? [...builds].reverse() : builds)
        samples[build].push(await measure(browser, build, viewer, fixture))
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
}
