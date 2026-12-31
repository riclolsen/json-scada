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

// Checks of Beckhoff ADS connections, tag addresses and statistics. Mirrors
// src/ads-go (internal/clientapp: config.go, address.go, connection.go and the
// README); keep them in step. It has no imports so `npm test` can load it.

export const ADS = 'ADS'

type Doc = Record<string, any> | null | undefined

export interface AdsProblems {
  // the driver does not run the connection, or skips the tag
  errors: string[]
  warnings: string[]
}

const MAX_SIZE = 64 * 1024

const TYPE_SIZES: Record<string, number> = {
  BOOL: 1, SINT: 1, USINT: 1, BYTE: 1,
  INT: 2, UINT: 2, WORD: 2,
  DINT: 4, UDINT: 4, DWORD: 4, REAL: 4, TIME: 4, TOD: 4, TIME_OF_DAY: 4, DATE: 4, DT: 4, DATE_AND_TIME: 4,
  LINT: 8, ULINT: 8, LWORD: 8, LREAL: 8, LTIME: 8, LTOD: 8, LTIME_OF_DAY: 8, LDATE: 8, LDT: 8, LDATE_AND_TIME: 8,
}

// Bytes of an elementary type, or null
export function adsTypeSize(type: string): number | null {
  const name = type.trim().toUpperCase()
  if (Object.hasOwn(TYPE_SIZES, name)) return TYPE_SIZES[name]
  const m = /^(W?)STRING(?:\((\d+)\))?$/.exec(name)
  if (!m) return null
  const n = m[2] === undefined ? 80 : Number(m[2])
  if (n > 1 << 20) return null
  return m[1] ? 2 * (n + 1) : n + 1
}

const text = (v: unknown) => (v === undefined || v === null ? '' : String(v).trim())

const list = (v: unknown): string[] =>
  (Array.isArray(v) ? v : text(v).split(',')).map((x) => text(x)).filter(Boolean)

const num = (v: unknown, def: number) => (text(v) === '' || !Number.isFinite(Number(v)) ? def : Number(v))

const bool = (v: unknown, def: boolean) => (typeof v === 'boolean' ? v : def)

export const isNetId = (s: string) => {
  const parts = s.split('.')
  return parts.length === 6 && parts.every((p) => /^\d{1,3}$/.test(p) && Number(p) <= 255)
}

// "host[:port]" as the driver reads it, or null
export function adsEndpoint(s: string, secure: boolean): { host: string; port: number } | null {
  const value = s.trim()
  let host = value
  let port = ''
  if (value.startsWith('[')) {
    const m = /^\[([^\]]*)\](?::(.*))?$/.exec(value)
    if (!m) return null
    host = m[1]
    port = m[2] ?? ''
  } else if (value.split(':').length === 2) [host, port] = value.split(':')
  if (port && !(/^\d+$/.test(port) && Number(port) >= 1 && Number(port) <= 65535)) return null
  host = host.trim().toLowerCase()
  return host ? { host, port: port ? Number(port) : secure ? 8016 : 48898 } : null
}

const endpoints = (conn: Doc) =>
  list(conn?.['ipAddresses'])
    .map((s) => adsEndpoint(s, conn?.['useSecurity'] === true))
    .filter((e) => e !== null)
    .map((e) => `${e.host}:${e.port}`)

