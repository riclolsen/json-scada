// Run with `npm test` (Node.js runs the TypeScript file directly).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { DataPoint } from './scadaOpcApi.ts'
import {
  appendLive,
  groupTags,
  mergeSamples,
  sampleAt,
  seriesStats,
  stepPaths,
  timeTicks,
  trimBefore,
  type Sample,
} from './series.ts'
import {
  alarmInfo,
  assignSlots,
  formatReading,
  formatTick,
  gaugeScale,
  niceScale,
  pointLimits,
  toCsv,
} from './viz.ts'

const s = (t: number, v: number, good = true): Sample => ({ t, v, good })
const point = (extra: Partial<DataPoint>): DataPoint => ({
  name: 'T',
  value: 0,
  valueString: '',
  quality: 0,
  timestamp: null,
  group1: '',
  group2: '',
  description: '',
  type: 'analog',
  ...extra,
})

test('merging keeps the order, and one sample for each time', () => {
  assert.deepEqual(
    mergeSamples([s(1, 1), s(3, 3), s(5, 5)], [s(3, 30), s(4, 4), s(9, 9)]),
    [s(1, 1), s(3, 30), s(4, 4), s(5, 5), s(9, 9)]
  )
  assert.deepEqual(mergeSamples([], [s(1, 1)]), [s(1, 1)])
})

test('live samples only extend the history', () => {
  assert.deepEqual(appendLive([s(1, 1), s(5, 5)], [s(4, 4), s(6, 6)]), [
    s(1, 1),
    s(5, 5),
    s(6, 6),
  ])
})

test('the value before the window is kept, as it is still in effect', () => {
  assert.deepEqual(trimBefore([s(1, 1), s(2, 2), s(8, 8)], 5), [s(2, 2), s(8, 8)])
})

test('a value holds until the next sample, and not after the last read', () => {
  const samples = [s(10, 1), s(20, 2)]
  assert.equal(sampleAt(samples, 5, 100), null)
  assert.equal(sampleAt(samples, 15, 100)?.v, 1)
  assert.equal(sampleAt(samples, 99, 100)?.v, 2)
  assert.equal(sampleAt(samples, 101, 100), null)
})

test('the average is weighted by time and skips bad quality', () => {
  // 10 for 90 ms, then 20 for 10 ms
  assert.deepEqual(seriesStats([s(0, 10), s(90, 20)], 0, 100), {
    min: 10,
    max: 20,
    avg: 11,
    last: 20,
  })
  assert.equal(seriesStats([s(0, 10), s(50, 999, false)], 0, 100)?.max, 10)
  assert.equal(seriesStats([s(0, 1, false)], 0, 100), null)
  // the value in effect before the window counts
  assert.equal(seriesStats([s(-50, 7)], 0, 100)?.avg, 7)
})

test('steps: held values, bad stretches apart, spikes in one pixel kept', () => {
  const x = (t: number) => t
  const y = (v: number) => v
  assert.equal(
    stepPaths([s(0, 1), s(10, 5)], 0, 20, 20, x, y).good,
    'M0.0 1.0H10.0V5.0H20.0'
  )
  const mixed = stepPaths([s(0, 1), s(10, 5, false), s(15, 2)], 0, 20, 18, x, y)
  assert.equal(mixed.good, 'M0.0 1.0H10.0M15.0 2.0H18.0')
  assert.equal(mixed.bad, 'M10.0 5.0H15.0')
  const spike = stepPaths([s(0, 1), s(0.2, 99), s(0.4, 1)], 0, 20, 20, x, y)
  assert.ok(spike.good.includes('V99.0'))
  // a long series stays bounded by the width
  const many = Array.from({ length: 50_000 }, (_, i) => s(i / 100, i % 7))
  assert.ok(stepPaths(many, 0, 500, 500, x, y).good.length < 500 * 40)
})

