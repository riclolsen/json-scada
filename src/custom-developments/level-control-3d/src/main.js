import * as T from 'three'
import { OrbitControls } from 'three/addons/controls/OrbitControls.js'
import { RoomEnvironment } from 'three/addons/environments/RoomEnvironment.js'
import {
  getCommandAckStatus,
  getHistoricalData,
  getRealTimeData,
  issueCommand,
  OpcStatusCodes,
} from './lib/scadaOpcApi.ts'
import {
  ackSeconds, alarms, blocked, controls as definitions, explain, format, signed, snapshot, tagNames,
  tags, turn,
} from './process.js'
import { createMaterials } from './materials.js'
import { buildPlant } from './plant.js'
import { buildStations, CANCEL, EXECUTE } from './stations.js'

const $ = (selector) => document.querySelector(selector)
const stage3d = $('#stage'),
  canvas = $('canvas')
const context = canvas.getContext('webgl2', { antialias: true })
if (!context) {
  $('main').innerHTML = '<div class="fatal">Enable WebGL 2 in this browser to open the 3D view.</div>'
  throw new Error('WebGL 2 is required')
}

// ---- scene ----
const renderer = new T.WebGLRenderer({ canvas, context, antialias: true })
renderer.toneMapping = T.ACESFilmicToneMapping
renderer.toneMappingExposure = 0.82
renderer.shadowMap.enabled = true
renderer.shadowMap.type = T.PCFShadowMap
renderer.shadowMap.autoUpdate = false // moving parts are small; draw shadows once
renderer.shadowMap.needsUpdate = true
const scene = new T.Scene()
scene.background = new T.Color(0x26313a)
scene.fog = new T.Fog(0x26313a, 14, 30)
const generator = new T.PMREMGenerator(renderer)
scene.environment = generator.fromScene(new RoomEnvironment(), 0.03).texture
scene.environmentIntensity = 0.42
generator.dispose()
const sun = new T.DirectionalLight(0xffe9cc, 2.9)
sun.position.set(-4.5, 8, 6.5)
sun.target.position.set(0.4, 0.8, 0)
sun.castShadow = true
Object.assign(sun.shadow.camera, { left: -8.5, right: 8.5, top: 6, bottom: -5.5, near: 1, far: 22 })
sun.shadow.mapSize.set(4096, 4096)
sun.shadow.normalBias = 0.02
sun.shadow.radius = 3
scene.add(sun, sun.target, new T.HemisphereLight(0xdcecff, 0x4a4a48, 0.25))

const materials = createMaterials()
const plant = buildPlant(scene, materials)
const stations = buildStations(scene, materials)
const { widgets } = stations
scene.updateMatrixWorld(true)

// ---- camera ----
const camera = new T.PerspectiveCamera(36, 1, 0.15, 60)
const orbit = new OrbitControls(camera, canvas)
Object.assign(orbit, {
  enableDamping: true, dampingFactor: 0.09, minDistance: 0.9, maxDistance: 15,
  maxPolarAngle: Math.PI * 0.495, minAzimuthAngle: -1.25, maxAzimuthAngle: 1.25, zoomToCursor: true,
})
const front = (x, y, z) => new T.Vector3(x, y, z).normalize()
function pose(name) {
  const { center, normal } = stations.pose(name)
  return [center, normal]
}
// center, direction to the camera, width and height to fit
const presets = {
  overview: [new T.Vector3(0.95, 1.75, 0), front(0.02, 0.14, 1), 10.6, 4],
  tank: [new T.Vector3(0.12, 1.9, 0), front(0.18, 0.12, 1), 2.6, 2.85],
  inlet: [new T.Vector3(-2.4, 1.6, 0), front(0.12, 0.2, 1), 2.3, 1.6],
  outlet: [new T.Vector3(1.4, 1.12, 0), front(-0.3, 0.28, 1), 2.3, 2.05],
  panel: [pose('panel')[0].add(new T.Vector3(0, 0.06, 0)), pose('panel')[1], 2.45, 2.15],
  station: [...pose('station'), 1.4, 0.8],
}
const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)')
let view = 'overview',
  flight,
  inset = 0 // height covered by the toolbar
