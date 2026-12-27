# Change Stream Data Processor (Go)

Go implementation of [`src/cs_data_processor`](../cs_data_processor) (Node.js).

This process watches the MongoDB change stream on `realtimeData` for raw
protocol updates (`sourceDataUpdate`), converts them into analog/status
values, and writes the results to realtime data, the SOE log, the alarm list
(`alarmsData`) and the historians (MongoDB `hist` plus SQL files for PostgreSQL).
Once a day it also **deletes** old `soeData`, `alarmsData` and `secEvents`
documents and sets the `hist` expiry (see Data retention below).

It is a **drop-in replacement**: same process name (`CS_DATA_PROCESSOR`), same
command line (`instance loglevel [configFile]`), same environment variable
prefix (`JS_CSDATAPROC_`), same collections, same document shapes and the same
generated SQL files. Only one of the two implementations may run for a given
instance number at a time — they would both process the same change stream and
fight over the same `processInstances` entry.

## Why a second implementation

The Node.js version drains its FIFO queues on fixed `setTimeout` cycles
(150 ms for `realtimeData`, 333 ms for the historian), so every update waits
on average half a cycle before it is even sent to MongoDB. That fixed cost
dominates the end-to-end latency of the pipeline.

Here the queues are replaced by channels and goroutines:

```
   change stream cursor          (1 goroutine: read, copy, hand off)
            |
            v
      changeCh (buffered)
            |
      dispatcher               (hashes the point _id)
       /    |    \
    worker worker worker ...   (parallel conversion, per-point order kept)
       \    |    /
   rtCh   histCh   sqlRtCh   soeCh
      |      |        |        |
   rt writer |   hist + SQL writer   soe writer
             (batch on size OR linger, whichever comes first)
```

What that buys, measured (see *Measuring and comparing latency* below):

- **Adaptive batching instead of a fixed poll.** A writer blocks on its
  channel and only starts a linger timer when the first item of a batch
  arrives. A lone update leaves after the linger (20 ms by default, tunable
  down to 0); a burst is flushed as soon as it fills the batch. The Node.js
  `writeLinger` p50 of 76 ms becomes 20 ms, or 1.9 ms with linger 0.
- **Lazy BSON decoding.** Change events are never unmarshalled into a full
  object graph; only the fields the conversion needs are looked up in the raw
  BSON (`rawdoc.go`). Node.js builds a complete JS object for every event,
  including the whole document fetched by `updateLookup`.
- **Parallel conversion with ordering preserved.** Events are sharded across
  workers by a hash of the point `_id`, so two updates of the same point are
  never reordered while different points proceed in parallel.
- **Back pressure instead of loss.** The read loop only copies the event and
  hands it off. When the change channel is full it waits for room, and the
  resume token only advances past events already handed over, so no change
  event is dropped: a lost event could hide an alarm. A full alarm list
  queue stalls the workers, which then stall the reader the same way.
- **Batched SOE inserts.** Node.js issues one `insertOne` per SOE entry; here
  they are grouped into one `insertMany`, which is why the Go `soeWrite`
  count is the number of batches rather than the number of entries.

## Behaviour parity

Everything the Node.js version does is reproduced: the change stream pipeline
and its `DIVIDE_EXP` sharding, redundancy arbitration, the frozen-analog and
invalid-point timers, the stopped-driver detection that invalidates whole
connections (in MongoDB and in the PostgreSQL `realtime_data` table), the two reserved system points, the beep and digital-update
counters, alarm limits with hysteresis, the alarm list, data retention, SOE
generation, historian dead band, and both PostgreSQL SQL file formats.

The JavaScript semantics the original depends on are reproduced explicitly in
`jsutil.go`: `Number::toString`, `parseFloat(v.toFixed(n))`,
`Number.toString(2)` for bitstrings, `isNaN(string)` coercion, and a
`JSON.stringify` over BSON that preserves the document's field order (the
`realtime_data.json_data` blob must match byte for byte).

