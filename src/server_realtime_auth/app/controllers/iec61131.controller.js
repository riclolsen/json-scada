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

// IEC61131 soft-PLC projects (src/iec61131-go): the working copy and the
// deployed copy in iec61131Projects, one iec61131ProjectHistory document per
// deploy. The documents have the shape the driver's Go store reads and writes
// (internal/project/store.go): keep them in step. Compiling is done by the
// driver binary (`iec61131-runtime check --stdin --json`), so the server never
// interprets the programs; the hash it stores is the one the binary computes.
// Rights (auth.routes.js): a role granting iec61131Deploy has full rights (read,
// edit, check, save, delete, deploy, roll back); isAdmin alone may all but deploy
// and roll back.
// Every change is logged as a user action.

'use strict'

const fs = require('fs')
const path = require('path')
const { spawn } = require('node:child_process')
const Log = require('../../simple-logger')
const db = require('../models')
const UserActionsQueue = require('../../userActionsQueue')
const paths = require('../services/process-manager/paths')

const PROJECTS = 'iec61131Projects'
const HISTORY = 'iec61131ProjectHistory'
const CONNECTIONS = 'protocolConnections'

const NAME_RE = /^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/
const SOURCE_NAME_RE = /^[A-Za-z0-9_][A-Za-z0-9 _.()-]{0,127}$/
const LANGUAGES = ['ST', 'FBD', 'LD', 'SFC', 'LIB', '']
const FIELDS = ['value', 'valueString', 'valueJson', 'invalid', 'transient', 'alarmed', '']
const MODES = ['rising-edge', 'change', '']
const MAX_SOURCE_BYTES = 4 * 1024 * 1024 // as project.MaxSourceBytes
const MAX_LIST = 20000
const CHECK_TIMEOUT_MS = 15000
const MAX_COMMENT = 500

function mdb() {
  return db.mongoose.connection.db
}

function username(req) {
  return req.token ? req.token.username : ''
}

function registerUserAction(req, action, properties) {
  UserActionsQueue.enqueue({
    username: username(req),
    properties,
    action,
    timeTag: new Date(),
  })
}

function fail(res, msg) {
  res.status(200).send({ error: msg })
}

function failInternal(res, err) {
  Log.log('IEC61131: ' + (err && err.stack ? err.stack : err))
  fail(res, 'IEC61131 request failed, see the server log.')
}

function str(v, max) {
  return typeof v === 'string' ? v.slice(0, max) : ''
}

function num(v) {
  const n = Number(v)
  return Number.isFinite(n) ? n : undefined
}

function list(v) {
  return Array.isArray(v) ? v.slice(0, MAX_LIST) : []
}

function task(t) {
  if (!t || typeof t !== 'object') return { program: '' }
  const out = { program: str(t.program, 128) }
  const name = str(t.name, 64).trim()
  if (name) out.name = name
  const scan = num(t.scanMs)
  if (scan !== undefined && scan > 0) out.scanMs = scan
  const prio = num(t.priority)
  if (prio !== undefined && prio !== 0) out.priority = Math.trunc(prio)
  return out
}

// keepOnly copies the known fields of a project, with their types; anything
// else in the request is dropped. Structure and semantics are checked by the
// driver binary.
function sanitizeProject(p) {
  if (!p || typeof p !== 'object') return null
  const out = {
    name: str(p.name, 64).trim(),
    description: str(p.description, 2000),
    mainTask: task(p.mainTask),
    tasks: list(p.tasks).slice(0, 16).map(task),
    sources: list(p.sources)
      .slice(0, 500)
      .map((s) => ({
        name: str(s?.name, 128).trim(),
        language: LANGUAGES.includes(String(s?.language || '').toUpperCase())
          ? String(s?.language || '').toUpperCase()
          : 'ST',
        text: str(s?.text, MAX_SOURCE_BYTES),
      })),
    inputs: list(p.inputs).map((i) => {
      const o = { variable: str(i?.variable, 128).trim(), tag: str(i?.tag, 512).trim() }
      if (FIELDS.includes(i?.field) && i.field) o.field = i.field
      const q = str(i?.qualityVariable, 128).trim()
      if (q) o.qualityVariable = q
      return o
    }),
    state: list(p.state).map((s) => {
      const o = { variable: str(s?.variable, 128).trim() }
      if (['number', 'boolean', 'string'].includes(typeof s?.init)) o.init = s.init
      if (s?.retain === true) o.retain = true
      if (s?.operatorWritable === true) o.operatorWritable = true
      return o
    }),
    commandOutputs: list(p.commandOutputs).map((c) => {
      const o = { variable: str(c?.variable, 256).trim(), commandTag: str(c?.commandTag, 512).trim() }
      if (MODES.includes(c?.mode) && c.mode) o.mode = c.mode
      const v = num(c?.value)
      if (c?.value !== undefined && c?.value !== null && c?.value !== '' && v !== undefined) o.value = v
      const mi = num(c?.minIntervalMs)
      if (mi !== undefined && mi > 0) o.minIntervalMs = mi
      return o
    }),
    tags: list(p.tags).map(tagSpec),
    methods: list(p.methods).slice(0, 256).map(method),
  }
  return out
}

