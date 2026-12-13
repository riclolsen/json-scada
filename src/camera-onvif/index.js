/*
 * ONVIF/RTSP camera driver for JSON-SCADA.
 *
 * Connects to ONVIF cameras (or plain RTSP streams), transcodes the video
 * with ffmpeg to MPEG1 and serves it over WebSocket (JSMpeg protocol) for
 * browser viewing. PTZ commands are consumed from the commandsQueue
 * collection using tags in the form $$ConnectionName$$command$$variable.
 * Periodic JPEG snapshots can be captured via the camera snapshot service.
 *
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

'use strict'

const fs = require('fs')
const path = require('path')
const { MongoClient } = require('mongodb')
const { Onvif } = require('onvif')
const StreamServer = require('./stream-server')
const AppDefs = require('./app-defs')
const Log = require('./simple-logger')
const LoadConfig = require('./load-config')
const Redundancy = require('./redundancy')
const {
  fetchWithAuth,
  injectCredentials,
  maskUrl,
  parseLocalBind,
  parseFfmpegOptions,
} = require('./camera-utils')

const RETRY_DELAY_MS = 10000 // delay to retry camera/stream connection
const SUPERVISE_INTERVAL_MS = 5000 // active/inactive state and stall check period
const STATS_INTERVAL_MS = 30000 // connection stats update period
const MAX_COMMAND_AGE_MS = 10000 // discard commands older than this
const DEFAULT_TIMEOUT_MS = 5000
const MIN_STALL_TIMEOUT_MS = 20000 // restart a stream without video data for this long

const MongoStatus = { HintMongoIsConnected: false }
const FfmpegPath = resolveFfmpegPath()
let Connections = [] // protocolConnections docs decorated with runtime state
let CamerasStarted = false
let ShuttingDown = false

const csCmdPipeline = [
  {
    $project: { documentKey: false },
  },
  {
    $match: {
      operationType: 'insert',
    },
  },
]

async function main() {
  process.on('uncaughtException', (err) =>
    Log.log('Uncaught Exception: ' + (err.stack || err))
  )
  process.on('unhandledRejection', (reason) =>
    Log.log('Unhandled Rejection: ' + (reason?.stack || reason))
  )

  const jsConfig = LoadConfig()
  Log.levelCurrent = jsConfig.LogLevel

  let clientMongo = null
  let cmdCollection = null
  let connsCollection = null
  let changeStreamCmd = null
  let superviseTimer = null
  let statsTimer = null

  const shutdown = async () => {
    if (ShuttingDown) return
    ShuttingDown = true
    Log.log('Process - Shutting down...')
    const camerasStopped = stopAllCameras()
    try {
      if (changeStreamCmd) changeStreamCmd.close()
    } catch (e) {}
    try {
      if (clientMongo) clientMongo.close()
    } catch (e) {}
    // wait for the ffmpeg processes to exit (killed after their grace period)
    await Promise.race([
      camerasStopped,
      sleep(StreamServer.KILL_GRACE_MS + 1000),
    ])
    process.exit(0)
  }
  process.on('SIGINT', shutdown)
  process.on('SIGTERM', shutdown)

  const teardownMongo = () => {
    MongoStatus.HintMongoIsConnected = false
    stopAllCameras()
    CamerasStarted = false
    clearInterval(superviseTimer)
    clearInterval(statsTimer)
    try {
      if (changeStreamCmd) changeStreamCmd.close()
    } catch (e) {}
    changeStreamCmd = null
    try {
      if (clientMongo) clientMongo.close()
    } catch (e) {}
    clientMongo = null
  }

  while (!ShuttingDown) {
    try {
      if (clientMongo === null) {
        Log.log('MongoDB - Connecting to MongoDB server...', Log.levelMin)
        clientMongo = await MongoClient.connect(
          jsConfig.mongoConnectionString,
          jsConfig.MongoConnectionOptions
        )
        MongoStatus.HintMongoIsConnected = true
        Log.log('MongoDB - Connected correctly to MongoDB server', Log.levelMin)

        const db = clientMongo.db(jsConfig.mongoDatabaseName)
        cmdCollection = db.collection(jsConfig.CommandsQueueCollectionName)
        connsCollection = db.collection(
          jsConfig.ProtocolConnectionsCollectionName
        )

        // find enabled connections for this driver instance
        Connections = await connsCollection
          .find({
            protocolDriver: AppDefs.NAME,
            protocolDriverInstanceNumber: jsConfig.Instance,
            enabled: true,
          })
          .toArray()

        if (Connections.length === 0) {
          Log.log(
            'MongoDB - No enabled connections found for this driver instance!',
            Log.levelError
          )
          process.exit(3)
        }
        for (const conn of Connections) initConnState(conn)

        // start redundancy control (also exits if instance disabled or node not allowed)
        Redundancy.Start(SUPERVISE_INTERVAL_MS, clientMongo, db, jsConfig, MongoStatus)

        // watch inserts on commandsQueue for PTZ/snapshot commands
        // (insert events always carry the full document)
        changeStreamCmd = cmdCollection.watch(csCmdPipeline)
        changeStreamCmd.on('error', () => {
          Log.log('MongoDB - Error on ChangeStream Cmd!')
          teardownMongo()
        })
        changeStreamCmd.on('change', (change) => {
          processCommand(change.fullDocument, cmdCollection)
        })

        superviseTimer = setInterval(superviseCameras, SUPERVISE_INTERVAL_MS)
        statsTimer = setInterval(
          () => updateStats(connsCollection, jsConfig),
          STATS_INTERVAL_MS
        )
      }

      await sleep(SUPERVISE_INTERVAL_MS)

      if (clientMongo && !(await checkConnectedMongo(clientMongo))) {
        Log.log('MongoDB - Disconnected!')
        teardownMongo()
      }
    } catch (e) {
      Log.log('MongoDB - Connection error: ' + (e.message || e))
      teardownMongo()
      await sleep(RETRY_DELAY_MS)
    }
  }
}

// start/stop cameras following the redundancy active state, restart stalled streams
function superviseCameras() {
  if (ShuttingDown) return
  if (Redundancy.ProcessStateIsActive() && MongoStatus.HintMongoIsConnected) {
    if (!CamerasStarted) {
      CamerasStarted = true
      for (const conn of Connections) startCamera(conn)
    } else {
      for (const conn of Connections) checkStreamStall(conn)
    }
  } else if (CamerasStarted) {
    CamerasStarted = false
    stopAllCameras()
  }
}

// process a commandsQueue document (tags like $$CAM001$$relativeMove$$x)
async function processCommand(cmd, cmdColl) {
  try {
    if (ShuttingDown || !Redundancy.ProcessStateIsActive()) return
    if (typeof cmd?.tag !== 'string' || !cmd.tag.startsWith('$$')) return

    const parts = cmd.tag.split('$$') // ['', connName, command, variable?]
    if (parts.length < 3) return
    const connName = parts[1]
    const command = parts[2]
    const variable = parts.length > 3 ? parts[3] : ''

    const conn = Connections.find((c) => c.name === connName)
    if (!conn || conn.commandsEnabled === false) return

    Log.log(
      `${conn.name} - Command received: ${command}` +
        (variable !== '' ? ` variable: ${variable}` : '') +
        ` value: ${cmd.value}`
    )

    let ok = false
    let detail = ''
    if (
      cmd.timeTag &&
      new Date().getTime() - new Date(cmd.timeTag).getTime() >
        MAX_COMMAND_AGE_MS
    ) {
      detail = 'Command expired'
      Log.log(`${conn.name} - Command discarded (expired)!`)
    } else {
      try {
        ok = await execCameraCommand(conn, command, variable, cmd)
      } catch (e) {
        detail = e.message || String(e)
        Log.log(`${conn.name} - Command error: ${detail}`)
      }
    }

    await cmdColl.updateOne(
      { _id: cmd._id },
      {
        $set: {
          delivered: true,
          deliveredTimeTag: new Date(),
          ack: ok,
          ackTimeTag: new Date(),
          ...(detail !== '' ? { resultDescription: detail } : {}),
        },
      }
    )
  } catch (e) {
    Log.log('Commands - Error processing command: ' + (e.message || e))
  }
}

// Translate the command queue's flat axes and optional coordinate spaces.
function ptzVector(options, fillMissingAxes = false) {
  const { x, y, zoom, xyspace, zoomspace, onlySendPanTilt, onlySendZoom } = options
  return {
    ...(!onlySendZoom && (fillMissingAxes || (x != null && y != null)) && {
      panTilt: { x: x || 0, y: y || 0, space: xyspace },
    }),
    ...(!onlySendPanTilt && (fillMissingAxes || zoom != null) && {
      zoom: { x: zoom || 0, space: zoomspace },
    }),
  }
}

// ONVIF 1.1.1 emits a lowercase speed element for the two goto operations.
// Use the service's SOAP builder when a speed is specified.
async function gotoWithSpeed(cam, operation, { profileToken, speed }, presetToken) {
  const { panTilt, zoom } = ptzVector(speed)
  const xmlns = 'http://www.onvif.org/ver10/schema'
  await cam.ptz.request({
    [operation]: {
      ProfileToken: profileToken || cam.activeMediaProfile.profileToken,
      PresetToken: presetToken,
      Speed: {
        PanTilt: panTilt && { $: { xmlns, ...panTilt } },
        Zoom: zoom && { $: { xmlns, ...zoom } },
      },
    },
  })
}

// dispatch a PTZ/snapshot command to the camera
async function execCameraCommand(conn, command, variable, cmd) {
  if (command === 'snapshot') {
    await saveSnapshot(conn)
    return true
  }

  const ptzCommands = [
    'relativeMove',
    'absoluteMove',
    'continuousMove',
    'stop',
    'gotoHomePosition',
    'setHomePosition',
    'gotoPreset',
    'setPreset',
    'removePreset',
  ]
  if (!ptzCommands.includes(command))
    throw new Error('Unknown command: ' + command)

  if (!conn.cam)
    throw new Error(
      'Camera not connected (ONVIF endpoint required for PTZ commands)'
    )

  const value = typeof cmd.value === 'object' ? parseFloat(cmd.value) : cmd.value
  // The ONVIF library escapes tokens and coordinate spaces when building XML.
  let objArg = null
  try {
    const parsed = JSON.parse(cmd.valueString)
    if (parsed !== null && typeof parsed === 'object' && !Array.isArray(parsed))
      objArg = parsed
  } catch (e) {}
  const strValue = String(value)
  const { ptz } = conn.cam

  switch (command) {
    case 'relativeMove':
    case 'absoluteMove':
    case 'continuousMove': {
      let arg = objArg
      if (!arg) {
        if (['x', 'y', 'zoom'].includes(variable)) arg = { [variable]: value }
        else
          throw new Error(
            'Move command requires a x/y/zoom variable or a JSON object value'
          )
      }
      const { speed, timeout } = arg
      const profileToken = arg.profileToken || undefined
      const vector = ptzVector(arg, true)
      if (command === 'continuousMove')
        await ptz.continuousMove({ profileToken, velocity: vector, timeout })
      else {
        const axis = command === 'relativeMove' ? 'translation' : 'position'
        await ptz[command]({ profileToken, [axis]: vector, speed: speed && ptzVector(speed) })
      }
      return true
    }
    case 'stop':
      if (objArg?.panTilt != null || objArg?.zoom != null) {
        await ptz.stop({ ...objArg, panTilt: objArg.panTilt ?? false, zoom: objArg.zoom ?? false })
      } else {
        await ptz.stop({ profileToken: objArg?.profileToken, panTilt: true, zoom: true })
      }
      return true
    case 'gotoHomePosition':
      if (objArg?.speed) await gotoWithSpeed(conn.cam, 'GotoHomePosition', objArg)
      else await ptz.gotoHomePosition({ profileToken: objArg?.profileToken || undefined })
      return true
    case 'setHomePosition':
      await ptz.setHomePosition(objArg || {})
      return true
    case 'gotoPreset': {
      const presetToken = objArg ? objArg.preset : strValue
      if (objArg?.speed)
        await gotoWithSpeed(conn.cam, 'GotoPreset', objArg, presetToken)
      else
        await ptz.gotoPreset({ profileToken: objArg?.profileToken || undefined, presetToken })
      return true
    }
    case 'setPreset':
      await ptz.setPreset(objArg || { presetName: strValue })
      return true
    case 'removePreset':
      await ptz.removePreset(objArg || { presetToken: strValue })
      return true
    default:
      throw new Error('Unknown command: ' + command)
  }
}

// periodic connection stats written to the connection document
async function updateStats(connsColl, jsConfig) {
  if (
    ShuttingDown ||
    !MongoStatus.HintMongoIsConnected ||
    !Redundancy.ProcessStateIsActive()
  )
    return
  for (const conn of Connections) {
    try {
      await connsColl.updateOne(
        { protocolConnectionNumber: conn.protocolConnectionNumber },
        { $set: { stats: connStats(conn, jsConfig.nodeName) } }
      )
    } catch (e) {}
  }
}

function connStats(conn, nodeName) {
  return {
    nodeName: nodeName,
    streamRunning: conn.stream !== null,
    // link state (communication status tags read isConnected): the
    // stream is up and ffmpeg delivered video data recently
    isConnected:
      conn.stream !== null && conn.stream.isReceiving(stallTimeoutMs(conn)),
    wsClients: conn.stream ? conn.stream.clientCount() : 0,
    ffmpegRestarts: conn.runtime.ffmpegRestarts,
    lastSnapshotTime: conn.runtime.lastSnapshotTime,
    timeTag: new Date(),
  }
}

// initialize runtime state and validate configuration of a connection
function initConnState(conn) {
  conn.cam = null
  conn.input = null
  conn.stream = null
  conn.snapshotUri = null
  conn.retryTimer = null
  conn.snapshotTimer = null
  // incremented on each start/stop: an async start attempt that finds a
  // different generation was superseded and must not start anything
  conn.generation = 0
  conn.snapshotQueue = Promise.resolve() // captures run one at a time
  conn.snapshotPending = 0
  conn.invalidConfig = false
  conn.runtime = { ffmpegRestarts: 0, lastSnapshotTime: null }

  if (!Array.isArray(conn.endpointURLs) || conn.endpointURLs.length === 0) {
    Log.log(`${conn.name} - Connection has no endpoint URLs!`, Log.levelError)
    conn.invalidConfig = true
    return
  }
  // http/https URLs address ONVIF device services, any other URL scheme
  // (rtsp, rtmp, udp, srt, ...) is used as a direct ffmpeg stream input
  const url = conn.endpointURLs[0]
  if (!/^[a-z][a-z0-9+.-]*:\/\//i.test(url)) {
    Log.log(
      `${conn.name} - Invalid endpoint URL (must be an ONVIF http(s):// endpoint or a stream URL like rtsp://)!`,
      Log.levelError
    )
    conn.invalidConfig = true
    return
  }

  const bind = parseLocalBind(conn)
  if (bind === null) {
    Log.log(
      `${conn.name} - Invalid local bind address (expected ip:port): ${conn.ipAddressLocalBind}`,
      Log.levelError
    )
    conn.invalidConfig = true
    return
  }
  conn.wsHost = bind.host
  conn.wsPort = bind.port

  conn.ffmpegArgs = parseFfmpegOptions(conn)
  Log.log(`${conn.name} - URL: ${maskUrl(url)}`)
  Log.log(
    `${conn.name} - WebSocket listen: ${conn.wsHost || '(all interfaces)'}:${conn.wsPort}` +
      `, ffmpeg input options: ${JSON.stringify(conn.ffmpegArgs.input)}` +
      `, output options: ${JSON.stringify(conn.ffmpegArgs.output)}`
  )
}

// connect to the camera (ONVIF) or direct RTSP source and start streaming
async function startCamera(conn) {
  if (ShuttingDown || conn.invalidConfig) return
  const generation = ++conn.generation
  const superseded = () => ShuttingDown || conn.generation !== generation

  try {
    const url = new URL(conn.endpointURLs[0])

    if (url.protocol !== 'http:' && url.protocol !== 'https:') {
      // direct stream source (rtsp, rtmp, udp, ...), no ONVIF services available
      conn.input = injectCredentials(url.href, conn)
      startStream(conn, generation)
      return
    }

    // ONVIF device service endpoint
    if (conn.cam === null) {
      const useSecure = url.protocol === 'https:'
      conn.cam = new Onvif({
        path: url.pathname === '/' ? undefined : url.pathname,
        username: conn.username,
        password: conn.password,
        hostname: url.hostname,
        port: url.port ? Number(url.port) : useSecure ? 443 : 80,
        useSecure,
        timeout: conn.timeoutMs || DEFAULT_TIMEOUT_MS,
      })
    }

    Log.log(`${conn.name} - Connecting to camera: ${url.hostname}`)
    await conn.cam.connect()
    if (superseded()) return
    Log.log(`${conn.name} - Connected to camera: ${url.hostname}`)

    conn.cam.removeAllListeners('event')
    conn.cam.on('event', (camMessage) => {
      Log.log(
        `${conn.name} - Camera event message: ` + JSON.stringify(camMessage),
        Log.levelDetailed
      )
    })

    const streamUri = (await conn.cam.media.getStreamUri({ protocol: 'RTSP' })).uri
    if (superseded()) return
    conn.input = injectCredentials(streamUri, conn)
    Log.log(`${conn.name} - Stream URI: ${maskUrl(conn.input)}`)

    // a superseded start must not replace the current snapshot URI
    let snapshotUri = null
    try {
      snapshotUri = (await conn.cam.media.getSnapshotUri()).uri
    } catch (e) {
      if (superseded()) return
      Log.log(`${conn.name} - Snapshot service not available: ${e.message || e}`)
    }
    if (superseded()) return
    conn.snapshotUri = snapshotUri
    if (snapshotUri)
      Log.log(`${conn.name} - Snapshot URI: ${maskUrl(snapshotUri)}`)

    startStream(conn, generation)
    startSnapshotTimer(conn)
  } catch (e) {
    if (superseded()) return
    Log.log(`${conn.name} - Error connecting to camera: ${e.message || e}`)
    scheduleRetry(conn)
  }
}

// spawn ffmpeg and serve the MPEG1 stream over WebSocket
function startStream(conn, generation) {
  if (ShuttingDown || conn.generation !== generation) return
  Log.log(
    `${conn.name} - Streaming from ${maskUrl(conn.input)} to WebSocket port ${conn.wsPort}`
  )
  const stream = new StreamServer({
    url: conn.input,
    host: conn.wsHost,
    port: conn.wsPort,
    ffmpegPath: FfmpegPath,
    inputArgs: conn.ffmpegArgs.input,
    outputArgs: conn.ffmpegArgs.output,
    // ffmpeg error messages repeat the input URL with its credentials
    secrets: conn.password
      ? [conn.password, encodeURIComponent(conn.password)]
      : [],
  })
  conn.stream = stream

  // only the connection's current stream may trigger a restart (a stream
  // that was stopped on purpose reports its exit later, asynchronously)
  stream.on('failure', (reason, stderrTail) => {
    if (conn.stream !== stream || ShuttingDown) return
    Log.log(`${conn.name} - ${reason}, scheduling restart...`)
    for (const line of stderrTail) Log.log(`${conn.name} - ffmpeg: ${line}`)
    conn.runtime.ffmpegRestarts++
    restartCamera(conn)
  })
  stream.on('stderr', (line) =>
    Log.log(`${conn.name} - ffmpeg: ${line}`, Log.levelDetailed)
  )
  stream.on('client', (address, count) =>
    Log.log(
      `${conn.name} - WebSocket client connected from ${address} (${count} total)`,
      Log.levelDetailed
    )
  )

  try {
    stream.start()
  } catch (e) {
    Log.log(`${conn.name} - Error starting stream: ${e.message || e}`)
    restartCamera(conn)
  }
}

// restart a stream that delivers no video data (ffmpeg may hang forever on a
// camera that vanished without closing the connection)
function checkStreamStall(conn) {
  const timeoutMs = stallTimeoutMs(conn)
  if (!conn.stream || !conn.stream.isStalled(timeoutMs)) return
  Log.log(
    `${conn.name} - No video data for ${timeoutMs / 1000} s, restarting stream...`
  )
  conn.runtime.ffmpegRestarts++
  restartCamera(conn)
}

function stallTimeoutMs(conn) {
  return Math.max(
    MIN_STALL_TIMEOUT_MS,
    3 * (conn.timeoutMs || DEFAULT_TIMEOUT_MS)
  )
}

// tear the camera down now and reconnect it after the retry delay
function restartCamera(conn) {
  stopCamera(conn)
  scheduleRetry(conn)
}

// schedule a full reconnection of the camera (stream URIs may expire)
function scheduleRetry(conn) {
  if (conn.retryTimer || ShuttingDown) return
  conn.retryTimer = setTimeout(() => {
    conn.retryTimer = null
    if (ShuttingDown || !CamerasStarted) return
    stopCamera(conn)
    startCamera(conn)
  }, RETRY_DELAY_MS)
}

// stop the camera; the returned promise resolves when ffmpeg has exited
function stopCamera(conn) {
  conn.generation++ // supersede any start attempt in progress
  clearTimeout(conn.retryTimer)
  conn.retryTimer = null
  clearInterval(conn.snapshotTimer)
  conn.snapshotTimer = null
  let stopped = Promise.resolve()
  if (conn.stream) {
    const stream = conn.stream
    conn.stream = null
    try {
      // kills ffmpeg, closes the ws server and its clients
      stopped = Promise.resolve(stream.stop())
    } catch (e) {}
  }
  if (conn.cam) {
    try {
      conn.cam.removeAllListeners('event')
    } catch (e) {}
  }
  return stopped
}

function stopAllCameras() {
  return Promise.all(Connections.map((conn) => stopCamera(conn)))
}

// periodic JPEG snapshots (giInterval in seconds, 0 = disabled); a period
// is skipped while a capture is still in progress
function startSnapshotTimer(conn) {
  clearInterval(conn.snapshotTimer)
  conn.snapshotTimer = null
  const giSec = conn.giInterval || 0
  if (giSec <= 0 || !conn.snapshotUri) return
  const periodic = () => {
    if (conn.snapshotPending === 0) saveSnapshot(conn).catch(() => {})
  }
  periodic()
  conn.snapshotTimer = setInterval(periodic, giSec * 1000)
}

// queue a snapshot capture: captures of a camera run one at a time, so an
// older image never replaces a newer one
function saveSnapshot(conn) {
  conn.snapshotPending++
  const capture = conn.snapshotQueue
    .catch(() => {})
    .then(() => captureSnapshot(conn))
  conn.snapshotQueue = capture
  return capture.finally(() => {
    conn.snapshotPending--
  })
}

// fetch a snapshot from the camera and save it to snapshots/<connection name>.jpg
// (written to a temporary file and renamed, readers never see a partial image)
async function captureSnapshot(conn) {
  if (!conn.snapshotUri) throw new Error('No snapshot URI available')
  try {
    const response = await fetchWithAuth(
      conn.snapshotUri,
      conn.username,
      conn.password,
      conn.timeoutMs || DEFAULT_TIMEOUT_MS
    )
    if (!response.ok) throw new Error(`HTTP error, status: ${response.status}`)
    const buffer = Buffer.from(await response.arrayBuffer())
    const dir = module.exports.snapshotDir
    if (!fs.existsSync(dir)) fs.mkdirSync(dir, { recursive: true })
    const filePath = path.join(
      dir,
      conn.name.replace(/[^a-zA-Z0-9_.-]/g, '_') + '.jpg'
    )
    const tmpPath = `${filePath}.${process.pid}.tmp`
    try {
      await fs.promises.writeFile(tmpPath, buffer)
      await fs.promises.rename(tmpPath, filePath)
    } catch (e) {
      fs.promises.unlink(tmpPath).catch(() => {})
      throw e
    }
    conn.runtime.lastSnapshotTime = new Date()
    Log.log(`${conn.name} - Snapshot saved to ${filePath}`, Log.levelDetailed)
  } catch (error) {
    Log.log(`${conn.name} - Error fetching snapshot: ${error.message || error}`)
    throw error
  }
}

// use the bundled ffmpeg executable when present, else rely on the PATH
function resolveFfmpegPath() {
  const envPath = process.env[AppDefs.ENV_PREFIX + 'FFMPEG_PATH']
  if (envPath && envPath.trim() !== '') return envPath.trim()
  const local = path.join(
    __dirname,
    process.platform === 'win32' ? 'ffmpeg.exe' : 'ffmpeg'
  )
  if (fs.existsSync(local)) return local
  return 'ffmpeg'
}

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

// test mongoDB connectivity
const CheckMongoConnectionTimeout = 10000
async function checkConnectedMongo(client) {
  if (!client) return false
  const tr = setTimeout(() => {
    Log.log('MongoDB - Ping timeout!')
    MongoStatus.HintMongoIsConnected = false
  }, CheckMongoConnectionTimeout)
  let res = null
  try {
    res = await client.db('admin').command({ ping: 1 })
    clearTimeout(tr)
  } catch (e) {
    clearTimeout(tr)
    return false
  }
  if ('ok' in res && res.ok) {
    MongoStatus.HintMongoIsConnected = true
    return true
  }
  MongoStatus.HintMongoIsConnected = false
  return false
}

// the driver runs when executed directly; tests require this module to
// exercise the camera lifecycle without MongoDB
module.exports = {
  snapshotDir: path.join(__dirname, 'snapshots'),
  RETRY_DELAY_MS,
  initConnState,
  startCamera,
  stopCamera,
  stopAllCameras,
  checkStreamStall,
  stallTimeoutMs,
  superviseCameras,
  processCommand,
  connStats,
  MongoStatus,
  setState(state) {
    if ('connections' in state) Connections = state.connections
    if ('camerasStarted' in state) CamerasStarted = state.camerasStarted
    if ('shuttingDown' in state) ShuttingDown = state.shuttingDown
  },
}

if (require.main === module) main()
