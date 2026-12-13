'use strict'

// Camera lifecycle tests of the driver (node --test): the stream server,
// the ONVIF camera and redundancy are replaced by fakes, timers are mocked.

const test = require('node:test')
const assert = require('node:assert/strict')
const { mock } = require('node:test')
const { EventEmitter } = require('events')
const fs = require('fs')
const os = require('os')
const path = require('path')
const http = require('http')

const DRIVER_DIR = path.join(__dirname, '..')
const fake = (request, exports) => {
  const file = require.resolve(request, { paths: [DRIVER_DIR] })
  require.cache[file] = { id: file, filename: file, loaded: true, exports }
}

// fake stream server: records instances, failures are emitted by the tests
const streams = []
class FakeStream extends EventEmitter {
  constructor(options) {
    super()
    this.options = options
    this.started = false
    this.stopped = false
    this.stalled = false
    this.receiving = true
    streams.push(this)
  }
  start() {
    this.started = true
    return this
  }
  stop() {
    this.stopped = true
    return this.exited // set by tests simulating a slow ffmpeg exit
  }
  isStalled() {
    return !this.stopped && this.stalled
  }
  isReceiving() {
    return !this.stopped && this.receiving
  }
  clientCount() {
    return 2
  }
}

// fake ONVIF camera: connect() can be held open by the test
const cams = []
const camBehavior = { holdConnect: false, holdSnapshotUri: false, snapshotUri: null }
const ptzCalls = []
class FakeCam extends EventEmitter {
  constructor(options) {
    super()
    this.options = options
    this.pendingConnects = []
    this.pendingSnapshotUris = [] // resolve with the URI to return
    this.media = {
      getStreamUri: this.getStreamUri.bind(this),
      getSnapshotUri: this.getSnapshotUri.bind(this),
    }
    this.ptz = Object.fromEntries([
      'relativeMove', 'absoluteMove', 'continuousMove', 'stop', 'gotoHomePosition',
      'setHomePosition', 'gotoPreset', 'setPreset', 'removePreset', 'request',
    ].map((method) => [method, async (arg) => ptzCalls.push([method, arg])]))
    cams.push(this)
  }
  connect() {
    if (!camBehavior.holdConnect) return Promise.resolve()
    return new Promise((resolve) => this.pendingConnects.push(resolve))
  }
  async getStreamUri() {
    return { uri: 'rtsp://cam.local/stream1' }
  }
  async getSnapshotUri() {
    if (camBehavior.holdSnapshotUri)
      return new Promise((resolve) => this.pendingSnapshotUris.push((uri) => resolve({ uri })))
    if (!camBehavior.snapshotUri) throw new Error('no snapshot service')
    return { uri: camBehavior.snapshotUri }
  }
}
const redundancy = { active: true }
fake('./stream-server', FakeStream)
fake('onvif', { Onvif: FakeCam })
fake('./redundancy', { Start() {}, ProcessStateIsActive: () => redundancy.active })

const Log = require('../simple-logger')
const driver = require('../index.js')
Log.levelCurrent = -1 // silence driver logs

const flush = () => new Promise((resolve) => setImmediate(resolve))

function makeConn(overrides = {}) {
  const conn = {
    name: 'CAM001',
    protocolConnectionNumber: 9001,
    commandsEnabled: true,
    endpointURLs: ['rtsp://cam.local/live'],
    username: 'admin',
    password: 'pw',
    timeoutMs: 2000,
    giInterval: 0,
    ipAddressLocalBind: '127.0.0.1:9001',
    options: '{"inputOptions": {"-rtsp_transport": "tcp"}, "-s": null}',
    ...overrides,
  }
  driver.initConnState(conn)
  driver.setState({ connections: [conn], camerasStarted: true, shuttingDown: false })
  return conn
}

test.beforeEach(() => {
  streams.length = 0
  cams.length = 0
  ptzCalls.length = 0
  camBehavior.holdConnect = false
  camBehavior.holdSnapshotUri = false
  camBehavior.snapshotUri = null
  redundancy.active = true
  mock.timers.reset() // hooks also run for subtests
  mock.timers.enable({ apis: ['setTimeout', 'setInterval'] })
})

test.afterEach(() => {
  driver.stopAllCameras()
  driver.setState({ connections: [], camerasStarted: false })
  mock.timers.reset()
})

