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

// Per-installation Grafana service account token for the Grafana MCP proxy,
// used when JS_MCPJSDB_GRAFANA_TOKEN is not set. The token is created through
// Grafana's auth proxy (JSON-SCADA's Grafana trusts X-WEBAUTH-USER from
// 127.0.0.1) as the Grafana admin login, on a service account with the Editor
// role, and kept in MongoDB (systemSettings { key: 'grafanaMcp' }, field
// tokenSecrets, which the MCP tools redact) so every MCP server process and
// restart reuses it. Several tokens are kept (one per Grafana instance, e.g.
// redundant nodes with their own Grafana sharing MongoDB); the first one this
// Grafana accepts is used.

import os from 'node:os'
import { MongoClient } from 'mongodb'
import Log from './logger.js'
import { IConfig } from './config.js'

const SETTINGS_KEY = 'grafanaMcp'
export const SERVICE_ACCOUNT_NAME = 'mcp-json-scada'
const SERVICE_ACCOUNT_ROLE = 'Editor'
const TOKEN_PREFIX = 'mcp-json-scada-auto-'
const MAX_STORED = 10
const HTTP_TIMEOUT_MS = 10_000

interface StoredSettings {
  key: string
  tokenSecrets?: string[]
}

class GrafanaUnavailable extends Error {}

async function grafanaFetch(url: string, init: RequestInit): Promise<Response> {
  try {
    return await fetch(url, { ...init, redirect: 'manual', signal: AbortSignal.timeout(HTTP_TIMEOUT_MS) })
  } catch (e) {
    throw new GrafanaUnavailable(`Grafana not reachable at ${new URL(url).origin}: ${(e as Error).message}`)
  }
}

// true: accepted; false: rejected (revoked, unknown here); throws when Grafana is down
async function tokenWorks(grafanaUrl: string, token: string): Promise<boolean> {
  const r = await grafanaFetch(`${grafanaUrl}/api/search?limit=1`, {
    headers: { Authorization: `Bearer ${token}`, Accept: 'application/json' },
  })
  if (r.status === 200) return true
  if (r.status === 401 || r.status === 403) return false
  throw new GrafanaUnavailable(`Grafana answered ${r.status} when checking the MCP token`)
}

async function adminCall(grafanaUrl: string, adminUser: string, method: string, path: string, body?: unknown) {
  const r = await grafanaFetch(`${grafanaUrl}${path}`, {
    method,
    headers: {
      'X-WEBAUTH-USER': adminUser,
      Accept: 'application/json',
      ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  const text = await r.text()
  if (!r.ok)
    throw new Error(
      `Grafana ${method} ${path} as '${adminUser}' (auth proxy) failed: ${r.status} ${text.slice(0, 200)}`
    )
  return text ? JSON.parse(text) : {}
}

// Creates a token on the service account (created when missing). The other
// automatic tokens of this account are deleted first: none of them is stored,
// so nothing can use them any more.
async function createToken(grafanaUrl: string, adminUser: string): Promise<string> {
  const found = await adminCall(
    grafanaUrl,
    adminUser,
    'GET',
    `/api/serviceaccounts/search?perpage=100&query=${encodeURIComponent(SERVICE_ACCOUNT_NAME)}`
  )
  let sa = (found.serviceAccounts || []).find((s: { name: string }) => s.name === SERVICE_ACCOUNT_NAME)
  if (!sa) {
    sa = await adminCall(grafanaUrl, adminUser, 'POST', '/api/serviceaccounts', {
      name: SERVICE_ACCOUNT_NAME,
      role: SERVICE_ACCOUNT_ROLE,
      isDisabled: false,
    })
    Log.log(`Grafana MCP: created service account '${SERVICE_ACCOUNT_NAME}' (${SERVICE_ACCOUNT_ROLE})`)
  }
  const tokens = await adminCall(grafanaUrl, adminUser, 'GET', `/api/serviceaccounts/${sa.id}/tokens`)
  for (const t of Array.isArray(tokens) ? tokens : [])
    if (typeof t.name === 'string' && t.name.startsWith(TOKEN_PREFIX))
      await adminCall(grafanaUrl, adminUser, 'DELETE', `/api/serviceaccounts/${sa.id}/tokens/${t.id}`)
  const created = await adminCall(grafanaUrl, adminUser, 'POST', `/api/serviceaccounts/${sa.id}/tokens`, {
    name: `${TOKEN_PREFIX}${os.hostname()}-${Date.now()}`,
  })
  if (typeof created.key !== 'string' || created.key === '') throw new Error('Grafana returned no token')
  Log.log(`Grafana MCP: created a token for service account '${SERVICE_ACCOUNT_NAME}'`)
  return created.key
}

async function withSettings<R>(cfg: IConfig, run: (c: import('mongodb').Collection<StoredSettings>) => Promise<R>) {
  const client = await MongoClient.connect(cfg.mongoConnectionString, {
    ...cfg.MongoConnectionOptions,
    serverSelectionTimeoutMS: 5000,
  })
  try {
    return await run(client.db(cfg.mongoDatabaseName).collection<StoredSettings>('systemSettings'))
  } finally {
    await client.close().catch(() => {})
  }
}

// Returns a function that yields a working token, creating and storing one
// when no stored token is accepted. It throws (to be retried) while MongoDB
// or Grafana is unreachable: a token is only created when it can be stored.
export function grafanaTokenProvider(cfg: IConfig, grafanaUrl: string, adminUser: string) {
  let current: string | null = null
  return async (): Promise<string> => {
    if (current && (await tokenWorks(grafanaUrl, current))) return current
    current = null
    const stored = await withSettings(cfg, async (c) => (await c.findOne({ key: SETTINGS_KEY }))?.tokenSecrets || [])
    for (const t of stored)
      if (typeof t === 'string' && t !== '' && (await tokenWorks(grafanaUrl, t))) return (current = t)
    const token = await createToken(grafanaUrl, adminUser)
    // newest first, capped; atomic, so concurrent servers do not drop each other's
    // token. A token this Grafana rejects may belong to another node's Grafana.
    await withSettings(cfg, (c) =>
      c.updateOne(
        { key: SETTINGS_KEY },
        { $push: { tokenSecrets: { $each: [token], $position: 0, $slice: MAX_STORED } } },
        { upsert: true }
      )
    )
    return (current = token)
  }
}
