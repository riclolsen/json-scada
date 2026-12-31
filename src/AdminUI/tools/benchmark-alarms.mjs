// From src/AdminUI after npm run build. All requests are intercepted locally.
// npm install --prefix /tmp/viewer-tools playwright-core
// NODE_PATH=/tmp/viewer-tools/node_modules node tools/benchmark-alarms.mjs [baseline-dist] [dist]
import { benchmark, origin, scrollGrid, stations } from './benchmark-grid.mjs'

function alarms(count, offset, historical) {
  return Array.from({ length: count }, (_, index) => {
    const id = historical ? count - index : index - offset
    const point = (id + 1000) % 1000
    const time = Date.UTC(2026, 1, 1) - id * 1543
    const active = historical ? id % 4 === 0 : id < 1000
    const ack = (active || historical) && id % 2 ? 1 : 0
    return {
      _id: 'alarm' + id, pointKey: 10000 + point, tag: 'TAG' + point,
      group1: stations[point % stations.length], description: 'Measurement ' + id,
      type: 'analog', priority: point % 5, value: id, valueString: id + ' kV',
      alarmText: 'High', alarmRange: 1, active, ack, ackUser: ack ? 'test' : null,
      timeTag: new Date(time), timeTagAtSource: new Date(time - 12),
      timeTagAck: ack ? new Date(time + 250) : null,
      timeTagNormal: active ? null : new Date(time + 500),
    }
  })
}

await benchmark('alarms', () => {
  let reads = 0
  async function respond(route, path, req) {
    if (path === '/Invoke/auth/listAlarms') {
      const { mode, limit } = req.postDataJSON()
      const historical = mode === 'historical'
      if (!historical && ++reads > 3) {
        // Isolate scrolling and mode switching from the next periodic refresh.
        await route.abort()
      } else {
        await route.fulfill({ json: {
          alarms: alarms(limit || 5000, reads >= 3 ? 1 : 0, historical), limited: false,
        } })
      }
      return true
    }
    if (path === '/Invoke/') {
      const { ServiceId, Body } = req.postDataJSON()
      const groups = ServiceId === 100000001
      await route.fulfill({ json: {
        ServiceId: groups ? 100000002 : 632,
        Body: {
          ResponseHeader: { RequestHandle: Body.RequestHeader.RequestHandle, ServiceResult: 0 },
          Results: groups ? stations.map((Body) => ({ Value: { Body } })) : [],
        },
      } })
      return true
    }
  }

  async function exercise({ page, grid, frame, taskMs }) {
    const count = (n) => page.waitForFunction((value) =>
      document.querySelector('.viewer-bar b')?.textContent === String(value), n)
    const modes = page.locator('.viewer-bar .v-btn-toggle button')
    const status = () => page.locator('.viewer-bar .fan').evaluate((el) => el.previousElementSibling.textContent)
    async function refresh() {
      const prev = await status()
      const start = await taskMs()
      const response = await page.waitForResponse(origin + '/Invoke/auth/listAlarms')
      await response.finished()
      // Wait for the clock to advance, including on a no-change poll.
      await page.waitForFunction((old) =>
        document.querySelector('.viewer-bar .fan').previousElementSibling.textContent !== old, prev)
      await frame()
      return await taskMs() - start
    }
    const repeatMs = await refresh()
    const updateMs = await refresh()
    await grid.getByText('Measurement -1', { exact: true }).waitFor()
    const scrollMs = await scrollGrid(grid, frame, taskMs)
    const before = await taskMs()
    await modes.filter({ hasText: 'Aggregated' }).click()
    await count(1000)
    await frame()
    const aggregateMs = await taskMs() - before
    await modes.filter({ hasText: 'Historical' }).click()
    await frame()
    const start = await taskMs()
    await page.locator('.viewer-query button.v-btn').click()
    await count(2500)
    await frame()
    const historyMs = await taskMs() - start
    return { repeatMs, updateMs, scrollMs, aggregateMs, historyMs }
  }
  return { respond, exercise }
})
