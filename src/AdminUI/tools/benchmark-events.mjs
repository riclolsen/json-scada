// From src/AdminUI after npm run build, using an optional local Playwright install:
// npm install --prefix /tmp/viewer-tools playwright-core
// NODE_PATH=/tmp/viewer-tools/node_modules node tools/benchmark-events.mjs [baseline-dist] [dist]
// All requests are intercepted. No running server, credentials or live writes.
import { benchmark, origin, scrollGrid, stations } from './benchmark-grid.mjs'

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

await benchmark('events', () => {
  let offset = 0
  async function respond(route, path, req) {
    if (path === '/Invoke/') {
      const { ServiceId, Body } = req.postDataJSON()
      const Results = ServiceId === 662 ? events(Body.HistoryReadDetails.ParameterData.NumValuesPerNode, offset)
        : ServiceId === 100000001 ? stations.map((Body) => ({ Value: { Body } })) : []
      await route.fulfill({ json: {
        ServiceId: ServiceId === 662 ? 665 : ServiceId === 100000001 ? 100000002 : 632,
        Body: { ResponseHeader: { RequestHandle: Body.RequestHeader.RequestHandle, ServiceResult: 0 }, Results },
      } })
      return true
    }
  }
  async function exercise({ page, grid, frame, taskMs }) {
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
    const repeatMs = await query(() => page.keyboard.press('1'))
    offset = 1
    const updateMs = await query(() => page.keyboard.press('1'))
    await grid.getByText('Measurement -1', { exact: true }).waitFor()
    const scrollMs = await scrollGrid(grid, frame, taskMs)
    await page.keyboard.press('5')
    await frame()
    const historyMs = await query(() => page.locator('.viewer-query button').click())
    await page.locator('.events-root').getByText('2500', { exact: true }).waitFor()
    return { repeatMs, updateMs, scrollMs, historyMs }
  }
  return { respond, exercise }
})
