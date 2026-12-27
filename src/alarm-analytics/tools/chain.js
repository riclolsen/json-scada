/*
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

// The real chain for the tools in this folder: IEC 104 load generator ->
// iec104client -> MongoDB -> cs_data_processor (Go) -> process_pg_sql ->
// TimescaleDB, with the alarm-analytics service when asked. Only disposable
// containers, on loopback ports; it takes no address of a server.

'use strict'

const { spawn, execFile } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const { promisify } = require('node:util')

const { docker, remove, run, waitFor, sleep, startPostgres } = require('./containers')

const execFileP = promisify(execFile)

const HERE = path.resolve(__dirname, '..')
const SRC = path.resolve(HERE, '..')
const REPO = path.resolve(SRC, '..')
const WORK = path.join(HERE, 'work')
const { MongoClient } = require(path.join(SRC, 'benchmark', 'node_modules', 'mongodb'))

// Several chains can run at once, each with its own slot: containers and ports
const SLOT = Number(process.env.JSALARM_SLOT || 0)
const suffix = SLOT ? '_' + SLOT : ''
const MONGO = { name: 'jsalarm_mongo' + suffix, image: 'mongo:9.0', port: 27137 + 10 * SLOT }
const PG = { name: 'jsalarm_pg' + suffix, port: 5442 + 10 * SLOT }
const IEC_PORT = 2416 + 2 * SLOT
const CONTROL_PORT = 2417 + 2 * SLOT
const METRICS_PORT = 8097 + SLOT
const CONNECTION = 81
const DB = 'json_scada'
const mongoUrl = `mongodb://127.0.0.1:${MONGO.port}/?replicaSet=rs1&directConnection=true`

const PROGRAMS = {
  iec104client: ['iec60870-5', './cmd/iec104client'],
  iec104loadgen: ['iec60870-5', './cmd/iec104loadgen'],
  cs_data_processor: ['cs_data_processor-go', '.'],
  'alarm-analytics': ['alarm-analytics', './cmd/alarm-analytics'],
  simrun: ['alarm-analytics', './cmd/simrun'],
}
const BASE = ['iec104client', 'iec104loadgen', 'cs_data_processor']

const big = Number.MAX_VALUE

// tagDoc is the realtimeData document of a point.
function tagDoc(p) {
  const hi = p.hi || []
  const lo = p.lo || []
  return {
    _id: p.id, tag: p.tag, type: p.digital ? 'digital' : 'analog', origin: 'supervised',
    description: p.description || p.tag, ungroupedDescription: p.description || p.tag,
    group1: p.group1, group2: p.group2 || '', group3: p.group3 || '',
    protocolSourceConnectionNumber: CONNECTION, protocolSourceCommonAddress: 1,
    protocolSourceObjectAddress: p.ioa, protocolSourceASDU: p.digital ? 1 : 13,
    protocolSourceCommandDuration: 0, protocolSourceCommandUseSBO: false, commandOfSupervised: p.hasCommand ? 1 : 0,
    supervisedOfCommand: 0, kconv1: 1, kconv2: 0, alarmState: p.alarmState,
    stateTextFalse: 'OFF', stateTextTrue: p.stateOn || 'ON', eventTextFalse: 'OFF', eventTextTrue: p.stateOn || 'ON',
    value: p.initial, valueString: String(p.initial), valueJson: null, invalid: true,
    invalidDetectTimeout: 60000, isEvent: !!p.isEvent, alarmDisabled: false, alarmRange: 0,
    alarmed: false, alerted: false, alertState: '', annotation: '', commandBlocked: false,
    commissioningRemarks: '', formula: 0, frozen: false, frozenDetectTimeout: 0,
    hiLimit: hi[0] ?? big, hihiLimit: hi[1] ?? big, hihihiLimit: hi[2] ?? big,
    loLimit: lo[0] ?? -big, loloLimit: lo[1] ?? -big, lololoLimit: lo[2] ?? -big,
    historianDeadBand: 0, historianPeriod: 0, historianLastValue: null, hysteresis: p.hysteresis || 0,
    location: null, notes: '', overflow: false, parcels: null, priority: p.priority, protocolDestinations: [],
    sourceDataUpdate: null, substituted: false, timeTag: null, timeTagAlarm: null, timeTagAlertState: null,
    timeTagAtSource: null, timeTagAtSourceOk: false, transient: false, unit: p.unit || '', updatesCnt: 0,
    valueDefault: 0, zeroDeadband: 0,
  }
}

async function http(port, p, body) {
  const r = await fetch(`http://127.0.0.1:${port}${p}`, body === undefined ? {} : { method: 'POST', body })
  if (!r.ok) throw new Error(`${p}: ${r.status} ${await r.text()}`)
  return r.json()
}

const mongosh = (script, db = DB) =>
  docker('exec', MONGO.name, 'mongosh', '--quiet', `mongodb://127.0.0.1:27017/${db}?directConnection=true`, '--eval', script)

const bin = (name) => path.join(WORK, 'bin', name)

class Chain {
  // dir gets the logs and the results; queue: the driver and the processor
  // use the source data queue instead of the change stream
  constructor(dir, { queue = false } = {}) {
    this.dir = dir
    this.queue = queue
    this.cfg = path.join(dir, 'json-scada.json')
    this.children = []
  }

  get mongoUrl() {
    return mongoUrl
  }

  async build(...extra) {
    fs.mkdirSync(path.join(WORK, 'bin'), { recursive: true })
    for (const name of [...BASE, ...extra]) {
      const [dir, pkg] = PROGRAMS[name]
      await execFileP('go', ['build', '-o', bin(name), pkg], { cwd: path.join(SRC, dir), maxBuffer: 16 << 20 })
    }
    fs.rmSync(this.dir, { recursive: true, force: true })
    fs.mkdirSync(path.join(this.dir, 'sql'), { recursive: true })
  }

  async exec(name, args, options = {}) {
    return (await execFileP(bin(name), args, { maxBuffer: 64 << 20, ...options })).stdout.trim()
  }

  start(name, cmd, args, env = {}) {
    const log = fs.openSync(path.join(this.dir, name + '.log'), 'a')
    const p = spawn(cmd, args, { env: { ...process.env, ...env }, stdio: ['ignore', log, log] })
    fs.closeSync(log)
    p.label = name
    p.done = new Promise((r) => p.on('exit', r))
    this.children.push(p)
    return p
  }

  async stop(p, signal = 'SIGTERM') {
    this.children = this.children.filter((c) => c !== p)
    if (p.exitCode !== null || p.signalCode !== null) return
    p.kill(signal)
    const t = setTimeout(() => p.kill('SIGKILL'), 15000)
    await p.done
    clearTimeout(t)
  }

  // check fails when a program ended by itself.
  check() {
    for (const p of this.children)
      if (p.exitCode !== null || p.signalCode !== null) throw new Error(`${p.label} ended, see ${p.label}.log`)
  }

  async startDatabases() {
    console.log('starting MongoDB and PostgreSQL')
    await run(MONGO.name, MONGO.image,
      ['-p', `127.0.0.1:${MONGO.port}:27017`, '-v', `${path.join(REPO, 'mongo_seed')}:/seed:ro`],
      ['mongod', '--replSet', 'rs1', '--bind_ip_all'])
    await waitFor('MongoDB', async () => (await mongosh('db.adminCommand({ping:1}).ok', 'admin')) === '1', 60)
    await mongosh('rs.initiate({_id:"rs1",members:[{_id:0,host:"127.0.0.1:27017"}]}).ok', 'admin')
    await waitFor('the MongoDB primary', async () => (await mongosh('db.hello().isWritablePrimary', 'admin')) === 'true', 60)
    await mongosh('load("/seed/b_create-db.js")')
    await startPostgres({ name: PG.name, port: PG.port, ddl: path.join(REPO, 'sql') })
    fs.writeFileSync(this.cfg, JSON.stringify({ nodeName: 'mainNode', mongoConnectionString: mongoUrl, mongoDatabaseName: DB }))

    this.client = await MongoClient.connect(mongoUrl)
    this.db = this.client.db(DB)
    await this.db.collection('protocolDriverInstances').insertOne({
      protocolDriver: 'IEC60870-5-104', protocolDriverInstanceNumber: 1, enabled: true, logLevel: 1,
      nodeNames: ['mainNode'], activeNodeName: 'mainNode', activeNodeKeepAliveTimeTag: new Date(),
      keepProtocolRunningWhileInactive: false,
    })
    await this.db.collection('protocolConnections').insertOne({
      protocolDriver: 'IEC60870-5-104', protocolDriverInstanceNumber: 1, protocolConnectionNumber: CONNECTION,
      name: 'SIM', description: 'simulated scenario', enabled: true, commandsEnabled: false, autoCreateTags: false,
      ipAddressLocalBind: '', ipAddresses: [`127.0.0.1:${IEC_PORT}`], localLinkAddress: 1, remoteLinkAddress: 1,
      giInterval: 86400, testCommandInterval: 0, timeSyncInterval: 0, sizeOfCOT: 2, sizeOfCA: 2, sizeOfIOA: 3,
      k: 12, w: 8, t0: 10, t1: 15, t2: 10, t3: 20, stats: null,
    })
    return this.db
  }

  control(p, body) {
    return http(CONTROL_PORT, p, body)
  }

  metrics(p = '/metrics') {
    return http(METRICS_PORT, p)
  }

  async startLoadgen(analog, digital, ...args) {
    this.start('loadgen', bin('iec104loadgen'), ['-listen', `127.0.0.1:${IEC_PORT}`, '-control', `127.0.0.1:${CONTROL_PORT}`,
      '-analog', String(analog), '-digital', String(digital), ...args])
    await waitFor('the load generator', () => this.control('/stats'), 20)
  }

  get pgEnv() {
    return { PGHOST: '127.0.0.1', PGPORT: String(PG.port), PGDATABASE: DB, PGUSER: 'json_scada', PGPASSWORD: '' }
  }

  async startProcessing() {
    this.start('processor', bin('cs_data_processor'), ['1', '1', this.cfg], {
      JS_CSDATAPROC_METRICS_PORT: String(METRICS_PORT), JS_CSDATAPROC_SQL_FILES_PATH: path.join(this.dir, 'sql') + path.sep,
      ...(this.queue ? { JS_CSDATAPROC_SOURCE_QUEUE: 'true' } : {}),
    })
    this.start('loader', process.execPath, [path.join(SRC, 'process_pg_sql', 'index.js'), 'all', '1'], {
      ...this.pgEnv, JS_PGSQL_CONNECTION_STRING: '', JS_PGSQL_DIR: path.join(this.dir, 'sql'), JS_PGSQL_KEEP_FAILED: '1',
    })
    await waitFor('the processor', async () => (await this.metrics()).processActive, 120)
    await sleep(3000)
  }

  // startDriver waits until every point has its initial value.
  async startDriver() {
    const before = (await this.control('/stats')).giCount
    this.driver = this.start('driver', bin('iec104client'), ['1', '1', this.cfg],
      this.queue ? { JS_IEC104_SOURCE_DATA_QUEUE: '1' } : {})
    await waitFor('the interrogation', async () => (await this.control('/stats')).giCount > before, 90)
    await waitFor('the initial values', async () => (await this.db.collection('realtimeData').countDocuments({
      protocolSourceConnectionNumber: CONNECTION, invalid: true })) === 0, 60)
  }

  startService() {
    this.service = this.start('service', bin('alarm-analytics'), ['1', '1', this.cfg], this.pgEnv)
  }

  // waitingSql is the number of files that wait for the loader.
  waitingSql() {
    return fs.readdirSync(path.join(this.dir, 'sql')).filter((f) => f.endsWith('.sql')).length
  }

  loaded() {
    return waitFor('the SQL files', async () => this.waitingSql() === 0, 60)
  }

  psql(...args) {
    return docker('exec', PG.name, 'psql', '-U', 'postgres', '-d', DB, '-At', ...args)
  }

  async close(keep) {
    if (this.client) await this.client.close()
    for (const p of [...this.children].reverse()) await this.stop(p)
    if (keep) return
    await remove(MONGO.name)
    await remove(PG.name)
  }
}

module.exports = { Chain, HERE, WORK, MONGO, CONNECTION, docker, tagDoc, sleep, waitFor }
