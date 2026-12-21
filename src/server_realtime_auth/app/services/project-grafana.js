'use strict'

// Same loopback auth proxy as the Grafana integration. Never take the URL or
// the identity from an archive. Only server-configured remote URLs use a token.
async function api(path, method = 'GET', body) {
  const token = process.env.JS_MCPJSDB_GRAFANA_TOKEN
  const base = token && process.env.JS_MCPJSDB_GRAFANA_URL || 'http://127.0.0.1:3000'
  const auth = token ? { Authorization: 'Bearer ' + token } :
    { 'X-WEBAUTH-USER': process.env.JS_MCPJSDB_GRAFANA_ADMIN_USER || 'admin' }
  const response = await fetch(base.replace(/\/$/, '') + '/api/' + path, {
    method, redirect: 'error', signal: AbortSignal.timeout(15000),
    headers: { ...auth, 'Content-Type': 'application/json', 'X-Disable-Provenance': 'true' },
    body: body && JSON.stringify(body),
  })
  if (!response.ok) throw new Error(`Grafana ${method} ${path} failed (${response.status})`)
  return response.json()
}

const RULES = 'v1/provisioning/alert-rules'
function uid(value) {
  if (typeof value !== 'string' || !/^[a-zA-Z0-9_-]+$/.test(value))
    throw new Error('Invalid Grafana UID')
  return value
}

async function exportGrafana() {
  const folders = []
  const dashboards = []
  for (let page = 1; ; page++) {
    const hits = await api('search?limit=500&page=' + page)
    for (const hit of hits) {
      if (hit.type === 'dash-folder') {
        folders.push({ uid: uid(hit.uid), title: hit.title, parentUid: hit.folderUid })
      } else if (hit.type === 'dash-db') {
        const { dashboard, meta } = await api('dashboards/uid/' + uid(hit.uid))
        dashboards.push({ folderUid: meta.folderUid, dashboard })
      }
    }
    if (hits.length < 500) break
  }
  const datasources = (await api('datasources')).map(source => {
    const { uid, name, type, access, url, user, database, basicAuth, basicAuthUser,
      isDefault, jsonData, withCredentials } = source
    return { uid, name, type, access, url, user, database, basicAuth, basicAuthUser,
      isDefault, jsonData, withCredentials }
  })
  return { folders, dashboards, datasources, rules: await api(RULES) }
}

async function prepareGrafana({ folders, dashboards, datasources, rules }) {
  for (const list of [folders, dashboards, datasources, rules])
    if (!Array.isArray(list)) throw new Error('Invalid Grafana project data')
  if (!folders.length && !dashboards.length && !datasources.length && !rules.length)
    return async () => {}
  const existing = await api('datasources')
  const existingRules = rules.length ? await api(RULES) : []
  const order = []
  const pending = new Map(folders.map(f => [uid(f.uid), f]))
  while (pending.size) {
    const next = [...pending.values()].find(f => !pending.has(f.parentUid))
    if (!next) throw new Error('Circular Grafana folder hierarchy')
    order.push(next)
    pending.delete(next.uid)
  }
  for (const d of dashboards) uid(d.dashboard.uid)
  for (const r of rules) uid(r.uid)
  for (const s of datasources) uid(s.uid)
  return async () => {
    // Preserve destination credentials and endpoints for provisioned sources.
    for (const source of datasources) {
      if (!existing.some(s => s.uid === source.uid))
        await api('datasources', 'POST', source)
    }
    for (const { uid, title, parentUid } of order) {
      const hits = await api('search?type=dash-folder&dashboardUIDs=' + uid)
      if (!hits.some(f => f.uid === uid))
        await api('folders', 'POST', { uid, title, parentUid })
    }
    for (const { dashboard, folderUid } of dashboards)
      await api('dashboards/db', 'POST', {
        dashboard: { ...dashboard, id: null, version: 0 }, folderUid, overwrite: true,
      })
    for (const { id, orgID, updated, provenance, ...rule } of rules) {
      if (existingRules.some(r => r.uid === rule.uid)) await api(RULES + '/' + rule.uid, 'PUT', rule)
      else await api(RULES, 'POST', rule)
    }
  }
}

module.exports = { exportGrafana, prepareGrafana }
