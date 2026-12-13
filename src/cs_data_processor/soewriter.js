'use strict'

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

// Batched soeData writer and the EXPERIMENTAL client-level bulk write
// Batched soeData writer, as the Go soeWriter (../cs_data_processor-go/
// writers.go): an event is counted when queued, a batch leaves lingerMs after
// its first event or at maxBatch events, one insert in flight at a time.
// Change both together.

class SoeWriter {
  constructor({ getCollection, writeConcern, Metrics, Counter, Stage, Log, lingerMs = 20, maxBatch = 500 }) {
    Object.assign(this, { getCollection, writeConcern, Metrics, Counter, Stage, Log, lingerMs, maxBatch })
    this.batch = []
    this.timer = null
    this.running = false
  }

  add(doc) {
    this.batch.push(doc)
    this.Metrics.inc(this.Counter.SoeInserted)
    if (this.batch.length >= this.maxBatch) this.flush()
    else if (!this.timer) this.timer = setTimeout(() => this.flush(), this.lingerMs)
  }

  async flush() {
    if (this.timer) {
      clearTimeout(this.timer)
      this.timer = null
    }
    if (this.running || this.batch.length === 0) return
    const collection = this.getCollection()
    if (!collection) {
      // not connected: retried later, as the Go writer waits for MongoDB
      this.timer = setTimeout(() => this.flush(), 1000)
      return
    }
    this.running = true
    const docs = this.batch
    this.batch = []
    const start = process.hrtime.bigint()
    try {
      await collection.insertMany(docs, { ordered: false, writeConcern: this.writeConcern })
    } catch (err) {
      this.Metrics.inc(this.Counter.Errors)
      this.Log.log('Error on Mongodb query!', err)
    }
    this.Metrics.stage(this.Stage.SoeWrite).observeSince(start)
    this.running = false
    if (this.batch.length >= this.maxBatch) this.flush()
    else if (this.batch.length > 0 && !this.timer)
      this.timer = setTimeout(() => this.flush(), this.lingerMs)
  }
}

module.exports = { SoeWriter }
