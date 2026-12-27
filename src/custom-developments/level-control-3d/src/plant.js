import * as T from 'three'
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js'
import { canvasTexture, lcd, plate } from './materials.js'
import { limits, format } from './process.js'

// Metres. The straight shell holds the 2 m³ of the PLC simulation.
export const TANK = { radius: 0.6, bottom: 0.95, height: 1.77 }
const v = (...p) => new T.Vector3(...p)
const UP = v(0, 1, 0)
const levelY = (level) => TANK.bottom + (TANK.height * level) / 100

export function buildPlant(scene, m) {
  const anchors = {}
  const views = [] // meshes that move the camera when clicked
  function mesh(geometry, material, x = 0, y = 0, z = 0, parent = scene) {
    const object = new T.Mesh(geometry, material)
    object.position.set(x, y, z)
    object.castShadow = object.receiveShadow = true
    parent.add(object)
    return object
  }
  const box = (mat, x, y, z, w, h, d, parent, round = 0) =>
    mesh(
      round ? new RoundedBoxGeometry(w, h, d, 3, round) : new T.BoxGeometry(w, h, d),
      mat, x, y, z, parent,
    )
  function cylinder(mat, x, y, z, r, h, axis = 'y', parent, r2 = r, sides = 40) {
    const object = mesh(new T.CylinderGeometry(r2, r, h, sides), mat, x, y, z, parent)
    if (axis === 'x') object.rotation.z = -Math.PI / 2
    if (axis === 'z') object.rotation.x = Math.PI / 2
    return object
  }
  function rod(mat, a, b, r, parent) {
    const from = v(...a),
      delta = v(...b).sub(from)
    const object = cylinder(mat, 0, 0, 0, r, delta.length(), 'y', parent, r, 14)
    object.position.copy(from).addScaledVector(delta, 0.5)
    object.quaternion.setFromUnitVectors(UP, delta.normalize())
    return object
  }
  function tube(mat, points, r, bend) {
    const path = new T.CurvePath()
    let last = v(...points[0])
    for (let i = 1; i < points.length; i++) {
      const p = v(...points[i])
      if (i === points.length - 1) {
        path.add(new T.LineCurve3(last, p))
        break
      }
      const before = p.clone().add(last.clone().sub(p).setLength(bend))
      const after = p.clone().add(v(...points[i + 1]).sub(p).setLength(bend))
      path.add(new T.LineCurve3(last, before))
      path.add(new T.QuadraticBezierCurve3(before, p, after))
      last = after
    }
    return mesh(new T.TubeGeometry(path, 260, r, 28), mat)
  }
  const PIPE = 0.057
  // Cutaway: the steel turns to glass and shows what moves inside.
  const ghosts = [] // [mesh, solid material]
  const inner = new T.Group()
  scene.add(inner)
  const ghostMaterial = new T.MeshPhysicalMaterial({
    color: 0xe4f1f8, roughness: 0.08, transparent: true, opacity: 0.16, clearcoat: 1, depthWrite: false,
  })
  const ghost = (object) => ghosts.push([object, object.material])
  const flowMaterial = new T.MeshBasicMaterial({ color: 0x1688d2, transparent: true, opacity: 0.7, depthWrite: false, toneMapped: false })
  const arrowGeometry = new T.ConeGeometry(0.034, 0.075, 14)
  const flows = []
  /** A pipe with water and arrows that follow the flow of values[key]. */
  function pipe(key, ...points) {
    const object = tube(m.pipe, points, PIPE, 0.16)
    ghost(object)
    object.renderOrder = 7
    const path = object.geometry.parameters.path
    const fluid = new T.Mesh(new T.TubeGeometry(path, 260, PIPE * 0.84, 20), flowMaterial.clone())
    fluid.renderOrder = 5
    const length = path.getLength()
    const count = Math.round(length / 0.19)
    const arrows = new T.InstancedMesh(
      arrowGeometry, new T.MeshBasicMaterial({ color: 0xffffff, toneMapped: false }), count)
    arrows.frustumCulled = false
    arrows.renderOrder = 6
    inner.add(fluid, arrows)
    path.arcLengthDivisions = 400
    path.updateArcLengths()
    flows.push({ key, path, length, count, arrows, fluid, offset: 0 })
  }
  const seat = new T.Object3D()
  function moveFlow(flow, speed, dt) {
    const { path, length, count, arrows, fluid } = flow
    flow.offset = (flow.offset + (speed * dt) / length) % (1 / count)
    fluid.material.opacity = speed > 0.01 ? 0.7 : 0.35
    arrows.visible = speed > 0.01
    if (!arrows.visible) return
    for (let i = 0; i < count; i++) {
      const at = Math.min(1, i / count + flow.offset)
      path.getPointAt(at, seat.position)
      seat.quaternion.setFromUnitVectors(UP, path.getTangentAt(at))
      seat.updateMatrix()
      arrows.setMatrixAt(i, seat.matrix)
    }
    arrows.instanceMatrix.needsUpdate = true
  }
  const boltGeometry = new T.CylinderGeometry(0.008, 0.008, 0.075, 6)
  function flange(x, y, z, axis = 'x') {
    const group = new T.Group()
    group.position.set(x, y, z)
    if (axis === 'x') group.rotation.z = -Math.PI / 2
    if (axis === 'z') group.rotation.x = Math.PI / 2
    scene.add(group)
    cylinder(m.flange, 0, 0.014, 0, 0.105, 0.022, 'y', group)
    cylinder(m.flange, 0, -0.014, 0, 0.105, 0.022, 'y', group)
    const bolts = new T.InstancedMesh(boltGeometry, m.bolt, 8)
    const matrix = new T.Matrix4()
    for (let i = 0; i < 8; i++) {
      const a = ((i + 0.5) / 8) * Math.PI * 2
      bolts.setMatrixAt(i, matrix.makeTranslation(Math.cos(a) * 0.084, 0, Math.sin(a) * 0.084))
    }
    group.add(bolts)
  }
  function sign(text, x, y, z, w, h, options, ry = 0, parent = scene) {
    const object = plate(text, w, h, options)
    object.position.set(x, y, z)
    object.rotation.y = ry
    parent.add(object)
    return object
  }

  // ---- hall ----
  const floor = mesh(new T.PlaneGeometry(22, 14), m.floor, 3, 0, 3.9)
  floor.rotation.x = -Math.PI / 2
  const back = -2.6
  box(m.wall, 3, 3.05, back - 0.05, 22, 4.1, 0.1)
  box(m.lowerWall, 3, 0.5, back - 0.02, 22, 1, 0.16)
  const side = box(m.wall, -5.9, 3.05, 2.9, 12, 4.1, 0.1)
  side.rotation.y = Math.PI / 2
  box(m.lowerWall, -5.9, 0.5, 2.9, 0.16, 1, 12)
  for (const x of [-5.6, -1.9, 1.9, 5.6, 9.3]) {
    box(m.beam, x, 2.5, back + 0.16, 0.2, 5, 0.02)
    box(m.beam, x, 2.5, back + 0.28, 0.02, 5, 0.22)
    box(m.beam, x, 2.5, back + 0.4, 0.2, 5, 0.02)
    box(m.galvanized, x, 0.02, back + 0.28, 0.34, 0.04, 0.36)
  }
  for (const y of [4.72, 4.98]) box(m.beam, 3, y, back + 0.28, 22, 0.02, 0.24)
  box(m.beam, 3, 4.85, back + 0.28, 22, 0.26, 0.02)
  // Daylight strip above the pipework.
  const sky = canvasTexture(16, 128, (g, w, h) => {
    const fade = g.createLinearGradient(0, 0, 0, h)
    fade.addColorStop(0, '#a9cdec')
    fade.addColorStop(1, '#eef4f6')
    g.fillStyle = fade
    g.fillRect(0, 0, w, h)
  })
  for (const x of [-3.75, 0, 3.75, 7.45]) {
    const pane = new T.Mesh(
      new T.PlaneGeometry(2.7, 0.75),
      new T.MeshBasicMaterial({ map: sky }),
    )
    pane.position.set(x, 4.05, back + 0.012)
    scene.add(pane)
    for (let i = 0; i <= 4; i++) box(m.beam, x - 1.35 + i * 0.675, 4.05, back + 0.03, 0.045, 0.82, 0.05)
    for (const y of [3.66, 4.44]) box(m.beam, x, y, back + 0.03, 2.78, 0.05, 0.06)
  }
  // Walkway lines and the bunded plinth.
  const paint = new T.MeshStandardMaterial({ color: 0xe0b01c, roughness: 0.7 })
  for (const [x, z, w, d] of [
    [2, 2.35, 15, 0.08],
    [2, 3.75, 15, 0.08],
  ]) {
    const line = mesh(new T.PlaneGeometry(w, d), paint, x, 0.004, z)
    line.rotation.x = -Math.PI / 2
    line.castShadow = false
  }
  box(m.plinth, 0.55, 0.05, 0, 3.9, 0.1, 1.9)
  const stripes = canvasTexture(128, 32, (g, w, h) => {
    g.fillStyle = '#e9b51d'
    g.fillRect(0, 0, w, h)
    g.fillStyle = '#17191b'
    for (let i = -1; i < 5; i++) {
      g.beginPath()
      g.moveTo(i * 32, h)
      g.lineTo(i * 32 + 16, h)
      g.lineTo(i * 32 + 32, 0)
      g.lineTo(i * 32 + 16, 0)
      g.fill()
    }
  }, { repeat: [9, 1] })
  const edge = mesh(
    new T.PlaneGeometry(3.9, 0.1),
    new T.MeshStandardMaterial({ map: stripes, roughness: 0.7 }), 0.55, 0.05, 0.951,
  )
  edge.castShadow = false
  // Floor drain.
  box(m.black, -2.3, 0.003, 1.35, 0.9, 0.006, 0.22)
  for (let i = 0; i < 15; i++) box(m.galvanized, -2.7 + i * 0.057, 0.008, 1.35, 0.018, 0.012, 0.22)
  // Cable tray with cables to the cabinet.
  for (const z of [back + 0.62, back + 0.94]) box(m.galvanized, 0.6, 3.3, z, 9.4, 0.07, 0.012)
  for (let i = 0; i < 24; i++) box(m.galvanized, -3.9 + i * 0.39, 3.27, back + 0.78, 0.03, 0.012, 0.32)
  for (let i = 0; i < 5; i++)
    rod(m.cable, [-4, 3.3, back + 0.68 + i * 0.05], [5.2, 3.3, back + 0.68 + i * 0.05], 0.016)
  for (const x of [-3.2, 0, 3.2]) rod(m.galvanized, [x, 3.3, back + 0.62], [x, 3.3, back], 0.014)
  // Fire extinguisher, safety signs.
  cylinder(m.red, -4.75, 0.98, back + 0.2, 0.085, 0.46)
  mesh(new T.SphereGeometry(0.085, 24, 12), m.red, -4.75, 1.21, back + 0.2)
  cylinder(m.black, -4.75, 1.32, back + 0.2, 0.022, 0.09)
  tube(m.rubber, [[-4.75, 1.34, back + 0.2], [-4.58, 1.32, back + 0.24], [-4.62, 0.88, back + 0.28]], 0.012, 0.08)
  sign('FIRE\nEXTINGUISHER', -4.75, 1.75, back + 0.07, 0.34, 0.24, { background: '#c0261f', color: '#fff', size: 0.6 })
  sign('TK-101  ·  LEVEL CONTROL AREA', 0.62, 3.0, back + 0.05, 2.35, 0.24, { background: '#1b4f80', color: '#fff' })
  sign('⚠  AUTOMATIC EQUIPMENT\nMAY START WITHOUT WARNING', 2.95, 1.75, back + 0.07, 0.92, 0.32, { background: '#f2bd1d', size: 0.62 })

  // ---- tank TK-101 ----
  const { radius: R, bottom, height } = TANK
  const top = bottom + height
  const half = T.MathUtils.degToRad(52) // half of the window opening
  const shell = mesh(
    new T.CylinderGeometry(R, R, height, 80, 1, true, half, Math.PI * 2 - 2 * half),
    m.stainless, 0, bottom + height / 2, 0,
  )
  views.push([shell, 'tank'])
  for (const [y, sign] of [[bottom, -1], [top, 1]]) {
    const head = mesh(
      new T.SphereGeometry(R, 64, 20, 0, Math.PI * 2, 0, Math.PI / 2), m.stainless, 0, y, 0)
    head.scale.set(1, 0.5 * sign, 1)
    views.push([head, 'tank'])
    const ring = mesh(new T.TorusGeometry(R + 0.004, 0.022, 14, 90), m.flange, 0, y, 0)
    ring.rotation.x = Math.PI / 2
  }
  for (const y of [bottom + height / 3, bottom + (2 * height) / 3]) {
    const weld = mesh(new T.TorusGeometry(R, 0.006, 8, 80, Math.PI * 2 - 2 * half), m.flange, 0, y, 0)
    weld.rotation.set(Math.PI / 2, 0, half - Math.PI / 2 + 2 * (Math.PI / 2 - half))
    weld.rotation.set(-Math.PI / 2, 0, half - Math.PI / 2)
  }
  const glass = mesh(
    new T.CylinderGeometry(R - 0.004, R - 0.004, height, 48, 1, true, -half, 2 * half),
    m.glass, 0, bottom + height / 2, 0,
  )
  glass.castShadow = false
  glass.renderOrder = 5
  for (const s of [-1, 1])
    box(m.flange, s * Math.sin(half) * R, bottom + height / 2, Math.cos(half) * R, 0.05, height, 0.04).rotation.y = s * half
  for (const a of [45, 135, 225, 315]) {
    const x = Math.cos((a * Math.PI) / 180) * 0.5,
      z = Math.sin((a * Math.PI) / 180) * 0.5
    cylinder(m.stainless, x, 0.55, z, 0.04, 0.9)
    cylinder(m.flange, x, 0.11, z, 0.085, 0.02)
  }
  // Manway, vent and lifting lugs on the top head.
  cylinder(m.stainless, 0.26, top + 0.29, -0.12, 0.17, 0.14)
  cylinder(m.flange, 0.26, top + 0.37, -0.12, 0.21, 0.03)
  rod(m.bolt, [0.12, top + 0.42, -0.12], [0.4, top + 0.42, -0.12], 0.012)
  tube(m.pipe, [[0.02, top + 0.2, -0.3], [0.02, top + 0.62, -0.3], [0.02, top + 0.62, -0.5], [0.02, top + 0.5, -0.5]], 0.026, 0.06)
  // Ladder at the left.
  for (const z of [-0.2, 0.2]) rod(m.yellow, [-0.76, 0.1, z], [-0.76, top + 0.55, z], 0.018)
  for (let y = 0.35; y < top + 0.5; y += 0.28) rod(m.yellow, [-0.76, y, -0.2], [-0.76, y, 0.2], 0.012)
  for (const y of [1.3, 2.5]) for (const z of [-0.2, 0.2]) rod(m.yellow, [-0.76, y, z], [-0.55, y, z], 0.01)
  sign('TK-101', 0, top + 0.02, R + 0.035, 0.42, 0.13, { background: '#1b4f80', color: '#fff' })

  // Level scale, facing the operator beside the window.
  const scaleHeight = height + 0.12
  const px = 1400 / scaleHeight
  const gauge = new T.Mesh(
    new T.PlaneGeometry(0.19, scaleHeight),
    new T.MeshStandardMaterial({
      roughness: 0.6,
      side: T.DoubleSide,
      map: canvasTexture(Math.round(0.19 * px), 1400, (g, w, h) => {
        const y = (level) => h - (0.06 + (height * level) / 100) * px
        g.fillStyle = '#f3f4f0'
        g.fillRect(0, 0, w, h)
        for (const [from, to, color] of [
          [limits.hihi, 100, '#d3372c'], [limits.hi, limits.hihi, '#efb021'],
          [limits.lolo, limits.lo, '#efb021'], [0, limits.lolo, '#d3372c'],
        ]) {
          g.fillStyle = color
          g.fillRect(0, y(to), w * 0.16, y(from) - y(to))
        }
        g.fillStyle = '#15181b'
        g.textBaseline = 'middle'
        g.textAlign = 'right'
        for (let i = 0; i <= 100; i += 2) {
          const long = i % 10 === 0
          g.fillRect(w * 0.18, y(i) - (long ? 2.5 : 1), w * (long ? 0.26 : 0.14), long ? 5 : 2)
          if (long) {
            g.font = `700 ${w * 0.27}px Arial, sans-serif`
            g.fillText(i, w * 0.96, y(i))
          }
        }
      }),
    }),
  )
  const gaugePose = new T.Group()
  gaugePose.position.set(0.63, bottom + height / 2, 0.42)
  gaugePose.rotation.y = 0.28
  scene.add(gaugePose)
  gaugePose.add(gauge)
  for (const y of [-0.8, 0.8]) box(m.bolt, 0, y, -0.02, 0.12, 0.03, 0.03, gaugePose)
  for (const [text, level] of [['HH', 'hihi'], ['H', 'hi'], ['L', 'lo'], ['LL', 'lolo']]) {
    const tab = plate(`${text} ${limits[level]}`, 0.13, 0.055, {
      background: level.length > 2 ? '#d3372c' : '#efb021',
      color: level.length > 2 ? '#fff' : '#15181b', size: 0.8,
    })
    tab.position.set(0.165, (height * limits[level]) / 100 - height / 2, 0.001)
    gaugePose.add(tab)
  }
  // Setpoint pointer on the scale.
  const pointer = new T.Group()
  gaugePose.add(pointer)
  const blade = mesh(new T.ConeGeometry(0.028, 0.07, 3), new T.MeshStandardMaterial({
    color: 0x1d6fe0, emissive: 0x1d6fe0, emissiveIntensity: 0.5, roughness: 0.4,
  }), -0.13, 0, 0.012, pointer)
  blade.rotation.z = -Math.PI / 2
  const flag = plate('SP', 0.075, 0.05, { background: '#1d6fe0', color: '#fff', size: 0.85 })
  flag.position.set(-0.2, 0, 0.012)
  pointer.add(flag)

  // Water body, moving surface, inlet jet and foam.
  const waterMaterial = new T.MeshPhysicalMaterial({
    color: 0x1f86bd, roughness: 0.06, transparent: true, opacity: 0.72, clearcoat: 1,
    side: T.DoubleSide, depthWrite: false, emissive: 0x0b4a70, emissiveIntensity: 0.35,
  })
  const water = new T.Mesh(new T.CylinderGeometry(R - 0.012, R - 0.012, 1, 64, 1, true), waterMaterial)
  water.renderOrder = 2
  scene.add(water)
  const ripple = canvasTexture(256, 256, (g, w, h) => {
    g.fillStyle = '#808080'
    g.fillRect(0, 0, w, h)
    for (let i = 0; i < 70; i++) {
      const [x, y] = [Math.random() * w, Math.random() * h]
      for (let r = 4; r < 46; r += 7) {
        g.strokeStyle = `rgba(${(r / 7) % 2 < 1 ? 255 : 0},${(r / 7) % 2 < 1 ? 255 : 0},${(r / 7) % 2 < 1 ? 255 : 0},${0.16 * (1 - r / 46)})`
        g.lineWidth = 3
        for (const dx of [-w, 0, w]) for (const dy of [-h, 0, h]) {
          g.beginPath()
          g.arc(x + dx, y + dy, r, 0, 7)
          g.stroke()
        }
      }
    }
  }, { data: true, repeat: [1, 1] })
  const surface = new T.Mesh(
    new T.CircleGeometry(R - 0.012, 64),
    new T.MeshPhysicalMaterial({
      color: 0x4fb4e0, roughness: 0.08, clearcoat: 1, bumpMap: ripple, bumpScale: 2,
      transparent: true, opacity: 0.88, side: T.DoubleSide,
    }),
  )
  surface.rotation.x = -Math.PI / 2
  surface.renderOrder = 3
  scene.add(surface)
  const streaks = canvasTexture(128, 256, (g, w, h) => {
    for (let i = 0; i < 90; i++) {
      g.fillStyle = `rgba(235,250,255,${0.12 + Math.random() * 0.4})`
      g.fillRect(Math.random() * w, Math.random() * h, 1 + Math.random() * 4, 40 + Math.random() * 120)
    }
  }, { repeat: [1, 2] })
  const jet = new T.Mesh(
    new T.CylinderGeometry(1, 1.25, 1, 24, 1, true),
    new T.MeshStandardMaterial({
      map: streaks, color: 0xcdeeff, transparent: true, opacity: 0.85, roughness: 0.15,
      side: T.DoubleSide, depthWrite: false,
    }),
  )
  jet.renderOrder = 4
  scene.add(jet)
  const foam = new T.Mesh(
    new T.CircleGeometry(1, 32),
    new T.MeshBasicMaterial({
      transparent: true, depthWrite: false, opacity: 0.8,
      map: canvasTexture(128, 128, (g) => {
        for (let i = 0; i < 260; i++) {
          const a = Math.random() * 7, r = Math.random() ** 0.7 * 60
          g.fillStyle = `rgba(255,255,255,${0.5 * (1 - r / 62)})`
          g.beginPath()
          g.arc(64 + Math.cos(a) * r, 64 + Math.sin(a) * r, 1 + Math.random() * 4, 0, 7)
          g.fill()
        }
      }),
    }),
  )
  foam.rotation.x = -Math.PI / 2
  foam.renderOrder = 4
  scene.add(foam)
  const unknown = plate('LEVEL UNKNOWN\nno valid reading', 0.62, 0.24, { background: '#4a5259', color: '#fff', size: 0.6 })
  unknown.position.set(0, bottom + height / 2, R + 0.03)
  scene.add(unknown)
  const inside = new T.PointLight(0xe8f6ff, 1.6, 2.4, 1.6)
  inside.position.set(0.1, top + 0.05, 0.15)
  scene.add(inside)

  // ---- inlet: supply, FV-101, FI-101, tank nozzle ----
  const inY = 1.2, jetX = -0.27
  pipe('inflow', [-3.8, inY, back], [-3.8, inY, 0], [-1.25, inY, 0], [-1.25, 3.4, 0], [jetX, 3.4, 0], [jetX, top - 0.02, 0])
  cylinder(m.flange, -3.8, inY, back + 0.08, 0.13, 0.03, 'z')
  flange(jetX, top + 0.36, 0, 'y')
  flange(-1.25, 1.75, 0, 'y')
  for (const x of [-3.4, -1.5]) {
    rod(m.galvanized, [x, 0, 0], [x, inY - 0.07, 0], 0.028)
    cylinder(m.galvanized, x, 0.012, 0, 0.09, 0.024)
    box(m.galvanized, x, inY - 0.062, 0, 0.09, 0.02, 0.16)
  }
  // Flow direction bands.
  const arrowBand = canvasTexture(512, 256, (g, w, h) => {
    g.fillStyle = '#1c7a46'
    g.fillRect(0, 0, w, h)
    g.fillStyle = '#fff'
    for (let x = 64; x < w; x += 128) {
      g.beginPath()
      for (const [dx, y] of [[-12, 216], [-12, 118], [-36, 118], [0, 40], [36, 118], [12, 118], [12, 216]])
        g.lineTo(x + dx, y)
      g.fill()
    }
  })
  const bandMaterial = new T.MeshStandardMaterial({ map: arrowBand, roughness: 0.5 })
  const band = (x, y, z, axis, turned = 0) => {
    const object = mesh(new T.CylinderGeometry(PIPE + 0.002, PIPE + 0.002, 0.2, 32, 1, true), bandMaterial, x, y, z)
    if (axis === 'x') object.rotation.set(0, 0, -Math.PI / 2)
    object.rotateY(turned)
  }
  band(-2.35, inY, 0, 'x')
  band(-1.25, 2.4, 0, 'y')

  // Control valve: globe body, yoke, diaphragm actuator and positioner.
  const valve = new T.Group()
  valve.position.set(-2.85, inY, 0)
  scene.add(valve)
  flange(-3.02, inY, 0)
  flange(-2.68, inY, 0)
  const body = mesh(new T.SphereGeometry(0.115, 32, 20), m.cast, 0, 0, 0, valve)
  ghost(body)
  ghost(cylinder(m.cast, 0, 0, 0, 0.075, 0.3, 'x', valve))
  ghost(cylinder(m.cast, 0, 0.12, 0, 0.085, 0.05, 'y', valve))
  cylinder(m.cast, 0, 0.17, 0, 0.05, 0.08, 'y', valve)
  for (const x of [-0.075, 0.075]) box(m.cast, x, 0.33, 0, 0.026, 0.3, 0.05, valve)
  box(m.cast, 0, 0.478, 0, 0.2, 0.03, 0.09, valve)
  // Air below the diaphragm lifts the stem; the spring above closes the valve.
  const dome = cylinder(m.yellow, 0, 0.55, 0, 0.13, 0.12, 'y', valve, 0.21)
  const cover = cylinder(m.yellow, 0, 0.69, 0, 0.21, 0.13, 'y', valve, 0.12)
  ghost(dome)
  ghost(cover)
  cylinder(m.yellow, 0, 0.617, 0, 0.225, 0.016, 'y', valve)
  for (let i = 0; i < 12; i++) {
    const a = (i / 12) * Math.PI * 2
    cylinder(m.bolt, Math.cos(a) * 0.212, 0.617, Math.sin(a) * 0.212, 0.008, 0.04, 'y', valve, 0.008, 6)
  }
  const stem = new T.Group()
  valve.add(stem)
  cylinder(m.chrome, 0, 0.26, 0, 0.013, 0.54, 'y', stem)
  box(m.red, 0.045, 0.3, 0.03, 0.09, 0.012, 0.012, stem)
  const bright = (color) => new T.MeshStandardMaterial({ color, roughness: 0.35, emissive: color, emissiveIntensity: 0.35 })
  const plug = new T.Group()
  const internals = new T.Group() // seen only through the cutaway
  valve.add(internals)
  internals.add(plug)
  cylinder(bright(0xff6a2b), 0, 0.012, 0, 0.026, 0.06, 'y', plug, 0.05)
  cylinder(bright(0x3a4249), 0, 0.525, 0, 0.125, 0.012, 'y', plug, 0.13)
  const seatRing = mesh(new T.TorusGeometry(0.056, 0.011, 12, 40), bright(0xd9e2e8), 0, -0.022, 0, internals)
  seatRing.rotation.x = Math.PI / 2
  class Helix extends T.Curve {
    getPoint(t, target = new T.Vector3()) {
      const a = t * Math.PI * 10
      return target.set(Math.cos(a) * 0.06, t, Math.sin(a) * 0.06)
    }
  }
  const spring = mesh(new T.TubeGeometry(new Helix(), 160, 0.008, 8), bright(0xb9c4cc), 0, 0, 0, internals)
  const air = new T.Mesh(
    new T.CylinderGeometry(0.17, 0.125, 1, 32),
    new T.MeshBasicMaterial({ color: 0x69dd92, transparent: true, opacity: 0.45, depthWrite: false }),
  )
  air.renderOrder = 6
  internals.add(air)
  const travel = plate('100\n \n50\n \n0', 0.05, 0.13, { size: 0.95 })
  travel.position.set(0.082, 0.345, 0.03)
  valve.add(travel)
  box(m.black, -0.17, 0.35, 0.02, 0.15, 0.17, 0.1, valve, 0.012)
  const positioner = lcd(0.12, 0.07, 'FV-101')
  positioner.position.set(-0.17, 0.375, 0.0715)
  valve.add(positioner)
  tube(m.blue, [[-3.02, inY + 0.44, 0.02], [-3.1, inY + 0.47, 0.02], [-3.1, inY + 0.5, 0.02], [-2.97, inY + 0.52, 0]], 0.008, 0.04)
  for (const part of [body, dome]) views.push([part, 'inlet'])

  /** Magnetic flowmeter with a display head. */
  function flowmeter(x, y, title) {
    const group = new T.Group()
    group.position.set(x, y, 0)
    scene.add(group)
    flange(x - 0.17, y, 0)
    flange(x + 0.17, y, 0)
    const tubeBody = cylinder(m.blue, 0, 0, 0, 0.1, 0.27, 'x', group)
    views.push([tubeBody, title === 'FI-101' ? 'inlet' : 'outlet'])
    cylinder(m.blue, 0, 0.14, 0, 0.03, 0.12, 'y', group)
    cylinder(m.blue, 0, 0.27, 0.0, 0.105, 0.13, 'z', group)
    cylinder(m.black, 0, 0.27, 0.066, 0.097, 0.008, 'z', group)
    const display = lcd(0.145, 0.095, title)
    display.position.set(0, 0.27, 0.0715)
    group.add(display)
    return display
  }
  const fi101 = flowmeter(-1.9, inY, 'FI-101')

  // ---- outlet: suction, P-102, FI-102 ----
  const pumpY = 0.42
  pipe('outflow', [0, bottom - 0.28, 0], [0, pumpY, 0], [1.02, pumpY, 0])
  flange(0, bottom - 0.33, 0, 'y')
  // Isolation valve on the suction line.
  flange(0.4, pumpY, 0)
  flange(0.62, pumpY, 0)
  cylinder(m.cast, 0.51, pumpY, 0, 0.09, 0.18, 'x')
  cylinder(m.cast, 0.51, pumpY + 0.13, 0, 0.035, 0.12)
  const wheel = mesh(new T.TorusGeometry(0.085, 0.011, 10, 36), m.red, 0.51, pumpY + 0.21, 0)
  wheel.rotation.x = Math.PI / 2
  rod(m.red, [0.425, pumpY + 0.21, 0], [0.595, pumpY + 0.21, 0], 0.008)
  rod(m.red, [0.51, pumpY + 0.21, -0.085], [0.51, pumpY + 0.21, 0.085], 0.008)

  box(m.cast, 1.56, 0.14, 0, 1.25, 0.08, 0.5)
  const volute = cylinder(m.blue, 1.1, pumpY, 0, 0.19, 0.13, 'x')
  ghost(volute)
  ghost(cylinder(m.blue, 1.1, pumpY + 0.17, 0.0, 0.07, 0.16))
  ghost(cylinder(m.blue, 1.19, pumpY, 0, 0.145, 0.06, 'x'))
  const impeller = new T.Group()
  impeller.position.set(1.1, pumpY, 0)
  inner.add(impeller)
  cylinder(bright(0xff6a2b), 0.045, 0, 0, 0.15, 0.012, 'x', impeller)
  cylinder(bright(0xd9e2e8), 0, 0, 0, 0.04, 0.09, 'x', impeller)
  for (let i = 0; i < 6; i++) {
    const vane = new T.Group()
    vane.rotation.x = (i / 6) * Math.PI * 2
    impeller.add(vane)
    box(bright(i ? 0xff8a4a : 0xffe04a), 0, 0.092, 0.018, 0.08, 0.115, 0.012, vane).rotation.x = 0.45
  }
  cylinder(m.blue, 1.27, pumpY, 0, 0.075, 0.14, 'x')
  box(m.blue, 1.1, 0.24, 0, 0.1, 0.12, 0.26)
  flange(1.02, pumpY, 0)
  flange(1.1, pumpY + 0.27, 0, 'y')
  const shaft = new T.Group()
  shaft.position.set(1.4, pumpY, 0)
  scene.add(shaft)
  cylinder(m.chrome, 0, 0, 0, 0.02, 0.2, 'x', shaft)
  cylinder(m.flange, 0, 0, 0, 0.058, 0.075, 'x', shaft)
  for (let i = 0; i < 3; i++) {
    const a = (i / 3) * Math.PI * 2
    box(m.red, 0, Math.cos(a) * 0.056, Math.sin(a) * 0.056, 0.076, 0.02, 0.02, shaft).rotation.x = a
  }
  const guard = mesh(
    new T.CylinderGeometry(0.095, 0.095, 0.17, 24, 1, true, Math.PI * 0.62, Math.PI * 0.76),
    new T.MeshStandardMaterial({ color: 0xf0b418, side: T.DoubleSide, roughness: 0.45 }), 1.4, pumpY, 0,
  )
  guard.rotation.z = -Math.PI / 2
  const motor = cylinder(m.navy, 1.74, pumpY, 0, 0.145, 0.44, 'x')
  for (let i = 0; i < 26; i++) {
    const a = (i / 26) * Math.PI * 2
    box(m.navy, 1.74, pumpY + Math.cos(a) * 0.158, Math.sin(a) * 0.158, 0.4, 0.034, 0.008).rotation.x = a
  }
  cylinder(m.navy, 1.51, pumpY, 0, 0.165, 0.035, 'x')
  cylinder(m.navy, 2.01, pumpY, 0, 0.172, 0.12, 'x')
  cylinder(m.black, 2.072, pumpY, 0, 0.14, 0.005, 'x')
  for (const x of [1.6, 1.9]) box(m.navy, x, 0.24, 0, 0.06, 0.14, 0.3)
  box(m.navy, 1.72, pumpY + 0.2, 0, 0.17, 0.1, 0.15, scene, 0.012)
  sign('P-102', 1.72, pumpY + 0.2, 0.0765, 0.14, 0.05, { background: '#e8eae6' })
  for (const part of [volute, motor]) views.push([part, 'outlet'])
  const pumpLamp = new T.MeshStandardMaterial({ roughness: 0.25 })
  cylinder(m.black, 1.72, pumpY + 0.26, 0, 0.032, 0.02)
  mesh(new T.CapsuleGeometry(0.026, 0.04, 6, 20), pumpLamp, 1.72, pumpY + 0.305, 0)

  const outY = 1.75
  pipe('outflow', [1.1, pumpY + 0.24, 0], [1.1, outY, 0], [2.4, outY, 0], [2.4, outY, back])
  cylinder(m.flange, 2.4, outY, back + 0.08, 0.13, 0.03, 'z')
  band(1.1, 1.25, 0, 'y')
  rod(m.galvanized, [2.12, 0, -0.02], [2.12, outY - 0.07, -0.02], 0.028)
  cylinder(m.galvanized, 2.12, 0.012, -0.02, 0.09, 0.024)
  box(m.galvanized, 2.12, outY - 0.062, 0, 0.09, 0.02, 0.16)
  const fi102 = flowmeter(1.72, outY, 'FI-102')

  // ---- signals: measurement to the controller, output to the valve ----
  function signal(key, color, ...points) {
    const conduit = tube(m.cable, points, 0.011, 0.14)
    const path = conduit.geometry.parameters.path
    const length = path.getLength()
    const count = Math.round(length / 0.42)
    const material = new T.MeshBasicMaterial({ color, toneMapped: false })
    const beads = new T.InstancedMesh(new T.CapsuleGeometry(0.024, 0.07, 4, 12), material, count)
    beads.frustumCulled = false
    const glow = new T.Mesh(
      new T.TubeGeometry(path, 200, 0.019, 10),
      new T.MeshBasicMaterial({ color, transparent: true, opacity: 0.4, depthWrite: false, toneMapped: false }),
    )
    const fluid = glow
    inner.add(beads, glow)
    flows.push({ key, path, length, count, arrows: beads, fluid, offset: 0, signal: true })
  }
  signal('level', 0x5cb8ff, [0.86, bottom + 0.69, -0.02], [0.86, 2.62, -0.4], [3.75, 2.62, -0.4], [3.85, 2.2, 0.3])
  signal('out', 0x69dd92, [3.55, 2.2, 0.3], [3.55, 2.92, -0.75], [-3.02, 2.92, -0.75], [-3.02, inY + 0.44, 0.02])

  // ---- level transmitter LT-101 on a low nozzle ----
  const lt = new T.Group()
  lt.position.set(0.86, bottom + 0.16, -0.02)
  scene.add(lt)
  cylinder(m.stainless, -0.18, 0, 0, 0.03, 0.2, 'x', lt)
  cylinder(m.flange, -0.09, 0, 0, 0.065, 0.03, 'x', lt)
  cylinder(m.stainless, -0.02, 0, 0, 0.055, 0.1, 'x', lt)
  cylinder(m.green, 0, 0.44, 0, 0.09, 0.13, 'z', lt)
  cylinder(m.black, 0, 0.44, 0.066, 0.083, 0.008, 'z', lt)
  cylinder(m.stainless, 0, 0.21, 0, 0.022, 0.32, 'y', lt)
  const lt101 = lcd(0.125, 0.082, 'LT-101')
  lt101.position.set(0, 0.44, 0.0715)
  lt.add(lt101)

  Object.assign(anchors, {
    lt: v(0.9, 2.66, -0.4),
    tank: v(0, top + 0.42, 0.2),
    valve: v(-2.85, inY + 0.78, 0),
    fi101: v(-1.9, inY + 0.42, 0),
    pump: v(1.72, pumpY + 0.36, 0),
    fi102: v(1.72, outY + 0.42, 0),
  })

  // Displayed state follows the last readings; undefined hides or greys it.
  let shown = { level: undefined, valve: 0, sp: undefined }
  const lampColors = { run: 0x25d366, stop: 0x7b858c, trip: 0xff2b1f, unknown: 0x2c3135 }
  function update(values) {
    const { level, valve: position, inflow, outflow, sp } = values
    const reading = (display, value, unit) =>
      display.show(format(value), unit, value === undefined ? 'bad' : 'live')
    reading(positioner, position, '%')
    reading(fi101, inflow, 'm³/h')
    reading(fi102, outflow, 'm³/h')
    reading(lt101, level, '%')
    if (level === undefined) shown.level = undefined
    else shown.level ??= level
    shown.sp = sp
    pointer.visible = sp !== undefined
    if (sp !== undefined) pointer.position.y = (height * sp) / 100 - height / 2
    const state =
      values.trip === 1 ? 'trip' : values.pump === 1 ? 'run' : values.pump === 0 ? 'stop' : 'unknown'
    pumpLamp.color.setHex(lampColors[state])
    pumpLamp.emissive.setHex(lampColors[state])
    pumpLamp.emissiveIntensity = state === 'run' || state === 'trip' ? 1.1 : 0
  }
  /** Eases the drawing between readings. */
  function animate(dt, time, values, still) {
    const ease = 1 - Math.exp(-dt * 3)
    if (shown.level !== undefined) shown.level += (values.level - shown.level) * ease
    const wet = shown.level !== undefined
    water.visible = surface.visible = wet
    unknown.visible = !wet
    const y = levelY(wet ? shown.level : 0)
    if (wet) {
      water.scale.y = Math.max(0.001, y - bottom)
      water.position.y = bottom + (y - bottom) / 2
      surface.position.y = y
    }
    if (values.valve !== undefined) shown.valve += (values.valve - shown.valve) * ease
    const lift = (shown.valve / 100) * 0.086
    stem.position.y = plug.position.y = lift
    const plateY = 0.531 + lift
    spring.position.y = plateY
    spring.scale.y = 0.75 - plateY
    air.scale.y = Math.max(0.001, plateY - 0.505)
    air.position.y = 0.499 + air.scale.y / 2
    if (inner.visible)
      for (const flow of flows) {
        const value = values[flow.key]
        // Real mean speed in the DN100 pipe, drawn at half speed.
        moveFlow(flow, flow.signal ? (value === undefined ? 0 : 0.8) : (value ?? 0) * 0.0177, still ? 0.0001 : dt)
      }
    const flow = values.inflow ?? 0
    ripple.offset.set(time * 0.05, time * 0.035)
    const r = 0.045 * Math.sqrt(Math.min(1, flow / 120))
    jet.visible = foam.visible = wet && flow > 0.5
    if (jet.visible) {
      const from = top - 0.02
      const length = Math.max(0.02, from - y)
      jet.scale.set(r, length, r)
      jet.position.set(jetX, from - length / 2, 0)
      streaks.offset.y = (time * 2.4) % 1
      foam.position.set(jetX, y + 0.004, 0)
      foam.scale.setScalar(0.09 + r * 3 + Math.sin(time * 9) * 0.006)
      foam.rotation.z = time * 1.5
    }
    if (values.pump === 1 && !still) {
      shaft.rotation.x += dt * 24
      impeller.rotation.x -= dt * 5 // slow enough to see the vanes
    }
  }
  function cutaway(on) {
    inner.visible = internals.visible = on
    for (const [object, solid] of ghosts) {
      object.material = on ? ghostMaterial : solid
      if (!on) object.castShadow = true
    }
  }
  return { anchors, views, update, animate, cutaway }
}
