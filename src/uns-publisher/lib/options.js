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

'use strict'

// Settings of the publisher from its protocolConnections document.

const fs = require('fs')
const { enterpriseProblem, normalize } = require('./topics')

const DEFAULTS = {
  pollIntervalMs: 1000,
  modelCheckSeconds: 30,
  telemetryRetain: true,
  heartbeatSeconds: 0,
  spoolMaxMB: 512,
  spoolMaxHours: 72,
  replayMessagesPerSecond: 500,
}
const LIMITS = {
  pollIntervalMs: [100, 3600000],
  modelCheckSeconds: [5, 86400],
  heartbeatSeconds: [0, 86400 * 31],
  spoolMaxMB: [1, 1048576],
  spoolMaxHours: [0.01, 87600],
  replayMessagesPerSecond: [1, 100000],
}

// The "options" JSON over the defaults. Wrong values are reported and ignored.
function parseOptions(text, log = () => {}) {
  const options = { ...DEFAULTS }
  let given = {}
  if (typeof text === 'string' && text.trim() !== '') {
    try {
      given = JSON.parse(text)
    } catch (err) {
      log('Options - Invalid JSON, using the defaults: ' + err.message)
    }
  } else if (typeof text === 'object' && text !== null) given = text
  if (typeof given !== 'object' || given === null || Array.isArray(given)) {
    log('Options - Not a JSON object, using the defaults')
    given = {}
  }
  for (const [key, value] of Object.entries(given)) {
    if (!(key in DEFAULTS)) log(`Options - Unknown option "${key}"`)
    else if (typeof DEFAULTS[key] === 'boolean') {
      if (typeof value === 'boolean') options[key] = value
      else log(`Options - "${key}" must be true or false`)
    } else {
      const [min, max] = LIMITS[key]
      if (typeof value === 'number' && value >= min && value <= max)
        options[key] = value
      else log(`Options - "${key}" must be a number from ${min} to ${max}`)
    }
  }
  return options
}

const text = (v) => (typeof v === 'string' ? v.trim() : '')
const SECURE = { 'mqtt:': 'mqtts:', 'ws:': 'wss:' }
const LOCAL = new Set(['localhost', '127.0.0.1', '[::1]'])

// Broker URLs. With useSecurity a plain scheme becomes its TLS one, so the
// connection is never silently unencrypted.
function brokerUrls(connection, log) {
  const urls = []
  for (const item of connection.endpointURLs ?? []) {
    if (!text(item)) continue
    let url
    try {
      url = new URL(text(item))
    } catch {
      log(`MQTT - Invalid broker URL "${item}"`)
      continue
    }
    if (!['mqtt:', 'mqtts:', 'ws:', 'wss:'].includes(url.protocol)) {
      log(`MQTT - Broker URL "${item}" must start with mqtt:, mqtts:, ws: or wss:`)
      continue
    }
    let out = text(item)
    if (connection.useSecurity && SECURE[url.protocol])
      out = SECURE[url.protocol] + out.slice(url.protocol.length)
    else if (SECURE[url.protocol] && !LOCAL.has(url.hostname))
      log(`MQTT - WARNING: the connection to ${url.host} is not encrypted`)
    urls.push(out)
  }
  return urls
}

// The files apply to any TLS connection; only useSecurity together with
// chainValidation off turns the verification of the broker off.
function tlsOptions(connection, urls, log) {
  const allowed = ['10', '11', '12', '13']
    .filter((v) => connection['allowTLSv' + v])
    .map((v) => (v === '10' ? 'TLSv1' : 'TLSv1.' + v[1]))
  const options = {
    minVersion: allowed[0] ?? 'TLSv1.2',
    maxVersion: allowed[allowed.length - 1] ?? 'TLSv1.3',
  }
  if (!urls.some((u) => /^(mqtts|wss):/i.test(u))) return options
  options.rejectUnauthorized = !(
    connection.useSecurity && connection.chainValidation === false
  )
  if (!options.rejectUnauthorized)
    log('MQTT - WARNING: the certificate of the broker is not verified')
  if (text(connection.cipherList)) options.ciphers = text(connection.cipherList)
  const read = (name, field) => {
    const file = text(connection[field])
    if (!file) return false
    try {
      options[name] = fs.readFileSync(file)
      return true
    } catch (err) {
      log(`MQTT - Cannot read ${field}: ${err.message}`)
      return false
    }
  }
  if (!read('pfx', 'pfxFilePath')) {
    read('key', 'privateKeyFilePath')
    read('cert', 'localCertFilePath')
  }
  read('ca', 'rootCertFilePath')
  if (connection.passphrase) options.passphrase = connection.passphrase
  return options
}

// Everything the publisher needs, or the problem that prevents it.
function publisherSettings(connection, instance, log = () => {}) {
  const enterprise = text(connection.publishTopicRoot).replace(/\/+$/, '')
  const problem = enterpriseProblem(enterprise)
  if (problem) return { problem }
  const urls = brokerUrls(connection, log)
  if (urls.length === 0) return { problem: 'no valid broker URL (endpointURLs)' }
  // The same on both redundant nodes: the broker then ends the session of the
  // one that lost the active role.
  const clientId = text(connection.clientId) || `json-scada-uns-${instance}`
  const id = normalize(clientId) || `json-scada-uns-${instance}`
  const mqtt = { clientId, ...tlsOptions(connection, urls, log) }
  if (text(connection.username)) {
    mqtt.username = text(connection.username)
    mqtt.password = connection.password ?? ''
  }
  return {
    enterprise,
    id,
    urls,
    mqtt,
    options: {
      ...parseOptions(connection.options, log),
      models: (connection.topics ?? []).map(text).filter((t) => t !== ''),
    },
  }
}

module.exports = { DEFAULTS, parseOptions, publisherSettings }
