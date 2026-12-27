# DOX: src/cs_data_processor-go — Change Stream Data Processor (Go)

## Purpose

Go port of `src/cs_data_processor`. Processes MongoDB Change Stream events for
value conversion, alarm detection, SOE logging and historian feeding. Same
process name, arguments, environment prefix and outputs as the Node.js
version, tuned for lower change-stream processing latency.

## Ownership

- Shares the change stream data processing pipeline with `src/cs_data_processor`.
- Exactly one of the two may run per instance number — both register as
  `CS_DATA_PROCESSOR` in `processInstances`.

## Local Contracts

- **Language:** Go (no cgo), MongoDB driver `go.mongodb.org/mongo-driver/v2`
- **Main entry:** `main.go`, binary `cs_data_processor[.exe]`
- **Arguments:** `instance logLevel [configFile]` (same as Node.js)
- **Env prefix:** `JS_CSDATAPROC_` (see README for the full table)
- **Structure:**
  - `main.go` — connection lifecycle, change stream, resume tokens
  - `process.go` — conversion logic, channels, sharded worker pool
  - `writers.go` — batching writers (realtimeData, hist + SQL files, soeData, alarmsData)
  - `metrics.go`, `hrtime*.go` — latency instrumentation
  - `redundancy.go`, `maintenance.go`, `specialtags.go`
  - `commstatus.go` — communication status tags (`_System.Driver.*`, `_System.Conn.*`, `_System.Comm.*`); port of the same logic in `../cs_data_processor/commstatus.js` — change both together; the connection name comes from `protocolConnections.name`; contract in `docs/schema.md` (Communication status tags); the MCP server (`src/mcp-json-scada-db/src/jsonscada/system-tags.ts`) mirrors the names, points, keys and owned fields to explain and check these tags, so change it together
  - `limits.go` — out-of-range alarm levels (`alarmRange` -3..3, hysteresis, escalation); port of `../cs_data_processor/limits.js` — change both together, `limits_test.go` and `limits.test.js` share their cases
  - `sourcequality.go` — quality bits of the source and double point state written to `realtimeData` for the server drivers; port of `../cs_data_processor/sourcequality.js` — change both together, `sourcequality_test.go` and `sourcequality.test.js` share their cases
  - `alarmlist.go` — alarm list (`alarmsData`): deactivate the point's earlier active alarms, then insert the new one, through the single ordered `alarmWriter` goroutine (`alarmCh`); `emitAlarm` blocks when the channel is full (never drop alarms), `writeAlarms` keeps at most one change per point per batch and retries a failed batch unchanged, new alarms are `_id` upserts with `$setOnInsert` so a replay keeps acknowledgements; port of `../cs_data_processor/alarmlist.js` — change both together (same field order and BSON types), `alarmlist_test.go` and `alarmlist.test.js` share their cases; contract in `docs/schema.md` (alarmsData)
  - `retention.go` — daily retention of `soeData`, `alarmsData`, `secEvents` and the `hist` expiry from systemSettings (instance 1, active node), `alarmsData` and `secEvents` indexes, `realtimeData` `frozenDetectIndex` (its partial filter must stay implied by the `markFrozenAnalogs` filter), one-time capped `soeData` conversion; port of `../cs_data_processor/retention.js` — change both together, `retention_test.go` and `retention.test.js` share their cases; contract in `docs/schema.md` (Data retention)
  - `invalidation.go` — marks points that timed out or whose driver stopped as invalid in `realtimeData` and queues the same change for PostgreSQL `realtime_data` (active node only; never over a newer row; written after the values in the `pg_rtdata_` file; never dropped). The equipment model views and `../uns-publisher` need it to report bad quality; port of `../cs_data_processor/invalidation.js` — change both together, `invalidation_test.go` and `invalidation.test.js` share their cases
  - `rawdoc.go`, `jsutil.go` — raw BSON access and JavaScript-compatible rendering
  - `rtcoalesce.go` — latest-value coalescing `realtimeData` writer, the default (`RT_COALESCE=false` selects the FIFO writer in `writers.go`): pending updates of a point are merged on arrival, except a digital state change (`rtUpdate.separate`), which waits behind them (at most `rtMaxStates` per point; a batch takes one update per point); a batch failed on a connection error is put back first and retried; `handleChange` applies `pointOverlay` to every change (comparing with the stored document alone would lose a quick return to the previous state); port in `../cs_data_processor/rtcoalesce.js`, change both together (same merge rules, order and `rtCoalesced` counter); `rtcoalesce_test.go` and `rtcoalesce.test.js` share their cases
  - `sourcequeue.go` — EXPERIMENTAL consumer of the `sourceDataQueue` collection written by `../iec60870-5` in queue mode: own client, `timeTag` polling of the TTL collection (same as Node.js), per batch `_id $in` lookup retried on an error, overlay of the pending `$set` fields of each point (accumulated over its updates, recorded for every update written, expiring after `overlayMaxAge`, applied to change stream events too); `submitQueued` and the overlay also serve the `realtimeData` change stream in batch lookup mode (`CS_BATCH_LOOKUP`, `readLookupBatches` in `main.go`: no `updateLookup`, own pipeline, resume token advanced only through handed-over events; change events are never dropped, `SubmitWait` blocks the reader); the Node.js port is `../cs_data_processor/sourcequeue.js`, change both together (same entry validation, order, `queueLate` rule, lookup retry and counting of `changesReceived` when a value is read); metrics `queueLookup`, `queueOverlays`, `queueUnknownPoint`, `queueLate` exist in both
  - `config.go` — config file and env vars
  - `tools/compare-latency.js` — compares two metrics snapshots