Verified against the Node.js implementation on a single-node replica set: with
a race-free load, the resulting `realtimeData`, `soeData` and `hist`
collections are identical, and the generated `pg_hist_*.sql` /
`pg_rtdata_*.sql` rows are identical after normalising timestamps.

Both write SQL files to a temporary name and rename them into place, so
`src/process_pg_sql` never picks up a half-written file.

One deliberate difference: a `sourceDataUpdate` without a `timeTag` is
processed instead of throwing and being dropped (the Node.js version raises a
`TypeError` on `timeTag.getTime()` and swallows the whole event).

The alarm list and the retention job are implemented in both as well (`alarmlist.go`/`alarmlist.js`,
`retention.go`/`retention.js`) with the same field order and BSON types:

- **Alarm list** (`alarmlist.go`, `limits.go`). Each alarm occurrence is one `alarmsData` document:
  the point's earlier active alarms are deactivated, then the new one is inserted, in order, through a
  single `alarmWriter` goroutine. A full alarm queue pauses the change readers instead of dropping
  alarms, and a failed write is retried with the same batch until it succeeds (backoff 100 ms to
  5 s). Each new alarm gets its `_id` before the first attempt and is written as an upsert with
  `$setOnInsert`, so a retry after a lost reply neither duplicates it, ends it, nor overwrites its
  acknowledgement. A batch holds at most one change per point. `limits.go` computes `alarmRange` (-3..3 levels, with hysteresis and
  escalation). The contract is in [docs/schema.md](../../docs/schema.md).
- **Data retention** (`retention.go`). Instance 1, while active, once a day deletes `soeData`,
  acknowledged inactive `alarmsData` and `secEvents` older than their retention, and sets the `hist`
  expiry. The days come from the `systemSettings` `{ "key": "global" }` document
  (`soeRetentionDays`, `alarmsRetentionDays`, `secEventsRetentionDays`, `histRetentionDays`; default 60).
  It also creates the `alarmsData` and `secEvents` indexes and the `realtimeData`
  `frozenDetectIndex` (used by the frozen analogs scan), and converts a capped `soeData`
  collection of an upgraded database once.

Communication status tags are implemented in both (`commstatus.go` here,
`commstatus.js` in the Node.js version) with identical tag documents:

