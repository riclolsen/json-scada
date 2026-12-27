// Time series helpers. The historian and the live feed hold changes only, so a
// value is valid until the next sample: every series is a step line, and its
// average is weighted by time. Pure functions, covered by series.test.ts.

export interface Sample {
  /** Epoch milliseconds. */
  t: number
  v: number
  /** False when the quality was not good. */
  good: boolean
}

/** Union of two sorted lists by time; the second one wins for an equal time. */
export function mergeSamples(a: Sample[], b: Sample[]): Sample[] {
  if (a.length === 0) return b
  if (b.length === 0) return a
  if (a[a.length - 1].t < b[0].t) return [...a, ...b]
  const merged: Sample[] = []
  let i = 0
  let j = 0
  while (i < a.length || j < b.length) {
    if (j >= b.length || (i < a.length && a[i].t < b[j].t)) merged.push(a[i++])
    else {
      if (i < a.length && a[i].t === b[j].t) i++
      merged.push(b[j++])
    }
  }
  return merged
}

/** History followed by the live samples that are newer than it. */
export function appendLive(history: Sample[], live: Sample[]): Sample[] {
  if (history.length === 0) return live
  const last = history[history.length - 1].t
  const newer = live.filter((sample) => sample.t > last)
  return newer.length === 0 ? history : [...history, ...newer]
}

/** Drop samples before `from`, keeping the one that gives the value at `from`. */
export function trimBefore(samples: Sample[], from: number): Sample[] {
  const index = indexAt(samples, from)
  return index <= 0 ? samples : samples.slice(index)
}

/** Index of the last sample at or before `t`, -1 when there is none. */
export function indexAt(samples: Sample[], t: number): number {
  let low = 0
  let high = samples.length - 1
  let found = -1
  while (low <= high) {
    const middle = (low + high) >> 1
    if (samples[middle].t <= t) {
      found = middle
      low = middle + 1
    } else high = middle - 1
  }
  return found
}

/** Sample in effect at `t`: none before the first one or after `until`. */
export function sampleAt(
  samples: Sample[],
  t: number,
  until: number
): Sample | null {
  if (t > until) return null
  const index = indexAt(samples, t)
  return index < 0 ? null : samples[index]
}

export interface Stats {
  min: number
  max: number
  /** Weighted by the time each value lasted. */
  avg: number
  last: number
}

/** Statistics of the good values in effect between `from` and `to`. */
export function seriesStats(
  samples: Sample[],
  from: number,
  to: number
): Stats | null {
  let min = Infinity
  let max = -Infinity
  let sum = 0
  let time = 0
  let last = NaN
  for (let i = Math.max(0, indexAt(samples, from)); i < samples.length; i++) {
    const { t, v, good } = samples[i]
    if (t > to) break
    if (!good || !Number.isFinite(v)) continue
    const end = i + 1 < samples.length ? Math.min(to, samples[i + 1].t) : to
    const lasted = Math.max(0, end - Math.max(from, t))
    min = Math.min(min, v)
    max = Math.max(max, v)
    sum += v * lasted
    time += lasted
    last = v
  }
  if (min > max) return null
  return { min, max, avg: time > 0 ? sum / time : last, last }
}

export interface StepPaths {
  good: string
  /** Stretches whose quality was not good, drawn apart. */
  bad: string
}

/**
 * Step line as SVG paths. Samples that fall in the same pixel column are drawn
 * as one vertical stroke from their minimum to their maximum, so no spike is
 * lost and the path stays small however many samples there are.
 */
