---
name: gortex-internal-sunspecapp-3-dirs
description: "Work in the internal/sunspecapp +3 dirs area — 502 symbols across 12 files (72% cohesion)"
---

# internal/sunspecapp +3 dirs

502 symbols | 12 files | 72% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/go-common/jsmongo/jsmongo.go`
- `src/modbus-go/internal/clientapp/app.go`
- `src/modbus-go/internal/sunspecapp/address.go`
- `src/modbus-go/internal/sunspecapp/app.go`
- `src/modbus-go/internal/sunspecapp/autotag.go`
- `src/modbus-go/internal/sunspecapp/commands.go`
- `src/modbus-go/internal/sunspecapp/config.go`
- `src/modbus-go/internal/sunspecapp/connection.go`
- `src/modbus-go/internal/sunspecapp/secevents.go`
- `src/modbus-go/internal/sunspecapp/sunspecapp_test.go`
- `src/modbus-go/internal/sunspecapp/values.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | WithoutCancel |
| `src/go-common/jsmongo/jsmongo.go` | Now |
| `src/modbus-go/internal/clientapp/app.go` | ManagedConnection |
| `src/modbus-go/internal/sunspecapp/address.go` | seen, m, out, occurrences, i, ... |
| `src/modbus-go/internal/sunspecapp/app.go` | err, ctx, doc, origin, active, ... |
| `src/modbus-go/internal/sunspecapp/autotag.go` | name, id, label, ConnNumber, err, ... |
| `src/modbus-go/internal/sunspecapp/commands.go` | doc, HandleCommand, wctx, a, targets, ... |
| `src/modbus-go/internal/sunspecapp/config.go` | AutoCreateCommandTags, unit, DiscoverOptions, m, Link, ... |
| `src/modbus-go/internal/sunspecapp/connection.go` | NewConnection, insts, GiCount, n, ctx, ... |
| `src/modbus-go/internal/sunspecapp/secevents.go` | why, b, secMissingPoint |
| `src/modbus-go/internal/sunspecapp/sunspecapp_test.go` | t, TestPublishOrderAndInvalid, Watch, sink, closure@397, ... |
| `src/modbus-go/internal/sunspecapp/values.go` | t, Num, Str, Value, Invalid, ... |

## Connected Communities

- **internal/serverapp +30 dirs** (55 cross-edges)
- **OPC-UA-Client-Go +50 dirs** (39 cross-edges)
- **cs_data_processor-go +24 dirs** (24 cross-edges)
- **OPC-UA-Client-Go +17 dirs** (24 cross-edges)
- **cs_data_processor-go +23 dirs** (22 cross-edges)
- **internal/mbcore +12 dirs** (15 cross-edges)
- **internal/srvapp +30 dirs** (6 cross-edges)
- **OPC-UA-Client-Go +24 dirs** (6 cross-edges)
- **internal/sunspecapp +6 dirs** (5 cross-edges)
- **internal/sunspecapp · executeCommand** (5 cross-edges)
- **OPC-UA-Client-Go +11 dirs** (4 cross-edges)
- **internal/serverapp +12 dirs** (3 cross-edges)
- **internal/clientapp · identifyUnit** (2 cross-edges)
- **internal/clientapp +7 dirs** (2 cross-edges)
- **internal/clientapp +1 dirs** (1 cross-edges)
- **iec61850/iec61850_client +1 dirs · newCommandDoc** (1 cross-edges)
- **go-common/jstags · TestBaseDocFieldSet** (1 cross-edges)
- **internal/clientapp +5 dirs** (1 cross-edges)
- **internal/serverapp +2 dirs** (1 cross-edges)
- **internal/serverapp +10 dirs** (1 cross-edges)
- **internal/serverapp +6 dirs** (1 cross-edges)
- **internal/sunspecapp · TestLoopbackDiscoveryAutotagPol…** (1 cross-edges)
- **go-common/jsrtdata · SourceDataUpdate** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-494")
explore(operation:"context", task:"understand internal/sunspecapp +3 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
