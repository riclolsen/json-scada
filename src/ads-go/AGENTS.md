# DOX: src/ads-go — Beckhoff ADS Client Driver (Go)

## Purpose

Go client of TwinCAT PLCs over ADS (`protocolDriver: "ADS"`) on
[go-ads](https://github.com/otfabric/go-ads). Polling and commands: no notifications, tag
creation, Secure ADS or security events, and no installer, Docker, process-manager or Admin UI
integration.

## Ownership

- ads-go owns the driver, its tests, `interop.sh` and its `README.md` (the operator reference: PLC
  preparation, configuration, addressing, data types, statistics)

## Local Contracts

- **Language:** Go 1.26, module `ads-go`, `cmd/` + `internal/` layout, listed in `src/go.work`
- **Library:** `github.com/otfabric/go-ads`, pinned in `go.mod`. It states that it was not tested on
  TwinCAT. Do not claim TwinCAT behaviour that was not tried.
- **Names:** binary `ads-client(.exe)`, environment prefix `JS_ADS_`
- **Packages:**
  - `cmd/adsclient` — entry point
  - `internal/drv` — CLI/config start-up, instance document, BSON and JavaScript number conversions
  - `internal/clientapp` — `config.go` (keys, defaults), `address.go`, `types.go` (PLC values to tag
    values), `connection.go` (bindings, start/standby, endpoints, back-off), `session.go` (dialing,
    meaning of errors), `reader.go` (one poller per AMS port: handles, types, reads), `publish.go`
    (ordered writer), `commands.go` and `encode.go` (command checks, values to bytes),
    `commandstore.go` (`commandsQueue`), `scangate.go`, `app.go` (start-up, redundancy, statistics)
  - `src/go-common` via a `replace` directive
- **One TCP connection per router.** A connection of JSON-SCADA is one router; runtimes are told
  apart by `protocolSourceCommonAddress`. `markSharedRouters` refuses a second connection to the
  same address.
- **Variables are read by handle**, never by a stored index group and offset: after a change of the
  program an old address can belong to another variable. Handles refused with 0x710 or 0x711, or
  answering another size, are opened again.
- **Sum commands are found out by asking** (`fallback.go`): a refusal, or silence from a device that
  never answered one, ends the session and the next uses single requests. go-ads takes the choice at
  dial time. Do not treat silence as a refusal once a grouped request has worked.
- **Only current bindings write** (`publisher.bind`): a read, queued update or held value of a binding
  that changed or went is dropped, or it could overwrite a newer value of the same `_id`.
- **A command is written at most once.** Claim before anything, check node, expiry, session and Run
  right before the write, never retry an unanswered write. Check the encoded length against the
  variable: a PLC can accept a shorter write. Each command opens its own handle. Tests count the
  writes at the server.
- **Never add a route to a PLC** and never fall back from `useSecurity` to plain ADS.
- `TestReadmeDocumentsEveryConfigKey`: every key `config.go` reads and every statistic must be in
  `README.md`. New keys later also go into the Admin UI, all locales, and the connection model and
  `updateProtocolConnection` of `src/server_realtime_auth`.

## Work Guidance

- Loopback tests use the simulated PLC of go-ads (`server` package)
- Keep the server table of the README in step with `interop.sh` and `interop_test.go`

## Verification

- `go vet ./... && go test -race ./...`
- `./interop.sh` (Docker) after changing how variables are opened, read or decoded

## Child DOX Index

None
