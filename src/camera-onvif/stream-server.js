/*
 * MPEG1/JSMpeg stream server for the ONVIF/RTSP camera driver.
 *
 * Spawns ffmpeg to transcode a video source to MPEG1 in an MPEG-TS container
 * and broadcasts the output to the browser clients of a WebSocket server
 * (JSMpeg protocol). One instance serves one camera connection.
 *
 * Events:
 *   'failure' (reason, stderrTail) - emitted once when ffmpeg exits, fails to
 *                                    spawn or the WebSocket server fails
 *   'stderr'  (line)               - each ffmpeg diagnostic output line
 *   'client'  (address, count)     - a WebSocket client connected
 *
 * ffmpeg output lines are redacted (URL credentials and the given secrets)
 * before being reported, ffmpeg prints its input URL in error messages.
 *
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

const { spawn } = require('child_process')
const { EventEmitter } = require('events')
const { WebSocket, WebSocketServer } = require('ws')

// data is not sent to a client while its send buffer is above this size
// (slow client), the MPEG1 decoder resynchronizes on the next frame
const MAX_WS_BUFFERED_BYTES = 2 * 1024 * 1024
const STDERR_TAIL_LINES = 10 // last ffmpeg messages reported on failure
const KILL_GRACE_MS = 5000 // SIGKILL ffmpeg if it ignores the termination request
const MIN_SECRET_LENGTH = 3 // shorter secrets would mangle the log lines

class StreamServer extends EventEmitter {
  /**
   * @param {object} options
   * @param {string} options.url - ffmpeg input URL
   * @param {string} [options.host] - WebSocket bind address (all interfaces when empty)
   * @param {number} options.port - WebSocket port
   * @param {string} options.ffmpegPath - ffmpeg executable
   * @param {string[]} [options.inputArgs] - ffmpeg arguments placed before -i
   * @param {string[]} [options.outputArgs] - ffmpeg arguments placed after -i
   * @param {string[]} [options.secrets] - strings removed from ffmpeg output lines
   * @param {number} [options.killGraceMs] - wait before SIGKILL on stop
   */
  constructor(options) {
    super()
    this.options = options
    this.ffmpeg = null
    this.wss = null
    this.stopped = false
    this.failed = false
    this.startTime = null
    this.lastDataTime = null
    this.stderrTail = []
    this.stderrPartial = ''
    this.secrets = (options.secrets || []).filter(
      (s) => typeof s === 'string' && s.length >= MIN_SECRET_LENGTH
    )
  }

  start() {
    this.startTime = Date.now()

    this.wss = new WebSocketServer({
      host: this.options.host || undefined,
      port: this.options.port,
      perMessageDeflate: false,
    })
    this.wss.on('error', (e) =>
      this._fail('WebSocket server error: ' + (e.message || e))
    )
    this.wss.on('connection', (socket, request) => {
      socket.on('error', () => {})
      this.emit(
        'client',
        request?.socket?.remoteAddress || '?',
        this.wss.clients.size
      )
    })

    const args = [
      '-hide_banner',
      '-nostats',
      '-loglevel',
      'warning',
      ...(this.options.inputArgs || []),
      '-i',
      this.options.url,
      '-f',
      'mpegts',
      '-codec:v',
      'mpeg1video',
      ...(this.options.outputArgs || []),
      '-',
    ]
    this.ffmpeg = spawn(this.options.ffmpegPath, args, {
      stdio: ['ignore', 'pipe', 'pipe'],
      windowsHide: true,
    })
    const proc = this.ffmpeg
    proc.stdout.on('data', (chunk) => {
      this.lastDataTime = Date.now()
      this._broadcast(chunk)
    })
    proc.stderr.on('data', (data) => this._stderr(data))
    proc.on('error', (e) =>
      this._fail('ffmpeg process error: ' + (e.message || e))
    )
    proc.on('exit', (code, signal) => {
      if (this.ffmpeg === proc) this.ffmpeg = null
      this._fail(
        `ffmpeg process exited (code: ${code}, signal: ${signal || 'none'})`
      )
    })
    return this
  }

  // stop streaming: kill ffmpeg and close the WebSocket server and its
  // clients; the returned promise resolves when ffmpeg has exited
  stop() {
    this.stopped = true
    const proc = this.ffmpeg
    this.ffmpeg = null
    let exited = Promise.resolve()
    if (
      proc &&
      proc.pid !== undefined &&
      proc.exitCode === null &&
      proc.signalCode === null
    ) {
      exited = new Promise((resolve) => proc.once('exit', () => resolve()))
      const killTimer = setTimeout(() => {
        try {
          proc.kill('SIGKILL')
        } catch (e) {}
      }, this.options.killGraceMs ?? KILL_GRACE_MS)
      killTimer.unref()
      proc.once('exit', () => clearTimeout(killTimer))
      try {
        proc.kill()
      } catch (e) {}
    }
    if (this.wss) {
      for (const client of this.wss.clients) {
        try {
          client.terminate()
        } catch (e) {}
      }
      try {
        this.wss.close()
      } catch (e) {}
      this.wss = null
    }
    return exited
  }

  clientCount() {
    return this.wss ? this.wss.clients.size : 0
  }

  // true when ffmpeg delivers no video data for longer than timeoutMs
  isStalled(timeoutMs) {
    if (this.stopped || this.startTime === null) return false
    const last = this.lastDataTime !== null ? this.lastDataTime : this.startTime
    return Date.now() - last > timeoutMs
  }

  // true when video data was received within timeoutMs
  isReceiving(timeoutMs) {
    return (
      !this.stopped &&
      this.lastDataTime !== null &&
      Date.now() - this.lastDataTime <= timeoutMs
    )
  }

  _broadcast(chunk) {
    if (!this.wss) return
    for (const client of this.wss.clients) {
      if (client.readyState !== WebSocket.OPEN) continue
      if (client.bufferedAmount > MAX_WS_BUFFERED_BYTES) continue
      client.send(chunk, { binary: true })
    }
  }

  _stderr(data) {
    const lines = (this.stderrPartial + data.toString()).split(/\r?\n|\r/)
    this.stderrPartial = lines.pop()
    for (const rawLine of lines) {
      if (rawLine.trim() === '') continue
      const line = redact(rawLine, this.secrets)
      this.stderrTail.push(line)
      if (this.stderrTail.length > STDERR_TAIL_LINES) this.stderrTail.shift()
      this.emit('stderr', line)
    }
  }

  _fail(reason) {
    if (this.stopped || this.failed) return
    this.failed = true
    this.emit('failure', reason, this.stderrTail.slice())
  }
}

// hide URL credentials (scheme://user:password@) and secret strings
function redact(line, secrets = []) {
  let s = line.replace(
    /([a-z][a-z0-9+.-]*:\/\/)[^\s/@]+@/gi,
    '$1****:****@'
  )
  for (const secret of secrets) s = s.split(secret).join('****')
  return s
}

StreamServer.KILL_GRACE_MS = KILL_GRACE_MS
StreamServer.redact = redact

module.exports = StreamServer
