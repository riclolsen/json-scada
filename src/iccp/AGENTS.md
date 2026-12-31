# DOX: src/iccp — ICCP TASE2 Protocol Drivers

## Purpose

ICCP (IEC 60870-6 / TASE.2) client and server protocol drivers for JSON-SCADA, written in Go. Provides interoperability with utility control center systems using the ICCP/TASE.2 standard.

## Ownership

- iccp owns the ICCP client and server implementations
- The tase2 subdirectory contains the TASE2 library dependency
- Interop boundaries: MongoDB change streams (in), real-time data events (out)

## Local Contracts

- **Language:** Go (1.26+, per `go.mod`)
- **Dependencies:** `go.mod` / `go.sum`
- **Build:** `GOWORK=off go build` in component directories
- Sub-projects:
  - `iccp-client/` — ICCP TASE.2 client driver
  - `iccp-server/` — ICCP TASE.2 server driver
  - `tase2/` — TASE.2 communication library (closed source, 100% native Go)
- Configuration via the central `json-scada.json` or environment variables
- Uses MongoDB Go driver for database access, and `src/go-common` (`jssecevents` for the security events, `jstls` for certificate pinning; `replace ... => ../../go-common`, so the drivers build only inside the repository)
- The prebuilt binaries (`iccp-client.exe`, `iccp-client-linux-amd64`/`-arm64` and the server equivalents) are committed on purpose: `tase2/` is closed source and not part of this repository, so these binaries are what installers ship (`go-check.sh` builds with `-o /dev/null` so it never overwrites them). Rebuild and commit them after a driver or `tase2` change
- `iccp-client` and `iccp-server` are intentionally commented out of `src/go.work`; build and test them standalone with `GOWORK=off`
- Each module resolves the library through `replace github.com/riclolsen/tase2 => ../tase2`. For tests and installer builds, check out the private `github.com/riclolsen/tase2` repository at the tag named in both `require` lines (`v0.5.10`) under `src/iccp/tase2/`.
- **TLS:** `setupTLS` (`tlsconf.go` of each module) uses the library's `EnableTLS`, and with `allowOnlySpecificCertificates` its own `tls.Config` that accepts only `peerCertFilesPaths`. A pinning without certificates is refused, never dropped. Refusals are `*tls.CertificateVerificationError`, so the library reports `tls.cert_rejected`
- **Connection stats:** `stats.isConnected` — client: written true on association and every stats tick, false on connect failure and after disconnect (`updateConnectionStats`); server: at least one association open (`statsDocument`)
- **Suppressed points:** `iccp-client/scangate.go`, over `go-common/jsscan`; one gate per `connRuntime`, used with `r.mu` held (`publish`, `flushHeld`, `invalidate`). `invalidate` skips points with their scan off, or it would write over their blocked mark
- **Startup:** each driver starts its goroutines, listeners and associations once, after the first successful MongoDB connection; a failed ping afterwards is only logged (the MongoDB driver reconnects, each loop retries its own operations). Never re-run startup on a lost ping: it duplicates writers, watchers and associations
- **Security events:** `secEvents` through `jssecevents` (`secWriter`, started in `main`; nil in tests, which capture with `jssecevents.NewWriter` and read `C()`). Library events come from a report-only `tase2.DefaultSecurityPolicy` whose sink maps them with `toSecDoc` (`secevents_map.go`, identical in both modules: change both together); routine info-severity library events are not stored. Driver kinds (`peer.identified`, `peer.identity_changed`, `cmd.unnecessary`, `cmd.object_unknown`, `cmd.wrong_type`, `access.tag_unknown`) are classified in `driverKinds`
  - Client (`secevents.go`, `connSec` per connection): one `iso.Security` shared by the connection's successive endpoints (`attach` before `Connect`); `conn.dial_failed` throttled to one per 10 min (reset by a working association); identification on every association when `peerIdentification` (default true): MMS Identify (fallback VMD variables), `TASE2_Version`, `Supported_Features`, `Bilateral_Table_ID` of mapped domains, written as `stats.peerIdentity` by `updateConnectionStats`; polls use `ReadMultipleResults` so a refused point is reported once per association; commands go through `sendCommand`: SBO tags `selectControl` first on the same association; before the select and before the write it checks `commandExpiry` and `stillOwner(epoch)` (`deactivations` read when the command arrived); `commandToDataValue`/`adaptCommandValue` refuse numbers the type cannot hold instead of converting them; `writeCommand`/`writeResult` accept only one explicit success result (else `errWriteIndeterminate`), keep the `DataAccessError`, and refusals are classified by `classifyCommandError`; with `peerIdentification` off no identification request is sent
  - Server (`secevents.go`, `srvSec` per listening connection): the policy is set on the listener before `Listen`, `ipAddresses` become `AllowedPeers` (reported, never refused); `opened`/`closed` from `serveClientCallbacks` keep `stats.peerIdentity` (`clients`, `known` ≤ 64 IPs); handler refusals are reported by the driver with the reason (`checkCommandTarget`), so the library's `cmd.rejected` reason `handler` is dropped; `forwardCommand` refuses non-numeric values for analog/digital tags and stamps `originatorIpAddress`
  - Stored identities seed `netpeer.DefaultCache()`, so the library reports MAC and certificate changes across restarts; the driver itself compares only the identity keys (client) and the ACSE identity per IP (server)
