/*
 * The file transfer API of server_realtime_auth (/Invoke/auth/files/*).
 * {json:scada} - Copyright 2020-2026 - Ricardo L. Olsen
 */

const BASE = '/Invoke/auth/files/'

export async function fileApi(route, body = {}) {
  const isForm = body instanceof FormData
  const resp = await fetch(BASE + route, {
    method: 'POST',
    headers: isForm
      ? { Accept: 'application/json' }
      : { 'Content-Type': 'application/json', Accept: 'application/json' },
    body: isForm ? body : JSON.stringify(body),
  })
  const json = await resp.json().catch(() => null)
  if (!json || json.error || !resp.ok)
    throw new Error(json?.error || json?.message || 'HTTP ' + resp.status)
  return json
}

// { id }, { ids: 'a,b' } or { record: id of a part }
export const downloadUrl = (query) => BASE + 'download?' + new URLSearchParams(query)

export async function fileBytes(id) {
  const resp = await fetch(downloadUrl({ id }))
  if (!resp.ok) throw new Error((await resp.json().catch(() => null))?.error || 'HTTP ' + resp.status)
  return new Uint8Array(await resp.arrayBuffer())
}

export function saveUrl(url) {
  const a = document.createElement('a')
  a.href = url
  a.download = ''
  document.body.appendChild(a)
  a.click()
  a.remove()
}

export function formatSize(bytes) {
  if (!(bytes >= 0)) return ''
  const units = ['B', 'kB', 'MB', 'GB']
  let i = 0
  while (bytes >= 1024 && i < units.length - 1) {
    bytes /= 1024
    i++
  }
  return `${i ? bytes.toFixed(1) : bytes} ${units[i]}`
}
