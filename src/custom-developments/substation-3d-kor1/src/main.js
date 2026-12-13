import * as T from 'three'
import { OrbitControls } from 'three/addons/controls/OrbitControls.js'
import { getRealTimeData } from './lib/scadaOpcApi.ts'
import {
  bays,
  transformer,
  station,
  points,
  byId,
  snapshot,
  indications,
  balance,
  description,
} from './station.js'
import { buildYard } from './yard.js'

const $ = (selector) => document.querySelector(selector)
const viewport = $('#viewport'),
  canvas = $('canvas'),
  labels = $('#labels')
const scene = new T.Scene(),
  camera = new T.OrthographicCamera(-1, 1, 1, -1, 0.1, 500)
const context = canvas.getContext('webgl2', { antialias: true, alpha: true })
if (!context) {
  $('#status').textContent = 'WebGL 2 unavailable'
  viewport.textContent = 'Enable WebGL 2 to view the KOR1 substation.'
  throw new Error('WebGL 2 is required')
}
const renderer = new T.WebGLRenderer({
  canvas,
  context,
  antialias: true,
  alpha: true,
})
renderer.setPixelRatio(Math.min(devicePixelRatio, 2))
renderer.shadowMap.enabled = true
renderer.shadowMap.type = T.PCFShadowMap
renderer.shadowMap.autoUpdate = false
renderer.shadowMap.needsUpdate = true
const sun = new T.DirectionalLight(0xfff2da, 2.45)
sun.position.set(-45, 75, 32)
sun.castShadow = true
Object.assign(sun.shadow.camera, {
  left: -62,
  right: 62,
  top: 62,
  bottom: -62,
  near: 1,
  far: 180,
})
sun.shadow.mapSize.set(2048, 2048)
sun.shadow.normalBias = 0.038
scene.add(sun, new T.HemisphereLight(0xd7edff, 0x8095ba, 1.8))
const grid = new T.GridHelper(240, 60, 0x324758, 0x243645)
grid.position.y = -1.7
scene.add(grid)
const { anchors, moving } = buildYard(scene)
const controls = new OrbitControls(camera, canvas)
controls.maxPolarAngle = Math.PI * 0.48
controls.minZoom = 0.55
controls.maxZoom = 8
let view = 'yard',
  selection,
  values = new Map(),
  switches = false
