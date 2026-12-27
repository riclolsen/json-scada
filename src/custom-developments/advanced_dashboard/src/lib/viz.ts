// Visualization tokens and pure helpers shared by every view: formatting,
// quality, alarm state, limits and scales. No React and no data access here.
//
// Colours are CSS variables defined for the dark and the light theme in
// src/styles/globals.css. The categorical series colours passed the colour
// vision, lightness, chroma and contrast checks on both chart surfaces in this
// order: re-check them when changing a value or the order.

import type { DataPoint } from './scadaOpcApi'

export const viz = {
  surface1: 'var(--surface-1)',
  surface2: 'var(--surface-2)',
  ink1: 'var(--ink-1)',
  ink2: 'var(--ink-2)',
  /** Axis labels and secondary copy, and marks of readings that are not good. */
  ink3: 'var(--ink-3)',
  grid: 'var(--grid)',
  axis: 'var(--axis)',
  series1: 'var(--series-1)',
  warning: 'var(--status-warning)',
  critical: 'var(--status-critical)',
} as const

/** Number of categorical colours. A slot belongs to a tag, not to its position. */
export const SERIES_SLOTS = 8

export function seriesColor(slot: number | undefined): string {
  return `var(--series-${((slot ?? 0) % SERIES_SLOTS) + 1})`
}

/**
 * Colour slot of each tag. Tags keep the slot they have; a new tag takes the
 * least used one, so removing a tag never repaints the others.
 */
export function assignSlots(
  tags: string[],
  current: Record<string, number>
): Record<string, number> {
  const used = new Array<number>(SERIES_SLOTS).fill(0)
  const slots: Record<string, number> = {}
  for (const tag of tags) {
    const slot = Object.hasOwn(current, tag) ? current[tag] : undefined
    if (slot !== undefined && Number.isInteger(slot) && slot >= 0 && slot < SERIES_SLOTS) {
      slots[tag] = slot
      used[slot]++
    }
  }
  for (const tag of tags) {
    if (Object.hasOwn(slots, tag)) continue
    const slot = used.indexOf(Math.min(...used))
    slots[tag] = slot
    used[slot]++
  }
  return slots
}

export type QualityTone = 'good' | 'warning' | 'critical' | 'unknown'

export interface QualityInfo {
  tone: QualityTone
  label: string
}

/**
 * Map an OPC status code to a state. The top two bits of the code carry the
 * severity: 00 good, 01 uncertain, 10/11 bad.
 */
export function qualityInfo(quality: number | undefined | null): QualityInfo {
  if (typeof quality !== 'number' || !Number.isFinite(quality))
    return { tone: 'unknown', label: 'No data' }
  switch ((quality >>> 30) & 0b11) {
    case 0:
      return { tone: 'good', label: 'Good' }
    case 1:
      return { tone: 'warning', label: 'Uncertain' }
    default:
      return { tone: 'critical', label: 'Bad' }
  }
}

export function isGood(quality: number | undefined | null): boolean {
  return qualityInfo(quality).tone === 'good'
}

const RANGE_LABELS: Record<string, string> = {
  '1': 'High',
  '2': 'High high',
  '3': 'High high high',
  '-1': 'Low',
  '-2': 'Low low',
  '-3': 'Low low low',
}

export interface AlarmInfo {
  label: string
  /** Second and third limits are critical, everything else is a warning. */
  tone: 'warning' | 'critical'
}

/** Alarm state of a point, null when it is not in alarm. */
export function alarmInfo(point: DataPoint | undefined): AlarmInfo | null {
  if (!point || point.alarmDisabled) return null
  const range = point.alarmRange ?? 0
  if (range !== 0)
    return {
      label: `${RANGE_LABELS[String(range)] ?? 'Limit'} alarm`,
      tone: Math.abs(range) > 1 ? 'critical' : 'warning',
    }
  return point.alarmed ? { label: 'In alarm', tone: 'warning' } : null
}

export type PointKind = 'analog' | 'digital' | 'text'

export function pointKind(point: DataPoint | undefined): PointKind {
  if (point?.type === 'digital') return 'digital'
  if (point?.type === 'string' || point?.type === 'json') return 'text'
  return 'analog'
}

/** Shortest text that still names the point; the tag is always shown beside it. */
export function pointTitle(point: DataPoint | undefined, tag: string): string {
  if (!point) return tag
  const last = point.description.split('~').pop()
  return point.ungroupedDescription?.trim() || last?.trim() || tag
}

/** Station and bay of a point. */
export function pointPlace(point: DataPoint | undefined): string {
  if (!point) return ''
  return [point.group1, point.group2].filter(Boolean).join(' · ')
}

/** Keeps enough digits to read a change at any magnitude. */
export function formatValue(value: number | undefined | null): string {
  if (typeof value !== 'number' || !Number.isFinite(value)) return '--'
  const magnitude = Math.abs(value)
  if (magnitude >= 1e7)
    return new Intl.NumberFormat(undefined, {
      notation: 'compact',
      maximumFractionDigits: 2,
    }).format(value)
  if (magnitude > 0 && magnitude < 0.001) return value.toExponential(2)
  return new Intl.NumberFormat(undefined, {
    maximumFractionDigits:
      magnitude >= 1000 ? 1
      : magnitude >= 1 ? 2
      : 4,
  }).format(value)
}

