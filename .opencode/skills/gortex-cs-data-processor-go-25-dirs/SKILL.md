---
name: gortex-cs-data-processor-go-25-dirs
description: "Work in the cs_data_processor-go +25 dirs area — 1048 symbols across 50 files (61% cohesion)"
---

# cs_data_processor-go +25 dirs

1048 symbols | 50 files | 61% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/AdminUI/src/components/SystemSettingsTab.vue`
- `src/OPC-UA-Client-Go/commandconv_test.go`
- `src/OPC-UA-Client-Go/secevents.go`
- `src/calculations/formulas.go`
- `src/cs_data_processor-go/limits_test.go`
- `src/cs_data_processor-go/main.go`
- `src/cs_data_processor-go/metrics.go`
- `src/cs_data_processor-go/process.go`
- `src/cs_data_processor-go/redundancy.go`
- `src/cs_data_processor-go/writers.go`
- `src/dnp3-go/internal/dnp3sec/client.go`
- `src/dnp3-go/internal/serverapp/engine.go`
- `src/dnp3-go/internal/serverapp/model.go`
- `src/go-common/jslog/slogbridge.go`
- `src/go-common/jsmongo/bsonget.go`
- `src/go-common/jsredundancy/jsredundancy_test.go`
- `src/go-common/jsrtdata/jsrtdata.go`
- `src/go-common/jstls/jstls.go`
- `src/iccp/iccp-client/main.go`
- `src/iccp/iccp-client/secevents.go`
- `src/iccp/iccp-server/main.go`
- `src/iccp/iccp-server/main_test.go`
- `src/iccp/iccp-server/secevents.go`
- `src/iccp/iccp-server/secevents_test.go`
- `src/iec60870-5/cmd/iec104server/main.go`
- `src/iec60870-5/internal/conv/send.go`
- `src/iec60870-5/internal/iecsec/client.go`
- `src/iec60870-5/internal/iecsec/server.go`
- `src/iec60870-5/internal/srvapp/flow_test.go`
- `src/iec61850/iec61850_client/mmsconv.go`
- `src/iec61850/iec61850_client/mmsconv_test.go`
- `src/iec61850/iec61850_client/tags_creation.go`
- `src/iec61850/iec61850_server/model_builder.go`
- `src/iec61850/iec61850_server/model_builder_test.go`
- `src/iec61850/iec61850_server/points.go`
- `src/iec61850/iec61850_server/secevents.go`
- `src/modbus-go/internal/clientapp/planner.go`
- `src/modbus-go/internal/clientapp/secevents.go`
- `src/modbus-go/internal/drv/drv.go`
- `src/modbus-go/internal/loopback/secevents_test.go`
- `src/modbus-go/internal/mbcore/mbcore_test.go`
- `src/modbus-go/internal/mbcore/rtu.go`
- `src/modbus-go/internal/serverapp/handler.go`
- `src/modbus-go/internal/serverapp/pointmap.go`
- `src/modbus-go/internal/serverapp/secevents.go`
- `src/modbus-go/internal/serverapp/watcher.go`
- `src/modbus-go/internal/sunspecapp/autotag.go`
- `src/modbus-go/internal/sunspecapp/connection.go`
- `src/modbus-go/internal/sunspecapp/secevents.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | CutPrefix, maphash, SliceStable, append, sort, ... |
| `src/AdminUI/src/components/SystemSettingsTab.vue` | rules.retention, v, retentionOk, rules.projectName |
| `src/OPC-UA-Client-Go/commandconv_test.go` | t, readGolden, f, out, err, ... |
| `src/OPC-UA-Client-Go/secevents.go` | v, out, k, out, ok, ... |
| `src/calculations/formulas.go` | pm, minus, p, i, c, ... |
| `src/cs_data_processor-go/limits_test.go` | t, cases, firstLevel, d, d, ... |
| `src/cs_data_processor-go/main.go` | and, and, cfg, changeStreamPipeline, and |
| `src/cs_data_processor-go/metrics.go` | v, v, k, k, window, ... |
| `src/cs_data_processor-go/process.go` | cfg, NewProcessor |
| `src/cs_data_processor-go/redundancy.go` | cnt, statsDocument, name, st, lat, ... |
| `src/cs_data_processor-go/writers.go` | interval, ctx, rtSQL, ticker, hist, ... |
| `src/dnp3-go/internal/dnp3sec/client.go` | id, names, k, ok, id, ... |
| `src/dnp3-go/internal/serverapp/engine.go` | numbers, c, changeStreamPipeline, numbers |
| `src/dnp3-go/internal/serverapp/model.go` | out, entries, e, doc, DestinationsOf, ... |
| `src/go-common/jslog/slogbridge.go` | slogHandler, n, n, attrs, WithGroup, ... |
| `src/go-common/jsmongo/bsonget.go` | m, ok, out, el, GetDocArray, ... |
| `src/go-common/jsredundancy/jsredundancy_test.go` | frozen, readings, t, t, got, ... |
| `src/go-common/jsrtdata/jsrtdata.go` | items, Requeue, vs, items |
| `src/go-common/jstls/jstls.go` | versions, minV, minV, versions, allow13, ... |
| `src/iccp/iccp-client/main.go` | mappings, m, domains, d, out, ... |
| `src/iccp/iccp-client/secevents.go` | pi, closure@290, i, rev, previous, ... |
| `src/iccp/iccp-server/main.go` | cp, ownConnections, domain, ipByTag, connections, ... |
| `src/iccp/iccp-server/main_test.go` | t, TestTopicsOf, got, got |
| `src/iccp/iccp-server/secevents.go` | id, ok, parts, identityText, known, ... |
| `src/iccp/iccp-server/secevents_test.go` | r, cfg, err, e, cliEP, ... |
| `src/iec60870-5/cmd/iec104server/main.go` | c, out, out, sessionList |
| `src/iec60870-5/internal/conv/send.go` | infos, o, infos, o, o, ... |
| `src/iec60870-5/internal/iecsec/client.go` | id, devs, id, parts, v, ... |
| `src/iec60870-5/internal/iecsec/server.go` | a, StatsDoc, known, addrs, clients, ... |
| `src/iec60870-5/internal/srvapp/flow_test.go` | batch, out, c, err, i, ... |
| `src/iec61850/iec61850_client/mmsconv.go` | x, b, parts, i, entryIDString |
| `src/iec61850/iec61850_client/mmsconv_test.go` | TestEntryIDString, got, t |
| `src/iec61850/iec61850_client/tags_creation.go` | Tag |
| `src/iec61850/iec61850_server/model_builder.go` | rcbCopies, buildDataSetsAndReports, batches, chunk, dataSetBudget, ... |
| `src/iec61850/iec61850_server/model_builder_test.go` | conn, points, TestOversizedTopicSplit, i, points, ... |
| `src/iec61850/iec61850_server/points.go` | conn, p, queryPoints, closure@160, collRTD, ... |
| `src/iec61850/iec61850_server/secevents.go` | t, parts, f, clients, a, ... |
| `src/modbus-go/internal/clientapp/planner.go` | MaxReadCoils, b, tentativeEnd, order, first, ... |
| `src/modbus-go/internal/clientapp/secevents.go` | kind, b, previous, s, timedOut, ... |
| `src/modbus-go/internal/drv/drv.go` | x, out, StrArr, out, doc, ... |
| `src/modbus-go/internal/loopback/secevents_test.go` | HandleHoldingRegisters, r |
| `src/modbus-go/internal/mbcore/mbcore_test.go` | rec, letters, rec, perms, closure@62, ... |
| `src/modbus-go/internal/mbcore/rtu.go` | n, tryOne, out, frame |
| `src/modbus-go/internal/serverapp/handler.go` | p, p, r, regsPDU, p, ... |
| `src/modbus-go/internal/serverapp/pointmap.go` | V, k, keysOf, ks, ks, ... |
| `src/modbus-go/internal/serverapp/secevents.go` | known, identityText, id, a, parts, ... |
| `src/modbus-go/internal/serverapp/watcher.go` | ids, PM, FullReload, ctx, t, ... |
| `src/modbus-go/internal/sunspecapp/autotag.go` | out, walk, occurrence, m, closure@117, ... |
| `src/modbus-go/internal/sunspecapp/connection.go` | us, out, ids, chainString, m, ... |
| `src/modbus-go/internal/sunspecapp/secevents.go` | first, units, id, kind, k, ... |

