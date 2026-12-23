'use strict'

const fs = require('node:fs/promises')
const path = require('node:path')
const crypto = require('node:crypto')

const ignored = /^(?:\.|node_modules$|coverage$|AGENTS\.md$|.*\.(?:pem|key|pfx|p12|php\d*|phar|exe|bat|cmd|sh|ps1|dll|so|log)$)/i
const display = /\.(?:svgz?|m?js|css|json|xml|csv|html?|png|jpe?g|gif|ico|webp|avif|bmp|woff2?|ttf|otf|eot|mp[34]|wav|ogg|webm|wasm|bin|gltf|glb|txt|pdf)$/i
const plc = /^(?:project\.json|.+\.(?:st|iec|fbd|ld|sfc))$/i

function validPart(part) {
  return typeof part === 'string' && part && !ignored.test(part) && !/[<>:"\\|?*\x00-\x1f/]|[. ]$/.test(part) &&
    !/^(?:con|prn|aux|nul|com\d|lpt\d)(?:\.|$)/i.test(part)
}

function roots(root) {
  const conf = process.env.JS_CONFIG_FILE ? path.dirname(path.resolve(process.env.JS_CONFIG_FILE)) : path.join(root, 'conf')
  return {
    displays: path.join(root, 'svg'),
    apps: path.join(root, 'src', 'custom-developments'),
    plc: path.join(conf, 'iec61131'),
  }
}

function allowed(kind, parts) {
  if (!parts.every(validPart)) return false
  if (kind === 'apps') return parts.length >= 2
  if (kind === 'plc') return parts.length === 2 && plc.test(parts[1])
  return kind === 'displays' && display.test(parts.at(-1)) &&
    !(parts.length === 1 && (parts[0].endsWith('.svg') || parts[0] === 'screen_list.js'))
}

async function exportFiles(zip, root, connections) {
  const dirs = roots(root)
  async function visit(kind, dir, parts = []) {
    for (const entry of await fs.readdir(dir, { withFileTypes: true })) {
      if (!validPart(entry.name)) continue
      const next = [...parts, entry.name]
      const file = path.join(dir, entry.name)
      if (entry.isDirectory() && kind !== 'plc') await visit(kind, file, next)
      else if (entry.isFile() && allowed(kind, next))
        zip.addFile('project/' + [kind, ...next].join('/'), await fs.readFile(file))
    }
  }
  for (const kind of ['displays', 'apps']) {
    const stat = await fs.lstat(dirs[kind]).catch(missing)
    if (stat && !stat.isDirectory()) throw new Error('Invalid project directory: ' + dirs[kind])
    if (stat) await visit(kind, dirs[kind])
  }

  // Configured absolute paths are not portable. Restore file projects below
  // the destination configuration directory, never to paths from the ZIP.
  const sources = new Map()
  for (const c of connections) {
    if (c.protocolDriver !== 'IEC61131' || c.projectSource !== 'file') continue
    if (!validPart(c.projectName)) throw new Error('Invalid file PLC project name')
    const dir = c.projectDir ? path.resolve(path.dirname(dirs.plc), c.projectDir) : path.join(dirs.plc, c.projectName)
    const previous = sources.get(c.projectName)
    if (previous && previous !== dir) throw new Error('Conflicting file PLC projects: ' + c.projectName)
    if (!previous) {
      if (!(await fs.lstat(dir)).isDirectory()) throw new Error('Invalid PLC directory')
      await visit('plc', dir, [c.projectName])
      sources.set(c.projectName, dir)
    }
    c.projectDir = 'iec61131/' + c.projectName
  }
  // Include stored projects without a current protocol connection too.
  if ((await fs.lstat(dirs.plc).catch(missing))?.isDirectory()) {
    for (const item of await fs.readdir(dirs.plc, { withFileTypes: true })) {
      if (!item.isDirectory() || !validPart(item.name) || sources.has(item.name)) continue
      const dir = path.join(dirs.plc, item.name)
      if ((await fs.lstat(path.join(dir, 'project.json')).catch(missing))?.isFile())
        await visit('plc', dir, [item.name])
    }
  }
  if (sources.size)
    zip.updateFile('protocolConnections.json', Buffer.from(connections.map(c => JSON.stringify(c)).join('\n') + '\n'))
}

function missing(err) {
  if (err.code !== 'ENOENT') throw err
  return null
}

// Refuse links in the destination tree. Replace regular files by rename so a
// pre-existing hard link cannot redirect a write, or expose half a source file.
async function target(dir, parts, create) {
  let current = dir
  for (const part of ['', ...parts.slice(0, -1)]) {
    current = path.join(current, part)
    const stat = await fs.lstat(current).catch(missing)
    if (stat && !stat.isDirectory()) throw new Error('Invalid project directory: ' + current)
    if (!stat && create) await fs.mkdir(current)
  }
  const file = path.join(current, parts.at(-1))
  const stat = await fs.lstat(file).catch(missing)
  if (stat && !stat.isFile()) throw new Error('Invalid project file: ' + file)
  return file
}

async function prepareFiles(zip, root, connections) {
  const dirs = roots(root)
  const files = []
  const projects = new Set(zip.getEntries()
    .map(entry => /^project\/plc\/([^/]+)\/project\.json$/.exec(entry.entryName)?.[1])
    .filter(Boolean))
  for (const c of connections) {
    if (c.protocolDriver !== 'IEC61131' || c.projectSource !== 'file') continue
    const name = c.projectName
    if (!validPart(name) || c.projectDir !== 'iec61131/' + name || !zip.getEntry('project/plc/' + name + '/project.json'))
      throw new Error('Missing or invalid PLC project: ' + name)
  }
  for (const name of projects) {
    const manifest = JSON.parse(zip.readAsText('project/plc/' + name + '/project.json'))
    for (const source of manifest.sources || []) {
      if (!validPart(source.name) || !zip.getEntry('project/plc/' + name + '/' + source.name))
        throw new Error('Missing PLC source in ' + name)
    }
  }
  for (const entry of zip.getEntries()) {
    const [prefix, kind, ...parts] = entry.entryName.split('/')
    if (prefix !== 'project' || !Object.hasOwn(dirs, kind) || entry.isDirectory) continue
    if (!allowed(kind, parts) || (kind === 'plc' && !projects.has(parts[0])))
      throw new Error('Invalid project asset: ' + entry.entryName)
    await target(dirs[kind], parts, false)
    files.push({ dir: dirs[kind], parts, entry })
  }
  return async () => {
    for (const { dir, parts, entry } of files) {
      const file = await target(dir, parts, true)
      const temp = path.join(path.dirname(file), '.' + crypto.randomUUID())
      try {
        await fs.writeFile(temp, entry.getData(), { flag: 'wx' })
        await fs.rename(temp, file)
      } finally {
        await fs.rm(temp, { force: true })
      }
    }
  }
}

module.exports = { exportFiles, prepareFiles }
