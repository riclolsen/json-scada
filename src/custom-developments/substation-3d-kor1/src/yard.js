import * as T from 'three'
import { bays, transformer } from './station.js'

export function buildYard(scene) {
  const steel = 0x9cabb6,
    light = 0xe0e6e5,
    iron = 0x435467,
    pad = 0x919da5,
    porcelain = 0x304459,
    copper = 0xf7b269,
    bus = 0x80dee1
  const cube = new T.BoxGeometry(),
    round = new T.CylinderGeometry(1, 1, 1, 12)
  const up = new T.Vector3(0, 1, 0),
    v = (...p) => new T.Vector3(...p)
  // Share geometry and draw static parts in batches, including the lattice work.
  const batches = new Map(),
    moving = new Map(),
    anchors = []
  const matrix = new T.Object3D()
  function part(shape, color, x, y, z, w, h, d, q) {
    matrix.position.set(x, y, z)
    matrix.scale.set(w, h, d)
    if (q) matrix.quaternion.copy(q)
    else matrix.rotation.set(0, 0, 0)
    matrix.updateMatrix()
    if (!batches.has(shape)) batches.set(shape, [])
    batches.get(shape).push([matrix.matrix.clone(), new T.Color(color)])
  }
  const box = (...args) => part(cube, ...args)
  const pole = (color, x, y, z, r, h) => part(round, color, x, y, z, r, h, r)
  function rod(color, r, a, b) {
    const delta = v(...b).sub(v(...a)),
      mid = v(...a).lerp(v(...b), 0.5)
    part(
      round,
      color,
      ...mid.toArray(),
      r,
      delta.length(),
      r,
      new T.Quaternion().setFromUnitVectors(up, delta.normalize()),
    )
  }
  function span(a, b, sag, color = steel, r = 0.065) {
    let last = a
    for (let j = 1; j <= 16; j++) {
      const t = j / 16,
        p = v(...a).lerp(v(...b), t)
      p.y -= 4 * t * (1 - t) * sag
      rod(color, r, last, p.toArray())
      last = p.toArray()
    }
  }
  function insulator(x, y, z, h, r = 0.21) {
    pole(porcelain, x, y + h / 2, z, r * 0.65, h)
    const n = Math.ceil(h / 0.21)
    for (let j = 0; j < n; j++)
      pole(0x506981, x, y + (h * (j + 0.5)) / n, z, r, 0.09)
    pole(light, x, y + h, z, r * 0.67, 0.18)
  }
  function frame(x, z, h, width) {
    box(pad, x, 0.14, z, width + 0.95, 0.28, 1.35)
    for (const dir of [-1, 1]) {
      box(steel, x + (dir * width) / 2, h / 2, z, 0.16, h, 0.2)
      rod(
        iron,
        0.06,
        [x + (dir * width) / 2, 0.3, z],
        [x - (dir * width) / 2, h, z],
      )
    }
    box(light, x, h, z, width + 0.5, 0.23, 0.38)
  }
  function tower(x, z, h) {
    box(pad, x, 0.2, z, 2.1, 0.4, 2.1)
    for (const a of [-0.63, 0.63])
      for (const b of [-0.63, 0.63]) {
        box(steel, x + a, h / 2, z + b, 0.14, h, 0.14)
        for (let j = 0; j < h; j += 2) {
          rod(steel, 0.055, [x + a, j, z + b], [x - a, j + 2, z + b])
          rod(steel, 0.055, [x + a, j, z + b], [x + a, j + 2, z - b])
        }
      }
  }
  box(0x26394a, 0, -0.83, -5, 85, 1.5, 64)
  box(0x647480, 0, -0.13, -5, 84, 0.26, 63)
  // Service lanes and cable trenches.
  for (const z of [-19, -3, 21]) {
    box(iron, 0, 0.022, z, 81, 0.044, 2.4)
    for (let x = -38; x < 40; x += 4) box(steel, x, 0.05, z, 1.6, 0.02, 0.07)
  }
  for (const x of [-36, 36]) box(iron, x, 0.026, -5, 2.4, 0.05, 60)
  for (let x = -40; x <= 40; x += 4)
    for (const z of [-35, 25]) fence(x, z, 4, 0)
  for (let z = -35; z < 25; z += 4) for (const x of [-40, 40]) fence(x, z, 0, 4)
  function fence(x, z, dx, dz) {
    box(steel, x, 0.8, z, 0.1, 1.6, 0.1)
    if (x + dx > 40) return
    for (const y of [0.25, 0.85, 1.46])
      rod(iron, 0.04, [x, y, z], [x + dx, y, z + dz])
  }
  const phases = [-1, 0, 1]
  // Each disconnector has three ganged moving blades. Unknown positions omit the blades.
  function device(id, x, z, h, breaker = false) {
    const dynamic = new T.Group(),
      blades = []
    scene.add(dynamic)
    const indicator = new T.MeshBasicMaterial()
    frame(x, z, h - 1.4, 3.4)
    box(iron, x, h - 1.86, z, 1.55, 0.76, 0.85)
    const lamp = new T.Mesh(cube, indicator)
    lamp.scale.set(1.24, 0.34, 0.9)
    lamp.position.set(x, h - 1.82, z)
    dynamic.add(lamp)

    for (const f of phases) {
      const px = x + f * 1.35
      if (breaker) {
        pole(steel, px, h - 1.19, z, 0.48, 0.74)
        pole(iron, px, h - 0.96, z, 0.5, 0.1)
      }
      for (const dir of [-1, 1]) {
        const end = z + dir * 0.71
        rod(steel, 0.09, [px, h - 1.4, z], [px, h - 1.4, end])
        insulator(px, h - 1.4, end, 1.4, breaker ? 0.29 : 0.21)
      }
      // Breaker contacts are enclosed. Only disconnectors show a knife blade.
      if (breaker) {
        rod(steel, 0.33, [px, h - 1.05, z - 0.71], [px, h - 1.05, z + 0.71])
        const band = new T.Mesh(round, indicator)
        band.scale.set(0.51, 0.21, 0.51)
        band.position.set(px, h - 1.15, z)
        dynamic.add(band)
        continue
      }
      const hinge = new T.Group()
      hinge.position.set(px, h, z - 0.71)
      const contact = new T.Mesh(cube, indicator)
      contact.position.z = 0.71
      contact.scale.set(0.16, 0.14, 1.42)
      hinge.add(contact)
      dynamic.add(hinge)
      blades.push(hinge)
    }
    const apply = (value) => {
      indicator.color.set(
        value === 1 ? 0x42efbd : value === 0 ? 0xffab59 : 0x9aa9ba,
      )
      for (const blade of blades) {
        blade.visible = value !== undefined
        blade.rotation.x = value === 1 ? 0 : -1.05
      }
    }
    moving.set(id, { position: v(x, h, z), apply })
  }
  // Transverse KPL4 C1 – KIN1 span, with a tapped, earthed branch to TR-1.
  for (const x of [-30, 30]) {
    for (const z of [-33, -25]) tower(x, z, 12)
    for (const y of [11.1, 12]) box(steel, x, y, -29, 0.32, 0.22, 10)
    for (let i = -34; i < -24; i++)
      rod(light, 0.075, [x, 11.1, i], [x, 12, i + 1])
  }
  for (const f of phases) {
    const z = -29 + f * 2.5,
      x = f * 1.35
    for (const side of [-1, 1]) {
      insulator(side * 30, 9.9, z, 1.2, 0.32)
      span([side * 30, 9.9, z], [x, 9.9, z], 1.2, copper, 0.085)
      span([side * 30, 9.9, z], [side * 43, 8.3, z], 0.6, copper)
    }
    rod(copper, 0.09, [x, 9.9, z], [x, 6, -25])
    rod(copper, 0.09, [x, 6, -25], [x, 6, -22.71])
    rod(copper, 0.09, [x, 6, -21.29], [x, 6, -17.71])
    span([x, 6, -16.29], [x, 6.7, -11.5], 0.65, copper, 0.09)
    // Earth switch branches off upstream of 89-02.
    const tapY = 7 + f * 0.65
    const tapZ = -25 + ((z + 25) * (tapY - 6)) / 3.9
    rod(copper, 0.075, [x, tapY, tapZ], [8 + x, tapY, -25.71 + f * 0.4])
    rod(copper, 0.075, [8 + x, tapY, -25.71 + f * 0.4], [8 + x, 6, -25.71])
    rod(iron, 0.09, [8 + x, 6, -24.29], [8 + x, 0, -23])
  }
  device(38059, 8, -25, 6)
  device(38058, 0, -22, 6)
  device(38057, 0, -17, 6, true)
  // Oil tank, radiator banks, conservator, bushings and cooling fans.
  box(pad, 0, 0.23, -10, 10, 0.46, 7)
  box(0x426579, 0, 2.35, -10, 6, 3.8, 4.6)
  for (const y of [0.65, 4.28]) box(steel, 0, y, -10, 6.5, 0.24, 5)
  for (const side of [-1, 1]) {
    for (let i = 0; i < 19; i++)
      box(0x86a5ae, side * 3.65, 2.45, -12.16 + i * 0.24, 1.15, 2.85, 0.105)
    for (const y of [1, 3.9]) box(iron, side * 3.65, y, -10, 0.5, 0.23, 4.8)
    for (const z of [-11, -9]) {
      rod(iron, 0.8, [side * 4.2, 2.45, z], [side * 4.46, 2.45, z])
      rod(steel, 0.64, [side * 4.46, 2.45, z], [side * 4.5, 2.45, z])
      for (let k = 0; k < 6; k++)
        rod(
          iron,
          0.06,
          [side * 4.55, 2.45, z],
          [
            side * 4.55,
            2.45 + 0.63 * Math.sin((k * Math.PI) / 3),
            z + 0.63 * Math.cos((k * Math.PI) / 3),
          ],
        )
    }
  }
  rod(0xd0dedc, 0.59, [-2.8, 5.23, -10], [2.8, 5.23, -10])
  for (const x of [-2, 2]) box(iron, x, 4.7, -10, 0.22, 1, 1)
  box(0xfbc465, 0, 2.6, -7.67, 1.8, 0.65, 0.12)
  device(38060, 0, -5, 3.8)
  for (const f of phases) {
    const x = f * 1.35
    insulator(x, 4.4, -11.5, 2.3, 0.36)
    insulator(x, 4.4, -8.5, 1.25, 0.26)
    rod(bus, 0.085, [x, 5.65, -8.5], [x, 3.8, -5.71])
    rod(bus, 0.085, [x, 3.8, -4.29], [x, 5.6, f])
  }
  // Separate main and transfer buses. Outgoing cables pass under T.
  for (const z of [0, 18]) {
    for (const f of phases) rod(bus, 0.11, [-37, 5.6, z + f], [37, 5.6, z + f])
    for (const x of [-34.5, -18, 0, 18, 34.5]) {
      box(pad, x, 0.2, z, 1.4, 0.4, 3.7)
      for (const k of [-1, 1]) box(steel, x, 2.3, z + k * 1.3, 0.24, 4.6, 0.24)
      box(light, x, 4.6, z, 0.4, 0.26, 3.4)
      for (const f of phases) insulator(x, 4.6, z + f, 1)
    }
  }
  for (const bay of bays) {
    const {
      x,
      devices: [top, br, low, tie],
    } = bay
    device(top, x, 4, 3.5)
    device(br, x, 8, 3.5, true)
    device(low, x, 12, 3.5)
    if (tie) device(tie, x, 15, 3.5)
    for (const f of phases) {
      const px = x + f * 1.35
      const link = (a, b) => rod(light, 0.085, [px, 3.5, a], [px, 3.5, b])
      rod(bus, 0.08, [px, 5.6, f], [px, 3.5, 3.29])
      link(4.71, 7.29)
      link(8.71, 11.29)
      link(12.71, tie ? 14.29 : 15.71)
      rod(bus, 0.08, [px, 3.5, 15.71], [px, 5.6, 18 + f])
      if (tie) {
        rod(iron, 0.115, [px, 3.5, 13.45], [px, 0.12, 13.45])
        pole(steel, px, 1, 13.45, 0.17, 1.8)
      }
    }
    if (tie) box(pad, x, 0.06, 18, 1.35, 0.12, 10)
    anchors.push({ bay, position: v(x, 0, 19) })
  }
  // Fused auxiliary supply at the end of P.
  box(pad, 38, 0.22, 4, 3.8, 0.44, 4)
  box(0x4d7684, 38, 1.6, 4, 3, 2.4, 2.8)
  box(steel, 38, 2.87, 4, 3.3, 0.18, 3)
  for (const f of phases) {
    insulator(38 + f, 2.96, 4, 0.85)
    rod(bus, 0.08, [37, 5.6, f], [38 + f, 4.9, 2.6])
    rod(copper, 0.19, [38 + f, 4.9, 2.6], [38 + f, 3.81, 4])
  }
  for (const [shape, parts] of batches) {
    const mesh = new T.InstancedMesh(
      shape,
      new T.MeshStandardMaterial({ roughness: 0.72 }),
      parts.length,
    )
    parts.forEach(([m, color], i) => {
      mesh.setMatrixAt(i, m)
      mesh.setColorAt(i, color)
    })
    mesh.castShadow = mesh.receiveShadow = true
    scene.add(mesh)
  }
  anchors.push({ bay: transformer, position: v(-4, 4, -10) })
  return { anchors, moving }
}
