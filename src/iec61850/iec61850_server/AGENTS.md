# DOX: src/iec61850/iec61850_server — IEC 61850 MMS Server Driver (Go)

## Purpose

Pure-Go IEC 61850 MMS server driver (IEC 61850-90-2 gateway) for JSON-SCADA. Replaces the C# driver
that lived in `src/iec61850_server`: same `protocolDriver` name (`IEC61850_SERVER`), same connection
document, same model layout and object references, no native library dependency.

## Ownership

- iec61850/iec61850_server owns the Go implementation of the IEC 61850 MMS server driver
- The C# driver remains the behavioural reference. It was removed from the tree in commit
  `8a3f80de`; read it with `git show 8a3f80de^:src/iec61850_server/<file>`
- `../iec61850_client` is the Go client driver and the natural loopback partner

## Local Contracts

- **Language:** Go 1.26, module `iec61850_server`, flat `package main`
- **Library:** `github.com/dscsystems/go-iec61850` v0.12.0 (pure Go, GPLv3) — **pin the version**,
  the API is pre-v1, and keep it in step with the client driver
- **Binary:** `iec61850_server(.exe)` in `bin/`, as `platform-windows/build.bat` and
  `platform-linux/build.sh` build it
- **Files** (one per C# file, to keep them diffable):
  - `main.go` — startup, instance/connection loading, the 1 Hz lifecycle loop (← `Main.cs`)
  - `config.go` — documents, permissive BSON decoding, MongoDB connect (← `Common_srv_cli.cs`)
  - `points.go` — the realtimeData selection query
  - `cdc.go` — common data class wrappers over `model.NewDataObject`, plus `LastApplError`
  - `model_builder.go` — LD/LN/GGIO layout, sizing bounds, data sets, report controls (← `ModelBuilder.cs`)
  - `manifest.go` — the tag → object reference manifest
  - `server.go` — server creation, connection events, allow-list, start/stop
  - `change_stream.go` — realtimeData watch (← `MongoChangeStream.cs`)
  - `update_loop.go` — batched model updates and quality mapping
  - `controls.go` — control handler and the commandsQueue inserter (← `ControlHandlers.cs`)
  - `stats.go` — instance keep-alive and connection statistics (no active/standby arbitration)
  - `tlsconf.go` — server-side TLS
  - `selftest.go` — synthetic model, no MongoDB (← `SelfTest.cs`)
  - `secevents.go` — security events (library dispatcher, driver detections) and client identification (`stats.peerIdentity`)
  - `secevents_map.go` — go-iec61850 `secevent.Event` → `secEvents` document; identical in `../iec61850_client`, change both together
- **Build:** `go build -ldflags="-s -w" -o ../../../bin/iec61850_server`
- **Config:** `conf/json-scada.json` plus MongoDB documents; CLI `<instance> <logLevel> <configFile>`
- **Connection stats:** `stats.isConnected` = at least one MMS client association open (`OpenConnections() > 0`); with `peerIdentification` also `stats.peerIdentity` (`clients`, `known`)
- **Security events:** the package variable `sec` (`secState`, nil in tests and self-test) is created in `main` before `NewGateway`; the server gets its dispatcher with `server.WithCyberEventSink`, Info-level library events are not stored. Driver detections: allow-list rejections, refused client certificates (`withCertEvents` wraps the verifier per handshake through `GetConfigForClient`, for the client address), refused/flooding/unnecessary controls, MAC / ACSE identity / certificate changes per client IP (seeded from `stats.peerIdentity.known`). `opened` registers the session in `open` at once; the identification goroutine replaces it only while the same `sessionId` is still open. Unnecessary-control checks compare a supervised value older than the control's receipt (`cmdCheck.at`). Shutdown: `gw.Stop`, `sec.close`, then cancel so the writer stores what is queued

## Work Guidance

- The C# driver is the specification. Object references, data set composition and report control
  block names must stay identical, so a client cannot tell the two apart. Explain an intentional
  difference in a comment where the code diverges, and in `README.md` when an operator would notice
  it — never diverge silently.
- Data sets use **DO-level FCDAs** (`GGIO1$ST$Ind1`), so a report entry carries value, quality and
  timestamp as one structure. This needs library ≥ v0.2.3, where `reporting.go:memberChanged`
  matches a member against changes below it as well as above.
- The model is built once and `server.New` is called once: it materialises report control blocks
  into the model, so a second call would duplicate them. `Gateway.Stop` is therefore final (the
  library's `Close` shuts a server down for good) and the process exits after it; only a failed
  bind is retried, by calling `Start` again.
- The node is always active: an MMS server is a passive listener, so there is no active/standby
  arbitration. The 1 Hz loop in `main.go` starts the server and retries the bind if it fails.
- The control handler runs on the connection's goroutine, holding the server's model write lock:
  it must not block, and must never call `Update` or `Read` on the server (deadlock). Commands are
  queued and inserted by a separate goroutine. Its security events only queue (`controlRefused`,
  `controlReceived`); the unnecessary-command check reads MongoDB in `checkLoop`, and the client
  identification (MAC lookup may run a command) runs in a goroutine of its own.
- `watchRealtimeData` re-reads every point (`resyncPoints`) each time the change stream opens:
  events missed while it was closed are never delivered.
- The control handler refuses a control flagged test (`Blocked-by-mode`): there is no test mode to
  run it in, and the queued command would act on the real device.
- `password` is the passphrase of the private key (`loadKeyPair`), as in the C# driver — not an
  ACSE password.
- `MaxRcbCopiesPerDataSet` is `MaxRcbPerLLN0 / 2`: a logical device may hold a status and a
  measurand data set, and both families of blocks must fit `LLN0`. This is the one sizing bound
  that differs from the C# driver (it allowed 4).
- If `Serve` returns while the gateway is not stopped, the listener is closed and marked down so the
  1 Hz loop binds a new one; initial values are applied only on the first start.
- Values are only ever written through `Update`, which is what drives reporting. A client must
  never change a status point: library ≥ v0.6.6 refuses a forged operate (`LN$CO$DO$Oper`) of an
  object that has no `Oper`, which older versions wrote into its `stVal`.
  `TestLoopbackForgedControlOfStatusPointIsRefused` pins it.

## Verification

- `go test ./...` — security events (allow-list, identification, stored identity, controls, refused
  client certificate: `secevents_test.go`), model builder, update path, command documents, and a loopback run against the
  library's own client (no MongoDB or device needed)
- `go vet ./...` and `go test -race ./...`
- Independent check: `bin/iec61850_server selftest 10102` then, from the library module,
  `go run ./cmd/ied-client -addr 127.0.0.1:10102 test` — every applicable check must pass
- End-to-end: seed a connection, run against MongoDB, and browse with the Go client driver
