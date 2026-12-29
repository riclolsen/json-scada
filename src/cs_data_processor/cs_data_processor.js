/*
 * A process that watches for raw data updates from protocols using a MongoDB change stream.
 * Converts raw protocol values into analogs/statuses then updates realtime, soe and historical data.
 * {json:scada} - Copyright (c) 2020-2025 - Ricardo L. Olsen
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

const AppDefs = require('./app-defs')
const Log = require('./simple-logger')
const LoadConfig = require('./load-config')
const Redundancy = require('./redundancy')
const CommStatus = require('./commstatus')
const Limits = require('./limits')
const AlarmList = require('./alarmlist')
const {
  sourceQuality,
  sourceQualityChanged,
  sourceQualityFields,
} = require('./sourcequality')
const Retention = require('./retention')
const { SoeWriter } = require('./soewriter')
const {
  invalidatePoints,
  queueInvalidPoints,
  invalidationSql,
} = require('./invalidation')
const {
  M: Metrics,
  Stage,
  Counter,
  startMetricsReporter,
} = require('./metrics')
const sqlFilesPath = '../../sql/'
const fs = require('fs')
const { MongoClient, Double, MongoBulkWriteError } = require('mongodb')
const Queue = require('queue-fifo')
const { RtPending, addToSetDocs, SEPARATE } = require('./rtcoalesce')
const {
  PointOverlay,
  runSourceQueuePoller,
  submitQueued,
  lookupItemFrom,
} = require('./sourcequeue')
const { setInterval } = require('timers')

const MongoStatus = { HintMongoIsConnected: false }
const LowestPriorityThatBeeps = 1 // will beep for priorities zero and one

process.on('uncaughtException', (err) =>
  Log.log('Uncaught Exception: ' + (err?.stack || err?.message || JSON.stringify(err)))
)

const args = process.argv.slice(2)
var inst = null
if (args.length > 0) inst = parseInt(args[0])

var logLevel = null
if (args.length > 1) logLevel = parseInt(args[1])
var confFile = null
if (args.length > 2) confFile = args[2]

const jsConfig = LoadConfig(confFile, logLevel, inst)

// latest-value coalescing realtimeData writer, on unless explicitly disabled
// (see rtcoalesce.js)
const RtCoalesce = !(
  (process.env[AppDefs.ENV_PREFIX + 'RT_COALESCE'] || '').toLowerCase() ===
  'false'
)
if (!RtCoalesce)
  Log.log(
    'Config - realtimeData writer: FIFO queue, latest-value coalescing disabled'
  )

// realtimeData/hist/soeData writes acknowledged (w:1) unless explicitly
// disabled: unacknowledged writes of consecutive batches can run on
// different pooled connections and be applied out of order, leaving a
// point's older value in realtimeData
const AckWrites = !(
  (process.env[AppDefs.ENV_PREFIX + 'ACK_WRITES'] || '').toLowerCase() ===
  'false'
)
const AckWriteConcern = { w: AckWrites ? 1 : 0 }
if (!AckWrites)
  Log.log('Config - Unacknowledged (w:0) realtimeData/hist/soeData writes')

// EXPERIMENTAL source data queue consumer (see sourcequeue.js)
const envNum = (name, def) => {
  const v = parseInt(process.env[AppDefs.ENV_PREFIX + name])
  return Number.isFinite(v) && v > 0 ? v : def
}
let SourceQueue =
  (process.env[AppDefs.ENV_PREFIX + 'SOURCE_QUEUE'] || '').toLowerCase() ===
  'true'
const QueuePollMs = envNum('QUEUE_POLL_MS', 20)
const QueuePollLagMs = envNum('QUEUE_POLL_LAG_MS', 1000)

let DivideProcessingExpression = {}
if (
  AppDefs.ENV_PREFIX + 'DIVIDE_EXP' in process.env &&
  process.env[AppDefs.ENV_PREFIX + 'DIVIDE_EXP'].trim() !== ''
) {
  try {
    DivideProcessingExpression = JSON.parse(
      process.env[AppDefs.ENV_PREFIX + 'DIVIDE_EXP']
    )
    Log.log(
      'Divide Processing Expression: ' +
        JSON.stringify(DivideProcessingExpression)
    )
  } catch (e) {
    DivideProcessingExpression = {}
    Log.log('Divide Processing Expression: ERROR!' + e)
    process.exit(1)
  }
}
// EXPERIMENTAL: realtimeData change stream without updateLookup, the point
// documents read with one query per cursor batch
let CSBatchLookup =
  (process.env[AppDefs.ENV_PREFIX + 'CS_BATCH_LOOKUP'] || '').toLowerCase() ===
  'true'
if (CSBatchLookup && Object.keys(DivideProcessingExpression).length > 0) {
  // the expression filters on fullDocument, absent without updateLookup
  Log.log('Change stream batch lookup: not supported with DIVIDE_EXP, disabled')
  CSBatchLookup = false
}
if (CSBatchLookup) Log.log('Change stream batch lookup: ENABLED (experimental)')
if (SourceQueue && Object.keys(DivideProcessingExpression).length > 0) {
  // one consumer reads the whole queue: it cannot be divided between instances
  Log.log('Source queue - disabled: not available with DIVIDE_EXP')
  SourceQueue = false
}

const beepPointKey = -1
const cntUpdatesPointKey = -2
const invalidDetectCycle = 43000

// Latency instrumentation: symbol keys so the timestamps travel with the
// queued update without ever reaching MongoDB (the BSON serializer only
// walks string keys).
const ENQUEUED_AT = Symbol('enqueuedAt')
const SOURCE_TIME = Symbol('sourceTime')

Metrics.setConfig(jsConfig)
Metrics.setActiveProvider(Redundancy.ProcessStateIsActive)

Log.log('Connecting to MongoDB server...')

// pipeline of the batch lookup mode: the update events carry no
// fullDocument, so they are filtered on the update alone and trimmed to what
// the lookup needs (documents without a value are skipped after the lookup)
const lookupPipeline = [
  {
    $match: {
      operationType: 'update',
      'updateDescription.updatedFields.sourceDataUpdate': { $exists: true },
    },
  },
  {
    $project: {
      operationType: 1,
      documentKey: 1,
      'updateDescription.updatedFields.sourceDataUpdate': 1,
    },
  },
]

const pipeline = [
  {
    $project: { documentKey: false },
  },
  {
    $match: {
      $and: [
        { 'fullDocument.value': { $exists: true } },
        DivideProcessingExpression,
        {
          'updateDescription.updatedFields.sourceDataUpdate': { $exists: true },
        },
        {
          $or: [{ operationType: 'update' }, { operationType: 'insert' }],
        },
      ],
    },
  },
  {
    // A change event larger than 16MB kills the change stream (BSONObjectTooLarge),
    // forcing a reconnect/resume that adds seconds of latency and can lose events.
    // For big documents (e.g. large JSON arrays) drop the copy of sourceDataUpdate
    // inside fullDocument, it duplicates updateDescription.updatedFields.sourceDataUpdate.
    $set: {
      'fullDocument.sourceDataUpdate': {
        $cond: [
          { $gt: [{ $bsonSize: '$fullDocument' }, 4 * 1024 * 1024] },
          '$$REMOVE',
          '$fullDocument.sourceDataUpdate',
        ],
      },
    },
  },
]

;(async () => {
  let collection = null
  let histCollection = null
  let sqlHistQueue = new Queue() // queue of historical values to insert on postgreSQL
  const invalidations = [] // invalidated tags to mark on postgreSQL, after the values of sqlRtDataQueue
  let sqlRtDataQueue = new Queue() // queue of realtime values to insert on postgreSQL
  let mongoRtDataQueue = new Queue() // queue of realtime values to insert on MongoDB (RT_COALESCE=false)
  // pending realtimeData updates, one per point (RT_COALESCE, the default)
  const rtPending = new RtPending([SOURCE_TIME])
  const rtQueued = () =>
    RtCoalesce ? rtPending.size : mongoRtDataQueue.size()
  let digitalUpdatesCount = 0
  let clientMongo = null
  let soeCollection = null
  // soeData inserts, batched as the Go soeWriter
  const soeWriter = new SoeWriter({
    getCollection: () =>
      MongoStatus.HintMongoIsConnected ? soeCollection : null,
    writeConcern: AckWriteConcern,
    Metrics,
    Counter,
    Stage,
    Log,
  })
  // alarm list writes (alarmsData), in the order of the changes
  const alarmWriter = new AlarmList.AlarmWriter(() =>
    clientMongo && MongoStatus.HintMongoIsConnected
      ? clientMongo
          .db(jsConfig.mongoDatabaseName)
          .collection(jsConfig.AlarmsDataCollectionName)
      : null
  )

  // publish the queue depths as metrics gauges, so back pressure is visible
  // when comparing implementations
  Metrics.setGaugeProvider(() => ({
    queue_changes: 0, // Node.js processes each change inline, no dispatch queue
    queue_rtdata: rtQueued(),
    queue_hist: sqlHistQueue.size(),
    queue_sqlrt: sqlRtDataQueue.size(),
    queue_soe: 0, // SOE entries are written one by one, not queued
    queue_alarms: alarmWriter.pending,
  }))
  startMetricsReporter(jsConfig)

  // communication status tags (_System.Driver/Conn/Comm.*), instance 1 only
  CommStatus.Start(jsConfig, () =>
    clientMongo && MongoStatus.HintMongoIsConnected
      ? clientMongo.db(jsConfig.mongoDatabaseName)
      : null
  )

  // daily cleanup of soeData / alarmsData and hist expiry, instance 1 only
  Retention.Start(jsConfig, () =>
    clientMongo && MongoStatus.HintMongoIsConnected
      ? clientMongo.db(jsConfig.mongoDatabaseName)
      : null
  )

  // mark as frozen unchanged analog values greater than 1 after timeout
  setInterval(async function () {
    if (collection && MongoStatus.HintMongoIsConnected && clientMongo) {
      collection
        .updateMany(
          {
            $and: [
              { type: 'analog' },
              { invalid: false },
              { frozen: false },
              { substituted: { $ne: true } },
              { frozenDetectTimeout: { $gt: 0.0 } },
              { timeTag: { $ne: null } },
              { $expr: { $gt: [{ $abs: '$value' }, 1.0] } },
              {
                $expr: {
                  $lt: [
                    '$timeTag',
                    {
                      $subtract: [
                        new Date(),
                        { $multiply: ['$frozenDetectTimeout', 1000.0] },
                      ],
                    },
                  ],
                },
              },
            ],
          },
          { $set: { frozen: true } }
        )
        .catch(function (err) {
          Log.log('Error on Mongodb query!', err)
        })
    }
  }, 17317)

  // queue a realtimeData update, tagging it with the timestamps the
  // latency instrumentation needs (symbol keys never reach MongoDB)
  function queueRtUpdate(upd, sourceTimeMs) {
    upd[ENQUEUED_AT] = Date.now()
    if (typeof sourceTimeMs === 'number') upd[SOURCE_TIME] = sourceTimeMs
    if (RtCoalesce) {
      if (rtPending.put(upd)) Metrics.inc(Counter.RtCoalesced)
    } else mongoRtDataQueue.enqueue(upd)
    Metrics.inc(Counter.UpdatesQueued)
    scheduleRtDataFlush()
  }

  // Flush realtimeData updates as soon as possible instead of waiting for a
  // fixed polling period. setImmediate lets the change events already read
  // from the current change stream batch be queued first, and only one bulk
  // write is in flight at a time, so updates coalesce naturally under load.
  let rtFlushScheduled = false
  let rtFlushRunning = false
  function scheduleRtDataFlush() {
    if (rtFlushScheduled || rtFlushRunning) return
    rtFlushScheduled = true
    setImmediate(processRtDataMongoUpdates)
  }

  // process updates to mongo/realtimeData
  async function processRtDataMongoUpdates() {
    rtFlushScheduled = false
    if (
      !collection ||
      !clientMongo ||
      !MongoStatus.HintMongoIsConnected ||
      rtQueued() === 0
    ) {
      return
    }
    rtFlushRunning = true
    let cnt = 0
    let updArr = []
    const flushStart = Date.now()
    const sourceTimes = []
    let batch
    if (RtCoalesce) batch = rtPending.takeAll()
    else {
      batch = []
      while (!mongoRtDataQueue.isEmpty()) {
        batch.push(mongoRtDataQueue.peek())
        mongoRtDataQueue.dequeue()
      }
    }
    for (const upd of batch) {
      if (upd[ENQUEUED_AT] !== undefined)
        Metrics.stage(Stage.WriteLinger).observeMs(flushStart - upd[ENQUEUED_AT])
      if (upd[SOURCE_TIME] !== undefined) sourceTimes.push(upd[SOURCE_TIME])
      const _id = upd._id
      // the update itself is kept intact, a failed batch may be retried
      const set = {}
      for (const k of Object.keys(upd))
        if (k !== '_id' && k !== '$addToSet') set[k] = upd[k]
      updArr.push({
        updateOne: {
          filter: { _id: _id },
          update: { $set: set },
        },
      })
      cnt++
      for (const addToSet of addToSetDocs(upd)) {
        updArr.push({
          updateOne: {
            filter: { _id: _id },
            update: { $addToSet: addToSet },
          },
        })
        cnt++
      }
    }
    const writeStart = process.hrtime.bigint()
    let retry = false
    await collection
      .bulkWrite(updArr, {
        ordered: false,
        writeConcern: AckWriteConcern,
      })
      .catch(function (err) {
        Metrics.inc(Counter.Errors)
        Log.log('Error on Mongodb query!', err)
        // not written (connection level or write concern error, as Go's
        // flushRtBatch): merged back and retried by the fallback timer;
        // errors of single documents would fail again
        retry =
          !(err instanceof MongoBulkWriteError) ||
          !!err.result?.getWriteConcernError?.()
        if (RtCoalesce && retry) rtPending.putBack(batch)
      })
    Metrics.stage(Stage.BulkWrite).observeSince(writeStart)
    if (retry) {
      // as Go: a batch to retry is neither counted nor timed end to end
      rtFlushRunning = false
      return
    }
    const writeDone = Date.now()
    for (const st of sourceTimes)
      Metrics.stage(Stage.EndToEnd).observeMs(writeDone - st)
    Metrics.inc(Counter.MongoBulkWrites)
    Metrics.inc(Counter.MongoDocsWritten, cnt)
    if (cnt) Log.log('Mongo Updates ' + cnt, Log.levelDetailed)
    rtFlushRunning = false
    // updates queued while the write was in flight
    if (rtQueued() > 0) scheduleRtDataFlush()
  }
  // fallback for updates left queued while MongoDB was disconnected
  setInterval(scheduleRtDataFlush, 150)

  // Drops a SQL file for src/process_pg_sql (<prefix><epoch ms>_<instance>.sql).
  // Written to a temporary name and renamed, so the loader never reads a partial file.
  function writeSqlFile(prefix, content) {
    const file =
      sqlFilesPath +
      prefix +
      new Date().getTime() +
      '_' +
      jsConfig.Instance +
      '.sql'
    fs.writeFile(file + '.tmp', content, (err) => {
      if (!err)
        fs.rename(file + '.tmp', file, (errRename) => {
          if (errRename) {
            Metrics.inc(Counter.Errors)
            Log.log('Error renaming SQL file! ' + errRename.message)
            fs.unlink(file + '.tmp', () => {})
          } else Metrics.inc(Counter.SqlFilesWritten)
        })
      else {
        Metrics.inc(Counter.Errors)
        Log.log('Error writing SQL file! ' + err.message)
      }
    })
  }

  // write values to sql files for later insertion on postgreSQL, and mongo hist
  async function processSqlAndMongoHistUpdates() {
    if (!histCollection || !clientMongo || !MongoStatus.HintMongoIsConnected) {
      setTimeout(processSqlAndMongoHistUpdates, 333)
      return
    }

    const histFlushStart = process.hrtime.bigint()
    let histFlushDidWork = false
    try {
      let doInsertData = false
      let sqlTransaction =
        'START TRANSACTION;\n' +
        'INSERT INTO hist (tag, time_tag, value, value_json, time_tag_at_source, flags) VALUES '

      let cntH = 0
      let insertArr = []
      while (!sqlHistQueue.isEmpty()) {
        doInsertData = true
        let entry = sqlHistQueue.peek()
        sqlHistQueue.dequeue()
        sqlTransaction = sqlTransaction + '\n(' + entry.sql + '),'
        insertArr.push(entry.obj)
        cntH++
      }
      if (cntH) Log.log('PGSQL/Mongo Hist updates ' + cntH)

      if (doInsertData) {
        histFlushDidWork = true
        Metrics.inc(Counter.HistDocsWritten, insertArr.length)
        histCollection
          .insertMany(insertArr, { ordered: false, writeConcern: AckWriteConcern })
          .catch(function (err) {
            Metrics.inc(Counter.Errors)
            Log.log('Error on Mongodb query!', err)
          })
        sqlTransaction = sqlTransaction.substring(0, sqlTransaction.length - 1) // remove last comma
        sqlTransaction = sqlTransaction + ' \n'
        // this cause problems when tag/time repeated on same transaction
        // sqlTransaction = sqlTransaction + "ON CONFLICT (tag, time_tag) DO UPDATE SET value=EXCLUDED.value, value_json=EXCLUDED.value_json, time_tag_at_source=EXCLUDED.time_tag_at_source, flags=EXCLUDED.flags;\n";
        sqlTransaction =
          sqlTransaction + 'ON CONFLICT (tag, time_tag) DO NOTHING;\n'
        sqlTransaction = sqlTransaction + 'COMMIT;\n'
        writeSqlFile('pg_hist_', sqlTransaction)
      }

      doInsertData = false
      sqlTransaction = ''
      let cntR = 0
      sqlTransaction =
        sqlTransaction +
        'WITH ordered_values AS (  SELECT DISTINCT ON (tag) tag, time_tag, json_data FROM (VALUES '
      while (!sqlRtDataQueue.isEmpty()) {
        doInsertData = true
        let sql = sqlRtDataQueue.peek()
        sqlRtDataQueue.dequeue()
        sqlTransaction = sqlTransaction + '\n (' + sql + '),'
        cntR++
      }
      sqlTransaction = sqlTransaction.substring(0, sqlTransaction.length - 1) // remove last comma
      sqlTransaction = sqlTransaction + ' \n'
      sqlTransaction =
        sqlTransaction +
        `) AS t(tag, time_tag, json_data)
          ORDER BY tag, time_tag DESC
        )
        INSERT INTO realtime_data (tag, time_tag, json_data)
        SELECT tag, time_tag::timestamptz, json_data::jsonb
        FROM ordered_values
        ON CONFLICT (tag) DO UPDATE 
        SET time_tag = EXCLUDED.time_tag,
            json_data = EXCLUDED.json_data;
    `
      if (cntR) Log.log('PGSQL RT updates ' + cntR)

      // invalidations go after the values, in the same file
      let sqlRt = doInsertData ? sqlTransaction : ''
      for (const entry of invalidations.splice(0))
        sqlRt = sqlRt + '\n' + invalidationSql(entry)
      if (sqlRt !== '') {
        histFlushDidWork = true
        writeSqlFile('pg_rtdata_', sqlRt)
      }
    } catch (e) {
      Metrics.inc(Counter.Errors)
      Log.log('Error in processSqlAndMongoHistUpdates: ' + e)
    }
    if (histFlushDidWork)
      Metrics.stage(Stage.HistWrite).observeSince(histFlushStart)
    setTimeout(processSqlAndMongoHistUpdates, 333)
  }
  processSqlAndMongoHistUpdates()

  let invalidDetectIntervalHandle = null
  let invalidPointsQueued = false // since this node became active
  let latencyIntervalHandle = null
  let resumeToken = null
  let prevResumeToken = null
  let wakeMainLoop = null
  // change handler of the current connection, for the source queue consumer
  let queueHandler = null
  const overlay = new PointOverlay()
  if (SourceQueue) {
    Log.log('Source queue - consuming ' + 'sourceDataQueue (experimental)')
    runSourceQueuePoller({
      alarmWriter,
      // dedicated client: lookups must not wait behind the unacknowledged
      // realtimeData writes of the shared pool
      connect: () =>
        MongoClient.connect(
          jsConfig.mongoConnectionString,
          jsConfig.MongoConnectionOptions
        ),
      dbName: jsConfig.mongoDatabaseName,
      rtCollectionName: jsConfig.RealtimeDataCollectionName,
      getHandler: () =>
        clientMongo && MongoStatus.HintMongoIsConnected ? queueHandler : null,
      overlay,
      pollMs: QueuePollMs,
      lagMs: QueuePollLagMs,
      batchSize: 2000,
      Metrics,
      Counter,
      Stage,
      Log,
    })
  }

  // a change stream error/close/end can fire more than once for the same
  // stream (close follows error), handle only the first one per client
  function closeAndReconnect(client) {
    if (client !== clientMongo) return
    Metrics.inc(Counter.ChangeStreamRetries)
    // not resumable: the collection may have been dropped (e.g. a restore),
    // what was written to it says nothing about the new documents
    if (resumeToken === null || resumeToken === prevResumeToken) overlay.clear()
    if (resumeToken !== null && resumeToken === prevResumeToken) {
      // if resumeToken is the same, it means the error is not recoverable, so cancel the resumeToken
      prevResumeToken = null
      resumeToken = null
    }
    prevResumeToken = resumeToken
    clientMongo = null
    client.close().catch(() => {})
    // reconnect right away instead of waiting for the next loop cycle
    if (wakeMainLoop) setTimeout(wakeMainLoop, 100)
  }

  // Pull changes rather than attaching an async 'change' listener, which
  // would keep admitting events while the writer is full.
  // In batch lookup mode the events of each cursor batch are
  // collected, their point documents read with one _id $in query (on a
  // dedicated client, so the lookup does not wait behind the unacknowledged
  // realtimeData writes) and handled in order with the point's pending
  // update overlaid. Advance the token only through handled events.
  async function readChanges(client, changeStream, handler) {
    let lookupClient = null
    try {
      if (!CSBatchLookup) {
        while (client === clientMongo) {
          const change = await changeStream.next()
          while (alarmWriter.space) await alarmWriter.space
          if (client === clientMongo) handler(change)
        }
        return
      }
      lookupClient = await MongoClient.connect(
        jsConfig.mongoConnectionString,
        jsConfig.MongoConnectionOptions
      )
      const rt = lookupClient
        .db(jsConfig.mongoDatabaseName)
        .collection(jsConfig.RealtimeDataCollectionName)
      const o = {
        getHandler: () => (client === clientMongo ? handler : null),
        alarmWriter,
        onHandled: (item) => { resumeToken = item.token },
        overlay,
        Metrics,
        Counter,
        Stage,
      }
      while (client === clientMongo) {
        const events = [await changeStream.next()]
        while (events.length < 2000 && changeStream.bufferedCount() > 0)
          events.push(await changeStream.next())
        const batch = []
        for (const ev of events) {
          Metrics.inc(Counter.ChangesReceived)
          const it = lookupItemFrom(ev)
          if (it) batch.push({ ...it, token: ev._id })
        }
        if (!(await submitQueued(o, rt, batch))) break
        if (client === clientMongo) resumeToken = changeStream.resumeToken
      }
    } catch (err) {
      Log.log(
        'Error on ChangeStream! ' +
          (err?.codeName || err?.code || '') +
          ' ' +
          (err?.message || err)
      )
      closeAndReconnect(client)
    } finally {
      if (lookupClient) lookupClient.close().catch(() => {})
    }
  }

  while (true) {
    if (clientMongo === null)
      await MongoClient.connect(
        jsConfig.mongoConnectionString,
        jsConfig.MongoConnectionOptions
      )
        .then(async (client) => {
          clientMongo = client
          clientMongo.on('topologyClosed', () => {
            MongoStatus.HintMongoIsConnected = false
            clientMongo = null
            Log.log('MongoDB server topologyClosed')
          })
          MongoStatus.HintMongoIsConnected = true
          Log.log('Connected correctly to MongoDB server')
          if (resumeToken)
            Log.log('resumeToken: ' + JSON.stringify(resumeToken))

          let latencyAccTotal = 0
          let latencyTotalCnt = 0
          let latencyAccMinute = 0
          let latencyMinuteCnt = 0
          let latencyPeak = 0
          clearInterval(latencyIntervalHandle)
          latencyIntervalHandle = setInterval(function () {
            latencyAccMinute = 0
            latencyMinuteCnt = 0
          }, 60000)

          // specify db and collections
          const db = client.db(jsConfig.mongoDatabaseName)
          collection = db.collection(jsConfig.RealtimeDataCollectionName)
          histCollection = db.collection(jsConfig.HistCollectionName)
          soeCollection = db.collection(jsConfig.SoeDataCollectionName)
          const changeStream = collection.watch(
            CSBatchLookup ? lookupPipeline : pipeline,
            {
              ...(CSBatchLookup ? {} : { fullDocument: 'updateLookup' }),
              resumeAfter: resumeToken,
              batchSize: 2000,
            }
          )

          await createSpecialTags(collection)

          Redundancy.Start(5000, clientMongo, db, jsConfig, MongoStatus)

          // periodically, mark invalid data when supervised points not updated within specified period (invalidDetectTimeout) for the point
          // check also stopped protocol driver instances
          clearInterval(invalidDetectIntervalHandle)
          // only on the active node, the one that feeds postgreSQL
          invalidDetectIntervalHandle = setInterval(async function () {
            if (!Redundancy.ProcessStateIsActive()) {
              invalidPointsQueued = false
              return
            }
            if (clientMongo !== null && MongoStatus.HintMongoIsConnected) {
              const invalidateError = (err) => {
                Metrics.inc(Counter.Errors)
                Log.log('Error on Mongodb query! ' + (err?.message || err))
              }
              if (!invalidPointsQueued) {
                invalidPointsQueued = true
                await queueInvalidPoints(collection, invalidations).catch(
                  (err) => {
                    invalidPointsQueued = false
                    invalidateError(err)
                  }
                )
              }
              await invalidatePoints(
                collection,
                {
                  $expr: {
                    $and: [
                      { $eq: ['$origin', 'supervised'] },
                      { $ne: ['$substituted', true] },
                      { $eq: ['$invalid', false] },
                      {
                        $lt: [
                          '$sourceDataUpdate.timeTag',
                          {
                            $subtract: [
                              new Date(),
                              { $multiply: [1000, '$invalidDetectTimeout'] },
                            ],
                          },
                        ],
                      },
                    ],
                  },
                },
                invalidations
              ).catch(invalidateError)

              // look for client drivers instance not updating keep alive, if found invalidate all related data points of all its connections
              const results = await db
                .collection(jsConfig.ProtocolDriverInstancesCollectionName)
                .find({
                  $expr: {
                    $and: [
                      {
                        $in: [
                          '$protocolDriver',
                          [
                            'IEC60870-5-104',
                            'IEC60870-5-101',
                            'IEC60870-5-103',
                            'DNP3',
                            'MQTT',
                            'SPARKPLUG-B',
                            'MQTT-SPARKPLUG-B',
                            'OPC-UA',
                            'OPC-DA',
                            'TELEGRAF-LISTENER',
                            'TELEGRAF',
                            'PLCTAG',
                            'PLC4X',
                            'MODBUS',
                            'SUNSPEC',
                            'BACNET',
                            'S7',
                            'FTP_SFTP',
                            'IEC61131',
                            'IEC61850',
                            'ICCP',
                          ],
                        ],
                      },
                      { $eq: ['$enabled', true] },
                      {
                        $lt: [
                          '$activeNodeKeepAliveTimeTag',
                          {
                            $subtract: [new Date(), { $multiply: [1000, 15] }],
                          },
                        ],
                      },
                    ],
                  },
                })
                .toArray()

              if (results && results.length > 0)
                for (let i = 0; i < results.length; i++) {
                  Log.log('PROTOCOL INSTANCE NOT RUNNING DETECTED!')
                  let instance = results[i]
                  Log.log(
                    'Driver Name: ' +
                      instance?.protocolDriver +
                      ' Instance Number: ' +
                      instance?.protocolDriverInstanceNumber
                  )
                  // find all connections related to his instance
                  const res = await db
                    .collection(jsConfig.ProtocolConnectionsCollectionName)
                    .find({
                      protocolDriver: instance?.protocolDriver,
                      protocolDriverInstanceNumber:
                        instance?.protocolDriverInstanceNumber,
                    })
                    .toArray()

                  if (res && res.length > 0)
                    for (let i = 0; i < res.length; i++) {
                      let connection = res[i]
                      Log.log(
                        'Data invalidated for connection: ' +
                          connection?.protocolConnectionNumber
                      )
                      await invalidatePoints(
                        db.collection(jsConfig.RealtimeDataCollectionName),
                        {
                          origin: 'supervised',
                          protocolSourceConnectionNumber:
                            connection?.protocolConnectionNumber,
                          substituted: { $ne: true },
                          invalid: false,
                        },
                        invalidations
                      ).catch(invalidateError)
                    }
                }
            }
          }, invalidDetectCycle)

          try {
            changeStream.on('error', (err) => {
              Log.log(
                'Error on ChangeStream! ' +
                  (err?.codeName || err?.code || '') +
                  ' ' +
                  (err?.message || err)
              )
              closeAndReconnect(client)
            })
            changeStream.on('close', () => {
              Log.log('Closed ChangeStream!')
              closeAndReconnect(client)
            })
            changeStream.on('end', () => {
              Log.log('Ended ChangeStream!')
              closeAndReconnect(client)
            })

            // handles a change event; queued: a value of the source data
            // queue (sourcequeue.js) as an update event, not from the stream
            const handleChange = (change, queued = false) => {
              // queued values (and batch lookup events) are counted when read
              if (!queued) Metrics.inc(Counter.ChangesReceived)
              // Node.js has no dispatch queue: the change stream callback runs
              // straight on the event loop, so this stage is always zero here.
              Metrics.stage(Stage.QueueWait).observe(0)
              const procStart = process.hrtime.bigint()
              try {
                if (!queued) resumeToken = changeStream.resumeToken
                if (change.operationType === 'delete') return

                const fullDocument = change.fullDocument

                // // for older versions of mongodb
                // if (
                //   change.operationType === 'replace' &&
                //   !change?.updateDescription?.updatedFields &&
                //   fullDocument.sourceDataUpdate
                // ) {
                //   change['updateDescription'] = {
                //     updatedFields: {
                //       sourceDataUpdate: fullDocument.sourceDataUpdate,
                //     },
                //   }
                // }

                let isSOE = false
                let alarmRange = 0
                let rangeEscalated = false // to a more severe limit level
                let analogRangeChanged = false // ends the active alarms of the point
                let limitAlarmText = '' // text of a new limit alarm

                if (change.operationType === 'insert') {
                  // document inserted
                  Log.log(
                    'INSERT ' +
                      fullDocument._id +
                      ' ' +
                      fullDocument.tag +
                      ' ' +
                      fullDocument.value
                  )

                  Metrics.inc(Counter.Inserts)
                  sqlRtDataQueue.enqueue(
                    "'" +
                      fullDocument.tag.replaceAll("'", "''") +
                      "'," +
                      "'" +
                      new Date().toISOString() +
                      "'," +
                      "to_json('" +
                      JSON.stringify(fullDocument).replaceAll(
                        "'",
                        "''"
                      ) +
                      "'::text)"
                  )
                  return
                }

                if (!Redundancy.ProcessStateIsActive()) {
                  // when inactive, ignore changes
                  Metrics.inc(Counter.IgnoredInactive)
                  return
                }

                if (
                  !(
                    'sourceDataUpdate' in change.updateDescription.updatedFields
                  )
                )
                  // if not a Source Data Update (protocol update), return
                  return

                // the stored document can be behind this processor's own
                // update of the point, still pending or in flight: compare
                // with what is being written
                overlay.apply(fullDocument)

                const sourceDataUpdate =
                  change.updateDescription.updatedFields.sourceDataUpdate

                // value substituted by the operator: the source value waits in
                // sourceDataUpdate until the substitution ends. Late (historical)
                // samples do not touch the current value.
                if (
                  fullDocument.substituted === true &&
                  !sourceDataUpdate?.isHistorical
                ) {
                  Metrics.inc(Counter.NotChanged)
                  return
                }

                // restore when removed by the pipeline to keep the event small
                if (!('sourceDataUpdate' in fullDocument))
                  fullDocument.sourceDataUpdate = sourceDataUpdate

                const sduTimeMs = sourceDataUpdate.timeTag.getTime()
                let delay = new Date().getTime() - sduTimeMs
                Metrics.stage(Stage.SourceToRecv).observeMs(delay)
                latencyAccTotal += delay
                latencyTotalCnt++
                latencyAccMinute += delay
                latencyMinuteCnt++
                if (delay > latencyPeak) latencyPeak = delay

                // consider SOE when digital changes has field timestamp
                // or analog with isEvent true
                if ('timeTagAtSource' in sourceDataUpdate)
                  if (sourceDataUpdate.timeTagAtSource !== null)
                    if (
                      fullDocument.type === 'digital' ||
                      (fullDocument.type === 'analog' &&
                        fullDocument.isEvent)
                    ) {
                      if (
                        sourceDataUpdate.timeTagAtSource.getFullYear() > 1899 &&
                        // a range check hands back an update already processed
                        !(
                          sourceDataUpdate.rangeCheck &&
                          fullDocument.timeTagAtSource?.getTime() ===
                            sourceDataUpdate.timeTagAtSource.getTime()
                        )
                      ) {
                        isSOE = true
                      }
                    }

                // check quality bits set by the protocol driver
                let invalid = false,
                  transient = false,
                  overflow = false,
                  nottopical = false,
                  carry = false,
                  substituted = false,
                  blocked = false
                if (typeof sourceDataUpdate.invalidAtSource === 'boolean') {
                  invalid = sourceDataUpdate.invalidAtSource
                }
                if (typeof sourceDataUpdate.notTopicalAtSource === 'boolean') {
                  invalid = invalid || sourceDataUpdate.notTopicalAtSource
                  nottopical = sourceDataUpdate.notTopicalAtSource
                }
                if (typeof sourceDataUpdate.overflowAtSource === 'boolean') {
                  invalid = invalid || sourceDataUpdate.overflowAtSource
                  overflow = sourceDataUpdate.overflowAtSource
                }
                if (typeof sourceDataUpdate.transientAtSource === 'boolean') {
                  invalid = invalid || sourceDataUpdate.transientAtSource
                  transient = sourceDataUpdate.transientAtSource
                }
                if (typeof sourceDataUpdate.carryAtSource === 'boolean') {
                  carry = sourceDataUpdate.carryAtSource
                }
                if (typeof sourceDataUpdate.substitutedAtSource === 'boolean') {
                  substituted = sourceDataUpdate.substitutedAtSource
                }
                if (typeof sourceDataUpdate.blockedAtSource === 'boolean') {
                  blocked = sourceDataUpdate.blockedAtSource
                }

                let value = sourceDataUpdate.valueAtSource
                let valueString = sourceDataUpdate?.valueStringAtSource || ''
                let valueJson = sourceDataUpdate?.valueJsonAtSource || ''
                if (typeof valueJson !== 'string') valueJson = ''
                let alarmed = fullDocument.alarmed

                // avoid undefined, null or NaN values
                const valueUsable = !(
                  value === null ||
                  value === undefined ||
                  isNaN(value)
                )
                if (!valueUsable) {
                  value = 0.0
                  invalid = true
                }
                const srcQuality = sourceQuality(
                  fullDocument,
                  sourceDataUpdate,
                  valueUsable
                )

                // Qualifier to be shown in valueString
                let txtQualif = ''
                txtQualif = txtQualif + (invalid ? '[IV]' : '')
                txtQualif = txtQualif + (transient ? '[TR]' : '')
                txtQualif = txtQualif + (overflow ? '[OV]' : '')
                txtQualif = txtQualif + (nottopical ? '[NT]' : '')
                txtQualif = txtQualif + (carry ? '[CR]' : '')
                txtQualif = txtQualif + (substituted ? '[SB]' : '')
                txtQualif = txtQualif + (blocked ? '[BK]' : '')

                if (fullDocument.type === 'digital') {
                  // test for double point status
                  if ('asduAtSource' in sourceDataUpdate) {
                    if (sourceDataUpdate.asduAtSource.indexOf('M_DP_') === 0) {
                      if (value === 0 || value === 3) {
                        transient = true
                        invalid = true
                        if (txtQualif.indexOf('[IV]') < 0)
                          txtQualif = txtQualif + '[IV]'
                        if (txtQualif.indexOf('[TR]') < 0)
                          txtQualif = txtQualif + '[TR]'
                        if (txtQualif !== '') txtQualif = ' ' + txtQualif
                      }
                      value = (value & 0x01) == 0 ? 1 : 0
                    }
                  }

                  // process inversions (kconv1=-1)
                  if (fullDocument.kconv1 === -1)
                    value = value === 0 ? 1 : 0
                  // the OFF state of a protection-like event is not an alarm
                  if (
                    value != fullDocument.value &&
                    !fullDocument.alarmDisabled &&
                    !(fullDocument.isEvent && value === 0)
                  )
                    alarmed = true
                  if (value)
                    valueString =
                      fullDocument.stateTextTrue +
                      (fullDocument.unit != ''
                        ? ' ' + fullDocument.unit
                        : '') +
                      txtQualif
                  else
                    valueString =
                      fullDocument.stateTextFalse +
                      (fullDocument.unit != ''
                        ? ' ' + fullDocument.unit
                        : '') +
                      txtQualif
                } else if (fullDocument.type === 'analog') {
                  if (txtQualif != '') txtQualif = ' ' + txtQualif

                  // apply conversion factors
                  value =
                    sourceDataUpdate.valueAtSource * fullDocument.kconv1 +
                    fullDocument.kconv2

                  if ('zeroDeadband' in fullDocument)
                    if (
                      fullDocument.zeroDeadband !== 0 &&
                      Math.abs(value) < fullDocument.zeroDeadband
                    )
                      value = 0.0

                  valueString =
                    '' +
                    parseFloat(value.toFixed(4)) +
                    ' ' +
                    fullDocument.unit +
                    txtQualif

                  if ('asduAtSource' in sourceDataUpdate)
                    if (sourceDataUpdate.asduAtSource.indexOf('M_BO_') === 0) {
                      // test for bitstring
                      valueString =
                        value.toString(2) +
                        ' ' +
                        fullDocument.unit +
                        txtQualif
                    }

                  let hysteresis = 0
                  if (fullDocument?.hysteresis)
                    hysteresis = parseFloat(fullDocument.hysteresis)

                  // check for limits (all the configured levels, see limits.js)
                  if (
                    Limits.hasLimits(fullDocument) &&
                    !fullDocument.alarmDisabled
                  ) {
                    const r = Limits.alarmRangeOf(
                      fullDocument,
                      value,
                      hysteresis,
                      fullDocument?.alarmRange
                    )
                    alarmRange = r.range
                    rangeEscalated = r.escalated
                    if (r.normal) alarmed = false

                    // create a SOE entry for the limits alarm/normalization when analog alarm condition changes
                    if (!fullDocument.alarmDisabled)
                      if (Limits.rangeChanged(fullDocument?.alarmRange, alarmRange)) {
                        if (alarmRange != 0) alarmed = true
                        const eventDate = new Date()
                        const eventText =
                          parseFloat(value.toFixed(3)) +
                          ' ' +
                          fullDocument.unit +
                          (Math.abs(value) >
                          Math.abs(fullDocument?.value)
                            ? ' ⤉'
                            : Math.abs(value) <
                              Math.abs(fullDocument?.value)
                            ? ' ⤈'
                            : '') +
                          (alarmed ? ' 🚩' : ' 🆗') +
                          (alarmRange !== 0
                            ? ' ' + Limits.rangeLabel(alarmRange)
                            : '')
                        analogRangeChanged = true
                        limitAlarmText = eventText
                        soeWriter.add({
                              tag: fullDocument.tag,
                              pointKey: fullDocument._id,
                              group1: fullDocument.group1,
                              description: fullDocument.description,
                              eventText: eventText,
                              invalid: false,
                              priority: fullDocument.priority,
                              timeTag: eventDate,
                              timeTagAtSource: eventDate,
                              timeTagAtSourceOk: true,
                              ack: alarmed ? 0 : 1, // enter as acknowledged when normalized
                            })
                      }
                  }

                  // alarms disabled: the limit alarms of the point end
                  if (fullDocument.alarmDisabled && fullDocument?.alarmRange)
                    analogRangeChanged = true

                  // analog tags can produce SOE events when marked as isEvent and valid value change, or having source timestamp
                  if (!fullDocument.alarmDisabled)
                    if (
                      (fullDocument?.isEvent === true &&
                        !invalid &&
                        value !== fullDocument?.value) ||
                      isSOE
                    ) {
                      const eventText =
                        parseFloat(value.toFixed(3)) +
                        ' ' +
                        fullDocument.unit +
                        (Math.abs(value) > Math.abs(fullDocument?.value)
                          ? ' ↑'
                          : Math.abs(value) <
                            Math.abs(fullDocument?.value)
                          ? ' ↓'
                          : '')
                      soeWriter.add({
                            tag: fullDocument.tag,
                            pointKey: fullDocument._id,
                            group1: fullDocument.group1,
                            description: fullDocument.description,
                            eventText: eventText,
                            invalid: false,
                            priority: fullDocument.priority,
                            timeTag: new Date(),
                            timeTagAtSource: isSOE
                              ? sourceDataUpdate.timeTagAtSource
                              : new Date(),
                            timeTagAtSourceOk: isSOE
                              ? sourceDataUpdate.timeTagAtSourceOk
                              : false,
                            ack: 1, // enter as acknowledged as it is not an alarm
                          })
                    }
                }

                // protection-like event in state OFF
                const isEventOff =
                  fullDocument.type === 'digital' &&
                  !!fullDocument.isEvent &&
                  value === 0

                let alarmTime = null
                // if changed to alarmed state, or digital change or soe, register new alarm tag
                if (!fullDocument.alarmDisabled && alarmed && !isEventOff) {
                  if (
                    !fullDocument.alarmed ||
                    (fullDocument.type === 'digital' &&
                      value !== fullDocument.value) ||
                    (fullDocument.type === 'digital' && isSOE) ||
                    rangeEscalated
                  ) {
                    alarmTime = new Date()
                  }
                }

                // update only realtimeData if changed or for SOE, must not be historical backfill
                if (
                  (isSOE ||
                    sourceDataUpdate?.rangeCheck ||
                    value !== fullDocument.value && !(!isSOE && fullDocument.type === 'digital' && fullDocument.isEvent === true) ||
                    (fullDocument.type === 'string' && valueString !== fullDocument.valueString) ||
                    // qualifiers of a digital (e.g. [TR]) show only in valueString; the OFF
                    // state of isEvent points is never written, so it would always differ
                    (fullDocument.type === 'digital' && !fullDocument.isEvent && valueString !== fullDocument.valueString) ||
                    (fullDocument.type === 'json' && valueJson !== fullDocument.valueJson) ||
                    sourceDataUpdate?.timeTagAtSource &&
                      (fullDocument?.timeTagAtSource?.getTime() !== sourceDataUpdate.timeTagAtSource.getTime()) ||
                    fullDocument.timeTag === null ||
                    invalid !== fullDocument.invalid ||
                    (!isEventOff &&
                      sourceQualityChanged(fullDocument, srcQuality))) &&
                  !sourceDataUpdate?.isHistorical
                ) {
                  let dt = new Date()

                  if (!fullDocument.alarmDisabled) {
                    if (
                      (alarmed &&
                        isSOE &&
                        fullDocument?.isEvent === true &&
                        fullDocument.type === 'digital' &&
                        value != 0) ||
                      (alarmed &&
                        fullDocument?.isEvent === false &&
                        fullDocument.type === 'digital') ||
                      (alarmed && fullDocument?.alarmed === false) ||
                      (alarmed && rangeEscalated)
                    ) {
                      // a new alarm, then update beep var
                      Log.log('NEW BEEP, tag: ' + fullDocument.tag)
                      if (fullDocument.priority === 0)
                        // signal an important beep (for alarm of priority 0)
                        queueRtUpdate({
                          _id: beepPointKey,
                          beepType: new Double(2), // this is an important beep
                          value: new Double(1),
                          valueString: 'Beep Active',
                          timeTag: dt,
                          $addToSet: {
                            beepGroup1List: fullDocument.group1,
                          },
                        }, sduTimeMs)
                      else if (
                        fullDocument.priority <= LowestPriorityThatBeeps
                      )
                        queueRtUpdate({
                          _id: beepPointKey,
                          value: new Double(1),
                          valueString: 'Beep Active',
                          timeTag: dt,
                          $addToSet: {
                            beepGroup1List: fullDocument.group1,
                          },
                        }, sduTimeMs)
                    }
                    if (fullDocument.type === 'digital') {
                      digitalUpdatesCount++
                      queueRtUpdate({
                        _id: cntUpdatesPointKey,
                        value: new Double(digitalUpdatesCount),
                        valueString: '' + digitalUpdatesCount + ' Updates',
                        timeTag: dt,
                      }, sduTimeMs)
                    }
                  }

                  // alarm list (alarmsData): end the earlier alarms of the point
                  // when its condition changed, register the new alarm
                  {
                    let deactivate = false
                    let alarmDoc = null
                    const almTimes = {
                      timeTag: dt,
                      timeTagAtSource: sourceDataUpdate?.timeTagAtSource ?? null,
                      timeTagAtSourceOk: sourceDataUpdate?.timeTagAtSourceOk ?? null,
                    }
                    if (fullDocument.type === 'analog') {
                      deactivate = analogRangeChanged
                      if (
                        analogRangeChanged &&
                        alarmRange !== 0 &&
                        !fullDocument.alarmDisabled
                      )
                        alarmDoc = AlarmList.alarmDocument(fullDocument, {
                          value,
                          valueString,
                          alarmText: limitAlarmText,
                          alarmRange,
                          active: true,
                          ...almTimes,
                        })
                    } else if (
                      fullDocument.type === 'digital' &&
                      !(fullDocument.isEvent && value === 0)
                    ) {
                      deactivate =
                        value !== fullDocument.value || alarmTime !== null
                      if (alarmTime !== null && !fullDocument.alarmDisabled)
                        alarmDoc = AlarmList.alarmDocument(fullDocument, {
                          value,
                          valueString,
                          alarmText: AlarmList.digitalAlarmText(
                            fullDocument,
                            value,
                            valueString
                          ),
                          active: AlarmList.digitalAlarmActive(
                            fullDocument.alarmState,
                            value
                          ),
                          ...almTimes,
                        })
                    }
                    alarmWriter.write(fullDocument._id, deactivate, alarmDoc, dt)
                  }

                  // historianPeriod<0 or update is not for historical record, excludes from historian
                  let insertIntoHistorian = true
                  if ('historianPeriod' in fullDocument) {
                    if (
                      fullDocument.historianPeriod < 0 ||
                      sourceDataUpdate?.isNotForHistorical
                    ) {
                      insertIntoHistorian = false
                    } else {
                      // historianPeriod >= 0, will test dead band for analogs
                      if (
                        fullDocument?.type === 'analog' &&
                        'historianDeadBand' in fullDocument
                      ) {
                        if (
                          'historianLastValue' in fullDocument &&
                          fullDocument.historianLastValue !== null &&
                          fullDocument.historianDeadBand > 0
                        ) {
                          // test for variation less than absolute dead band
                          if (
                            Math.abs(
                              value - fullDocument.historianLastValue
                            ) < Math.abs(fullDocument.historianDeadBand)
                          ) {
                            insertIntoHistorian = false
                          }
                        }
                      }
                    }
                  }

                  let update = {
                    _id: fullDocument._id,
                    value: new Double(value),
                    valueString: valueString,
                    valueJson: valueJson,
                    ...(fullDocument?.type === 'analog' &&
                    insertIntoHistorian
                      ? { historianLastValue: new Double(value) }
                      : {}),
                    timeTag: dt,
                    overflow: overflow,
                    invalid: invalid,
                    transient: transient,
                    frozen: false,
                    timeTagAtSource: null,
                    timeTagAtSourceOk: null,
                    updatesCnt: new Double(fullDocument.updatesCnt + 1),
                    alarmRange: new Double(alarmRange),
                    alarmed:
                      fullDocument?.alarmDisabled === true
                        ? false
                        : alarmed,
                    ...sourceQualityFields(
                      fullDocument,
                      srcQuality,
                      (v) => new Double(v)
                    ),
                  }
                  if (alarmTime !== null) update.timeTagAlarm = alarmTime

                  // update source time when available
                  if (
                    'timeTagAtSource' in sourceDataUpdate &&
                    sourceDataUpdate.timeTagAtSource !== null
                  ) {
                    update.timeTagAtSource = sourceDataUpdate.timeTagAtSource
                    update.timeTagAtSourceOk =
                      sourceDataUpdate.timeTagAtSourceOk
                  }

                  // do not update protection-like events for state OFF (keeps the last trip visible),
                  // except when it brings the point back from invalid (e.g. after a link loss)
                  if (
                    !isEventOff ||
                    (fullDocument.invalid === true && !invalid)
                  ) {
                    let rtUpdate = update
                    if (isEventOff && fullDocument.alarmed && fullDocument.value) {
                      // unacknowledged trip: the point becomes valid, but stays ON
                      // with the source time of the trip
                      rtUpdate = {
                        ...update,
                        value: new Double(fullDocument.value),
                        valueString:
                          fullDocument.stateTextTrue +
                          (fullDocument.unit != ''
                            ? ' ' + fullDocument.unit
                            : ''),
                      }
                      delete rtUpdate.timeTagAtSource
                      delete rtUpdate.timeTagAtSourceOk
                      delete rtUpdate.doublePointState
                    }
                    // the next value of the point may read its document
                    // before this update is written
                    overlay.record(rtUpdate._id, dt, rtUpdate)
                    if (
                      fullDocument.type === 'digital' &&
                      (value !== fullDocument.value ||
                        valueString !== fullDocument.valueString ||
                        invalid !== fullDocument.invalid ||
                        sourceQualityChanged(fullDocument, srcQuality))
                    )
                      rtUpdate = { ...rtUpdate, [SEPARATE]: true }
                    queueRtUpdate(rtUpdate, sduTimeMs)

                    Log.log(
                      'UPD ' +
                        fullDocument._id +
                        ' ' +
                        fullDocument.tag +
                        ' ' +
                        value +
                        ' DELAY ' +
                        (new Date().getTime() -
                          sourceDataUpdate.timeTag.getTime()) +
                        'ms',
                      Log.levelDetailed
                    )
                  }

                  // build sql values list for queued insert into historian
                  // Fields: tag, time_tag, value, value_json, time_tag_at_source, flags
                  if (insertIntoHistorian) {
                    // queue data change for postgresql historian
                    let b7 = invalid ? '1' : '0', // value invalid
                      b6 =
                        update.timeTagAtSourceOk !== null
                          ? update.timeTagAtSourceOk
                            ? '0'
                            : '1'
                          : '1', // time tag at source invalid
                      b5 = fullDocument.type === 'analog' ? '1' : '0', // analog
                      b4 =
                        sourceDataUpdate.causeOfTransmissionAtSource === '20'
                          ? '1'
                          : '0', // integrity?
                      b3 = '0', // reserved
                      b2 = '0', // reserved
                      b1 = '0', // reserved
                      b0 = '0' // reserved
                    let vj =
                      valueJson === ''
                        ? '""'
                        : valueJson.trim().replaceAll("'", "''")
                    let trimS = ''
                    if (vj.length > 0) {
                      if (vj.charAt(0) === '{' || vj.charAt(0) === '[')
                        trimS = '"'
                      else if (isNaN(vj) && vj.charAt(0) !== '"')
                        vj = '"' + vj + '"'
                    }
                    const vs =
                      valueString === ''
                        ? ''
                        : valueString.replaceAll("'", "''")
                    Metrics.inc(Counter.HistQueued)
                    sqlHistQueue.enqueue({
                      sql:
                        "'" +
                        fullDocument.tag.replaceAll("'", "''") +
                        "'," +
                        "'" +
                        sourceDataUpdate.timeTag.toISOString() +
                        "'," +
                        value +
                        `,('{"v":'||trim('${trimS}' FROM to_json('${vj}'::text)::jsonb #>> '{}')||',"s":'||to_json('${vs}'::text)||'}'::text)::jsonb,` +
                        (update.timeTagAtSource !== null
                          ? "'" +
                            sourceDataUpdate.timeTagAtSource.toISOString() +
                            "'"
                          : 'null') +
                        ',' +
                        "B'" +
                        b7 +
                        b6 +
                        b5 +
                        b4 +
                        b3 +
                        b2 +
                        b1 +
                        b0 +
                        "'",
                      obj: {
                        tag: fullDocument.tag,
                        timeTag: sourceDataUpdate.timeTag,
                        value:
                          fullDocument.type === 'string'
                            ? valueString
                            : fullDocument.type === 'json'
                            ? valueJson
                            : value,
                        // the state text of that moment, with its qualifiers
                        ...(fullDocument.type === 'digital'
                          ? { valueString: valueString }
                          : {}),
                        invalid: invalid,
                        ...(update.timeTagAtSource !== null
                          ? { timeTagAtSource: update.timeTagAtSource }
                          : {}),
                        ...(update.timeTagAtSourceOk !== null
                          ? { timeTagAtSourceOk: update.timeTagAtSourceOk }
                          : {}),
                        ...(sourceDataUpdate?.causeOfTransmissionAtSource
                          ? {
                              cot: sourceDataUpdate.causeOfTransmissionAtSource,
                            }
                          : {}),
                      },
                    })
                  }

                  // update fullDocument with new data just to stringify it and queue update for postgresql update
                  fullDocument.value = value
                  fullDocument.valueString = valueString
                  fullDocument.valueJson = valueJson
                  fullDocument.timeTag = dt
                  fullDocument.overflow = overflow
                  fullDocument.invalid = invalid
                  fullDocument.transient = transient
                  fullDocument.updatesCnt =
                    fullDocument.updatesCnt + 1
                  fullDocument.alarmed = alarmed
                  let queueStr =
                    "'" +
                    fullDocument.tag.replaceAll("'", "''") +
                    "'," +
                    "'" +
                    new Date().toISOString() +
                    "'," +
                    "'" +
                    JSON.stringify(fullDocument).replaceAll("'", "''") +
                    "'"
                  sqlRtDataQueue.enqueue(queueStr)
                } else {
                  Metrics.inc(Counter.NotChanged)
                  Log.log(
                    'Not changed ' +
                      fullDocument.tag +
                      ' DELAY ' +
                      (new Date().getTime() -
                        sourceDataUpdate.timeTag.getTime()) +
                      'ms',
                    Log.levelDetailed
                  )
                }

                // prepare update to soeData collection, do not put into SOE when alarm disabled or update is not for historical record
                if (
                  isSOE &&
                  fullDocument.type !== 'analog' &&
                  !fullDocument.alarmDisabled &&
                  !sourceDataUpdate?.isNotForHistorical
                )
                  if (!(value === 0 && fullDocument.isEvent)) {
                    let eventText = fullDocument.eventTextFalse
                    if (value !== 0) {
                      eventText = fullDocument.eventTextTrue
                    }

                    soeWriter.add({
                          tag: fullDocument.tag,
                          pointKey: fullDocument._id,
                          group1: fullDocument.group1,
                          description: fullDocument.description,
                          eventText: eventText,
                          invalid: invalid,
                          priority: fullDocument.priority,
                          timeTag: new Date(),
                          timeTagAtSource: sourceDataUpdate.timeTagAtSource,
                          timeTagAtSourceOk: sourceDataUpdate.timeTagAtSourceOk,
                          ack: 0,
                        })
                    Log.log(
                      'SOE ' +
                        fullDocument._id +
                        ' ' +
                        fullDocument.tag +
                        ' ' +
                        sourceDataUpdate.valueAtSource +
                        ' ' +
                        sourceDataUpdate.timeTagAtSource,
                      Log.levelDetailed
                    )
                  }
              } catch (e) {
                Metrics.inc(Counter.Errors)
                Log.log(e)
              } finally {
                Metrics.stage(Stage.Processing).observeSince(procStart)
                Metrics.inc(Counter.ChangesProcessed)
              }
            }
            // start listen to changes
            readChanges(client, changeStream, handleChange)
            queueHandler = handleChange
          } catch (e) {
            if (resumeToken !== null && resumeToken === prevResumeToken) {
              // if resumeToken is the same, it means the error is not recoverable, so cancel the resumeToken
              prevResumeToken = null
              resumeToken = null
            }
            prevResumeToken = resumeToken
            if (clientMongo) clientMongo.close()
            clientMongo = null
            Log.log('Error on ChangeStream!!')
            Log.log(e)
          }
        })
        .catch(function (err) {
          if (clientMongo) clientMongo.close()
          clientMongo = null
          Log.log(err)
        })

    // wait 5 seconds, or less when the change stream is lost and must be reopened
    await new Promise((resolve) => {
      wakeMainLoop = resolve
      setTimeout(resolve, 5000)
    })
    wakeMainLoop = null

    // detect connection problems, if error will null the client to later reconnect
    if (clientMongo === undefined) {
      Log.log('Disconnected Mongodb!')
      clientMongo = null
    }
    if (clientMongo)
      if (!(await checkConnectedMongo(clientMongo))) {
        // not anymore connected, will retry
        Log.log('Disconnected Mongodb!')
        if (clientMongo) clientMongo.close()
        clientMongo = null
      }
  }
})()

// test mongoDB connectivity
async function checkConnectedMongo(client) {
  if (!client) {
    return false
  }
  const CheckMongoConnectionTimeout = 10000
  let tr = setTimeout(() => {
    Log.log('Mongo ping timeout error!')
    MongoStatus.HintMongoIsConnected = false
  }, CheckMongoConnectionTimeout)

  let res = null
  try {
    res = await client.db('admin').command({ ping: 1 })
  } catch (e) {
    Log.log('Error on mongodb connection!')
    return false
  } finally {
    clearTimeout(tr)
  }
  if ('ok' in res && res.ok) {
    MongoStatus.HintMongoIsConnected = true
    return true
  } else {
    if (!!client && !!client.topology && client.topology.isConnected())
      return true
    MongoStatus.HintMongoIsConnected = false
    return false
  }
}

async function createSpecialTags(collection) {
  // insert special tags when not found
  let results = await collection.find({ _id: beepPointKey }).toArray()
  if (results && results.length == 0) {
    collection
      .insertOne({
        _id: new Double(beepPointKey),
        alarmRange: new Double(0.0),
        alarmDisabled: true,
        alarmState: new Double(1.0),
        alarmed: false,
        annotation: '',
        commandBlocked: false,
        commandOfSupervised: new Double(0.0),
        description: '_System~Status~Alarm Beep',
        eventTextFalse: 'Beep Deactivated',
        eventTextTrue: 'Beep Activated',
        formula: null,
        frozen: false,
        frozenDetectTimeout: new Double(300.0),
        group1: '_System',
        group2: 'Status',
        group3: '',
        hiLimit: null,
        hihiLimit: null,
        hihihiLimit: null,
        historianDeadBand: new Double(0.0),
        historianPeriod: new Double(0.0),
        hysteresis: new Double(0.0),
        invalid: true,
        invalidDetectTimeout: new Double(0.0),
        isEvent: false,
        kconv1: new Double(1.0),
        kconv2: new Double(0.0),
        loLimit: null,
        location: null,
        loloLimit: null,
        lololoLimit: null,
        notes: '',
        origin: 'system',
        overflow: false,
        parcels: null,
        priority: new Double(3.0),
        protocolSourceASDU: new Double(0.0),
        protocolSourceCommandDuration: null,
        protocolSourceCommandUseSBO: null,
        protocolSourceCommonAddress: new Double(0.0),
        protocolSourceConnectionNumber: new Double(0.0),
        protocolSourceObjectAddress: new Double(0.0),
        sourceDataUpdate: null,
        stateTextFalse: 'No Beep',
        stateTextTrue: 'Active Beep',
        substituted: false,
        supervisedOfCommand: new Double(0.0),
        tag: '_System.Status.AlarmBeep',
        timeTag: new Date('2000-01-01T00:00:00.000Z'),
        transient: false,
        type: 'analog',
        ungroupedDescription: 'Alarm Beep',
        unit: 'Enum',
        updatesCnt: new Double(0.0),
        value: new Double(0.0),
        valueDefault: new Double(0.0),
        valueString: 'No Beep',
        timeTagAtSource: null,
        timeTagAtSourceOk: null,
        beepType: new Double(0.0),
        beepGroup1List: [],
      })
      .catch(function (err) {
        Log.log('Error on Mongodb query!', err)
      })
  } else {
    await collection.updateOne(
      { _id: beepPointKey, beepGroup1List: { $exists: false } },
      { $set: { beepGroup1List: [] } }
    )
  }
  results = await collection.find({ _id: cntUpdatesPointKey }).toArray()
  if (results && results.length == 0) {
    collection
      .insertOne({
        _id: new Double(cntUpdatesPointKey),
        alarmRange: new Double(0),
        alarmDisabled: true,
        alarmState: new Double(1.0),
        alarmed: false,
        annotation: '',
        commandBlocked: false,
        commandOfSupervised: new Double(0.0),
        description: '_System~Status~Digital Updates Count',
        eventTextFalse: '',
        eventTextTrue: '',
        formula: null,
        frozen: false,
        frozenDetectTimeout: new Double(300.0),
        group1: '_System',
        group2: 'Status',
        group3: '',
        hiLimit: null,
        hihiLimit: null,
        hihihiLimit: null,
        historianDeadBand: new Double(0.0),
        historianPeriod: new Double(0.0),
        hysteresis: new Double(0.0),
        invalid: true,
        invalidDetectTimeout: new Double(0.0),
        isEvent: false,
        kconv1: new Double(1.0),
        kconv2: new Double(0.0),
        loLimit: null,
        location: null,
        loloLimit: null,
        lololoLimit: null,
        notes: '',
        origin: 'system',
        overflow: false,
        parcels: null,
        priority: new Double(3.0),
        protocolSourceASDU: new Double(0.0),
        protocolSourceCommandDuration: null,
        protocolSourceCommandUseSBO: null,
        protocolSourceCommonAddress: new Double(0.0),
        protocolSourceConnectionNumber: new Double(0.0),
        protocolSourceObjectAddress: new Double(0.0),
        sourceDataUpdate: null,
        stateTextFalse: '',
        stateTextTrue: '',
        substituted: false,
        supervisedOfCommand: new Double(0.0),
        tag: '_System.Status.DigitalUpdatesCnt',
        timeTag: new Date('2000-01-01T00:00:00.000Z'),
        transient: false,
        type: 'analog',
        ungroupedDescription: 'Digital Updates Count',
        unit: 'Updates',
        updatesCnt: new Double(0.0),
        value: new Double(0.0),
        valueDefault: new Double(0.0),
        valueString: '0 Updates',
        timeTagAtSource: null,
        timeTagAtSourceOk: null,
      })
      .catch(function (err) {
        Log.log('Error on Mongodb query!', err)
      })
  }
}
