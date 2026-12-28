'use strict'

const { WebSocketServer, WebSocket } = require('ws')
const { sameOrigin, checkUpgradeToken } = require('../../proxy-utils')
const UserRights = require('./user-rights')
const { asPointKey, pointResult, filteredResult, alarmQuery, FilteredReadFields } = require('./point-result')
const Log = require('../../simple-logger')

// Displays need a fast poll of a few points. Grids can have many thousands:
// they have a loop of their own to not delay the displays.
const DISPLAY_POLL = { active: 40, idle: 100 } // idle: IDLE_AFTER_MS without changes
const GRID_POLL = { active: 200, idle: 200 }
const MAX_GRID_ROWS = 100000 // as the ContentFilter read
const IDLE_AFTER_MS = 1000
const SLOW_MS = 100
const RESCAN_MS = 1000 // changes that do not move timeTag, late writes
// Writes commit out of timeTag order. Look back from the newest one seen.
const OVERLAP_MS = 2000
const MAX_BUFFERED = 2 * 1024 * 1024 // of a slow client

function room(request, query, groups, options) {
  return {
    name: JSON.stringify([groups, request]), query,
    access: groups.length ? { group1: { $in: groups } } : {},
    clients: new Set(), rows: new Map(), ready: false, scanAt: 0, ...options,
  }
}

function keysRoom({ keys, jsonKeys = [] }, groups) {
  for (const list of [keys, jsonKeys]) {
    if (!Array.isArray(list) || list.length > 10000 ||
        !list.every(k => typeof k === 'string' && k.length && k.length <= 1024))
      throw new Error('Invalid display keys')
  }
  if (!keys.length) throw new Error('Empty display')
  const ids = new Set(), tags = new Set(), json = new Set(jsonKeys)
  for (const key of keys) {
    const id = asPointKey(key)
    if (id === null) tags.add(key)
    else ids.add(id)
  }
  const filters = []
  if (ids.size) filters.push({ _id: { $in: [...ids] } })
  if (tags.size) filters.push({ tag: { $in: [...tags] } })
  return room([keys.sort(), jsonKeys.sort()], filters.length === 1 ? filters[0] : { $or: filters }, groups, {
    projection: { ...FilteredReadFields, ...(json.size ? { valueJson: 1 } : {}) },
    matches: doc => ids.has(doc._id) || tags.has(doc.tag),
    result: doc => pointResult(doc, true, json.has(doc.tag) || json.has(String(doc._id))),
  })
}

// The points of a station (and bay), or the active alarms. The set of points
// changes with their values, so every read applies the query.
function filterRoom({ group1 = '', group2 = '', alarms = false }, groups) {
  if (![group1, group2].every(v => typeof v === 'string' && v.length <= 1024) || typeof alarms !== 'boolean')
    throw new Error('Invalid filter')
  if (!group1 && !alarms) throw new Error('Filter without station')
  const where = { ...(group1 ? { group1 } : {}), ...(group2 ? { group2 } : {}) }
  return room({ group1, group2, alarms }, alarms ? alarmQuery(where) : where, groups, {
    grid: true, projection: FilteredReadFields,
    matches: () => true,
    result: doc => filteredResult(doc, true),
  })
}

function subscription(data, groups) {
  const request = JSON.parse(data)
  if (request.filter === undefined) return keysRoom(request, groups)
  if (request.keys !== undefined || !request.filter) throw new Error('Invalid subscription')
  return filterRoom(request.filter, groups)
}

function send(ws, frame) {
  if (ws.readyState !== WebSocket.OPEN) return
  if (ws.bufferedAmount > ws.maxBuffered || Date.now() >= ws.expires) return ws.terminate()
  ws.send(frame)
}

// Changes can follow while the client is still receiving a large snapshot.
function sendSnapshot(ws, frame) {
  ws.maxBuffered = Math.max(MAX_BUFFERED, 2 * Buffer.byteLength(frame))
  send(ws, frame)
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
  const start = Date.now()
  const query = !keys ? [room.query] : [{ _id: { $in: keys } }, ...(room.grid ? [room.query] : [])]
  const docs = await collection.find({ $and: [...query, room.access] }, {
    projection: room.projection, readPreference: 'primary', maxTimeMS: 5000,
    ...(room.grid && !keys ? { sort: { group1: 1, group2: 1 }, limit: MAX_GRID_ROWS } : {}),
  }).toArray()
  // A slow whole read (alarms have no index) takes at most a tenth of the time.
  if (!keys) room.scanAt = Date.now() + Math.max(RESCAN_MS, 10 * (Date.now() - start))
  if (!room.clients.size) return false
  const missing = new Set(keys || room.rows.keys())
  const points = [], removed = []
  for (const doc of docs) {
    if (!room.matches(doc)) continue
    missing.delete(doc._id)
    const text = JSON.stringify(room.result(doc))
    if (room.rows.get(doc._id)?.text === text) continue
    room.rows.set(doc._id, { text, time: Number(doc.timeTag) })
    points.push(text)
  }
  for (const id of missing) if (room.rows.delete(id)) removed.push(id)
  const first = !room.ready
  room.ready = true
  if (first || points.length || removed.length) {
    const data = first ? snapshot(room) : frame('delta', points, removed)
    for (const ws of room.clients) (first ? sendSnapshot : send)(ws, data)
  }
  return points.length + removed.length > 0
}

// One loop for all the subscriptions of a kind. Its reads never overlap, so
// a slow one cannot replace a newer value.
function startFeed(collection, rooms, pollMs) {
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
      .sort((a, b) => a.scanAt - b.scanAt).slice(0, Math.ceil(list.length * pollMs.idle / RESCAN_MS))
    const scans = new Set([...list.filter(room => !room.ready), ...due])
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
      const period = Date.now() - changedAt > IDLE_AFTER_MS ? pollMs.idle : pollMs.active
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
  const displays = { rooms: new Map(), feed: null, pollMs: DISPLAY_POLL }
  const grids = { rooms: new Map(), feed: null, pollMs: GRID_POLL }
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
        ws.maxBuffered = MAX_BUFFERED
        let room, kind, alive = true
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
          if (!room.clients.size && kind.rooms.get(room.name) === room) kind.rooms.delete(room.name)
          if (!kind.rooms.size) {
            kind.feed?.stop()
            kind.feed = null
          }
        })
        ws.on('message', (data, binary) => {
          if (room || binary) return ws.terminate()
          try {
            const request = subscription(data, groups)
            kind = request.grid ? grids : displays
            room = kind.rooms.get(request.name) || request
            kind.rooms.set(room.name, room)
            room.clients.add(ws)
            if (!kind.feed || kind.feed.stopped)
              kind.feed = startFeed(getCollection(), kind.rooms, kind.pollMs)
            else if (!room.ready) kind.feed.wake()
            if (room.ready) sendSnapshot(ws, snapshot(room))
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
    for (const { feed } of [displays, grids]) feed?.stop()
    for (const ws of wss.clients) ws.terminate()
    wss.close()
  }
}

module.exports = { attachDisplayStream }
