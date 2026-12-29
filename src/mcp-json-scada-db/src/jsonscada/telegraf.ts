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

// State of the TELEGRAF driver as its documents show it. The driver applies its
// own configuration: configSavedRevision of the instance counts the saves,
// configRequestedRevision is the one asked to run, and
// stats.configAppliedRevision of a connection the one in force. Keep in step
// with server_realtime_auth app/services/telegraf/revisions.js.

export const TELEGRAF = 'TELEGRAF'

type Doc = Record<string, any> | null | undefined

const revision = (v: unknown) => Number(v) || 0

export function telegrafOptions(conn: Doc): Record<string, any> {
  try {
    const o = typeof conn?.['options'] === 'string' ? JSON.parse(conn['options']) : conn?.['options']
    return o && typeof o === 'object' && !Array.isArray(o) ? o : {}
  } catch {
    return {}
  }
}

export function telegrafRevisions(instance: Doc) {
  const saved = revision(instance?.['configSavedRevision'])
  const requested = revision(instance?.['configRequestedRevision'])
  return { saved, requested, unrequestedChanges: saved > requested }
}

// True when the connection answered the requested configuration, with or
// without an error.
export function telegrafSettled(instance: Doc, conn: Doc): boolean {
  return revision(conn?.['stats']?.configAppliedRevision) >= telegrafRevisions(instance).requested
}

// Findings about one connection; alive tells whether its driver runs.
export function telegrafFindings(instance: Doc, conn: Doc, alive: boolean): string[] {
  const findings: string[] = []
  const stats = conn?.['stats']
  if (instance && telegrafRevisions(instance).unrequestedChanges)
    findings.push(
      'Saved changes of this driver instance are not requested yet: they are applied a few seconds after a save when automatic restart on connection change is on, else with telegraf_apply_configuration'
    )
  if (conn?.['enabled'] === false) return findings
  if (stats?.configError) findings.push(`Configuration not applied: ${stats.configError}`)
  else if (instance && alive && !telegrafSettled(instance, conn))
    findings.push('The requested configuration is not in force yet: in progress, or see the driver log')
  if (stats?.lastError && stats.lastError !== stats.configError) findings.push(`Last error of the driver: ${stats.lastError}`)
  const mode = telegrafOptions(conn)['mode']
  if (mode === 'external' && !(conn?.['username'] && conn?.['password']))
    findings.push('The route of this external connection stays closed while its username or password is empty')
  if (mode !== 'output' && conn?.['autoCreateTags'] !== true)
    findings.push('autoCreateTags is off: only fields that already have a point are stored')
  return findings
}

// The catalog without its long field lists, or one input in full.
export function telegrafInputs(profiles: Record<string, any>[], plugin?: string) {
  if (plugin) return profiles.find((p) => p['plugin'] === plugin)
  return profiles.map(({ fields, defaultFields, ...p }) => ({
    ...p,
    defaultFields: (defaultFields ?? []).slice(0, 10),
    defaultFieldCount: defaultFields?.length ?? 0,
    fieldCount: Object.keys(fields ?? {}).length,
  }))
}