const ALARM_STATES = ['', 'on', 'off', 'change', 'rising', 'none']
const ALARM_LIMITS = ['hi', 'hihi', 'hihihi', 'lo', 'lolo', 'lololo', 'hysteresis']

// tagSpec copies a "tags" entry: properties the project sets on a tag
function tagSpec(t) {
  const o = { variable: str(t?.variable, 256).trim() }
  for (const k of ['tag', 'group1', 'group2', 'group3', 'unit', 'stateTextTrue', 'stateTextFalse']) {
    const v = str(t?.[k], 512).trim()
    if (v) o[k] = v
  }
  const d = str(t?.description, 2000).trim()
  if (d) o.description = d
  const prio = num(t?.priority)
  if (t?.priority !== undefined && t?.priority !== null && t?.priority !== '' && prio !== undefined)
    o.priority = prio
  if (typeof t?.historize === 'boolean') o.historize = t.historize
  const a = t?.alarm
  if (a && typeof a === 'object') {
    const al = {}
    const st = String(a.state || '').toLowerCase()
    if (ALARM_STATES.includes(st) && st) al.state = st
    const text = str(a.text, 512)
    if (text) al.text = text
    const normal = str(a.normalText, 512)
    if (normal) al.normalText = normal
    for (const k of ALARM_LIMITS) {
      const v = num(a[k])
      if (a[k] !== undefined && a[k] !== null && a[k] !== '' && v !== undefined) al[k] = v
    }
    o.alarm = al
  }
  return o
}

// method copies a "methods" entry: a PLC method started by a command
function method(m) {
  const o = { name: str(m?.name, 64).trim(), execute: str(m?.execute, 256).trim() }
  const d = str(m?.description, 2000).trim()
  if (d) o.description = d
  const args = list(m?.args)
    .slice(0, 32)
    .map((a) => str(a, 256).trim())
    .filter((a) => a)
  if (args.length) o.args = args
  for (const k of ['done', 'busy', 'error', 'errorId']) {
    const v = str(m?.[k], 256).trim()
    if (v) o[k] = v
  }
  const t = num(m?.timeoutMs)
  if (t !== undefined && t > 0) o.timeoutMs = t
  return o
}

function problem(p) {
  if (!p) return 'Invalid project.'
  if (!NAME_RE.test(p.name))
    return 'Invalid project name (letters, digits, dot, dash and underscore, at most 64).'
  let total = 0
  const seen = new Set()
  for (const s of p.sources) {
    if (!SOURCE_NAME_RE.test(s.name) || s.name === '.' || s.name === '..')
      return 'Invalid source name: ' + JSON.stringify(s.name)
    if (seen.has(s.name)) return 'Duplicate source name: ' + s.name
    seen.add(s.name)
    total += Buffer.byteLength(s.text, 'utf8')
  }
  if (total > MAX_SOURCE_BYTES) return 'The project sources exceed 4 MB.'
  return ''
}

// the iec61131-runtime binary of this installation
function runtimeBinary() {
  const exe = process.platform === 'win32' ? 'iec61131-runtime.exe' : 'iec61131-runtime'
  return path.join(paths.binDir(), exe)
}

