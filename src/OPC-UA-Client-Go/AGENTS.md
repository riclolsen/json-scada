# DOX: src/OPC-UA-Client-Go — OPC UA Client Driver (Go)

## Purpose

Pure-Go OPC UA client driver for JSON-SCADA, and its only OPC UA client. It replaced the former
C# driver (`src/OPC-UA-Client`, removed from the repository): same `protocolDriver` name
(`OPC-UA`), same configuration documents, same MongoDB semantics, no .NET runtime dependency.

## Ownership

- OPC-UA-Client-Go owns the Go implementation of the OPC UA client driver
- Behaviour is matched to the former C# driver (`parity:` comments); no C# source remains to compare against
- `src/go-common` owns the shared plumbing (config, logging, MongoDB access, redundancy, tag and
  `sourceDataUpdate` defaults); this driver owns everything OPC UA specific
- `README.md` is the **user guide**, complete without any other document; `DEVIATIONS.md` is the
  developer reference for how this driver differs from the C# one and how that was verified

## Local Contracts

- **Language:** Go 1.26, module `opcua-client`, flat driver `package main` plus the benchmark command
- **Library:** `github.com/gopcua/opcua` v0.9.5 (MIT, pure Go), replaced in `go.mod` by the
  `github.com/riclolsen/opcua` fork at a pinned commit of its `main` (the gopcua module path is
  kept, so imports do not change): it adds the `secevent` package, `opcua.SecurityEventHandler`,
  `Client.RemoteMAC` and stricter secure channel checks. **Pin the commit**, the API is pre-v1;
  bump it with `go mod edit -replace github.com/gopcua/opcua=github.com/riclolsen/opcua@<commit>`
  and `go mod tidy`. Keep the `require` version and `LibraryVersion` (`config.go`) aligned with
  the upstream release contained in the pinned commit. Plus `software.sslmate.com/src/go-pkcs12` for `.pfx` files, and the local
  `src/go-common` module (a `replace` in `go.mod`, so the driver builds only inside the repository).
- **Binary:** `opcua-client(.exe)` — the name the platform service files and the process manager
  use; do not rename it.