function fly(name, instant = reducedMotion.matches) {
  view = name
  const [center, direction, width, height] = presets[name]
  const tan = Math.tan(T.MathUtils.degToRad(camera.fov / 2))
  const distance = Math.min(
    orbit.maxDistance,
    Math.max(((height / 2 / tan) * stage3d.clientHeight) / (stage3d.clientHeight - inset), width / 2 / tan / camera.aspect),
  )
  const position = center.clone().addScaledVector(direction, distance)
  for (const b of document.querySelectorAll('nav [data-view]'))
    b.classList.toggle('active', b.dataset.view === name)
  if (instant) {
    flight = undefined
    camera.position.copy(position)
    orbit.target.copy(center)
  } else
    flight = { t: 0, from: camera.position.clone(), look: orbit.target.clone(), position, center: center.clone() }
}
orbit.addEventListener('start', () => {
  flight = undefined
  view = undefined
  document.querySelector('nav .active')?.classList.remove('active')
})
function resize() {
  const { clientWidth: w, clientHeight: h } = stage3d
  if (!w || !h) return
  renderer.setPixelRatio(Math.min(devicePixelRatio, 2))
  renderer.setSize(w, h, false)
  camera.aspect = w / h
  // Center the picture in the part below the toolbar.
  inset = Math.min(h / 3, $('nav').offsetTop + $('nav').offsetHeight + 6)
  camera.setViewOffset(w, h, 0, -inset / 2, w, h)
  if (view) fly(view, true)
}

// ---- state ----
let values = {}
let pending // { id, value }
let hover
let rampTarget // prepared on the panel, sent by START RAMP
const sending = new Map() // id -> value
const results = new Map() // id -> { mode, until }
const history = { level: [], sp: [], out: [] }
const WINDOW = 10 * 60 * 1000

function current(control) {
  if (control.id === 'target') return rampTarget ?? values.sp
  return control.key ? values[control.key] : undefined
}
function describe(control, value) {
  if (control.kind === 'switch') return control.states[value] ?? '----'
  return `${format(value, control.digits)} ${control.unit}`.trim()
}

// ---- commands ----
function log(text, style = '') {
  const line = document.createElement('p')
  line.className = style
  line.textContent = text
  $('#log').append(line)
  while ($('#log').children.length > 4) $('#log').firstChild.remove()
  setTimeout(() => line.remove(), 9000)
}
function flash(id, mode) {
  results.set(id, { mode, until: performance.now() + 2200 })
}
let refusal = ''
function reject(control, reason) {
  flash(control.id, 'refused')
  if (refusal !== control.id + reason) log(`${control.label}: ${reason}`, 'bad')
  refusal = control.id + reason
  setTimeout(() => (refusal = ''), 2500)
}
let expiry
/** Prepares a command. Nothing is sent before EXECUTE. */
function stage(id, value) {
  const control = definitions[id]
  const reason = sending.has(id) ? 'The last command is still in progress' : blocked(control, values)
  if (reason) return reject(control, reason)
  if (control.key && value === values[control.key]) return cancel()
  pending = { id, value }
  clearTimeout(expiry)
  expiry = setTimeout(cancel, 60000)
  showPending()
}
function cancel() {
  clearTimeout(expiry)
  pending = undefined
  showPending()
}
function showPending() {
  $('#confirm').hidden = !pending
  if (pending) {
    const control = definitions[pending.id]
    $('#confirm strong').textContent = control.label
    $('#confirm span').textContent =
      control.id === 'ramp'
        ? `to ${describe(definitions.target, pending.value)} in ${format(values.ramptime, 0)} s`
        : control.kind === 'button'
          ? 'Send the reset?'
          : `${describe(control, values[control.key])} → ${describe(control, pending.value)}`
  }
  refresh()
}
async function execute() {
  if (!pending) return
  const { id, value } = pending
  const control = definitions[id]
  const reason = blocked(control, values)
  cancel()
  if (reason) return reject(control, reason)
  const seconds = ackSeconds(control, values)
  const what = control.kind === 'button' ? control.label : `${control.label} ${describe(control, value)}`
  sending.set(id, value)
  refresh()
  try {
    const { ok, commandHandle } = await issueCommand(control.command, value)
    if (!ok) {
      flash(id, 'refused')
      return log(`${what}: not accepted. Check your command rights.`, 'bad')
    }
    log(`${what}: sent`)
    const deadline = Date.now() + seconds * 1000
    while (Date.now() < deadline) {
      await new Promise((resolve) => setTimeout(resolve, 1000))
      const status = await getCommandAckStatus(control.command, commandHandle)
      if (status === OpcStatusCodes.Good) {
        flash(id, 'done')
        log(`${what}: done`, 'ok')
        await poll() // show the new value before the pending one goes
        return
      }
      if (status === OpcStatusCodes.Bad) {
        flash(id, 'refused')
        return log(`${what}: refused by the PLC`, 'bad')
      }
    }
    flash(id, 'refused')
    log(`${what}: no confirmation after ${Math.round(seconds)} s. Check the process.`, 'bad')
  } finally {
    sending.delete(id)
    refresh()
  }
}