/** Value of a reading of a point, without unit: state text of digitals. */
export function formatReading(
  point: DataPoint | undefined,
  value: number | undefined | null = point?.value
): string {
  if (pointKind(point) === 'text') return point?.valueString || '--'
  if (pointKind(point) === 'digital') {
    if (typeof value !== 'number' || !Number.isFinite(value)) return '--'
    const text = value ? point?.stateTextTrue : point?.stateTextFalse
    return text?.trim() || (value ? 'ON' : 'OFF')
  }
  return formatValue(value)
}

/** Axis tick label with the decimals that the tick step needs. */
export function formatTick(value: number, step = 0): string {
  if (!Number.isFinite(value)) return ''
  const magnitude = Math.abs(value)
  if (magnitude >= 1e6) return `${Number((value / 1e6).toFixed(2))}M`
  if (magnitude >= 1e4 && (step === 0 || step >= 100))
    return `${Number((value / 1e3).toFixed(1))}k`
  if (magnitude > 0 && magnitude < 0.001) return value.toExponential(0)
  const decimals =
    step > 0 ? Math.min(6, Math.max(0, -Math.floor(Math.log10(step) + 1e-9)))
    : Number.isInteger(value) ? 0
    : 2
  return value.toFixed(decimals)
}

export function formatClock(date: Date | null | undefined): string {
  if (!date || Number.isNaN(date.getTime())) return '--:--:--'
  return date.toLocaleTimeString()
}

export function formatTimestamp(date: Date | null | undefined): string {
  if (!date || Number.isNaN(date.getTime())) return '--'
  return date.toLocaleString()
}

/** Compact age: "4 s", "12 min", "3 h", "5 d". */
export function formatAge(from: Date | null | undefined, now: number): string {
  if (!from) return '--'
  const seconds = Math.max(0, Math.round((now - from.getTime()) / 1000))
  if (seconds < 60) return `${seconds} s`
  if (seconds < 3600) return `${Math.floor(seconds / 60)} min`
  if (seconds < 86400) return `${Math.floor(seconds / 3600)} h`
  return `${Math.floor(seconds / 86400)} d`
}

export interface Limit {
  value: number
  label: string
  high: boolean
  tone: 'warning' | 'critical'
}

/** Alarm limits that are set on the point, lowest first. */
export function pointLimits(point: DataPoint | undefined): Limit[] {
  if (!point || pointKind(point) !== 'analog') return []
  const all: [number | undefined, string, boolean, Limit['tone']][] = [
    [point.lololoLimit, 'LoLoLo', false, 'critical'],
    [point.loloLimit, 'LoLo', false, 'critical'],
    [point.loLimit, 'Lo', false, 'warning'],
    [point.hiLimit, 'Hi', true, 'warning'],
    [point.hihiLimit, 'HiHi', true, 'critical'],
    [point.hihihiLimit, 'HiHiHi', true, 'critical'],
  ]
  return all
    .filter(([value]) => typeof value === 'number' && Number.isFinite(value))
    .map(([value, label, high, tone]) => ({ value: value as number, label, high, tone }))
    .sort((a, b) => a.value - b.value)
}

export function niceStep(rough: number): number {
  const magnitude = Math.pow(10, Math.floor(Math.log10(Math.abs(rough) || 1)))
  const normalized = rough / magnitude
  if (normalized <= 1) return magnitude
  if (normalized <= 2) return 2 * magnitude
  if (normalized <= 5) return 5 * magnitude
  return 10 * magnitude
}

export interface Scale {
  min: number
  max: number
  step: number
  ticks: number[]
}

/** Scale with readable ends and ticks around the values; `zero` keeps 0 in it. */
export function niceScale(values: number[], count = 4, zero = false): Scale {
  let lo = Infinity
  let hi = -Infinity
  for (const value of zero ? [0, ...values] : values) {
    if (!Number.isFinite(value)) continue
    if (value < lo) lo = value
    if (value > hi) hi = value
  }
  if (lo > hi) [lo, hi] = [0, 1]
  if (lo === hi) {
    // A constant value gets room on both sides, in proportion to its size.
    const pad = Math.abs(lo) * 0.05 || 1
    if (zero && lo === 0) hi = 1
    else [lo, hi] = [lo - pad, hi + pad]
  }
  const step = niceStep((hi - lo) / count)
  const min = Math.floor(lo / step + 1e-9) * step
  const max = Math.ceil(hi / step - 1e-9) * step
  const ticks: number[] = []
  for (let i = 0; min + i * step <= max + step / 2; i++)
    ticks.push(Number((min + i * step).toPrecision(12)))
  return { min, max, step, ticks }
}

/** Gauge scale: around the limits when there are any, else around the readings. */
export function gaugeScale(point: DataPoint, observed: number[]): Scale {
  const limits = pointLimits(point).map((limit) => limit.value)
  if (limits.length === 0) return niceScale([...observed, point.value], 4, true)
  // One limit alone gives no width: anchor the scale at zero.
  if (limits.length === 1) return niceScale([...limits, point.value], 4, true)
  const margin = (limits[limits.length - 1] - limits[0]) * 0.25
  return niceScale(
    [limits[0] - margin, limits[limits.length - 1] + margin, point.value],
    4
  )
}

/** One CSV document; text that a spreadsheet would run as a formula is escaped. */
export function toCsv(rows: (string | number | null | undefined)[][]): string {
  return rows
    .map((row) =>
      row
        .map((cell) => {
          if (cell === null || cell === undefined) return ''
          if (typeof cell === 'number') return Number.isFinite(cell) ? String(cell) : ''
          const text = /^[=+\-@\t\r]/.test(cell) ? `'${cell}` : cell
          return /[",\n\r]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text
        })
        .join(',')
    )
    .join('\r\n')
}
