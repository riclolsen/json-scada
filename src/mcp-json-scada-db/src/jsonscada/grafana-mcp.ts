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

// Proxy to Grafana's MCP server (mcp-grafana, https://github.com/grafana/mcp-grafana).
// One MCP client per process, shared by every server instance the factory
// builds: it either spawns the mcp-grafana binary over stdio or connects to a
// running mcp-grafana over streamable HTTP. Its tools are re-registered on each
// server as grafana_<name> (names already starting with grafana_ are kept),
// with the original JSON Schema; mcp-grafana
// validates the arguments itself.

import fs from 'node:fs'
import path from 'node:path'
import { Client, StreamableHTTPClientTransport } from '@modelcontextprotocol/client'
import { StdioClientTransport, getDefaultEnvironment } from '@modelcontextprotocol/client/stdio'
import type { CallToolResult, Tool, ToolAnnotations } from '@modelcontextprotocol/client'
import Log from './logger.js'
import { IConfig } from './config.js'
import { grafanaTokenProvider } from './grafana-token.js'
import { srcDir } from './drivers.js'
import packageInfo from '../../package.json' with { type: 'json' }

const ENV_PREFIX = packageInfo.config.envPrefix || 'JS_MCPJSDB_'

export const GRAFANA_TOOL_PREFIX = 'grafana_'
const DEFAULT_GRAFANA_URL = 'http://127.0.0.1:3000'
// JSON-SCADA's Grafana trusts this auth proxy header from 127.0.0.1 (grafana.ini [auth.proxy])
const AUTH_PROXY_HEADER = 'X-WEBAUTH-USER'
const CALL_TIMEOUT_MS = 120_000
const RETRY_MIN_MS = 5_000
const RETRY_MAX_MS = 60_000
const TOOL_NAME = /^[A-Za-z0-9_.-]{1,120}$/

export interface GrafanaMcpConfig {
  mode: 'stdio' | 'http'
  // stdio
  command?: string
  args?: string[]
  env?: Record<string, string>
  // per-installation token, obtained before each start of the child when no
  // token or user is configured (see grafana-token.ts)
  tokenProvider?: () => Promise<string>
  // http
  url?: string
  headers?: Record<string, string>
  // what the log says about the connection (never credentials)
  describe: string
}

const env = (name: string) => (process.env[ENV_PREFIX + name] || '').trim()

// Windows: the copy in the bundled Grafana runtime (installed by build.bat and
// update_grafana_runtime.ps1), else bin\mcp-grafana.exe of older installations.
// Linux and Docker: bin/mcp-grafana.
export function defaultGrafanaMcpCommand(): string {
  const root = path.resolve(srcDir(), '..')
  if (process.platform !== 'win32') return path.join(root, 'bin', 'mcp-grafana')
  const runtimeExe = path.join(root, 'platform-windows', 'grafana-runtime', 'bin', 'mcp-grafana.exe')
  const legacyExe = path.join(root, 'bin', 'mcp-grafana.exe')
  return fs.existsSync(runtimeExe) || !fs.existsSync(legacyExe) ? runtimeExe : legacyExe
}

