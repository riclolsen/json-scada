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

// Joins the pieces: model index, poll cycle, report by exception and messages.

const AppDefs = require('../app-defs')
const { CATEGORIES } = require('./topics')
const { buildIndex } = require('./model-registry')
const { evaluateAsset } = require('./quality')
const { changedCategories } = require('./rbe')
const { categoryPayload, alarmPayload, metaPayload } = require('./payloads')

class Engine {
  constructor({ poller, publisher, options, nodeName, log }) {
    Object.assign(this, { poller, publisher, options, nodeName, log })
    this.models = new Map()
    this.index = buildIndex([])
    this.failedModels = []
    this.tokens = new Map() // last seen version of each tag's row
    this.loaded = false // the models were read at least once
    this.nextModelCheck = 0
    this.nextInfo = 0
    this.nextWarning = 0
    this.source = 'starting' // ok, unavailable
    this.clockOffset = 0 // database time - local time
    this.snapshotPending = false
    this.foundMeta = null // retained topics found at connection
    this.retryAt = 0
    this.counters = { cycles: 0, overruns: 0, errors: 0, alarmEvents: 0 }
    this.lastCycleMs = 0
    this.running = false
    this.stopped = false
  }

  // Called by the publisher when it starts to publish directly.
  onLive(foundMeta) {
    this.foundMeta = foundMeta
    this.snapshotPending = true
  }

  async run() {
    this.running = true
    while (!this.stopped) {
      const started = Date.now()
      try {
        await this.cycle()
      } catch (err) {
        this.counters.errors++
        this.log('Cycle error: ' + (err.stack || err.message))
      }
      this.lastCycleMs = Date.now() - started
      const period = this.options.pollIntervalMs
      if (this.lastCycleMs > period) {
        this.counters.overruns++
        if (Date.now() > this.nextWarning) {
          this.nextWarning = Date.now() + 60000
          this.log(
            `Poll cycle took ${this.lastCycleMs} ms, longer than its period of ${period} ms`
          )
        }
      }
      if (Date.now() >= this.nextInfo) this.publishInfo()
      await this.pause(Math.max(10, period - this.lastCycleMs))
    }
    this.running = false
  }

  pause(ms) {
    return new Promise((resolve) => {
      this.wake = resolve
      setTimeout(resolve, ms)
    })
  }

  async stop() {
    this.stopped = true
    this.poller.close() // ends a query in progress
    this.wake?.()
    for (let i = 0; i < 100 && this.running; i++)
      await new Promise((resolve) => setTimeout(resolve, 50))
  }

  async cycle() {
    // The broker does not keep up: skip, the next cycle sends the newest values.
    if (this.publisher.live && this.publisher.outstanding > AppDefs.MAX_OUTSTANDING)
      return
    this.counters.cycles++

    let changes = null
    if (Date.now() >= this.retryAt) {
      try {
        await this.poller.connect()
        if (Date.now() >= this.nextModelCheck) await this.checkModels()
        changes = await this.poller.readChanges(this.index, this.tokens)
      } catch (err) {
        if (this.stopped) return
        this.retryAt = Date.now() + AppDefs.PG_RETRY_MS
        this.poller.close()
        this.log('PostgreSQL - ' + (err.message || err.code))
        this.setSource('unavailable')
      }
    }
    if (this.stopped) return
    // From here on there is no await: messages of a cycle are never mixed with
    // a change of the publisher's state.
    if (changes) {
      this.setSource('ok')
      this.clockOffset = changes.now - Date.now()
      this.reportErrors(changes.errors)
    }
    const now = Date.now() + this.clockOffset
    if (this.snapshotPending && this.loaded) this.publishSnapshot(now)
    if (changes) this.process(changes)
    else if (this.source === 'unavailable') this.expire(now)
    this.heartbeat(now)
    this.publisher.spool.flush()
  }

  setSource(source) {
    if (this.source === source) return
    this.source = source
    this.nextInfo = 0
  }

  reportErrors(errors) {
    for (const { model, message } of errors) {
      this.counters.errors++
      this.log(`Model ${model.key} - ${message}`)
      model.failures = (model.failures ?? 0) + 1
      if (model.failures === 1) {
        // probably redeployed just now: read the models again
        model.retryAt = Date.now() + AppDefs.PG_RETRY_MS
        this.nextModelCheck = 0
      } else
        model.retryAt = Date.now() + this.options.modelCheckSeconds * 1000
    }
  }

  // ---- models ----

  async checkModels() {
    const { models, failed } = await this.poller.loadModels(
      this.models,
      this.options.models
    )
    this.nextModelCheck = Date.now() + this.options.modelCheckSeconds * 1000
    for (const f of failed)
      if (!this.failedModels.some((o) => o.key === f.key && o.reason === f.reason))
        this.log(`Model ${f.key} cannot be read: ${f.reason}`)
    this.failedModels = failed
    const same =
      this.loaded &&
      models.size === this.models.size &&
      [...models].every(([key, m]) => this.models.get(key) === m)
    this.models = models
    this.loaded = true
    if (!same) this.applyModels()
    this.removeOldTopics()
  }

