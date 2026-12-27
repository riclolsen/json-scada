import test from 'node:test'
import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import {
  ackSeconds,
  alarms,
  blocked,
  controls,
  explain,
  format,
  limits,
  RATE,
  signed,
  snapshot,
  tags,
  turn,
} from './src/process.js'

const project = new URL(
  '../../iec61131-go/examples/level_control/project.json',
  import.meta.url,
)
const live = {
  online: 1, running: 1, level: 50, sp: 50, auto: 1, manout: 33, kp: 35, ti: 15,
  td: 0, ramping: 0, ramptime: 30, demand: 40, dist: 0, enable: 1, trip: 0,
}

test('tags, commands and limits match the PLC project', { skip: !existsSync(project) }, () => {
  const plc = JSON.parse(readFileSync(project))
  const names = new Set(plc.tags.map((t) => t.tag))
  for (const [tag] of Object.values(tags))
    assert.ok(names.has(tag) || /^(_System\.|LEVELDEMO\.\$)/.test(tag), tag)
  const writable = plc.state.filter((s) => s.operatorWritable)
  const expected = [
    ...writable.map((s) => `LEVELDEMO.${s.variable}.CMD`),
    ...plc.methods.map((m) => `LEVELDEMO.${m.name}`),
  ]
  const used = Object.values(controls).flatMap((c) => c.command ?? [])
  assert.deepEqual(used.sort(), expected.sort())
  // Each command writes the variable its control reads back.
  for (const c of Object.values(controls).filter((c) => c.command && c.key)) {
    const variable = plc.tags.find((t) => t.tag === tags[c.key][0]).variable
    assert.equal(c.command, `LEVELDEMO.${variable}.CMD`)
  }
  const { hi, hihi, lo, lolo } = plc.tags.find((t) => t.tag === 'TK101.LEVEL').alarm
  assert.deepEqual(limits, { hihi, hi, lo, lolo })
})

test('bad, missing and nonbinary data never become values', () => {
  const name = tags.trip[0]
  assert.deepEqual(snapshot([{ name, value: 1, quality: 0 }]), { trip: 1 })
  for (const point of [
    undefined,
    { name, value: 1, quality: 0x80000000 },
    { name, value: 1 },
    { name, value: NaN, quality: 0 },
    { name, value: 2, quality: 0 },
    { name: 'OTHER', value: 1, quality: 0 },
  ])
    assert.deepEqual(snapshot([point]), {})
  assert.equal(format(undefined), '----')
  assert.equal(format(-7e-15), '0.0')
  for (const alarm of alarms({})) assert.equal(alarm.on, undefined)
})

test('wheels stay on their grid and in range', () => {
  assert.equal(turn(controls.sp, 50, 1), 50.5)
  assert.equal(turn(controls.manout, 33.333333, 1), 34)
  assert.equal(turn(controls.sp, 99.8, 10), 100)
  assert.equal(turn(controls.ramptime, 2, -10), 1)
  assert.equal(turn(controls.td, 0.2, 1), 0.3)
})

test('controls are blocked without a PLC, a reading or the right mode', () => {
  for (const c of Object.values(controls).filter((c) => c.command)) {
    assert.ok(blocked(c, {}), c.id)
    assert.ok(blocked(c, { ...live, online: 0 }), c.id)
  }
  assert.equal(blocked(controls.sp, live), '')
  assert.ok(blocked(controls.sp, { ...live, sp: undefined }))
  assert.ok(blocked(controls.sp, { ...live, ramping: 1 }))
  assert.ok(blocked(controls.manout, live))
  assert.equal(blocked(controls.manout, { ...live, auto: 0 }), '')
  assert.equal(blocked(controls.ramp, live), '')
  assert.ok(blocked(controls.ramp, { ...live, auto: 0 }))
  assert.ok(blocked(controls.reset, live))
  assert.ok(blocked(controls.reset, { ...live, trip: 1, level: 5 }))
  assert.equal(blocked(controls.reset, { ...live, trip: 1, level: 12 }), '')
})

test('level alarms and the ramp acknowledgement time', () => {
  const text = (level) => alarms({ level })[0]
  assert.equal(text(50).on, false)
  assert.equal(text(85).text, 'LEVEL HIGH')
  assert.deepEqual([text(96).critical, text(9).critical, text(20).critical], [true, true, false])
  assert.equal(ackSeconds(controls.ramp, live), 50)
  assert.equal(ackSeconds(controls.sp, live), 15)
})

test('the explanation follows the PLC equations', () => {
  const program = new URL('main.st', project)
  if (existsSync(program))
    assert.equal(RATE, Number(/PctPerM3h : REAL := ([\d.]+)/.exec(readFileSync(program, 'utf8'))[1]))
  const now = { ...live, level: 48, out: 90, valve: 70, inflow: 84, outflow: 40 }
  const e = explain(now)
  assert.deepEqual([e.error, e.p, e.rest], [2, 70, 20]) // 90 = 35 x 2 + I
  assert.deepEqual([e.moving, e.trend], ['opening', 'rising'])
  assert.match(e.story, /2\.0 % below the setpoint.*opening the valve.*44\.0 m³\/h more flows in/)
  assert.match(explain({ ...now, auto: 0 }).story, /^Manual mode/)
  assert.match(explain({ ...now, trip: 1 }).story, /tripped/)
  assert.match(explain({ ...now, level: 100 }).story, /tank is full/)
  const even = explain({ ...now, inflow: 40.4 })
  assert.match(explain({ ...now, enable: 0 }).story, /^The pump is disabled/)
  assert.deepEqual([signed(0.004), signed(1.26), signed(-2)], ['0.0', '+1.3', '-2.0'])
  assert.equal(even.trend, 'steady')
  assert.match(even.story, /nearly equal, so the level holds/)
  assert.equal(explain({ ...now, out: 100 }).limited, true)
  assert.match(explain({ ...now, level: undefined }).story, /^Waiting/)
  assert.match(explain({ ...now, online: 0 }).story, /^Waiting/)
  assert.equal(explain({}).p, undefined)
})
