'use strict'

const test = require('node:test')
const assert = require('node:assert')
const {
  planSubstitution,
  applySubstitution,
  loggedProperties,
} = require('./substitution')

const digital = {
  _id: 1, type: 'digital', origin: 'supervised', value: 0, substituted: false, unit: '',
  stateTextTrue: 'ON', stateTextFalse: 'OFF', eventTextTrue: 'CLOSED', eventTextFalse: 'OPENED',
}
const analog = { _id: 2, type: 'analog', origin: 'calculated', value: 10, unit: 'MW' }

test('substitutes supervised and calculated points, right needed', () => {
  const d = planSubstitution(digital, true, 5)
  assert.equal(d.action, 'substitute')
  assert.deepEqual(d.rights, ['substituteValues'])
  assert.equal(d.set.value.valueOf(), 1)
  assert.equal(d.set.valueString, 'ON')
  assert.equal(d.set.substituted, true)
  assert.equal(d.set.invalid, false)
  assert.equal(d.eventText, 'CLOSED ✋')
  const a = planSubstitution(analog, true, 12.34567)
  assert.equal(a.set.valueString, '12.3457 MW')
})

test('a value equal to the current one is still a substitution', () => {
  assert.equal(planSubstitution(analog, true, 10).action, 'substitute')
  assert.equal(planSubstitution({ ...analog, substituted: true }, true, 10).action, 'none')
})

test('release only a substituted point', () => {
  assert.equal(planSubstitution(digital, false).action, 'none')
  const r = planSubstitution({ ...digital, substituted: true }, false, 1)
  assert.equal(r.action, 'release')
  assert.deepEqual(loggedProperties(r), { substituted: false })
})

test('manual points take the value without the flag, with either right', () => {
  const m = planSubstitution({ ...analog, origin: 'manual' }, true, 3)
  assert.equal(m.action, 'manual')
  assert.deepEqual(m.rights, ['enterManuals', 'substituteValues'])
  assert.deepEqual(Object.keys(m.set), ['value'])
})

test('refuses command, system and text points', () => {
  for (const p of [
    { ...digital, origin: 'command' },
    { ...digital, origin: 'system' },
    { ...analog, type: 'string' },
  ])
    assert.equal(planSubstitution(p, true, 1).action, 'refused')
})

test('nothing without the flag or without a value', () => {
  assert.equal(planSubstitution(analog, undefined, 3).action, 'none')
  assert.equal(planSubstitution(analog, true, undefined).action, 'none')
})

test('release hands back the source and resets a protection-like event', async () => {
  const released = async (doc) => {
    let set
    await applySubstitution(
      {
        aggregate: () => ({ toArray: async () => [doc] }),
        updateOne: async (_f, u) => ((set = u.$set), { matchedCount: 1 }),
      },
      1,
      { action: 'release' }
    )
    return set
  }
  const sourceDataUpdate = { timeTag: new Date(), valueAtSource: 1 }
  const event = await released({ ...digital, isEvent: true, sourceDataUpdate })
  assert.equal(event.value.valueOf(), 0)
  assert.equal(event.valueString, 'OFF')
  assert.equal(event.substituted, false)
  assert.equal(event.invalid, true)
  assert.equal(event.sourceDataUpdate.valueAtSource, 1)
  assert.ok(event.sourceDataUpdate.rangeCheck > 0)

  const other = await released({ ...digital, sourceDataUpdate: null })
  assert.deepEqual(other, { substituted: false, invalid: true })
})