test('direct stream source starts one stream with credentials and options', async () => {
  const conn = makeConn()
  await driver.startCamera(conn)
  assert.equal(streams.length, 1)
  const s = streams[0]
  assert.ok(s.started)
  assert.equal(conn.stream, s)
  assert.deepEqual(
    { url: s.options.url, host: s.options.host, port: s.options.port, in: s.options.inputArgs, out: s.options.outputArgs },
    { url: 'rtsp://admin:pw@cam.local/live', host: '127.0.0.1', port: 9001, in: ['-rtsp_transport', 'tcp'], out: ['-r', '30'] })
})

test('invalid configuration never starts a stream', async () => {
  for (const overrides of [{ endpointURLs: [] }, { endpointURLs: ['cam.local'] }, { ipAddressLocalBind: 'x' }]) {
    const conn = makeConn(overrides)
    assert.equal(conn.invalidConfig, true)
    await driver.startCamera(conn)
  }
  assert.equal(streams.length, 0)
})

test('a stream failure restarts the camera once, late exit events cause no restart loop', async () => {
  const conn = makeConn()
  await driver.startCamera(conn)
  const first = streams[0]

  first.emit('failure', 'ffmpeg process exited', ['last line'])
  assert.ok(first.stopped, 'failed stream torn down at once')
  assert.equal(conn.stream, null)
  assert.equal(conn.runtime.ffmpegRestarts, 1)

  first.emit('failure', 'duplicate report', []) // ignored: not the current stream
  mock.timers.tick(driver.RETRY_DELAY_MS)
  await flush()
  assert.equal(streams.length, 2, 'restarted after the retry delay')
  const second = streams[1]
  assert.equal(conn.stream, second)

  // the killed process reports its exit after the new stream started
  first.emit('failure', 'ffmpeg process exited (signal: SIGTERM)', [])
  mock.timers.tick(driver.RETRY_DELAY_MS * 5)
  await flush()
  assert.equal(streams.length, 2, 'no further restarts')
  assert.equal(second.stopped, false)
  assert.equal(conn.runtime.ffmpegRestarts, 1)
})

test('a stream stopped on purpose never schedules a retry', async () => {
  const conn = makeConn()
  await driver.startCamera(conn)
  driver.stopCamera(conn)
  streams[0].emit('failure', 'ffmpeg process exited (signal: SIGTERM)', [])
  assert.equal(conn.retryTimer, null)
  mock.timers.tick(driver.RETRY_DELAY_MS * 3)
  await flush()
  assert.equal(streams.length, 1)
})

test('no retry is run while the cameras are stopped', async () => {
  const conn = makeConn()
  await driver.startCamera(conn)
  streams[0].emit('failure', 'ffmpeg process exited', [])
  driver.setState({ camerasStarted: false }) // e.g. node became standby
  mock.timers.tick(driver.RETRY_DELAY_MS)
  await flush()
  assert.equal(streams.length, 1)
})

test('a superseded ONVIF start starts neither stream nor snapshots', async () => {
  camBehavior.holdConnect = true
  camBehavior.snapshotUri = 'http://127.0.0.1:9/snap.jpg' // refused at once, no DNS lookup
  const conn = makeConn({ endpointURLs: ['http://cam.local/onvif/device_service'], giInterval: 5 })

  const firstStart = driver.startCamera(conn) // slow connect in progress
  await flush()
  driver.stopCamera(conn) // e.g. redundancy deactivated
  const secondStart = driver.startCamera(conn) // reactivated while connecting
  await flush()
  assert.equal(cams.length, 1, 'camera object reused')
  assert.equal(cams[0].pendingConnects.length, 2)

  cams[0].pendingConnects[0]() // the first connect completes late
  await firstStart
  assert.equal(streams.length, 0, 'superseded start started no stream')
  assert.equal(conn.snapshotTimer, null, 'superseded start started no snapshot timer')

  cams[0].pendingConnects[1]()
  await secondStart
  assert.equal(streams.length, 1)
  assert.equal(conn.stream, streams[0])
  assert.equal(streams[0].options.url, 'rtsp://admin:pw@cam.local/stream1')
  assert.notEqual(conn.snapshotTimer, null)
})

test('ONVIF connection errors are retried', async () => {
  const conn = makeConn({ endpointURLs: ['http://cam.local/onvif/device_service'] })
  let fail = true
  const originalConnect = FakeCam.prototype.connect
  FakeCam.prototype.connect = function () {
    return fail ? Promise.reject(new Error('timeout')) : Promise.resolve()
  }
  try {
    await driver.startCamera(conn)
    assert.equal(streams.length, 0)
    assert.notEqual(conn.retryTimer, null)
    fail = false
    mock.timers.tick(driver.RETRY_DELAY_MS)
    await flush()
    assert.equal(streams.length, 1)
  } finally {
    FakeCam.prototype.connect = originalConnect
  }
})

