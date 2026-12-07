---
name: gortex-iccp-iccp-client-2-dirs
description: "Work in the iccp/iccp-client +2 dirs area — 406 symbols across 9 files (76% cohesion)"
---

# iccp/iccp-client +2 dirs

406 symbols | 9 files | 76% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:github.com/riclolsen/tase2/iso`
- `src/iccp/iccp-client/config.go`
- `src/iccp/iccp-client/logger.go`
- `src/iccp/iccp-client/logger_test.go`
- `src/iccp/iccp-client/main.go`
- `src/iccp/iccp-client/main_test.go`
- `src/iccp/iccp-client/secevents.go`
- `src/iccp/iccp-client/secevents_test.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | SetOutput |
| `external-call::dep:github.com/riclolsen/tase2/iso` | github.com/riclolsen/tase2/iso |
| `src/iccp/iccp-client/config.go` | Enabled, TLSClientKeyPassword, UseSecurity, Topics, reason, ... |
| `src/iccp/iccp-client/logger.go` | setLogLevel, msg, label, closure@79, currentLogLevel, ... |
| `src/iccp/iccp-client/logger_test.go` | at, savedLevel, closure@19, TestTASE2LogHandler, h, ... |
| `src/iccp/iccp-client/main.go` | conn, a, u, name, cs, ... |
| `src/iccp/iccp-client/main_test.go` | TestBuildSourceDataUpdateNoSourceTime, model, TestConnRuntimePublishAndInvalidate, rt, sdu, ... |
| `src/iccp/iccp-client/secevents.go` | n, m, sec, security, changes, ... |
| `src/iccp/iccp-client/secevents_test.go` | n, t, TestDialFailedThrottled, captureSecEvents, n, ... |

## Entry Points

- `src/iccp/iccp-client/logger_test.go::TestTASE2LogHandler`
- `src/iccp/iccp-client/main.go::main`

## Connected Communities

- **OPC-UA-Client-Go +50 dirs** (44 cross-edges)
- **OPC-UA-Client-Go +17 dirs** (26 cross-edges)
- **internal/serverapp +30 dirs** (25 cross-edges)
- **cs_data_processor-go +23 dirs** (23 cross-edges)
- **iccp/iccp-server +3 dirs** (12 cross-edges)
- **OPC-UA-Client-Go +24 dirs** (10 cross-edges)
- **iccp/iccp-client +3 dirs** (8 cross-edges)
- **internal/mbcore +12 dirs** (7 cross-edges)
- **cs_data_processor-go +24 dirs** (4 cross-edges)
- **. +1 dirs · main** (4 cross-edges)
- **. +4 dirs** (3 cross-edges)
- **internal/srvapp +30 dirs** (3 cross-edges)
- **go-common/jsconfig +8 dirs** (2 cross-edges)
- **internal/sunspecapp +6 dirs** (1 cross-edges)
- **internal/serverapp +6 dirs** (1 cross-edges)
- **OPC-UA-Client-Go +6 dirs** (1 cross-edges)
- **go-common/jssecevents +3 dirs** (1 cross-edges)
- **internal/serverapp +10 dirs** (1 cross-edges)
- **iccp/iccp-client** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-389")
explore(operation:"context", task:"understand iccp/iccp-client +2 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/iccp/iccp-client/logger_test.go::TestTASE2LogHandler"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