function rotate(id, steps) {
  const control = definitions[id]
  if (id === 'target') {
    const base = current(control)
    if (base === undefined) return reject(control, 'No valid reading')
    rampTarget = turn(control, base, steps)
    // A prepared ramp follows the wheel.
    if (pending?.id === 'ramp') return stage('ramp', rampTarget)
    return refresh()
  }
  const base = pending?.id === id ? pending.value : current(control)
  if (base === undefined) return reject(control, 'No valid reading')
  stage(id, turn(control, base, steps))
}
function activate(id) {
  widgets.get(id).press?.()
  if (id === EXECUTE) return execute()
  if (id === CANCEL) return cancel()
  const control = definitions[id]
  if (control.kind === 'switch') {
    if (pending?.id === id) return cancel()
    stage(id, values[control.key] ? 0 : 1)
  } else if (id === 'ramp') {
    const target = current(definitions.target)
    if (target === undefined) return reject(control, 'No valid reading')
    stage(id, target)
  } else stage(id, 1)
}

// ---- pointer ----
const ray = new T.Raycaster(),
  pointer = new T.Vector2()
const hits = [...widgets.values()].map((entry) => entry.hit)
const targets = new Map([...plant.views, ...stations.views])
const solids = [...targets.keys()]
function pick(event) {
  const box = canvas.getBoundingClientRect()
  pointer.set(
    ((event.clientX - box.left) / box.width) * 2 - 1,
    1 - ((event.clientY - box.top) / box.height) * 2,
  )
  ray.setFromCamera(pointer, camera)
  const [hit] = ray.intersectObjects([...hits, ...solids], false)
  if (!hit) return {}
  const id = hit.object.userData.control
  if (!id) return { view: targets.get(hit.object) }
  const entry = widgets.get(id)
  return stations.usable(entry, camera) ? { id, entry, point: hit.point } : {}
}
const isWheel = (id) => definitions[id]?.kind === 'wheel'
function hint(id) {
  if (id === EXECUTE) return ['Execute', pending ? 'Sends the prepared command' : 'Nothing prepared']
  if (id === CANCEL) return ['Cancel', pending ? 'Drops the prepared command' : 'Nothing prepared']
  const control = definitions[id]
  const reason = blocked(control, values)
  if (reason) return [control.label, reason, true]
  if (id === 'target') return [control.label, 'Scroll or drag, then press START RAMP']
  return [
    control.label,
    control.kind === 'wheel'
      ? 'Scroll or drag to change. Shift: 10 steps'
      : control.kind === 'switch'
        ? `Click for ${control.states[values[control.key] ? 0 : 1]}`
        : 'Click to prepare',
  ]
}
function showTip(event) {
  const tip = $('#tip')
  tip.hidden = !hover || event.pointerType === 'touch'
  if (tip.hidden) return
  const [title, text, warning] = hint(hover)
  tip.innerHTML = '<b></b><span></span>'
  tip.firstChild.textContent = title
  tip.lastChild.textContent = text
  tip.lastChild.style.color = warning ? '#ffc46b' : ''
  const x = Math.min(event.clientX + 16, stage3d.clientWidth - tip.offsetWidth - 8)
  const y = Math.min(event.clientY + 18, stage3d.clientHeight - tip.offsetHeight - 8)
  tip.style.transform = `translate(${x}px, ${y}px)`
}
let press // active pointer on a control or the scene
canvas.addEventListener(
  'pointerdown',
  (event) => {
    if (!event.isPrimary || event.button !== 0) return
    const picked = pick(event)
    press = { ...picked, x: event.clientX, y: event.clientY, turned: 0, moved: false }
    orbit.enabled = !picked.id
    if (picked.id) canvas.setPointerCapture(event.pointerId)
  },
  true, // before OrbitControls
)
canvas.addEventListener('pointermove', (event) => {
  if (press) {
    const dy = press.y - event.clientY
    if (Math.hypot(event.clientX - press.x, dy) > 6) press.moved = true
    if (press.moved && isWheel(press.id)) {
      const steps = Math.trunc(dy / 7)
      if (steps !== press.turned) {
        rotate(press.id, (steps - press.turned) * (event.shiftKey ? 10 : 1))
        press.turned = steps
      }
    }
    return
  }
  const picked = pick(event)
  hover = picked.id
  canvas.style.cursor = hover ? (isWheel(hover) ? 'ns-resize' : 'pointer') : picked.view ? 'pointer' : ''
  showTip(event)
})
canvas.addEventListener('pointerup', (event) => {
  if (!press || !event.isPrimary) return
  const { id, view: target, moved, entry, point } = press
  press = undefined
  orbit.enabled = true
  if (moved) return
  if (isWheel(id)) {
    // A click above or below the middle of the wheel turns it one step.
    const local = entry.group.worldToLocal(point.clone())
    rotate(id, (local.y > -0.07 ? 1 : -1) * (event.shiftKey ? 10 : 1))
  } else if (id) activate(id)
  else if (target && target !== view) fly(target)
  showTip(event)
})
canvas.addEventListener('pointercancel', () => {
  press = undefined
  orbit.enabled = true
})
canvas.addEventListener('pointerleave', () => {
  hover = undefined
  $('#tip').hidden = true
})
let travel = 0
stage3d.addEventListener(
  'wheel',
  (event) => {
    if (event.target !== canvas) return
    const { id } = pick(event)
    if (!isWheel(id)) return
    event.preventDefault()
    event.stopPropagation() // the camera must not zoom
    // One notch is one step; touchpad deltas add up.
    const unit = event.deltaMode === 1 ? 33 : event.deltaMode === 2 ? 100 : 1
    const delta = (event.deltaY || event.deltaX) * unit
    if (Math.sign(delta) !== Math.sign(travel)) travel = 0
    travel += Math.max(-100, Math.min(100, delta))
    const steps = Math.trunc(travel / 50)
    if (!steps) return
    travel = 0
    rotate(id, -Math.sign(steps) * (event.shiftKey ? 10 : 1))
    showTip(event)
  },
  { capture: true, passive: false },
)

