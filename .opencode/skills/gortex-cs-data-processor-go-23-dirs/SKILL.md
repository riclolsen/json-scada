---
name: gortex-cs-data-processor-go-23-dirs
description: "Work in the cs_data_processor-go +23 dirs area — 1017 symbols across 48 files (61% cohesion)"
---

# cs_data_processor-go +23 dirs

1017 symbols | 48 files | 61% cohesion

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
| `` | Ints, SliceStable, make, Join, CutPrefix, ... |
| `src/AdminUI/src/components/SystemSettingsTab.vue` | retentionOk, rules.retention, v, rules.projectName |
| `src/OPC-UA-Client-Go/commandconv_test.go` | sc, readGolden, out, f, err, ... |
| `src/OPC-UA-Client-Go/secevents.go` | ok, previous, n, k, ok, ... |
| `src/calculations/formulas.go` | p, i, c, minus, c, ... |
| `src/cs_data_processor-go/limits_test.go` | c, firstLevel, TestAlarmRangeOf, want, got, ... |
| `src/cs_data_processor-go/main.go` | and, cfg, and, changeStreamPipeline, and |
| `src/cs_data_processor-go/metrics.go` | resetAt, window, k, k, h, ... |
| `src/cs_data_processor-go/process.go` | NewProcessor, cfg |
| `src/cs_data_processor-go/redundancy.go` | st, ok, s, v, statsDocument, ... |
| `src/cs_data_processor-go/writers.go` | hist, histAndSQLWriter, hist, ctx, rtSQL, ... |
| `src/dnp3-go/internal/dnp3sec/client.go` | kk, ok, t, ok, first, ... |
| `src/dnp3-go/internal/serverapp/engine.go` | changeStreamPipeline, numbers, c, numbers |
| `src/dnp3-go/internal/serverapp/model.go` | DestinationsOf, doc, e, entries, out, ... |
| `src/go-common/jslog/slogbridge.go` | slogHandler, prefix, WithGroup, attrs, name, ... |
| `src/go-common/jsmongo/bsonget.go` | out, m, e, out, arr, ... |
| `src/go-common/jsredundancy/jsredundancy_test.go` | readings, TestStallsMustBeConsecutive, readings, TestDeadNodeStillReplacedAtTheSameSpeed, base, ... |
| `src/go-common/jsrtdata/jsrtdata.go` | Requeue, vs, items, items |
| `src/go-common/jstls/jstls.go` | maxV, VersionWindow, minV, allow11, versions, ... |
| `src/iccp/iccp-client/main.go` | domains, used, mappedDomains, m, d, ... |
| `src/iccp/iccp-client/secevents.go` | refs, ok, ok, vendor, blts, ... |
| `src/iccp/iccp-server/main.go` | datasetDefs, populateRtDataCache, domain, cp, deviceClass, ... |
| `src/iccp/iccp-server/main_test.go` | got, t, got, TestTopicsOf |
| `src/iccp/iccp-server/secevents.go` | id, ip, ok, open, known, ... |
| `src/iccp/iccp-server/secevents_test.go` | from, sec, kindIs, seen, waitSecEvent, ... |
| `src/iec60870-5/internal/conv/send.go` | infos, infos, c, infos, infos, ... |
| `src/iec60870-5/internal/iecsec/client.go` | k, names, parts, t, n, ... |
| `src/iec60870-5/internal/iecsec/server.go` | ips, ip, known, ip, known, ... |
| `src/iec60870-5/internal/srvapp/flow_test.go` | batch, i, InterrogationHandler, c, pack, ... |
| `src/iec61850/iec61850_client/mmsconv.go` | x, b, entryIDString, i, parts |
| `src/iec61850/iec61850_client/mmsconv_test.go` | got, t, TestEntryIDString |
| `src/iec61850/iec61850_client/tags_creation.go` | Tag |
| `src/iec61850/iec61850_server/model_builder.go` | p, mp, confRev, Model, maxQueueSize, ... |
| `src/iec61850/iec61850_server/model_builder_test.go` | TestOversizedTopicSplit, bounds, points, conn, i, ... |
| `src/iec61850/iec61850_server/points.go` | docs, d, points, conn, cur, ... |
| `src/iec61850/iec61850_server/secevents.go` | f, ips, ok, t, clients, ... |
| `src/modbus-go/internal/clientapp/planner.go` | slices, end, slices, closure@132, list, ... |
| `src/modbus-go/internal/clientapp/secevents.go` | parts, ok, secReadError, units, pollUnits, ... |
| `src/modbus-go/internal/drv/drv.go` | x, StrArr, out, out, out, ... |
| `src/modbus-go/internal/mbcore/mbcore_test.go` | letters, rec, closure@62, out, perms, ... |
| `src/modbus-go/internal/mbcore/rtu.go` | frame, out, tryOne, n |
| `src/modbus-go/internal/serverapp/handler.go` | p, p, addr, regsPDU, fc, ... |
| `src/modbus-go/internal/serverapp/pointmap.go` | k, V, keysOf, ks, ks, ... |
| `src/modbus-go/internal/serverapp/secevents.go` | clients, a, statsDoc, known, ips, ... |
| `src/modbus-go/internal/serverapp/watcher.go` | Run, t, ctx, err |
| `src/modbus-go/internal/sunspecapp/autotag.go` | m, walk, walk, walkPoints, out, ... |
| `src/modbus-go/internal/sunspecapp/connection.go` | m, chainString, ids, d, out, ... |
| `src/modbus-go/internal/sunspecapp/secevents.go` | u, stored, v, n, t, ... |

