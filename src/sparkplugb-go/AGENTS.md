# DOX: src/sparkplugb-go — Sparkplug B Driver (Go)

## Purpose

Go Sparkplug B 3.0 driver (`protocolDriver: "SPARKPLUG-B"`) on
[go-sparkplugb](https://github.com/otfabric/go-sparkplugb): edge node, primary host application and
application, one role for each connection. Plain MQTT is in `src/mqtt-go`; `src/mqtt-sparkplug` has
both. They are separate drivers.

## Ownership

- sparkplugb-go owns the driver, its tests and its `README.md` (the operator reference: roles,
  configuration, addressing, values, commands, sessions, statistics, security events)

## Local Contracts

- **Language:** Go 1.26, module `sparkplugb-go`, `cmd/` + `internal/` layout, listed in `src/go.work`
- **Library:** `github.com/otfabric/go-sparkplugb`, pinned in `go.mod`. It is pre-1.0: review its
  changelog and the APIs used here before a bump. Do not update it with `go get -u`.
- **Names:** binary `sparkplugb-client(.exe)`, Supervisor program `sparkplugbclient`, Windows service
  `JSON_SCADA_sparkplugbclient`, process-manager key `SPARKPLUG-B`, environment prefix
  `JS_SPARKPLUGB_`
- **Packages:**
  - `cmd/sparkplugbclient` — entry point
  - `internal/drv` — CLI/config start-up, instance document, BSON and JavaScript number
    conversions, command expiry and ownership
  - `internal/clientapp` — `config.go` (keys, roles), `address.go` (addresses, topic filters),
    `tls.go`, `decode.go` (metrics to values, command values), `connection.go` (sessions, brokers),
    `receive.go` (host and application), `autotag.go`, `publish.go` (ordered writer), `scangate.go`,
    `commands.go` (commandsQueue, change stream loop), `feed.go` (points of an edge node), `edge.go`
    (session of an edge node, commands received), `secevents.go`, `app.go`
  - `src/go-common` via a `replace` directive
- **Compatibility:** configuration keys and object addresses stay those of `src/mqtt-sparkplug`.
  Differences are listed in the README.
- **Only the active node connects.** Do not add a standby session: the client and Sparkplug IDs would
  be used twice.
- **Host and application:** the library checks sequences; names, aliases and datatypes of the births are
  kept in `receiver`. `filteredTransport` subscribes to the filters of `topics`, always with all the
  message types, and drops the edge nodes of this system (`Connection.accepts`).
- **Addresses that two metrics share** (`births.shared`, `nodeState.shares`) are not received, and
  commands to them are refused.
- **No session before the first load** of the tags and the own edge nodes: without them the driver
  would create tags for what this system publishes.
- **Tag creation** is on its own goroutine with `loadMu` held, so that a reload does not miss a tag. The
  latest value waits in `pending`.
- **Commands** are claimed (`CommandStore.Claim`) before anything is done with them, and sent once. No
  field is defaulted. The acknowledgement tells that the command was sent, never that it was executed.
- **Edge node:** the feed runs apart from the session; a session takes births and changes from it.
  Every change is sent, in order; a call sends only what waited when it started, so that births and commands get their turn under load. Commands are resolved when they arrive (`Connection.arrived`), against
  the last birth that was sent (`feed.published`) and never the current tags: a host only knows the
  birth. They keep their time of arrival, for the expiry and as `timeTag` in `commandsQueue`. `AuthorizeCommand` always refuses, on purpose: the driver answers
  rebirths itself, with fresh values and all the properties, which a rebirth of the library loses.
- **Change stream of an edge node:** the writes of `sourceDataUpdate` are filtered out in the server.
  Keep it so: they are most of the traffic of `realtimeData`.
- **Suppressed points:** `scangate.go`, over `go-common/jsscan`. `publisher.put` offers the updates to the
  gate with `p.mu` held, so it comes before the locks of the gate.
- `TestReadmeNamesTheKeys`: every key `config.go` reads must be in `README.md`. New keys also go into
  the Admin UI cards, all locales, and `updateProtocolConnection` and the connection model of
  `src/server_realtime_auth`.

## Work Guidance

- Tests use the mochi-mqtt broker in the process, on loopback ports, and a store in memory

## Verification

- `go vet ./... && go test -race ./...`
- The tests have no MongoDB: after changing `MongoPoints`, `MongoTags`, `MongoCommands` or `MongoBdSeq`
  run an edge node and a host against a throwaway replica set

## Child DOX Index

None
