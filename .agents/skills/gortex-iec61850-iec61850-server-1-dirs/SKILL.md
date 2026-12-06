---
name: gortex-iec61850-iec61850-server-1-dirs
description: "Work in the iec61850/iec61850_server +1 dirs area — 502 symbols across 12 files (78% cohesion)"
---

# iec61850/iec61850_server +1 dirs

502 symbols | 12 files | 78% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/iec61850/iec61850_server/config.go`
- `src/iec61850/iec61850_server/controls.go`
- `src/iec61850/iec61850_server/controls_test.go`
- `src/iec61850/iec61850_server/loopback_test.go`
- `src/iec61850/iec61850_server/model_builder_test.go`
- `src/iec61850/iec61850_server/points.go`
- `src/iec61850/iec61850_server/review_fixes_test.go`
- `src/iec61850/iec61850_server/secevents.go`
- `src/iec61850/iec61850_server/secevents_test.go`
- `src/iec61850/iec61850_server/selftest.go`
- `src/iec61850/iec61850_server/update_loop_test.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | MarshalPKCS8PrivateKey |
| `src/iec61850/iec61850_server/config.go` | AllowOnlySpecificCertificates, PrivateKeyFilePath, Description, Enabled, RootCertFilePath, ... |
| `src/iec61850/iec61850_server/controls.go` | ctx, valueString, handleControl, mp, value, ... |
| `src/iec61850/iec61850_server/controls_test.go` | ana, f, dig, built, s, ... |
| `src/iec61850/iec61850_server/loopback_test.go` | t, built, waitReport, err, ctx, ... |
| `src/iec61850/iec61850_server/model_builder_test.go` | lln0, tag, name, mp, TestBuildModelLayout, ... |
| `src/iec61850/iec61850_server/points.go` | Invalid, Description, SrcASDU, SrcCommandDuration, Tag, ... |
| `src/iec61850/iec61850_server/review_fixes_test.go` | ok, ld, conn, lln0, unbuffered, ... |
| `src/iec61850/iec61850_server/secevents.go` | cause, close, c, controlRefused, mp, ... |
| `src/iec61850/iec61850_server/secevents_test.go` | t, conn, ch, s, t, ... |
| `src/iec61850/iec61850_server/selftest.go` | closure@137, mk, syntheticPoints, pts |
| `src/iec61850/iec61850_server/update_loop_test.go` | TestApplyUpdatePerClass, srv, points, closure@57, when, ... |

## Connected Communities

- **OPC-UA-Client-Go +50 dirs** (58 cross-edges)
- **OPC-UA-Client-Go +17 dirs** (29 cross-edges)
- **cs_data_processor-go +23 dirs** (19 cross-edges)
- **internal/serverapp +30 dirs** (16 cross-edges)
- **iec61850/iec61850_client +3 dirs** (15 cross-edges)
- **OPC-UA-Client-Go +24 dirs** (14 cross-edges)
- **cs_data_processor-go +24 dirs** (12 cross-edges)
- **iec61850/iec61850_client +4 dirs** (7 cross-edges)
- **go-common/jsconfig +8 dirs** (3 cross-edges)
- **. +3 dirs · makeCerts** (2 cross-edges)
- **OPC-UA-Client-Go +3 dirs** (2 cross-edges)
- **OPC-UA-Client-Go +5 dirs** (1 cross-edges)
- **iccp/iccp-client +3 dirs** (1 cross-edges)
- **internal/serverapp +10 dirs** (1 cross-edges)
- **internal/srvapp +30 dirs** (1 cross-edges)
- **. +6 dirs** (1 cross-edges)
- **OPC-UA-Client-Go +11 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-434")
explore(operation:"context", task:"understand iec61850/iec61850_server +1 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