// check runs `iec61131-runtime check --stdin --json` on a project and returns
// its result ({ ok, project, hash, variables, diagnostics }).
function check(project) {
  return new Promise((resolve, reject) => {
    const bin = runtimeBinary()
    if (!fs.existsSync(bin)) {
      reject(new UserError('The IEC61131 runtime is not installed (' + bin + ').'))
      return
    }
    let child
    try {
      child = spawn(bin, ['check', '--stdin', '--json'], { shell: false, windowsHide: true })
    } catch (e) {
      reject(e)
      return
    }
    const out = []
    const err = []
    const timer = setTimeout(() => {
      try {
        child.kill()
      } catch (e) {
        /* ignore */
      }
    }, CHECK_TIMEOUT_MS)
    child.stdout.on('data', (d) => out.push(d))
    child.stderr.on('data', (d) => err.push(d))
    child.on('error', (e) => {
      clearTimeout(timer)
      reject(e)
    })
    child.on('close', (code) => {
      clearTimeout(timer)
      try {
        const r = JSON.parse(Buffer.concat(out).toString('utf8'))
        if (r && Array.isArray(r.diagnostics)) {
          resolve(r)
          return
        }
      } catch (e) {
        /* reported below */
      }
      reject(
        new Error(
          'check exited with code ' + code + ': ' + Buffer.concat(err).toString('utf8').slice(0, 2000)
        )
      )
    })
    child.stdin.on('error', () => {})
    child.stdin.end(JSON.stringify(project))
  })
}

class UserError extends Error {}

function sendError(res, err) {
  if (err instanceof UserError) return fail(res, err.message)
  failInternal(res, err)
}

function projectName(req) {
  const n = req.body?.name ?? req.body?.projectName
  return typeof n === 'string' && NAME_RE.test(n) ? n : null
}

// executable part of a stored document (what the driver runs)
function executable(doc) {
  return {
    name: doc.name,
    description: doc.description || '',
    mainTask: doc.mainTask || { program: '' },
    tasks: doc.tasks || [],
    sources: doc.sources || [],
    inputs: doc.inputs || [],
    state: doc.state || [],
    commandOutputs: doc.commandOutputs || [],
    tags: doc.tags || [],
    methods: doc.methods || [],
  }
}

// GET/POST auth/iec61131/listProjects: names, versions, deployed versions and
// the connections that run each project
exports.listProjects = async (req, res) => {
  try {
    const projects = await mdb()
      .collection(PROJECTS)
      .find(
        {},
        {
          projection: {
            name: 1,
            description: 1,
            version: 1,
            hash: 1,
            updatedAt: 1,
            updatedBy: 1,
            'deployed.version': 1,
            'deployed.hash': 1,
            'deployed.at': 1,
            'deployed.by': 1,
            'deployed.comment': 1,
            deployStatus: 1,
          },
        }
      )
      .sort({ name: 1 })
      .limit(10000)
      .toArray()
    const conns = await mdb()
      .collection(CONNECTIONS)
      .find(
        { protocolDriver: 'IEC61131' },
        {
          projection: {
            protocolConnectionNumber: 1,
            name: 1,
            enabled: 1,
            projectName: 1,
            projectSource: 1,
            runMode: 1,
            'stats.isConnected': 1,
            'stats.deployedVersion': 1,
            'stats.deployedHash': 1,
            'stats.faulting': 1,
            'stats.lastError': 1,
          },
        }
      )
      .toArray()
    res.send({
      projects: projects.map(({ _id, ...p }) => ({
        ...p,
        connections: conns.filter((c) => c.projectName === p.name && c.projectSource !== 'file'),
      })),
      fileConnections: conns.filter((c) => c.projectSource === 'file'),
      // what the caller may do (the routes enforce it): edit, check, save and
      // edit, check, save and delete with iec61131Deploy or isAdmin; deploy and
      // roll back with iec61131Deploy
      canEdit: req.rights?.isAdmin === true || req.rights?.iec61131Deploy === true,
      canDeploy: req.rights?.iec61131Deploy === true,
    })
  } catch (err) {
    failInternal(res, err)
  }
}