- **Redundancy:** `isActive`/`keepRunningWhileInactive` are `atomic.Bool`; `protocolRunning()` = active or `keepProtocolRunningWhileInactive`. Client: associations only while `protocolRunning()`, data written (`connRuntime.publish`) and commands sent only while active, and only commands received since the last deactivation. Server: associations refused (closed at accept) and aborted while not `protocolRunning()`, same rule for commands

## Work Guidance

- ICCP uses the TASE.2 MMS protocol — be familiar with IEC 60870-6 standards
- The TASE2 library is closed source; treat as an opaque dependency
- Client side: initiate connections to remote ICCP servers
- Server side: accept connections from remote ICCP clients
- Both sides: support TCP/TLS transport
- Follow Go idioms: `error` returns, `context.Context`, idiomatic naming
- Use the exported `tase2` quality constants (`QualityValid`/`QualityHeld`/`QualitySuspect`/`QualityInvalid`, `SourceTelemetered`/`SourceCalculated`/`SourceEntered`/`SourceEstimated`) instead of literal strings; decoded values only ever use the canonical names, while legacy spellings such as `questionable`, `substituted` and `process` are accepted on encode only and will silently fail to match on decode
- Time stamps: the server publishes indication points as IEC 60870-6-802 Ed.2 `*QTimeTagExtended` types (`TimeStampExtended` = GMT seconds + milliseconds, UTC) stamped from `timeTagAtSource` (current time without one), with TimeStampQuality invalid unless it is a source time with `timeTagAtSourceOk`; the client ignores flagged time stamps and reads every time stamp through `DecodedPoint.Time()` plus `hoursShift`. Never use the deprecated `TimeTagNow`/`TimeTagFrom` (legacy milliseconds since local midnight) — `TimeStampFrom` is the second-resolution form
- Listening: tase2 binds passive endpoints to loopback unless `Endpoint.SetListenAddress` says otherwise; the server must always set it from `ipAddressLocalBind` via `parseLocalBind` (empty host = all interfaces `0.0.0.0`, port default 102) before `Listen`
- Logging: each driver's `logger.go` routes all library output (`iso`/`mms`/`tase2`) into `LogMsg` levels via `configureTASE2Logging` (call at startup) and `tase2LogHandler(conn.Name)` (set on every endpoint before `Listen`/`Connect`); library Error/Info/Debug map to driver levels 0/2/3; the driver level is read from library goroutines, so access it only through `currentLogLevel()`/`setLogLevel()` (atomic), never a plain variable
- Server statistics and events live in `iccp-server/stats.go`: `serveClientCallbacks` is the only `ServeClients` wiring (used by `main` and the loopback test); per-association `Server.Stats()` are summed per connection, ended associations folded in by the post-disconnect hook, and published to `protocolConnections.stats` every 10 s; the server event observer records peer identity and logs events
- Server data model: `buildModel` is the only model builder (used by `main` and the tests). Domains are `group1` sanitized like point names (`domainNameOf`); compare topics to domains only through `topicAllowsDomain`. Name collisions keep the first tag by name. Command tags are control points only when some commands-enabled connection covers the domain. Change-stream values go to `DataModel.UpdateOnlineValue` (model stays current with no client; every attached server is notified), never to per-server updates. `queuePointChange` coalesces them for one second, except a digital state change, applied at once under the same lock as the flush
- Server commands: operate, write-data and select handlers are always registered and gated by `commandTarget` (commands enabled, node running, topic, live `commandBlocked`); an unregistered handler would make the library acknowledge and drop the command. Digital command tags are `ControlTypeCommand`, all others `ControlTypeSetpoint` typed by `convertToDataValue` (Float32 by default), so fractional setpoints survive. Command values go through `commandNumber` (trimmed numeric strings, finite only); the queue insert is `queueCommand` (stubbed in tests) and its failure is a driver `cmd.rejected`; the unnecessary-command cutoff is the time the operate handler was entered (`commandOrigin.received`)
- Client values: ICCP states map to digital 0/1 (Off/On; in-between and invalid flagged invalid). Tags are invalidated by re-sending their last raw value flagged invalid (`connRuntime.invalidate`, seeded from `sourceDataUpdate`), never by writing a value of 0. DSTS coverage is per point (`covered` "Domain/Item" keys); the poll reads every mapped point not covered. DSTS sets are enabled with `AllChangesReported` (fallback without; `stopDSTransferSet` removes it for peers that cannot stop such a set). Refused invalidations stay in `connRuntime.held` and are retried; `publish`/`invalidate` queue under `connRuntime.mu` so channel order matches that state. `batchRounds` keeps one update per point in each bulk write

## Verification

- `GOWORK=off go build ./...` in `iccp-client/` and `iccp-server/`
- `GOWORK=off go vet ./...` and `GOWORK=off go test ./...` in each module (both have unit plus in-process loopback tests; no MongoDB required)
- Run the same checks after bumping `tase2/`: the library compiles against unchanged driver code even when quality or data-model semantics shift, so the tests are the real gate