## Connected Communities

- **OPC-UA-Client-Go +17 dirs** (110 cross-edges)
- **internal/serverapp +30 dirs** (55 cross-edges)
- **internal/srvapp +30 dirs** (24 cross-edges)
- **OPC-UA-Client-Go +50 dirs** (22 cross-edges)
- **OPC-UA-Client-Go +24 dirs** (18 cross-edges)
- **iccp/iccp-client +3 dirs** (17 cross-edges)
- **internal/mbcore +12 dirs** (17 cross-edges)
- **internal/serverapp +12 dirs** (14 cross-edges)
- **iccp/iccp-server +3 dirs** (14 cross-edges)
- **cs_data_processor-go +24 dirs** (10 cross-edges)
- **internal/serverapp +13 dirs** (7 cross-edges)
- **iec61850/iec61850_client +4 dirs** (6 cross-edges)
- **cs_data_processor-go · flushRtBatch** (3 cross-edges)
- **internal/clientapp · identifyUnit** (3 cross-edges)
- **iec61850/iec61850_server +1 dirs** (2 cross-edges)
- **internal/sunspecapp · executeCommand** (2 cross-edges)
- **iec61850/iec61850_client +3 dirs** (2 cross-edges)
- **internal/sunspecapp +3 dirs** (2 cross-edges)
- **iec61850/iec61850_server · mapPoint** (2 cross-edges)
- **go-common/jsredundancy** (2 cross-edges)
- **iec61850/iec61850_server · uniqueName** (1 cross-edges)
- **OPC-UA-Client-Go +4 dirs** (1 cross-edges)
- **OPC-UA-Client-Go +11 dirs** (1 cross-edges)
- **internal/sunspecapp +6 dirs** (1 cross-edges)
- **cs_data_processor-go +3 dirs** (1 cross-edges)
- **internal/dnp3sec · Command** (1 cross-edges)
- **internal/dnp3sec +3 dirs** (1 cross-edges)
- **internal/conv +2 dirs** (1 cross-edges)
- **. +1 dirs · TLSDoc** (1 cross-edges)
- **. +1 dirs · main** (1 cross-edges)
- **internal/serverapp +10 dirs** (1 cross-edges)
- **iccp/iccp-client +2 dirs** (1 cross-edges)
- **cs_data_processor-go +1 dirs · handleChange** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-401")
explore(operation:"context", task:"understand cs_data_processor-go +23 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
