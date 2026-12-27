// node --test src/lib/comtrade/parser.test.js
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { parseComtrade, parseCfg } from './parser.js'
import { envelope, harmonics, phasor, rms, scaleTo, sequence, toCsv } from './analysis.js'

const F = 60
const RATE = 3840 // 64 samples per cycle
const N = 640

function cfg({ type = 'ASCII', rate = RATE, revision = '1999', samples = N } = {}) {
  return [
    `KAW2,F1,${revision}`,
    '5,3A,2D',
    '1,IA,A,,A,0.1,0,0,-32767,32767,600,5,S',
    '2,IB,B,,A,0.1,0,0,-32767,32767,600,5,S',
    '3,IC,C,,A,0.1,0,0,-32767,32767,600,5,S',
    '1,TRIP,,,0',
    '2,PICKUP,,,0',
    String(F),
    '1',
    `${rate},${samples}`,
    '27/12/2026,10:00:00.000000',
    '27/12/2026,10:00:00.050000',
    type,
    '1',
  ].join('\r\n')
}

// balanced 100 A RMS, phase A first
const amps = (k, i) => 100 * Math.SQRT2 * Math.cos(2 * Math.PI * F * (i / RATE) - (k * 2 * Math.PI) / 3)
const bytes = (s) => new TextEncoder().encode(s)

function ascii() {
  let out = ''
  for (let i = 0; i < N; i++) {
    const a = [0, 1, 2].map((k) => Math.round(amps(k, i) / 0.1))
    out += `${i + 1},${Math.round((i / RATE) * 1e6)},${a.join(',')},${i > 100 ? 1 : 0},0\r\n`
  }
  return bytes(out)
}

function binary(type) {
  const width = type === 'BINARY' ? 2 : 4
  const size = 8 + 3 * width + 2
  const buf = new Uint8Array(N * size)
  const v = new DataView(buf.buffer)
  for (let i = 0; i < N; i++) {
    let p = i * size
    v.setInt32(p, i + 1, true)
    v.setUint32(p + 4, Math.round((i / RATE) * 1e6), true)
    p += 8
    for (let k = 0; k < 3; k++, p += width) {
      const raw = amps(k, i) / 0.1
      if (type === 'BINARY') v.setInt16(p, Math.round(raw), true)
      else if (type === 'BINARY32') v.setInt32(p, Math.round(raw), true)
      else v.setFloat32(p, raw, true)
    }
    v.setUint16(p, i > 100 ? 0b11 : 0, true)
  }
  return buf
}

test('the four data types give the same record', () => {
  for (const type of ['ASCII', 'BINARY', 'BINARY32', 'FLOAT32']) {
    const r = parseComtrade({ cfg: bytes(cfg({ type })), dat: type === 'ASCII' ? ascii() : binary(type) })
    assert.equal(r.samples, N, type)
    assert.deepEqual(r.warnings, [], type)
    assert.ok(Math.abs(r.analog[0][0] - 141.4) < 0.2, type)
    assert.equal(r.digital[0][101], 1, type)
    assert.equal(r.digital[0][100], 0, type)
    assert.ok(Math.abs(r.time[N - 1] - (N - 1) / RATE) < 1e-9, type)
    assert.ok(Math.abs(r.triggerOffset - 0.05) < 1e-6, type)
  }
})

test('cff, and times from the stamps when there is no rate', () => {
  const text = `--- file type: CFG ---\r\n${cfg({ rate: 0 })}\r\n--- file type: HDR ---\r\nnote\r\n--- file type: DAT ASCII ---\r\n`
  const cff = new Uint8Array([...bytes(text), ...ascii()])
  const r = parseComtrade({ cff })
  assert.equal(r.samples, N)
  assert.match(r.header, /note/)
  assert.ok(Math.abs(r.time[64] - 1 / F) < 2e-6)
})

test('departures from the standard are reported', () => {
  const r = parseComtrade({ cfg: bytes(cfg({ type: 'BINARY', samples: 9999, revision: '2001' })), dat: binary('BINARY').subarray(0, -3) })
  assert.equal(r.samples, N - 1)
  assert.deepEqual(r.warnings.map((w) => w.code).sort(), ['revision', 'sampleCount', 'truncated'])
  assert.throws(() => parseCfg('hello'), /COMTRADE/)
  assert.throws(() => parseCfg('a,b\r\n2000,1000A,1000D'), /channels/)
  assert.throws(() => parseComtrade({ cfg: bytes(cfg()) }), /missing/)
})

test('rms, phasors, sequences, scale, envelope and csv', () => {
  const r = parseComtrade({ cfg: bytes(cfg({ type: 'FLOAT32' })), dat: binary('FLOAT32') })
  const i = 320
  assert.ok(Math.abs(rms(r, r.analog[0], i) - 10 * 10) < 0.01)
  const [a, b, c] = [0, 1, 2].map((k) => phasor(r, r.analog[k], i))
  assert.ok(Math.abs(a.mag - 100) < 0.01 && Math.abs(a.angle) < 0.001)
  const s = sequence(a, b, c)
  assert.ok(Math.abs(s.positive.mag - 100) < 0.01)
  assert.ok(s.negative.mag < 0.01 && s.zero.mag < 0.01)
  const h = harmonics(r, r.analog[0], i)
  assert.equal(h.length, 25)
  assert.ok(h[2].mag < 0.01)
  assert.equal(scaleTo(r.analogs[0], 'primary'), 120)
  assert.equal(scaleTo(r.analogs[0], 'secondary'), 1)
  assert.equal(scaleTo({ primary: 1, secondary: 1, ps: 'P' }, 'primary'), null)
  const e = envelope(r.time, r.analog[0], 0, r.time[N - 1], 10)
  assert.ok(Math.abs(e.hi - 141.42) < 0.05 && Math.abs(e.lo + 141.42) < 0.05)
  assert.ok(e.min.every((v) => v < -140))
  const csv = toCsv(r, 0, r.time[1], [0], [0]).split('\r\n')
  assert.equal(csv[0], 'time_s,IA [A],TRIP')
  assert.equal(csv.length, 4)
})
