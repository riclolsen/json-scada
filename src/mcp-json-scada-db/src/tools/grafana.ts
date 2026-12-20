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
import type { GrafanaMcpProxy } from '../jsonscada/grafana-mcp.js'

// Registers the tools of Grafana's MCP server, as listed when this server
// instance is built, under the grafana_ prefix. Calls are forwarded as they
// are; the result (content, structuredContent, isError) comes back unchanged.
export function registerGrafanaTools(server: McpServer, proxy: GrafanaMcpProxy) {
  for (const tool of proxy.tools) {
    server.registerTool(
      tool.name,
      {
        title: tool.title,
        description: tool.description,
        inputSchema: tool.inputSchema,
        annotations: tool.annotations,
      },
      async (args) => proxy.call(tool.remoteName, args as Record<string, unknown>)
    )
  }
}
