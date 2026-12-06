---
name: gortex-iec61850-iec61850-client-4-dirs
description: "Work in the iec61850/iec61850_client +4 dirs area — 594 symbols across 17 files (76% cohesion)"
---

# iec61850/iec61850_client +4 dirs

594 symbols | 17 files | 76% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:github.com/dscsystems/go-iec61850/model`
- `external-call::dep:github.com/dscsystems/go-iec61850/scl`
- `src/go-common/jsredundancy/jsredundancy.go`
- `src/go-common/jsredundancy/jsredundancy_test.go`
- `src/iec61850/iec61850_client/config.go`
- `src/iec61850/iec61850_client/connection.go`
- `src/iec61850/iec61850_client/discovery.go`
- `src/iec61850/iec61850_client/loopback_test.go`
- `src/iec61850/iec61850_client/mongo_update.go`
- `src/iec61850/iec61850_client/report_handler.go`
- `src/iec61850/iec61850_client/reports.go`
- `src/iec61850/iec61850_client/reports_test.go`
- `src/iec61850/iec61850_client/review_fixes_test.go`
- `src/iec61850/iec61850_client/secevents.go`
- `src/iec61850/iec61850_client/secevents_test.go`
- `src/iec61850/iec61850_server/cdc.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Equal, HasSuffix |
| `external-call::dep:github.com/dscsystems/go-iec61850/model` | github.com/dscsystems/go-iec61850/model |
| `external-call::dep:github.com/dscsystems/go-iec61850/scl` | github.com/dscsystems/go-iec61850/scl |
| `src/go-common/jsredundancy/jsredundancy.go` | v, ForceActive |
| `src/go-common/jsredundancy/jsredundancy_test.go` | TestForceActive, t, c |
| `src/iec61850/iec61850_client/config.go` | dataSet, RcbName, Parts, fc, Client, ... |
| `src/iec61850/iec61850_client/connection.go` | key, err, selfPublish, tag, cancel, ... |
| `src/iec61850/iec61850_client/discovery.go` | key, parts, key, entry, item, ... |
| `src/iec61850/iec61850_client/loopback_test.go` | err, err, conn, values, m, ... |
| `src/iec61850/iec61850_client/mongo_update.go` | items, takeCommandTags |
| `src/iec61850/iec61850_client/report_handler.go` | logging, conn, timestamp, entry, entry, ... |
| `src/iec61850/iec61850_client/reports.go` | kind, domain, m, closure@170, rcb, ... |
| `src/iec61850/iec61850_client/reports_test.go` | cancel, TestLoopbackStaleEntryIDResumesWithoutResync, t, addr, err, ... |
| `src/iec61850/iec61850_client/review_fixes_test.go` | ang, st, got, childs, got, ... |
| `src/iec61850/iec61850_client/secevents.go` | e, err, kind, kind, secReadError, ... |
| `src/iec61850/iec61850_client/secevents_test.go` | cancel, conn, w, key, ctx, ... |
| `src/iec61850/iec61850_server/cdc.go` | newMonitorObject, name, kind |

## Connected Communities

- **OPC-UA-Client-Go +50 dirs** (86 cross-edges)
- **OPC-UA-Client-Go +17 dirs** (47 cross-edges)
- **internal/serverapp +30 dirs** (46 cross-edges)
- **cs_data_processor-go +23 dirs** (27 cross-edges)
- **OPC-UA-Client-Go +24 dirs** (22 cross-edges)
- **iec61850/iec61850_client +3 dirs** (13 cross-edges)
- **OPC-UA-Client-Go +6 dirs** (11 cross-edges)
- **iec61850/iec61850_client · TestResyncEntryID** (3 cross-edges)
- **iec61850/iec61850_client · TestSecPeerIdentification** (3 cross-edges)
- **cs_data_processor-go +3 dirs** (3 cross-edges)
- **iec61850/iec61850_client · specComponent** (3 cross-edges)
- **go-common/jsrtdata +1 dirs** (2 cross-edges)
- **OPC-UA-Client-Go +11 dirs** (2 cross-edges)
- **iec61850/iec61850_client +1 dirs · IECValue** (2 cross-edges)
- **internal/clientapp +7 dirs** (1 cross-edges)
- **internal/serverapp +10 dirs** (1 cross-edges)
- **internal/srvapp +30 dirs** (1 cross-edges)
- **internal/sunspecapp +6 dirs** (1 cross-edges)
- **. +4 dirs** (1 cross-edges)
- **. +2 dirs · TestServerSecurityEvents** (1 cross-edges)
- **go-common/jsconfig +8 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-418")
explore(operation:"context", task:"understand iec61850/iec61850_client +4 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
