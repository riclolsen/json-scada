# Deviations from the former C# driver

Developer reference. The driver replaced the C# `OPC-UA-Client`, which has been removed from the
repository; `parity:` comments in the code mark behaviour kept on purpose from that driver, and
each place where this driver intentionally differs carries a `deviation Dn` comment. Add to this
list rather than diverging silently. Users read [README.md](README.md), not this file.

Numbers D2, D3, D13, D14, D20 and D22 have no description in the code; D2 and D3 are the
certificate items covered by `security.go` (D1 to D4).

| # | Deviation | Where |
|---|---|---|
| D1 | Only `ApplicationName`, `ApplicationUri` and `ProductUri` are read from `Opc.Ua.DefaultClient.Config.xml` | `security.go` |
| D2, D3 | Certificates are plain files (PKCS#12 or PEM), a self-signed one is generated; no OPC Foundation certificate store | `security.go` |
| D4 | `autoAcceptUntrustedCertificates: false` checks the server certificate against system roots and `conf/opcua/trusted` | `security.go` |
| D5 | Endpoint selection follows the C# preference order, not gopcua's `SelectEndpoint` (security level) | `session.go` |
| D6 | JSON of structured values differs from System.Text.Json | `uaconv.go` |
| D7 | Commands write only the value bit of the DataValue (no status, no timestamps) | `mongo_commands.go` |
| D8 | `CreateMonitoredItems` is chunked at 1,000 items | `subscribe.go` |
| D9 | Both nodes acquire, only the active one writes values and creates tags (the C# driver wrote from both). A node that dropped values while on standby rebuilds its connections when it takes over, to get every current value | `redundancy.go`, `mongo_update.go`, `session.go` |
| D10 | Stopped by signal instead of the Esc key | `main.go` |
| D11 | A connection out of the Connected state for 60 s is torn down and rebuilt on the next endpoint URL | `session.go` |
| D12 | `protocolSourceDiscardOldest` and `giInterval` are ignored, as in C# | `subscribe.go`, `config.go` |
| D15 | Continuation-point references are merged into the browse result (the C# driver dropped them until fixed) | `browse.go` |
| D16 | Browse paths do not collapse `//` | `autotag.go` |
| D17 | Transport quotas are left at gopcua's defaults | `session.go` |
| D18 | A discovery that does not complete is not published; the connection is rebuilt | `session.go` |
| D19 | Value reads shrink (500 down to 10) after a server drops the connection during one | `autotag.go` |
| D21 | A finite value or array element too large for Float/Double is refused, not turned into Infinity | `commandconv.go` |
| D23 | Per-session and per-subscription server diagnostics are never tagged or monitored | `diagnostics.go` |
| D24 | One item may deliver at most 200 values per second; the excess is dropped | `subscribe.go` |
| D25 | Rejected monitored items are logged once per status code | `subscribe.go` |
| D26 | Updates over 3 MB encoded are dropped, not sent to fail with BSONObjectTooLarge | `mongo_update.go` |
| D27 | Browse depth is a path-depth limit, not a request count, and ends only when nothing is left to browse; a lost continuation point, an exhausted `BadNoContinuationPoints` retry budget or a node attribute batch that fails twice fails the discovery instead of publishing a partial namespace | `browse.go`, `autotag.go` |
| D28 | Session health: each subscription monitors the server clock, any notification counts as alive, silence beyond `max(30 s, 5 publishing intervals)` or an unrecoverable subscription error rebuilds the session; an incomplete subscription setup rebuilds it up to 3 times in a row. Notification pumps are bound to the session context | `subscribe.go`, `session.go` |
| D29 | Before the tags are reloaded after a failed discovery or a takeover the driver waits for the writer to drain, so the reload sees the tags the partial pass created and the key allocator restarts above them | `mongo_update.go`, `session.go` |
| D30 | Endpoint fallback never picks a security mode weaker than configured; it fails instead | `session.go` |
| D31 | A node whose value reads null is registered for monitoring once, however many times the session is rebuilt | `autotag.go` |
| D32 | Shutdown waits (up to 10 s) for the sessions to close | `main.go` |
| D33 | Each connection executes its commands on its own worker, in order; more than 256 waiting are refused with `busy` | `mongo_commands.go` |
| D34 | Method arguments follow the declared `InputArguments` types; `ByteString`, `NodeId`, `ExpandedNodeId`, `Guid`, `LocalizedText`, `QualifiedName` and `XmlElement` commands are sent as that type, not as a String | `mongo_commands.go` |
| D35 | `timeoutMs` of zero or less means the 20,000 ms default | `config.go` |
| D36 | The library is the `github.com/riclolsen/opcua` fork of gopcua (a `replace` in `go.mod`), for its security event reporting | `go.mod` |
| D37 | Security events go to `secEvents`: the library's, and the driver's (refused certificates, unknown nodes, refused, unknown, mistyped, stale, flooding and unnecessary commands, every method call). A command whose expiry passes during a method's lookups is cancelled `expired` | `secevents.go`, `session.go`, `subscribe.go`, `mongo_commands.go` |
| D38 | With `peerIdentification` (default on), the server's `ServerStatus.BuildInfo`, application description, certificate and MAC address go to `stats.peerIdentity` on every session, and their changes and server restarts are reported | `secevents.go` |
| D39 | A variable's `EngineeringUnits`, `EURange`, `InstrumentRange` and `NumberRange` properties are not tagged; they set the new analog tag's `unit`, `lololoLimit` and `hihihiLimit` (EURange first) | `browse.go`, `autotag.go`, `tags_creation.go` |
| D40 | Publishing groups split into subscriptions of up to 10,000 data items, each with a heartbeat and a notification pump running during setup | `subscribe.go` |
| D41 | The first valid value for each handle in a subscription can exceed the writer queue threshold. Later values still follow the backpressure limit | `subscribe.go` |
| D42 | Preload streams projected tag documents. Updates to preloaded tags use the BSON `_id` along with the supervised source filter | `main.go`, `mongo_update.go` |
| D43 | A command is sent only if the node has stayed active since receiving it, checked right before `Write`/`Call`; otherwise it is cancelled `node no longer active` | `command_guard.go`, `mongo_commands.go` |
| D44 | A numeric command needs a finite numeric `value` (Boolean: 0 or 1) and a string command needs `valueString`; a missing value is not read as 0 | `command_guard.go` |
| D45 | A bad status without a value rewrites the last `sourceDataUpdate` with `invalidAtSource` true, keeping the measurement | `subscribe.go`, `mongo_write.go` |
| D46 | `realtimeData` writes are acknowledged and ordered. After an unknown outcome the batch is made again, `sourceDataUpdate.driverSequence` keeping applied values from being replayed | `mongo_update.go`, `mongo_write.go` |
| D47 | The command change stream resumes where it stopped, and queued commands survive the reconnection | `mongo_commands.go` |
| D48 | A method argument list must be a well formed JSON array matching the declared argument count; integers keep all their digits | `mongo_commands.go` |
| D49 | The writer is woken by the first queued value and gathers for 2 ms, where the C# driver slept 200 ms between looks at the queue. Bulk writes are logged at level 1 at most once per second, the others at level 2 | `mongo_update.go` |
| D50 | The values of the points in `pointSuppressions` are written at most once per interval, the newest one always; those with their scan off are not monitored; the connection stats report them | `scangate.go` |
| D51 | `FileType` objects of the server can be listed, retrieved, sent and deleted for the Files page, on connections with `fileTransfer.enabled` | `files.go` |

## How it was verified

`go test ./...` runs the conversion, tag document, browse, command and loopback tests against an
in-process gopcua server. End-to-end comparison against the C# driver was done on public OPC UA
demo servers while it still existed; the outcomes are not reproduced here.
