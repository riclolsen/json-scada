import * as T from 'three'
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js'
import { lcd, plate, screen } from './materials.js'
import { alarms, controls, format, limits } from './process.js'

export const EXECUTE = 'execute',
  CANCEL = 'cancel'
const HALO = { hover: 0x9fd4ff, pending: 0xffa51f, sending: 0x3fa9ff, refused: 0xff3b2f, done: 0x33d17a }

/** LIC-101 cabinet and the P-102/FI-102 local station, with working controls. */
export function buildStations(scene, m) {
  const widgets = new Map()
  const views = []
  function mesh(geometry, material, x, y, z, parent) {
    const object = new T.Mesh(geometry, material)
    object.position.set(x, y, z)
    object.castShadow = object.receiveShadow = true
    parent.add(object)
    return object
  }
  const box = (mat, x, y, z, w, h, d, parent, round = 0) =>
    mesh(round ? new RoundedBoxGeometry(w, h, d, 3, round) : new T.BoxGeometry(w, h, d), mat, x, y, z, parent)
  // A cylinder whose axis points out of the panel.
  function knob(mat, x, y, z, r, d, parent, r2 = r) {
    const object = mesh(new T.CylinderGeometry(r2, r, d, 40), mat, x, y, z, parent)
    object.rotation.x = Math.PI / 2
    return object
  }
  function label(text, x, y, w, h, parent, options) {
    const object = plate(text, w, h, options)
    object.position.set(x, y, 0.005)
    parent.add(object)
  }

  /** Base of every control: halo light, hit area and registration. */
  function widget(face, id, x, y, w, h) {
    const group = new T.Group()
    group.position.set(x, y, 0.004) // clear of the panel surface
    face.add(group)
    const halo = new T.Mesh(
      new T.PlaneGeometry(w + 0.02, h + 0.02),
      new T.MeshBasicMaterial({ transparent: true, opacity: 0, depthWrite: false, toneMapped: false }),
    )
    halo.position.z = 0.0012
    const base = plate(' ', w, h, { background: '#a7ada9' })
    base.position.z = 0.002
    base.receiveShadow = true
    const hit = new T.Mesh(new T.BoxGeometry(w, h, 0.09), new T.MeshBasicMaterial({ visible: false }))
    hit.position.z = 0.045
    hit.userData.control = id
    group.add(halo, base, hit)
    const entry = {
      id, group, hit, halo,
      update() {},
      animate() {},
      light(mode, time) {
        const color = HALO[mode]
        halo.material.opacity = !color
          ? 0
          : mode === 'pending' || mode === 'sending'
            ? 0.65 + 0.35 * Math.sin(time * 7)
            : 0.95
        if (color) halo.material.color.setHex(color)
      },
    }
    widgets.set(id, entry)
    return entry
  }

  // Knurled drum with a grip pattern that makes the rotation visible.
  const drumGeometry = new T.CylinderGeometry(0.056, 0.056, 0.062, 48)
  const ribGeometry = new T.BoxGeometry(0.005, 0.06, 0.007)
  function wheel(face, id, x, y) {
    const control = controls[id]
    const entry = widget(face, id, x, y, 0.31, 0.36)
    const { group } = entry
    label(control.plate, 0, 0.152, 0.29, 0.04, group, { background: '#20272c', color: '#f2f4f1', size: 0.72 })
    box(m.black, 0, 0.082, 0.008, 0.29, 0.092, 0.016, group, 0.005)
    const display = lcd(0.272, 0.076)
    display.position.set(0, 0.082, 0.0175)
    group.add(display)
    box(m.black, 0, -0.07, 0.004, 0.09, 0.15, 0.008, group, 0.003)
    const drum = new T.Group()
    drum.position.set(0, -0.07, 0.006)
    group.add(drum)
    mesh(drumGeometry, m.rubber, 0, 0, 0, drum).rotation.z = Math.PI / 2
    const ribs = new T.InstancedMesh(ribGeometry, m.galvanized, 20)
    const pose = new T.Object3D()
    for (let i = 0; i < 20; i++) {
      const a = (i / 20) * Math.PI * 2
      pose.position.set(0, Math.sin(a) * 0.057, Math.cos(a) * 0.057)
      pose.rotation.set(-a, 0, Math.PI / 2, 'XYZ')
      pose.updateMatrix()
      ribs.setMatrixAt(i, pose.matrix)
      ribs.setColorAt(i, new T.Color(i % 5 ? 0x8d979e : 0xffb52b))
    }
    drum.add(ribs)
    label('▲\nMORE', -0.098, -0.035, 0.07, 0.06, group, { background: '', size: 0.7 })
    label('LESS\n▼', -0.098, -0.108, 0.07, 0.06, group, { background: '', size: 0.7 })
    label(`${control.step}\nper click`, 0.098, -0.07, 0.08, 0.05, group, { background: '', size: 0.72 })
    let target = 0
    entry.update = (value, mode) => {
      display.show(format(value, control.digits), control.unit, value === undefined ? 'bad' : mode)
      if (value !== undefined) target = (-value / control.step) * ((Math.PI * 2) / 20)
    }
    entry.animate = (dt) => {
      const gap = target - drum.rotation.x
      // Jump over whole turns after a large change.
      if (Math.abs(gap) > 8) drum.rotation.x = target - Math.sign(gap) * 8
      drum.rotation.x += (target - drum.rotation.x) * (1 - Math.exp(-dt * 12))
    }
    return entry
  }

  function selector(face, id, x, y) {
    const control = controls[id]
    const entry = widget(face, id, x, y, 0.31, 0.36)
    const { group } = entry
    label({ mode: 'LIC-101 MODE', pump: 'PUMP P-102' }[id], 0, 0.152, 0.29, 0.04, group, { background: '#20272c', color: '#f2f4f1', size: 0.72 })
    label(control.states[0], -0.079, 0.088, 0.135, 0.045, group, { background: '', size: 0.76 })
    label(control.states[1], 0.079, 0.088, 0.135, 0.045, group, { background: '', size: 0.76 })
    knob(m.chrome, 0, -0.045, 0.01, 0.085, 0.02, group, 0.078)
    knob(m.black, 0, -0.045, 0.026, 0.066, 0.02, group, 0.062)
    const handle = new T.Group()
    handle.position.set(0, -0.045, 0.05)
    group.add(handle)
    box(m.black, 0, 0, 0, 0.034, 0.128, 0.034, handle, 0.008)
    box(m.white, 0, 0.04, 0.0165, 0.007, 0.04, 0.004, handle)
    let target = 0
    entry.update = (value) => {
      target = value === undefined ? 0 : value ? -0.7 : 0.7
    }
    entry.animate = (dt) => {
      handle.rotation.z += (target - handle.rotation.z) * (1 - Math.exp(-dt * 11))
    }
  }

  function toggle(face, id, x, y) {
    const control = controls[id]
    const entry = widget(face, id, x, y, 0.2, 0.36)
    const { group } = entry
    label('DISTURBANCE', 0, 0.152, 0.185, 0.04, group, { background: '#20272c', color: '#f2f4f1', size: 0.72 })
    label(control.states[1], 0, 0.092, 0.1, 0.045, group, { background: '', size: 0.76 })
    label(control.states[0], 0, -0.145, 0.1, 0.045, group, { background: '', size: 0.76 })
    knob(m.chrome, 0, -0.025, 0.008, 0.042, 0.016, group, 0.038)
    const lever = new T.Group()
    lever.position.set(0, -0.025, 0.012)
    group.add(lever)
    knob(m.chrome, 0, 0, 0.04, 0.009, 0.08, lever, 0.014)
    mesh(new T.SphereGeometry(0.018, 20, 14), m.chrome, 0, 0, 0.082, lever)
    let target = 0
    entry.update = (value) => {
      target = value === undefined ? 0 : value ? -0.5 : 0.5
    }
    entry.animate = (dt) => {
      lever.rotation.x += (target - lever.rotation.x) * (1 - Math.exp(-dt * 16))
    }
  }

  function button(face, id, text, color, x, y, w = 0.31, h = 0.36) {
    const entry = widget(face, id, x, y, w, h)
    const { group } = entry
    const small = h < 0.3
    label(text, 0, h / 2 - (small ? 0.026 : 0.032), w - 0.02, small ? 0.036 : 0.046, group, { background: '#20272c', color: '#f2f4f1', size: 0.72 })
    const cy = small ? -0.02 : -0.03
    const r = small ? 0.052 : 0.072
    knob(m.chrome, 0, cy, 0.01, r + 0.014, 0.02, group, r + 0.008)
    const material = new T.MeshStandardMaterial({ color, emissive: color, emissiveIntensity: 0, roughness: 0.35 })
    const cap = knob(material, 0, cy, 0.03, r, 0.03, group, r * 0.93)
    let lit = 0,
      press = 0
    entry.update = (value) => (lit = value ?? 0)
    entry.press = () => (press = 1)
    entry.animate = (dt) => {
      press = Math.max(0, press - dt * 4)
      cap.position.z = 0.03 - 0.012 * press
      material.emissiveIntensity += (lit * 0.9 - material.emissiveIntensity) * (1 - Math.exp(-dt * 10))
    }
  }

  // ---- LIC-101 cabinet ----
  const cabinet = new T.Group()
  cabinet.position.set(4.4, 0, 0.35)
  cabinet.rotation.y = -0.16
  scene.add(cabinet)
  const W = 2.34
  box(m.black, 0, 0.05, 0, W - 0.04, 0.1, 0.46, cabinet)
  views.push([box(m.cabinet, 0, 1.13, 0, W, 2.06, 0.5, cabinet, 0.012), 'panel'])
  box(m.black, 0, 2.185, 0.04, W + 0.06, 0.05, 0.62, cabinet, 0.01)
  const face = new T.Group()
  face.position.set(0, 1.13, 0.2505)
  cabinet.add(face)
  box(m.face, 0, 0.03, 0.001, W - 0.1, 1.92, 0.002, face)
  face.position.z = 0.2525

  const SW = 1.3, SH = 0.74
  box(m.black, -0.46, 0.555, 0.012, SW + 0.06, SH + 0.06, 0.024, face, 0.01)
  const hmi = screen(SW, SH, 1400, drawFaceplate)
  hmi.position.set(-0.46, 0.555, 0.0255)
  hmi.userData.view = 'panel'
  face.add(hmi)

  box(m.black, 0.69, 0.71, 0.012, 0.82, 0.43, 0.024, face, 0.01)
  const annunciator = screen(0.79, 0.4, 760, drawAlarms)
  annunciator.position.set(0.69, 0.71, 0.0255)
  face.add(annunciator)
  button(face, CANCEL, 'CANCEL', 0xc52a20, 0.49, 0.33, 0.38, 0.25)
  button(face, EXECUTE, 'EXECUTE', 0x1f9d55, 0.89, 0.33, 0.38, 0.25)

  const rowA = -0.06, rowB = -0.52, pitch = 0.36
  const columns = [-2.5, -1.5, -0.5, 0.5, 1.5, 2.5].map((n) => n * pitch)
  selector(face, 'mode', columns[0], rowA)
  wheel(face, 'sp', columns[1], rowA)
  wheel(face, 'manout', columns[2], rowA)
  wheel(face, 'target', columns[3], rowA)
  wheel(face, 'ramptime', columns[4], rowA)
  button(face, 'ramp', 'START RAMP', 0x2c7be0, columns[5], rowA)
  wheel(face, 'kp', columns[1], rowB)
  wheel(face, 'ti', columns[2], rowB)
  wheel(face, 'td', columns[3], rowB)
  label('LIC-101\nPID TUNING', columns[0], rowB, 0.29, 0.13, face, { background: '#1b4f80', color: '#fff' })
  label('Scroll or drag a wheel,\nthen press EXECUTE', 2 * pitch, rowB, 0.6, 0.15, face, { background: '#f2efe0', size: 0.56 })
  for (let i = 0; i < 9; i++) box(m.black, 0, -0.79 - i * 0.014, 0.002, 0.7, 0.006, 0.004, face)

  // Stack light on the cabinet.
  const stack = new T.Group()
  stack.position.set(0.98, 2.21, 0)
  cabinet.add(stack)
  mesh(new T.CylinderGeometry(0.018, 0.018, 0.12, 16), m.chrome, 0, 0.06, 0, stack)
  const lamps = [0x26c566, 0xffa61f, 0xff2a1d].map((color, i) => {
    const material = new T.MeshStandardMaterial({ color, emissive: color, emissiveIntensity: 0, roughness: 0.25 })
    mesh(new T.CylinderGeometry(0.042, 0.042, 0.075, 28), material, 0, 0.16 + i * 0.082, 0, stack)
    return material
  })
  mesh(new T.CylinderGeometry(0.044, 0.044, 0.014, 28), m.black, 0, 0.37, 0, stack)

  // ---- local station of the outlet pump ----
  const local = new T.Group()
  local.position.set(2.3, 0, 1.4)
  local.rotation.y = -0.1
  scene.add(local)
  for (const x of [-0.42, 0.42]) {
    box(m.galvanized, x, 0.44, -0.08, 0.06, 0.88, 0.06, local)
    box(m.galvanized, x, 0.01, -0.08, 0.16, 0.02, 0.22, local)
  }
  const desk = new T.Group()
  desk.position.set(0, 0.98, 0)
  desk.rotation.x = -0.5
  local.add(desk)
  views.push([box(m.cabinet, 0, 0, -0.06, 1.24, 0.56, 0.12, desk, 0.012), 'station'])
  const deskFace = new T.Group()
  deskFace.position.set(0, 0, 0.0015)
  desk.add(deskFace)
  label('P-102 / FI-102  LOCAL STATION', -0.2, 0.232, 0.8, 0.055, deskFace, { background: '#1b4f80', color: '#fff', size: 0.72 })
  const trips = lcd(0.2, 0.05)
  trips.position.set(0.48, 0.232, 0.005)
  deskFace.add(trips)
  label('TRIPS', 0.31, 0.232, 0.11, 0.045, deskFace, { background: '', size: 0.7 })
  selector(deskFace, 'pump', -0.445, -0.035)
  button(deskFace, 'reset', 'RESET TRIP', 0xe08a1b, -0.115, -0.035)
  wheel(deskFace, 'demand', 0.215, -0.035)
  toggle(deskFace, 'dist', 0.49, -0.035)

  function update(values, trend) {
    hmi.show(
      ['level', 'sp', 'out', 'dev'].map((key) => format(values[key])),
      ['auto', 'ramping', 'online', 'running'].map((key) => values[key] ?? null),
      format(values.scan, 2),
      trend,
    )
    const windows = alarms(values)
    annunciator.show(windows)
    trips.show(format(values.trips, 0), '', values.trips === undefined ? 'bad' : 'live')
    const active = windows.filter((alarm) => alarm.on)
    const red = active.some((alarm) => alarm.critical)
    ;[
      values.running === 1 && values.online === 1 && !active.length,
      active.some((alarm) => !alarm.critical),
      red,
    ].forEach((on, i) => (lamps[i].emissiveIntensity = on ? 1.3 : 0))
  }

  const facing = new T.Vector3(),
    at = new T.Vector3()
  /** A control can be used only from the front of its panel. */
  function usable(entry, camera) {
    entry.group.getWorldPosition(at)
    entry.group.getWorldDirection(facing)
    return facing.dot(at.subVectors(camera.position, at)) > 0
  }
  return {
    widgets, views, update, usable,
    anchor: cabinet.localToWorld(new T.Vector3(-0.25, 2.3, 0.1)),
    pose(name) {
      const from = name === 'panel' ? face : deskFace
      from.updateWorldMatrix(true, false)
      return {
        center: from.getWorldPosition(new T.Vector3()),
        normal: from.getWorldDirection(new T.Vector3()),
      }
    },
  }
}

