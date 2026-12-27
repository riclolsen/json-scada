# DOX: src/bacnet-go — BACnet/IP Client Driver (Go)

## Purpose

Go BACnet/IP client (`protocolDriver: "BACNET"`) on
[go-bacnet](https://github.com/otfabric/go-bacnet). There is no BACnet server driver.

## Ownership

- bacnet-go owns the driver, its tests and its `README.md` (the operator reference: configuration,
  addressing, values, commands, statistics, security events)

## Local Contracts

- **Language:** Go 1.26, module `bacnet-go`, `cmd/` + `internal/` layout, listed in `src/go.work`
- **Library:** `github.com/otfabric/go-bacnet`, pinned in `go.mod`. It is pre-1.0: review its
  changelog and the APIs used here before a bump. Do not update it with `go get -u`.
- **Names:** binary `bacnet-client(.exe)`, Supervisor program `bacnetclient`, Windows service
  `JSON_SCADA_bacnetclient`, process-manager key `BACNET`, environment prefix `JS_BACNET_`
- **Packages:**
  - `cmd/bacnetclient` — entry point
  - `internal/drv` — CLI/config start-up, instance document, BSON and JavaScript number conversions
  - `internal/clientapp` — `config.go` (keys, defaults), `address.go` (object addresses),
    `units.go` (object types, engineering units), `values.go` (decode and encode), `connection.go`
    (socket, device search), `device.go` (session per device: integrity, COV, polling),
    `publish.go` (ordered writer), `autotag.go`, `commands.go`, `priority.go` (writes by other
    hosts), `secevents.go`, `files.go` (File objects for `go-common/jsfiles`), `app.go` (start-up,
    redundancy, statistics)
  - `src/go-common` via a `replace` directive
- **Values** are written as whole `sourceDataUpdate` documents in the order they were read
  (`nextSeq` before the request), so an older poll never overwrites a newer notification. The data
  processor applies `kconv1`/`kconv2`.
- **Suppressed points:** `scangate.go`, over `go-common/jsscan`. `publisher.put` offers the updates to
  the gate with `p.mu` held, so it comes before the locks of the gate. Tags with their scan off stay
  in `tags` but not in `bindings` (`rebind`)
- **Commands** are written once. `client.WithTransactionOptions` retries apply to reads only; an
  unconfirmed write is reported as such. Expiry, active node and session are checked again just
  before the write. `commandsEnabled: false` also blocks writes in the library.
- **File transfer** adds the atomic file services to the client only when enabled, the write one
  only with `allowSend`. It reads properties itself: `device.read` belongs to the device goroutine.
- **Present value writes** go through `device.writeStarts`, or the priority check reports the
  driver's own command as a write by another host.
- **BBMD events** depend on the text and fields of go-bacnet's `foreign_device` diagnostics, which
  may change: compare them with `secForeignDevice` when the library is updated.
- **Tags** are created by the active node only.
- `TestReadmeDocumentsEveryConfigKey`: every key `config.go` reads and every security event kind
  must be in `README.md`. A changed default, statistic or command result is a README change in the
  same commit. New keys also go into the Admin UI BACnet card, all locales, and
  `updateProtocolConnection` and the connection model of `src/server_realtime_auth`.

## Work Guidance

- Tests use an in-process device on loopback ports and must not send broadcasts

## Verification

- `go vet ./... && go test -race ./...`
- Broadcast discovery, BBMD and routed devices are not covered by the tests: check them on a real
  network after changing `connection.go`

## Child DOX Index

None
