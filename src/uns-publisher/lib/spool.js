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

// Store-and-forward queue on disk: JSON lines in numbered segment files, read
// and deleted in order. Limited by size and age: the oldest segment goes first.
// A segment is deleted only after all its messages were acknowledged, so an
// interrupted replay repeats messages, it never loses them.

const fs = require('fs')
const path = require('path')

const SEGMENT_FILE = /^\d{12}\.jsonl$/

class Spool {
  constructor({ dir, maxBytes, maxAgeMs, segmentBytes, log = () => {} }) {
    this.dir = dir
    this.maxBytes = maxBytes
    this.maxAgeMs = maxAgeMs
    this.segmentBytes =
      segmentBytes ?? Math.max(1024, Math.min(4 * 1048576, maxBytes / 8))
    this.log = log
    this.segments = [] // { file, bytes, count, newest }
    this.buffer = [] // lines of this cycle, not yet written
    this.head = null // messages of the first segment being replayed
    this.headPos = 0
    this.open = false // whether the last segment still takes lines
    this.dropped = 0
    fs.mkdirSync(dir, { recursive: true })
    for (const name of fs.readdirSync(dir).sort()) {
      if (!SEGMENT_FILE.test(name)) continue
      const file = path.join(dir, name)
      const messages = this.parse(file)
      if (messages.length === 0) {
        this.remove(file)
        continue
      }
      this.segments.push({
        file,
        bytes: fs.statSync(file).size,
        count: messages.length,
        newest: messages[messages.length - 1].at,
      })
    }
    this.sequence = this.segments.length
      ? parseInt(path.basename(this.segments[this.segments.length - 1].file))
      : 0
  }

  // Messages waiting to be replayed.
  get pending() {
    return (
      this.segments.reduce((n, s) => n + s.count, 0) +
      this.buffer.length -
      this.headPos
    )
  }

  get bytes() {
    return this.segments.reduce((n, s) => n + s.bytes, 0)
  }

  append(message) {
    this.buffer.push({
      at: message.at,
      line: JSON.stringify({
        at: message.at,
        t: message.topic,
        p: message.payload,
      }),
    })
  }

  // Write the buffered lines. A disk error drops them, and is reported.
  flush() {
    while (this.buffer.length) {
      let bytes = 0
      const lines = []
      while (this.buffer.length && bytes < this.segmentBytes) {
        const item = this.buffer.shift()
        lines.push(item)
        bytes += Buffer.byteLength(item.line) + 1
      }
      let segment = this.segments[this.segments.length - 1]
      if (!this.open || !segment || segment.bytes >= this.segmentBytes) {
        this.sequence++
        segment = {
          file: path.join(
            this.dir,
            String(this.sequence).padStart(12, '0') + '.jsonl'
          ),
          bytes: 0,
          count: 0,
          newest: 0,
        }
        this.segments.push(segment)
        this.open = true
      }
      try {
        fs.appendFileSync(
          segment.file,
          lines.map((l) => l.line + '\n').join('')
        )
        segment.bytes += bytes
        segment.count += lines.length
        segment.newest = lines[lines.length - 1].at
      } catch (err) {
        this.dropped += lines.length
        this.open = false // the last line may be cut
        if (segment.count === 0) this.segments.pop()
        this.log(`Spool - Cannot write ${segment.file}: ${err.message}`)
      }
    }
    this.limit()
  }

  // Drop the oldest segments beyond the limits (never the one being replayed).
  limit(now = Date.now()) {
    const first = this.head ? 1 : 0
    while (
      this.segments.length > first + 1 &&
      this.bytes > this.maxBytes
    )
      this.drop(first)
    while (
      this.segments.length > first &&
      this.segments[first].newest < now - this.maxAgeMs
    )
      this.drop(first)
  }

  drop(index) {
    const [segment] = this.segments.splice(index, 1)
    if (this.segments.length === 0) this.open = false
    this.remove(segment.file)
    this.dropped += segment.count
    this.log(`Spool - Limit reached: ${segment.count} oldest messages dropped`)
  }

  // Next messages in order, at most `max`. Call done() with how many were sent.
  peek(max) {
    this.flush()
    if (!this.head) {
      if (this.segments.length === 0) return []
      // new messages go to another file from now on
      if (this.segments.length === 1) this.open = false
      this.head = this.parse(this.segments[0].file)
      this.headPos = 0
      this.segments[0].count = this.head.length
      if (this.head.length === 0) {
        this.done(0)
        return this.peek(max)
      }
    }
    return this.head.slice(this.headPos, this.headPos + max)
  }

  done(count) {
    this.headPos += count
    if (!this.head || this.headPos < this.head.length) return
    this.remove(this.segments.shift().file)
    this.head = null
    this.headPos = 0
  }

  parse(file) {
    const messages = []
    let text = ''
    try {
      text = fs.readFileSync(file, 'utf8')
    } catch (err) {
      this.log(`Spool - Cannot read ${file}: ${err.message}`)
    }
    for (const line of text.split('\n')) {
      if (!line) continue
      try {
        const { at, t, p } = JSON.parse(line)
        if (typeof t === 'string' && typeof p === 'string')
          messages.push({ at, topic: t, payload: p })
      } catch {
        // a line cut by a crash
      }
    }
    return messages
  }

  remove(file) {
    try {
      fs.unlinkSync(file)
    } catch (err) {
      if (err.code !== 'ENOENT')
        this.log(`Spool - Cannot delete ${file}: ${err.message}`)
    }
  }
}

module.exports = { Spool }
