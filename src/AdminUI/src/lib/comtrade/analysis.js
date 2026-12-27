/*
 * Numbers computed from a parsed COMTRADE record: drawing envelope, primary or
 * secondary scale, RMS, phasors, symmetrical components, harmonics and CSV.
 * No dependencies.
 * {json:scada} - Copyright 2020-2026 - Ricardo L. Olsen
 */

// first index with time >= t
export function indexAt(time, t) {
  let lo = 0
  let hi = time.length
  while (lo < hi) {
    const mid = (lo + hi) >> 1
    if (time[mid] < t) lo = mid + 1
    else hi = mid
  }
  return lo
}

// the sample nearest to t
export function nearest(time, t) {
  const i = Math.min(indexAt(time, t), time.length - 1)
  return i > 0 && t - time[i - 1] < time[i] - t ? i - 1 : i
}

/*
 * The minimum and maximum of each of `width` columns between t0 and t1, so that
 * a short spike never disappears when zoomed out. Columns without samples are
 * NaN. Also returns the range [lo, hi] of the window.
 */
export function envelope(time, values, t0, t1, width) {
  const min = new Float64Array(width).fill(NaN)
  const max = new Float64Array(width).fill(NaN)
  let lo = Infinity
  let hi = -Infinity
  const scale = width / (t1 - t0 || 1)
  for (let i = indexAt(time, t0); i < time.length && time[i] <= t1; i++) {
    const v = values[i]
    if (Number.isNaN(v)) continue
    const x = Math.min(width - 1, Math.floor((time[i] - t0) * scale))
    if (!(v >= min[x])) min[x] = v
    if (!(v <= max[x])) max[x] = v
    if (v < lo) lo = v
    if (v > hi) hi = v
  }
  return { min, max, lo, hi }
}

// factor that turns the values of a channel into primary or secondary ones;
// null when the file gives no usable ratio
export function scaleTo(channel, side) {
  const { primary, secondary, ps } = channel
  if (!(primary > 0 && secondary > 0) || primary === secondary || (ps !== 'P' && ps !== 'S'))
    return null
  if (side === 'primary') return ps === 'S' ? primary / secondary : 1
  if (side === 'secondary') return ps === 'P' ? secondary / primary : 1
  return 1
}

// samples of the cycle that ends at index i
function cycle(record, i) {
  const period = 1 / (record.frequency || 60)
  const from = indexAt(record.time, record.time[i] - period + period * 1e-6)
  return { from, to: i + 1 }
}

export function rms(record, values, i) {
  const { from, to } = cycle(record, i)
  let sum = 0
  let n = 0
  for (let k = from; k < to; k++)
    if (!Number.isNaN(values[k])) {
      sum += values[k] * values[k]
      n++
    }
  return n ? Math.sqrt(sum / n) : NaN
}

/*
 * The phasor (RMS magnitude, angle in radians against t = 0) of harmonic h over
 * the cycle ending at sample i; null without a full cycle.
 */
export function phasor(record, values, i, h = 1) {
  const f = record.frequency || 60
  const { from, to } = cycle(record, i)
  const n = to - from
  if (n < 4 || record.time[i] - record.time[0] < 0.9 / f) return null
  let re = 0
  let im = 0
  for (let k = from; k < to; k++) {
    const v = values[k]
    if (Number.isNaN(v)) return null
    const a = 2 * Math.PI * f * h * record.time[k]
    re += v * Math.cos(a)
    im -= v * Math.sin(a)
  }
  const c = Math.SQRT2 / n
  return { re: re * c, im: im * c, mag: Math.hypot(re, im) * c, angle: Math.atan2(im, re) }
}

// RMS of each harmonic, 1 to 25 or to half the sample rate
export function harmonics(record, values, i, maxOrder = 25) {
  const { from, to } = cycle(record, i)
  const n = to - from
  const out = []
  for (let h = 1; h <= Math.min(maxOrder, Math.floor((n - 1) / 2)); h++) {
    const p = phasor(record, values, i, h)
    if (!p) break
    out.push({ order: h, mag: p.mag })
  }
  return out
}

// zero, positive and negative sequence of the phasors of phases A, B, C
export function sequence(a, b, c) {
  const rot = (p, deg) => {
    const r = (deg * Math.PI) / 180
    return {
      re: p.re * Math.cos(r) - p.im * Math.sin(r),
      im: p.re * Math.sin(r) + p.im * Math.cos(r),
    }
  }
  const sum = (x, y, z) => {
    const re = (x.re + y.re + z.re) / 3
    const im = (x.im + y.im + z.im) / 3
    return { re, im, mag: Math.hypot(re, im), angle: Math.atan2(im, re) }
  }
  return {
    zero: sum(a, b, c),
    positive: sum(a, rot(b, 120), rot(c, 240)),
    negative: sum(a, rot(b, 240), rot(c, 120)),
  }
}

// CSV of the samples between t0 and t1; analogs and digitals are channel indexes
export function toCsv(record, t0, t1, analogs, digitals, factor = () => 1) {
  const q = (s) => (/[",\r\n]/.test(s) ? '"' + s.replace(/"/g, '""') + '"' : s)
  const head = ['time_s']
  for (const k of analogs) {
    const c = record.analogs[k]
    head.push(q(c.unit ? `${c.id} [${c.unit}]` : c.id))
  }
  for (const k of digitals) head.push(q(record.digitals[k].id))
  const lines = [head.join(',')]
  const factors = analogs.map(factor)
  for (let i = indexAt(record.time, t0); i < record.samples && record.time[i] <= t1; i++) {
    const row = [record.time[i].toFixed(9)]
    analogs.forEach((k, n) => {
      const v = record.analog[k][i]
      row.push(Number.isNaN(v) ? '' : String(Number((v * factors[n]).toPrecision(7))))
    })
    for (const k of digitals) row.push(String(record.digital[k][i]))
    lines.push(row.join(','))
  }
  return lines.join('\r\n') + '\r\n'
}
