#!/usr/bin/env node
/*
 * {json:scada} realtime data path benchmark
 * {json:scada} - Copyright (c) 2020 - 2026 - Ricardo L. Olsen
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

// Measures throughput and latency of driver -> MongoDB -> data processor on a
// throwaway MongoDB replica set in Docker. For every database size it seeds a
// fresh database, and for every mode (change stream, TTL source queue) it runs
// the selected protocol load generator, client driver and a data processor,
// steps through the rates and records the processor metrics, mongod CPU, the
// drain time and a final value check. See README.md.

'use strict'

const { spawn, execFile } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const { promisify } = require('node:util')
const { MongoClient, BSON } = require('mongodb')

const execFileP = promisify(execFile)
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

const SRC = path.resolve(__dirname, '..')
const SEED = path.resolve(SRC, '..', 'mongo_seed')
const CONN_NUMBER = 81
const DRIVER_INSTANCE = 1
const DNP3_STATION_POINTS = 50000
const PROTOCOLS = {
  iec104: { driver: 'IEC60870-5-104', dir: 'iec60870-5', client: 'iec104client', loadgen: 'iec104loadgen' },
  dnp3: { driver: 'DNP3', dir: 'dnp3-go', client: 'dnp3-client', loadgen: 'dnp3loadgen' },
  opcua: { driver: 'OPC-UA', dir: 'OPC-UA-Client-Go', client: 'opcua-client', loadgen: 'opcualoadgen' },
}
const MODES = { changestream: 'change stream', queue: 'TTL source queue' }
// --mongo-image shortcuts; IMAGE#inMemory selects Percona's in-memory engine
const IMAGES = {
  mongo: 'mongo:9.0',
  percona: 'percona/percona-server-mongodb:latest',
  percona9: 'percona/percona-server-mongodb:9.0',
  'percona9-inmemory': 'percona/percona-server-mongodb:9.0#inMemory',
}
const ENGINES = ['wiredTiger', 'inMemory']
// marks a database on a --mongo-url server as created by this benchmark: only
// such a database is ever dropped
const MARKER = 'benchmarkInfo'

// ---------- options ----------

const defaults = {
  sizes: '10000,50000,100000,200000',
  protocols: 'iec104',
  modes: 'changestream,queue',
  rates: '1000,3000,6000,10000',
  duration: 30,
  warmup: 10,
  digitalPct: 20,
  processor: 'go',
  mongoImage: 'mongo:9.0',
  mongoUrl: '',
  dbName: '',
  toolsImage: 'mongo:9.0',
  cpuContainer: '',
  mongoPort: 27117,
  cacheGb: 2,
  inmemoryGb: 8,
  iecPort: 2406,
  dnp3Port: 20000,
  opcuaPort: 4842,
  controlPort: 2407,
  metricsPort: 8091,
  settleTimeout: 900,
  workdir: path.join(__dirname, 'work'),
  container: 'jsbench_mongo',
  keep: false,
  skipBuild: false,
}

function parseArgs(argv) {
  const o = { ...defaults }
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i]
    if (a === '-h' || a === '--help') usage(0)
    if (!a.startsWith('--')) usage(1, 'unexpected argument ' + a)
    const key = a.slice(2).replace(/-([a-z])/g, (_, c) => c.toUpperCase())
    if (!(key in defaults)) usage(1, 'unknown option ' + a)
    if (typeof defaults[key] === 'boolean') {
      o[key] = true
      continue
    }
    const v = argv[++i]
    if (v === undefined) usage(1, 'missing value for ' + a)
    o[key] = typeof defaults[key] === 'number' ? Number(v) : v
    if (typeof defaults[key] === 'number' && !Number.isFinite(o[key]))
      usage(1, 'not a number: ' + a + ' ' + v)
  }
  const list = (s) =>
    String(s)
      .split(',')
      .map((x) => x.trim())
      .filter(Boolean)
  o.sizes = list(o.sizes).map(Number)
  o.rates = list(o.rates).map(Number)
  o.protocols = [...new Set(list(o.protocols))]
  if (!o.protocols.length || o.protocols.some((p) => !Object.hasOwn(PROTOCOLS, p)))
    usage(1, '--protocols must contain iec104, dnp3, or opcua')
  o.modes = list(o.modes)
  for (const m of o.modes)
    if (!Object.hasOwn(MODES, m)) usage(1, 'unknown mode ' + m + ' (changestream, queue)')
  if (!o.modes.length) usage(1, '--modes is empty')
  if (o.protocols.some((p) => p !== 'iec104') && !o.modes.includes('changestream'))
    usage(1, 'DNP3 and OPC UA require changestream mode; queue mode is available for IEC104')
  if (!['go', 'node'].includes(o.processor))
    usage(1, '--processor must be go or node')
  if (!o.sizes.length || o.sizes.some((n) => !Number.isInteger(n) || n < 1 || n >= 1000000))
    usage(1, '--sizes must be between 1 and 999999')
  if (!o.rates.length || o.rates.some((n) => !Number.isSafeInteger(n) || n < 1))
    usage(1, '--rates must be positive integers')
  if (o.digitalPct < 0 || o.digitalPct > 100) usage(1, '--digital-pct must be between 0 and 100')
  const reserved = [o.controlPort, o.metricsPort, ...(o.mongoUrl ? [] : [o.mongoPort])]
  if (o.protocols.includes('opcua')) {
    if (!Number.isInteger(o.opcuaPort) || o.opcuaPort < 1 || o.opcuaPort > 65535)
      usage(1, 'OPC UA server port must be in 1..65535')
    if (reserved.includes(o.opcuaPort))
      usage(1, 'OPC UA server port overlaps a benchmark service port')
  }
  if (o.protocols.includes('dnp3')) {
    const lastPort = o.dnp3Port + Math.ceil(Math.max(...o.sizes) / DNP3_STATION_POINTS) - 1
    if (!Number.isInteger(o.dnp3Port) || o.dnp3Port < 1 || lastPort > 65535)
      usage(1, 'DNP3 outstation ports must be in 1..65535')
    if (reserved.some((port) => port >= o.dnp3Port && port <= lastPort))
      usage(1, 'DNP3 outstation ports overlap a benchmark service port')
  }
  o.images = list(o.mongoImage).map((spec) => {
    const [image, engine = 'wiredTiger'] = (IMAGES[spec] || spec).split('#')
    if (!ENGINES.includes(engine)) usage(1, `--mongo-image ${spec}: engine must be ${ENGINES.join(' or ')}`)
    return { image, engine }
  })
  if (!o.images.length) usage(1, '--mongo-image is empty')
  o.dbName = o.dbName || (o.mongoUrl ? 'json_scada_bench' : 'json_scada')
  if (!/^[A-Za-z0-9_-]+$/.test(o.dbName)) usage(1, '--db-name: letters, digits, _ and - only')
  o.workdir = path.resolve(o.workdir)
  return o
}

function usage(code, msg) {
  if (msg) console.error('error: ' + msg + '\n')
  console.log(`usage: node run-benchmark.js [options]

  --sizes LIST          tag counts, one fresh database each   (${defaults.sizes})
  --protocols LIST      iec104, dnp3, opcua                   (${defaults.protocols})
  --modes LIST          changestream, queue (IEC104 only)                   (${defaults.modes})
  --rates LIST          values/s sent by the load generator   (${defaults.rates})
  --duration SEC        measured window per rate              (${defaults.duration})
  --warmup SEC          time at the rate before measuring     (${defaults.warmup})
  --digital-pct N       share of digital points, in percent   (${defaults.digitalPct})
  --processor go|node   data processor to run                 (${defaults.processor})
  --mongo-image LIST    MongoDB Docker images, each a full run; IMAGE#inMemory
                        for Percona's in-memory engine; shortcuts mongo
                        (mongo:9.0), percona (percona/percona-server-mongodb
                        :latest), percona9 (:9.0), percona9-inmemory (:9.0
                        #inMemory)                            (${defaults.mongoImage})
  --mongo-port PORT     mongod port on 127.0.0.1              (${defaults.mongoPort})
  --cache-gb N          WiredTiger cache size                 (${defaults.cacheGb})
  --inmemory-gb N       in-memory engine size (all data, oplog included)
                                                              (${defaults.inmemoryGb})
  --mongo-url URL       use this server (replica set or sharded cluster)
                        instead of a container
  --db-name NAME        database (json_scada; json_scada_bench with
                        --mongo-url, dropped and recreated per size only
                        if this benchmark created it)
  --tools-image IMAGE   image whose mongosh seeds a --mongo-url server
                                                              (${defaults.toolsImage})
  --cpu-container NAME  container to sample mongod CPU from with
                        --mongo-url (default: not sampled)
  --iec-port PORT       load generator IEC 104 port           (${defaults.iecPort})
  --dnp3-port PORT      first DNP3 outstation port            (${defaults.dnp3Port})
  --opcua-port PORT     OPC UA server port                    (${defaults.opcuaPort})
  --control-port PORT   load generator HTTP control port      (${defaults.controlPort})
  --metrics-port PORT   processor metrics port                (${defaults.metricsPort})
  --settle-timeout SEC  max wait for the processor to go idle (${defaults.settleTimeout})
  --workdir DIR         binaries, logs, results               (src/benchmark/work)
  --container NAME      MongoDB container name                (${defaults.container})
  --keep                leave the last MongoDB container (or database
                        on a --mongo-url server) in place
  --skip-build          reuse the binaries already in the work folder

Environment variables JS_CSDATAPROC_* and JS_IEC104_* are passed through to
the processor and the driver (the runner sets SOURCE_QUEUE itself).`)
  process.exit(code)
}

// ---------- processes ----------

const children = new Set()
let opts

function start(name, cmd, args, { env = {}, cwd } = {}) {
  const log = fs.openSync(path.join(opts.workdir, 'logs', name + '.log'), 'a')
  const p = spawn(cmd, args, {
    cwd,
    env: { ...process.env, ...env },
    stdio: ['ignore', log, log],
  })
  fs.closeSync(log)
  p.label = name
  p.exited = new Promise((r) => p.on('exit', (code, sig) => r({ code, sig })))
  p.exited.then(() => children.delete(p))
  children.add(p)
  return p
}

async function stop(p, ms = 20000) {
  if (!p || p.exitCode !== null || p.signalCode !== null) return
  p.kill('SIGTERM')
  const t = setTimeout(() => p.kill('SIGKILL'), ms)
  await p.exited
  clearTimeout(t)
}

async function cleanupAndExit(code) {
  for (const p of [...children]) await stop(p, 3000)
  if (!opts.keep && server && server.kind === 'docker') await removeContainer()
  process.exit(code)
}

async function docker(args, { quiet = false } = {}) {
  try {
    const r = await execFileP('docker', args, { maxBuffer: 64 << 20 })
    return r.stdout.trim()
  } catch (e) {
    if (quiet) return ''
    throw new Error('docker ' + args.join(' ') + ': ' + (e.stderr || e.message))
  }
}

// ---------- build ----------

async function build() {
  const bin = path.join(opts.workdir, 'bin')
  const targets = opts.protocols.flatMap((id) => {
    const { dir, client, loadgen } = PROTOCOLS[id]
    const clientPackage = { iec104: './cmd/iec104client', dnp3: './cmd/dnp3client', opcua: '.' }[id]
    return [[dir, clientPackage, client], [dir, './cmd/' + loadgen, loadgen]]
  })
  if (opts.processor === 'go')
    targets.push(['cs_data_processor-go', '.', 'cs_data_processor'])
  for (const [dir, pkg, out] of targets) {
    if (opts.skipBuild && fs.existsSync(path.join(bin, out))) continue
    console.log(`building ${out}`)
    await execFileP('go', ['build', '-o', path.join(bin, out), pkg], {
      cwd: path.join(SRC, dir),
      maxBuffer: 16 << 20,
    })
  }
  if (
    opts.processor === 'node' &&
    !fs.existsSync(path.join(SRC, 'cs_data_processor', 'node_modules'))
  )
    throw new Error('run npm install in src/cs_data_processor first')
}

// ---------- MongoDB ----------

// the server of the current run: { kind: 'docker', image, label } or
// { kind: 'url', label }
let server = null

const localUri = () => `mongodb://127.0.0.1:${opts.mongoPort}/?replicaSet=rs1&directConnection=true`
const mongoUri = () => (server.kind === 'url' ? opts.mongoUrl : localUri())

// redact hides the credentials of a connection string
const redact = (u) => u.replace(/\/\/[^@/]*@/, '//***@')

async function removeContainer() {
  await docker(['rm', '-f', opts.container], { quiet: true })
}

async function mongosh(script, db = 'json_scada') {
  return docker([
    'exec',
    opts.container,
    'mongosh',
    '--quiet',
    `mongodb://127.0.0.1:${opts.mongoPort}/${db}?directConnection=true`,
    '--eval',
    script,
  ])
}

// startMongo runs a fresh single-member replica set in a container, with
// the mongod settings of the Docker image (supervisord.conf). Percona's
// in-memory engine has no journal: it gets its size instead of the
// WiredTiger cache and journal settings.
async function startMongo({ image, engine }) {
  await removeContainer()
  const storage =
    engine === 'inMemory'
      ? ['--storageEngine', 'inMemory', '--inMemorySizeGB', String(opts.inmemoryGb)]
      : ['--wiredTigerCacheSizeGB', String(opts.cacheGb), '--setParameter', 'journalCommitInterval=10']
  await docker([
    'run', '-d', '--name', opts.container, '--network', 'host',
    '-v', `${SEED}:/seed:ro`,
    image, 'mongod', '--bind_ip', '127.0.0.1',
    '--port', String(opts.mongoPort), '--replSet', 'rs1',
    ...storage,
    '--setParameter', 'minSnapshotHistoryWindowInSeconds=10',
    '--setParameter', 'storageEngineConcurrencyAdjustmentAlgorithm=fixedConcurrentTransactions',
  ])
  for (let i = 0; ; i++) {
    if ((await mongoshQuiet('db.adminCommand({ping:1}).ok', 'admin')) === '1') break
    if (i > 60) throw new Error('mongod did not start')
    await sleep(1000)
  }
  // nothing is journaled in memory: majority writes must not wait for it
  const journal = engine === 'inMemory' ? ',writeConcernMajorityJournalDefault:false' : ''
  await mongosh(
    `rs.initiate({_id:"rs1",members:[{_id:0,host:"127.0.0.1:${opts.mongoPort}"}]${journal}}).ok`,
    'admin'
  )
  for (let i = 0; ; i++) {
    if ((await mongoshQuiet('db.hello().isWritablePrimary', 'admin')) === 'true') break
    if (i > 60) throw new Error('replica set did not elect a primary')
    await sleep(1000)
  }
}

// prepareUrlDatabase checks that a --mongo-url server supports change streams
// and recreates the benchmark database, refusing to drop one it did not create.
async function prepareUrlDatabase(client) {
  const hello = await client.db('admin').command({ hello: 1 })
  if (!hello.setName && hello.msg !== 'isdbgrid')
    throw new Error(`${redact(opts.mongoUrl)} is neither a replica set nor a sharded cluster: change streams need one`)
  const db = client.db(opts.dbName)
  const cols = await db.listCollections({}, { nameOnly: true }).toArray()
  if (cols.length) {
    const mine = cols.some((c) => c.name === MARKER) && (await db.collection(MARKER).findOne({ _id: 'benchmark' }))
    if (!mine)
      throw new Error(`database ${opts.dbName} exists and was not created by this benchmark: refusing to drop it (choose another --db-name)`)
    await db.dropDatabase()
  }
  await db.collection(MARKER).insertOne({ _id: 'benchmark', createdBy: 'src/benchmark/run-benchmark.js', at: new Date() })
}

// seedSchema runs mongo_seed/b_create-db.js on the benchmark database with
// mongosh: inside the server container, or for --mongo-url from a throwaway
// --tools-image container on the host network.
async function seedSchema() {
  const script = `db = db.getSiblingDB(${JSON.stringify(opts.dbName)}); load("/seed/b_create-db.js")`
  if (server.kind === 'docker')
    await docker(['exec', opts.container, 'mongosh', '--quiet', localUri(), '--eval', script])
  else
    await docker([
      'run', '--rm', '--network', 'host', '-v', `${SEED}:/seed:ro`, opts.toolsImage,
      'mongosh', '--quiet', opts.mongoUrl, '--eval', script,
    ])
}

// importSeedTags inserts mongo_seed/realtime_data.json (one document per
// line) like mongoimport: every number a double.
async function importSeedTags(db) {
  const toDouble = (v) => {
    if (typeof v === 'number') return new BSON.Double(v)
    if (Array.isArray(v)) return v.map(toDouble)
    if (v && typeof v === 'object' && v.constructor === Object)
      return Object.fromEntries(Object.entries(v).map(([k, x]) => [k, toDouble(x)]))
    return v
  }
  const docs = fs
    .readFileSync(path.join(SEED, 'realtime_data.json'), 'utf8')
    .split('\n')
    .filter((l) => l.trim())
    .map((l) => toDouble(BSON.EJSON.parse(l, { relaxed: true })))
  if (docs.length) await db.collection('realtimeData').insertMany(docs)
}

async function mongoshQuiet(script, db) {
  try {
    return await mongosh(script, db)
  } catch {
    return ''
  }
}

// tagDoc mirrors NewRealtimeTagDoc in src/iec60870-5/internal/cliapp/autotag.go.
function tagDoc(id, ioa, digital, station, protocol) {
  const { name: conn, number } = station
  const dnp3 = protocol === 'dnp3'
  const opcua = protocol === 'opcua'
  const group = opcua ? '' : dnp3 && !digital ? 30 : 1
  const desc = digital ? 'Single Point' : 'Measured Float'
  const big = Number.MAX_VALUE
  return {
    _id: id, tag: `${conn};${group};${ioa}`, type: digital ? 'digital' : 'analog',
    origin: 'supervised', description: `${conn}~${desc}~${ioa}`,
    ungroupedDescription: `${desc} ${ioa}`, group1: conn, group2: opcua ? 'Variables' : dnp3 ? `Group ${group}` : 'CA 1', group3: '',
    protocolSourceConnectionNumber: number, protocolSourceCommonAddress: group,
    protocolSourceObjectAddress: ioa, protocolSourceASDU: opcua ? (digital ? 'boolean' : 'double') : dnp3 ? 0 : digital ? 1 : 13,
    protocolSourceCommandDuration: 0, protocolSourceCommandUseSBO: false,
    protocolSourcePublishingInterval: opcua ? 0.1 : 0, protocolSourceSamplingInterval: 0,
    protocolSourceQueueSize: opcua ? 1 : 0, protocolSourceDiscardOldest: false,
    protocolSourceAccessLevel: 0, commandOfSupervised: 0, supervisedOfCommand: 0,
    kconv1: 1, kconv2: 0, alarmState: digital ? 2 : -1,
    stateTextFalse: digital ? 'FALSE' : '', stateTextTrue: digital ? 'TRUE' : '',
    eventTextFalse: digital ? 'FALSE' : '', eventTextTrue: digital ? 'TRUE' : '',
    value: 0, valueString: '0', valueJson: null, invalid: true,
    invalidDetectTimeout: 60000, isEvent: false, alarmDisabled: false, alarmRange: 0,
    alarmed: false, alerted: false, alertState: '', annotation: '',
    commandBlocked: false, commissioningRemarks: '', formula: 0, frozen: false,
    frozenDetectTimeout: 0, hiLimit: big, hihiLimit: big, hihihiLimit: big,
    loLimit: -big, loloLimit: -big, lololoLimit: -big, historianDeadBand: 0,
    historianPeriod: 0, historianLastValue: null, hysteresis: 0, location: null,
    notes: '', overflow: false, parcels: null, priority: 0, protocolDestinations: [],
    sourceDataUpdate: null, substituted: false, timeTag: null, timeTagAlarm: null,
    timeTagAlertState: null, timeTagAtSource: null, timeTagAtSourceOk: false,
    transient: false, unit: '', updatesCnt: 0, valueDefault: 0, zeroDeadband: 0,
  }
}

function pointSplit(size) {
  const digital = Math.round((size * opts.digitalPct) / 100)
  return { analog: size - digital, digital }
}

function stationLayout(size, protocol) {
  const count = protocol === 'dnp3' ? Math.ceil(size / DNP3_STATION_POINTS) : 1
  const { digital } = pointSplit(size)
  return Array.from({ length: count }, (_, i) => {
    const first = Math.floor(i * size / count)
    const end = Math.floor((i + 1) * size / count)
    const binary = Math.round(end * digital / size) - Math.round(first * digital / size)
    return {
      number: CONN_NUMBER + i, name: i === 0 ? 'BENCH' : `BENCH-${i + 1}`,
      port: protocol === 'dnp3' ? opts.dnp3Port + i : protocol === 'opcua' ? opts.opcuaPort : opts.iecPort,
      first, analog: end - first - binary, digital: binary,
    }
  })
}

async function seedTags(db, stations, protocol) {
  const protocolDriver = PROTOCOLS[protocol].driver
  await db.collection('protocolDriverInstances').insertOne({
    protocolDriver, protocolDriverInstanceNumber: DRIVER_INSTANCE,
    enabled: true, logLevel: 1, nodeNames: ['mainNode'], activeNodeName: 'mainNode',
    activeNodeKeepAliveTimeTag: new Date(), keepProtocolRunningWhileInactive: false,
  })
  await db.collection('protocolConnections').insertMany(stations.map(({ number, name, port }) => {
    const address = `127.0.0.1:${port}`
    let protocolConfig
    if (protocol === 'opcua') {
      protocolConfig = {
        endpointURLs: [`opc.tcp://${address}`], useSecurity: false, peerIdentification: false, giInterval: 0,
      }
    } else {
      protocolConfig = { ipAddresses: [address], localLinkAddress: 1, remoteLinkAddress: 1 }
      Object.assign(protocolConfig, protocol === 'dnp3'
        ? { giInterval: 0, enableUnsolicited: true, peerIdentification: false }
        : {
            giInterval: 86400, testCommandInterval: 0, timeSyncInterval: 0,
            sizeOfCOT: 2, sizeOfCA: 2, sizeOfIOA: 3, k: 12, w: 8, t0: 10, t1: 15, t2: 10, t3: 20,
          })
    }
    return {
      protocolDriver, protocolDriverInstanceNumber: DRIVER_INSTANCE,
      protocolConnectionNumber: number, name, description: 'benchmark load generator',
      enabled: true, commandsEnabled: true, autoCreateTags: false, ipAddressLocalBind: '',
      ...protocolConfig, stats: null,
    }
  }))
  const base = CONN_NUMBER * 1000000
  const batch = 5000
  for (const station of stations) {
    const { first, analog, digital } = station
    for (let start = 0; start < analog + digital; start += batch) {
      const docs = []
      for (let i = start; i < Math.min(start + batch, analog + digital); i++) {
        const isDigital = i >= analog
        // Match the generator's numeric node IDs for the OPC UA variables.
        const address = protocol === 'opcua' ? `ns=1;i=${1000 + i}`
          : protocol === 'dnp3' ? i - (isDigital ? analog : 0) : i + 1
        docs.push(tagDoc(base + first + i + 1, address, isDigital, station, protocol))
      }
      await db.collection('realtimeData').insertMany(docs, { ordered: false })
    }
  }
}

// ---------- measurement ----------

async function http(port, p) {
  const r = await fetch(`http://127.0.0.1:${port}${p}`, { signal: AbortSignal.timeout(10000) })
  if (!r.ok) throw new Error(`GET ${p}: ${r.status}`)
  return r.json()
}

const loadgen = (p) => http(opts.controlPort, p)
const metrics = () => http(opts.metricsPort, '/metrics')

async function tryMetrics() {
  try {
    return await metrics()
  } catch {
    return null
  }
}

async function waitFor(what, fn, timeoutSec) {
  const end = Date.now() + timeoutSec * 1000
  for (;;) {
    if (await fn().catch(() => false)) return
    if (Date.now() > end) throw new Error('timeout waiting for ' + what)
    await sleep(1000)
  }
}

// settle waits until the processor has handled everything sent: no
// progress for 3 s in a row, and, with minCount, not before it has handled
// that many changes (unless progress stops for 30 s: values were lost).
// Progress is any of the processor's monotonic counters: in queue mode it
// reads changes far ahead of handling them, and it can sit idle before the
// first changes reach it (a queue it is still waiting for). Returns the
// seconds it took.
async function settle(timeoutSec, minCount = 0) {
  const t0 = Date.now()
  let last = -1
  let quiet = 0
  for (;;) {
    const m = await tryMetrics()
    const c = m ? m.counters : null
    const n = c ? c.changesReceived + c.changesProcessed + c.notChanged + c.mongoDocsWritten : -1
    const handled = c ? c.changesProcessed + c.notChanged : 0
    if (n >= 0 && n - last < 5) quiet++
    else quiet = 0
    last = n
    if (quiet >= 3 && (handled >= minCount || quiet >= 30)) return (Date.now() - t0) / 1000 - quiet
    if (Date.now() - t0 > timeoutSec * 1000)
      throw new Error('processor did not go idle within ' + timeoutSec + ' s')
    await sleep(1000)
  }
}

// mongodCpuSampler samples the CPU of the server container (with --mongo-url
// only that of --cpu-container, if given).
async function mongodCpuSampler() {
  const container = server.kind === 'docker' ? opts.container : opts.cpuContainer
  if (!container) return async () => NaN
  const samples = []
  let running = true
  const loop = (async () => {
    while (running) {
      const s = await docker(
        ['stats', '--no-stream', '--format', '{{.CPUPerc}}', container],
        { quiet: true }
      )
      const v = parseFloat(s)
      if (Number.isFinite(v)) samples.push(v)
      await sleep(1000)
    }
  })()
  return async () => {
    running = false
    await loop
    return samples.length ? samples.reduce((a, b) => a + b, 0) / samples.length : NaN
  }
}

// checkFinal compares realtimeData.value with the last value the load
// generator sent: for every point, or with since for the points it changed
// after that change sequence number.
async function checkFinal(db, stations, tag, since, startedAt) {
  const sent = await loadgen('/values' + (since === undefined ? '' : '?since=' + since))
  const checked = Object.keys(sent).length
  let wrong = 0
  const samples = []
  const cur = db
    .collection('realtimeData')
    .find(
      { protocolSourceConnectionNumber: { $in: stations.map((s) => s.number) } },
      {
        projection: {
          protocolSourceObjectAddress: 1, protocolSourceConnectionNumber: 1, type: 1, value: 1, invalid: 1,
          'sourceDataUpdate.valueAtSource': 1, 'sourceDataUpdate.timeTag': 1, timeTag: 1,
        },
      }
    )
  for await (const d of cur) {
    const id = String(d._id - CONN_NUMBER * 1000000)
    const want = sent[id]
    if (want === undefined) continue
    delete sent[id]
    const current = startedAt === undefined || d.sourceDataUpdate?.timeTag >= startedAt
    if (current && Math.abs(d.value - want) <= 1e-6 * Math.max(1, Math.abs(want))) continue
    wrong++
    if (samples.length < 50) samples.push({
      id: d._id, connection: d.protocolSourceConnectionNumber, address: d.protocolSourceObjectAddress,
      type: d.type, sent: want, value: d.value, invalid: d.invalid, sourceDataUpdate: d.sourceDataUpdate, timeTag: d.timeTag,
    })
  }
  wrong += Object.keys(sent).length
  for (const id in sent) {
    if (samples.length >= 50) break
    samples.push({ id: CONN_NUMBER * 1000000 + Number(id), sent: sent[id], missing: true })
  }
  if (samples.length)
    fs.appendFileSync(
      path.join(opts.workdir, 'logs', `mismatches-${tag}.log`),
      samples.map((x) => JSON.stringify(x)).join('\n') + '\n'
    )
  return { checked, wrong }
}

const stat = (m, k, f) => {
  const s = m.latencyMs[k]
  return s && s.count ? Math.round(s[f]) : null
}

// ---------- one database size / mode ----------

async function runMode(db, size, stations, protocol, mode, results, interrogations) {
  const { client, loadgen: generator } = PROTOCOLS[protocol]
  const { analog, digital } = stations[0]
  const queue = mode === 'queue'
  await db.collection('sourceDataQueue').drop().catch(() => {})
  const bin = path.join(opts.workdir, 'bin')
  const cfg = path.join(opts.workdir, 'json-scada.json')
  const tag = `${protocol}-${size}-${mode}`
  let generatorArgs
  if (protocol === 'dnp3') {
    generatorArgs = ['-port', String(opts.dnp3Port), '-stations', stations.map((s) => `${s.analog}:${s.digital}`).join(',')]
  } else {
    generatorArgs = protocol === 'opcua'
      ? ['-port', String(opts.opcuaPort)]
      : ['-listen', `127.0.0.1:${opts.iecPort}`]
    generatorArgs.push('-analog', String(analog), '-digital', String(digital))
  }
  const pGen = start(`loadgen-${tag}`, path.join(bin, generator), [
    '-control', `127.0.0.1:${opts.controlPort}`, ...generatorArgs,
  ])
  const procEnv = {
    JS_CSDATAPROC_SOURCE_QUEUE: queue ? 'true' : 'false',
    JS_CSDATAPROC_METRICS_PORT: String(opts.metricsPort),
    JS_CSDATAPROC_SQL_FILES_PATH: path.join(opts.workdir, 'sql') + path.sep,
  }
  const pProc =
    opts.processor === 'go'
      ? start(`processor-${tag}`, path.join(bin, 'cs_data_processor'), ['1', '0', cfg], { env: procEnv })
      : start(
          `processor-${tag}`,
          process.execPath,
          [path.join(SRC, 'cs_data_processor', 'cs_data_processor.js'), '1', '0', cfg],
          // writes SQL files to ../../sql relative to its working directory
          { env: procEnv, cwd: path.join(opts.workdir, 'run', 'node') }
        )
  // the processor reads changes only once active (after its redundancy check,
  // ~5 s): the driver's interrogation must not be written before that
  await waitFor('processor to become active', async () => (await metrics()).processActive, 120)
  await sleep(3000)
  const startedAt = new Date()
  const pDrv = start(`driver-${tag}`, path.join(bin, client), [String(DRIVER_INSTANCE), '1', cfg], {
    env: { JS_IEC104_SOURCE_DATA_QUEUE: queue ? '1' : '0' },
  })
  const procs = [pDrv, pProc, pGen]
  try {
    const startup = protocol === 'opcua' ? 'initial subscriptions' : 'general interrogation'
    await waitFor(startup, async () => (await loadgen('/stats')).giDone, 300)
    const giSec = await settle(opts.settleTimeout, size)
    const gi = await checkFinal(db, stations, `${tag}-startup`, undefined, queue ? undefined : startedAt)
    if (gi.checked !== size) throw new Error(`load generator reported ${gi.checked} of ${size} expected points`)
    const giMetrics = await metrics()
    interrogations.push({
      server: server.label, protocol, size, mode, processor: opts.processor, points: gi.checked, wrong: gi.wrong,
      settleSec: Math.round(giSec * 10) / 10, dropped: giMetrics.counters.droppedOnBackpressure,
    })
    console.log(
      `  ${MODES[mode]}: ${startup} for ${size} points processed ${giSec.toFixed(0)} s after setup, ` +
        `${gi.wrong} points without their initial value, ${giMetrics.counters.droppedOnBackpressure} dropped on backpressure`
    )
    for (const rate of opts.rates) {
      for (const p of procs)
        if (p.exitCode !== null) throw new Error(`${p.label} exited (code ${p.exitCode}), see logs`)
      const seq0 = (await loadgen('/stats')).seq
      await loadgen('/rate?v=' + rate)
      await sleep(opts.warmup * 1000)
      await http(opts.metricsPort, '/metrics/reset')
      const sent0 = (await loadgen('/stats')).sent
      const cpuDone = await mongodCpuSampler()
      await sleep(opts.duration * 1000)
      const m = await metrics()
      const sent1 = (await loadgen('/stats')).sent
      await loadgen('/rate?v=0')
      const drainStart = Date.now()
      const cpuPromise = cpuDone()
      if (protocol === 'dnp3')
        await waitFor('DNP3 event confirmations', async () => (await loadgen('/stats')).pending === 0, opts.settleTimeout)
      const confirmationSec = (Date.now() - drainStart) / 1000
      const drainSec = confirmationSec + await settle(opts.settleTimeout)
      const cpu = await cpuPromise
      const fin = await checkFinal(db, stations, `${tag}-${rate}`, seq0)
      const w = m.windowSec
      const r = {
        server: server.label, protocol, size, mode, processor: opts.processor, targetRate: rate,
        sentRate: Math.round((sent1 - sent0) / opts.duration),
        processedRate: Math.round(m.counters.changesProcessed / w),
        e2eP50: stat(m, 'endToEnd', 'p50Ms'), e2eP90: stat(m, 'endToEnd', 'p90Ms'),
        e2eP99: stat(m, 'endToEnd', 'p99Ms'), e2eMax: stat(m, 'endToEnd', 'maxMs'),
        recvP50: stat(m, 'sourceToRecv', 'p50Ms'), recvP99: stat(m, 'sourceToRecv', 'p99Ms'),
        rtWriteP50: stat(m, 'bulkWrite', 'p50Ms'), rtWriteP99: stat(m, 'bulkWrite', 'p99Ms'),
        dropped: m.counters.droppedOnBackpressure, errors: m.counters.errors,
        histQueue: m.gauges.queue_hist, mongodCpu: Math.round(cpu),
        drainSec: Math.round(drainSec * 10) / 10,
        finalChecked: fin.checked, finalWrong: fin.wrong,
      }
      results.push(r)
      console.log(
        `  ${String(rate).padStart(6)}/s target: sent ${r.sentRate}/s, processed ${r.processedRate}/s, ` +
          `end-to-end p50 ${r.e2eP50} ms p99 ${r.e2eP99} ms, mongod ${r.mongodCpu}% CPU, ` +
          `drain ${r.drainSec} s, dropped ${r.dropped}, wrong final values ${r.finalWrong}/${r.finalChecked}`
      )
      fs.writeFileSync(path.join(opts.workdir, 'results-partial.json'), JSON.stringify({ interrogations, results }, null, 1))
    }
  } finally {
    for (const p of procs) await stop(p)
    for (const f of fs.readdirSync(path.join(opts.workdir, 'sql')))
      if (/^pg_.*\.sql(\.tmp)?$/.test(f)) fs.rmSync(path.join(opts.workdir, 'sql', f), { force: true })
  }
}

// ---------- report ----------

function report(results, interrogations, meta) {
  const fmt = (v) => (v === null || v === undefined || Number.isNaN(v) ? '-' : String(v))
  const lines = [
    '# json-scada realtime benchmark',
    '',
    `- Date: ${meta.date}`,
    `- Processor: ${meta.processor}; MongoDB: ${meta.servers.join(', ')}` +
      `${meta.cacheGb ? `; WiredTiger cache ${meta.cacheGb} GB` : ''}${meta.inmemoryGb ? `; in-memory engine ${meta.inmemoryGb} GB` : ''}`,
    `- Host: ${meta.host}`,
    `- Window: ${meta.duration} s measured after ${meta.warmup} s at each rate; ${meta.digitalPct}% digital points`,
    `- Pass-through settings: ${meta.env.length ? meta.env.join(', ') : 'none'}`,
    '',
    '## Initial acquisition',
    '',
    '| Server | Protocol | Tags | Mode | Settle s after startup | Points without their initial value | Dropped |',
    '|---|---|---:|---|---:|---|---:|',
    ...interrogations.map(
      (g) => `| ${g.server} | ${g.protocol} | ${g.size} | ${MODES[g.mode]} | ${g.settleSec} | ${g.wrong} of ${g.points} | ${g.dropped} |`
    ),
    '',
    '## Spontaneous changes',
    '',
    '| Server | Protocol | Tags | Mode | Target/s | Sent/s | Processed/s | End-to-end p50 / p90 / p99 ms | Driver to processor p50 / p99 ms | realtimeData write p50 / p99 ms | mongod CPU % | Drain s | Dropped | Wrong final values |',
    '|---|---|---:|---|---:|---:|---:|---|---|---|---:|---:|---:|---|',
  ]
  for (const r of results)
    lines.push(
      `| ${r.server} | ${r.protocol} | ${r.size} | ${MODES[r.mode]} | ${r.targetRate} | ${r.sentRate} | ${r.processedRate} | ` +
        `${fmt(r.e2eP50)} / ${fmt(r.e2eP90)} / ${fmt(r.e2eP99)} | ${fmt(r.recvP50)} / ${fmt(r.recvP99)} | ` +
        `${fmt(r.rtWriteP50)} / ${fmt(r.rtWriteP99)} | ${fmt(r.mongodCpu)} | ${fmt(r.drainSec)} | ` +
        `${fmt(r.dropped)} | ${r.finalWrong} of ${r.finalChecked} |`
    )
  return lines.join('\n') + '\n'
}

// ---------- main ----------

async function main() {
  opts = parseArgs(process.argv.slice(2))
  for (const d of ['bin', 'logs', 'sql', path.join('run', 'node')])
    fs.mkdirSync(path.join(opts.workdir, d), { recursive: true })
  process.on('SIGINT', () => cleanupAndExit(130))
  process.on('SIGTERM', () => cleanupAndExit(143))
  await build()
  const servers = opts.mongoUrl
    ? [{ kind: 'url', label: redact(opts.mongoUrl) }]
    : opts.images.map(({ image, engine }) => ({
        kind: 'docker', image, engine,
        label: engine === 'inMemory' ? `${image} (inMemory)` : image,
      }))
  const stamp = new Date().toISOString().replace(/[:.]/g, '-').slice(0, 19)
  const meta = {
    date: new Date().toISOString(), processor: opts.processor, servers: servers.map((s) => s.label),
    cacheGb: opts.images.some((i) => i.engine === 'wiredTiger') && !opts.mongoUrl ? opts.cacheGb : null,
    inmemoryGb: opts.images.some((i) => i.engine === 'inMemory') && !opts.mongoUrl ? opts.inmemoryGb : null,
    protocols: opts.protocols, dbName: opts.dbName, duration: opts.duration, warmup: opts.warmup, digitalPct: opts.digitalPct,
    host: `${require('node:os').cpus().length} CPUs, ${Math.round(require('node:os').totalmem() / 2 ** 30)} GB RAM, ${process.platform}`,
    env: Object.keys(process.env).filter((k) => /^JS_(CSDATAPROC|IEC104)_/.test(k)).map((k) => `${k}=${process.env[k]}`),
  }
  const results = []
  const interrogations = []
  const cases = opts.protocols.flatMap((protocol) => opts.sizes.map((size) => ({ protocol, size })))
  for (const [si, srv] of servers.entries()) {
    server = srv
    fs.writeFileSync(
      path.join(opts.workdir, 'json-scada.json'),
      JSON.stringify({ nodeName: 'mainNode', mongoConnectionString: mongoUri(), mongoDatabaseName: opts.dbName }, null, 2)
    )
    for (const [i, { protocol, size }] of cases.entries()) {
      const stations = stationLayout(size, protocol)
      const last = si === servers.length - 1 && i === cases.length - 1
      if (server.kind === 'docker') {
        console.log(`\n== ${protocol}: ${size} tags: starting ${server.label}`)
        await startMongo(server)
      } else console.log(`\n== ${protocol}: ${size} tags: database ${opts.dbName} on ${server.label}`)
      const client = await MongoClient.connect(mongoUri())
      try {
        if (server.kind === 'url') await prepareUrlDatabase(client)
        await seedSchema()
        const db = client.db(opts.dbName)
        await importSeedTags(db)
        await seedTags(db, stations, protocol)
        const st = await db.command({ collStats: 'realtimeData' }).catch(() => null)
        if (st) console.log(`  realtimeData: ${st.count} documents, ${(st.size / 2 ** 20).toFixed(0)} MB`)
        for (const mode of opts.modes) {
          if (protocol !== 'iec104' && mode === 'queue') continue
          await runMode(db, size, stations, protocol, mode, results, interrogations)
        }
        if (server.kind === 'url' && !(opts.keep && last)) await db.dropDatabase()
      } finally {
        await client.close()
      }
      if (server.kind === 'docker' && !(opts.keep && last)) await removeContainer()
    }
  }
  const out = path.join(opts.workdir, `results-${stamp}`)
  fs.writeFileSync(out + '.json', JSON.stringify({ meta, interrogations, results }, null, 1))
  const md = report(results, interrogations, meta)
  fs.writeFileSync(out + '.md', md)
  fs.rmSync(path.join(opts.workdir, 'results-partial.json'), { force: true })
  console.log('\n' + md + `\nresults: ${out}.md and .json`)
}

main().catch(async (e) => {
  console.error('benchmark failed: ' + e.message)
  await cleanupAndExit(1)
})
