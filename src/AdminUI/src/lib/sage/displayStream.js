import { normalizePoint } from '../opcClient'

// One socket per loaded screen. Coalesce by key until the browser can paint,
// including when background tabs suspend animation frames.
export function displayStream(keys, jsonKeys, cfg, render, disconnected) {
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
    const points = []
    const removed = []
    for (const [id, row] of changes) {
      if (row) points.push(normalizePoint(row, cfg))
      else removed.push(id)
    }
    changes.clear()
    render(points, removed, time, !ready)
    ready = true
    resolve(true)
  }

  socket.onopen = () => {
    if (!stopped) socket.send(JSON.stringify({ keys, jsonKeys: [...jsonKeys] }))
  }
  socket.onclose = socket.onerror = fail
  socket.onmessage = ({ data }) => {
    if (stopped) return
    try {
      const msg = JSON.parse(data)
      clearTimeout(timeout)
      timeout = setTimeout(fail, 25000)
      if (msg.type === 'heartbeat') return
      time = msg.time
      for (const row of msg.points) changes.set(row._Properties._id, row)
      for (const id of msg.removed || []) changes.set(id, null)
      if (!ready) paint()
      else if (!frame) frame = requestAnimationFrame(paint)
    } catch {
      fail()
    }
  }
  return { initial, stop, count: keys.length, jsonCount: jsonKeys.size }
}
