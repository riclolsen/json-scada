import test from 'node:test'
import assert from 'node:assert/strict'
import { Scene } from 'three'
import {
  bays,
  transformer,
  station,
  points,
  byId,
  snapshot,
  indications,
  balance,
} from './src/station.js'
import { buildYard } from './src/yard.js'

test('every diagram point belongs to exactly one detail panel', () => {
  const assigned = [...station.meters]
  for (const bay of [transformer, ...bays]) {
    assigned.push(
      ...bay.meters,
      ...bay.devices,
      ...indications(bay).map((p) => p.id),
    )
    for (const id of [...bay.meters, ...bay.devices])
      assert.ok(byId.get(id).tag.startsWith(bay.prefix))
  }
  assert.equal(assigned.length, 145)
  assert.equal(new Set(assigned).size, 145)
  assert.deepEqual(assigned.sort(), points.map((p) => p.id).sort())
})
test('positions include the earth switch, transfer and AL-14 exception', () => {
  const { moving } = buildYard(new Scene())
  const devices = [transformer, ...bays].flatMap((b) => b.devices)
  assert.equal(moving.size, 35)
  assert.deepEqual([...moving.keys()].sort(), devices.sort())
  assert.deepEqual(bays[3].devices, [2711, 38149, 2712, 2710])
  assert.deepEqual(bays[5].devices, [2722, 38056, 2723])
  for (const { apply } of moving.values())
    for (const value of [0, 1, undefined]) apply(value)
})
test('missing, invalid or nonbinary data cannot indicate an open or closed position', () => {
  const name = byId.get(38057).tag
  for (const value of [0, 1])
    assert.equal(snapshot([{ name, value, quality: 0 }]).get(38057), value)
  for (const result of [
    undefined,
    { name, value: 0, quality: 1 },
    { name, value: 1 },
    { name, value: NaN, quality: 0 },
    { name, value: 2, quality: 0 },
  ])
    assert.equal(snapshot([result]).size, 0)
})
test('SVG balance uses signed transformer readings and all eight branches', () => {
  const values = new Map([
    [38024, 30],
    [38033, -28],
    ...bays.map((b) => [b.meters[0], 4]),
  ])
  assert.equal(balance(values), 3)
  values.delete(38020)
  assert.ok(Number.isNaN(balance(values)))
})
