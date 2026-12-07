---
name: gortex-internal-serverapp-6-dirs
description: "Work in the internal/serverapp +6 dirs area — 595 symbols across 24 files (78% cohesion)"
---

# internal/serverapp +6 dirs

595 symbols | 24 files | 78% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:collections.Counter`
- `external-call::dep:github.com/dscsystems/go-dnp3/channel`
- `external-call::dep:github.com/dscsystems/go-dnp3/master`
- `external-call::dep:github.com/dscsystems/go-dnp3/multidrop`
- `src/dnp3-go/internal/clientapp/commandindex_test.go`
- `src/dnp3-go/internal/dnp3util/linkstate.go`
- `src/dnp3-go/internal/dnp3util/serial_test.go`
- `src/dnp3-go/internal/serverapp/attributes_test.go`
- `src/dnp3-go/internal/serverapp/autocreate.go`
- `src/dnp3-go/internal/serverapp/convert_test.go`
- `src/dnp3-go/internal/serverapp/distribute_test.go`
- `src/dnp3-go/internal/serverapp/engine.go`
- `src/dnp3-go/internal/serverapp/events_test.go`
- `src/dnp3-go/internal/serverapp/helpers_test.go`
- `src/dnp3-go/internal/serverapp/iin_test.go`
- `src/dnp3-go/internal/serverapp/loopback_test.go`
- `src/dnp3-go/internal/serverapp/model.go`
- `src/dnp3-go/internal/serverapp/outputs_test.go`
- `src/dnp3-go/internal/serverapp/outstation.go`
- `src/dnp3-go/internal/serverapp/robustness_test.go`
- `src/dnp3-go/internal/serverapp/scale_test.go`
- `src/go-common/jsconfig/jsconfig_test.go`
- `src/go-common/jslog/jslog.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | clear, WithCancel |
| `external-call::dep:collections.Counter` | collections.Counter |
| `external-call::dep:github.com/dscsystems/go-dnp3/channel` | github.com/dscsystems/go-dnp3/channel |
| `external-call::dep:github.com/dscsystems/go-dnp3/master` | github.com/dscsystems/go-dnp3/master |
| `external-call::dep:github.com/dscsystems/go-dnp3/multidrop` | github.com/dscsystems/go-dnp3/multidrop |
| `src/dnp3-go/internal/clientapp/commandindex_test.go` | TestCommandsReachTheirIndex, cancel, ctx, want, n, ... |
| `src/dnp3-go/internal/dnp3util/linkstate.go` | f, LinkState, up, SetHook, inner, ... |
| `src/dnp3-go/internal/dnp3util/serial_test.go` | m, err, pollCancel, liveSub, err, ... |
| `src/dnp3-go/internal/serverapp/attributes_test.go` | ctx, mch, TestAttributeListOverTheWire, readCtx, a, ... |
| `src/dnp3-go/internal/serverapp/autocreate.go` | ctx, autoCreateAll, db, p, err, ... |
| `src/dnp3-go/internal/serverapp/convert_test.go` | TestSizeDatabase, tags, t, conn, cfg |
| `src/dnp3-go/internal/serverapp/distribute_test.go` | rec, closure@55, t, station, cancel, ... |
| `src/dnp3-go/internal/serverapp/engine.go` | lead, cfg, err, dests, closure@201, ... |
| `src/dnp3-go/internal/serverapp/events_test.go` | m, local, want, p, ctx, ... |
| `src/dnp3-go/internal/serverapp/helpers_test.go` | out, ms, out, m, v, ... |
| `src/dnp3-go/internal/serverapp/iin_test.go` | rcancel, mch, cancel, closure@27, err, ... |
| `src/dnp3-go/internal/serverapp/loopback_test.go` | rec, station, m, station, v, ... |
| `src/dnp3-go/internal/serverapp/model.go` | Group, Station, TimeSyncInterval, ProtocolConnectionNumber, Handshake, ... |
| `src/dnp3-go/internal/serverapp/outputs_test.go` | cancel, status, index, rctx, tags, ... |
| `src/dnp3-go/internal/serverapp/outstation.go` | d, f, sizeDatabase, handler, last, ... |
| `src/dnp3-go/internal/serverapp/robustness_test.go` | v, value, e, analogTag, address, ... |
| `src/dnp3-go/internal/serverapp/scale_test.go` | tags, err, i, i, i, ... |
| `src/go-common/jsconfig/jsconfig_test.go` | TestParseArgsIgnoresMalformedNumbers, t, a |
| `src/go-common/jslog/jslog.go` | n, SetLevel, level |

## Connected Communities

- **OPC-UA-Client-Go +50 dirs** (60 cross-edges)
- **internal/serverapp +30 dirs** (22 cross-edges)
- **cs_data_processor-go +24 dirs** (16 cross-edges)
- **cs_data_processor-go +23 dirs** (16 cross-edges)
- **OPC-UA-Client-Go +17 dirs** (12 cross-edges)
- **internal/serverapp +13 dirs** (9 cross-edges)
- **internal/dnp3util +3 dirs** (7 cross-edges)
- **dnp3-go/internal · ApplyValue** (6 cross-edges)
- **internal/serverapp +12 dirs** (5 cross-edges)
- **internal/serverapp · recorder** (5 cross-edges)
- **internal/mbcore +12 dirs** (4 cross-edges)
- **internal/dnp3sec +6 dirs** (3 cross-edges)
- **internal/serverapp +10 dirs** (2 cross-edges)
- **OPC-UA-Client-Go +11 dirs** (1 cross-edges)
- **internal/clientapp +7 dirs** (1 cross-edges)
- **internal/serverapp · seenEvent** (1 cross-edges)
- **internal/serverapp · TestCommandPassesCarryOutputSta…** (1 cross-edges)
- **internal/dnp3util · BuildGroups** (1 cross-edges)
- **internal/serverapp +1 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-369")
explore(operation:"context", task:"understand internal/serverapp +6 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
