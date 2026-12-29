// Optional Chromium probe for server_realtime_auth's display-stream.test.js.
// Use the production UI and real socket. Stub only the surrounding admin APIs.
const { chromium } = require('playwright-core')
const { resolve, sep } = require('node:path')
const { existsSync } = require('node:fs')
const assert = require('node:assert/strict')

function distribution(values) {
  values.sort((a, b) => a - b)
  const at = p => values[Math.ceil(values.length * p) - 1]
  return { p50: at(0.5), p95: at(0.95), p99: at(0.99), max: at(1) }
}

module.exports = async function measureDisplay(t, server, origin, token) {
  const browser = await chromium.launch({ executablePath: process.env.CHROMIUM || '/usr/bin/chromium' })
  t.after(() => browser.close())
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  let connection
  server.on('upgrade', (req, socket) => {
    if (req.headers['user-agent']?.includes('Chrome')) connection = socket
  })
  const errors = []
  page.setDefaultTimeout(6000)
  page.on('pageerror', e => errors.push(e.message))
  await page.context().addCookies([
    { url: origin, name: 'json-scada-user', value: encodeURIComponent(JSON.stringify({ username: 'test', rights: {} })) },
    { url: origin, name: 'x-access-token', value: token },
  ])
  const dist = resolve(__dirname, '../dist')
  server.on('request', (req, res) => {
    res.setHeader('Content-Type', 'text/html')
    require('node:fs').createReadStream(resolve(dist, 'index.html')).pipe(res)
  })
  const labels = Array.from({ length: 1000 }, (_, i) => {
    const tag = i === 0 ? '1' : 'P' + (i + 1)
    const label = JSON.stringify({ attr: 'get', tag, type: 'Good' })
    return `<text id="p${i}" x="${i % 25 * 56}" y="${Math.floor(i / 25) * 20 + 15}" inkscape:label='${label}'><tspan>%d</tspan></text>`
  })
  // A conditional expression must switch dependencies after its selector changes.
  const expr = JSON.stringify({ attr: 'get', tag: '!EVAL V[1] ? V[500] : V[999]', type: 'Good' })
  labels.push(`<text id="conditional" inkscape:label='${expr}'><tspan>%d</tspan></text>`)
  const color = JSON.stringify({ attr: 'color', list: [
    { tag: 'P998', data: '0', param: '#008000' },
    { tag: 'P999', data: 'f', param: '#ff0000' },
  ] })
  labels.push(`<rect id="quality" width="5" height="5" inkscape:label='${color}'/>`)
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" viewBox="0 0 1400 800" font-size="10">${labels.join('')}</svg>`
  let pointPolls = 0
  await page.route('**/*', route => {
    const req = route.request()
    const url = new URL(req.url())
    if (url.origin !== origin) return route.abort()
    const path = url.pathname
    if (path === '/') return route.continue()
    if (path === '/svg/load.svg') return route.fulfill({ body: svg, contentType: 'image/svg+xml' })
    if (path === '/Invoke/' && req.postDataJSON().Body.NodesToRead?.length > 1) pointPolls++
    if (path.startsWith('/Invoke/'))
      return route.fulfill({ json: path.endsWith('/listDisplays') ? ['load.svg'] : { ok: true } })
    const file = resolve(dist, '.' + path)
    if (!file.startsWith(dist + sep) || !existsSync(file)) return route.abort()
    return route.fulfill({ path: file })
  })
  // The load worker and Chromium share the host clock. Each changed point
  // carries its raw source timestamp as its displayed numeric value.
  await page.addInitScript(() => {
    window.receipts = new Map()
    window.WebSocket = class extends WebSocket {
      constructor(...args) {
        super(...args)
        if (!this.url.endsWith('/Invoke/display')) return
        this.addEventListener('message', event => {
          const received = Date.now()
          const msg = JSON.parse(event.data)
          if (msg.type !== 'delta') return
          for (const row of msg.points) window.receipts.set(row._Properties._id, received)
        })
      }
    }
  })
  await page.goto(origin + '/#/display-viewer?screen=load')
  await page.waitForFunction(() => document.querySelector('#p999')?.textContent.trim() === '0')
  await page.evaluate(() => {
    window.framesWithChanges = 0
    const svg = document.querySelector('#p0').closest('svg')
    let changed = false
    window.written = new Set()
    window.samples = []
    window.reads = 0
    // Count even comparisons that skip the final DOM write. Instrument
    // only the 1,000 simple readings, leaving the production bundle intact.
    const descriptor = Object.getOwnPropertyDescriptor(Node.prototype, 'textContent')
    for (const span of svg.querySelectorAll('text[id^="p"] > tspan')) {
      Object.defineProperty(span, 'textContent', {
        get() { window.reads++; return descriptor.get.call(this) },
        set(value) { descriptor.set.call(this, value) },
      })
    }
    const changes = new MutationObserver(records => {
      changed = true
      for (const record of records) {
        const id = record.target.parentElement?.id
        if (!/^p\d+$/.test(id)) continue
        window.written.add(id)
        const key = Number(id.slice(1)) + 1
        const source = Number(descriptor.get.call(record.target))
        const dom = Date.now()
        const received = window.receipts.get(key)
        // The next animation frame gives the SVG a paint opportunity. This
        // is a browser timing estimate, not a physical monitor measurement.
        requestAnimationFrame(() => window.samples.push({ key, source, received, dom, frame: Date.now() }))
      }
    })
    changes.observe(svg, { characterData: true, childList: true, subtree: true })
    function sample() {
      if (changed) window.framesWithChanges++
      changed = false
      requestAnimationFrame(sample)
    }
    sample()
  })
  return async (seconds, collection, acknowledged) => {
    await page.waitForFunction(() => Number(document.querySelector('#p499').textContent) > 0)
    await page.waitForFunction(() => window.samples.length >= 500)
    const { frames, samples } = await page.evaluate(() => ({
      frames: window.framesWithChanges, samples: window.samples,
    }))
    const stored = await collection.find({ _id: { $gte: 1, $lte: 500 } },
      { projection: { value: 1 } }).sort({ _id: 1 }).toArray()
    assert.equal(samples.length, 500)
    assert.equal(new Set(samples.map(s => s.key)).size, 500)
    for (const sample of samples) {
      assert.equal(sample.source, stored[sample.key - 1].value)
      assert.ok(sample.source <= sample.received && sample.received <= sample.dom && sample.dom <= sample.frame)
    }
    const timing = {
      sourceToDom: distribution(samples.map(s => s.dom - s.source)),
      sourceToFrame: distribution(samples.map(s => s.frame - s.source)),
      socketToDom: distribution(samples.map(s => s.dom - s.received)),
    }
    if (acknowledged) {
      // Two visible points per display in each protocol batch.
      timing.ackToFrame = distribution(samples.map(s => s.frame - acknowledged[Math.floor((s.key - 1) / 2)]))
    }
    t.diagnostic(JSON.stringify({ browserMs: timing, samples: samples.length }))
    t.diagnostic('Chromium frames with SVG updates/s: ' + (frames / seconds).toFixed(1))
    assert.ok(frames / seconds >= 10)
    assert.equal(pointPolls, 0)
    await page.waitForFunction(() => document.querySelector('#conditional').textContent ===
      document.querySelector('#p499').textContent)
    // A timestamp-only event on a quiet point must not touch that object.
    await collection.updateOne({ _id: 999 }, { $set: { timeTag: new Date() } })
    await page.waitForTimeout(150)
    const stats = await page.evaluate(() => ({ reads: window.reads, written: [...window.written] }))
    t.diagnostic(`SVG text comparisons: ${stats.reads}, objects changed: ${stats.written.length}`)
    assert.equal(stats.reads, 500)
    assert.deepEqual(stats.written.sort(), Array.from({ length: 500 }, (_, i) => 'p' + i).sort())
    // Only the second tag of a multi-point color rule changes quality.
    await collection.updateOne({ _id: 999 }, { $set: { invalid: true } })
    await page.waitForFunction(() => document.querySelector('#quality').style.fill === 'rgb(255, 0, 0)')
    assert.equal(await page.evaluate(() => window.reads), 501)
    // A transport loss must resume HTTP reads and then replace stale state
    // from a new snapshot, even if the point changed while disconnected.
    const reconnect = page.waitForEvent('websocket')
    connection.destroy()
    await collection.updateOne({ _id: 1000 }, { $set: { value: 321 } })
    await reconnect
    assert.ok(pointPolls > 0)
    await page.waitForFunction(() => Number(document.querySelector('#p999').textContent) === 321)
    assert.deepEqual(errors, [])
    await page.close()
  }
}