// ---- keyboard: one focusable proxy for each 3D control ----
const proxies = new Map()
let focused
for (const control of Object.values(definitions)) {
  const wheel = control.kind === 'wheel'
  const el = document.createElement(wheel ? 'div' : 'button')
  if (wheel) {
    el.tabIndex = 0
    el.setAttribute('role', 'spinbutton')
    el.setAttribute('aria-valuemin', control.min)
    el.setAttribute('aria-valuemax', control.max)
    el.onkeydown = (event) => {
      const steps = { ArrowUp: 1, ArrowDown: -1, PageUp: 10, PageDown: -10 }[event.key]
      if (!steps) return
      event.preventDefault()
      rotate(control.id, steps)
    }
  } else {
    el.onclick = () => {
      activate(control.id)
      if (pending) $('#execute').focus()
    }
    if (control.kind === 'switch') el.setAttribute('role', 'switch')
  }
  el.setAttribute('aria-label', control.label)
  el.onfocus = () => {
    if (!el.matches(':focus-visible')) return
    focused = control.id
    const place = ['pump', 'reset', 'demand', 'dist'].includes(control.id) ? 'station' : 'panel'
    if (view !== place) fly(place)
  }
  el.onblur = () => (focused = undefined)
  $('#keys').append(el)
  proxies.set(control.id, el)
}
document.addEventListener('keydown', (event) => {
  if (event.key === 'Escape') cancel()
  if (event.key === 'Enter' && pending && !event.repeat && event.target.tagName !== 'BUTTON') execute()
})
$('#execute').onclick = execute
$('#cancel').onclick = cancel
$('main').onclick = (event) => {
  if (event.target.dataset.view) fly(event.target.dataset.view)
}
$('#toggle').onclick = (event) => {
  $('#labels').hidden = !$('#labels').hidden
  event.target.setAttribute('aria-pressed', String(!$('#labels').hidden))
}

