'use strict'

// Same cases as ../cs_data_processor-go/sourcequality_test.go

const test = require('node:test')
const assert = require('node:assert')
const {
  sourceQuality,
  sourceQualityChanged,
  sourceQualityFields,
} = require('./sourcequality')

const good = {
  invalidAtSource: false,
  notTopicalAtSource: false,
  substitutedAtSource: false,
  blockedAtSource: false,
}
const wrap = (v) => v

test('quality bits as the source sent them', () => {
  const q = sourceQuality(
    { type: 'analog' },
    { notTopicalAtSource: true, blockedAtSource: true, overflowAtSource: true },
    true
  )
  assert.deepStrictEqual(q, {
    ...good,
    notTopicalAtSource: true,
    blockedAtSource: true,
    doublePointState: null,
  })
  assert.strictEqual(
    sourceQuality({ type: 'analog' }, {}, false).invalidAtSource,
    true
  )
})

test('double point states', () => {
  const cases = [
    // type, kconv1, sdu, state
    ['digital', 1, { asduAtSource: 'M_DP_TB_1', valueAtSource: 0 }, 0],
    ['digital', 1, { asduAtSource: 'M_DP_NA_1', valueAtSource: 1 }, 1],
    ['digital', 1, { asduAtSource: 'M_DP_NA_1', valueAtSource: 2 }, 2],
    ['digital', 1, { asduAtSource: 'M_DP_NA_1', valueAtSource: 3 }, 3],
    ['digital', -1, { asduAtSource: 'M_DP_NA_1', valueAtSource: 0 }, 0],
    ['digital', -1, { asduAtSource: 'M_DP_NA_1', valueAtSource: 1 }, 2],
    ['digital', -1, { asduAtSource: 'M_DP_NA_1', valueAtSource: 2 }, 1],
    ['digital', -1, { asduAtSource: 'M_DP_NA_1', valueAtSource: 3 }, 3],
    ['digital', 1, { asduAtSource: 'M_SP_NA_1', valueAtSource: 1 }, null],
    ['digital', 1, { valueAtSource: 1, doublePointAtSource: 3 }, 3],
    ['digital', -1, { valueAtSource: 1, doublePointAtSource: 2 }, 1],
    ['digital', 1, { valueAtSource: 1, doublePointAtSource: 7 }, null],
    ['analog', 1, { asduAtSource: 'M_DP_NA_1', valueAtSource: 2 }, null],
  ]
  for (const [type, kconv1, sdu, want] of cases)
    assert.strictEqual(
      sourceQuality({ type, kconv1 }, sdu, true).doublePointState,
      want,
      JSON.stringify([type, kconv1, sdu])
    )
})

test('change detection', () => {
  const q = (o) => ({ ...good, doublePointState: null, ...o })
  const cases = [
    [{}, q({}), false], // written before the fields existed
    [{}, q({ substitutedAtSource: true }), true],
    [{ notTopicalAtSource: true }, q({}), true], // back from a link loss
    [{ blockedAtSource: true }, q({ blockedAtSource: true }), false],
    [{}, q({ doublePointState: 2 }), false],
    [{}, q({ doublePointState: 3 }), false],
    [{ doublePointState: 2 }, q({ doublePointState: 2 }), false],
    [{ doublePointState: 2 }, q({ doublePointState: 0 }), true],
    [{ doublePointState: 2 }, q({}), true],
    [{ doublePointState: null }, q({}), false],
  ]
  for (const [doc, quality, want] of cases)
    assert.strictEqual(
      sourceQualityChanged(doc, quality),
      want,
      JSON.stringify([doc, quality])
    )
})

test('fields written', () => {
  const q = { ...good, doublePointState: null }
  assert.deepStrictEqual(sourceQualityFields({}, q, wrap), good)
  assert.deepStrictEqual(
    sourceQualityFields({ doublePointState: 2 }, q, wrap),
    { ...good, doublePointState: null }
  )
  assert.deepStrictEqual(
    sourceQualityFields({}, { ...good, doublePointState: 3 }, wrap),
    { ...good, doublePointState: 3 }
  )
})
