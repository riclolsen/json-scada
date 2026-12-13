# DOX: src/benchmark — Realtime Data Path Benchmark (Node.js)

## Purpose

Automated throughput and latency benchmark of driver -> MongoDB -> data processor on a throwaway MongoDB
replica set in Docker, for several database sizes. IEC 104 supports change stream and TTL source queue modes. DNP3 and OPC UA use change streams.
`README.md` is the user reference (options, procedure, result columns).

## Ownership

- Owns `run-benchmark.js` (orchestration, seeding, measurement, report), `package.json`
- Protocol components are the load generator and client in [iec60870-5](../iec60870-5/AGENTS.md), [dnp3-go](../dnp3-go/AGENTS.md) and [OPC-UA-Client-Go](../OPC-UA-Client-Go/AGENTS.md). All use the same data processors ([Go](../cs_data_processor-go/AGENTS.md), [Node.js](../cs_data_processor/AGENTS.md)).
- Not part of any installer, image or service: a development tool only

## Local Contracts

- Everything the runner creates goes under `--workdir` (default `work/`, gitignored): binaries, logs, `json-scada.json`, SQL files, results. Never write SQL files into the repository's `sql/` folder: the Go processor gets `JS_CSDATAPROC_SQL_FILES_PATH`, the Node.js processor runs from `work/run/node` (it writes to `../../sql/`)
- MongoDB runs in the `--container` container (removed and recreated per size and image; removed at the end unless `--keep`), on `127.0.0.1:--mongo-port` with the `supervisord.conf` `mongod` settings; keep them in step with that file. Every `--mongo-image` (shortcuts in `IMAGES`, such as `percona`) must accept those settings and ship `mongosh`; `IMAGE#inMemory` (Percona's in-memory engine) replaces the WiredTiger cache and `journalCommitInterval` with `--inMemorySizeGB` and initiates the replica set with `writeConcernMajorityJournalDefault: false`
- With `--mongo-url` the runner never touches containers (only a throwaway `--tools-image` one for `mongosh`) and drops only a database holding its `benchmarkInfo` marker: never weaken that check, the URL can be a production server. Credentials appear only in `work/json-scada.json`; console and results use `redact()`
- Seed supervised tags with the protocol-specific source addresses used by the measured client. DNP3 uses consecutive TCP ports and a separate connection number per simulated outstation. Each station has at most 50,000 inputs and each input family starts at index zero. OPC UA uses one endpoint with numeric nodes in namespace 1 starting at 1000. The generator and seed use the same point order so every reported value maps to a unique tag ID.
- The driver must start only after the processor reports `processActive` in its metrics (it reads changes only once active); otherwise the initial values are never processed and show as wrong final values
- "Processor idle" (`settle()`) means no progress on any monotonic counter (received, processed, not changed, documents written) for 3 s, and during initial acquisition also processed + not changed >= the number of points: in queue mode the processor reads far ahead of handling, and it can sit idle while waiting for the queue collection, so `changesReceived` alone declares it done too early
- OPC UA startup begins settling after the server registers all monitored variables. Its sent rate counts submitted changes because the server can combine changes to one variable before publishing.
- For DNP3, the sent count represents confirmed events. Stop generation and wait for pending confirmations before checking processor idle and comparing final values.
- Result columns come from the processor metrics JSON (`/metrics`), whose names both processors share; a renamed metric is a change here too

## Work Guidance

- A wrong final value is a finding: inspect `work/logs/mismatches-*.log` (`--keep` leaves the database for queries) before blaming the product; the load generator or the runner can be the cause

## Verification

- `node --check run-benchmark.js`
- `npm run quick` (10k IEC 104 tags, both modes; expects 0 wrong final values and 0 dropped at 2k values/s)
- `node run-benchmark.js --protocols dnp3 --sizes 200000 --rates 1000 --duration 10 --warmup 3` checks every startup value and the final event values across four DNP3 connections.
- `node run-benchmark.js --protocols opcua --sizes 200000 --rates 1000 --duration 10 --warmup 3` checks all initial values and the final changes on one OPC UA endpoint.

## Child DOX Index

None.