test('stall watchdog restarts a stream without video data', async () => {
  const conn = makeConn()
  await driver.startCamera(conn)
  driver.checkStreamStall(conn)
  assert.equal(streams[0].stopped, false, 'healthy stream left alone')

  streams[0].stalled = true
  driver.checkStreamStall(conn)
  assert.ok(streams[0].stopped)
  assert.equal(conn.runtime.ffmpegRestarts, 1)
  assert.equal(driver.connStats(conn, 'n').isConnected, false)

  mock.timers.tick(driver.RETRY_DELAY_MS)
  await flush()
  assert.equal(streams.length, 2)
})

test('stall timeout is at least 20 s or 3 times the camera timeout', () => {
  assert.equal(driver.stallTimeoutMs({ timeoutMs: 2000 }), 20000)
  assert.equal(driver.stallTimeoutMs({ timeoutMs: 10000 }), 30000)
  assert.equal(driver.stallTimeoutMs({}), 20000)
})

test('connection stats report video data reception as isConnected', async () => {
  const conn = makeConn()
  assert.equal(driver.connStats(conn, 'n').isConnected, false)
  await driver.startCamera(conn)
  let st = driver.connStats(conn, 'node1')
  assert.deepEqual(
    { nodeName: st.nodeName, streamRunning: st.streamRunning, isConnected: st.isConnected, wsClients: st.wsClients },
    { nodeName: 'node1', streamRunning: true, isConnected: true, wsClients: 2 })
  streams[0].receiving = false
  st = driver.connStats(conn, 'node1')
  assert.equal(st.streamRunning, true)
  assert.equal(st.isConnected, false)
})

test('cameras follow the redundancy active state', async () => {
  const conn = makeConn()
  driver.setState({ camerasStarted: false })
  driver.MongoStatus.HintMongoIsConnected = true
  redundancy.active = true
  driver.superviseCameras()
  await flush()
  assert.equal(streams.length, 1)

  redundancy.active = false
  driver.superviseCameras()
  assert.ok(streams[0].stopped)
  assert.equal(conn.stream, null)

  redundancy.active = true
  driver.superviseCameras()
  await flush()
  assert.equal(streams.length, 2)
  driver.MongoStatus.HintMongoIsConnected = false
})

