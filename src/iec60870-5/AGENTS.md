# DOX: src/iec60870-5 — IEC 60870-5-101/103/104 Client and Server Drivers (Go)

## Purpose

Go drivers for IEC 60870-5-104 (client, server), -101 (client, server) and -103 (client) on the
[go-iecp5](https://github.com/riclolsen/go-iecp5) library. The 101/104 drivers replace the former C#
drivers (same protocol driver names, collections, field semantics, command line and binary names); the
103 client is new. `README.md` is the operator and developer reference; `cmd/<binary>/README.md` is the
standalone configuration reference of each binary.

## Ownership

- iec60870-5 owns the five binaries `iec104client`, `iec104server`, `iec101client`, `iec101server`, `iec103client` and the shared packages under `internal/`
- `cmd/iec104loadgen` is the IEC 104 load generator of the [benchmark](../benchmark/AGENTS.md) (HTTP-controlled outstation sending random changes, or a script of timed events for [alarm-analytics](../alarm-analytics/AGENTS.md); time tags in local time, as the drivers read them): a development tool, not built by the platform scripts or the Docker image, documented in its package comment and the benchmark README
- Security event kinds mostly come from the pinned go-iecp5 (`secevent`); this module maps them in `internal/iecsec`

## Local Contracts

- **Language:** Go 1.26.4 (`go.mod`), module `iec60870-5`; part of `src/go.work`. `src/go-common` is a `replace` target (`jsconfig`, `jslog`, `jsmongo`, `jssecevents`, ...), so the module builds only inside the repository
- **Library:** `github.com/riclolsen/go-iecp5` v0.9.2 — **pin the version** and diff its API before a bump; `go.bug.st/serial` for the 101/103 serial links; `software.sslmate.com/src/go-pkcs12` for `.pfx` files
- **Binaries:** `iec104client`, `iec104server`, `iec101client`, `iec101server`, `iec103client` (`.exe` on Windows), built by `build.bat` and the platform build scripts into `bin/`; keep the names, the services and the process manager use them
- **Command line:** `<instance> <logLevel> <configFile>`, parsed strictly by `internal/jscfg`
- **Packages** (`cmd/*` are thin: configuration, engine, endpoint):
  - `internal/model` — `protocolConnections` / `realtimeData` / instance document structs; every connection field a README documents must be a field here (`ConnCfg`)
  - `internal/mongoutil` — driver instance and connection loading
  - `internal/conv`, `internal/conv103` — ASDU encode/decode/batched send; 103 FUN/INF addressing
  - `internal/cliapp` — client engine: data queue, bulk writer, command change stream, `autoCreateTags`; `sourcequeue.go` is the EXPERIMENTAL append-only `sourceDataQueue` writer (only `iec104client` enables it, through `JS_IEC104_SOURCE_DATA_QUEUE=1`: one `{timeTag, pointKey, sourceDataUpdate}` document per value in a regular collection with a one-hour TTL index on `timeTag`; consumed by `../cs_data_processor-go` or `../cs_data_processor` with `JS_CSDATAPROC_SOURCE_QUEUE`); `SetMongoWriters` (EXPERIMENTAL, `iec104client` `JS_IEC104_MONGO_WRITERS`) splits each batch of `realtimeData` updates by point into parallel bulk writes, waiting for all before the next batch (per point order kept)
  - `internal/cliapp/scangate.go` — the gate of the suppressed points (`go-common/jsscan`), before the data queue; drops held values on a link loss and gives a held value the time it leaves the gate, because the source data queue is read by that time; asks for a general interrogation (`AskGI`) for a point whose scan is on again without a value
  - `internal/srvapp` — server engine: change stream, spontaneous batcher, interrogation, command validation and forwarding
  - `internal/cs101util` — serial and link configuration of the 101/103 drivers (`timeoutForACK`/`timeoutRepeat` in whole seconds with T2 < T1; `timeoutMessage` sets the library's send-message timeout; `timeoutCharacter` is decoded and unused)
  - `internal/tlsutil` — `*tls.Config` from the certificate fields (`localCertFilePath`, `passphrase`, `peerCertFilePath` plus `peerCertFilesPaths`, `rootCertFilePath`, `chainValidation`, `allowOnlySpecificCertificates`)
  - `internal/files` — file transfer for `go-common/jsfiles`: `Station` (101/104 client), `Server` (101/104 server, one go-iecp5 `Outstation` per session over a `Shelf`), `Relay` (103 disturbance recordings, written as `.cff` by `comtrade.go`). A device gets its final acknowledgement only after the file was stored (`jsfiles.Acknowledger`), because it may discard the file then. Nil values mean off and must stay safe to call
  - `internal/iecsec` — `secEvents` and `stats.peerIdentity`: event kinds, filtering, mapping of the library's channel
  - `internal/testmongo` — throwaway MongoDB for the Mongo-backed tests
  - `test/` — protocol loopback tests (no MongoDB)
- Substituted points stay valid on a link loss; the loss is recorded in `sourceDataUpdate.invalidAtSource` and `notTopicalAtSource`
- Only `sourceDataUpdate` is written for client data (in queue mode, inserted into `sourceDataQueue` instead of set on `realtimeData`); numbers written to MongoDB are `float64`
- Every configuration key the code reads is documented in the matching `cmd/<binary>/README.md`; a changed default, statistic, command result or log line is a README change in the same commit

## Work Guidance

- The C# drivers were the specification; intentional differences are listed in `README.md` ("Known limitations", "Behavior parity notes") — add to them rather than diverging silently
- Security events: document new kinds in the README tables of the clients and servers

## Verification

- `go build ./... && go vet ./...` in this directory
- `go test ./...` (the Mongo-backed packages start a bundled `mongod` through `internal/testmongo`); with `JS_TEST_MONGO_URI=<disposable server>` also the key allocation of the auto-created tags

## Child DOX Index

- `cmd/iec101client/README.md`, `cmd/iec101server/README.md`, `cmd/iec103client/README.md`, `cmd/iec104client/README.md`, `cmd/iec104server/README.md` — per-binary operator references (no AGENTS.md of their own; this file applies)