// Reads the JS_MCPJSDB_GRAFANA_* variables (call after the service settings
// were applied). Returns the configuration, or the reason the proxy is off.
// On by default: without a token or user, the token is created per installation.
export function grafanaMcpConfig(
  adminTools: boolean,
  jsConfig: IConfig
): { config?: GrafanaMcpConfig; reason: string } {
  if (env('GRAFANA_MCP').toLowerCase() === 'false')
    return { reason: `Grafana MCP proxy disabled (${ENV_PREFIX}GRAFANA_MCP=false)` }

  const url = env('GRAFANA_MCP_URL')
  if (url) {
    let parsed: URL
    try {
      parsed = new URL(url)
    } catch {
      return { reason: `Grafana MCP proxy disabled: ${ENV_PREFIX}GRAFANA_MCP_URL is not a valid URL` }
    }
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:')
      return { reason: `Grafana MCP proxy disabled: ${ENV_PREFIX}GRAFANA_MCP_URL must be http(s)` }
    const token = env('GRAFANA_MCP_TOKEN')
    return {
      config: {
        mode: 'http',
        url: parsed.href,
        headers: token ? { Authorization: `Bearer ${token}` } : {},
        describe: `mcp-grafana at ${parsed.origin}${parsed.pathname}`,
      },
      reason: '',
    }
  }

  const token = env('GRAFANA_TOKEN')
  const user = env('GRAFANA_USER')
  const command = env('GRAFANA_MCP_COMMAND') || defaultGrafanaMcpCommand()
  if (!fs.existsSync(command))
    return {
      reason: `Grafana MCP proxy disabled: ${command} not found (install mcp-grafana or set ${ENV_PREFIX}GRAFANA_MCP_COMMAND)`,
    }

  const grafanaUrl = env('GRAFANA_URL') || DEFAULT_GRAFANA_URL
  const writeSetting = env('GRAFANA_WRITE').toLowerCase()
  const write = writeSetting === '' ? adminTools : writeSetting === 'true'
  const childEnv: Record<string, string> = { ...getDefaultEnvironment(), GRAFANA_URL: grafanaUrl }
  if (token) childEnv['GRAFANA_SERVICE_ACCOUNT_TOKEN'] = token
  else if (user) childEnv['GRAFANA_EXTRA_HEADERS'] = JSON.stringify({ [AUTH_PROXY_HEADER]: user })
  const adminUser = env('GRAFANA_ADMIN_USER') || 'admin'
  const tokenProvider =
    token || user ? undefined : grafanaTokenProvider(jsConfig, grafanaUrl.replace(/\/+$/, ''), adminUser)
  const orgId = env('GRAFANA_ORG_ID')
  if (orgId) childEnv['GRAFANA_ORG_ID'] = orgId

  const extra = env('GRAFANA_MCP_ARGS').split(/\s+/).filter((a) => a !== '')
  const args = ['--transport', 'stdio', '--usage-stats', 'disabled']
  if (!write) args.push('--disable-write')
  args.push(...extra)
  return {
    config: {
      mode: 'stdio',
      command,
      args,
      env: childEnv,
      tokenProvider,
      describe:
        `${command} for ${grafanaUrl} as ` +
        (token
          ? 'the configured service account token'
          : user
            ? `user '${user}' (auth proxy)`
            : `this installation's service account token (created as '${adminUser}' when needed)`) +
        ', ' +
        (write ? 'write tools on' : 'read-only'),
    },
    reason: '',
  }
}

// A JSON Schema advertised as is. Arguments are only checked to be an object:
// mcp-grafana validates them against the same schema.
function passthroughSchema(json: Tool['inputSchema']) {
  const schema = { ...json, type: 'object' } as Record<string, unknown>
  return {
    '~standard': {
      version: 1 as const,
      vendor: 'json-scada-grafana-proxy',
      validate: (value: unknown) =>
        value === undefined || value === null
          ? { value: {} as Record<string, unknown> }
          : typeof value === 'object' && !Array.isArray(value)
            ? { value: value as Record<string, unknown> }
            : { issues: [{ message: 'Tool arguments must be an object' }] },
      jsonSchema: { input: () => schema, output: () => schema },
    },
  }
}

export interface ProxiedTool {
  name: string // name on this server (grafana_<name>)
  remoteName: string
  title: string
  description: string
  annotations: ToolAnnotations
  inputSchema: ReturnType<typeof passthroughSchema>
}

function toProxied(tools: Tool[]): ProxiedTool[] {
  const out: ProxiedTool[] = []
  for (const t of tools) {
    // grafana_api_request stays grafana_api_request, not grafana_grafana_api_request
    const name = t.name.startsWith(GRAFANA_TOOL_PREFIX) ? t.name : GRAFANA_TOOL_PREFIX + t.name
    if (!TOOL_NAME.test(name)) {
      Log.log(`Grafana MCP: tool '${t.name}' skipped (name not usable)`)
      continue
    }
    const annotations: ToolAnnotations = { ...(t.annotations || {}) }
    delete annotations.title
    out.push({
      name,
      remoteName: t.name,
      title: `Grafana: ${t.title || t.annotations?.title || t.name}`,
      description: `[Grafana, through mcp-grafana] ${t.description || ''}`.trim(),
      annotations,
      inputSchema: passthroughSchema(t.inputSchema),
    })
  }
  return out
}

export class GrafanaMcpProxy {
  private client: Client | null = null
  private proxied: ProxiedTool[] = []
  private retryMs = RETRY_MIN_MS
  private retryTimer: NodeJS.Timeout | null = null
  private closed = false