test('time ticks are round and not too many', () => {
  const from = new Date(2026, 0, 5, 10, 7, 13).getTime()
  const { ticks, step } = timeTicks(from, from + 3600_000, 6)
  assert.equal(step, 600_000)
  assert.ok(ticks.length <= 7)
  assert.ok(ticks.every((t) => new Date(t).getMinutes() % 10 === 0))
})

test('charts: one unit each, no shared colour, digitals apart', () => {
  const tag = (name: string, unit: string, slot: number, digital = false) => ({
    tag: name, unit, slot, digital,
  })
  const tags = [
    tag('a', 'kV', 0), tag('b', 'A', 1), tag('c', 'kV', 2), tag('d', 'kV', 0),
    tag('e', '', 3), tag('f', '', 4), tag('g', '', 5, true),
  ]
  const lists = (grouping: 'unit' | 'separate' | 'together') =>
    groupTags(tags, grouping).map((group) => group.tags.join(''))
  assert.deepEqual(lists('unit'), ['ac', 'b', 'd', 'e', 'f', 'g'])
  assert.deepEqual(lists('separate'), ['a', 'b', 'c', 'd', 'e', 'f', 'g'])
  assert.deepEqual(lists('together'), ['abcef', 'd', 'g'])
  assert.equal(groupTags(tags, 'together')[0].unit, '')
  // same unit, levels too far apart to share an axis
  const buses = [230, 69, 72, -200, 0].map((level, i) => ({ ...tag(`${i}`, 'kV', i), level }))
  assert.deepEqual(groupTags(buses, 'unit').map((g) => g.tags.join('')), ['034', '12'])
})

test('a tag keeps its colour when others leave', () => {
  const before = assignSlots(['a', 'b', 'c'], {})
  assert.deepEqual(before, { a: 0, b: 1, c: 2 })
  assert.deepEqual(assignSlots(['b', 'c', 'd'], before), { b: 1, c: 2, d: 0 })
  // names of Object.prototype are plain tags
  assert.equal(assignSlots(['constructor'], {}).constructor, 0)
})

test('scales have round ends and contain the values', () => {
  assert.deepEqual(niceScale([221, 239]).ticks, [220, 225, 230, 235, 240])
  const flat = niceScale([50])
  assert.ok(flat.min < 50 && flat.max > 50)
  assert.deepEqual([niceScale([]).min, niceScale([NaN]).max], [0, 1])
  assert.equal(niceScale([5, 9], 4, true).min, 0)
  assert.equal(formatTick(0.25, 0.05), '0.25')
  assert.equal(formatTick(12.5, 0.5), '12.5')
  assert.equal(formatTick(0.30000000000000004, 0.1), '0.3')
})

test('gauges are scaled by the limits when there are any', () => {
  const limited = gaugeScale(point({ value: 238, loLimit: 220, hiLimit: 240 }), [])
  assert.ok(limited.min > 200 && limited.min < 220 && limited.max > 240)
  assert.equal(gaugeScale(point({ value: 30 }), [10, 40]).min, 0)
})

test('limits, alarm state and state texts', () => {
  const p = point({ loLimit: 1, hiLimit: 9, hihiLimit: 12 })
  assert.deepEqual(pointLimits(p).map((l) => l.label), ['Lo', 'Hi', 'HiHi'])
  assert.equal(alarmInfo(p), null)
  assert.equal(alarmInfo(point({ alarmRange: 2 }))?.tone, 'critical')
  assert.equal(alarmInfo(point({ alarmRange: -1 }))?.label, 'Low alarm')
  assert.equal(alarmInfo(point({ alarmed: true, alarmDisabled: true })), null)
  const breaker = point({ type: 'digital', value: 1, stateTextTrue: 'CLOSED' })
  assert.equal(formatReading(breaker), 'CLOSED')
  assert.equal(formatReading(breaker, 0), 'OFF')
})

test('CSV cells are quoted and formulas are not run', () => {
  assert.equal(toCsv([['a,b', 'q"q', -1.5, null], ['=1+1', '-X', '', NaN]]),
    '"a,b","q""q",-1.5,\r\n\'=1+1,\'-X,,')
})
