'use strict'

const { WebSocketServer, WebSocket } = require('ws')
const { sameOrigin, checkUpgradeToken } = require('../../proxy-utils')
const UserRights = require('./user-rights')
const { asPointKey, pointResult, FilteredReadFields } = require('./point-result')
const Log = require('../../simple-logger')

const POLL_MS = 40 // while values change
const IDLE_POLL_MS = 100 // after IDLE_AFTER_MS without changes
const IDLE_AFTER_MS = 1000
const SLOW_MS = 100
const RESCAN_MS = 1000 // changes that do not move timeTag, late writes
// Writes commit out of timeTag order. Look back from the newest one seen.
const OVERLAP_MS = 2000

function subscription(data, groups) {
  const { keys, jsonKeys = [] } = JSON.parse(data)
  for (const list of [keys, jsonKeys]) {
    if (!Array.isArray(list) || list.length > 10000 ||
        !list.every(k => typeof k === 'string' && k.length && k.length <= 1024))
      throw new Error('Invalid display keys')
  }
  if (!keys.length) throw new Error('Empty display')
  const ids = new Set(), tags = new Set()
  for (const key of keys) {
    const id = asPointKey(key)
    if (id === null) tags.add(key)
    else ids.add(id)
  }
  const filters = []
  if (ids.size) filters.push({ _id: { $in: [...ids] } })
  if (tags.size) filters.push({ tag: { $in: [...tags] } })
  return {
    name: JSON.stringify([groups, keys.sort(), jsonKeys.sort()]),
    filter: filters.length === 1 ? filters[0] : { $or: filters },
    access: groups.length ? { group1: { $in: groups } } : {},
    projection: { ...FilteredReadFields, ...(jsonKeys.length ? { valueJson: 1 } : {}) },
    json: new Set(jsonKeys), ids, tags, clients: new Set(), rows: new Map(),
    ready: false, scanAt: 0,
  }
}

function send(ws, frame) {
  if (ws.readyState !== WebSocket.OPEN) return
  if (ws.bufferedAmount > 2 * 1024 * 1024 || Date.now() >= ws.expires) return ws.terminate()
  ws.send(frame)
}

function frame(type, points, removed) {
  return '{"type":"' + type + '","time":' + Date.now() + ',"points":[' + points.join(',') + ']' +
    (removed ? ',"removed":' + JSON.stringify(removed) : '') + '}'
}

function snapshot(room) {
  return frame('snapshot', Array.from(room.rows.values(), row => row.text))
}

// Read the given keys, or the whole subscription when keys is null, and send
// what differs from the last frames. Only a whole read finds new points.
async function refresh(collection, room, keys) {
  const filter = keys ? { _id: { $in: keys } } : room.filter
  const docs = await collection.find({ ...filter, ...room.access }, {
    projection: room.projection, readPreference: 'primary', maxTimeMS: 5000,
  }).toArray()
  if (!room.clients.size) return false
  const missing = new Set(keys || room.rows.keys())
  const points = [], removed = []
  for (const doc of docs) {
    if (!room.ids.has(doc._id) && !room.tags.has(doc.tag)) continue
    missing.delete(doc._id)
    const text = JSON.stringify(
      pointResult(doc, true, room.json.has(doc.tag) || room.json.has(String(doc._id))))
    if (room.rows.get(doc._id)?.text === text) continue
    room.rows.set(doc._id, { text, time: Number(doc.timeTag) })
    points.push(text)
  }
  for (const id of missing) if (room.rows.delete(id)) removed.push(id)
  const first = !room.ready
  room.ready = true
  if (first || points.length || removed.length) {
    const data = first ? snapshot(room) : frame('delta', points, removed)
    for (const ws of room.clients) send(ws, data)
  }
  return points.length + removed.length > 0
}