// ---- how it works: cutaway, signals and the live calculation ----
let explaining = false
function setExplain(on) {
  explaining = on
  plant.cutaway(on)
  $('#how').hidden = !on
  $('#explain').setAttribute('aria-pressed', String(on))
  refresh()
}
$('#explain').onclick = () => setExplain(!explaining)
function showLoop() {
  const loop = explain(values)
  const put = (selector, text) => {
    const el = $(selector)
    if (el.textContent !== text) el.textContent = text
  }
  const unit = (value, name, digits, plus) =>
    value === undefined ? '----' : `${plus ? signed(value, digits) : format(value, digits)} ${name}`
  put('#story', loop.story)
  put('#pv', unit(values.level, '%'))
  put('#error-sum', `SP ${format(values.sp)} − PV ${format(values.level)}`)
  put('#error', unit(loop.error, '%', 1, true))
  put('#pid-text',
    values.auto === 0
      ? 'MANUAL: OUT is the manual output. The integral follows it, so AUTO can return without a jump.'
      : loop.limited
        ? 'OUT is at its limit. The controller holds I back, so it does not pile up while the valve can do no more (anti-windup).'
        : `P = Kp ${format(values.kp)} × error. I adds up past error (Ti ${format(values.ti, 0)} s) until none is left.${loop.derivative ? ' D brakes fast level changes.' : ' D is off (Td 0).'}`)
  put('#i-name', loop.derivative ? 'I + D' : 'I · past error')
  put('#p', loop.p === undefined ? '----' : signed(loop.p))
  put('#i', loop.rest === undefined ? '----' : signed(loop.rest))
  put('#out', unit(values.out, '%'))
  const bar = (selector, value) => {
    const size = Math.min(50, Math.abs(value ?? 0) / 2)
    $(selector).style.width = size + '%'
    $(selector).style.left = (value < 0 ? 50 - size : 50) + '%'
  }
  bar('#p-bar', loop.p)
  bar('#i-bar', loop.rest)
  $('#out-bar').style.left = 0
  $('#out-bar').style.width = (values.out ?? 0) + '%'
  put('#act', `FV-101 ${loop.moving ?? ''}`)
  put('#position', unit(values.valve, '%'))
  put('#flow-sum', `In ${format(values.inflow)} − out ${format(values.outflow)}`)
  put('#net', unit(loop.net, 'm³/h', 1, true))
  put('#rate', loop.trend === undefined ? '----' : loop.trend === 'steady' ? 'steady' : `${{ rising: '▲', falling: '▼' }[loop.trend]} ${signed(loop.rate, 2)} %/s`)
}

