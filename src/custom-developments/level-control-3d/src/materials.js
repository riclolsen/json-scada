import * as T from 'three'

// Every texture is drawn here, so the app needs no image files.
let seed = 7
const random = () => ((seed = (seed * 16807) % 2147483647) - 1) / 2147483646

export function canvasTexture(width, height, draw, { data, repeat } = {}) {
  const canvas = document.createElement('canvas')
  canvas.width = width
  canvas.height = height
  draw(canvas.getContext('2d'), width, height)
  const texture = new T.CanvasTexture(canvas)
  if (!data) texture.colorSpace = T.SRGBColorSpace
  texture.anisotropy = 8
  if (repeat) {
    texture.wrapS = texture.wrapT = T.RepeatWrapping
    texture.repeat.set(...repeat)
  }
  return texture
}

function blotches(g, w, h, count, size, color) {
  for (let i = 0; i < count; i++) {
    const x = random() * w,
      y = random() * h,
      r = size * (0.3 + random())
    // Wrap at the edges to keep the texture tileable.
    for (const dx of [-w, 0, w])
      for (const dy of [-h, 0, h]) {
        if (x + dx + r < 0 || x + dx - r > w || y + dy + r < 0 || y + dy - r > h) continue
        const fade = g.createRadialGradient(x + dx, y + dy, 0, x + dx, y + dy, r)
        fade.addColorStop(0, color(random()))
        fade.addColorStop(1, 'transparent')
        g.fillStyle = fade
        g.fillRect(x + dx - r, y + dy - r, 2 * r, 2 * r)
      }
  }
}
function speckle(g, w, h, amount) {
  const image = g.getImageData(0, 0, w, h)
  for (let i = 0; i < image.data.length; i += 4) {
    const n = (random() - 0.5) * amount
    for (let c = 0; c < 3; c++) image.data[i + c] += n
  }
  g.putImageData(image, 0, 0)
}

const concrete = (repeat, base, data) =>
  canvasTexture(
    1024,
    1024,
    (g, w, h) => {
      g.fillStyle = base
      g.fillRect(0, 0, w, h)
      blotches(g, w, h, 90, 170, (r) =>
        r > 0.5 ? 'rgba(255,250,240,.09)' : 'rgba(25,30,35,.11)',
      )
      blotches(g, w, h, 160, 26, () => 'rgba(20,24,28,.10)')
      speckle(g, w, h, data ? 40 : 20)
      g.strokeStyle = 'rgba(30,34,38,.55)' // saw-cut joints
      g.lineWidth = 4
      g.strokeRect(0, 0, w, h)
    },
    { data, repeat },
  )
const brushed = (vertical) =>
  canvasTexture(
    512,
    512,
    (g, w, h) => {
      g.fillStyle = '#8a8a8a'
      g.fillRect(0, 0, w, h)
      for (let i = 0; i < 2600; i++) {
        g.fillStyle = `rgba(${random() > 0.5 ? '255,255,255' : '0,0,0'},${random() * 0.12})`
        const p = random() * w,
          q = random() * h,
          l = 60 + random() * 300
        if (vertical) g.fillRect(p, q - l / 2, 1, l)
        else g.fillRect(p - l / 2, q, l, 1)
      }
    },
    { data: true, repeat: [2, 1] },
  )
const siding = (data) =>
  canvasTexture(
    256,
    256,
    (g, w, h) => {
      for (let x = 0; x < w; x++) {
        const s = Math.max(-0.6, Math.min(0.6, Math.sin((x / w) * Math.PI * 8))) / 0.6
        const v = data ? 128 + 100 * s : 176 + 9 * s
        g.fillStyle = data ? `rgb(${v},${v},${v})` : `rgb(${v - 6},${v + 3},${v + 8})`
        g.fillRect(x, 0, 1, h)
      }
      if (!data) {
        blotches(g, w, h, 24, 90, () => 'rgba(40,45,50,.07)')
        speckle(g, w, h, 8)
      }
    },
    { data, repeat: [9, 2] },
  )

const std = (color, roughness, metalness = 0, extra = {}) =>
  new T.MeshStandardMaterial({ color, roughness, metalness, ...extra })

export function createMaterials() {
  const brush = brushed(false)
  return {
    floor: std(0xffffff, 0.62, 0, {
      map: concrete([4, 3], '#8d918f'),
      roughnessMap: concrete([4, 3], '#c4c4c4', true),
    }),
    plinth: std(0xffffff, 0.8, 0, { map: concrete([1, 0.5], '#a3a5a0') }),
    wall: std(0xffffff, 0.55, 0.15, {
      map: siding(false),
      bumpMap: siding(true),
      bumpScale: 3,
    }),
    lowerWall: std(0xffffff, 0.85, 0, { map: concrete([5, 0.4], '#9a9c98') }),
    stainless: std(0xd6dadd, 0.55, 1, { roughnessMap: brush, side: T.DoubleSide }),
    pipe: std(0xc4c9cc, 0.55, 1, { roughnessMap: brush }),
    flange: std(0xaab0b4, 0.38, 1),
    bolt: std(0x6d7378, 0.4, 1),
    chrome: std(0xeef2f4, 0.12, 1),
    galvanized: std(0x9da5a9, 0.6, 0.7),
    beam: std(0x4a5a66, 0.6, 0.3),
    blue: std(0x16509a, 0.38, 0.15),
    navy: std(0x123a6d, 0.42, 0.15),
    yellow: std(0xf0b418, 0.45, 0.05),
    red: std(0xb8231d, 0.4, 0.05),
    green: std(0x1c7a46, 0.5, 0.05),
    cast: std(0x45525c, 0.65, 0.4),
    black: std(0x15181b, 0.55, 0.1),
    rubber: std(0x22262a, 0.85),
    cabinet: std(0xc9cdca, 0.48, 0.12),
    face: std(0xb9beba, 0.42, 0.2),
    white: std(0xf0f1ee, 0.5),
    cable: std(0x2b2f33, 0.7),
    glass: new T.MeshPhysicalMaterial({
      color: 0xdff4ff,
      roughness: 0.03,
      metalness: 0,
      transparent: true,
      opacity: 0.13,
      clearcoat: 1,
      side: T.DoubleSide,
      depthWrite: false,
    }),
  }
}