test('commands', async (t) => {
  const acks = []
  const cmdColl = { updateOne: async (filter, update) => acks.push({ id: filter._id, ...update.$set }) }
  const send = async (conn, cmd) => {
    acks.length = 0
    ptzCalls.length = 0
    await driver.processCommand({ _id: 1, timeTag: new Date(), ...cmd }, cmdColl)
    return acks[0]
  }
  const onvifConn = async () => {
    const conn = makeConn({ endpointURLs: ['http://cam.local/onvif/device_service'] })
    await driver.startCamera(conn)
    return conn
  }

  await t.test('relativeMove with an axis variable', async () => {
    const conn = await onvifConn()
    const ack = await send(conn, { tag: '$$CAM001$$relativeMove$$x', value: 0.1 })
    assert.equal(ack.ack, true)
    assert.equal(ack.delivered, true)
    assert.deepEqual(ptzCalls, [['relativeMove', {
      profileToken: undefined, speed: undefined,
      translation: { panTilt: { x: 0.1, y: 0, space: undefined }, zoom: { x: 0, space: undefined } },
    }]])
  })
  await t.test('JSON preset tokens are passed to the library without pre-escaping', async () => {
    const conn = await onvifConn()
    await send(conn, { tag: '$$CAM001$$gotoPreset', value: 0, valueString: '{"preset": "a<b&\\"c"}' })
    assert.deepEqual(ptzCalls, [['gotoPreset', {
      profileToken: undefined, presetToken: 'a<b&"c',
    }]])
  })
  await t.test('preset commands use the command value', async () => {
    const conn = await onvifConn()
    const cases = [
      ['gotoPreset', 3, { profileToken: undefined, presetToken: '3' }],
      ['setPreset', 4, { presetName: '4' }],
      ['removePreset', 5, { presetToken: '5' }],
      ['stop', 0, { profileToken: undefined, panTilt: true, zoom: true }],
      ['gotoHomePosition', 0, { profileToken: undefined }],
    ]
    for (const [command, value, arg] of cases) {
      const ack = await send(conn, { tag: `$$CAM001$$${command}`, value, valueString: String(value) })
      assert.equal(ack.ack, true, command)
      assert.deepEqual(ptzCalls, [[command, arg]])
    }
  })
  await t.test('goto uses the ONVIF Speed element and keeps coordinate spaces', async () => {
    const conn = await onvifConn()
    const ack = await send(conn, {
      tag: '$$CAM001$$gotoPreset',
      value: 0,
      valueString: JSON.stringify({ preset: '1', profileToken: 'P1', speed: { x: 0.2, y: 0.3, xyspace: 'space' } }),
    })
    assert.equal(ack.ack, true)
    assert.deepEqual(ptzCalls, [['request', { GotoPreset: {
      ProfileToken: 'P1',
      PresetToken: '1',
      Speed: { PanTilt: { $: { xmlns: 'http://www.onvif.org/ver10/schema', x: 0.2, y: 0.3, space: 'space' } }, Zoom: undefined },
    } }]])
  })
  await t.test('expired commands are discarded with a negative ack', async () => {
    const conn = await onvifConn()
    const ack = await send(conn, { tag: '$$CAM001$$relativeMove$$x', value: 1, timeTag: new Date(Date.now() - 60000) })
    assert.deepEqual([ack.ack, ack.resultDescription], [false, 'Command expired'])
    assert.equal(ptzCalls.length, 0)
  })
  await t.test('invalid commands get a negative ack with the reason', async () => {
    const conn = await onvifConn()
    let ack = await send(conn, { tag: '$$CAM001$$fly', value: 1 })
    assert.deepEqual([ack.ack, ack.resultDescription], [false, 'Unknown command: fly'])
    ack = await send(conn, { tag: '$$CAM001$$relativeMove$$pan', value: 1 })
    assert.equal(ack.ack, false)
    assert.match(ack.resultDescription, /x\/y\/zoom/)
  })
  await t.test('PTZ on a plain stream source is rejected', async () => {
    const conn = makeConn()
    await driver.startCamera(conn)
    const ack = await send(conn, { tag: '$$CAM001$$relativeMove$$x', value: 1 })
    assert.equal(ack.ack, false)
    assert.match(ack.resultDescription, /ONVIF endpoint required/)
  })
  await t.test('commands for other connections, disabled commands or standby are ignored', async () => {
    const conn = await onvifConn()
    assert.equal(await send(conn, { tag: '$$CAM999$$stop', value: 0 }), undefined)
    assert.equal(await send(conn, { tag: 'CAM001-stop', value: 0 }), undefined)
    conn.commandsEnabled = false
    assert.equal(await send(conn, { tag: '$$CAM001$$stop', value: 0 }), undefined)
    conn.commandsEnabled = true
    redundancy.active = false
    assert.equal(await send(conn, { tag: '$$CAM001$$stop', value: 0 }), undefined)
    assert.equal(ptzCalls.length, 0)
  })
})

test('snapshot command fetches and saves the camera image', async () => {
  mock.timers.reset() // real timers for the HTTP exchange
  const jpeg = Buffer.from([0xff, 0xd8, 0xff, 0xd9])
  const server = http.createServer((req, res) => {
    if (req.headers.authorization !== 'Basic ' + Buffer.from('admin:pw').toString('base64')) {
      res.statusCode = 401
      res.setHeader('WWW-Authenticate', 'Basic realm="cam"')
      return res.end()
    }
    res.end(jpeg)
  })
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'onvif-snap-'))
  const savedDir = driver.snapshotDir
  driver.snapshotDir = dir
  try {
    camBehavior.snapshotUri = `http://127.0.0.1:${server.address().port}/snap.jpg`
    const conn = makeConn({ name: 'CAM 1/a', endpointURLs: ['http://cam.local/onvif/device_service'] })
    await driver.startCamera(conn)
    const acks = []
    await driver.processCommand(
      { _id: 7, tag: '$$CAM 1/a$$snapshot', value: 0, timeTag: new Date() },
      { updateOne: async (f, u) => acks.push(u.$set) })
    assert.equal(acks[0].ack, true)
    assert.deepEqual(fs.readFileSync(path.join(dir, 'CAM_1_a.jpg')), jpeg)
    assert.ok(conn.runtime.lastSnapshotTime instanceof Date)
  } finally {
    driver.snapshotDir = savedDir
    server.closeAllConnections()
    server.close()
    fs.rmSync(dir, { recursive: true, force: true })
  }
})

