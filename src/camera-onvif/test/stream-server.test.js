'use strict'

// Stream server tests with a real ffmpeg process (node --test). A synthetic
// lavfi test pattern replaces the camera; skipped when ffmpeg is missing
// (set JS_ONVIF_FFMPEG_PATH to use a specific executable).

const test = require('node:test')
const assert = require('node:assert/strict')
const { spawnSync } = require('child_process')
const fs = require('fs')
const os = require('os')
const path = require('path')
const net = require('net')
const { WebSocket } = require('ws')
const StreamServer = require('../stream-server')

const FFMPEG = process.env.JS_ONVIF_FFMPEG_PATH || 'ffmpeg'
const hasFfmpeg = !spawnSync(FFMPEG, ['-version']).error
const skip = hasFfmpeg ? false : 'ffmpeg not found'

const TEST_PATTERN = {
  inputArgs: ['-re', '-f', 'lavfi'],
  url: 'testsrc=size=160x120:rate=10',
  outputArgs: ['-r', '30'],
}

function startServer(options) {
  const stream = new StreamServer({ ffmpegPath: FFMPEG, host: '127.0.0.1', port: 0, ...options })
  const failures = []
  stream.on('failure', (reason, tail) => failures.push({ reason, tail }))
  stream.start()
  const listening = new Promise((resolve, reject) => {
    stream.wss.once('listening', () => resolve(stream.wss.address().port))
    stream.once('failure', (reason) => reject(new Error(reason)))
  })
  listening.catch(() => {}) // not awaited by the failure tests
  return { stream, failures, listening }
}

const waitFor = async (cond, ms = 5000) => {
  const end = Date.now() + ms
  while (!cond()) {
    if (Date.now() > end) throw new Error('timeout waiting for condition')
    await new Promise((r) => setTimeout(r, 25))
  }
}

// connect a WebSocket client and collect what it receives for a while
function receive(port, ms) {
  return new Promise((resolve, reject) => {
    const chunks = []
    const ws = new WebSocket(`ws://127.0.0.1:${port}`)
    ws.on('message', (m) => chunks.push(Buffer.from(m)))
    ws.on('error', reject)
    ws.on('open', () =>
      setTimeout(() => {
        ws.terminate()
        resolve(Buffer.concat(chunks))
      }, ms))
  })
}

test('streams MPEG-TS video to WebSocket clients', { skip }, async () => {
  const { stream, failures, listening } = startServer(TEST_PATTERN)
  try {
    const port = await listening
    const data = await receive(port, 1500)
    assert.ok(data.length > 1000, `received ${data.length} bytes`)
    assert.equal(data[0], 0x47, 'starts with an MPEG-TS sync byte (no extra header)')
    assert.equal(stream.isReceiving(5000), true)
    assert.equal(stream.isStalled(5000), false)
    assert.deepEqual(failures, [])
  } finally {
    stream.stop()
  }
})

test('stop kills ffmpeg without a failure event and frees the port', { skip }, async () => {
  const first = startServer(TEST_PATTERN)
  const port = await first.listening
  await waitFor(() => first.stream.lastDataTime !== null)
  const proc = first.stream.ffmpeg
  const exited = new Promise((resolve) => proc.once('exit', resolve))
  const clientClosed = new Promise((resolve) => {
    const ws = new WebSocket(`ws://127.0.0.1:${port}`)
    ws.on('open', () => first.stream.stop())
    ws.on('close', resolve)
    ws.on('error', () => {})
  })
  await clientClosed
  await exited
  assert.deepEqual(first.failures, [], 'a stopped stream reports no failure')
  assert.equal(first.stream.isStalled(1), false)
  assert.equal(first.stream.isReceiving(60000), false)
  assert.equal(first.stream.clientCount(), 0)

  // the same port is usable right away (restart path)
  const second = startServer({ ...TEST_PATTERN, port })
  try {
    assert.equal(await second.listening, port)
    assert.ok((await receive(port, 1000)).length > 0)
  } finally {
    second.stream.stop()
  }
})