  constructor(private readonly cfg: GrafanaMcpConfig) {}

  get tools(): readonly ProxiedTool[] {
    return this.proxied
  }

  get connected(): boolean {
    return this.client !== null
  }

  // Starts connecting and waits up to timeoutMs for the first tool list, so a
  // server built right after startup already offers the Grafana tools.
  // Failures retry in the background.
  async start(timeoutMs: number): Promise<void> {
    Log.log(`Grafana MCP: connecting to ${this.cfg.describe}`)
    const first = this.connect()
    let timer: NodeJS.Timeout | undefined
    await Promise.race([
      first,
      new Promise<void>((resolve) => {
        timer = setTimeout(resolve, timeoutMs)
      }),
    ])
    clearTimeout(timer)
  }

  private transport(token?: string) {
    if (this.cfg.mode === 'http')
      return new StreamableHTTPClientTransport(new URL(this.cfg.url!), {
        requestInit: { headers: this.cfg.headers },
      })
    const t = new StdioClientTransport({
      command: this.cfg.command!,
      args: this.cfg.args,
      env: token ? { ...this.cfg.env, GRAFANA_SERVICE_ACCOUNT_TOKEN: token } : this.cfg.env,
      stderr: 'pipe',
    })
    // mcp-grafana logs to stderr; keep it in this process's log
    let partial = ''
    t.stderr?.on('data', (chunk: Buffer) => {
      const lines = (partial + chunk.toString('utf8')).split('\n')
      partial = lines.pop() || ''
      for (const line of lines) if (line.trim()) Log.log('mcp-grafana: ' + line.trim(), Log.levelDetailed)
    })
    return t
  }

  private async connect(): Promise<void> {
    if (this.closed) return
    const client = new Client(
      { name: packageInfo.name || 'mcp-json-scada-db', version: packageInfo.version || '0.0.0' },
      {
        listChanged: {
          tools: {
            onChanged: (error, items) => {
              if (!error && items && this.client === client) {
                this.proxied = toProxied(items)
                Log.log(`Grafana MCP: tool list changed (${this.proxied.length} tools)`)
              }
            },
          },
        },
      }
    )
    try {
      const token = this.cfg.tokenProvider ? await this.cfg.tokenProvider() : undefined
      await client.connect(this.transport(token))
      const { tools } = await client.listTools()
      if (this.closed) {
        await client.close().catch(() => {})
        return
      }
      this.proxied = toProxied(tools)
      this.client = client
      this.retryMs = RETRY_MIN_MS
      client.onclose = () => {
        if (this.client !== client) return
        this.client = null
        if (!this.closed) {
          Log.log('Grafana MCP: connection closed, reconnecting')
          this.scheduleRetry()
        }
      }
      Log.log(`Grafana MCP: connected, ${this.proxied.length} tools proxied as ${GRAFANA_TOOL_PREFIX}*`)
    } catch (e) {
      await client.close().catch(() => {})
      Log.log(`Grafana MCP: connection failed: ${(e as Error).message}; retrying in ${this.retryMs / 1000} s`)
      this.scheduleRetry()
    }
  }

  private scheduleRetry() {
    if (this.closed || this.retryTimer) return
    const delay = this.retryMs
    this.retryMs = Math.min(this.retryMs * 2, RETRY_MAX_MS)
    this.retryTimer = setTimeout(() => {
      this.retryTimer = null
      void this.connect()
    }, delay)
  }

  async call(remoteName: string, args: Record<string, unknown>): Promise<CallToolResult> {
    const client = this.client
    if (!client)
      return {
        content: [{ type: 'text', text: 'Grafana MCP server not connected (see the MCP server log); try again later.' }],
        isError: true,
      }
    try {
      return await client.callTool({ name: remoteName, arguments: args }, { timeout: CALL_TIMEOUT_MS })
    } catch (e) {
      return {
        content: [{ type: 'text', text: `Grafana MCP call failed: ${(e as Error).message}` }],
        isError: true,
      }
    }
  }

  async close(): Promise<void> {
    this.closed = true
    if (this.retryTimer) clearTimeout(this.retryTimer)
    const client = this.client
    this.client = null
    if (client) await client.close().catch(() => {})
  }
}