export function stepPaths(
  samples: Sample[],
  from: number,
  to: number,
  /** The last value is held until here. */
  until: number,
  x: (t: number) => number,
  y: (v: number) => number
): StepPaths {
  const paths = { good: '', bad: '' }
  const end = Math.min(to, until)
  const n = (value: number) => value.toFixed(1)
  let previousY: number | null = null
  let previousGood = true

  let i = Math.max(0, indexAt(samples, from))
  while (i < samples.length && samples[i].t <= end) {
    const { v, good } = samples[i]
    const x0 = x(Math.max(from, samples[i].t))
    if (!Number.isFinite(v)) {
      previousY = null
      i++
      continue
    }
    let min = v
    let max = v
    let last = v
    let next = i + 1
    while (
      next < samples.length &&
      samples[next].t <= end &&
      samples[next].good === good &&
      Number.isFinite(samples[next].v) &&
      Math.floor(x(samples[next].t)) === Math.floor(x0)
    ) {
      last = samples[next].v
      min = Math.min(min, last)
      max = Math.max(max, last)
      next++
    }
    const x1 = x(next < samples.length ? Math.min(end, samples[next].t) : end)
    let path = ''
    if (previousY !== null && previousGood === good) path += `V${n(y(v))}`
    else path += `M${n(x0)} ${n(y(v))}`
    if (min !== max) path += `V${n(y(min))}V${n(y(max))}V${n(y(last))}`
    path += `H${n(Math.max(x0, x1))}`
    if (good) paths.good += path
    else paths.bad += path
    previousY = y(last)
    previousGood = good
    i = next
  }
  return paths
}

const TIME_STEPS = [
  1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 10800, 21600,
  43200, 86400, 172800, 604800, 1209600, 2592000,
].map((seconds) => seconds * 1000)

export interface TimeTicks {
  ticks: number[]
  step: number
}

/** Round times in the local time zone, at most `count` of them. */
export function timeTicks(from: number, to: number, count: number): TimeTicks {
  const step =
    TIME_STEPS.find((candidate) => (to - from) / candidate <= count) ??
    TIME_STEPS[TIME_STEPS.length - 1]
  const offset = new Date(from).getTimezoneOffset() * 60_000
  const ticks: number[] = []
  for (
    let t = Math.ceil((from - offset) / step) * step + offset;
    t <= to;
    t += step
  )
    ticks.push(t)
  return { ticks, step }
}

export type Grouping = 'unit' | 'separate' | 'together'

export interface ChartGroup {
  key: string
  unit: string
  tags: string[]
}

/** More lines than this in one chart cannot be followed. */
export const MAX_LINES = 6
/** Values further apart than this ratio flatten each other on one axis. */
export const MAX_RATIO = 3

/**
 * Split the tags into charts. Only values of the same unit share an axis when
 * grouping by unit, and only of a similar level (a 13.8 kV bus is a flat line
 * beside a 230 kV one); tags without a unit, and digitals, get their own chart.
 * Two lines of the same colour never share a chart.
 */
export function groupTags(
  tags: { tag: string; unit: string; digital: boolean; slot: number; level?: number }[],
  grouping: Grouping
): ChartGroup[] {
  const groups: (ChartGroup & { slots: Set<number>; open: boolean; level: number })[] = []
  const similar = (a: number, b: number) =>
    a === 0 || b === 0 || Math.max(a, b) / Math.min(a, b) <= MAX_RATIO
  for (const { tag, unit, digital, slot, level: signed = 0 } of tags) {
    const level = Number.isFinite(signed) ? Math.abs(signed) : 0
    const shares = !digital && (grouping === 'together' || (grouping === 'unit' && unit !== ''))
    const group =
      shares ?
        groups.find(
          (candidate) =>
            candidate.open &&
            (grouping === 'together' ||
              (candidate.unit === unit && similar(candidate.level, level))) &&
            candidate.tags.length < MAX_LINES &&
            !candidate.slots.has(slot)
        )
      : undefined
    if (group) {
      group.tags.push(tag)
      group.slots.add(slot)
      group.level ||= level
      if (group.unit !== unit) group.unit = ''
    } else
      groups.push({ key: tag, unit, tags: [tag], slots: new Set([slot]), open: shares, level })
  }
  return groups.map(({ key, unit, tags }) => ({ key, unit, tags }))
}
