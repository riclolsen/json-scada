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

// userActions audit records for the changes this server makes itself (not
// through the AdminUI API or the realtime Web API, which record their own):
// PostgreSQL views and proxied Grafana writes. send_command keeps its own record.

import type { ConnectionManager } from '../jsonscada/connection-manager.js'
import packageInfo from '../../package.json' with { type: 'json' }
import { redactSensitive } from './util.js'

const ENV_PREFIX = packageInfo.config.envPrefix || 'JS_MCPJSDB_'
// Larger argument sets (e.g. whole dashboards) keep only their scalar fields.
const MAX_PROPERTIES_CHARS = 8192

// "MCP:<admin account>", the account the AdminUI API records MCP changes under,
// else "MCP:mcp-agent" (the send_command default).
export function mcpUsername(): string {
  return 'MCP:' + (process.env[ENV_PREFIX + 'ADMIN_USERNAME'] || 'mcp-agent')
}

// Tool arguments as audit properties: secrets masked, bulky values summarized.
export function auditProperties(args: Record<string, unknown>): Record<string, unknown> {
  const safe = redactSensitive({ ...(args || {}) }) as Record<string, unknown>
  if (JSON.stringify(safe).length <= MAX_PROPERTIES_CHARS) return safe
  const out: Record<string, unknown> = { truncated: true }
  for (const [k, v] of Object.entries(safe)) {
    if (v === null || ['string', 'number', 'boolean'].includes(typeof v))
      out[k] = typeof v === 'string' && v.length > 512 ? v.slice(0, 512) + '…' : v
    else out[k] = Array.isArray(v) ? `[${v.length} items]` : '{…}'
  }
  return out
}

// Records one completed change. Never throws: returns a warning for the tool
// result when the record could not be written (the change itself stands).
export async function recordUserAction(
  mgr: ConnectionManager,
  action: string,
  properties: Record<string, unknown>
): Promise<string> {
  try {
    if (!mgr.db) throw new Error('MongoDB is not connected')
    await mgr.getUserActionsCollection().insertOne({
      username: mcpUsername(),
      action,
      properties,
      timeTag: new Date(),
    })
    return ''
  } catch (e) {
    return `WARNING: the change was made but its audit record (userActions) could not be written: ${e instanceof Error ? e.message : String(e)}.`
  }
}