// The connection settings. others are the ADS connections of every instance.
export function adsConnectionProblems(conn: Doc, others: Doc[] = []): AdsProblems {
  const errors: string[] = []
  const warnings: string[] = []
  const secure = bool(conn?.['useSecurity'], false)

  const addresses = list(conn?.['ipAddresses'])
  for (const a of addresses)
    if (!adsEndpoint(a, secure)) errors.push(`ipAddresses entry '${a}' is not host[:port]; the driver ignores it`)
  const own = endpoints(conn)
  if (!own.length) errors.push('No valid address in ipAddresses: set the AMS router of the PLC')
  for (const a of addresses) {
    const port = adsEndpoint(a, secure)?.port
    if (secure && port === 48898) warnings.push(`useSecurity is on but '${a}' uses the plain ADS port 48898 (Secure ADS is 8016)`)
    if (!secure && port === 8016) warnings.push(`useSecurity is off but '${a}' uses the Secure ADS port 8016`)
  }

  for (const key of ['amsNetId', 'localAmsNetId'])
    if (text(conn?.[key]) && !isNetId(text(conn?.[key])))
      errors.push(`${key} '${text(conn?.[key])}' is not an AMS NetID (six numbers, as 192.168.0.10.1.1)`)
  if (!text(conn?.['amsNetId'])) warnings.push('amsNetId is empty: it is asked on UDP port 48899, which must reach the PLC')
  for (const key of ['amsPort', 'localAmsPort']) {
    const v = num(conn?.[key], 1)
    if (!Number.isInteger(v) || v < 1 || v > 65535) warnings.push(`${key} ${v} is not an AMS port; the default is used`)
  }

  if (secure) {
    if (!text(conn?.['localCertFilePath']) || !text(conn?.['privateKeyFilePath']))
      errors.push('useSecurity needs localCertFilePath and privateKeyFilePath')
    if ((list(conn?.['peerCertFilesPaths']).length === 0) === (text(conn?.['rootCertFilePath']) === ''))
      errors.push('useSecurity needs peerCertFilesPaths or rootCertFilePath, one of the two')
  }

  const autoCreate = bool(conn?.['autoCreateTags'], false)
  const filtered = list(conn?.['topics']).length > 0
  if (bool(conn?.['autoCreateCommandTags'], false)) {
    if (!autoCreate) warnings.push('autoCreateCommandTags has no effect while autoCreateTags is off')
    else if (!filtered) warnings.push('autoCreateCommandTags without topics makes a command tag for almost every variable: set symbol filters')
  }
  if (autoCreate && !filtered) warnings.push('autoCreateTags without topics takes every variable of the PLC (up to 20000 tags): set symbol filters')

  if (conn?.['enabled'] !== false) {
    for (const other of others) {
      if (!other || other['enabled'] === false || other['protocolConnectionNumber'] === conn?.['protocolConnectionNumber']) continue
      const shared = endpoints(other).find((e) => own.includes(e))
      if (!shared) continue
      const who = `connection ${other['protocolConnectionNumber']} ${text(other['name'])}`
      if (other['protocolDriverInstanceNumber'] === conn?.['protocolDriverInstanceNumber'])
        errors.push(
          `${shared} is also used by ${who} of the same instance: only one of them is started. ` +
            'Use one connection per PLC and select runtimes with protocolSourceCommonAddress'
        )
      else warnings.push(`${shared} is also used by ${who}: from one host, the two break each other's session`)
    }
  }
  return { errors, warnings }
}

