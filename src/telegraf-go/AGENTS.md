# DOX: src/telegraf-go — Telegraf Driver (Go)

## Purpose

Driver `protocolDriver: "TELEGRAF"`: ingestion of the JSON batches of the stock Telegraf HTTP output, from
managed children or from external agents, and publication of tags through Telegraf outputs. It replaced the UDP `telegraf-listener`. Packaged; qualified on Linux x86-64 only.

## Ownership

- telegraf-go owns the driver, its tests, the options schema, the input catalog and its `README.md`

## Local Contracts

- **Language:** Go 1.26, module `telegraf-go`, `cmd/` + `internal/` layout, listed in `src/go.work`; `src/go-common` via
  a `replace` directive. The Telegraf agent is never imported into the binary
- **Names:** binary `telegraf-manager(.exe)`, program `telegrafmanager`, process manager key
  `telegraf_manager` (automatic start). Built by `platform-linux/build.sh`, the Windows build scripts, both Dockerfiles and `compile-docker`
- On first boot the manager waits for its instance document before opening listeners or collecting
- **The server has a copy of the validation** (`server_realtime_auth/app/services/telegraf/config.js`) and reads
  `catalog.json` and `policy.json` of `internal/catalog`, a folder that deployments copy. Change both sides and add the case to `testdata/validation.json`, which both test suites run
- **Packages:** `cmd/telegrafmanager` (entry), `internal/catalog` (input profiles `catalog.json`, and `policy.json`),
  `internal/plugins` (`policy.go` what may be used of any plugin, `describe.go` parser of the samples of `telegraf config`),
  `internal/tagfeed` (tag values for the outputs),
  `internal/config` (options and connection documents), `internal/mapping` (batch decoding, identity, types,
  `sourceDataUpdate`; no I/O), `internal/render` (TOML of the shared child, `plugin.go` of a connection with its own), `internal/child` (executable, checks,
  supervision, `Once` for previews), `internal/preview` (rows of a sample), `internal/selfcheck` (`check-telegraf`), `internal/secrets` (the secrets file of the host and its values), `internal/gateway` (listeners and status codes), `internal/store` (bindings, creation, conditional
  writes, scan suppression), `internal/manager` (instance; `ownership.go` generation and watchdog, `live.go` set in force and revocation,
  `apply.go` configuration following, `units.go` one unit per `telegraf` process, `collector.go` child of a unit, `preview.go` preview jobs,
  `plugins.go` questions of the server about plugins (`telegrafPluginJobs`), `manager.go` wiring and statistics)
- `tools/load` is the load generator of the published limits; not packaged, TEST databases only
- The limits, recovery times and support table of `README.md` are measurements: change them only with a new run
- **Nothing is collected or written without a confirmed generation.** `confirmLimit` must stay well below the
  takeover time of `jsredundancy`
- **A set in force is replaced, never changed.** Only revocations take effect without a new revision, and a requested
  revision waits while a later edit is only saved
- **The child's batches use the connections its file was made of** (`plan.bound`, `Manager.collecting`), not the set
  just applied; statistics, flushes and timeouts follow them. They are
  refused once the connection is not managed in the set in force
- **A failure may pass:** `collector.go` tries what it left out or gave up again every `retryPeriod`, and never stops a
  running child for it
- **No point is created without its stored, enabled connection** (`Store.configured`): the server deletes the connection
  before its points
- **2xx only after confirmed writes.** A batch that may not be stored gets 429 or 503
- **Writes are conditional** on `ownerGeneration` and `collectorTimeTag`; after creation the driver writes only
  `sourceDataUpdate` of a point, and `invalidDetectTimeout` while it still equals `telegrafAutoTimeout`
- **A held value was acknowledged:** it stays in the store until a write is confirmed or a newer owner exists
- **The redundancy cycle must not wait** for a session, a child or a write lock: callbacks only signal
- Tokens of a launch live in the child environment only, never in the file or the logs
- Telegraf expands `$NAME` anywhere in its file, so the renderer refuses `$` in the settings of a profile and passes
  a text with `$` of any other plugin as an environment variable
- **Point identity is permanent.** A change of a golden file in `internal/mapping/testdata` renames or retypes
  points of running systems
- **`timeTagAtSource` stays null** for collector times: both data processors would take it as a device event.
  Collector time and owner are `sourceDataUpdate.collectorTimeTag` and `ownerGeneration`
- **Unsupported settings are errors.** No setting may take a command, a data file or raw TOML. With a `config` Telegraf
  itself knows the settings: it refuses unknown ones, and `policy.json` refuses plugins that run commands or use files,
  settings that name such, settings the driver owns and credentials in plain text. Review the policy against the plugin
  list of each new Telegraf version (`TestEveryPlugin` renders them all)
- **Only catalog inputs share a child** (unit 0). Any other plugin may end the process, so its connection has its own
- **The settings of plugins are read from the executable, never kept in the repository**
- An output reads `realtimeData` when Telegraf asks for it: no change stream, nothing while it does not run. Commands
  are never published, and a preview sends nothing
- `schema/options.schema.json` and `catalog.json` are what the UI is built from: `TestSchemaDrift` compares
  names and enums with the code, so change them together
- Passwords never appear in errors or logs. `telegraf` quotes connection strings in its errors, so every secret and
  its password are redacted from its output and from `config check`
- **Credentials of inputs stay on the host.** A connection names a secret; the value reaches the child only as an
  environment variable. For a profile a secret is the whole destination. The settings of any other plugin only get
  entries of the form `{"value": …}`, which the host administrator made for them, as the database has their address
- **A preview writes no point, value or command:** bindings are only read (`store.Inspect`), a managed one has its own
  gateway, token and configuration, and only its job document is written. `telegraf --once` ends with 0 when the device
  is unreachable, so the result is judged by the metrics and `E!` lines
- A managed input that cannot reach its target must not end `telegraf` (`mongodb`:
  `disconnected_servers_behavior = "skip"`), as that stops all inputs

## Work Guidance

## Verification

- `go vet ./... && go test -race ./...`; `GOOS=windows go vet ./...` for `internal/child`
- With a server and the stock agent: `JS_TG_TEST_MONGO=<uri> JS_TELEGRAF_BIN=<absolute path> go test ./...`
- After a change to ownership, apply or the child: two managers on one replica set, kill and freeze the active one
- After a change to the render output: `go test ./internal/render -run TestGolden -update` and review
- After a change to decoding or mapping: `go test ./internal/mapping -run '^$' -fuzz FuzzDecodeAndMap -fuzztime 30s`

## Child DOX Index

None