test('ONVIF endpoints use TLS for https:// URLs', async () => {
  const cases = [
    ['https://cam.local/onvif/device_service', true, 443],
    ['https://cam.local:8443/onvif/device_service', true, 8443],
    ['http://cam.local/onvif/device_service', false, 80],
  ]
  for (const [url, useSecure, port] of cases) {
    cams.length = 0
    const conn = makeConn({ endpointURLs: [url] })
    await driver.startCamera(conn)
    assert.deepEqual(
      { useSecure: cams[0].options.useSecure, port: cams[0].options.port, hostname: cams[0].options.hostname },
      { useSecure, port, hostname: 'cam.local' }, url)
    driver.stopCamera(conn)
  }
})

test('the camera password is passed to the stream server for log redaction', async () => {
  const conn = makeConn({ password: 'p@ss word' })
  await driver.startCamera(conn)
  assert.deepEqual(streams[0].options.secrets, ['p@ss word', 'p%40ss%20word'])
  assert.equal(streams[0].options.url, 'rtsp://admin:p%40ss%20word@cam.local/live')
})

test('a superseded start does not replace the snapshot URI', async () => {
  camBehavior.holdSnapshotUri = true
  const conn = makeConn({ endpointURLs: ['http://cam.local/onvif/device_service'] })

  const first = driver.startCamera(conn) // waiting for the snapshot URI
  await flush()
  driver.stopCamera(conn) // e.g. redundancy transition
  const second = driver.startCamera(conn)
  await flush()
  const [resolveFirst, resolveSecond] = cams[0].pendingSnapshotUris
  assert.ok(resolveFirst && resolveSecond)

  resolveSecond('http://127.0.0.1:9/current.jpg')
  await second
  resolveFirst('http://127.0.0.1:9/expired.jpg') // the older request answers last
  await first

  assert.equal(conn.snapshotUri, 'http://127.0.0.1:9/current.jpg')
  assert.equal(streams.length, 1)
  assert.equal(conn.stream, streams[0])
})

test('stopping all cameras resolves when every ffmpeg process exited', async () => {
  const conn = makeConn()
  await driver.startCamera(conn)
  let exit
  streams[0].exited = new Promise((resolve) => (exit = resolve))
  let stopped = false
  const all = driver.stopAllCameras().then(() => (stopped = true))
  await flush()
  assert.equal(stopped, false, 'still waiting for ffmpeg')
  exit()
  await all
  assert.equal(stopped, true)
})

test('snapshot captures are serialized and written atomically', async () => {
  mock.timers.reset() // real timers for the HTTP exchange
  let active = 0
  let maxActive = 0
  let requestCount = 0
  const server = http.createServer((req, res) => {
    const n = ++requestCount
    active++
    maxActive = Math.max(maxActive, active)
    // the first (older) request answers slowly
    setTimeout(() => {
      active--
      res.end(Buffer.from(`image-${n}`))
    }, n === 1 ? 300 : 10)
  })
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'onvif-snap-'))
  const savedDir = driver.snapshotDir
  driver.snapshotDir = dir
  try {
    camBehavior.snapshotUri = `http://127.0.0.1:${server.address().port}/snap.jpg`
    const conn = makeConn({ endpointURLs: ['http://cam.local/onvif/device_service'] })
    await driver.startCamera(conn)
    const acks = []
    const cmdColl = { updateOne: async (f, u) => acks.push(u.$set) }
    const snapshot = (id) =>
      driver.processCommand({ _id: id, tag: '$$CAM001$$snapshot', value: 0, timeTag: new Date() }, cmdColl)
    await Promise.all([snapshot(1), snapshot(2)])

    assert.deepEqual(acks.map((a) => a.ack), [true, true])
    assert.equal(maxActive, 1, 'one capture at a time')
    assert.equal(fs.readFileSync(path.join(dir, 'CAM001.jpg'), 'utf8'), 'image-2', 'newest image kept')
    assert.deepEqual(fs.readdirSync(dir), ['CAM001.jpg'], 'no temporary files left')
    assert.equal(conn.snapshotPending, 0)
  } finally {
    driver.snapshotDir = savedDir
    server.closeAllConnections()
    server.close()
    fs.rmSync(dir, { recursive: true, force: true })
  }
})
