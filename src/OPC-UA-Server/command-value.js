/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

'use strict'

const { DataType, VariantArrayType } = require('node-opcua')

// The number a whole string spells, "true" and "false" included; NaN for
// anything else ("", "12abc").
function strictNumber(text) {
  const s = String(text).trim()
  if (/^(true|false)$/i.test(s)) return /^true$/i.test(s) ? 1 : 0
  return s === '' ? NaN : Number(s)
}

// Convert the Variant of a client write into the command value, according to
// the type of the command tag. Returns { doubleVal, strVal } or null when the
// value cannot be used (null value, array, or text that is not a number for a
// digital or analog command). String and json commands keep the text as
// written, with doubleVal 0 when it is not a number.
function variantToCommandValue(variant, tagType) {
  if (!variant || variant.value === null || variant.value === undefined)
    return null
  if (variant.arrayType !== undefined && variant.arrayType !== VariantArrayType.Scalar)
    return null
  const isText = tagType === 'string' || tagType === 'json'
  let doubleVal
  let strVal
  switch (variant.dataType) {
    case DataType.Boolean:
      doubleVal = variant.value ? 1 : 0
      strVal = variant.value ? 'true' : 'false'
      break
    case DataType.Int64:
    case DataType.UInt64:
      // node-opcua represents 64-bit integers as [high, low] 32-bit words
      if (Array.isArray(variant.value) && variant.value.length === 2) {
        const words =
          (BigInt(variant.value[0] >>> 0) << 32n) |
          BigInt(variant.value[1] >>> 0)
        const exact =
          variant.dataType === DataType.Int64
            ? BigInt.asIntN(64, words)
            : words
        doubleVal = Number(exact)
        strVal = exact.toString()
      } else {
        doubleVal = Number(variant.value)
        strVal = String(variant.value)
      }
      break
    case DataType.SByte:
    case DataType.Byte:
    case DataType.Int16:
    case DataType.UInt16:
    case DataType.Int32:
    case DataType.UInt32:
    case DataType.Float:
    case DataType.Double:
      doubleVal = Number(variant.value)
      strVal = String(variant.value)
      break
    case DataType.String:
      strVal = String(variant.value)
      doubleVal = strictNumber(strVal)
      break
    default:
      return null
  }
  if (!Number.isFinite(doubleVal)) {
    if (!isText) return null
    doubleVal = 0
  }
  return { doubleVal, strVal }
}

module.exports = { variantToCommandValue }