// One loop per server for all the subscriptions. The reads never overlap, so
// a slow one cannot replace a newer value.
function startFeed(collection, rooms) {
  let stopped = false, wake
  let newest = 0, changedAt = Date.now(), lastResponse = Date.now()
  function stop() {
    stopped = true
    clearInterval(watchdog)
    wake?.()
  }
  function fail(err) {
    if (stopped) return
    stop()
    Log.log('Display polling: ' + err.message)
    for (const room of rooms.values())
      for (const ws of room.clients) ws.terminate()
  }
  // The driver can spend longer looking for a primary. Don't keep reassuring
  // browsers with heartbeats meanwhile.
  const watchdog = setInterval(() => {
    if (Date.now() - lastResponse > 10000) fail(new Error('MongoDB stalled'))
  }, 1000)

  // Keys of each room with a timeTag other than the one sent.
  async function changedKeys(list) {
    const ids = new Set()
    for (const room of list) for (const id of room.rows.keys()) ids.add(id)
    const changed = new Map()
    if (!ids.size) return changed
    const docs = await collection.find(
      { _id: { $in: [...ids] }, timeTag: { $gt: new Date(newest - OVERLAP_MS) } },
      { projection: { timeTag: 1 }, hint: { _id: 1 }, batchSize: 10000,
        readPreference: 'primary', maxTimeMS: 5000 }).toArray()
    const now = Date.now()
    for (const { _id, timeTag } of docs) {
      const time = Number(timeTag)
      // A timeTag in the future must not hide the next changes.
      newest = Math.max(newest, Math.min(time, now))
      for (const room of list) {
        const row = room.rows.get(_id)
        if (!row || row.time === time) continue
        if (!changed.has(room)) changed.set(room, [])
        changed.get(room).push(_id)
      }
    }
    return changed
  }

  async function poll() {
    const now = Date.now()
    const list = [...rooms.values()]
    // Spread the whole reads over the ticks. The first one is immediate.
    const due = list.filter(room => room.ready && now >= room.scanAt)
      .sort((a, b) => a.scanAt - b.scanAt).slice(0, Math.ceil(list.length / 10))
    const scans = new Set([...list.filter(room => !room.ready), ...due])
    for (const room of scans) room.scanAt = now + RESCAN_MS
    const changed = await changedKeys(list.filter(room => !scans.has(room)))
    if (stopped) return
    const results = await Promise.all([
      ...Array.from(scans, room => refresh(collection, room, null)),
      ...Array.from(changed, ([room, keys]) => refresh(collection, room, keys)),
    ])
    lastResponse = Date.now()
    if (results.includes(true)) changedAt = lastResponse
  }

  async function run() {
    while (!stopped) {
      const start = performance.now()
      await poll()
      const elapsed = performance.now() - start
      const period = Date.now() - changedAt > IDLE_AFTER_MS ? IDLE_POLL_MS : POLL_MS
      // Slow reads mean a loaded MongoDB: rest as long as they took.
      const rest = Math.max(10, period - elapsed, elapsed > SLOW_MS ? elapsed : 0)
      await new Promise(done => {
        wake = done
        setTimeout(done, rest)
      })
    }
  }
  run().catch(fail)
  return { stop, wake: () => wake?.(), get stopped() { return stopped } }
}

function attachDisplayStream(server, getCollection) {
  const wss = new WebSocketServer({ noServer: true, maxPayload: 512 * 1024 })
  const rooms = new Map()
  let feed
  let closing = false
  server.on('upgrade', async (req, socket, head) => {
    if (req.url !== '/Invoke/display') return
    socket.on('error', () => socket.destroy())
    try {
      if (!sameOrigin(req)) return socket.destroy()
      const token = checkUpgradeToken(req)
      if (!token) return socket.destroy()
      const rights = await UserRights.getCurrentRights(token, { fresh: true })
      if (closing || !rights || !getCollection() || socket.destroyed) return socket.destroy()
      const groups = rights.group1List
      wss.handleUpgrade(req, socket, head, ws => {
        ws.expires = token.exp * 1000
        ws.on('error', () => ws.terminate())
        let room, alive = true
        ws.on('pong', () => { alive = true })
        const heartbeat = setInterval(async () => {
          if (!room || !alive || !getCollection() || Date.now() >= ws.expires) return ws.terminate()
          alive = false
          ws.ping()
          try {
            const current = await UserRights.getCurrentRights(token, { fresh: true })
            if (!current || JSON.stringify(current.group1List) !== JSON.stringify(groups))
              return ws.terminate()
            send(ws, '{"type":"heartbeat"}')
          } catch {
            ws.terminate()
          }
        }, 10000)
        ws.on('close', () => {
          clearInterval(heartbeat)
          if (!room) return
          room.clients.delete(ws)
          if (!room.clients.size && rooms.get(room.name) === room) rooms.delete(room.name)
          if (!rooms.size) {
            feed?.stop()
            feed = null
          }
        })
        ws.on('message', (data, binary) => {
          if (room || binary) return ws.terminate()
          try {
            const request = subscription(data, groups)
            room = rooms.get(request.name) || request
            rooms.set(room.name, room)
            room.clients.add(ws)
            if (!feed || feed.stopped) feed = startFeed(getCollection(), rooms)
            else if (!room.ready) feed.wake()
            if (room.ready) send(ws, snapshot(room))
          } catch {
            ws.terminate()
          }
        })
      })
    } catch {
      socket.destroy()
    }
  })
  return () => {
    closing = true
    feed?.stop()
    for (const ws of wss.clients) ws.terminate()
    wss.close()
  }
}

module.exports = { attachDisplayStream }
