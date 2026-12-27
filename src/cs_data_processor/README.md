# {json:scada} cs_data_processor.js

This process is responsible for watching updates on the "sourceDataUpdate" field object from documents on the "realtimeData" collection using a change stream. All data sources like client protocol drivers and the calculation engine are expected to update data to the "sourceDataUpdate" field. This schema keeps protocol drivers as simple as possible and standardize data processing across all sources in just one place.

Upcoming data triggers

- Calculation of linear adjustment factors (a.x+b) or digital inversion.
- Update of the main document "value", "valueString", "timeTag\*", quality flags.
- Verification of digital (transition) and analog (limits violation) alarms, signalling on "alarmed" field.
- Update of the "soeData" collection when there is a source time tag for digital points.
- Alarm list: one "alarmsData" document per alarm occurrence (`alarmlist.js`, `limits.js`).
- Daily data retention (`retention.js`): deletes old "soeData", acknowledged inactive "alarmsData" and "secEvents" documents and sets the "hist" expiry.
- Data forward to PostgreSQL database historian.

This single process handles all upcoming realtime data and can be a bottleneck for the system. It is important to observe the latency and throughput on systems with high volume of upcoming data. Large delays on change stream processing may require a faster server or sharding.

The "timeTag" and "sourceDataUpdate.timeTag" timestamps can be subtracted to find the change stream latency.

Example pipeline to calculate latency (in ms)

    [{
        '$match': {
        'group1': 'a group1 name'
        }
     }, {
        '$set': {
        'diff': {
            '$subtract': [
            '$timeTag', '$sourceDataUpdate.timeTag'
            ]
        }
        }
     }, {
        '$sort': {
        'diff': -1
        }
     }]

Requires Node.js.

## Run

    cd src/cs_data_processor
    npm install
    node cs_data_processor.js [instance number] [log level] [config file]

The optional arguments default to instance `1`, log level `1` and
`../../conf/json-scada.json`; the equivalent environment variables are
`JS_CSDATAPROC_INSTANCE`, `JS_CSDATAPROC_LOGLEVEL` and `JS_CONFIG_FILE`.
Command-line arguments take precedence.

## Process Command Line Arguments And Environment Variables

This driver has the following command line arguments and equivalent environment variables.

- _**1st arg. - Instance Number**_ [Integer] - Instance number to be executed. **Optional argument, default=1**. Env. variable: **JS_CSDATAPROC_INSTANCE**.
- _**2nd arg. - Log. Level**_ [Integer] - Log level (0=minimum,1=basic,2=detailed,3=debug). **Optional argument, default=1**. Env. variable: **JS_CSDATAPROC_LOGLEVEL**.
- _**3rd arg. - Config File Path/Name**_ [String] - Path/name of the JSON-SCADA config file. **Optional argument, default="../../conf/json-scada.json"**. Env. variable: **JS_CONFIG_FILE**.

Env. variable: **JS_CSDATAPROC_DIVIDE_EXP** [String] - A JSON expression to divide change stream processing, will be part of the pipeline for the change stream. E.g: JS_CSDATAPROC_DIVIDE_EXP={ "fullDocument.\_id": { "$mod": [ 2, 1 ] } } or JS_CSDATAPROC_DIVIDE_EXP={"fullDocument.type":"analog"}. Use this to break change stream processing in multiple processes to reduce peak latency. This method can be paired with sharding for best results.
Env. variable: **JS_CSDATAPROC_READ_FROM_SECONDARY** [String] - Use "TRUE" to change the preferred read to a secondary MongoDB server. By default all read operations are directed to the primary server.
Env. variable: **JS_CSDATAPROC_RT_COALESCE** [String] - `realtimeData` writer mode, default `true`. By default an update for a point that is still waiting to be written is merged into it (newer fields replace older ones, `$addToSet` values accumulate), so memory stays bounded by the number of points and `realtimeData` always ends with the latest value; SOE, alarms and the historian still receive every value. A change of value or quality of a digital point is not merged: each state is written, in order, so the protocol servers see it (up to 32 pending states per point; past that they are merged too). A batch that fails on a connection error is merged back and retried. The `rtCoalesced` counter counts merged updates. Use "false" for the previous unbounded FIFO queue, which writes every intermediate update and grows under overload.
Env. variable: **JS_CSDATAPROC_ACK_WRITES** [String] - Write concern of the `realtimeData`, `hist` and `soeData` writes, default `true` (acknowledged, w:1). Use "false" for unacknowledged writes (w:0, the previous behaviour): under load, unacknowledged writes of consecutive batches can run on different pooled connections and be applied out of order, leaving a point's older value in `realtimeData`. `soeData` events are inserted in batches (20 ms linger, up to 500 per insert), as in the Go processor.
Env. variable: **JS_CSDATAPROC_SOURCE_QUEUE** [String] - EXPERIMENTAL. Use "true" to also consume the append-only `sourceDataQueue` collection that drivers in queue mode write instead of updating `realtimeData` (only `iec104client`, with `JS_IEC104_SOURCE_DATA_QUEUE`). The collection is polled on its `timeTag` field; each value is processed like a change of the point, in acquisition order. Not available with `JS_CSDATAPROC_DIVIDE_EXP`. See the Go processor README (`src/cs_data_processor-go`) for the design and measurements.
Env. variable: **JS_CSDATAPROC_QUEUE_POLL_MS** [Integer] - EXPERIMENTAL. Poll period of `sourceDataQueue`, default 20.
Env. variable: **JS_CSDATAPROC_CS_BATCH_LOOKUP** [String] - EXPERIMENTAL. Use "true" to watch `realtimeData` without `updateLookup`: the point documents of each cursor batch are read with one `_id $in` query on a dedicated client, with the point's pending update overlaid as for the source queue. Not available with `JS_CSDATAPROC_DIVIDE_EXP`, which filters on `fullDocument`.
Env. variable: **JS_CSDATAPROC_QUEUE_POLL_LAG_MS** [Integer] - EXPERIMENTAL. Window re-read on every poll to catch values committed late, default 1000; a value older than the newest time tag already handed over is counted in `queueLate`, one committed later than the whole window is not seen. Same variables and behavior as the Go processor.

