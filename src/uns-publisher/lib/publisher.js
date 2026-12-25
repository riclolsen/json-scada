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

// MQTT session of the publisher: last will, store-and-forward and retained
// topics. After each connection: status "online", replay of the spool, then
// onLive() (current snapshot) and direct publishing.
//
// It subscribes only to its own status topic and, for a moment after
// connecting, to the retained "meta" topics. It never uses command topics.

const mqtt = require('mqtt')
const { metaFilters, publisherTopic } = require('./topics')

const REPLAY_PERIOD_MS = 100
const MAX_RECENT = 50000
const CONFIRM_PERIOD_MS = 2000

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

class Publisher {
  constructor({
    urls,
    mqttOptions,
    enterprise,
    id,
    spool,
    replayRate,
    onLive,
    log,
    metaQuietMs = 2000,
  }) {
    Object.assign(this, { urls, mqttOptions, enterprise, id, spool })
    Object.assign(this, { replayRate, onLive, log, metaQuietMs })
    this.base = publisherTopic(enterprise, id)
    this.client = null
    this.connected = false
    this.live = false
    this.session = 0
    this.outstanding = 0
    // QoS 0 messages have no acknowledgement: they are kept until the broker
    // answers a ping sent after them, and stored if the connection ends before.
    this.recent = []
    this.recentMark = null // how many of them the ping in progress confirms
    this.confirmTimer = null
    this.counters = { published: 0, spooled: 0, replayed: 0 }
  }

  start() {
    if (this.client) return
    const options = {
      ...this.mqttOptions,
      clean: true,
      queueQoSZero: false,
      // without this, frequent messages would postpone the ping forever and a
      // dead connection would not be noticed
      reschedulePings: false,
      resubscribe: false,
      will: {
        topic: this.base + '/status',
        payload: Buffer.from('offline'),
        qos: 1,
        retain: true,
      },
    }
    if (this.urls.length > 1) {
      options.servers = this.urls.map((url) => {
        const u = new URL(url)
        const protocol = u.protocol.slice(0, -1)
        return {
          protocol,
          host: u.hostname.replace(/^\[|\]$/g, ''),
          port: parseInt(u.port) || (protocol === 'mqtts' ? 8883 : 1883),
        }
      })
      this.client = mqtt.connect(options)
    } else this.client = mqtt.connect(this.urls[0], options)
    const client = this.client

    client.on('connect', () => {
      this.connected = true
      this.recentMark = null
      // a snapshot waits for the socket with one listener per message
      client.stream?.setMaxListeners?.(0)
      this.log('MQTT - Connected')
      this.runSession(++this.session).catch((err) =>
        this.log('MQTT - Session error: ' + err.message)
      )
    })
    client.on('close', () => this.disconnected())
    client.on('error', (err) =>
      this.log('MQTT - Error: ' + (err.message || err.code))
    )
    client.on('message', (topic, payload, packet) => {
      if (topic === this.base + '/status') {
        // a late last will of a former session or of the other node
        if (
          this.connected &&
          !this.stopping &&
          payload.toString() === 'offline'
        ) {
          this.log('MQTT - Correcting a late offline status')
          this.publishStatus('online')
        }
      } else if (this.onMeta && packet.retain) this.onMeta(topic, payload)
    })
    client.on('packetsend', (packet) => {
      if (packet.cmd === 'pingreq') this.recentMark ??= this.recent.length
    })
    client.on('packetreceive', (packet) => {
      if (packet.cmd !== 'pingresp') return
      this.recent.splice(0, this.recentMark ?? 0)
      this.recentMark = null
    })
    this.confirmTimer = setInterval(() => {
      if (this.connected && this.recent.length && this.recentMark === null)
        client.sendPing()
    }, CONFIRM_PERIOD_MS)
  }

  disconnected() {
    if (this.connected) this.log('MQTT - Disconnected')
    this.connected = false
    this.live = false
    this.session++
    // They may never have reached the broker: replay them too.
    for (const m of this.recent) this.spool.append(m)
    this.recent = []
    this.recentMark = null
    this.spool.flush()
  }

  async stop() {
    const client = this.client
    if (!client) return
    this.stopping = true
    clearInterval(this.confirmTimer)
    if (this.connected)
      await Promise.race([this.publishStatus('offline'), sleep(2000)])
    this.recent = [] // a clean end: they were sent
    this.live = false
    this.session++
    this.client = null
    await Promise.race([client.endAsync(), sleep(2000)])
    client.end(true)
    client.removeAllListeners('close')
    this.connected = false
    this.outstanding = 0
  }

