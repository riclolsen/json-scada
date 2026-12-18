// Run from src/AdminUI after npm run build. Optional tools only:
// npm install --prefix /tmp/viewer-tools playwright-core
// NODE_PATH=/tmp/viewer-tools/node_modules node tools/benchmark-display.mjs [baseline-dist] [dist]
// Set REVISIT=1 to also time a fresh load of the same screen in the same engine.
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
  for (const screen of ['kaw2', 'svedala-overview', 'kor1']) {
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
