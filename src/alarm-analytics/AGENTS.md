# DOX: src/alarm-analytics — Alarm Analytics Service and Simulator (Go)

## Purpose

The `alarm-analytics` service (chatter control, alarm incidents and sensor health) and the simulator that scores them. `README.md` is the user reference.

## Ownership

- Owns the logic (`internal/chatter`, `health`, `correlator`, `topology`, `network`, `cgmes`), the service (`cmd/alarm-analytics`, `internal/service`, `internal/store`), the simulator (`internal/sim`, `processor`, `pipeline`, `score`), `cmd/simrun` and `tools/`
- The tables of the PostgreSQL schema `analytics`. The schema itself is made by [sql](../../sql/AGENTS.md)
- The collections `pointSuppressions`, `suppressionLog`, `alarmPolicies`, `alarmIncidents` and `sensorFindings` (contract in `docs/schema.md`), written also by [server_realtime_auth](../server_realtime_auth/AGENTS.md)
- The driver gate is `jsscan` of [go-common](../go-common/README.md)
- The scripted outstation is `iec104loadgen` of [iec60870-5](../iec60870-5/AGENTS.md)

## Local Contracts

- The feature must never add load to the data processors or MongoDB change streams, and a suppressed point must reduce it: detection reads PostgreSQL, throttling happens in the driver. Do not add detection of frozen sensors
- The service may write `realtimeData` only to set or clear `alarmDisabled` and to check a released point, and never reads it periodically. No new index there. The attributes of the points with alarms are read by `_id` and kept for an hour
- Incidents: a poll of `alarmsData` every 2 s over its `timeTag` index, never a change stream, and never a write to `alarmsData`. The three loops (incidents, chatter, sensor health) are separate: one that fails or waits must not stop the others
- The memory of the correlator is rebuilt at start by replaying the last 40 minutes, so a restart gives the same incidents. `_id` of an incident is that of its first alarm; stored incidents are recognised by shared alarms. An alarm that an operator took out (`removed`) never comes back, also when its incident is merged into another
- The alarm of a connection status tag (`_System.Conn.<name>.Status`, `alarmState` 1) is active while the connection is **online**; a loss ends it and writes an inactive one. Read the `value` of these alarms, never `active`. The present state is read from the tag, only when alarms without a trusted source time arrive
- The correlator needs the `Value` of every alarm: it tells an operated protection from its reset, and an opened breaker from a closed one
- Causes, reasons and kinds are stored as codes. Texts belong to the user interfaces
- `alarmDisabled` is never set without an entry in `pointSuppressions` written before it. Every step of a shelving and of a release can be repeated after an interruption (`internal/store/release.go`; `server_realtime_auth` has the same steps: change both). The write of `alarmDisabled` is in one transaction with the check of the entry, so that a release or an operator can overtake a shelving
- The service ends an entry only when its `until` is still the one it read: a person may have extended it
- Scan off (level 3) is only set by a person. The service ends it at `until` and never changes it before
- Never act on an entry of a person (`by` not `auto`) before its end, and never touch `alarmDisabled` again when an operator changed it (`operatorSet`)
- Sensor health: at most 1 s of work in every 5 s, on its own connection, 200 points in a query. `hour.sql` and `Summarize` must give the same result (`TestHealthOfAMonth` compares them). `hour.sql` stays a single pass over `hist` without a join
- Drift: `internal/service/drift.go` samples the references once an hour (last `se-residuals` report of each [CIM-EMS](../cim-ems/AGENTS.md) connection, and the attributes with `residual` of the deployed equipment models) and judges them at 00:00 UTC only. A reference that fails goes to `stats.referenceError` and must not stop the rest. The other hours must not resolve a drift
- A person's decision on a finding (`status` accepted or ignored, `ignoredUntil`, `by`, `note`) is written by `server_realtime_auth` only. The service updates a finding field by field and never replaces one that is not resolved, except an ignored one after its end
- Each rule against false findings (share of the day, peers of the group, spread of the clock, ratio of the spikes) was needed by a trap of `internal/sim/signals.go`. Run `simrun health` with a seed other than 9001 while tuning
- The built-in policy is `observe`
- Logic packages are pure: explicit clock, no database, no goroutines. They never read `sim.Answer`; only `internal/score` does
- The scenario generator computes trips from `internal/network`. It must not use `internal/topology` or group closeness, or the correlator would be tested on its own assumptions
- Same seed, same result: never let map iteration order reach an output (`simrun report` and `TestRepeatable` check it)
- `internal/processor` models the alarm rules of [cs_data_processor-go](../cs_data_processor-go/AGENTS.md) (`process.go`, `limits.go`). After a change there, update it and run `tools/run-chain.js`
- `internal/chatter/batches.sql` and `Aggregate` must give the same result; `tools/run-chain.js` compares them
- `batches.sql` must stay a single pass over `hist` without a join: a new table without statistics made the joined version take 94 s
- Tune on the `demo` site without the scenarios marked `HeldOut`, and never with the default seeds of `report`. After looking into a run of those seeds to change the logic, move the default to new seeds
- Report targets that fail as they are. Do not weaken a scenario or a target to make one pass
- `tools/` only uses containers with its own label, on loopback ports, and takes no server address. Never add one. Everything it writes goes under `work/` (gitignored)
- `internal/sim/demo-network.json` must stay outside a folder named `data`, which the root `.gitignore` ignores
- Svedala data comes from the committed demo seed (ReliCapGrid, CC BY-SA 4.0): keep the attribution in the README

## Work Guidance

- `internal/service` tests play a plant on a simulated clock: pass `now` down, do not call `time.Now` in the decisions

## Verification

- `go vet ./... && go test ./...` (about 25 s)
- With `JS_TEST_MONGO_URI` and `JS_TEST_PG_URI` (a disposable MongoDB replica set, for the transactions, and TimescaleDB) the store and the service are tested too, about 6 minutes. Every test makes and drops a database of its own
- `go run ./cmd/simrun report` and `go run ./cmd/simrun health`
- After a change of `internal/health/drift.go`: `go run ./cmd/simrun drift -expect <tags> <file>` on the reports of [drift_history.py](../cim-ems/tools/drift_history.py), with new seeds
- `node tools/run-chain.js --scenario trip-poor-times --seed 7` (real time, needs Docker). With `--service` it also compares the incidents of the service with the memory model, with `--kill` after killing it in the storm. `JSALARM_SLOT` lets a few run at once
- `node tools/run-load.js` after a change of the service, its store, the driver gate or the processors' latency path (about 13 minutes, `--parts` for less; idle machine; needs Docker). `tools/chain.js` is the chain shared with `run-chain.js`
- `node tools/run-scanoff.js` after a change of the scan off in the driver gate or the server (about 3 minutes, needs Docker)
- `node tools/load-signals.js`

## Child DOX Index

None.