## Connected Communities

- **OPC-UA-Client-Go +22 dirs** (119 cross-edges)
- **iec61850/iec61850_client +27 dirs** (50 cross-edges)
- **internal/srvapp +29 dirs** (25 cross-edges)
- **OPC-UA-Client-Go +49 dirs** (24 cross-edges)
- **iccp/iccp-client +3 dirs** (19 cross-edges)
- **OPC-UA-Client-Go +23 dirs** (18 cross-edges)
- **internal/mbcore +12 dirs** (17 cross-edges)
- **internal/serverapp +14 dirs** (15 cross-edges)
- **iccp/iccp-server +3 dirs** (14 cross-edges)
- **cs_data_processor-go +24 dirs** (11 cross-edges)
- **internal/serverapp +13 dirs** (7 cross-edges)
- **iec61850/iec61850_client +4 dirs** (6 cross-edges)
- **cs_data_processor-go +3 dirs** (4 cross-edges)
- **modbus-go/internal · TestPointMapServing** (3 cross-edges)
- **internal/clientapp · identifyUnit** (3 cross-edges)
- **go-common/jsredundancy** (2 cross-edges)
- **iec61850/iec61850_server +1 dirs** (2 cross-edges)
- **iec61850/iec61850_server · mapPoint** (2 cross-edges)
- **iec61850/iec61850_client +3 dirs** (2 cross-edges)
- **internal/sunspecapp · executeCommand** (2 cross-edges)
- **iccp/iccp-client +2 dirs** (1 cross-edges)
- **OPC-UA-Client-Go +4 dirs** (1 cross-edges)
- **iec61850/iec61850_server · uniqueName** (1 cross-edges)
- **internal/mbcore +3 dirs · ParseAsdu** (1 cross-edges)
- **internal/dnp3sec · Command** (1 cross-edges)
- **. +1 dirs · main** (1 cross-edges)
- **. +1 dirs · TLSDoc** (1 cross-edges)
- **src/components +2 dirs** (1 cross-edges)
- **internal/serverapp +2 dirs · TestWatcherPipelineAndRestart** (1 cross-edges)
- **internal/serverapp +10 dirs** (1 cross-edges)
- **internal/dnp3sec +3 dirs · TLSVersionName** (1 cross-edges)
- **internal/sunspecapp +3 dirs** (1 cross-edges)
- **cs_data_processor-go +1 dirs · handleChange** (1 cross-edges)
- **internal/sunspecapp +6 dirs** (1 cross-edges)
- **internal/conv +2 dirs** (1 cross-edges)
- **OPC-UA-Client-Go +12 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-404")
explore(operation:"context", task:"understand cs_data_processor-go +25 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
