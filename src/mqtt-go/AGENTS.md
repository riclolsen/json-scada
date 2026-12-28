# DOX: src/mqtt-go — MQTT Driver (Go)

## Purpose

Go MQTT 3.1.1 driver (`protocolDriver: "MQTT"`): values of topics (plain, JSONPath, scripts), OPC UA
PubSub (JSON and UADP, both directions, through a broker), files, published tags and commands. It is the part of `src/mqtt-sparkplug` that is not Sparkplug B,
which is in `src/sparkplugb-go`. The three are separate drivers.

## Ownership

- mqtt-go owns the driver, its tests and its `README.md` (the operator reference: configuration,
  addressing, JSONPath, scripts, publishing, commands, sessions, statistics, security events)

## Local Contracts

- **Language:** Go 1.26, module `mqtt-go`, `cmd/` + `internal/` layout, listed in `src/go.work`
- **Libraries:** `eclipse/paho.mqtt.golang` (client), `ohler55/ojg` (JSONPath), `dop251/goja` (scripts),
  `gopcua/opcua` (only `ua`: the binary types), replaced by the fork that `src/OPC-UA-Client-Go` uses: keep both at
  the same version
- **Names:** binary `mqtt-client(.exe)`, Supervisor program `mqttclient`, Windows service
  `JSON_SCADA_mqttclient`, process-manager key `MQTT`, environment prefix `JS_MQTT_`
- **Packages:**
  - `cmd/mqttclient` — entry point
  - `internal/drv` — CLI/config start-up, instance document, BSON and JavaScript number
    conversions, command expiry and ownership
  - `internal/clientapp` — `config.go` (keys), `topicfilter.go` (topics and JSONPath), `jsonvalue.go`
    (payloads, ordered JSON, types), `tls.go`, `connection.go` (sessions, brokers), `receive.go`,
    `script.go`, `opcua.go` (`ua-data` in `topics`), `pubsub.go` (`topicsPubSub`), `files.go` (GridFS), `autotag.go`, `publish.go` (ordered writer),
    `scangate.go`, `commands.go` (commandsQueue, change stream loop), `feed.go` (published tags), `pubsubout.go` (tags as OPC UA PubSub),
    `secevents.go`, `app.go`
  - `internal/uadp` — UADP messages of OPC 10000-14: decoder, chunks and encoder. No knowledge of tags
  - `src/go-common` via a `replace` directive
- **Compatibility:** configuration keys, object addresses, names of the created tags and published topics stay
  those of `src/mqtt-sparkplug`. Differences are listed in the README. `testdata/compat.json` has the results
  of its functions; regenerate it with `node compat.mjs` in `testdata` (needs the modules of
  `src/mqtt-sparkplug`). Paths that differ on purpose are in `differs` of `compat_test.go`.
- **Only the active node connects.** Do not add a standby session: the client ID would be used twice.
- **Receiving:** all the messages come through one handler, once whatever the entries they match, and one
  goroutine handles them in order. It alone uses the script context. Neither may wait for the database:
  values, files and new tags have their own goroutines.
- **Own messages:** the tags to publish are loaded before the first session. `feed.owns` drops what this
  connection publishes, or a wildcard would create tags for it.
- **Publishing:** the feed runs apart from the session, which takes all the tags and then the changes. The writes
  of `sourceDataUpdate` are filtered out in the server: they are most of the traffic of `realtimeData`.
- **OPC UA PubSub, receiving:** `pubSubIn` (metadata, chunks) belongs to the goroutine of `receive`, with limits, and is
  that of one broker session (`message.session`). UADP
  values are never taken with metadata of another major version, nor from a message with security. Lengths come from
  anyone: `uadp` checks them against the message, and `guard` turns a panic of the codec into an error.
- **OPC UA PubSub, publishing:** `outSets` is part of the feed, under its lock, and has the last value of each field, so
  no queue grows. Metadata goes before the first data of its version, and a version never goes back
  (`outSets.floor`). `pubSubLevel` never gives two names one level, and `build` skips a data set that has
  no writer yet. `due` publishes and clears nothing until the tags are loaded. The driver subscribes to its own
  metadata topics to clear the retained ones of data sets that are gone.
- **Commands** are claimed (`CommandStore.Claim`) before anything is done with them, and sent once, in the
  session they arrived in (`arrivedCommand`) and never in a later one. No type is assumed. The acknowledgement tells that the message was sent, never that it was received.
- **Scripts:** `compileScript` runs one with a top-level `let`, `const` or `class` as a block. Results leave the
  context as JSON. A script can be stopped, but is not contained: it is trusted configuration.
- **valueJsonAtSource** is always a text: the Go data processor takes nothing else.
- **Tag creation** is on its own goroutine with `loadMu` held, so that a reload does not miss a tag. The
  latest value waits in `pending`; `settle` writes it with `mu` held when the tag is bound, before a newer one.
- **Writes** to `realtimeData` filter by `_id` only: any other predicate loses the fast path of MongoDB. A
  reload marks the bindings that moved (`binding.gone`), whose queued values are dropped, and the tags are read
  again before writing after a failure.
- **Queues** have limits in count and bytes: values, values without a tag, files. Keep it so for a new one.
- **Suppressed points:** `scangate.go`, over `go-common/jsscan`. `publisher.put` offers the updates to the
  gate with `p.mu` held, so it comes before the locks of the gate.
- `TestReadmeNamesTheKeys`: every key `config.go` reads must be in `README.md`. New keys also go into
  the Admin UI cards, all locales, and `updateProtocolConnection` and the connection model of
  `src/server_realtime_auth`.

## Work Guidance

- Tests use the mochi-mqtt broker in the process, on loopback ports, and a store in memory

## Verification

- `go vet ./... && go test -race ./...`
- After a change in `internal/uadp`: `go test ./internal/uadp -fuzz FuzzDecode -fuzztime 30s`
- The tests have no MongoDB: after changing `MongoPoints`, `MongoTags`, `MongoFiles` or `MongoCommands` run the
  driver against a throwaway replica set and a broker

## Child DOX Index

None