- **Files** (one per C# file where possible, to keep them diffable):
  - `cmd/opcualoadgen` — loopback OPC UA variable simulator and HTTP rate control for the [realtime benchmark](../benchmark/README.md)
  - `main.go` — startup, instance and connection loading, tag preload (← `Program.cs`)
  - `startup.go` — banner, command line and configuration-file policy
  - `config.go` — the connection document and its runtime state (← `Common_srv_cli.cs`)
  - `security.go` — certificates, PKCS#12/PEM loading, self-signed generation, the UA XML subset
  - `session.go` — endpoint discovery and selection, client options, connect/retry loop
    (← `ConsoleClient()`)
  - `browse.go` — address space walk (← `BrowseFullAddressSpaceAsync`); `refEntry.Parent` links a
    property to its variable
  - `autotag.go` — the autoCreateTags read pass, browse-path splitting, unit and range properties
    folded into the parent's tag (`metadataProps`, never tagged)
  - `subscribe.go` — subscriptions, the notification pump (← `OnNotification`), per-item flood cap
  - `diagnostics.go` — per-session/per-subscription server diagnostics, never tagged or monitored
  - `uaconv.go` — value conversion (← `ConvertOpcValue`)
  - `mongo_update.go` — acquired-value queue and bulk writer (← `MongoUpdate.cs`)
  - `scangate.go` — the gate of the suppressed points (`go-common/jsscan`), inside `enqueueValue`, and the monitored items of the points with their scan off (`syncScan`)
  - `mongo_write.go` — ordered delivery with replay guard, invalidation of a point without a value
  - `tags_creation.go` — automatic tag documents (← `TagsCreation.cs`)
  - `mongo_commands.go` — command change stream and dispatch (← `MongoCommands.cs`)
  - `command_guard.go` — command value validation and active-term ownership
  - `commandconv.go` — checked numeric conversion of command values (rounding, range, JSON arrays)
  - `files.go` — `FileType` objects for `go-common/jsfiles`, by method calls; tested against a session in memory (`files_test.go`)
  - `redundancy.go` — active/standby arbitration (← `Redundancy.cs`), connection stats
  - `secevents.go` — security events (`secEvents`) and the server's identity
    (`stats.peerIdentity`): the library event handler, identification, command and node checks
  - `robustness_test.go` — session health, rediscovery, typed commands, writer drain
- **Tests:** `*_test.go`, plus `testdata/*.golden` — change-detectors for the auto-created tag
  document and the `sourceDataUpdate` write. Regenerate only deliberately:
  `go test -run TestGoldenTagDoc -update`, then review the diff.
- **Build:** `go build -ldflags="-s -w" -o ../../bin/opcua-client`
- **Config:** `conf/json-scada.json` plus MongoDB documents; CLI `<instance> <logLevel> <configFile>`
- **Platform integration:** `opcua_client.ini` supervisor units (`platform-rhel`,
  `platform-ubuntu`), the `JSON_SCADA_opcuaclient` WinSW service (`platform-windows`), and the
  single `OPC-UA` entry (no variants) in
  `src/server_realtime_auth/app/services/process-manager/driver-catalog.js`
- **Connection stats:** `updateConnectionStats` (`redundancy.go`) writes `stats.isConnected` = session state `opcua.Connected` for every connection, `stats.peerIdentity` when the connection has one, and the fields of the suppressed points (D50); the C# parity heartbeat (`nodeName`, `timeTag`) is otherwise unchanged

## Work Guidance

- Behaviour of the former C# driver is the specification; its quirks are reproduced on purpose
  and marked `parity:` in comments. Intentional differences are numbered (D1 to D51) and listed in
  `DEVIATIONS.md`, each marked `deviation Dn` at its code site — add to that list
  rather than silently diverging.
- Keep `README.md` true. It states behaviour to users (defaults, `cancelReason` values, the topic
  rules, the type table, the log lines). A change to any of those updates it in the same change.
- Command numeric conversion lives in `commandconv.go` and is pinned to the .NET driver by
  `testdata/csharp_convert.golden`, measured with `testdata/csharp_convert_probe.cs.txt` on .NET 8.
  Never go back to plain Go casts for a command value: they wrap silently. If the .NET behaviour
  needs re-checking, regenerate the golden with the probe rather than editing it.
- Only `sourceDataUpdate` is written for data; never tag `value`, alarms or history. Always replace
  the whole subdocument: the data processor ignores dotted-field updates of it.
- Every path to `Write`/`Call` checks `commandValue` and `stillOwned(term)` (D43, D44). Never read
  a command value with a default.
- The idle writer blocks on `dataReady` (D49): queue values only through `enqueueValue`, and do not
  reintroduce a polling sleep, it adds directly to the latency of every value.
- Only the active node writes `realtimeData` (D9). Writes go through `deliver`: acknowledged,
  ordered, numbered with `stampSequence` (D46).
- All numbers written to MongoDB must be Go `float64` so they land as BSON doubles.
- A subscription notification carries only a `ClientHandle`, never the node id. The driver owns
  the handle → item map (`OPCUAConnection.handles`); for a preconfigured tag the item's `NodeID`
  must be the **verbatim** `protocolSourceObjectAddress` string, never a re-rendered `ua.NodeID`,
  or the update filter stops matching and the tag silently goes stale.
- `gopcua` option order matters: the `Auth*` options create the user identity token and
  `SecurityFromEndpoint` only fills in its `PolicyID`, so `SecurityFromEndpoint` must come last.
  Reversed, every connection silently authenticates anonymously.
- Never read connection state through `opcua.StateChangedCh`: the client sends to that channel
  synchronously and a slow reader stalls the client. `StateChangedFunc` may only log and
  notify the `identifySignal`, which never blocks.
- `ua.StatusCode` has no `IsGood`; use `statusIsGood` (severity bits 30-31).
- The notification pump starts before monitored item creation and never waits for the MongoDB writer. Each subscription carries up to 10,000 data items plus the heartbeat. Its first valid value per handle bypasses the 50,000-entry queue threshold. Subsequent notifications still count toward overflow and flood limits.
- Stream projected tag documents during preload. Use the preloaded BSON `_id` for indexed value writes, retaining the connection, verbatim object address and supervised origin in the filter. Newly discovered nodes continue to use the source filter until preloaded.
- Everything a session starts (the pumps) runs on the session context created in `connectionLoop`
  and ends with it; never start per-session goroutines on the process context.
- Discovery that does not complete is never published (D18, D27): return an error and let
  `connectionLoop` rebuild. `setupSubscriptions` errors rebuild too, at most `maxSetupFailures` times.
- `watchClient` ends a session on state loss, a pump-reported subscription error, or silence
  (`sessionHealth`, D28); the heartbeat item uses the reserved client handle `heartbeatHandle`.
- **Security events** (`secevents.go`): the library handler (`opcua.SecurityEventHandler`) runs on
  the protocol goroutines, so it only filters, throttles and queues. Identification runs on the
  session context in `identifyLoop`, triggered by a non-blocking signal from `StateChangedFunc`
  on every `Connected` (the client reconnects by itself) and once after `connectOnce`. The MAC
  history is the driver's `connSec.changes`, seeded from `stats.peerIdentity`: the library's
  own lives in one `opcua.Client`, which `connectionLoop` rebuilds, so its `connection.mac_changed`
  is stored only when the driver's history agrees it is new. With `peerIdentification` off no
  identity is stored, events carry no peer IP (the secEvents writer would look up its MAC), and
  the handler goes on a `opcua.DefaultDialer()` with `Events` and no `MACs`, so connecting does
  no lookup; the fork's `uacp.Conn.Emit` still looks one up for a connection's first event, which
  only a library option could stop.
- Each `opcua.Client` has its own `identifySignal` (built in `connectOnce`, notified by its
  `StateChangedFunc`); `identifyLoop` publishes a result only while the signal's generation is
  the one it read under, so a superseded or cancelled read is discarded. History keys are per
  configured endpoint URL (`field|url`) and the MAC per IP (`mac|ip`): failover between
  `endpointURLs` must not look like a change or a restart.
- Command auditing never delays or outlives a command: the expiry is checked again right before
  `Write`/`Call`, method classification (`classifyMethod`, cached per connection) runs in a
  goroutine after the call, and `valueString` is never put in an event. A bad service result
  arrives as a `ua.StatusCode` error (`serviceStatus`); transport statuses are not refusals.
- Before `reloadConnectionTags`, wait for the writer with `waitWriterIdle` (D29); `main` waits for
  the connection loops on shutdown (D32).

## Verification

- `go test ./...` — conversions, tag documents (including the golden files), browse paths, topic
  matching, command conversions, discovery backoff, security events and server identification
  (`secevents_test.go`), and loopback runs (browse, autotag, unit and range in
  `engmeta_test.go`, subscribe, write, identify) against an in-process gopcua server. No MongoDB or
  device needed.
- `go vet ./...` and `gofmt -l .` must be clean.
- `go test -race ./...` must be clean: any race it reports is real.
- End-to-end: seed an instance and connection, run against a real server, and diff the resulting
  `realtimeData` documents against the C# driver's, allowing for the deviations in `DEVIATIONS.md`.
  The runs already done, with servers and numbers, are recorded there.

## Known gaps in the test harness

The in-process gopcua server is not a full OPC UA server. It does **not**:

- link custom namespaces under the standard `ns=0` Objects folder, so a browse from
  `ObjectsFolder` cannot reach them — tests browse the namespace's own Objects node instead;
- implement the `Call` service (`MethodService.Call` returns `BadServiceUnsupported`), so the
  method command path can only be verified against real equipment;
- synthesize inverse hierarchical references — the test tree adds them explicitly.

None of these are driver defects; do not "fix" the driver to work around them.
