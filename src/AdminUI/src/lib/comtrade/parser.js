/*
 * COMTRADE reader (IEEE C37.111 / IEC 60255-24, editions 1991, 1999 and 2013):
 * .cfg + .dat or .cff, data ASCII, BINARY, BINARY32 and FLOAT32. Real files
 * often break the standard: what can still be read is read, and every
 * departure is listed in `warnings`, never corrected silently. No
 * dependencies, so it runs in a Web Worker and in node tests.
 *
 * {json:scada} - Copyright 2020-2026 - Ricardo L. Olsen
 */

export const LIMITS = {
  dataBytes: 200 * 1024 * 1024,
  channels: 999,
  // samples x channels held in memory
  values: 60e6,
}

const DATA_TYPES = ['ASCII', 'BINARY', 'BINARY32', 'FLOAT32']

export function decodeText(bytes) {
  try {
    return new TextDecoder('utf-8', { fatal: true }).decode(bytes)
  } catch {
    return new TextDecoder('windows-1252').decode(bytes)
  }
}

const trimmed = (line) => String(line ?? '').split(',').map((s) => s.trim())
const num = (v, dflt) => {
  const n = v === '' || v === undefined ? NaN : Number(v)
  return Number.isFinite(n) ? n : dflt
}

// "dd/mm/yyyy,hh:mm:ss.ssssss" (mm/dd/yy in 1991): { text, ms, digits }, the
// time as written ("device time": no zone before 2013)
export function parseTime(line, revision) {
  const text = String(line ?? '').trim()
  const m = /^(\d{1,2})\/(\d{1,2})\/(\d{2,4})\s*,\s*(\d{1,2}):(\d{2}):(\d{2})(?:\.(\d+))?$/.exec(text)
  if (!m) return { text, ms: null, digits: 0 }
  let [day, month] = [Number(m[1]), Number(m[2])]
  if (revision === '1991') [day, month] = [month, day]
  let year = Number(m[3])
  if (year < 100) year += year < 70 ? 2000 : 1900
  const fraction = m[7] ? Number('0.' + m[7]) : 0
  return {
    text,
    ms: Date.UTC(year, month - 1, day, Number(m[4]), Number(m[5]), Number(m[6])) + fraction * 1000,
    digits: m[7]?.length || 0,
  }
}

export function parseCfg(text) {
  const warnings = []
  const lines = text.replace(/^\uFEFF/, '').split(/\r?\n/)
  let i = 0
  const next = () => lines[i++]

  const first = trimmed(next())
  const revision = first[2] || '1991'
  if (!['1991', '1999', '2013'].includes(revision))
    warnings.push({ code: 'revision', value: revision })

  const counts = trimmed(next())
  const total = num(counts[0], NaN)
  const nA = parseInt(counts[1], 10)
  const nD = parseInt(counts[2], 10)
  if (!(nA >= 0 && nD >= 0)) throw new Error('Not a COMTRADE configuration file.')
  if (nA + nD > LIMITS.channels) throw new Error('Too many channels.')
  if (total !== nA + nD) warnings.push({ code: 'channelCount', value: `${total} / ${nA + nD}` })

  const analogs = []
  for (let k = 0; k < nA; k++) {
    const f = trimmed(next())
    if (f.length < 7) throw new Error(`Bad analog channel line ${i}.`)
    analogs.push({
      index: num(f[0], k + 1),
      id: f[1] || `A${k + 1}`,
      phase: f[2] || '',
      component: f[3] || '',
      unit: f[4] || '',
      a: num(f[5], 1),
      b: num(f[6], 0),
      skew: num(f[7], 0),
      primary: num(f[10], 0),
      secondary: num(f[11], 0),
      ps: (f[12] || '').toUpperCase(),
    })
  }
  const digitals = []
  for (let k = 0; k < nD; k++) {
    const f = trimmed(next())
    digitals.push({
      index: num(f[0], k + 1),
      id: f[1] || `D${k + 1}`,
      // 1991 lines are "n,id,normal"
      phase: f.length > 3 ? f[2] : '',
      component: f.length > 3 ? f[3] : '',
      normal: num(f.length > 3 ? f[4] : f[2], 0) ? 1 : 0,
    })
  }

  const frequency = num(trimmed(next())[0], 0)
  if (!frequency) warnings.push({ code: 'frequency' })
  const nRates = num(trimmed(next())[0], 0)
  if (!(nRates >= 0 && nRates <= 100)) throw new Error('Bad number of sample rates.')
  const rates = []
  for (let k = 0; k < Math.max(nRates, 1); k++) {
    const f = trimmed(next())
    rates.push({ rate: num(f[0], 0), end: num(f[1], 0) })
  }
  const start = parseTime(next(), revision)
  const trigger = parseTime(next(), revision)
  if (start.ms === null || trigger.ms === null) warnings.push({ code: 'dateTime' })

  let dataType = String(next() ?? '').trim().toUpperCase()
  if (!DATA_TYPES.includes(dataType)) throw new Error(`Unknown data type "${dataType}".`)
  let timeMult = 1
  const tm = num(String(next() ?? '').trim(), NaN)
  if (tm > 0) timeMult = tm
  else if (revision !== '1991') warnings.push({ code: 'timeMultiplier' })

  return {
    station: first[0] || '',
    recorder: first[1] || '',
    revision,
    analogs,
    digitals,
    frequency,
    rates,
    start,
    trigger,
    dataType,
    timeMult,
    warnings,
  }
}

const bytesPerAnalog = { BINARY: 2, BINARY32: 4, FLOAT32: 4 }

