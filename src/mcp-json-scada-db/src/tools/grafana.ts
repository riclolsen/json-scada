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

import type { McpServer } from '@modelcontextprotocol/server'
import type { ConnectionManager } from '../jsonscada/connection-manager.js'
import type { GrafanaMcpProxy } from '../jsonscada/grafana-mcp.js'
import { auditProperties, recordUserAction } from './user-actions.js'

// A tool changes Grafana unless it is annotated read-only; an unannotated tool
// with a read-style name (get_dashboard_by_uid, list_datasources, ...) is a read.
const READ_NAME = /^(get|list|search|query|find|fetch|generate)_/
export function isWriteTool(remoteName: string, readOnlyHint: boolean | undefined): boolean {
  if (readOnlyHint !== undefined) return !readOnlyHint
  return !READ_NAME.test(remoteName.replace(/^grafana_/, ''))
}

// Registers the tools of Grafana's MCP server, as listed when this server
// instance is built, under the grafana_ prefix. Calls are forwarded as they
// are; the result (content, structuredContent, isError) comes back unchanged.
// A successful call of a tool not marked read-only is recorded in userActions
// as grafana:<remote tool name>, with a warning appended if that fails.
export function registerGrafanaTools(server: McpServer, proxy: GrafanaMcpProxy, mgr: ConnectionManager) {
  for (const tool of proxy.tools) {
    const audited = isWriteTool(tool.remoteName, tool.annotations?.readOnlyHint)
    server.registerTool(
      tool.name,
      {
        title: tool.title,
        description: tool.description,
        inputSchema: tool.inputSchema,
        annotations: tool.annotations,
      },
      async (args) => {
        const params = args as Record<string, unknown>
        const result = await proxy.call(tool.remoteName, params)
        if (!audited || result.isError) return result
        const warning = await recordUserAction(mgr, 'grafana:' + tool.remoteName, auditProperties(params))
        return warning ? { ...result, content: [...(result.content || []), { type: 'text' as const, text: warning }] } : result
      }
    )
  }
}