// ---- equipment labels ----
const labels = [
  ['tank', plant.anchors.tank, 'tank'],
  ['lt', plant.anchors.lt, 'tank'],
  ['valve', plant.anchors.valve, 'inlet'],
  ['fi101', plant.anchors.fi101, 'inlet'],
  ['pump', plant.anchors.pump, 'outlet'],
  ['fi102', plant.anchors.fi102, 'outlet'],
  ['lic', stations.anchor, 'panel'],
].map(([id, position, target]) => {
  const el = document.createElement('button')
  el.innerHTML = '<small></small><b></b>'
  el.onclick = () => fly(target)
  $('#labels').append(el)
  return { id, position, el }
})
function updateLabels() {
  const [limit] = alarms(values)
  const loop = explain(values)
  const arrow = { rising: ' ▲', falling: ' ▼' }[loop.trend] ?? ''
  const style = (alarm) =>
    alarm.on === undefined ? '' : alarm.on ? (alarm.critical ? 'alarm' : 'warn') : 'ok'
  const known = (value) => (value === undefined ? '' : 'ok')
  const content = {
    tank: [`TK-101 level${limit.on ? ' · ' + limit.text.slice(6) : ''}`, `${format(values.level)} %${arrow}`, style(limit)],
    lt: ['LT-101 measures', `PV ${format(values.level)} %`, known(values.level)],
    valve: [`FV-101 ${loop.moving ?? 'position'}`, `${format(values.valve)} %`, known(values.valve)],
    fi101: ['FI-101 inlet', `${format(values.inflow)} m³/h`, known(values.inflow)],
    pump: [
      'P-102 pump',
      values.trip === 1 ? 'TRIPPED' : values.enable === 0 ? 'DISABLED' : (['STOPPED', 'RUNNING'][values.pump] ?? '----'),
      values.trip === 1 ? 'alarm' : values.pump === 1 ? 'ok' : '',
    ],
    fi102: ['FI-102 outlet', `${format(values.outflow)} m³/h`, known(values.outflow)],
    lic: [
      `LIC-101 · ${['MAN', 'AUTO'][values.auto] ?? 'mode ?'}${values.ramping === 1 ? ' · RAMPING' : ''}`,
      `SP ${format(values.sp)} %`,
      values.auto === 0 ? 'warn' : known(values.auto),
    ],
  }
  for (const { id, el } of labels) {
    const [title, text, mark] = content[id]
    el.firstChild.textContent = title
    const step = explaining && { lt: [1, '#5cb8ff'], lic: ['2·3', '#ffd166'], valve: [4, '#69dd92'], tank: [5, '#2ba3e6'] }[id]
    if (step) {
      const chip = document.createElement('em')
      chip.textContent = step[0]
      chip.style.setProperty('--c', step[1])
      el.firstChild.prepend(chip)
    }
    el.lastChild.textContent = text
    el.className = 'tag ' + mark + (id === 'lt' ? ' side' : '')
    el.size = undefined
  }
}
const projected = new T.Vector3()
function placeLabels() {
  if ($('#labels').hidden) return
  const { clientWidth: w, clientHeight: h } = stage3d
  for (const { id, position, el } of labels) {
    projected.copy(position).project(camera)
    const x = ((projected.x + 1) * w) / 2,
      y = ((1 - projected.y) * h) / 2
    el.hidden =
      (id === 'lt' && !explaining) || projected.z > 1 || x < 20 || x > w - 20 || y < 70 || y > h - 10 ||
      camera.position.distanceTo(position) < 1.6 || view === 'panel' || view === 'station'
    if (el.hidden) continue
    el.size ??= [el.offsetWidth, el.offsetHeight]
    const left = Math.max(4, Math.min(w - el.size[0] - 4, id === 'lt' ? x - 13 : x - el.size[0] / 2))
    el.style.transform = `translate(${left.toFixed(1)}px, ${Math.max(64, y - el.size[1] - 14).toFixed(1)}px)`
  }
}

