// Realtime points of the /Invoke/display WebSocket: `{ keys, jsonKeys }` for
// given points, `{ filter: { group1, group2, alarms } }` for a station or the
// active alarms. One subscription per socket.
//
// render(changes, time, first): a Map of raw read results by point key, null
// for the points that left. Coalesced by key until the browser can paint,
// including when background tabs suspend animation frames.
// `initial` resolves to false when no first snapshot arrives. After that,
// disconnected() tells of a lost connection. The caller retries.
export function pointStream(request, render, disconnected, heartbeat) {
  const url = new URL('/Invoke/display', window.location.href)
  url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:'
  const socket = new WebSocket(url)
  let stopped = false
  let ready = false
  let frame
  let time
  const changes = new Map()
  let resolve
  const initial = new Promise((done) => { resolve = done })
  let timeout = setTimeout(fail, 3000)

  function stop() {
    stopped = true
    clearTimeout(timeout)
    cancelAnimationFrame(frame)
    socket.close()
    resolve(false)
  }

  function fail() {
    if (stopped) return
    stop()
    if (ready) disconnected()
  }

  function paint() {
    frame = null
    if (stopped) return
    const batch = new Map(changes)
    changes.clear()
    render(batch, time, !ready)
    ready = true
    resolve(true)
  }

  socket.onopen = () => {
    if (!stopped) socket.send(JSON.stringify(request))
  }
  socket.onclose = socket.onerror = fail
  socket.onmessage = ({ data }) => {
    if (stopped) return
    try {
      const msg = JSON.parse(data)
      clearTimeout(timeout)
      timeout = setTimeout(fail, 25000)
      if (msg.type === 'heartbeat') return heartbeat?.()
      time = msg.time
      for (const row of msg.points) changes.set(row._Properties._id, row)
      for (const id of msg.removed || []) changes.set(id, null)
      if (!ready) paint()
      else if (!frame) frame = requestAnimationFrame(paint)
    } catch {
      fail()
    }
  }
  return { initial, stop }
}