// Index group and offset of a direct address, null for a variable name, or an error
function directAddress(s: string): { group: number; size: number } | { error: string } | null {
  if (s.startsWith('%')) {
    const m = /^%([IMQ])(?:X(\d+)\.[0-7]|([BWDL])(\d+))$/i.exec(s)
    if (!m) return { error: `'${s}' is not a direct address such as %MW10 or %MX2.7` }
    const area = m[1].toUpperCase()
    const group = area === 'M' ? 0x4020 : area === 'I' ? 0xf020 : 0xf030
    const size = m[3] ? ({ B: 1, W: 2, D: 4, L: 8 } as Record<string, number>)[m[3].toUpperCase()] : 1
    return { group, size }
  }
  const colon = s.indexOf(':')
  if (colon < 0) return null
  const parts = [s.slice(0, colon), s.slice(colon + 1)].map((p) => p.trim().toLowerCase())
  const values = parts.map((p) => {
    const hex = /^(?:16#|0x)([0-9a-f]+)$/.exec(p)
    const v = hex ? parseInt(hex[1], 16) : /^\d+$/.test(p) ? Number(p) : NaN
    return v <= 0xffffffff ? v : NaN
  })
  if (values.some(Number.isNaN)) return { error: `'${s}' is not index group and offset, as 16#4020:100` }
  return { group: values[0], size: 0 }
}

export interface AdsAddress {
  objectAddress?: unknown
  asdu?: unknown
  commonAddress?: unknown
  command?: boolean
}

// What keeps the driver from reading or writing a tag address, or null. A
// variable name and its type can only be checked against the PLC.
export function adsAddressProblem({ objectAddress, asdu, commonAddress, command }: AdsAddress): string | null {
  const address = text(objectAddress)
  if (!address) return 'empty address (protocolSourceObjectAddress)'
  const port = text(commonAddress)
  if (port && !(Number.isInteger(Number(port)) && Number(port) >= 0 && Number(port) <= 65535))
    return `common address '${port}' is not an AMS port`
  const direct = directAddress(address)
  if (direct === null) return null
  if ('error' in direct) return direct.error
  const type = text(asdu)
  if (!type) return `direct address ${address} needs its type in protocolSourceASDU`
  const size = adsTypeSize(type)
  if (size === null) return `type '${type}' of direct address ${address} is not an elementary type`
  if (size > MAX_SIZE) return `type ${type} takes ${size} bytes, more than ${MAX_SIZE}`
  if (direct.size && direct.size !== size) return `address ${address} holds ${direct.size} bytes, type ${type} takes ${size}`
  if (command && direct.group >= 0xf000) return `${address} cannot be commanded: inputs, outputs and index groups from 0xF000 are not written`
  return null
}

// The tags of a connection, as read from realtimeData
export function adsTagProblems(conn: Doc, tags: Record<string, any>[], maxListed = 20) {
  const invalid: { tag: unknown; problem: string }[] = []
  const warnings: string[] = []
  const giInterval = Math.min(86400, Math.max(5, num(conn?.['giInterval'], 300)))
  let commands = 0
  let stale = 0
  for (const t of tags) {
    const command = t['origin'] === 'command'
    if (command) commands++
    else if (Number(t['invalidDetectTimeout']) > 0 && Number(t['invalidDetectTimeout']) <= giInterval) stale++
    const problem = adsAddressProblem({
      objectAddress: t['protocolSourceObjectAddress'],
      asdu: t['protocolSourceASDU'],
      commonAddress: t['protocolSourceCommonAddress'],
      command,
    })
    if (problem) invalid.push({ tag: t['tag'], problem })
  }
  if (commands && conn?.['commandsEnabled'] !== true)
    warnings.push(`${commands} command tags, but commandsEnabled is off: nothing is written to the PLC`)
  if (stale)
    warnings.push(
      `${stale} tags have invalidDetectTimeout not above giInterval (${giInterval} s): an unchanged value is written only at each integrity read, so they become invalid in between`
    )
  return { checked: tags.length, commandTags: commands, invalidCount: invalid.length, invalid: invalid.slice(0, maxListed), warnings }
}

// lastError of the driver and what to do about it
const HINTS: [RegExp, string][] = [
  [/connection refused/i, 'TwinCAT is not running, or TCP port 48898 (8016 with useSecurity) is closed'],
  [/add a route/i, 'add a static route on the PLC with the AMS NetID and IP address shown in the error'],
  [/is not known by the router/i, 'correct amsNetId'],
  [/no runtime at AMS port/i, 'correct protocolSourceCommonAddress of the tags, or amsPort'],
  [/sessions keep ending/i, 'another ADS program on the driver host uses the same PLC (one connection per PLC)'],
  [/types of the PLC cannot be read/i, 'structures and arrays are not read, and enumerations are numbers'],
  [/certificate is not trusted/i, 'correct peerCertFilesPaths or rootCertFilePath'],
  [/no version or cipher suite in common/i, 'set TLS 1.3 on the AMS router (StaticRoutes.xml)'],
  [/subscriptions refused/i, 'lower maxNotifications; the variables are polled meanwhile'],
  [/no more automatic tags/i, 'select variables with topics'],
]

export const adsErrorHint = (lastError: string) => HINTS.find(([re]) => re.test(lastError))?.[1] ?? null

// Findings of the connection statistics; alive tells whether the driver runs.
export function adsStatsFindings(conn: Doc, alive: boolean): string[] {
  const s = conn?.['stats']
  if (!s || conn?.['enabled'] === false) return []
  const findings: string[] = []
  if (s.lastError) {
    const hint = adsErrorHint(String(s.lastError))
    const when = s.status === 'connected' ? ' (the link is up now, so it may be old)' : ''
    findings.push(`Last error of the driver${when}: ${s.lastError}${hint ? ` -> ${hint}` : ''}`)
  }
  if (!alive) return findings
  if (s.status && s.status !== 'connected')
    findings.push(`ADS status is '${s.status}'${s.endpoint ? ` (${s.endpoint})` : ''}${s.localAmsNetId ? `; the driver's AMS NetID is ${s.localAmsNetId}, which the route on the PLC must name` : ''}`)
  for (const [port, r] of Object.entries<any>(s.runtimes ?? {}))
    if (r?.state && String(r.state).toLowerCase() !== 'run')
      findings.push(`Runtime at AMS port ${port} is '${r.state}': its tags are invalid and it takes no commands`)
  if (s.tagsRefused > 0)
    findings.push(`${s.tagsRefused} tags refused: ${(s.refusedReasons ?? []).slice(0, 5).join('; ') || 'see the driver log'}`)
  if (s.pollOverruns > 0)
    findings.push(`${s.pollOverruns} polls took longer than pollingInterval (last one ${s.pollMs} ms): raise it, or check singleRequests`)
  if (s.singleRequests === true) findings.push('One request for each variable (no grouped reads): polls take one round trip per variable')
  if (s.samplesLost > 0) findings.push(`${s.samplesLost} notifications lost: raise notificationCycle or lower the number of subscribed variables`)
  if (s.commandsFailed > 0) findings.push(`${s.commandsFailed} commands failed: see resultDescription in the recent commands`)
  return findings
}