// ---- drawing ----
/** Points as [age, value], thinned to what the trend can show. */
function trend() {
  const now = Date.now()
  return Object.fromEntries(
    Object.entries(history).map(([key, points]) => {
      const list = []
      let last
      for (const [time, value] of points) {
        const age = Math.min(1, (now - time) / WINDOW)
        if (value !== null && last && last[1] !== null && last[0] - age < 0.0016) continue
        // Values hold until the next change.
        if (value !== null && last && last[1] !== null && last[1] !== value) list.push([age, last[1]])
        list.push((last = [age, value]))
      }
      if (values[key] !== undefined && last && last[1] !== null) list.push([0, values[key]])
      return [key, list]
    }),
  )
}
function refresh() {
  plant.update(values)
  for (const [id, entry] of widgets) {
    if (id === EXECUTE || id === CANCEL) {
      entry.update(pending ? 1 : 0)
      continue
    }
    const control = definitions[id]
    const mode = pending?.id === id ? 'pending' : sending.has(id) ? 'sending' : 'live'
    const next = mode === 'pending' ? pending.value : sending.get(id)
    const value = current(control)
    if (control.kind === 'wheel') entry.update(next ?? value, id === 'target' ? 'pending' : mode)
    else if (control.kind === 'switch') entry.update(value)
    else entry.update(id === 'ramp' ? values.ramping : values.trip)
    const proxy = proxies.get(id)
    if (control.kind === 'wheel') {
      proxy.setAttribute('aria-valuenow', next ?? value ?? '')
      proxy.setAttribute('aria-valuetext', describe(control, next ?? value))
    } else if (control.kind === 'switch') proxy.setAttribute('aria-checked', String(value === 1))
    proxy.setAttribute('aria-disabled', String(!!blocked(control, values)))
  }
  updateLabels()
  if (explaining) showLoop()
}
function light(time, now) {
  for (const [id, entry] of widgets) {
    const result = results.get(id)
    if (result && result.until < now) results.delete(id)
    entry.light(
      pending?.id === id ? 'pending'
        : sending.has(id) ? 'sending'
          : results.has(id) ? result.mode
            : hover === id || focused === id ? 'hover' : '',
      time,
    )
  }
}
const timer = new T.Timer()
function frame(now) {
  timer.update(now)
  const dt = Math.min(timer.getDelta(), 0.1),
    time = timer.getElapsed()
  if (flight) {
    flight.t = Math.min(1, flight.t + dt / 0.9)
    const k = flight.t * flight.t * (3 - 2 * flight.t)
    camera.position.lerpVectors(flight.from, flight.position, k)
    orbit.target.lerpVectors(flight.look, flight.center, k)
    if (flight.t === 1) flight = undefined
  }
  orbit.update()
  // Keep the camera inside the hall.
  orbit.target.clamp(new T.Vector3(-4.5, 0.1, -1.5), new T.Vector3(5, 3.6, 2.5))
  plant.animate(dt, reducedMotion.matches ? 0 : time, values, reducedMotion.matches)
  for (const entry of widgets.values()) entry.animate(dt)
  light(time, performance.now())
  renderer.render(scene, camera)
  placeLabels()
}

// ---- data ----
let generation = 0
async function poll() {
  const mine = ++generation
  const timeout = new Promise((resolve) => setTimeout(resolve, 6000))
  const result = await Promise.race([getRealTimeData(tagNames), timeout])
  if (mine !== generation || document.hidden) return
  values = snapshot(result)
  const now = Date.now()
  for (const key of Object.keys(history)) {
    const points = history[key]
    points.push([now, values[key] ?? null])
    while (points.length && now - points[0][0] > WINDOW) points.shift()
  }
  const good = Object.keys(values).length,
    all = tagNames.length
  $('#status').textContent = good === all ? 'Live' : good ? `Partial · ${good}/${all}` : 'Data unavailable'
  $('#status').classList.toggle('live', good === all)
  if (good) $('time').textContent = new Date().toLocaleTimeString([], { hour12: false })
  if (pending && blocked(definitions[pending.id], values)) {
    log(`${definitions[pending.id].label}: cancelled, ${blocked(definitions[pending.id], values)}`, 'bad')
    cancel()
  }
  refresh()
  stations.update(values, trend())
  clearTimeout(poll.next)
  poll.next = setTimeout(poll, 1000)
}
async function loadHistory() {
  const begin = new Date(Date.now() - WINDOW)
  await Promise.all(
    Object.keys(history).map(async (key) => {
      const points = await getHistoricalData(tags[key][0], begin, null)
      const first = history[key][0]?.[0] ?? Date.now()
      history[key].unshift(
        ...points
          .filter((p) => p?.quality === 0 && Number.isFinite(p.value))
          .map((p) => [p.serverTimestamp.getTime(), p.value])
          .filter(([time]) => time < first && time >= begin.getTime())
          .sort((a, b) => a[0] - b[0]),
      )
    }),
  )
}
// A hidden tab stops polling and never shows old values when it returns.
document.addEventListener('visibilitychange', () => {
  clearTimeout(poll.next)
  if (!document.hidden) return poll()
  generation++
  values = {}
  for (const points of Object.values(history)) points.push([Date.now(), null])
  cancel()
  stations.update(values, trend())
  $('#status').textContent = 'Paused'
  $('#status').classList.remove('live')
})

new ResizeObserver(resize).observe(stage3d)
fly(presets[location.hash.slice(1)] ? location.hash.slice(1) : 'overview', true)
resize()
setExplain(innerWidth > 900)
stations.update(values, trend())
renderer.setAnimationLoop(frame)
loadHistory()
poll()
