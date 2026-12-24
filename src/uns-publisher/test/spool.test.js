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

const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('fs')
const os = require('os')
const path = require('path')
const { Spool } = require('../lib/spool')

const folder = () => fs.mkdtempSync(path.join(os.tmpdir(), 'uns-spool-'))
const message = (n, at = Date.now()) => ({ at, topic: 't/' + n, payload: `{"n":${n}}` })
const make = (dir, over) => new Spool({ dir, maxBytes: 1e6, maxAgeMs: 3600000, segmentBytes: 200, ...over })
const drain = (s) => {
  const out = []
  for (let b; (b = s.peek(3)).length; s.done(b.length)) out.push(...b.map((m) => +m.topic.slice(2)))
  return out
}

test('keeps the order across segments and restarts', () => {
  const dir = folder()
  const a = make(dir)
  for (let i = 0; i < 20; i++) {
    a.append(message(i))
    if (i % 7 === 0) a.flush()
  }
  a.flush()
  assert.ok(fs.readdirSync(dir).length > 1)
  const b = make(dir)
  assert.equal(b.pending, 20)
  b.append(message(20))
  assert.deepEqual(drain(b), [...Array(21).keys()])
  assert.equal(b.pending, 0)
  assert.deepEqual(fs.readdirSync(dir), [])
  b.append(message(21))
  assert.deepEqual(drain(b), [21])
})

test('messages stored during a replay go last; an interrupted replay repeats', () => {
  const dir = folder()
  const s = make(dir, { segmentBytes: 1e5 })
  for (let i = 0; i < 5; i++) s.append(message(i))
  s.done(s.peek(3).length)
  s.append(message(5))
  assert.equal(s.pending, 3)
  s.flush()
  assert.equal(make(dir).pending, 6) // killed now: the segment starts again
  assert.deepEqual(drain(s), [3, 4, 5])
})

test('drops the oldest by size and by age, and counts them', () => {
  const s = make(folder(), { maxBytes: 1000 })
  for (let i = 0; i < 100; i++) {
    s.append(message(i))
    s.flush()
  }
  assert.ok(s.bytes <= 1000)
  const left = drain(s)
  assert.equal(left[left.length - 1], 99)
  assert.equal(left.length + s.dropped, 100)

  const old = make(folder())
  old.append(message(1, Date.now() - 7200000))
  old.flush()
  old.append(message(2))
  assert.deepEqual([drain(old), old.dropped], [[2], 1])
})

test('ignores a line cut by a crash', () => {
  const dir = folder()
  const s = make(dir)
  s.append(message(1))
  s.flush()
  fs.appendFileSync(path.join(dir, fs.readdirSync(dir)[0]), '{"at":1,"t":"x')
  const again = make(dir)
  again.append(message(2))
  assert.deepEqual(drain(again), [1, 2])
})