function allocate(cfg, n) {
  if (n * (cfg.analogs.length + cfg.digitals.length + 1) > LIMITS.values)
    throw new Error('The record is too large to show.')
  return {
    stamps: new Float64Array(n),
    analog: cfg.analogs.map(() => new Float32Array(n)),
    digital: cfg.digitals.map(() => new Uint8Array(n)),
  }
}

function readBinary(cfg, bytes) {
  const nA = cfg.analogs.length
  const nD = cfg.digitals.length
  const width = bytesPerAnalog[cfg.dataType]
  const size = 8 + nA * width + Math.ceil(nD / 16) * 2
  const n = Math.floor(bytes.length / size)
  if (bytes.length % size) cfg.warnings.push({ code: 'truncated' })
  const out = allocate(cfg, n)
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength)
  for (let s = 0; s < n; s++) {
    let p = s * size
    const stamp = view.getUint32(p + 4, true)
    out.stamps[s] = stamp === 0xffffffff ? NaN : stamp
    p += 8
    for (let k = 0; k < nA; k++, p += width) {
      let raw
      if (cfg.dataType === 'BINARY') {
        raw = view.getInt16(p, true)
        if (raw === -32768) raw = NaN // missing value
      } else if (cfg.dataType === 'BINARY32') {
        raw = view.getInt32(p, true)
        if (raw === -2147483648) raw = NaN
      } else raw = view.getFloat32(p, true)
      out.analog[k][s] = cfg.analogs[k].a * raw + cfg.analogs[k].b
    }
    for (let k = 0; k < nD; k++)
      out.digital[k][s] = (view.getUint16(p + (k >> 4) * 2, true) >> (k & 15)) & 1
  }
  return out
}

function readAscii(cfg, bytes) {
  const nA = cfg.analogs.length
  const nD = cfg.digitals.length
  const lines = decodeText(bytes)
    .split(/\r?\n/)
    .filter((l) => l.trim() && l !== '\x1a')
  const out = allocate(cfg, lines.length)
  let short = 0
  lines.forEach((line, s) => {
    const f = line.split(',')
    if (f.length < 2 + nA + nD) short++
    out.stamps[s] = num(f[1]?.trim(), NaN)
    for (let k = 0; k < nA; k++) {
      let raw = num(f[2 + k]?.trim(), NaN)
      if (raw === 99999 && cfg.revision !== '2013') raw = NaN
      out.analog[k][s] = cfg.analogs[k].a * raw + cfg.analogs[k].b
    }
    for (let k = 0; k < nD; k++) out.digital[k][s] = Number(f[2 + nA + k]) ? 1 : 0
  })
  if (short) cfg.warnings.push({ code: 'shortLines', value: short })
  return out
}

// seconds from the first sample: from the sample rates, or from the time
// stamps when the file declares none (rate 0)
function sampleTimes(cfg, stamps) {
  const n = stamps.length
  const time = new Float64Array(n)
  const fixed = cfg.rates.length && cfg.rates.every((r) => r.rate > 0)
  if (fixed) {
    let t = 0
    let k = 0
    for (let s = 0; s < n; s++) {
      time[s] = t
      while (k < cfg.rates.length - 1 && s + 1 >= cfg.rates[k].end) k++
      t += 1 / cfg.rates[k].rate
    }
  } else {
    // microseconds, or nanoseconds when the start time has that resolution
    const unit = (cfg.start.digits > 6 ? 1e-9 : 1e-6) * cfg.timeMult
    const t0 = Number.isFinite(stamps[0]) ? stamps[0] : 0
    let last = 0
    for (let s = 0; s < n; s++) {
      if (Number.isFinite(stamps[s])) last = (stamps[s] - t0) * unit
      time[s] = last
    }
  }
  return time
}

// the sections of a .cff file
function splitCff(bytes) {
  const latin = new TextDecoder('latin1')
  const head = latin.decode(bytes)
  const re = /---\s*file type:\s*(CFG|INF|HDR|DAT)([^\r\n]*?)---\r?\n/gi
  const marks = []
  for (let m = re.exec(head); m; m = re.exec(head)) {
    marks.push({ kind: m[1].toUpperCase(), at: m.index, from: re.lastIndex })
    if (m[1].toUpperCase() === 'DAT') break // binary data follows
  }
  const out = {}
  marks.forEach((mark, i) => {
    const to = i + 1 < marks.length ? marks[i + 1].at : bytes.length
    out[mark.kind] = bytes.subarray(mark.from, to)
  })
  return out
}

// { cfg, dat } bytes, or { cff } bytes; hdr is optional
export function parseComtrade({ cfg, dat, cff, hdr }) {
  if (cff) {
    const parts = splitCff(cff)
    cfg = parts.CFG
    dat = parts.DAT
    hdr = hdr || parts.HDR
  }
  if (!cfg) throw new Error('The configuration (.cfg) of the record is missing.')
  if (!dat) throw new Error('The data (.dat) of the record is missing.')
  if (dat.length > LIMITS.dataBytes) throw new Error('The data is over 200 MB.')
  const config = parseCfg(decodeText(cfg))
  const data = config.dataType === 'ASCII' ? readAscii(config, dat) : readBinary(config, dat)
  const n = data.stamps.length
  if (!n) throw new Error('The record has no samples.')
  const declared = Math.max(...config.rates.map((r) => r.end), 0)
  if (declared && declared !== n)
    config.warnings.push({ code: 'sampleCount', value: `${declared} / ${n}` })
  const time = sampleTimes(config, data.stamps)
  const triggerOffset =
    config.start.ms === null || config.trigger.ms === null
      ? null
      : (config.trigger.ms - config.start.ms) / 1000
  return {
    ...config,
    samples: n,
    time,
    analog: data.analog,
    digital: data.digital,
    triggerOffset,
    header: hdr ? decodeText(hdr).slice(0, 100000) : '',
  }
}
