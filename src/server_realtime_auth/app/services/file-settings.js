/*
 * The fileTransfer object of a protocol connection, reduced to its known
 * fields with safe values (see docs/schema.md). Everything is off unless set.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 */

'use strict'

const PROTOCOLS = ['sftp', 'ftps', 'ftps-implicit', 'ftp']

const SERVER_DRIVERS = [
  'IEC61850_SERVER',
  'DNP3_SERVER',
  'IEC60870-5-104_SERVER',
  'IEC60870-5-101_SERVER',
]

const bool = (v) => v === true || v === 'true'
const text = (v, max = 256) => String(v ?? '').trim().slice(0, max)
const number = (v, dflt, min, max) => {
  const n = Number(v)
  return v !== '' && v !== null && Number.isFinite(n) ? Math.min(Math.max(n, min), max) : dflt
}

// a list given as an array, or as text with one entry per line or comma
function list(v, max = 100) {
  const items = Array.isArray(v) ? v : String(v ?? '').split(/[\r\n,]+/)
  return items
    .map((s) => text(s, 1024))
    .filter(Boolean)
    .slice(0, max)
}

// the normalised object, or undefined when there is none
function normalizeFileTransfer(ft, driver) {
  if (!ft || typeof ft !== 'object' || Array.isArray(ft)) return undefined
  if (SERVER_DRIVERS.includes(driver))
    return {
      enabled: bool(ft.enabled),
      group1: text(ft.group1, 100),
      // uploads and remote removal are off unless set
      allowUpload: bool(ft.allowUpload),
      allowRemoteDelete: bool(ft.allowRemoteDelete),
      maxFileSizeMB: number(ft.maxFileSizeMB, 16, 1, 2048),
      quotaMB: number(ft.quotaMB, 256, 1, 102400),
      quotaFiles: number(ft.quotaFiles, 500, 1, 100000),
      uploadPatterns: list(ft.uploadPatterns),
    }
  const out = {
    enabled: bool(ft.enabled),
    group1: text(ft.group1, 100),
    directories: list(ft.directories).filter(
      (d) => !d.replace(/\\/g, '/').split('/').includes('..')
    ),
    patterns: list(ft.patterns),
    autoRetrieve: bool(ft.autoRetrieve),
    scanInterval: number(ft.scanInterval, 300, 10, 86400),
    deleteSourceAfterStore: bool(ft.deleteSourceAfterStore),
    allowDelete: bool(ft.allowDelete),
    allowSend: bool(ft.allowSend),
    maxFileSizeMB: number(ft.maxFileSizeMB, 64, 1, 2048),
    allowedHours: /^\d{1,2}(:\d{2})?\s*-\s*\d{1,2}(:\d{2})?$/.test(text(ft.allowedHours))
      ? text(ft.allowedHours)
      : '',
  }
  if (driver === 'FTP_SFTP') {
    out.protocol = PROTOCOLS.includes(ft.protocol) ? ft.protocol : 'sftp'
    out.hostKeyFingerprint = text(ft.hostKeyFingerprint, 100)
    out.recursive = bool(ft.recursive)
    out.legacyAlgorithms = bool(ft.legacyAlgorithms)
    out.timeZone = text(ft.timeZone, 64)
  }
  return out
}

module.exports = { SERVER_DRIVERS, normalizeFileTransfer }