Command line args take precedence over environment variables.

## Latency Instrumentation

The process measures the latency of every stage of the pipeline and reports it
as counters and percentiles.

Env. variable: **JS_CSDATAPROC_METRICS_PORT** [Integer] - HTTP port exposing the
metrics. **Default=0 (disabled)**. Endpoints: `/metrics` (JSON),
`/metrics/text` (human readable), `/metrics/prom` (Prometheus),
`/metrics/reset` (clears the counters and restarts the measurement window),
`/health`.
Env. variable: **JS_CSDATAPROC_METRICS_LOG_INTERVAL** [Integer] - Seconds
between metric reports written to the log. **Default=60**, 0 disables.
Env. variable: **JS_CSDATAPROC_METRICS_FILE** [String] - Path of a file to dump
the metrics snapshot as JSON on every report.

A condensed snapshot is also published in the `stats` field of the
`processInstances` document on every redundancy keep-alive.

Stages measured:

| Stage | What it measures |
| --- | --- |
| `sourceToRecv` | Protocol driver's `sourceDataUpdate.timeTag` -> change event delivered to this process |
| `queueWait` | Delivered -> picked up for processing (always 0 here: the change stream callback runs straight on the event loop) |
| `processing` | Conversion and the decision of what to write |
| `writeLinger` | Queued -> included in a flushed batch (bounded by the 150 ms drain cycle) |
| `bulkWrite` | Duration of the `realtimeData` bulk write |
| `endToEnd` | `sourceDataUpdate.timeTag` -> `realtimeData` write completed |
| `soeWrite` | Duration of the `soeData` insert |
| `histWrite` | Duration of the historian insert plus the SQL file write |

### Comparing with the Go implementation

[`src/cs_data_processor-go`](../cs_data_processor-go) is a drop-in replacement
written in Go that replaces the FIFO queues and fixed drain cycles with
channels, goroutines and adaptive batching. It emits **the same** metrics
document, so the two can be compared directly:

    node ../cs_data_processor-go/tools/compare-latency.js --reset --wait 120 http://localhost:8081 http://localhost:8082

Only one of the two implementations may run for a given instance number: they
would both process the same change stream and share the same
`processInstances` entry.

## Communication Status Tags

Instance 1, while active, maintains `_System.Driver.*`, `_System.Conn.*` and
`_System.Comm.*` tags with the health of every protocol driver instance and
connection, for SVG displays and viewers (`commstatus.js`, same logic and tag
documents as `../cs_data_processor-go/commstatus.go`). Turn it off with
`commStatusTags: false` in the _processInstances_ entry. Tag names and points:
[Schema Documentation](../../docs/schema.md#communication-status-tags).
Unit tests: `npm test`.

## Alarm List

A new alarm condition of a point (analog `alarmRange` change, digital state change or alarm) first
ends the point's earlier active alarms (`active: false`, `timeTagNormal`), then inserts the new one
in `alarmsData`, in order, through one writer (`alarmlist.js`). Alarms are never dropped: when
20,000 changes are waiting, the change stream and source queue readers pause until the writer
catches up, and a failed write is retried with the same batch (backoff 100 ms to 5 s). Each new
alarm gets its `_id` before the first attempt and is written as an upsert with `$setOnInsert`, so a
retry after a lost reply neither duplicates it, ends it, nor overwrites its acknowledgement. The
`queue_alarms` gauge shows the waiting changes. The contract is in the
[Schema Documentation](../../docs/schema.md). The Go implementation does the same
(`../cs_data_processor-go/alarmlist.go`).

## Data Retention

Instance 1, while active, runs once a day (`retention.js`) and **deletes data**:

- `soeData` older than `soeRetentionDays`;
- acknowledged inactive `alarmsData` older than `alarmsRetentionDays`;
- `secEvents` older than `secEventsRetentionDays`;
- it sets the `hist` `expireAfterSeconds` to `histRetentionDays`.

The days come from the `systemSettings` document `{ "key": "global" }` (whole days, default 60;
change them in Admin > System > Data retention). It also creates the `alarmsData` and `secEvents`
indexes, the `realtimeData` `frozenDetectIndex` (used by the frozen analogs scan) and, once, converts a capped `soeData` collection of an upgraded database to a normal one by
rename, copy and drop. Unit tests: `npm test`.

## Process Instance Collection

A _processInstance_ entry will be created with defaults if one is not found. It can be used to configure some parameters and limit nodes allowed to run instances.

See also

- [Schema Documentation](../../docs/schema.md)
