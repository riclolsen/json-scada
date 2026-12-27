# DOX: src/cs_data_processor — Change Stream Data Processor

## Purpose

Node.js service that processes MongoDB Change Stream events for alarm detection, event logging, and data transformation. The core event processing pipeline for SCADA data.

## Ownership

- cs_data_processor owns the change stream data processing pipeline
- `src/cs_data_processor-go` is a drop-in Go port of this service; only one of
  the two may run per instance number. Keep them behaviourally identical.

## Local Contracts

- **Language:** Node.js
- **Main entry:** `cs_data_processor.js`
- **Structure:**
  - `cs_data_processor.js` — main processing logic
  - `app-defs.js` — application definitions
  - `load-config.js` — configuration loader
  - `simple-logger.js` — logging utility
  - `redundancy.js` — high-availability support
  - `metrics.js` — latency instrumentation (histograms, counters, HTTP endpoint)
  - `commstatus.js` — communication status tags (`_System.Driver/Conn/Comm.*`); port of `../cs_data_processor-go/commstatus.go`, keep tag names, keys, fields, BSON number types (`Double`) and timing identical; the connection name comes from `protocolConnections.name`; contract in `docs/schema.md` (Communication status tags); the MCP server (`src/mcp-json-scada-db/src/jsonscada/system-tags.ts`) mirrors the names, points, keys and owned fields to explain and check these tags, so change it together
  - `commstatus.test.js` — `node:test` suite mirroring `commstatus_test.go`
  - `limits.js` — out-of-range alarm levels of analog tags (`alarmRange` -3..3 from `lololoLimit`…`hihihiLimit`, hysteresis per level, escalation as a new alarm, level label in the SOE text); port of `../cs_data_processor-go/limits.go`, change both together; contract in `docs/schema.md` (`hysteresis`, `alarmRange`)
  - `sourcequality.js` — quality bits of the source and double point state (`invalidAtSource`, `notTopicalAtSource`, `substitutedAtSource`, `blockedAtSource`, `doublePointState`) written to `realtimeData` for the server drivers; a change in them alone is an update; port of `../cs_data_processor-go/sourcequality.go`, change both together (`sourcequality.test.js` and `sourcequality_test.go` share their cases)
  - `limits.test.js` — `node:test` suite mirroring `limits_test.go` (same cases and expected values)
  - `alarmlist.js` — alarm list (`alarmsData`, one document per alarm occurrence): a new condition of a point (analog `alarmRange` change, digital state change or alarm) first ends the point's earlier active alarms (`active: false`, `timeTagNormal`), then inserts the new alarm, through one ordered writer (`AlarmWriter`, ordered `bulkWrite`, at most one change per point per batch, failed batches retried unchanged, new alarms as `_id` upserts with `$setOnInsert` so a replay keeps acknowledgements); never drop alarms: at `MaxPending` the writer exposes `space`, a promise the change stream (`readChanges`) and `submitQueued` await before handling more events; `realtimeData.alarmed` stays the summary flag (true while the point has unacknowledged alarms); port of `../cs_data_processor-go/alarmlist.go`, change both together, same field order; contract in `docs/schema.md` (alarmsData); acknowledgements belong to `server_realtime_auth`
  - `retention.js` — daily data retention (instance 1, active node): deletes `soeData`, acknowledged inactive `alarmsData` and `secEvents` older than `soeRetentionDays` / `alarmsRetentionDays` / `secEventsRetentionDays`, sets the `hist` `expireAfterSeconds` to `histRetentionDays` (systemSettings `{ "key": "global" }`, default 60 days, limits equal to `server_realtime_auth` `services/system-settings.js`), creates the `alarmsData` and `secEvents` indexes and the `realtimeData` `frozenDetectIndex` (its partial filter must stay implied by the frozen analogs scan filter) (also in `mongo_seed/b_create-db.js`) and converts a capped `soeData` once (rename, copy back, drop: change streams on `soeData` must reopen); port of `../cs_data_processor-go/retention.go`
  - `rtcoalesce.js` — latest-value coalescing of `realtimeData` updates, the default writer (`JS_CSDATAPROC_RT_COALESCE=false` selects the unbounded FIFO queue): pending updates of a point are merged on arrival, except a digital state change (`SEPARATE`), which waits behind them (at most `MAX_STATES` per point; a batch takes one update per point); a batch failed on a connection error is put back for retry; `handleChange` applies `PointOverlay` to every change (comparing with the stored document alone would lose a quick return to the previous state); port of `../cs_data_processor-go/rtcoalesce.go`, change both together (same merge rules, order and `rtCoalesced` counter)
  - `sourcequeue.js` — EXPERIMENTAL consumer of the append-only `sourceDataQueue` written by drivers in queue mode (`JS_CSDATAPROC_SOURCE_QUEUE=true`, not with `DIVIDE_EXP`): polls `timeTag` with a re-read window, own client, per batch `_id $in` lookup, hands each value to the change handler as an update event in acquisition order, with the point's pending `$set` fields overlaid (the overlay is recorded for every update written, expires after 60 s, and serves change stream events too); port of `../cs_data_processor-go/sourcequeue.go`, change both together (same entry validation, order, `queueLate` rule, lookup retry, waiting for the main connection instead of dropping, `changesReceived` counted when a value is read); `submitQueued` and `lookupItemFrom` also serve the `realtimeData` change stream in batch lookup mode (`JS_CSDATAPROC_CS_BATCH_LOOKUP`, `readChanges` in `cs_data_processor.js`, resume token advanced per handled event through `onHandled`)
  - `invalidation.js` — marks points that timed out or whose driver stopped as invalid in `realtimeData` and queues the same change for PostgreSQL `realtime_data` (active node only; never over a newer row). The equipment model views and `src/uns-publisher` need it to report bad quality; port of the same logic in `../cs_data_processor-go/invalidation.go`, change both together (same filters, chunk size and SQL text)
  - `invalidation.test.js` — `node:test` suite, same cases as `invalidation_test.go`
  - `soewriter.js` — batched `soeData` writer, as the Go `soeWriter` in `../cs_data_processor-go/writers.go` (counted when queued, 20 ms linger, 500 per insert); change both together
