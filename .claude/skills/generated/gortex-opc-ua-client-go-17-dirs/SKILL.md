---
name: gortex-opc-ua-client-go-17-dirs
description: "Work in the OPC-UA-Client-Go +17 dirs area — 701 symbols across 41 files (54% cohesion)"
---

# OPC-UA-Client-Go +17 dirs

701 symbols | 41 files | 54% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:datetime.datetime`
- `src/OPC-UA-Client-Go/autotag.go`
- `src/OPC-UA-Client-Go/backoff_test.go`
- `src/OPC-UA-Client-Go/browse.go`
- `src/OPC-UA-Client-Go/browse_test.go`
- `src/OPC-UA-Client-Go/mongo_commands.go`
- `src/OPC-UA-Client-Go/mongo_commands_test.go`
- `src/OPC-UA-Client-Go/robustness_test.go`
- `src/OPC-UA-Client-Go/secevents.go`
- `src/OPC-UA-Client-Go/secevents_test.go`
- `src/OPC-UA-Client-Go/subscribe.go`
- `src/cs_data_processor-go/alarmlist.go`
- `src/cs_data_processor-go/alarmlist_test.go`
- `src/cs_data_processor-go/process_test.go`
- `src/cs_data_processor-go/writers.go`
- `src/dnp3-go/internal/clientapp/handler.go`
- `src/dnp3-go/internal/dnp3util/bus_test.go`
- `src/go-common/jscommands/jscommands_test.go`
- `src/go-common/jsmongo/bsonget_test.go`
- `src/go-common/jsrtdata/jsrtdata_test.go`
- `src/go-common/jssecevents/helpers.go`
- `src/iccp/iccp-client/main.go`
- `src/iccp/iccp-client/secevents.go`
- `src/iccp/iccp-server/main_test.go`
- `src/iec60870-5/cmd/iec104server/main.go`
- `src/iec61850/iec61850_client/discovery.go`
- `src/iec61850/iec61850_client/loopback_test.go`
- `src/iec61850/iec61850_server/change_stream.go`
- `src/iec61850/iec61850_server/model_builder.go`
- `src/iec61850/iec61850_server/model_builder_test.go`
- `src/iec61850/iec61850_server/update_loop_test.go`
- `src/modbus-go/internal/clientapp/clientapp_test.go`
- `src/modbus-go/internal/clientapp/connection.go`
- `src/modbus-go/internal/clientapp/rtupdate.go`
- `src/modbus-go/internal/clientapp/secevents.go`
- `src/modbus-go/internal/mbcore/rtu.go`
- `src/modbus-go/internal/serverapp/secevents.go`
- `src/modbus-go/internal/sunspecapp/connection.go`
- `src/modbus-go/internal/sunspecapp/secevents.go`
- `src/modbus-go/internal/sunspecapp/sunspecapp_test.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | sha256, Sum256, min, len |
| `external-call::dep:datetime.datetime` | datetime.datetime |
| `src/OPC-UA-Client-Go/autotag.go` | ctx, Executable, ctx, unit, resp, ... |
| `src/OPC-UA-Client-Go/backoff_test.go` | want, conn, values, addrs, TestValueReadChunkIsUsed, ... |
| `src/OPC-UA-Client-Go/browse.go` | cps, cps, err, n, ref, ... |
| `src/OPC-UA-Client-Go/browse_test.go` | results, TestMergeContinuedShortResponse, cps, t, TestMergeContinued, ... |
| `src/OPC-UA-Client-Go/mongo_commands.go` | valueString, methodArguments |
| `src/OPC-UA-Client-Go/mongo_commands_test.go` | w, t, err, TestMethodArgumentsEmpty, i, ... |
| `src/OPC-UA-Client-Go/robustness_test.go` | cancel, it, objects, closure@110, first, ... |
| `src/OPC-UA-Client-Go/secevents.go` | shown, secUnknownNodes, rest, shown, rest, ... |
| `src/OPC-UA-Client-Go/secevents_test.go` | evs, nodes, got, i, t, ... |
| `src/OPC-UA-Client-Go/subscribe.go` | names, addrs, name, shown, rejected, ... |
| `src/cs_data_processor-go/alarmlist.go` | models, alarmOp, deactivate, doc, pointKey, ... |
| `src/cs_data_processor-go/alarmlist_test.go` | t, v, m, keys, TestAlarmOpModels, ... |
| `src/cs_data_processor-go/process_test.go` | ok, sql, out, p, fd2, ... |
| `src/cs_data_processor-go/writers.go` | e, ok, ctx, docs, writeHistBatch, ... |
| `src/dnp3-go/internal/clientapp/handler.go` | values, HandleOctetString, info |
| `src/dnp3-go/internal/dnp3util/bus_test.go` | closure@82, err, TestBuildGroupsSeparateEndpoints, spec, t, ... |
| `src/go-common/jscommands/jscommands_test.go` | TestInsertOnlyPipeline, t, match, ok, p, ... |
| `src/go-common/jsmongo/bsonget_test.go` | doc, TestGetDocArrayAcceptsBothDocumentForms, got, t |
| `src/go-common/jsrtdata/jsrtdata_test.go` | t, doc, TestSourceDataUpdateExtraMerges, u |
| `src/go-common/jssecevents/helpers.go` | ua, CertDoc, sum, m, IsCertError, ... |
| `src/iccp/iccp-client/main.go` | now, err, chunk, skip, mappings, ... |
| `src/iccp/iccp-client/secevents.go` | structComponents, out, out, v, out, ... |
| `src/iccp/iccp-server/main_test.go` | conns, ref, ok, ds, TestBuildModel, ... |
| `src/iec60870-5/cmd/iec104server/main.go` | host, ipAllowed, a, err, remote, ... |
| `src/iec61850/iec61850_client/discovery.go` | i, co, noteControlAttribute, ld, into, ... |
| `src/iec61850/iec61850_client/loopback_test.go` | t, key, cancel, addr, ctx, ... |
| `src/iec61850/iec61850_server/change_stream.go` | pipeline, csPipeline, pipeline, topics |
| `src/iec61850/iec61850_server/model_builder.go` | out, end, end, i, list, ... |
| `src/iec61850/iec61850_server/model_builder_test.go` | built, lln0, i, conn, t, ... |
| `src/iec61850/iec61850_server/update_loop_test.go` | s, TestChangeStreamPipeline, withTopics, t, s, ... |
| `src/modbus-go/internal/clientapp/clientapp_test.go` | bind, t, id, b, blocks, ... |
| `src/modbus-go/internal/clientapp/connection.go` | endpoint, eps, eps |
| `src/modbus-go/internal/clientapp/rtupdate.go` | i, ops, models, Apply, Coll, ... |
| `src/modbus-go/internal/clientapp/secevents.go` | cert, t, cs, secHandshake, err, ... |
| `src/modbus-go/internal/mbcore/rtu.go` | out, out, b, OnIdle, predictRequestLength |
| `src/modbus-go/internal/serverapp/secevents.go` | rep, err, ve, rt, cert, ... |
| `src/modbus-go/internal/sunspecapp/connection.go` | endpoint, eps, eps |
| `src/modbus-go/internal/sunspecapp/secevents.go` | cert, e, cert, t, secHandshake, ... |
| `src/modbus-go/internal/sunspecapp/sunspecapp_test.go` | got, TestUnitZeroIsRefused, got, t |

