---
name: gortex-opc-ua-client-go-22-dirs
description: "Work in the OPC-UA-Client-Go +22 dirs area — 844 symbols across 57 files (52% cohesion)"
---

# OPC-UA-Client-Go +22 dirs

844 symbols | 57 files | 52% cohesion

## When to Use

Use this skill when working on files in:
- ``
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
- `src/cs_data_processor-go/alarmlist_test.go`
- `src/cs_data_processor-go/metrics.go`
- `src/cs_data_processor-go/process_test.go`
- `src/cs_data_processor-go/writers.go`
- `src/cs_data_processor/commstatus.test.js`
- `src/dnp3-go/internal/clientapp/autocreate.go`
- `src/dnp3-go/internal/clientapp/handler.go`
- `src/dnp3-go/internal/clientapp/loopback_test.go`
- `src/dnp3-go/internal/clientapp/mongoupdate.go`
- `src/dnp3-go/internal/clientapp/robustness_test.go`
- `src/dnp3-go/internal/dnp3sec/dnp3sec.go`
- `src/dnp3-go/internal/dnp3sec/dnp3sec_test.go`
- `src/dnp3-go/internal/dnp3sec/loopback_test.go`
- `src/dnp3-go/internal/dnp3sec/server.go`
- `src/dnp3-go/internal/dnp3util/bus_test.go`
- `src/dnp3-go/internal/dnp3util/robustness_test.go`
- `src/dnp3-go/internal/dnp3util/testutil_test.go`
- `src/dnp3-go/internal/serverapp/engine.go`
- `src/dnp3-go/internal/serverapp/model.go`
- `src/go-common/jscommands/jscommands_test.go`
- `src/go-common/jsmongo/bsonget_test.go`
- `src/go-common/jsrtdata/jsrtdata_test.go`
- `src/iccp/iccp-client/main.go`
- `src/iccp/iccp-client/main_test.go`
- `src/iccp/iccp-client/secevents.go`
- `src/iccp/iccp-server/main_test.go`
- `src/iec60870-5/cmd/iec104server/main.go`
- `src/iec60870-5/internal/cliapp/writer_test.go`
- `src/iec60870-5/internal/iecsec/server.go`
- `src/iec60870-5/internal/iecsec/server_test.go`
- `src/iec61850/iec61850_client/discovery.go`
- `src/iec61850/iec61850_client/loopback_test.go`
- `src/iec61850/iec61850_client/reports.go`
- `src/iec61850/iec61850_server/change_stream.go`
- `src/iec61850/iec61850_server/model_builder.go`
- `src/iec61850/iec61850_server/model_builder_test.go`
- `src/iec61850/iec61850_server/update_loop_test.go`
- `src/modbus-go/internal/clientapp/clientapp_test.go`
- `src/modbus-go/internal/clientapp/connection.go`
- `src/modbus-go/internal/clientapp/rtupdate.go`
- `src/modbus-go/internal/mbcore/rtu.go`
- `src/modbus-go/internal/mbnet/front.go`
- `src/modbus-go/internal/serverapp/secevents.go`
- `src/modbus-go/internal/serverapp/serverapp_test.go`
- `src/modbus-go/internal/sunspecapp/connection.go`
- `src/modbus-go/internal/sunspecapp/sunspecapp_test.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | MustParseAddrPort, min, Now, PrefixFrom, Contains, ... |
| `src/OPC-UA-Client-Go/autotag.go` | ok, results, high, nodeInfo, err, ... |
| `src/OPC-UA-Client-Go/backoff_test.go` | cli, addrs, TestValueReadChunkIsUsed, t, conn, ... |
| `src/OPC-UA-Client-Go/browse.go` | began, duplicates, cancel, rootPath, batch, ... |
| `src/OPC-UA-Client-Go/browse_test.go` | t, TestMergeContinued, TestContinuationPoints, continued, cps, ... |
| `src/OPC-UA-Client-Go/mongo_commands.go` | valueString, methodArguments |
| `src/OPC-UA-Client-Go/mongo_commands_test.go` | want, in, w, t, TestMethodArguments, ... |
| `src/OPC-UA-Client-Go/robustness_test.go` | TestAutotagDoesNotDuplicateMonitoredItems, run, ctx, closure@110, seen, ... |
| `src/OPC-UA-Client-Go/secevents.go` | status, now, n, rest, sent, ... |
| `src/OPC-UA-Client-Go/secevents_test.go` | nodes, t, nodes, i, got, ... |
| `src/OPC-UA-Client-Go/subscribe.go` | shown, name, logRejected, more, a, ... |
| `src/cs_data_processor-go/alarmlist_test.go` | t, v, v, k, ok, ... |
| `src/cs_data_processor-go/metrics.go` | newMetrics, s, c, m |
| `src/cs_data_processor-go/process_test.go` | sdu, TestDigitalChangeProducesUpdateSoeAndHist, TestAnalogQualifierAndDeadBand, u, p, ... |
| `src/cs_data_processor-go/writers.go` | sqlText, writeHistBatch, docs, ctx, histColl, ... |
| `src/cs_data_processor/commstatus.test.js` | conn |
| `src/dnp3-go/internal/clientapp/autocreate.go` | newTag, key, unmark, doc, conn |
| `src/dnp3-go/internal/clientapp/handler.go` | values, info, HandleOctetString |
| `src/dnp3-go/internal/clientapp/loopback_test.go` | t, what, waitFor, cond, deadline |
| `src/dnp3-go/internal/clientapp/mongoupdate.go` | we, t, tctx, rtd, tagExists, ... |
| `src/dnp3-go/internal/clientapp/robustness_test.go` | tags, TestFailedInsertUnmarksTheAddress, rtd, err, err, ... |
| `src/dnp3-go/internal/dnp3sec/dnp3sec.go` | peerBase, p, id |
| `src/dnp3-go/internal/dnp3sec/dnp3sec_test.go` | doc, s, late, c, TestServerKnownAndSeeded, ... |
| `src/dnp3-go/internal/dnp3sec/loopback_test.go` | waitFor, deadline, t, what, cond |
| `src/dnp3-go/internal/dnp3sec/server.go` | throttle, ip, refused, kip, mu, ... |
| `src/dnp3-go/internal/dnp3util/bus_test.go` | closure@82, num, g, TestBuildGroupsSeparateEndpoints, closure@126, ... |
| `src/dnp3-go/internal/dnp3util/robustness_test.go` | err, t, TestLinkAddressOutOfRange |
| `src/dnp3-go/internal/dnp3util/testutil_test.go` | waitForCond, t, cond, what, deadline |
| `src/dnp3-go/internal/serverapp/engine.go` | linkChanged, closure@226, gen, up |
| `src/dnp3-go/internal/serverapp/model.go` | MatchesTopic, group1, t |
| `src/go-common/jscommands/jscommands_test.go` | TestInsertOnlyPipeline, p, stage, ok, t, ... |
| `src/go-common/jsmongo/bsonget_test.go` | TestGetDocArrayAcceptsBothDocumentForms, t, doc, got |
| `src/go-common/jsrtdata/jsrtdata_test.go` | TestSourceDataUpdateExtraMerges, u, t, doc |
| `src/iccp/iccp-client/main.go` | start, m, dropped, performPoll, count, ... |
| `src/iccp/iccp-client/main_test.go` | upd, dv, TestDataValueToUpdateStates, c, t, ... |
| `src/iccp/iccp-client/secevents.go` | c, f, out, structComponents, ok, ... |
| `src/iccp/iccp-server/main_test.go` | ref, conns, t, got, tags, ... |
| `src/iec60870-5/cmd/iec104server/main.go` | out, endpointKey, srv104, a, sessMu, ... |
| `src/iec60870-5/internal/cliapp/writer_test.go` | v, t, deadline, ctx, doc, ... |
| `src/iec60870-5/internal/iecsec/server.go` | e, ip, at, id, kip, ... |
| `src/iec60870-5/internal/iecsec/server_test.go` | t, ok, ok, i, n, ... |
| `src/iec61850/iec61850_client/discovery.go` | phase, item, i, doPath, co, ... |
| `src/iec61850/iec61850_client/loopback_test.go` | ctx, TestLoopbackDiscovery, entry, addr, err, ... |
| `src/iec61850/iec61850_client/reports.go` | err, entryIDRefused |
| `src/iec61850/iec61850_server/change_stream.go` | csPipeline, topics, pipeline, pipeline |
| `src/iec61850/iec61850_server/model_builder.go` | out, size, i, end, list, ... |
| `src/iec61850/iec61850_server/model_builder_test.go` | lln0, ds, i, built, total, ... |
| `src/iec61850/iec61850_server/update_loop_test.go` | t, TestChangeStreamPipeline, s, s, p, ... |
| `src/modbus-go/internal/clientapp/clientapp_test.go` | t, t, bs, first, asdu, ... |
| `src/modbus-go/internal/clientapp/connection.go` | eps, eps, endpoint |
| `src/modbus-go/internal/clientapp/rtupdate.go` | i, MongoSink, Apply, ops, Coll, ... |
| `src/modbus-go/internal/mbcore/rtu.go` | out, predictRequestLength, out, OnIdle, b |
| `src/modbus-go/internal/mbnet/front.go` | Arm, buffered |
| `src/modbus-go/internal/serverapp/secevents.go` | set, rt, rep |
| `src/modbus-go/internal/serverapp/serverapp_test.go` | st, deadline, n, known, n, ... |
| `src/modbus-go/internal/sunspecapp/connection.go` | endpoint, eps, eps |
| `src/modbus-go/internal/sunspecapp/sunspecapp_test.go` | got, got, t, TestUnitZeroIsRefused |

## Connected Communities

- **cs_data_processor-go +25 dirs** (65 cross-edges)
- **OPC-UA-Client-Go +49 dirs** (55 cross-edges)
- **iec61850/iec61850_client +27 dirs** (27 cross-edges)
- **cs_data_processor-go +1 dirs · handleChange** (16 cross-edges)
- **cs_data_processor-go +24 dirs** (15 cross-edges)
- **OPC-UA-Client-Go +23 dirs** (12 cross-edges)
- **cs_data_processor-go +3 dirs** (11 cross-edges)
- **OPC-UA-Client-Go +2 dirs** (10 cross-edges)
- **internal/srvapp +29 dirs** (8 cross-edges)
- **iccp/iccp-client +2 dirs** (8 cross-edges)
- **iec61850/iec61850_client +4 dirs** (8 cross-edges)
- **internal/mbcore +12 dirs** (7 cross-edges)
- **internal/dnp3sec +3 dirs · TestLoopbackOverTheDriverBus** (6 cross-edges)
- **internal/serverapp +14 dirs** (4 cross-edges)
- **OPC-UA-Client-Go · drainQueue** (4 cross-edges)
- **internal/serverapp +10 dirs** (3 cross-edges)
- **OPC-UA-Client-Go +1 dirs · TestIdentifyServer** (3 cross-edges)
- **internal/serverapp +2 dirs · TestWatcherPipelineAndRestart** (3 cross-edges)
- **internal/dnp3util · BuildGroups** (3 cross-edges)
- **internal/clientapp +5 dirs** (2 cross-edges)
- **internal/iecsec · TestClientIdentityChangesAcross…** (2 cross-edges)
- **OPC-UA-Client-Go +12 dirs** (2 cross-edges)
- **internal/serverapp +13 dirs** (2 cross-edges)
- **iccp/iccp-client +3 dirs** (2 cross-edges)
- **OPC-UA-Client-Go +4 dirs** (2 cross-edges)
- **internal/clientapp +7 dirs** (2 cross-edges)
- **iec61850/iec61850_server +1 dirs** (2 cross-edges)
- **. +1 dirs · TLSDoc** (1 cross-edges)
- **internal/mbcore +3 dirs · ParseAsdu** (1 cross-edges)
- **internal/dnp3sec +3 dirs · TLSVersionName** (1 cross-edges)
- **internal/dnp3util · Connect** (1 cross-edges)
- **internal/clientapp +1 dirs** (1 cross-edges)
- **internal/sunspecapp +6 dirs** (1 cross-edges)
- **go-common/jsrtdata · SourceDataUpdate** (1 cross-edges)
- **. +3 dirs · seed** (1 cross-edges)
- **internal/loopback +2 dirs** (1 cross-edges)
- **internal/clientapp +2 dirs · TestLoopbackIntegrityPoll** (1 cross-edges)
- **internal/serverapp +3 dirs** (1 cross-edges)
- **go-common/jssecevents +2 dirs** (1 cross-edges)
- **internal/serverapp +6 dirs** (1 cross-edges)
- **OPC-UA-Client-Go +1 dirs · commandVariant** (1 cross-edges)
- **OPC-UA-Client-Go +1 dirs · convertOPCValue** (1 cross-edges)
- **cs_data_processor-go · Observe** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-262")
explore(operation:"context", task:"understand OPC-UA-Client-Go +22 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
