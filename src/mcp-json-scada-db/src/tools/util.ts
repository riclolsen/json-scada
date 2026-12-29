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

// Fields never returned to the MCP client (credentials/secrets): any field,
// at any depth, whose name contains one of these (case-insensitive), e.g.
// password, adminPassword, tlsClientKeyPassword, privateKeyPassphrase, apiKey.
const SENSITIVE_PATTERN =
  /password|passwd|passphrase|secret|privatekey|apikey|accesstoken|refreshtoken|authtoken|credential/i

export const isSensitiveField = (name: string) => SENSITIVE_PATTERN.test(name)

// True when a query, projection or sort names a sensitive field: as a key
// (dotted paths included) or as a "$field" path in an expression. Used to
// refuse such queries, so a filter cannot probe a secret and a projection
// expression cannot copy it into a field the redaction would not mask.
export function referencesSensitive(v: unknown): boolean {
  if (typeof v === 'string')
    return v.startsWith('$') && v.slice(1).split('.').some(isSensitiveField)
  if (Array.isArray(v)) return v.some(referencesSensitive)
  if (v && typeof v === 'object' && Object.getPrototypeOf(v) === Object.prototype)
    return Object.entries(v).some(([k, x]) => {
      // server-side JavaScript can read any field
      if (k === '$where' || k === '$function' || k === '$accumulator') return true
      // $getField names its field without a "$"
      if (k === '$getField') {
        const f = typeof x === 'string' ? x : (x as any)?.field
        if (typeof f === 'string' && isSensitiveField(f)) return true
      }
      return k.split('.').some(isSensitiveField) || referencesSensitive(x)
    })
  return false
}

// CIM-EMS network models, bindings and study results are critical infrastructure
// information: the generic collection tools never read these collections or the
// cimArtifacts bucket. CIM-EMS data is served only by the dedicated cim_ems_*
// tools: result points (realtimeData) directly, models/bindings/runs/requests
// through the AdminUI API with the rights of the MCP admin account.
// Transferred files (catalog, requests, content) are confidential too: their
// access depends on the stations of each user.
const CONFIDENTIAL_COLLECTIONS = [
  'cimModels',
  'cimMeasurementBindings',
  'cimRuns',
  'cimContingencyLists',
  'cimStudyRequests',
  'fileRecords',
  'fileRequests',
  // readable by the administrator who asked for the preview only
  'telegrafPreviews',
  'telegrafPluginJobs',
]

export function isConfidentialCollection(name: string): boolean {
  const n = String(name || '').trim()
  return (
    CONFIDENTIAL_COLLECTIONS.includes(n) || /^(cimartifacts|transferfiles)/i.test(n)
  )
}

export const confidentialResult = (name: string) =>
  textResult(`Collection '${name}' is confidential and not available through MCP.`, true)

export function textResult(text: string, isError = false) {
  return {
    content: [{ type: 'text' as const, text }],
    ...(isError ? { isError: true } : {}),
  }
}

export const jsonResult = (data: unknown) =>
  textResult(JSON.stringify(data, null, 2))

export function errorResult(prefix: string, e: unknown) {
  const msg = e instanceof Error ? e.message : String(e)
  return textResult(`${prefix}: ${msg}`, true)
}

export const notConnectedResult = () =>
  textResult('Database not connected.', true)

// Remove credential fields from documents before returning them to the client
export function redactSensitive<T extends Record<string, any>>(doc: T): T {
  return redactValue(doc) as T
}

function redactValue(v: any): any {
  if (Array.isArray(v)) return v.map(redactValue)
  // plain objects only: BSON values (ObjectId, Date, Double...) stay as they are
  if (!v || typeof v !== 'object' || Object.getPrototypeOf(v) !== Object.prototype) return v
  const clone: Record<string, any> = {}
  for (const [k, x] of Object.entries(v))
    clone[k] = isSensitiveField(k) && x !== null && x !== undefined && x !== '' ? '*****' : redactValue(x)
  return clone
}

export function redactSensitiveArray<T extends Record<string, any>>(
  docs: T[]
): T[] {
  return docs.map(redactSensitive)
}

export function parseDateArg(
  value: string | undefined,
  argName: string
): Date | undefined {
  if (value === undefined || value === '') return undefined
  const d = new Date(value)
  if (isNaN(d.getTime()))
    throw new Error(`Invalid ${argName} date: '${value}'. Use ISO 8601 format.`)
  return d
}
