/*
 * Helpers of the ONVIF/RTSP camera driver: configuration parsing, URL
 * credential handling, XML escaping and HTTP basic/digest authentication.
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

const crypto = require('crypto')
const Log = require('./simple-logger')

const DEFAULT_FFMPEG_OPTIONS = { '-r': 30, '-s': '320x240' }

// HTTP GET with support for basic and digest authentication
// (RFC 7616: MD5, MD5-sess, SHA-256, SHA-256-sess with qop=auth or no qop)
async function fetchWithAuth(url, username, password, timeoutMs) {
  let response = await fetch(url, { signal: AbortSignal.timeout(timeoutMs) })
  if (response.status !== 401 || !username) return response

  const challenges = parseAuthChallenges(
    response.headers.get('www-authenticate') || ''
  )
  const digestAlgos = ['SHA-256', 'SHA-256-SESS', 'MD5', 'MD5-SESS']
  const digest = challenges
    .filter(
      (c) =>
        c.scheme === 'digest' &&
        digestAlgos.includes((c.params.algorithm || 'MD5').toUpperCase()) &&
        (!c.params.qop ||
          c.params.qop
            .split(',')
            .map((q) => q.trim().toLowerCase())
            .includes('auth'))
    )
    .sort(
      (a, b) =>
        digestAlgos.indexOf((a.params.algorithm || 'MD5').toUpperCase()) -
        digestAlgos.indexOf((b.params.algorithm || 'MD5').toUpperCase())
    )[0]

  let authHeader = null
  if (digest) {
    const p = digest.params
    const algo = (p.algorithm || 'MD5').toUpperCase()
    const hash = algo.startsWith('SHA-256') ? 'sha256' : 'md5'
    const H = (s) => crypto.createHash(hash).update(s).digest('hex')
    const u = new URL(url)
    const uri = u.pathname + u.search
    const cnonce = crypto.randomBytes(8).toString('hex')
    const nc = '00000001'
    let ha1 = H(`${username}:${p.realm}:${password}`)
    if (algo.endsWith('-SESS')) ha1 = H(`${ha1}:${p.nonce}:${cnonce}`)
    const ha2 = H(`GET:${uri}`)
    let extra = ''
    let resp
    if (p.qop) {
      resp = H(`${ha1}:${p.nonce}:${nc}:${cnonce}:auth:${ha2}`)
      extra = `, qop=auth, nc=${nc}, cnonce="${cnonce}"`
    } else {
      resp = H(`${ha1}:${p.nonce}:${ha2}`)
      if (algo.endsWith('-SESS')) extra = `, cnonce="${cnonce}"`
    }
    authHeader =
      `Digest username="${username}", realm="${p.realm}", ` +
      `nonce="${p.nonce}", uri="${uri}", response="${resp}"` +
      (p.algorithm ? `, algorithm=${p.algorithm}` : '') +
      extra +
      (p.opaque ? `, opaque="${p.opaque}"` : '')
  } else if (challenges.some((c) => c.scheme === 'basic')) {
    authHeader =
      'Basic ' + Buffer.from(`${username}:${password}`).toString('base64')
  }
  if (authHeader === null) return response

  return await fetch(url, {
    headers: { Authorization: authHeader },
    signal: AbortSignal.timeout(timeoutMs),
  })
}

// split a WWW-Authenticate header (several challenges may be comma-joined)
// into [{ scheme, params }]
function parseAuthChallenges(header) {
  const challenges = []
  const re = /([A-Za-z][\w-]*)=(?:"((?:[^"\\]|\\.)*)"|([^,\s]*))|([A-Za-z][\w-]*)(?=\s+[A-Za-z][\w-]*=|\s*,|\s*$)/g
  let current = null
  for (const m of header.matchAll(re)) {
    if (m[4] !== undefined) {
      current = { scheme: m[4].toLowerCase(), params: {} }
      challenges.push(current)
    } else if (current) {
      current.params[m[1].toLowerCase()] =
        m[2] !== undefined ? m[2].replace(/\\(.)/g, '$1') : m[3]
    }
  }
  return challenges
}

// add connection credentials to a stream URL when it has none
function injectCredentials(uri, conn) {
  try {
    const u = new URL(uri)
    if (conn.username && u.username === '') {
      u.username = conn.username
      u.password = conn.password || ''
    }
    return u.href
  } catch (e) {
    return uri
  }
}

// hide credentials in URLs written to the log
function maskUrl(uri) {
  try {
    const u = new URL(uri)
    if (u.username !== '') u.username = '****'
    if (u.password !== '') u.password = '****'
    return u.href
  } catch (e) {
    return uri
  }
}

// WebSocket listen address from ipAddressLocalBind: "ip:port", "[ipv6]:port"
// or "port"; a bare port or 0.0.0.0 listens on all interfaces
function parseLocalBind(conn) {
  if (typeof conn.ipAddressLocalBind !== 'string') return null
  const s = conn.ipAddressLocalBind.trim()
  let host = ''
  let portStr = s
  const v6 = s.match(/^\[([^\]]+)\]:(\d+)$/)
  if (v6) {
    host = v6[1]
    portStr = v6[2]
  } else if (s.includes(':')) {
    const i = s.lastIndexOf(':')
    host = s.slice(0, i)
    portStr = s.slice(i + 1)
  }
  if (!/^\d+$/.test(portStr)) return null
  const port = parseInt(portStr, 10)
  if (port <= 0 || port > 65535) return null
  if (host === '0.0.0.0' || host === '*') host = ''
  return { host, port }
}

// ffmpeg options come from the connection's options field as a JSON string:
// keys are ffmpeg output options merged over the defaults ("" or true = flag
// without value, null or false = remove a default), the optional
// "inputOptions" object holds ffmpeg input options placed before -i
function parseFfmpegOptions(conn) {
  let user = {}
  if (typeof conn.options === 'string' && conn.options.trim() !== '') {
    const s = conn.options.trim()
    try {
      user = JSON.parse(s)
    } catch (e1) {
      try {
        // tolerate single-quoted pseudo-JSON from older configs
        user = JSON.parse(s.replace(/'([^'\\]*)'/g, '"$1"'))
      } catch (e2) {
        Log.log(
          `${conn.name} - Invalid ffmpeg options (must be a valid JSON string), using defaults.`,
          Log.levelError
        )
        user = {}
      }
    }
  }
  if (user === null || typeof user !== 'object' || Array.isArray(user)) {
    Log.log(
      `${conn.name} - Invalid ffmpeg options (must be a JSON object), using defaults.`,
      Log.levelError
    )
    user = {}
  }

  const output = { ...DEFAULT_FFMPEG_OPTIONS }
  let input = {}
  for (const [key, val] of Object.entries(user)) {
    if (key === 'inputOptions') {
      if (val !== null && typeof val === 'object' && !Array.isArray(val))
        input = val
      else
        Log.log(
          `${conn.name} - Invalid inputOptions (must be a JSON object), ignored.`,
          Log.levelError
        )
      continue
    }
    output[key] = val
  }
  return { input: optionsToArgs(conn, input), output: optionsToArgs(conn, output) }
}

function optionsToArgs(conn, opts) {
  const args = []
  for (const [key, val] of Object.entries(opts)) {
    if (val === null || val === false) continue
    if (
      !key.startsWith('-') ||
      !['string', 'number', 'boolean'].includes(typeof val)
    ) {
      Log.log(
        `${conn.name} - Invalid ffmpeg option ignored: ${key}`,
        Log.levelError
      )
      continue
    }
    args.push(key)
    if (val !== '' && val !== true) args.push(String(val))
  }
  return args
}

module.exports = {
  DEFAULT_FFMPEG_OPTIONS,
  fetchWithAuth,
  parseAuthChallenges,
  injectCredentials,
  maskUrl,
  parseLocalBind,
  parseFfmpegOptions,
}
