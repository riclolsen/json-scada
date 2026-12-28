// Optional Chromium probe of the Tabular Viewer for server_realtime_auth's
// display-stream.test.js: production UI, real socket, stubbed HTTP reads.
const { chromium } = require('playwright-core')
const { createReadStream, existsSync } = require('node:fs')
const { resolve, sep } = require('node:path')
const { setTimeout: delay } = require('node:timers/promises')
const assert = require('node:assert/strict')

const ROWS = 5000

module.exports = async function checkTabular(t, server, origin, token, collection) {
  await collection.createIndex({ group1: 1, group2: 1 }) // as in production: keeps the order
  const now = new Date()
  await collection.insertMany(Array.from({ length: ROWS }, (_, i) => ({
    _id: 10000 + i, tag: 'G' + i, group1: 'BIG', group2: 'bay' + i % 20, type: 'analog', value: 0,
    unit: 'ms', description: 'Point ' + i, priority: 2, alarmed: false, alarmDisabled: false, alarmRange: 0,
    invalid: false, commandOfSupervised: 0, timeTag: now,
  })))
  const browser = await chromium.launch({ executablePath: process.env.CHROMIUM || '/usr/bin/chromium' })
  t.after(() => browser.close())
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  page.setDefaultTimeout(8000)
  const errors = []
  page.on('pageerror', e => errors.push(e.message))
  await page.context().addCookies([
    { url: origin, name: 'json-scada-user',
      value: encodeURIComponent(JSON.stringify({ username: 'test', rights: { ackAlarms: true } })) },
    { url: origin, name: 'x-access-token', value: token },
  ])
  let sockets = [], refuse = false
  server.prependListener('upgrade', (req, socket) => {
    if (!req.headers['user-agent']?.includes('Chrome')) return
    if (refuse) return socket.destroy()
    sockets.push(socket)
    socket.on('close', () => { sockets = sockets.filter(s => s !== socket) })
  })
  const dist = resolve(__dirname, '../dist')
  server.on('request', (req, res) => {
    res.setHeader('Content-Type', 'text/html')
    createReadStream(resolve(dist, 'index.html')).pipe(res)
  })
  let filteredReads = 0
  await page.route('**/*', route => {
    const req = route.request()
    const url = new URL(req.url())
    if (url.origin !== origin) return route.abort()
    if (url.pathname === '/') return route.continue()
    if (url.pathname === '/Invoke/') {
      const { ServiceId, Body } = req.postDataJSON()
      const groups = ServiceId === 100000001
      if (Body.ContentFilter) filteredReads++
      return route.fulfill({ json: {
        ServiceId: groups ? 100000002 : 632,
        Body: {
          ResponseHeader: { RequestHandle: Body.RequestHeader.RequestHandle, ServiceResult: 0 },
          Results: groups ? ['A', 'BIG'].map(Body => ({ Value: { Body } })) : Body.ContentFilter ? [{
            StatusCode: 0, NodeId: { IdType: 1, Id: 'HTTP' }, Value: { Type: 11, Body: 1, Quality: 0 },
            _Properties: { _id: 99, group1: 'BIG', group2: 'x', description: 'By HTTP', priority: 1, unit: '' },
          }] : [],
        },
      } })
    }
    if (url.pathname.startsWith('/Invoke/')) return route.fulfill({ json: { ok: true } })
    const file = resolve(dist, '.' + url.pathname)
    if (!file.startsWith(dist + sep) || !existsSync(file)) return route.fulfill({ status: 404, body: '' })
    return route.fulfill({ path: file })
  })
  const cdp = await page.context().newCDPSession(page)
  await cdp.send('Performance.enable')
  const taskMs = async () => (await cdp.send('Performance.getMetrics')).metrics
    .find(m => m.name === 'TaskDuration').value * 1000
  const count = n => page.waitForFunction(n =>
    document.querySelector('.viewer-bar b')?.textContent === String(n), n)
  const reading = i => page.locator('.tabular-grid tbody tr')
    .filter({ has: page.getByText(`bay${i % 20} | Point ${i}`, { exact: true }) }).locator('.reading').innerText()

  await page.goto(origin + '/#/tabular-viewer?subst=BIG')
  await count(ROWS)
  // 100 changes per second in the station. The first rows are the points of
  // bay0: 0, 20, 40... The value is the time of the write.
  await page.evaluate(() => {
    window.delays = []
    window.updates = 0
    new MutationObserver(records => {
      let changed = false
      for (const { target } of records) {
        const cell = (target.nodeType === 3 ? target.parentElement : target)?.closest('.reading')
        const value = cell && parseFloat(cell.textContent)
        if (value > 1e12) { window.delays.push(Date.now() - value); changed = true }
      }
      if (changed) window.updates++
    }).observe(document.querySelector('.tabular-grid tbody'), { characterData: true, childList: true, subtree: true })
  })
  if (process.env.PROFILE) { await cdp.send('Profiler.enable'); await cdp.send('Profiler.start') }
  const before = await taskMs(), start = Date.now()
  let last
  for (let n = 0; n < 50; n++) {
    await delay(Math.max(0, start + n * 100 - Date.now()))
    last = Date.now()
    await collection.bulkWrite(Array.from({ length: 10 }, (_, i) => ({ updateOne: {
      filter: { _id: 10000 + (i === 0 ? 20 * (n % 10) : (n * 9 + i) * 7 % ROWS) },
      update: { $set: { value: last, timeTag: new Date(last) } },
    } })))
  }
  await delay(500)
  const cpu = (await taskMs() - before) / (Date.now() - start) * 100
  if (process.env.PROFILE) require('node:fs').writeFileSync(process.env.PROFILE, JSON.stringify((await cdp.send('Profiler.stop')).profile))
  const { delays, updates } = await page.evaluate(() => ({ delays: window.delays.sort((a, b) => a - b), updates: window.updates }))
  t.diagnostic(JSON.stringify({ rows: ROWS, gridUpdatesPerSecond: updates / 5,
    writeToCellMs: { p50: delays[delays.length >> 1], max: delays.at(-1) }, browserCpuPercent: +cpu.toFixed(1) }))
  assert.equal(await reading(180), last.toFixed(3) + ' ms')
  assert.ok(delays.at(-1) < 1000)
  assert.equal(filteredReads, 0, 'the open socket must replace the HTTP reads')
  assert.equal(sockets.length, 1)

  // A paused grid has no subscription and keeps its values.
  const box = page.locator('.viewer-bar input[type=checkbox]').last()
  await box.check()
  await collection.updateOne({ _id: 10000 }, { $set: { value: 5, timeTag: new Date() } })
  await delay(600)
  assert.equal(sockets.length, 0)
  assert.notEqual(await reading(0), '5.000 ms')
  await box.uncheck()
  await page.getByText('5.000 ms', { exact: true }).waitFor()

  // The bay of another selection, then the active alarms, newest first.
  await page.goto(origin + '/#/tabular-viewer?subst=BIG&bay=bay3')
  await count(ROWS / 20)
  await page.goto(origin + '/#/tabular-viewer?mode=ALARMS_VIEWER')
  await delay(1000) // the count of the previous selection is still there
  const base = Number(await page.locator('.viewer-bar b').innerText())
  for (const i of [1, 2])
    await collection.updateOne({ _id: 10000 + i },
      { $set: { alarmed: true, timeTagAlarm: new Date(Date.now() + i * 1000), timeTag: new Date() } })
  await page.getByText('bay2 | Point 2', { exact: true }).waitFor()
  await page.getByText('bay1 | Point 1', { exact: true }).waitFor()
  assert.match(await page.locator('.tabular-grid tbody .descr-cell').first().innerText(), /Point 2$/)
  await collection.updateMany({ _id: { $in: [10001, 10002] } }, { $set: { alarmed: false } })
  await count(base)
  assert.equal(filteredReads, 0)
  assert.equal(sockets.length, 1)

  // Without the socket the grid is read by HTTP.
  refuse = true
  sockets[0].destroy()
  await page.goto(origin + '/#/tabular-viewer?subst=BIG')
  await page.getByText('x | By HTTP', { exact: true }).waitFor()
  assert.ok(filteredReads > 0)
  assert.deepEqual(errors, [])
  await page.close()
}
