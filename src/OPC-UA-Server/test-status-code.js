/*
 * Tests of the OPC UA status of a point (status-code.js). No database.
 *
 * Run: node test-status-code.js   (expect "ALL PASS")
 */

'use strict'

const assert = require('node:assert')
const { StatusCodes } = require('node-opcua')
const { statusCodeOf } = require('./status-code')

const cases = [
  [{}, 'Good'],
  [{ invalid: true }, 'Bad'],
  [{ invalid: true, blockedAtSource: true, notTopicalAtSource: true }, 'BadOutOfService'], // scan off
  [{ invalid: true, notTopicalAtSource: true }, 'BadNoCommunication'],
  [{ substituted: true }, 'GoodLocalOverride'],
  [{ substitutedAtSource: true }, 'GoodLocalOverride'],
  [{ substituted: true, blockedAtSource: true, overflow: true }, 'GoodLocalOverride'],
  [{ substituted: true, invalid: true, blockedAtSource: true }, 'Bad'],
  [{ overflow: true }, 'UncertainEngineeringUnitsExceeded'],
  [{ transient: true }, 'Uncertain'],
  [{ notTopicalAtSource: true }, 'UncertainLastUsableValue'],
  [{ blockedAtSource: true }, 'UncertainLastUsableValue'],
  [{ frozen: true }, 'Good'],
]

for (const [point, name] of cases)
  assert.strictEqual(statusCodeOf(point), StatusCodes[name], JSON.stringify(point) + ' -> ' + name)

console.log('ALL PASS')
process.exit(0)