## Connected Communities

- **cs_data_processor-go +23 dirs** (53 cross-edges)
- **OPC-UA-Client-Go +50 dirs** (43 cross-edges)
- **internal/serverapp +30 dirs** (34 cross-edges)
- **cs_data_processor-go +1 dirs · handleChange** (16 cross-edges)
- **cs_data_processor-go +24 dirs** (15 cross-edges)
- **OPC-UA-Client-Go +24 dirs** (11 cross-edges)
- **OPC-UA-Client-Go +2 dirs** (10 cross-edges)
- **iec61850/iec61850_client +4 dirs** (8 cross-edges)
- **cs_data_processor-go +3 dirs** (8 cross-edges)
- **iccp/iccp-client +2 dirs** (8 cross-edges)
- **internal/srvapp +30 dirs** (7 cross-edges)
- **go-common/jsconfig +8 dirs** (7 cross-edges)
- **internal/mbcore +12 dirs** (5 cross-edges)
- **OPC-UA-Client-Go · drainQueue** (4 cross-edges)
- **OPC-UA-Client-Go +1 dirs · TestIdentifyServer** (3 cross-edges)
- **internal/clientapp +7 dirs** (2 cross-edges)
- **internal/clientapp +5 dirs** (2 cross-edges)
- **iec61850/iec61850_server +1 dirs** (2 cross-edges)
- **internal/serverapp +2 dirs** (2 cross-edges)
- **internal/serverapp +13 dirs** (2 cross-edges)
- **internal/serverapp +10 dirs** (2 cross-edges)
- **internal/dnp3util · BuildGroups** (2 cross-edges)
- **OPC-UA-Client-Go +1 dirs · convertOPCValue** (1 cross-edges)
- **. +1 dirs · TLSDoc** (1 cross-edges)
- **go-common/jsrtdata · SourceDataUpdate** (1 cross-edges)
- **OPC-UA-Client-Go +1 dirs · commandVariant** (1 cross-edges)
- **. +3 dirs · LoadKeyPair** (1 cross-edges)
- **OPC-UA-Client-Go +11 dirs** (1 cross-edges)
- **OPC-UA-Client-Go +4 dirs** (1 cross-edges)
- **go-common/jssecevents +3 dirs** (1 cross-edges)
- **internal/dnp3sec +3 dirs** (1 cross-edges)
- **internal/serverapp +3 dirs** (1 cross-edges)
- **internal/mbcore +3 dirs · ParseAsdu** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-262")
explore(operation:"context", task:"understand OPC-UA-Client-Go +17 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