// POST auth/iec61131/getProject { name }: the whole document
exports.getProject = async (req, res) => {
  const name = projectName(req)
  if (!name) return fail(res, 'Invalid project name.')
  try {
    const doc = await mdb().collection(PROJECTS).findOne({ name })
    if (!doc) return fail(res, 'Project not found.')
    delete doc._id
    res.send({ project: doc })
  } catch (err) {
    failInternal(res, err)
  }
}

// POST auth/iec61131/checkProject { project }: compile, without saving
exports.checkProject = async (req, res) => {
  const p = sanitizeProject(req.body?.project)
  const pr = problem(p)
  if (pr) return fail(res, pr)
  try {
    res.send({ result: await check(p) })
  } catch (err) {
    sendError(res, err)
  }
}

// POST auth/iec61131/saveProject { project, create }: save the working copy
// (version + 1); create refuses an existing name. A project with errors is
// saved too (work in progress); the diagnostics are returned.
exports.saveProject = async (req, res) => {
  const p = sanitizeProject(req.body?.project)
  const pr = problem(p)
  if (pr) return fail(res, pr)
  try {
    const coll = mdb().collection(PROJECTS)
    const cur = await coll.findOne({ name: p.name }, { projection: { version: 1 } })
    if (req.body?.create === true && cur) return fail(res, 'A project with this name exists.')
    if (req.body?.create !== true && !cur) return fail(res, 'Project not found.')
    const result = await check(p)
    const version = (Number(cur?.version) || 0) + 1
    const { name, ...fields } = p
    // only over the version read above: two saves never share a number
    // (a concurrent create fails on the unique name index)
    const r = await coll.updateOne(
      cur ? { name, version: cur.version ?? null } : { name },
      {
        $set: {
          ...fields,
          version,
          hash: result.hash || '',
          updatedAt: new Date(),
          updatedBy: username(req),
        },
      },
      { upsert: !cur }
    )
    if (cur && r.matchedCount === 0)
      return fail(res, 'The project was saved by someone else meanwhile. Reload it and apply the changes again.')
    registerUserAction(req, cur ? 'iec61131UpdateProject' : 'iec61131CreateProject', {
      name,
      version,
      ok: !!result.ok,
    })
    res.send({ version, result })
  } catch (err) {
    sendError(res, err)
  }
}

// POST auth/iec61131/deleteProject { name }: refused while a connection runs it
exports.deleteProject = async (req, res) => {
  const name = projectName(req)
  if (!name) return fail(res, 'Invalid project name.')
  try {
    const used = await mdb()
      .collection(CONNECTIONS)
      .find(
        { protocolDriver: 'IEC61131', projectName: name, projectSource: { $ne: 'file' } },
        { projection: { name: 1 } }
      )
      .toArray()
    if (used.length > 0)
      return fail(res, 'The project is used by: ' + used.map((c) => c.name).join(', '))
    const r = await mdb().collection(PROJECTS).deleteOne({ name })
    if (r.deletedCount === 0) return fail(res, 'Project not found.')
    if (req.body?.history === true) await mdb().collection(HISTORY).deleteMany({ projectName: name })
    registerUserAction(req, 'iec61131DeleteProject', { name, history: req.body?.history === true })
    res.send({ ok: true })
  } catch (err) {
    failInternal(res, err)
  }
}

// POST auth/iec61131/listHistory { name }: the deploys, newest first (no sources)
exports.listHistory = async (req, res) => {
  const name = projectName(req)
  if (!name) return fail(res, 'Invalid project name.')
  try {
    const rows = await mdb()
      .collection(HISTORY)
      .find(
        { projectName: name },
        { projection: { _id: 0, version: 1, hash: 1, deployedAt: 1, deployedBy: 1, comment: 1 } }
      )
      .sort({ deployedAt: -1 })
      .limit(500)
      .toArray()
    res.send({ history: rows })
  } catch (err) {
    failInternal(res, err)
  }
}