const SERIES = [
  ['level', 'PV level', '#5cb8ff'],
  ['sp', 'SP setpoint', '#ffd166'],
  ['out', 'OUT output', '#69dd92'],
]
/** Loop faceplate: bars, status and the last ten minutes. */
function drawFaceplate(g, w, h, [level, sp, out, dev], [auto, ramping, online, running], scan, trend) {
  const font = (px, weight = 600) => (g.font = `${weight} ${px}px "Segoe UI", Roboto, Arial, sans-serif`)
  g.fillStyle = '#0d151c'
  g.fillRect(0, 0, w, h)
  g.fillStyle = '#16232e'
  g.fillRect(0, 0, w, 74)
  g.textBaseline = 'middle'
  g.textAlign = 'left'
  g.fillStyle = '#eef5fa'
  font(36, 700)
  g.fillText('LIC-101  Level controller', 28, 39)
  g.textAlign = 'right'
  font(26)
  const good = online === 1 && running === 1
  g.fillStyle = online === null || running === null ? '#8b9196' : good ? '#69dd92' : '#ff6b5e'
  g.fillText(
    (online === null || running === null ? 'NO DATA' : good ? 'PLC RUNNING' : online ? 'PLC STOPPED' : 'PLC OFFLINE') + `   scan ${scan} ms`,
    w - 28, 39,
  )
  const top = 128, bottom = 440
  const values = { level, sp, out }
  SERIES.forEach(([key, , color], i) => {
    const x = 90 + i * 108
    g.fillStyle = '#1d2c38'
    g.fillRect(x, top, 56, bottom - top)
    const value = Number(values[key])
    if (Number.isFinite(value)) {
      const size = ((bottom - top) * Math.min(100, Math.max(0, value))) / 100
      g.fillStyle = color
      g.fillRect(x, bottom - size, 56, size)
    }
    g.textAlign = 'center'
    g.fillStyle = '#b9c8d3'
    font(26)
    g.fillText(['PV', 'SP', 'OUT'][i], x + 28, bottom + 26)
  })
  g.fillStyle = '#8fa3b1'
  g.textAlign = 'right'
  font(21)
  for (const p of [0, 25, 50, 75, 100]) {
    const y = bottom - ((bottom - top) * p) / 100
    g.fillText(p, 72, y)
    g.fillRect(77, y - 1, 9, 2)
  }
  const line = (label, value, unit, color, y) => {
    g.textAlign = 'left'
    g.fillStyle = '#9fb1be'
    font(31)
    g.fillText(label, 480, y)
    g.textAlign = 'right'
    g.fillStyle = value === '----' ? '#8b9196' : color
    font(62, 700)
    g.fillText(value, 1010, y)
    g.textAlign = 'left'
    g.fillStyle = '#9fb1be'
    font(28)
    g.fillText(unit, 1024, y + 8)
  }
  line('Level PV', level, '%', SERIES[0][2], 150)
  line('Setpoint', sp, '%', SERIES[1][2], 232)
  line('Output', out, '%', SERIES[2][2], 314)
  line('Deviation', dev, '%', '#eef5fa', 396)
  const tile = (text, color, y) => {
    g.fillStyle = color
    g.beginPath()
    g.roundRect(1110, y, 262, 92, 12)
    g.fill()
    g.fillStyle = '#fff'
    g.textAlign = 'center'
    font(40, 700)
    g.fillText(text, 1241, y + 48)
  }
  tile(auto === null ? '?' : auto ? 'AUTO' : 'MANUAL', auto === null ? '#4a545b' : auto ? '#1f7a4c' : '#a8620c', 118)
  tile(ramping === null ? '?' : ramping ? 'RAMPING' : 'RAMP IDLE', ramping ? '#2766b8' : '#31404b', 230)

  // Trend, 0-100 %, time from right to left.
  const [x0, y0, x1, y1] = [90, 520, w - 40, h - 46]
  g.fillStyle = '#101c25'
  g.fillRect(x0, y0, x1 - x0, y1 - y0)
  font(20)
  for (const p of [0, 50, 100]) {
    const y = y1 - ((y1 - y0) * p) / 100
    g.strokeStyle = '#2a3b47'
    g.lineWidth = 1.5
    g.beginPath()
    g.moveTo(x0, y)
    g.lineTo(x1, y)
    g.stroke()
    g.fillStyle = '#8fa3b1'
    g.textAlign = 'right'
    g.fillText(p, x0 - 10, y)
  }
  g.strokeStyle = 'rgba(255,120,100,.45)'
  g.setLineDash([10, 8])
  for (const limit of [limits.hi, limits.lo]) {
    const y = y1 - ((y1 - y0) * limit) / 100
    g.beginPath()
    g.moveTo(x0, y)
    g.lineTo(x1, y)
    g.stroke()
  }
  g.setLineDash([])
  g.textAlign = 'center'
  for (const minutes of [10, 7.5, 5, 2.5, 0])
    g.fillText(minutes ? `-${minutes} min` : 'now', Math.min(w - 48, x1 - ((x1 - x0) * minutes) / 10), y1 + 24)
  SERIES.forEach(([key, name, color], i) => {
    g.fillStyle = color
    g.textAlign = 'left'
    font(22)
    g.fillRect(x0 + 160 + i * 220, y0 - 18, 30, 5)
    g.fillText(name, x0 + 200 + i * 220, y0 - 15)
    g.strokeStyle = color
    g.lineWidth = 3.5
    g.beginPath()
    let open = false
    // Points are [age 0..1, value]; a null value breaks the line.
    for (const [age, value] of trend[key] ?? []) {
      const x = x1 - (x1 - x0) * age
      if (value === null) open = false
      else {
        const y = y1 - ((y1 - y0) * Math.min(100, Math.max(0, value))) / 100
        if (open) g.lineTo(x, y)
        else g.moveTo(x, y)
        open = true
      }
    }
    g.stroke()
  })
  g.fillStyle = '#9fb1be'
  g.textAlign = 'left'
  g.fillText('Last 10 min', x0, y0 - 15)
}

function drawAlarms(g, w, h, windows) {
  g.fillStyle = '#0a0d0f'
  g.fillRect(0, 0, w, h)
  windows.forEach(({ text, on, critical }, i) => {
    const x = 8 + (i % 2) * (w / 2 - 2),
      y = 8 + Math.floor(i / 2) * (h / 2 - 2)
    g.fillStyle = on === undefined ? '#33383c' : on ? (critical ? '#e2231a' : '#f2a516') : '#2f3a36'
    g.fillRect(x, y, w / 2 - 14, h / 2 - 14)
    g.fillStyle = on ? (critical ? '#fff' : '#17191b') : '#96a39d'
    g.textAlign = 'center'
    g.textBaseline = 'middle'
    g.font = '700 38px "Segoe UI", Roboto, Arial, sans-serif'
    const words = text.split(' ')
    const lines = words.length > 2 ? [words[0], words.slice(1).join(' ')] : words
    if (on === undefined) lines.push('no data')
    lines.forEach((line, j) =>
      g.fillText(line, x + w / 4 - 7, y + (h / 2 - 14) / 2 + (j - (lines.length - 1) / 2) * 44, w / 2 - 30),
    )
  })
}
