/*
 * Self-test for the conversion of client writes into command values
 * (command-value.js). No database.
 *
 * Run: node test-command-value.js   (expect "ALL PASS")
 */

'use strict'

const assert = require('assert')
const { DataType, VariantArrayType } = require('node-opcua')
const { variantToCommandValue } = require('./command-value')

const str = (value) => ({
  dataType: DataType.String,
  arrayType: VariantArrayType.Scalar,
  value,
})

for (const text of ['START', '', '12abc', '[1,2]'])
  for (const type of ['string', 'json'])
    assert.deepStrictEqual(variantToCommandValue(str(text), type), {
      doubleVal: 0,
      strVal: text,
    })

for (const text of ['START', '', '  ', '12abc', 'Infinity'])
  for (const type of ['analog', 'digital'])
    assert.strictEqual(variantToCommandValue(str(text), type), null, text)

assert.strictEqual(variantToCommandValue(str(' 12.5 '), 'analog').doubleVal, 12.5)
assert.strictEqual(variantToCommandValue(str('TRUE'), 'digital').doubleVal, 1)
assert.strictEqual(variantToCommandValue(str('12'), 'string').doubleVal, 12)
assert.strictEqual(
  variantToCommandValue({ dataType: DataType.Double, value: NaN }, 'analog'),
  null
)
// 64-bit integers keep their digits in the text
assert.strictEqual(
  variantToCommandValue(
    { dataType: DataType.UInt64, value: [0x200000, 1] },
    'string'
  ).strVal,
  '9007199254740993'
)
assert.strictEqual(
  variantToCommandValue(
    { dataType: DataType.Int64, value: [0xffffffff, 0xffffffff] },
    'analog'
  ).doubleVal,
  -1
)

console.log('ALL PASS')
