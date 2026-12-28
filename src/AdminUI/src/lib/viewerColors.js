// Text colors of the Alarms, Tabular and Events viewer grids, for at least
// 4.5:1 contrast on their rows. The light theme ones are settings
// (viewersConfig.js); these are for the dark theme.
export const DarkColors = {
  alarm: '#82b1ff', // unacknowledged
  ack: '#4db6bc', // acknowledged (Alarms and Tabular)
  fail: '#aaaaaa', // failed value (Tabular)
}

// the darker of the two row backgrounds of each theme (striped rows)
const LIGHT_ROW = [249, 249, 249]
const DARK_ROW = [25, 35, 49]
const MIN_CONTRAST = 4.5

let context = null
function rgb(color) {
  context ||= document.createElement('canvas').getContext('2d')
  context.fillStyle = color
  const hex = context.fillStyle // normalized to #rrggbb
  return [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16))
}
function luminance(color) {
  const [r, g, b] = color.map((v) => {
    v /= 255
    return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}
function contrast(a, b) {
  const [high, low] = [luminance(a), luminance(b)].sort((x, y) => y - x)
  return (high + 0.05) / (low + 0.05)
}

// A named color (station, priority) keeps its hue, darkened on light rows or
// lightened on dark ones as far as needed.
const cache = new Map()
export function readable(color, dark) {
  if (!color) return color
  const key = color + (dark ? ' d' : ' l')
  let result = cache.get(key)
  if (result) return result
  const from = rgb(color)
  const row = dark ? DARK_ROW : LIGHT_ROW
  let mixed = from
  for (let t = 0.05; t <= 1 && contrast(mixed, row) < MIN_CONTRAST; t += 0.05)
    mixed = from.map((v) => Math.round(v + ((dark ? 255 : 0) - v) * t))
  result = mixed === from ? color : `rgb(${mixed.join(', ')})`
  cache.set(key, result)
  return result
}

// black or white, the one that reads better on the background
export function textOn(background) {
  const bg = rgb(background)
  return contrast(bg, [0, 0, 0]) >= contrast(bg, [255, 255, 255]) ? '#000' : '#fff'
}

// Priority badge: filled while unacknowledged, outlined afterwards. The text of
// an outlined badge has the color of its row.
export function priorityBadge(background, filled, dark) {
  return filled
    ? { backgroundColor: background, color: textOn(background) }
    : { boxShadow: `inset 0 0 0 1.5px ${readable(background, dark)}`, color: 'inherit' }
}