## Work Guidance

- **Parity first.** Any change to the conversion must keep the same observable
  output as `../cs_data_processor/cs_data_processor.js`. The JavaScript
  semantics the original relies on (loose `!=` against `undefined`,
  truthiness, `Number` formatting, `JSON.stringify` field order) are
  reproduced in `jsutil.go` and `rawdoc.go` — do not "clean them up".
- Changing the metric names, stages or JSON layout in `metrics.go` requires
  the same change in `../cs_data_processor/metrics.js`, otherwise the
  comparison tool breaks.
- Go-only variables are tuning of the Go pipeline (`WORKERS`, `RT_WRITERS`,
  `HIST_WRITERS`, linger, batch and channel sizes, `CS_BATCH_SIZE`,
  `CS_MAX_AWAIT_MS`, `SQL_FILES_PATH`) and must not change the output;
  every variable that changes behavior exists in both processors with the
  same name, default and meaning.
- `realtimeData`/`hist`/`soeData` writes are acknowledged (w:1) by default
  (`ACK_WRITES=false` for w:0), same default and variable as Node.js: do not
  make them unacknowledged by default again, w:0 batches on different pooled
  connections are applied out of order and leave stale values under load.
- Queues are channels; do not reintroduce polling loops. Writers batch on
  size **or** linger, whichever comes first.
- Per-point ordering is guaranteed by hashing `fullDocument._id` to a worker
  inbox. Any new dispatch must preserve that.
- Points with `substituted` true ignore source updates (except `isHistorical`),
  the frozen scan and stopped-driver invalidation: the operator's value stays
  valid until `server_realtime_auth` ends the substitution. Same rule in
  `../cs_data_processor`.
- A `sourceDataUpdate` with `rangeCheck` hands back an update already
  processed: it is always written, but the same `timeTagAtSource` makes no new
  SOE entry. Same rule in `../cs_data_processor`.
- When the server closes the change stream without an error, `realtimeData` was
  dropped or renamed: drop the resume token, clear the `pointOverlay` and
  reopen at once.
- Communication status tags: only instance 1 on the active node writes them,
  always through `sourceDataUpdate` (never `$set` of value fields), and
  identifies them by the `commStatus` field, never by tag name. Liveness uses
  the unchanged-reading count, not the local clock (the first reading alone
  uses a 30 s grace). Tag names, points or keys are a display contract:
  changing them breaks SVG bindings, so update `docs/schema.md` with them.
- Wall-clock stages (`sourceToRecv`, `endToEnd`) must stay on `time.Now()`;
  in-process stages must use `hrNow()`.

## Verification

- `go vet ./... && go test ./...` — unit tests cover the JavaScript-compatible
  rendering (values cross-checked against real Node.js output), the histogram,
  and the conversion for digital/analog/double-point/bitstring/beep/SOE/
  dead-band/standby/backfill/limit-level escalation cases, and the alarm range
  levels (`limits_test.go`, same cases as `../cs_data_processor/limits.test.js`),
  the alarm list documents and the retention settings (`alarmlist_test.go`,
  `retention_test.go`, same cases as the Node.js suites).
- `gofmt -l .` must print nothing.
- Communication status tags end to end: a throwaway replica-set `mongod`
  seeded with two driver instances (one with an advancing keep-alive) and
  connections, run the binary with a temp config; check creation, rename on
  connection rename, removal on connection delete, `Alive` false ~25 s after
  the keep-alive stops, SOE entries for `Status`/`Alive`, and invalidation
  with `commStatusTags: false`. Parity: seed two databases identically, run
  one implementation against each, and compare the `commStatus` tag documents
  (raw BSON types, without time fields) and `soeData` — they must be equal.
- End-to-end parity: run both implementations against the same single-node
  replica set with a race-free load (one update round every few hundred ms,
  so `updateLookup` never races the processor), then diff the resulting
  `realtimeData` / `soeData` / `alarmsData` / `hist` documents and the generated
  `pg_hist_*.sql` / `pg_rtdata_*.sql` rows with timestamps normalised. They
  must be identical.
- Latency: `node tools/compare-latency.js --reset --wait 120 http://localhost:8081 http://localhost:8082`.
