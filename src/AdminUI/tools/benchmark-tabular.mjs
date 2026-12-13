// From src/AdminUI after npm run build. All requests are intercepted locally.
// npm install --prefix /tmp/viewer-tools playwright-core
// NODE_PATH=/tmp/viewer-tools/node_modules node tools/benchmark-tabular.mjs [baseline-dist] [dist]
// Set ALARMS=1 for point-based alarm mode or HEAP_ONLY=1 for retained heap.
import assert from 'node:assert/strict'
import { benchmark, origin, scrollGrid, stations } from './benchmark-grid.mjs'

const alarms = process.env.ALARMS === '1'
const firstText = 'Bay 0 | Measurement 0'
const count = 5000

function points(changed) {
  return Array.from({ length: count }, (_, i) => {
    const digital = i % 4 === 1
    const update = changed && i % 5 === 0
    const time = new Date(Date.UTC(2026, 1, 1) - i * 1543 + (update ? 1000 : 0))
    const alarmed = alarms ? !digital : i % 10 === 0
    return {
      NodeId: { IdType: 1, Id: 'TAG' + i },
      SourceTimestamp: time,
      Value: { Type: digital ? 1 : 11, Body: digital ? !update : i + (update ? 1 : 0), Quality: 0 },
      _Properties: {
        _id: i + 1, group1: stations[alarms ? i % stations.length : 0], group2: 'Bay ' + (i % 20),
        description: 'Measurement ' + i, type: digital ? 'digital' : 'analog',
        unit: 'kV', stateTextTrue: 'On', stateTextFalse: 'Off', alarmState: 1,
        priority: i % 5, alarmed, timeTagAlarm: alarmed ? time : null,
        alarmDisabled: !alarms && i % 7 === 1, commandOfSupervised: digital ? 10000 + i : 0,
        alarmRange: alarmed && !digital ? 1 : 0,
      },
    }
  })
}

await benchmark('tabular', () => {
  let reads = 0
  async function respond(route, path, req) {
    if (path !== '/Invoke/') return
    const { ServiceId, Body } = req.postDataJSON()
    const groups = ServiceId === 100000001
    let Results = []
    if (groups) Results = stations.map((Body) => ({ Value: { Body } }))
    else if (Body.ContentFilter) {
      // Isolate scrolling from subsequent automatic polls.
      if (++reads > 3) {
        await route.abort()
        return true
      }
      Results = points(reads === 3)
    }
    await route.fulfill({ json: {
      ServiceId: groups ? 100000002 : 632,
      Body: { ResponseHeader: { RequestHandle: Body.RequestHeader.RequestHandle, ServiceResult: 0 }, Results },
    } })
    return true
  }

  async function exercise({ page, grid, frame, taskMs }) {
    const status = '.viewer-bar .fan'
    async function refresh() {
      const prev = await page.locator(status).evaluate((el) => el.previousElementSibling.textContent)
      const start = await taskMs()
      const response = await page.waitForResponse((r) =>
        r.url() === origin + '/Invoke/' && !!r.request().postDataJSON().Body.ContentFilter)
      await response.finished()
      await page.waitForFunction(([selector, old]) =>
        document.querySelector(selector).previousElementSibling.textContent !== old, [status, prev])
      await frame()
      return await taskMs() - start
    }
    assert.equal(await page.locator('.viewer-bar b').innerText(), String(count))
    const repeatMs = await refresh()
    const updateMs = await refresh()
    await grid.getByText('1.000 kV', { exact: true }).waitFor()
    const scrollMs = await scrollGrid(grid, frame, taskMs, firstText)
    const before = await taskMs()
    if (alarms) await page.locator('.alm-chip').first().click()
    else await page.keyboard.press('1')
    await page.waitForFunction((n) => document.querySelector('.viewer-bar b').textContent === String(n),
      alarms ? 4000 : 1250)
    await frame()
    const filterMs = await taskMs() - before
    return { repeatMs, updateMs, scrollMs, filterMs }
  }
  const query = alarms ? '?mode=ALARMS_VIEWER' : '?subst=Station%200'
  return { respond, exercise, query, firstText }
})