// POST auth/iec61131/getHistoryVersion { name, version }: one deployed version
exports.getHistoryVersion = async (req, res) => {
  const name = projectName(req)
  const version = num(req.body?.version)
  if (!name || version === undefined) return fail(res, 'Invalid project name or version.')
  try {
    const doc = await mdb()
      .collection(HISTORY)
      .find({ projectName: name, version })
      .sort({ deployedAt: -1 })
      .limit(1)
      .next()
    if (!doc) return fail(res, 'Version not found.')
    delete doc._id
    res.send({ project: doc })
  } catch (err) {
    failInternal(res, err)
  }
}

function comment(req) {
  return str(req.body?.comment, MAX_COMMENT)
}

// writes a deploy: history entry, then the deployed copy the drivers follow,
// on the project matching filter; null (history entry removed) when none does
async function writeDeploy(src, version, hash, by, note, filter) {
  const at = new Date()
  const ex = executable(src)
  const ins = await mdb()
    .collection(HISTORY)
    .insertOne({
      projectName: ex.name,
      version,
      hash,
      deployedAt: at,
      deployedBy: by,
      comment: note,
      description: ex.description,
      mainTask: ex.mainTask,
      tasks: ex.tasks,
      sources: ex.sources,
      inputs: ex.inputs,
      state: ex.state,
      commandOutputs: ex.commandOutputs,
      tags: ex.tags,
      methods: ex.methods,
    })
  const deployed = { ...ex, version, hash, at, by }
  if (note) deployed.comment = note
  let r
  try {
    r = await mdb().collection(PROJECTS).updateOne(filter, { $set: { deployed } })
  } catch (err) {
    await mdb().collection(HISTORY).deleteOne({ _id: ins.insertedId })
    throw err
  }
  if (r.matchedCount === 0) {
    await mdb().collection(HISTORY).deleteOne({ _id: ins.insertedId })
    return null
  }
  return { version, hash, at }
}

// POST auth/iec61131/deployProject { name, comment, version }: deploy the
// working copy when it compiles without errors; with version, only when the
// working copy is still that version (the one the caller reviewed)
const CHANGED = 'The project was saved again since it was checked; review it and deploy again.'
exports.deployProject = async (req, res) => {
  const name = projectName(req)
  if (!name) return fail(res, 'Invalid project name.')
  const expected = req.body?.version === undefined ? undefined : num(req.body.version)
  if (req.body?.version !== undefined && expected === undefined) return fail(res, 'Invalid version.')
  try {
    const doc = await mdb().collection(PROJECTS).findOne({ name })
    if (!doc) return fail(res, 'Project not found.')
    if (expected !== undefined && expected !== Number(doc.version)) return fail(res, CHANGED)
    const result = await check(executable(doc))
    if (!result.ok) return res.send({ error: 'The project has errors, not deployed.', result })
    const d = await writeDeploy(doc, Number(doc.version) || 0, result.hash, username(req), comment(req), {
      name,
      version: doc.version ?? null,
    })
    if (!d) return fail(res, CHANGED)
    registerUserAction(req, 'iec61131DeployProject', { name, version: d.version, hash: d.hash })
    res.send({ deployed: d, result })
  } catch (err) {
    sendError(res, err)
  }
}

// POST auth/iec61131/rollbackProject { name, version, comment }: deploy a
// version from the history again (the working copy is not changed)
exports.rollbackProject = async (req, res) => {
  const name = projectName(req)
  const version = num(req.body?.version)
  if (!name || version === undefined) return fail(res, 'Invalid project name or version.')
  try {
    const exists = await mdb().collection(PROJECTS).countDocuments({ name }, { limit: 1 })
    if (!exists) return fail(res, 'Project not found.')
    const h = await mdb()
      .collection(HISTORY)
      .find({ projectName: name, version })
      .sort({ deployedAt: -1 })
      .limit(1)
      .next()
    if (!h) return fail(res, 'Version not found.')
    const src = { ...h, name }
    const result = await check(executable(src))
    if (!result.ok) return res.send({ error: 'That version does not compile any more.', result })
    const note = comment(req) || 'rollback to version ' + version
    const d = await writeDeploy(src, version, result.hash, username(req), note, { name })
    if (!d) return fail(res, 'Project not found.')
    registerUserAction(req, 'iec61131RollbackProject', { name, version, hash: d.hash })
    res.send({ deployed: d, result })
  } catch (err) {
    sendError(res, err)
  }
}
