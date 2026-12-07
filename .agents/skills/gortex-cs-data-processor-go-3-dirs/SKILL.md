---
name: gortex-cs-data-processor-go-3-dirs
description: "Work in the cs_data_processor-go +3 dirs area — 436 symbols across 16 files (76% cohesion)"
---

# cs_data_processor-go +3 dirs

436 symbols | 16 files | 76% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:go.mongodb.org/mongo-driver/v2/mongo/writeconcern`
- `src/cs_data_processor-go/alarmlist.go`
- `src/cs_data_processor-go/commstatus.go`
- `src/cs_data_processor-go/config.go`
- `src/cs_data_processor-go/log.go`
- `src/cs_data_processor-go/main.go`
- `src/cs_data_processor-go/maintenance.go`
- `src/cs_data_processor-go/metrics.go`
- `src/cs_data_processor-go/mongo.go`
- `src/cs_data_processor-go/process.go`
- `src/cs_data_processor-go/redundancy.go`
- `src/cs_data_processor-go/retention.go`
- `src/cs_data_processor-go/specialtags.go`
- `src/cs_data_processor-go/writers.go`
- `src/modbus-go/internal/sunspecapp/sunspecapp_test.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | NewEncoder, Println, fmt, json, Rename, ... |
| `external-call::dep:go.mongodb.org/mongo-driver/v2/mongo/writeconcern` | go.mongodb.org/mongo-driver/v2/mongo/writeconcern |
| `src/cs_data_processor-go/alarmlist.go` | batch, op, emitAlarm, ctx, alarmWriter, ... |
| `src/cs_data_processor-go/commstatus.go` | invalidateAll, Val, now, stale, now, ... |
| `src/cs_data_processor-go/config.go` | envInt, name, def, v, err, ... |
| `src/cs_data_processor-go/log.go` | level, msg, format, msg, msg, ... |
| `src/cs_data_processor-go/main.go` | err, csOpts, resumeToken, proc, cancel, ... |
| `src/cs_data_processor-go/maintenance.go` | ctx, err, invalidateStoppedDrivers, ctx, filter, ... |
| `src/cs_data_processor-go/metrics.go` | closure@554, closure@574, StartMetricsReporter, snap, b, ... |
| `src/cs_data_processor-go/mongo.go` | timeout, client, client, Handles, Clear, ... |
| `src/cs_data_processor-go/process.go` | cfg, Processor, soeCh, changeCh, alarmCh, ... |
| `src/cs_data_processor-go/redundancy.go` | ctx, err, coll, opCtx, err, ... |
| `src/cs_data_processor-go/retention.go` | cur, err, capped, found, cfg, ... |
| `src/cs_data_processor-go/specialtags.go` | doc, ok, opCtx, cancel, err, ... |
| `src/cs_data_processor-go/writers.go` | soeWriter, batch, timerArmed, ctx, timerArmed, ... |
| `src/modbus-go/internal/sunspecapp/sunspecapp_test.go` | closure@153, ms, device, err, t, ... |

## Connected Communities

- **OPC-UA-Client-Go +50 dirs** (56 cross-edges)
- **internal/serverapp +30 dirs** (24 cross-edges)
- **cs_data_processor-go +23 dirs** (16 cross-edges)
- **OPC-UA-Client-Go +17 dirs** (14 cross-edges)
- **cs_data_processor-go +1 dirs · handleChange** (14 cross-edges)
- **cs_data_processor-go +24 dirs** (9 cross-edges)
- **OPC-UA-Client-Go +24 dirs** (7 cross-edges)
- **. +4 dirs** (7 cross-edges)
- **cs_data_processor-go · flushRtBatch** (6 cross-edges)
- **internal/mbcore +12 dirs** (5 cross-edges)
- **OPC-UA-Client-Go +6 dirs** (4 cross-edges)
- **OPC-UA-Client-Go +5 dirs** (4 cross-edges)
- **internal/serverapp +10 dirs** (3 cross-edges)
- **cs_data_processor-go +1 dirs · build** (3 cross-edges)
- **cs_data_processor-go · readSnapshot** (3 cross-edges)
- **cs_data_processor-go · csSpec** (2 cross-edges)
- **internal/serverapp +6 dirs** (2 cross-edges)
- **. +1 dirs · logWriter** (2 cross-edges)
- **cs_data_processor-go · retentionCycle** (2 cross-edges)
- **cs_data_processor-go · TestCsBuildStatus** (1 cross-edges)
- **iec61850/iec61850_client +4 dirs** (1 cross-edges)
- **iec61850/iec61850_client +1 dirs · IECValue** (1 cross-edges)
- **iccp/iccp-client +3 dirs** (1 cross-edges)
- **internal/serverapp +2 dirs** (1 cross-edges)
- **go-common/jsconfig +8 dirs** (1 cross-edges)
- **. +6 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-310")
explore(operation:"context", task:"understand cs_data_processor-go +3 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