/** Painted or engraved text on a plane facing +z. */
export function plate(text, width, height, options = {}) {
  const {
    color = '#14181b',
    background = '#eceeea',
    border = true,
    size = 0.62,
    glow = false,
  } = options
  const scale = Math.min(1400, 1024 / width)
  const lines = String(text).split('\n')
  const map = canvasTexture(Math.round(width * scale), Math.round(height * scale), (g, w, h) => {
    if (background) {
      g.fillStyle = background
      g.fillRect(0, 0, w, h)
    }
    if (border && background) {
      g.strokeStyle = 'rgba(0,0,0,.45)'
      g.lineWidth = h * 0.05
      g.strokeRect(0, 0, w, h)
    }
    g.fillStyle = color
    g.textAlign = 'center'
    g.textBaseline = 'middle'
    let px = (h / lines.length) * size
    g.font = `600 ${px}px "Segoe UI", Roboto, Arial, sans-serif`
    const wide = Math.max(...lines.map((line) => g.measureText(line).width))
    if (wide > w * 0.92) {
      px *= (w * 0.92) / wide
      g.font = `600 ${px}px "Segoe UI", Roboto, Arial, sans-serif`
    }
    lines.forEach((line, i) => g.fillText(line, w / 2, ((i + 0.54) * h) / lines.length))
  })
  const material = glow
    ? new T.MeshBasicMaterial({ map, transparent: !background, toneMapped: false })
    : new T.MeshStandardMaterial({ map, roughness: 0.6, transparent: !background })
  return new T.Mesh(new T.PlaneGeometry(width, height), material)
}

/** A screen or LCD redrawn only when its key changes. */
export function screen(width, height, pixels, draw) {
  const canvas = document.createElement('canvas')
  canvas.width = pixels
  canvas.height = Math.round((pixels * height) / width)
  const g = canvas.getContext('2d')
  const map = new T.CanvasTexture(canvas)
  map.colorSpace = T.SRGBColorSpace
  map.anisotropy = 8
  const mesh = new T.Mesh(
    new T.PlaneGeometry(width, height),
    new T.MeshBasicMaterial({ map, toneMapped: false }),
  )
  let last
  mesh.show = (...args) => {
    const key = JSON.stringify(args)
    if (key === last) return
    last = key
    g.setTransform(1, 0, 0, 1, 0, 0)
    draw(g, canvas.width, canvas.height, ...args)
    map.needsUpdate = true
  }
  return mesh
}

/** Seven-segment style instrument display: value, unit and tag line. */
export function lcd(width, height, title) {
  return screen(width, height, 320, (g, w, h, text, unit = '', mode = 'live') => {
    const [paper, ink] = {
      live: ['#0b1a14', '#7dffb8'],
      pending: ['#241700', '#ffbe3d'],
      sending: ['#071b2b', '#6cc8ff'],
      bad: ['#1a1c1e', '#8b9196'],
    }[mode]
    g.fillStyle = paper
    g.fillRect(0, 0, w, h)
    const top = title ? h * 0.26 : 0
    if (title) {
      g.fillStyle = ink
      g.globalAlpha = 0.75
      g.font = `600 ${h * 0.2}px Arial, sans-serif`
      g.textAlign = 'left'
      g.textBaseline = 'middle'
      g.fillText(title, w * 0.05, h * 0.16)
      g.globalAlpha = 1
    }
    g.fillStyle = ink
    g.textBaseline = 'middle'
    g.textAlign = 'right'
    let px = (h - top) * 0.82
    g.font = `600 ${h * (title ? 0.24 : 0.34)}px Arial, sans-serif`
    const unitWidth = unit ? w * 0.03 + g.measureText(unit).width : 0
    g.font = `700 ${px}px Consolas, "DejaVu Sans Mono", monospace`
    const room = w * 0.92 - unitWidth
    const wide = g.measureText(text).width
    if (wide > room) g.font = `700 ${(px *= room / wide)}px Consolas, "DejaVu Sans Mono", monospace`
    g.fillText(text, w * 0.95 - unitWidth, top + (h - top) * 0.54)
    if (unit) {
      g.font = `600 ${h * (title ? 0.24 : 0.34)}px Arial, sans-serif`
      g.fillText(unit, w * 0.96, h * 0.8)
    }
  })
}
