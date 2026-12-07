---
name: gortex-cs-data-processor-go-1-dirs-handlechange
description: "Work in the cs_data_processor-go +1 dirs · handleChange area — 426 symbols across 10 files (82% cohesion)"
---

# cs_data_processor-go +1 dirs · handleChange

426 symbols | 10 files | 82% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/cs_data_processor-go/alarmlist.go`
- `src/cs_data_processor-go/alarmlist_test.go`
- `src/cs_data_processor-go/commstatus.go`
- `src/cs_data_processor-go/jsutil.go`
- `src/cs_data_processor-go/jsutil_test.go`
- `src/cs_data_processor-go/limits_test.go`
- `src/cs_data_processor-go/log.go`
- `src/cs_data_processor-go/process.go`
- `src/cs_data_processor-go/rawdoc.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | Abs |
| `src/cs_data_processor-go/alarmlist.go` | value, alarmFields, alarmRange, fd, fd, ... |
| `src/cs_data_processor-go/alarmlist_test.go` | v, got, TestDigitalAlarmText, t, got, ... |
| `src/cs_data_processor-go/commstatus.go` | key |
| `src/cs_data_processor-go/jsutil.go` | t, v, v, expSign, s, ... |
| `src/cs_data_processor-go/jsutil_test.go` | TestBsonDocToJSONKeepsOrderAndOverrides, TestJsNumberToString, err, want, got, ... |
| `src/cs_data_processor-go/limits_test.go` | limitsDoc, d, err, t, raw |
| `src/cs_data_processor-go/log.go` | logLevel |
| `src/cs_data_processor-go/process.go` | invalid, obj, alarmed, value, fields, ... |
| `src/cs_data_processor-go/rawdoc.go` | timeOf, v, s, n, key, ... |

## Connected Communities

- **cs_data_processor-go +24 dirs** (29 cross-edges)
- **cs_data_processor-go +3 dirs** (18 cross-edges)
- **cs_data_processor-go +23 dirs** (13 cross-edges)
- **internal/serverapp +30 dirs** (9 cross-edges)
- **OPC-UA-Client-Go +24 dirs** (8 cross-edges)
- **OPC-UA-Client-Go +17 dirs** (8 cross-edges)
- **cs_data_processor-go +1 dirs · bsonValueToJSON** (5 cross-edges)
- **internal/serverapp +10 dirs** (5 cross-edges)
- **cs_data_processor-go · flushRtBatch** (3 cross-edges)
- **OPC-UA-Client-Go +50 dirs** (2 cross-edges)
- **internal/srvapp +30 dirs** (2 cross-edges)
- **go-common/jsconfig +8 dirs** (2 cross-edges)
- **. +4 dirs** (1 cross-edges)
- **cs_data_processor-go · TestRangeLabel** (1 cross-edges)
- **iccp/iccp-client +3 dirs** (1 cross-edges)
- **OPC-UA-Client-Go +11 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-312")
explore(operation:"context", task:"understand cs_data_processor-go +1 dirs · handleChange", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