  async runSession(session) {
    const current = () => session === this.session
    this.publishStatus('online')
    // QoS 0: nothing to acknowledge while the session is being closed
    this.client.subscribe(this.base + '/status', { qos: 0 }, (err) => {
      if (err) this.log('MQTT - Cannot subscribe to own status: ' + err.message)
    })
    const collected = this.collectMeta(current)
    if (this.spool.pending)
      this.log(`MQTT - Replaying ${this.spool.pending} stored messages`)
    await this.replay(current)
    const metas = await collected
    await this.replay(current) // stored while the topics were collected
    // The spool is empty here, in the same tick: nothing can be overtaken.
    if (!current()) return
    this.live = true
    this.onLive(metas)
  }

  async replay(current) {
    const size = Math.max(1, Math.round((this.replayRate * REPLAY_PERIOD_MS) / 1000))
    const period = (size * 1000) / this.replayRate
    while (current()) {
      const batch = this.spool.peek(size)
      if (batch.length === 0) return
      const started = Date.now()
      const sent = Promise.all(
        batch.map((m) =>
          this.publish(m.topic, historical(m.payload), { qos: 1, retain: false })
        )
      ).then(() => true)
      while (current() && !(await Promise.race([sent, sleep(1000)])));
      if (!current()) return
      this.spool.done(batch.length)
      this.counters.replayed += batch.length
      await sleep(Math.max(0, period - (Date.now() - started)))
    }
  }

  // Retained "meta" topics of this publisher: Map of asset topic -> meta.
  async collectMeta(current) {
    const found = new Map()
    const filters = metaFilters(this.enterprise)
    let last = Date.now()
    this.onMeta = (topic, payload) => {
      last = Date.now()
      try {
        const meta = JSON.parse(payload.toString())
        if (meta.publisher === this.id)
          found.set(topic.slice(this.enterprise.length + 1, -'/meta'.length), meta)
      } catch {
        // not a message of this publisher
      }
    }
    try {
      const subscribed = this.client.subscribeAsync(filters, { qos: 0 })
      subscribed.catch(() => {})
      const granted = await Promise.race([subscribed, sleep(10000)])
      if (!granted || granted.some((g) => g.qos >= 128))
        this.log('MQTT - No permission to read "meta": old topics are not removed')
      last = Date.now()
      const limit = last + 60000
      while (current() && Date.now() - last < this.metaQuietMs && Date.now() < limit)
        await sleep(100)
      if (current()) this.client.unsubscribe(filters)
    } catch (err) {
      this.log('MQTT - Cannot read "meta" topics: ' + err.message)
    }
    if (current()) this.onMeta = null
    return found
  }

  // Resolves when sent (QoS 0) or acknowledged (QoS 1).
  publish(topic, payload, { qos, retain }) {
    this.outstanding++
    const client = this.client
    return new Promise((resolve, reject) => {
      client.publish(topic, payload, { qos, retain }, (err) => {
        if (this.client === client) this.outstanding--
        if (err) reject(err)
        else resolve()
      })
    })
  }

  publishStatus(status) {
    return this.publish(this.base + '/status', status, {
      qos: 1,
      retain: true,
    }).catch((err) => this.log('MQTT - Status not published: ' + err.message))
  }

  publishInfo(info) {
    if (!this.connected) return
    this.publish(this.base + '/info', JSON.stringify(info), {
      qos: 0,
      retain: true,
    }).catch(() => {})
  }

  // Publish below the enterprise. While not live the message is stored, except
  // the ones a snapshot sends again (`transient`).
  send(topic, data, { qos, retain, transient = false }) {
    const message = {
      at: Date.now(),
      topic: this.enterprise + '/' + topic,
      payload: JSON.stringify(data),
    }
    if (!this.live) {
      if (transient) return
      this.spool.append(message)
      this.counters.spooled++
      return
    }
    this.counters.published++
    if (qos === 0 && !transient) {
      this.recent.push(message)
      if (this.recent.length > MAX_RECENT) {
        this.recent.shift()
        if (this.recentMark) this.recentMark--
      }
    }
    this.publish(message.topic, message.payload, { qos, retain }).catch((err) =>
      this.log('MQTT - Not published: ' + err.message, 2)
    )
  }

  // Remove a retained message.
  clear(topic) {
    if (!this.live) return
    this.publish(this.enterprise + '/' + topic, '', {
      qos: 1,
      retain: true,
    }).catch((err) => this.log('MQTT - Not cleared: ' + err.message))
  }
}

function historical(payload) {
  try {
    return JSON.stringify({ ...JSON.parse(payload), historical: true })
  } catch {
    return payload
  }
}

module.exports = { Publisher }