- `alarmlist.test.js`, `retention.test.js`, `rtcoalesce.test.js`, `sourcequeue.test.js` — `node:test` suites mirroring `alarmlist_test.go`, `retention_test.go`, `rtcoalesce_test.go` and `sourcequeue_test.go`; `soewriter.test.js` covers the `soeData` batching
  - SQL files for PostgreSQL (`../../sql/pg_hist_*.sql`, `pg_rtdata_*.sql`) are written as `*.tmp` and renamed by `writeSqlFile()`; `src/process_pg_sql` loads them, so keep the name pattern in step with it and `../cs_data_processor-go/writers.go`
- **Config:** INI file via Supervisor or environment variables

## Work Guidance

- Subscribes to MongoDB Change Streams on protocol data collections
- Detects alarm conditions based on configurable thresholds
- Logs events to the SOE (Sequence of Events) collection
- Can transform data format between protocol and storage schemas
- Designed for low-latency event processing
- A `sourceDataUpdate` with `rangeCheck` hands back an update already processed: it is always written, but the same `timeTagAtSource` makes no new SOE entry. A change stream that cannot be resumed (`realtimeData` dropped, e.g. by a restore) also clears the `PointOverlay`. Same rules in `../cs_data_processor-go`.
- Points with `substituted` true ignore source updates (except `isHistorical`), the frozen scan and stopped-driver invalidation: the operator's value stays valid until `server_realtime_auth` ends the substitution. Same rule in `../cs_data_processor-go`.
- `realtimeData`/`hist`/`soeData` writes use `AckWriteConcern`: acknowledged
  (w:1) by default, `JS_CSDATAPROC_ACK_WRITES=false` for w:0; same default and
  variable as the Go port. Do not hard-code `w: 0` again: unacknowledged
  batches on different pooled connections are applied out of order and leave
  stale values under load.
- Every variable that changes behavior exists in the Go port with the same
  name, default and meaning; the Go-only variables only tune its pipeline.
- Latency is measured per stage by `metrics.js`; the stage names, counter names
  and JSON layout must stay identical to `../cs_data_processor-go/metrics.go`,
  otherwise `../cs_data_processor-go/tools/compare-latency.js` breaks

## Verification

- `npm install` — dependencies install cleanly
- `node --check cs_data_processor.js && node --check metrics.js`
- `npm test` — communication status tag logic, alarm limit levels, alarm list documents, retention settings, `realtimeData` coalescing, the source queue overlay, `soeData` batching, invalidation in PostgreSQL (expected values shared with the Go tests)
- Verify Change Stream processing with active protocol drivers producing data
- Check alarm detection with known test data
- Latency: start with `JS_CSDATAPROC_METRICS_PORT` set and read
  `http://localhost:<port>/metrics/text`, or compare against the Go port with
  `node ../cs_data_processor-go/tools/compare-latency.js`