  applyModels() {
    const old = this.index
    this.index = buildIndex([...this.models.values()])
    const { topics, skipped } = this.index
    for (const [topic, asset] of topics) {
      const before = old.topics.get(topic)
      if (before === asset) continue
      asset.dirty = true
      asset.last = undefined
      asset.values = undefined
      asset.alarms = new Map()
      // the alarm states already known, so a change is still noticed
      for (const [name, state] of before?.alarms ?? [])
        if (before.bindings[name] === asset.bindings[name])
          asset.alarms.set(name, state)
      this.sendMeta(asset)
      for (const c of before?.categories ?? [])
        if (!asset.categories.includes(c)) this.publisher.clear(`${topic}/${c}`)
    }
    for (const topic of old.topics.keys())
      if (!topics.has(topic)) this.clearAsset(topic)
    for (const tag of this.tokens.keys())
      if (!this.index.tags.has(tag)) this.tokens.delete(tag)
    this.log(
      `Models - ${[...this.models.values()].filter((m) => m.enabled).length} published, ` +
        `${topics.size} assets, ${this.index.tags.size} tags, ${skipped.length} assets skipped`
    )
    for (const s of skipped.slice(0, 20))
      this.log(`Models - Skipped ${s.asset}: ${s.reason}`)
    this.nextInfo = 0
  }

  // Retained topics of assets removed or renamed while this process was away.
  // Only with all the models read, so a failure never erases the namespace.
  removeOldTopics() {
    if (!this.foundMeta || !this.publisher.live) return
    if (!this.loaded || this.failedModels.length || this.source === 'unavailable')
      return
    for (const [topic, meta] of this.foundMeta) {
      const asset = this.index.topics.get(topic)
      if (!asset) {
        this.log(`MQTT - Removing the topics of ${topic}`)
        this.clearAsset(topic)
        continue
      }
      for (const a of Object.values(meta.attributes ?? {}))
        if (CATEGORIES.includes(a?.category) && !asset.categories.includes(a.category))
          this.publisher.clear(`${topic}/${a.category}`)
    }
    this.foundMeta = null
  }

  clearAsset(topic) {
    // "meta" goes last: it is what finds the others again if interrupted
    for (const c of [...CATEGORIES, 'meta']) this.publisher.clear(`${topic}/${c}`)
  }

  // ---- messages ----

  sendMeta(asset) {
    this.publisher.send(
      `${asset.topic}/meta`,
      metaPayload(asset, this.publisher.id),
      { qos: 1, retain: true, transient: true }
    )
  }

  sendCategories(asset, categories, now, transient) {
    for (const c of categories) {
      this.publisher.send(
        `${asset.topic}/${c}`,
        categoryPayload(asset, c, asset.values, now),
        {
          qos: c === 'state' ? 1 : 0,
          retain: c === 'state' || this.options.telemetryRetain,
          transient,
        }
      )
    }
    asset.last ??= {}
    for (const attr of asset.attrs)
      if (categories.includes(attr.category))
        asset.last[attr.name] = asset.values[attr.name]
    if (categories.length) asset.lastSent = now
  }

  publishSnapshot(now) {
    this.snapshotPending = false
    this.removeOldTopics()
    for (const asset of this.index.topics.values()) {
      this.sendMeta(asset)
      if (asset.values) this.sendCategories(asset, asset.categories, now, true)
    }
    this.nextInfo = 0
    this.log(`MQTT - Snapshot of ${this.index.topics.size} assets published`)
  }

  process({ now, points, rows }) {
    for (const [asset, row] of rows) {
      const own = new Map(asset.tags.map((t) => [t, points.get(t)]))
      asset.points = own
      this.update(asset, evaluateAsset(asset, own, now, row), now)
      this.sendAlarms(asset, now)
      asset.dirty = false
      asset.model.failures = 0
    }
  }

  update(asset, { attrs, nextCheck }, now) {
    asset.values = attrs
    asset.nextCheck = nextCheck
    // The first values are not a change: they are in the snapshot that follows
    // a connection, so they are not stored for a replay.
    const first = asset.last === undefined
    this.sendCategories(asset, changedCategories(asset, asset.last, attrs), now, first)
  }

  // Without PostgreSQL the known values still age.
  expire(now) {
    for (const asset of this.index.topics.values())
      if (asset.values && asset.nextCheck <= now)
        this.update(
          asset,
          evaluateAsset(asset, asset.points, now, undefined, asset.values),
          now
        )
  }

  sendAlarms(asset, now) {
    for (const attr of asset.attrs) {
      if (attr.derived) continue
      const point = asset.points.get(asset.bindings[attr.name])
      if (!point) continue
      const active = point.alarmed === true
      const before = asset.alarms.get(attr.name)
      asset.alarms.set(attr.name, active)
      // the first state seen is not a change
      if (before === undefined || before === active) continue
      this.counters.alarmEvents++
      this.publisher.send(
        `${asset.topic}/alarms`,
        alarmPayload(attr, asset.values[attr.name], point, now),
        { qos: 1, retain: false }
      )
    }
  }

  heartbeat(now) {
    const period = this.options.heartbeatSeconds * 1000
    if (!(period > 0) || !this.publisher.live) return
    for (const asset of this.index.topics.values())
      if (asset.values && asset.lastSent <= now - period)
        this.sendCategories(asset, asset.categories, now, true)
  }

  publishInfo() {
    this.nextInfo = Date.now() + AppDefs.INFO_INTERVAL_MS
    const { publisher } = this
    const { skipped, topics, tags } = this.index
    publisher.publishInfo({
      timestamp: new Date().toISOString(),
      version: AppDefs.VERSION,
      node: this.nodeName,
      source: this.source,
      replaying: !publisher.live,
      models: [...this.models.values()].filter((m) => m.enabled).map((m) => m.name),
      assets: topics.size,
      tags: tags.size,
      skippedAssets: skipped.length,
      skipped: skipped.slice(0, 50),
      failedModels: this.failedModels,
      lastCycleMs: this.lastCycleMs,
      counters: {
        ...publisher.counters,
        ...this.counters,
        spoolPending: publisher.spool.pending,
        spoolDropped: publisher.spool.dropped,
      },
    })
  }
}

module.exports = { Engine }
