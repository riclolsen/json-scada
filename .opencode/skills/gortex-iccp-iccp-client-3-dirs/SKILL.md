---
name: gortex-iccp-iccp-client-3-dirs
description: "Work in the iccp/iccp-client +3 dirs area — 414 symbols across 15 files (71% cohesion)"
---

# iccp/iccp-client +3 dirs

414 symbols | 15 files | 71% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:github.com/riclolsen/tase2/tase2`
- `src/iccp/iccp-client/config.go`
- `src/iccp/iccp-client/integration_test.go`
- `src/iccp/iccp-client/logger.go`
- `src/iccp/iccp-client/main.go`
- `src/iccp/iccp-client/main_test.go`
- `src/iccp/iccp-client/secevents.go`
- `src/iccp/iccp-client/secevents_test.go`
- `src/iccp/iccp-server/integration_test.go`
- `src/iccp/iccp-server/logger.go`
- `src/iccp/iccp-server/main.go`
- `src/iccp/iccp-server/main_test.go`
- `src/iccp/iccp-server/secevents_test.go`
- `src/iccp/iccp-server/stats.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | uint64, float32, Date |
| `external-call::dep:github.com/riclolsen/tase2/tase2` | github.com/riclolsen/tase2/tase2 |
| `src/iccp/iccp-client/config.go` | ValueString, ProtocolSourceConnectionNumber, ProtocolSourceASDU, OriginatorUserName, Tag, ... |
| `src/iccp/iccp-client/integration_test.go` | missing, err, d, dm, rt, ... |
| `src/iccp/iccp-client/logger.go` | level, configureTASE2Logging |
| `src/iccp/iccp-client/main.go` | cmd, client, closure@1252, cmd, num, ... |
| `src/iccp/iccp-client/main_test.go` | now, upd, TestDataValueToUpdateQTimeTagExtended, TestDataValueToUpdateRealQTimeTagInvalid, TestDataValueToUpdateRealQGood, ... |
| `src/iccp/iccp-client/secevents.go` | dae, detail, commandSent, err, cmd, ... |
| `src/iccp/iccp-client/secevents_test.go` | srv, e, rt, closure@129, drained, ... |
| `src/iccp/iccp-server/integration_test.go` | err, allTags, srvEP, other, cmdA, ... |
| `src/iccp/iccp-server/logger.go` | configureTASE2Logging, level |
| `src/iccp/iccp-server/main.go` | since, convertToICCPValue, closed, connection, serverRegistry, ... |
| `src/iccp/iccp-server/main_test.go` | tag, wantTS, dp, TestConvertToICCPValueRoundTrip, ts, ... |
| `src/iccp/iccp-server/secevents_test.go` | err, t, spItem, cfg, model, ... |
| `src/iccp/iccp-server/stats.go` | connectionStats, remoteAddress, e, closure@115, total, ... |

## Connected Communities

- **OPC-UA-Client-Go +22 dirs** (41 cross-edges)
- **iec61850/iec61850_client +27 dirs** (27 cross-edges)
- **cs_data_processor-go +25 dirs** (18 cross-edges)
- **OPC-UA-Client-Go +49 dirs** (16 cross-edges)
- **internal/mbcore +12 dirs** (15 cross-edges)
- **internal/clientapp +7 dirs** (13 cross-edges)
- **cs_data_processor-go +24 dirs** (10 cross-edges)
- **iccp/iccp-client +2 dirs** (9 cross-edges)
- **OPC-UA-Client-Go +23 dirs** (7 cross-edges)
- **iccp/iccp-server +3 dirs** (6 cross-edges)
- **internal/serverapp +13 dirs** (3 cross-edges)
- **internal/serverapp +2 dirs · TestWatcherPipelineAndRestart** (3 cross-edges)
- **OPC-UA-Client-Go +4 dirs** (2 cross-edges)
- **internal/conv +2 dirs** (2 cross-edges)
- **. +1 dirs · connStats** (1 cross-edges)
- **internal/serverapp +10 dirs** (1 cross-edges)
- **internal/srvapp +29 dirs** (1 cross-edges)
- **internal/clientapp +2 dirs · TestLoopbackIntegrityPoll** (1 cross-edges)
- **go-common/jssecevents** (1 cross-edges)
- **OPC-UA-Client-Go +12 dirs** (1 cross-edges)
- **internal/serverapp +14 dirs** (1 cross-edges)
- **OPC-UA-Client-Go +1 dirs · commandVariant** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-390")
explore(operation:"context", task:"understand iccp/iccp-client +3 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