- **Communication status tags** (`commstatus.go`). Instance 1, while active,
  keeps `_System.Driver.*`, `_System.Conn.*` and `_System.Comm.*` tags with
  the health of every protocol driver instance and connection (driver alive
  by an unchanged-keep-alive count, link up, tag health, active node), so SVG
  displays and viewers can monitor communications. It polls
  `protocolDriverInstances` / `protocolConnections` every 5 s, counts invalid
  tags per connection every 15 s, and writes through `sourceDataUpdate` so
  the normal conversion adds alarms, SOE and history. Turned off with
  `commStatusTags: false` in the `processInstances` entry. Tag names and
  points are listed in
  [docs/schema.md](../../docs/schema.md#communication-status-tags).

## Building

```bash
go build -ldflags="-s -w" -o cs_data_processor .
```

`build.bat` (Windows) and `build.sh` (Linux/macOS) do the same and place the
binary in the folder. There are no cgo dependencies, so cross-compiling works:

```bash
GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o cs_data_processor-linux-amd64 .
```

## Running

```bash
./cs_data_processor <instance> <logLevel> [configFile]
```

Same arguments as the Node.js version. The config file defaults to
`$JS_CONFIG_FILE`, then `../../conf/json-scada.json`, `../conf/json-scada.json`,
`conf/json-scada.json`, `c:\json-scada\conf\json-scada.json` and
`/json-scada/conf/json-scada.json`, whichever exists first.

### Environment variables

| Variable | Default | Meaning |
| --- | --- | --- |
| `JS_CSDATAPROC_INSTANCE` | `1` | Instance number (overridden by argv[1]) |
| `JS_CSDATAPROC_LOGLEVEL` | `1` | 0 min, 1 normal, 2 detailed, 3 debug (overridden by argv[2]) |
| `JS_CSDATAPROC_DIVIDE_EXP` | – | Extra `$match` stage to shard the change stream between instances (JSON) |
| `JS_CSDATAPROC_READ_FROM_SECONDARY` | `false` | Read preference secondaryPreferred |
| `JS_CSDATAPROC_SQL_FILES_PATH` | probed | Folder where `pg_hist_*.sql` / `pg_rtdata_*.sql` are written |
| **latency tuning** | | |
| `JS_CSDATAPROC_RT_WRITE_LINGER_MS` | `20` | Max time an update waits for batch mates; `0` writes immediately |
| `JS_CSDATAPROC_RT_WRITE_MAX_BATCH` | `2000` | Flush when the batch reaches this size |
| `JS_CSDATAPROC_SOE_WRITE_LINGER_MS` | `20` | Same, for `soeData` |
| `JS_CSDATAPROC_SOE_WRITE_MAX_BATCH` | `500` | Same, for `soeData` |
| `JS_CSDATAPROC_HIST_WRITE_LINGER_MS` | `2000` | Historian / SQL file flush period (`hist` inserts, `pg_hist_*.sql` and `pg_rtdata_*.sql` files). `hist` is a time-series collection with one bucket per tag: a longer period puts several values of a tag in one insert, so its bucket is written once per flush instead of once per value. With 10,000 tags, 250 ms dropped historian samples above ~6.5k values/s; 2 s dropped none at ~10k/s with one historian writer, and at ~13k/s with `HIST_WRITERS=2`. Lower it for fresher historian data at lower rates |
| `JS_CSDATAPROC_HIST_WRITE_MAX_BATCH` | `100000` | Flush the historian early at this size |
| `JS_CSDATAPROC_WORKERS` | `4` | Conversion goroutines |
| `JS_CSDATAPROC_RT_WRITERS` | `1` | `realtimeData` writer goroutines, sharded by point `_id` (per point order kept) |
| `JS_CSDATAPROC_RT_COALESCE` | `true` | latest-value coalescing `realtimeData` writer (see below); `false` selects the bounded FIFO writer, which drops updates when full |
| `JS_CSDATAPROC_HIST_WRITERS` | `1` | Historian writer goroutines; above 1 the `pg_rtdata_*.sql` files get a writer of their own |
| `JS_CSDATAPROC_ACK_WRITES` | `true` | `realtimeData`/`hist`/`soeData` writes acknowledged (w:1); `false` makes them unacknowledged (w:0). Unacknowledged writes of consecutive batches can run on different pooled connections and be applied out of order, leaving a point's older value in `realtimeData` under load; they also have no flow control (at several thousand updates/s pings time out and the process reconnects). Same variable in the Node.js processor |
| `JS_CSDATAPROC_SOURCE_QUEUE` | `false` | EXPERIMENTAL: also consume the append-only `sourceDataQueue` (see below); not with `DIVIDE_EXP` |
| `JS_CSDATAPROC_QUEUE_POLL_MS` | `20` | EXPERIMENTAL: poll period of `sourceDataQueue` |
| `JS_CSDATAPROC_CS_BATCH_LOOKUP` | `false` | EXPERIMENTAL: watch `realtimeData` without `updateLookup`, read the point documents of each cursor batch with one `_id $in` query on a dedicated client (pending updates overlaid as for the source queue); not with `DIVIDE_EXP` |
| `JS_CSDATAPROC_QUEUE_POLL_LAG_MS` | `1000` | EXPERIMENTAL: each poll re-reads this window before the newest time tag seen, for late commits; a value older than the newest time tag already handed over is counted as `queueLate`, one committed later than the whole window is not seen |
| `JS_CSDATAPROC_CHANGE_QUEUE_SIZE` | `65536` | Change event channel capacity |
| `JS_CSDATAPROC_WRITE_QUEUE_SIZE` | `65536` | Writer channel capacity |
| `JS_CSDATAPROC_CS_BATCH_SIZE` | `1000` | Change stream cursor batch size |
| `JS_CSDATAPROC_CS_MAX_AWAIT_MS` | `200` | Change stream `maxAwaitTimeMS` |
| **instrumentation** | | |
| `JS_CSDATAPROC_METRICS_PORT` | `0` (off) | HTTP port for `/metrics` |
| `JS_CSDATAPROC_METRICS_LOG_INTERVAL` | `60` | Seconds between metric log reports, `0` disables |
| `JS_CSDATAPROC_METRICS_FILE` | – | Path to dump the metrics snapshot as JSON on every report |

### Latest-value coalescing

By default each `realtimeData` writer keeps its pending
updates by point instead of in a bounded FIFO queue. An update for a
point that is still waiting to be written is merged into the pending one:
newer `$set` fields replace older ones, fields only the older one set are
kept, and `$addToSet` values accumulate. Nothing is dropped on backpressure,
and memory is bounded by the number of points rather than by the update rate.
Under overload `realtimeData` skips intermediate analog values but always ends
with the latest one; SOE, alarms and the historian still receive every value. A
change of value or quality of a digital point is not merged: each state is
written, in order, so the protocol servers see it (up to 32 pending states per
point; past that they are merged too). A
batch that fails on a connection error is put back and retried. The
`rtCoalesced` counter counts merged updates. The Node.js processor does the
same (`../cs_data_processor/rtcoalesce.js`, same variable). With
`JS_CSDATAPROC_RT_COALESCE=false` the Go writer uses a bounded FIFO queue
(`JS_CSDATAPROC_WRITE_QUEUE_SIZE`) that drops updates when it is full; the
Node.js FIFO queue is unbounded instead and grows under overload.

### Source data queue (EXPERIMENTAL)

With `JS_CSDATAPROC_SOURCE_QUEUE=true` the process also consumes
`sourceDataQueue`, written by drivers in queue mode (so far only
`iec104client` with `JS_IEC104_SOURCE_DATA_QUEUE`) as
`{timeTag, pointKey, sourceDataUpdate}` instead of a `$set` of
`realtimeData.sourceDataUpdate`. The process waits for the collection to
exist (the driver creates it, with a TTL index on `timeTag`) and polls it on
`timeTag` (`QUEUE_POLL_*` above): no oplog to scan, and
lower latency than a change stream of the inserts in the measurements. The
point documents of each poll batch are read with one `_id $in` query
(retried on an error), and each queued value is turned into the event an
update of `realtimeData.sourceDataUpdate` would have produced. The Node.js
processor (`../cs_data_processor/sourcequeue.js`) behaves the same, with the
same variables and metrics. Limits: queued points no longer get
`realtimeData.sourceDataUpdate` updated; one instance only (no `DIVIDE_EXP`);
the poll position lives in memory and starts at the current time.

`RT_WRITE_LINGER_MS=0` gives the lowest possible latency at the cost of one
bulk write per update; the default of 20 ms keeps most of the benefit with a
fraction of the round trips.

## Measuring and comparing latency

Both implementations expose the **same** metrics document, so they can be
compared field by field. Enable the endpoint on each:

```bash
JS_CSDATAPROC_METRICS_PORT=8082 ./cs_data_processor 1 1        # Go
JS_CSDATAPROC_METRICS_PORT=8081 node cs_data_processor.js 1 1  # Node.js
```

Endpoints: `/metrics` (JSON), `/metrics/text` (human readable),
`/metrics/prom` (Prometheus), `/metrics/reset`, `/health`.

The same summary is written to the log every `METRICS_LOG_INTERVAL` seconds,
and a condensed version is published in the `stats` field of the
`processInstances` document on every redundancy keep-alive, so it is visible
without opening a port.

### Stages

| Stage | What it measures |
| --- | --- |
| `sourceToRecv` | Protocol driver's `sourceDataUpdate.timeTag` → event delivered to this process |
| `queueWait` | Delivered → picked up by a worker (always 0 in Node.js, which has no dispatch queue) |
| `processing` | Conversion and the decision of what to write |
| `writeLinger` | Handed to the writer → included in a flushed batch |
| `bulkWrite` | Duration of the `realtimeData` bulk write |
| `endToEnd` | `sourceDataUpdate.timeTag` → `realtimeData` write completed |
| `soeWrite` | Duration of the `soeData` insert |
| `histWrite` | Duration of the historian insert plus the SQL file write |

`endToEnd` is the number to compare: it is measured the same way in both
implementations and covers the whole pipeline. Percentiles come from an
HDR-style logarithmic histogram of microseconds (64 sub-buckets per octave,
worst-case bucket error ~1.6%).

On Windows the monotonic clock behind `time.Now()` ticks at ~0.5 ms, coarser
than several of these stages, so the short in-process stages read the
performance counter directly (`hrtime_windows.go`). Node.js already has
`process.hrtime.bigint()`.

### The comparison tool

```bash
node tools/compare-latency.js http://localhost:8081 http://localhost:8082
node tools/compare-latency.js --reset --wait 120 http://localhost:8081 http://localhost:8082
node tools/compare-latency.js nodejs-snapshot.json go-snapshot.json
```

`--reset` clears both processes' counters, waits, then reports — the usual way
to measure a defined window under an identical load.

### Reference measurement

Windows 11, single-node replica set on the same host, 40 points, 4000 source
updates at ~800 changes/s, both implementations processing the identical load:

| stage (p50 / p99, ms) | Node.js | Go, linger 20 ms | Go, linger 0 |
| --- | --- | --- | --- |
| `sourceToRecv` | 19.1 / 44.8 | 14.5 / 19.8 | 14.9 / 23.7 |
| `processing` | 0.096 / 0.251 | 0.088 / 0.221 | 0.093 / 0.266 |
| `writeLinger` | 76.3 / 152.6 | 19.8 / 20.6 | 1.9 / 4.4 |
| `bulkWrite` | 2.70 / 4.51 | 0.38 / 0.64 | 0.056 / 0.151 |
| **`endToEnd`** | **96.8 / 224.3** | **35.1 / 42.2** | **17.3 / 26.2** |

End to end: **2.8x lower median and 5.3x lower p99** at the default settings,
**5.6x lower median** with the linger disabled. Both implementations kept up
with the offered rate; the win is latency, not throughput.

## Files

| File | Contents |
| --- | --- |
| `main.go` | Startup, change stream connection lifecycle, resume tokens |
| `process.go` | The conversion, port of the change handler; channels and worker pool |
| `writers.go` | Batching writers for realtimeData, historian/SQL files, SOE and the alarm list |
| `alarmlist.go` | Alarm list (`alarmsData`) writes through one ordered writer |
| `limits.go` | Out-of-range alarm levels (`alarmRange`) with hysteresis and escalation |
| `retention.go` | Daily retention of `soeData`, `alarmsData`, `secEvents` and `hist` expiry |
| `appdefs.go` | Default constants (names, timings, batch sizes) |
| `log.go` | Levelled logger setup |
| `mongo.go` | MongoDB client and collection helpers |
| `metrics.go` | Histogram, counters, HTTP endpoint, reporting |
| `hrtime*.go` | High resolution monotonic clock |
| `redundancy.go` | Active/standby arbitration, publishes stats |
| `maintenance.go` | Frozen analogs, invalid points, stopped driver detection |
| `invalidation.go` | Marks points invalid in MongoDB and PostgreSQL |
| `specialtags.go` | The two reserved system points |
| `commstatus.go` | Communication status tags for driver instances and connections |
| `rawdoc.go` | Typed accessors over raw BSON with JavaScript semantics |
| `jsutil.go` | JavaScript compatible number, string and JSON rendering |
| `config.go` | Config file and environment variables |
| `tools/compare-latency.js` | Side by side report of two metrics snapshots |