test('ffmpeg error exit emits one failure with the last stderr lines', { skip }, async () => {
  const { stream, failures } = startServer({ url: 'no-such-input-file.xyz' })
  try {
    await waitFor(() => failures.length > 0)
    await new Promise((r) => setTimeout(r, 200))
    assert.equal(failures.length, 1)
    assert.match(failures[0].reason, /ffmpeg process exited \(code: \d+/)
    assert.ok(failures[0].tail.some((l) => l.includes('no-such-input-file.xyz')), failures[0].tail.join('\n'))
    assert.ok(failures[0].tail.length <= 10)
  } finally {
    stream.stop()
  }
})

test('redact hides URL credentials and secrets', () => {
  const r = StreamServer.redact
  assert.equal(
    r('Error opening input file rtsp://admin:s3cret@10.0.0.1:554/live.', []),
    'Error opening input file rtsp://****:****@10.0.0.1:554/live.')
  assert.equal(r('[tcp] http://u@cam/x and RTMP://a:b@h/y', []), '[tcp] http://****:****@cam/x and RTMP://****:****@h/y')
  assert.equal(r('auth failed for password s3cret', ['s3cret']), 'auth failed for password ****')
  assert.equal(r('no credentials rtsp://cam/live', []), 'no credentials rtsp://cam/live')
})

test('ffmpeg messages never carry the camera credentials', { skip }, async () => {
  const lines = []
  const { stream, failures } = startServer({
    url: 'rtsp://camuser:s3cr%40tpw@127.0.0.1:1/live', // connection refused
    secrets: ['s3cr@tpw', 's3cr%40tpw', 'pw'],
  })
  stream.on('stderr', (line) => lines.push(line))
  try {
    await waitFor(() => failures.length > 0)
    const all = [...lines, ...failures[0].tail].join('\n')
    assert.ok(all.includes('127.0.0.1:1'), all)
    assert.ok(all.includes('****'), all)
    assert.doesNotMatch(all, /s3cr|camuser/)
  } finally {
    stream.stop()
  }
})

test('stop resolves after ffmpeg exits, killing it when it ignores SIGTERM', { skip: process.platform === 'win32' ? 'POSIX shell script' : false }, async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'onvif-kill-'))
  const script = path.join(dir, 'ffmpeg')
  fs.writeFileSync(script, "#!/bin/sh\ntrap '' TERM\nwhile :; do sleep 0.1; done\n", { mode: 0o755 })
  const { stream, failures, listening } = startServer({ url: 'rtsp://cam/x', ffmpegPath: script, killGraceMs: 300 })
  try {
    await listening
    await new Promise((r) => setTimeout(r, 200)) // let the shell install its trap
    const proc = stream.ffmpeg
    const t0 = Date.now()
    await stream.stop()
    assert.ok(Date.now() - t0 >= 250, 'waited for the grace period')
    assert.equal(proc.signalCode, 'SIGKILL')
    assert.deepEqual(failures, [])
    await stream.stop() // a second stop resolves at once
  } finally {
    fs.rmSync(dir, { recursive: true, force: true })
  }
})

test('missing ffmpeg executable emits a failure', async () => {
  const { stream, failures } = startServer({ ...TEST_PATTERN, ffmpegPath: path.join(os.tmpdir(), 'no-such-ffmpeg-binary') })
  try {
    await waitFor(() => failures.length > 0)
    assert.match(failures[0].reason, /ffmpeg process error: .*ENOENT/)
  } finally {
    stream.stop()
  }
})

test('WebSocket port in use emits a failure', { skip }, async () => {
  const blocker = net.createServer()
  await new Promise((resolve) => blocker.listen(0, '127.0.0.1', resolve))
  const { stream, failures } = startServer({ ...TEST_PATTERN, port: blocker.address().port })
  try {
    await waitFor(() => failures.length > 0)
    assert.match(failures[0].reason, /^WebSocket server error: .*EADDRINUSE/)
  } finally {
    stream.stop()
    blocker.close()
  }
})

test('a source without video data is reported as stalled', { skip: process.platform === 'win32' ? 'POSIX shell script' : false }, async () => {
  // fake ffmpeg that never writes video data (like a hung RTSP connection)
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'onvif-stall-'))
  const script = path.join(dir, 'ffmpeg')
  fs.writeFileSync(script, '#!/bin/sh\nexec sleep 30\n', { mode: 0o755 })
  const { stream, failures, listening } = startServer({ url: 'rtsp://cam/x', ffmpegPath: script })
  try {
    await listening
    await new Promise((r) => setTimeout(r, 300))
    assert.equal(stream.isStalled(200), true)
    assert.equal(stream.isStalled(60000), false)
    assert.equal(stream.isReceiving(60000), false)
    const proc = stream.ffmpeg
    const exited = new Promise((resolve) => proc.once('exit', resolve))
    stream.stop()
    await exited
    assert.deepEqual(failures, [])
  } finally {
    stream.stop()
    fs.rmSync(dir, { recursive: true, force: true })
  }
})
