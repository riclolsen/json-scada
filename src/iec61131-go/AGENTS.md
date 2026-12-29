# DOX: src/iec61131-go — IEC 61131-3 Soft-PLC Driver (Go)

## Purpose

`IEC61131` protocol driver: runs IEC 61131-3 projects (ST, LD, FBD, SFC) as PLC resources, one
per `protocolConnections` document, on the embedded nautilus engine. Inputs are {json:scada}
tags read every scan; outputs are published as supervised tags; operator commands write
setpoints and start project methods; the logic can command other drivers' tags; the project
declares tag properties and alarms.

## Ownership

- iec61131-go owns the driver, its CLI (`check`, `pull`, `push`, `deploy`), the project format
  and the collections `iec61131Projects`, `iec61131ProjectHistory`, `iec61131Retain`
- `README.md` is the operator reference (configuration, projects, tags, commands, statistics)
- `examples/` are reference projects; `examples/level_control` is the shipped demo (setup script,
  README) whose tag names `svg/plc_level_control.svg` binds: renaming its tags is a display change
- Other components use the CLI and collections and own their code: the server endpoints
  (`server_realtime_auth` `iec61131.controller.js`), the Admin UI PLC Programs page
  (`AdminUI` `Iec61131Tab.vue` hosted by `PlcProgramsPage.vue`) and the MCP tools (`mcp-json-scada-db` `tools/iec61131.ts`);
  a project-format change is a change to all three

## Local Contracts

- **Language:** Go 1.26, module `iec61131-go`, `cmd/` + `internal/` layout, listed in `src/go.work`
- **Engine:** `github.com/joyautomation/nautilus` v0.24.1 (Apache-2.0), pinned; `cli.EngineVersion`
  must match `go.mod`. Only `internal/engine` (and `mongoio`, `retainstore` for the `io` and
  `retain` interfaces) import it; a bump is confined there and to its tests. Diff the runtime
  API and run every test before bumping.
- **Binary:** `bin/iec61131-runtime(.exe)`; Supervisor program `iec61131runtime`, Windows
  service `JSON_SCADA_iec61131runtime`, environment prefix `JS_IEC61131_`
- **Demo startup:** Native service templates and Compose start the runtime by default. Both all-in-one images wait for database initialization before starting it.
- **Docker demo seed:** `demo-docker/mongo_seed/files/` seeds the IEC61131 instance (process-managed, auto start) and the `LEVELDEMO` connection (61131), and `mongo_seed/init-demo.sh` (the image's effective seed script; `mongo_seed/` overrides `init.sh` of the demo files) deploys `examples/level_control` with `iec61131-runtime push`; keep these in step with `examples/level_control/setup-demo.js`
- **Packages:**
  - `cmd/iec61131runtime` — entry point: a subcommand (`cli.Dispatch`) or the driver (`app.Run`)
  - `internal/project` — project model, `Normalize`/`Validate`, `Hash`, directory and MongoDB stores
  - `internal/engine` — `Analyze` (libraries translated to ST, each task compiled, globals
    collected, errors located per source), `Build` (variable roles: input, output, state,
    setpoint), value coercion
  - `internal/mongoio` — nautilus `io.Driver`: per-scan `find` of the inputs, quality, change-only
    `sourceDataUpdate` writes
  - `internal/retainstore` — `retain.Store` in `iec61131Retain`, sequence-guarded (`ErrConflict`)
  - `internal/commands` — `commandsQueue` change stream (insert-only, per connection) and the
    PLC-issued commands (`Outbound`)
  - `internal/autotag` — supervised, command, method and `$` diagnostic tags; `SpecFields` and
    `ApplySpecs` write the project `tags` section to the tags
  - `internal/app` — process, redundancy, one `Connection` per document (project poll, deploy,
    bindings reload, diagnostics, stats, inbound commands; `methods.go`: method commands)
  - `internal/drv` — start-up, config file, instance document, permissive readers
  - `internal/cli` — engineering subcommands; `check --json` output is consumed by other components
  - `internal/itest` — MongoDB integration tests (`JS_TEST_MONGO_URI`)
  - `src/go-common` via a `replace` directive
- **Behaviour that other components rely on:**
  - Inputs are read with one `find` per scan, never through change streams; commands use a
    change stream
  - Outputs go only to `sourceDataUpdate`, with `timeTagAtSource` null (no SOE); originator
    `IEC61131|<connection>`
  - Only the active node scans, publishes, applies or cancels commands and creates tags; a
    standby ignores commands
  - A project that fails analysis or binding never replaces the running one
  - MongoDB-mode deploy detection compares the stored `deployed.hash`; file mode applies a
    directory hash seen on two polls. `Project.Hash` treats empty and missing lists alike and
    omits empty `tags`/`methods`, so projects without them keep their hash
  - Method command tags have the address `method:<name>`; a method command is acknowledged on
    `Done`, negatively on `Error`, timeout, redeploy or stop, and `Execute` is reset afterwards
  - Tag properties are written only for the fields a `tags` entry declares; a digital alarm
    sets `alarmDisabled` (TRUE for `state: none`), because the data processor alarms on every
    digital change otherwise
- **Documentation:** every key `config.go` reads is in `README.md` and `ConfigKeys`
  (`TestReadmeDocumentsEveryConfigKey`). A changed default, statistic, cancel reason, tag or
  security event is a README change in the same commit; collections and event kinds also go to
  `docs/schema.md`.

## Work Guidance

- Read configuration with the `drv` helpers (`Num`, `Str`, `Bool`) so missing, `null` and
  wrong-typed values fall back to the defaults.
- Numbers written to `realtimeData` are `float64`; `stats` counters are `int64`.
- Nothing on the scan path may block: `OnScan` observers enqueue without waiting, and command
  outcomes are followed in their own goroutines.
- Give each MongoDB call its own deadline; no client-level timeout (change streams).
- Repeating conditions are reported through a `jssecevents.Throttle`.

## Verification

- `go vet ./...` and `gofmt -l .` clean; `go test ./...` and `go test -race ./...` pass
  (`internal/engine` runs `examples/pump_station` and compiles `examples/tank_cleaning` and
  `examples/level_control`).
- With a disposable replica set: `JS_TEST_MONGO_URI=... go test ./internal/itest/`.
- `iec61131-runtime check --dir examples/<name>` reports OK for every example.

## Child DOX Index

None.
