# DOX: src/s7-go — Siemens S7 Client Driver (Go)

## Purpose

Go S7comm client (`protocolDriver: "S7"`) on
[go-s7comm](https://github.com/otfabric/go-s7comm). There is no S7 server driver.

## Ownership

- s7-go owns the driver, its tests and its `README.md` (the operator reference: PLC preparation,
  configuration, addressing, data types, commands, statistics, security events)

## Local Contracts

- **Language:** Go 1.26, module `s7-go`, `cmd/` + `internal/` layout, listed in `src/go.work`
- **Library:** `github.com/otfabric/go-s7comm`, pinned in `go.mod`. It is pre-1.0: review its
  changelog and the APIs used here before a bump. Do not update it with `go get -u`.
- **Names:** binary `s7-client(.exe)`, Supervisor program `s7client`, Windows service
  `JSON_SCADA_s7client`, process-manager key `S7`, environment prefix `JS_S7_`
- **Packages:**
  - `cmd/s7client` — entry point
  - `internal/drv` — CLI/config start-up, instance document, BSON and JavaScript number
    conversions, command expiry and ownership
  - `internal/clientapp` — `config.go` (keys, defaults), `address.go` (absolute addresses),
    `types.go` (decode and encode), `planner.go` (joins tags into reads), `connection.go`
    (sessions, polling), `publish.go` (ordered writer), `scangate.go`, `commands.go`,
    `secevents.go` (events, identification, operating mode), `app.go` (start-up, redundancy,
    statistics)
  - `src/go-common` via a `replace` directive
- **Requests** go through `Connection.io`, one at a time, so that commands get their turn between
  the reads and values keep the order they were read in (`seq`).
- **Refused reads:** a block the PLC refuses is read again tag by tag. A tag is `refused` (read only
  on integrity cycles) or `alone` (never joined). One bad tag must not invalidate others, nor cost a
  request per poll.
- **No tag creation:** S7comm has no symbols. Do not add `S7` to the drivers with `autoCreateTags`.
- **Suppressed points:** `scangate.go`, over `go-common/jsscan`. `publisher.put` offers the updates to
  the gate with `p.mu` held, so it comes before the locks of the gate. Tags with their scan off stay
  in `tags` but not in `bindings` (`rebind`)
- **Commands** are claimed (`CommandStore.Claim`, `delivered` set atomically) before anything is done
  with them, and written once, never retried, in a single write request (`maxWrite`). Expiry, active node, term and session are checked
  again with `io` held, just before the write. No field is defaulted: a missing value, address or
  `timeTag` refuses the command. `commandsEnabled` defaults to `false`, which also blocks
  writes in the library.
- `keepProtocolRunningWhileInactive` is read from the instance document, not from the connection. With
  it, `startStandby` runs the connections at boot, publishing nothing until `Start`: the redundancy
  control calls `OnDeactivate` only for a node that was active.
- `TestReadmeDocumentsEveryConfigKey`: every key `config.go` reads, data type, statistic and
  security event kind must be in `README.md`. New keys also go into the Admin UI S7 card, all
  locales, and `updateProtocolConnection` and the connection model of `src/server_realtime_auth`.

## Work Guidance

- Tests use the library's in-process server on loopback ports, behind a relay that loses or refuses
  requests

## Verification

- `go vet ./... && go test -race ./...`
- `TestMongoClaim` runs only with `S7_TEST_MONGO` set to the URI of a throwaway MongoDB; run it
  after changing `Claim`
- The in-process server has no identification (SZL): check `identify` and `checkState` against
  Snap7's server or a PLC after changing them

## Child DOX Index

None
