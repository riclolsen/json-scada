/*
 * Reads the header of a COMTRADE configuration (.cfg, or the CFG section of a
 * .cff) for the file catalog: station, recorder, times, rates, channel counts.
 * Times are kept as written ("device time"): COMTRADE before 2013 has no time
 * zone. The full parser is in the AdminUI (src/lib/comtrade).
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 */

'use strict'

const MAX_HEADER_BYTES = 2 * 1024 * 1024
const MAX_CHANNELS = 999
const MAX_RATES = 100

function decode(buf) {
  try {
    return new TextDecoder('utf-8', { fatal: true }).decode(buf)
  } catch (e) {
    return new TextDecoder('windows-1252').decode(buf)
  }
}

// "dd/mm/yyyy,hh:mm:ss.ssssss" as written, or null
function dateTime(line) {
  if (!line) return null
  const s = line.trim().slice(0, 64)
  return /^\d{1,2}\/\d{1,2}\/\d{2,4}\s*,\s*\d{1,2}:\d{2}:\d{2}(\.\d+)?$/.test(s)
    ? s
    : null
}

// the header of a .cfg/.cff buffer, or null when it is not one
function parseComtradeHeader(buf) {
  let text = decode(buf.subarray(0, MAX_HEADER_BYTES))
  const cff = /---\s*file type:\s*CFG\s*---\r?\n/i.exec(text)
  if (cff) text = text.slice(cff.index + cff[0].length)
  const lines = text.split(/\r?\n/)
  if (lines.length < 3) return null

  const first = lines[0].split(',')
  const counts = lines[1].split(',').map((s) => s.trim())
  const total = parseInt(counts[0], 10)
  const analogs = parseInt(counts[1], 10)
  const digitals = parseInt(counts[2], 10)
  if (!(total >= 0 && analogs >= 0 && digitals >= 0)) return null
  if (analogs > MAX_CHANNELS || digitals > MAX_CHANNELS) return null

  let i = 2 + analogs + digitals
  const frequency = parseFloat(lines[i++])
  const nRates = parseInt(lines[i++], 10)
  const rates = []
  let samples = 0
  if (nRates >= 0 && nRates <= MAX_RATES) {
    // with no fixed rate there is still one line: "0,<last sample>"
    for (let k = 0; k < Math.max(nRates, 1); k++) {
      const [rate, end] = String(lines[i++] ?? '').split(',').map(Number)
      if (Number.isFinite(rate) && Number.isFinite(end)) {
        rates.push(rate)
        samples = Math.max(samples, end)
      }
    }
  }
  return {
    station: (first[0] || '').trim().slice(0, 128),
    recorder: (first[1] || '').trim().slice(0, 128),
    revision: (first[2] || '1991').trim().slice(0, 8),
    analogs,
    digitals,
    frequency: Number.isFinite(frequency) ? frequency : null,
    rates,
    samples,
    startTime: dateTime(lines[i]),
    triggerTime: dateTime(lines[i + 1]),
    dataType: String(lines[i + 2] ?? '').trim().toUpperCase().slice(0, 16),
  }
}

module.exports = { parseComtradeHeader, MAX_HEADER_BYTES }