const presets = {
  yard: [-5, 12, 81, 100, 98, 70],
  hv: [-18, 15, 58, 84, 83, 48],
  lv: [9, 0, 100, 47, 90, 32],
  plan: [-5, 0, 150, 0.01, 94, 85],
}
function resize() {
  const w = viewport.clientWidth,
    h = viewport.clientHeight
  if (!w || !h) return
  const [, , , , width, height] = presets[view],
    scale = Math.min(w / width, h / height)
  renderer.setSize(w, h, false)
  camera.left = -(camera.right = w / (2 * scale))
  camera.bottom = -(camera.top = h / (2 * scale))
  camera.updateProjectionMatrix()
  render()
}
function preset(key) {
  view = key
  const [z, x, y, d] = presets[key]
  camera.position.set(x, y, z + d)
  controls.target.set(0, 0, z)
  camera.zoom = 1
  document
    .querySelectorAll('[data-view]')
    .forEach((b) => b.classList.toggle('active', b.dataset.view === key))
  controls.update()
  resize()
}
function render() {
  renderer.render(scene, camera)
  const w = viewport.clientWidth,
    h = viewport.clientHeight
  const occupied = []
  const step = (9 * w * camera.zoom) / (camera.right - camera.left)
  const compact = step < 100 || w < 900 || h < 640
  labels.classList.toggle('compact', compact)
  for (const pin of pins) {
    const p = pin.position.clone().project(camera)
    const { el } = pin
    const x = ((p.x + 1) * w) / 2,
      y = ((1 - p.y) * h) / 2
    el.hidden =
      p.z > 1 ||
      p.z < -1 ||
      Math.abs(p.x) > 1 ||
      Math.abs(p.y) > 1 ||
      !pin.views.includes(view) ||
      (pin.device
        ? !switches && selection !== pin.bay
        : switches && pin.bay !== station)
    if (el.hidden || labels.hidden) continue
    const width = el.offsetWidth,
      height = el.offsetHeight
    const clamp = T.MathUtils.clamp
    const index = bays.indexOf(pin.bay)
    const spread =
      index < 0 || pin.device
        ? 0
        : (index - 3.5) * Math.max(0, width + 6 - step * 0.99)
    const dx = pin.dx * Math.min(1, w / 920)
    const left = clamp(x + dx + spread - width / 2, 4, w - width - 4)
    const top = clamp(
      y + pin.offset - (pin.offset < 0 ? height : 0),
      65,
      h - height - 6,
    )
    // Move colliding callouts vertically, keeping a leader on their world anchor.
    let t = top
    const hits = (other) =>
      left < other.r + 3 &&
      left + width > other.l - 3 &&
      t < other.b + 3 &&
      t + height > other.t - 3
    for (let i = 0; i < occupied.length * 2 + 1; i++) {
      t = top + (i % 2 ? 1 : -1) * Math.ceil(i / 2) * (height + 4)
      if (
        t >= 62 &&
        t + height < h - (w <= 800 ? 62 : 3) &&
        !occupied.some(hits)
      )
        break
      t = top
    }
    occupied.push({ l: left, r: left + width, t, b: t + height })
    el.style.left = left + 'px'
    el.style.top = t + 'px'
    const ax = x - left - width / 2,
      ay = y - t - height / 2
    el.style.setProperty('--length', Math.hypot(ax, ay) + 'px')
    el.style.setProperty('--angle', Math.atan2(ay, ax) + 'rad')
  }
}
function format(id) {
  const p = byId.get(id),
    val = values.get(id)
  if (val === undefined) return '—'
  if (p.digital) return val ? p.on : p.off
  return val.toFixed(['A', 'Pos'].includes(p.off) ? 0 : 1)
}
function state(id) {
  return ['open', 'closed'][values.get(id)] ?? 'unknown'
}
function reading(id) {
  const unit = byId.get(id).off
  return (
    '<div class="reading">' +
    format(id) +
    '<span>' +
    (unit === 'Pos' ? 'TAP' : unit) +
    '</span></div>'
  )
}
function tripped(bay) {
  return indications(bay).some(
    (p) => ['OPERATED', 'LOCKED'].includes(p.on) && values.get(p.id) === 1,
  )
}
const pins = []
function pin(
  bay,
  position,
  title,
  meters,
  views,
  offset = -15,
  style = '',
  dx = 0,
) {
  const el = document.createElement('button')
  el.className = 'pin ' + style
  el.onclick = () => inspect(bay)
  labels.append(el)
  pins.push({ bay, position, el, views, offset, title, meters, dx })
}
for (const { bay, position } of anchors) {
  const tr = bay === transformer
  pin(
    bay,
    position,
    bay.name,
    tr ? [6272, 38031] : bay.meters,
    tr ? ['yard', 'hv', 'plan'] : ['yard', 'lv', 'plan'],
    tr ? -10 : 14,
    tr ? 'hv' : 'feeder',
    tr ? -60 : 0,
  )
}
const at = (...args) => new T.Vector3(...args)
pin(
  station,
  at(-24, 10, -29),
  'KPL4 C1',
  [38023],
  ['yard', 'hv', 'plan'],
  5,
  'hv',
)
pin(station, at(27, 10, -29), 'KIN1', [], ['yard', 'hv', 'plan'], 5, 'line hv')
pin(station, at(-33, 5.6, 0), 'P · Main', [38035], ['yard', 'lv', 'plan'])
pin(
  station,
  at(-37, 5.6, 18),
  'T · Transfer',
  [],
  ['yard', 'lv', 'plan'],
  -14,
  'line',
)
pin(station, at(37, 4, 2), 'FU-2 · Aux', [38026], ['yard', 'lv', 'plan'])
pin(
  transformer,
  at(-1.35, 6, -17),
  '230 kV',
  [38024, 38025, 38022],
  ['hv', 'yard'],
  24,
  'hv',
  -215,
)
pin(
  transformer,
  at(1.35, 4, -6),
  '23 kV',
  [38033, 38034, 38032],
  ['hv', 'yard'],
  -24,
  '',
  160,
)
for (const [id, { position }] of moving) {
  const bay = [transformer, ...bays].find((b) => b.devices.includes(id))
  pin(
    bay,
    position,
    description(byId.get(id)).split(' ').pop(),
    [],
    bay === transformer ? ['yard', 'hv', 'plan'] : ['yard', 'lv', 'plan'],
    -2,
    'line switch',
    29,
  )
  pins.at(-1).device = id
}
function inspect(bay) {
  selection = bay
  $('aside').hidden = !bay
  if (bay) $('.heading strong').textContent = bay.name
  update()
}
function row(label, value, style = '', title = '') {
  return (
    '<div class="row" title="' +
    title +
    '">' +
    label +
    '<b class="' +
    style +
    '">' +
    value +
    '</b></div>'
  )
}
let lastDetail
function details(bay) {
  let html = '<h2>Measurements</h2>'
  for (const id of bay.meters) {
    const p = byId.get(id)
    const label =
      {
        38023: '230 kV line',
        38035: '23 kV bus P',
        38026: 'Auxiliary',
        38031: 'Tap position',
        6272: 'Apparent power',
      }[id] ??
      (bay === transformer
        ? p.tag[8] === '2'
          ? '230 kV · '
          : '23 kV · '
        : '') +
        { MW: 'Active power', MVAr: 'Reactive power', A: 'Current' }[p.off]
    html += row(label, format(id) + ' ' + p.off, '', p.tag)
  }
  if (bay === station) {
    const diff = balance(values)
    html += row(
      'Balance',
      Number.isFinite(diff) ? diff.toFixed(1) + ' MW' : '—',
      diff >= 3 ? 'alarm' : '',
    )
    html += '<h2>Equipment</h2>'
    for (const b of [transformer, ...bays])
      html += row(
        '<button data-bay="' + b.name + '">' + b.name + ' ↗</button>',
        format(b.breaker),
        state(b.breaker),
      )
  } else {
    html += '<h2>Switchgear</h2>'
    for (const id of bay.devices) {
      const p = byId.get(id)
      html += row(description(p), format(id), state(id), p.tag)
    }
    html += '<h2>Control & protection</h2>'
    for (const p of indications(bay)) {
      const value = format(p.id)
      html += row(
        description(p),
        value,
        ['OPERATED', 'LOCKED'].includes(value) ? 'alarm' : '',
        p.tag,
      )
    }
  }
  const detail = $('#detail')
  if (lastDetail !== html) {
    detail.innerHTML = html
    lastDetail = html
  }
}
function update() {
  for (const [id, { apply }] of moving) apply(values.get(id))
  for (const { bay, el, title, meters, device } of pins) {
    const id = device ?? bay.breaker,
      show = device || (id && title === bay.name)
    const status = show
      ? '<span class="state ' +
        state(id) +
        '">' +
        (values.has(id) ? format(id) : '?') +
        '</span>'
      : ''
    el.innerHTML =
      '<div class="card"><div class="title">' +
      title +
      status +
      '</div>' +
      meters.map(reading).join('') +
      '</div>'
    el.classList.toggle('selected', selection === bay)
    el.classList.toggle('warn', !device && !!id && tripped(bay))
    el.title = device
      ? description(byId.get(device)) + ' · ' + format(device)
      : bay.name + ' details'
  }
  if (selection) details(selection)
  render()
}
$('#detail').onclick = (e) => {
  if (e.target.dataset.bay)
    inspect([transformer, ...bays].find((b) => b.name === e.target.dataset.bay))
}
$('.heading button').onclick = () => inspect(null)
$('#inspect').onclick = () => inspect(station)
document.onkeydown = (e) => {
  if (e.key === 'Escape') inspect(null)
}
$('nav').onclick = (e) => {
  if (e.target.dataset.view) preset(e.target.dataset.view)
}
$('#toggle').onclick = (e) => {
  labels.hidden = !labels.hidden
  e.target.setAttribute('aria-pressed', String(!labels.hidden))
  render()
}
$('#switches').onclick = (e) => {
  switches = !switches
  labels.hidden = false
  $('#toggle').setAttribute('aria-pressed', 'true')
  e.target.setAttribute('aria-pressed', String(switches))
  render()
}
$('#reset').onclick = () => preset(view)
function zoom(factor) {
  camera.zoom = T.MathUtils.clamp(camera.zoom * factor, 0.55, 8)
  camera.updateProjectionMatrix()
  render()
}
$('#plus').onclick = () => zoom(1.25)
$('#minus').onclick = () => zoom(0.8)
controls.addEventListener('change', render)
new ResizeObserver(resize).observe(viewport)
preset('yard')
update()

// A suspended tab must not redisplay pre-suspension telemetry on resume.
document.addEventListener('visibilitychange', () => {
  if (document.hidden) {
    values.clear()
    $('#status').textContent = 'Paused'
    $('#status').classList.remove('live')
    $('time').textContent = ''
    update()
  } else poll()
})
let generation = 0
async function poll() {
  const current = ++generation
  let timer
  const timeout = new Promise((resolve) => {
    timer = setTimeout(() => resolve([]), 6000)
  })
  const started = Date.now()
  const result = await Promise.race([
    getRealTimeData(points.map((p) => p.tag)),
    timeout,
  ])
  clearTimeout(timer)
  if (current !== generation || document.hidden) return
  values = Date.now() - started > 6000 ? new Map() : snapshot(result)
  const status = $('#status')
  status.textContent =
    values.size === points.length
      ? 'Live'
      : values.size
        ? 'Partial · ' + values.size + '/' + points.length
        : 'Data unavailable'
  status.classList.toggle('live', values.size === points.length)
  $('time').textContent = values.size
    ? new Date().toLocaleTimeString([], { hour12: false })
    : ''
  update()
  setTimeout(() => {
    if (current === generation && !document.hidden) poll()
  }, 2000)
}
poll()
