---
name: gortex-opc-ua-client-go-50-dirs
description: "Work in the OPC-UA-Client-Go +50 dirs area — 2969 symbols across 132 files (74% cohesion)"
---

# OPC-UA-Client-Go +50 dirs

2969 symbols | 132 files | 74% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:github.com/dscsystems/go-iec61850/client`
- `external-call::dep:github.com/dscsystems/go-iec61850/server`
- `external-call::dep:github.com/gopcua/opcua`
- `external-call::dep:github.com/riclolsen/go-iecp5/cs101`
- `external-call::dep:github.com/riclolsen/go-iecp5/cs103`
- `external-call::dep:github.com/riclolsen/go-iecp5/secevent`
- `external-call::dep:go.mongodb.org/mongo-driver/v2/mongo`
- `external-call::dep:go.mongodb.org/mongo-driver/v2/mongo/options`
- `external-call::dep:pathlib.Path`
- `src/AdminUI/src/components/TabularViewerPage.vue`
- `src/OPC-UA-Client-Go/autotag.go`
- `src/OPC-UA-Client-Go/backoff_test.go`
- `src/OPC-UA-Client-Go/browse.go`
- `src/OPC-UA-Client-Go/browse_test.go`
- `src/OPC-UA-Client-Go/config.go`
- `src/OPC-UA-Client-Go/main.go`
- `src/OPC-UA-Client-Go/mongo_commands.go`
- `src/OPC-UA-Client-Go/mongo_update.go`
- `src/OPC-UA-Client-Go/redundancy.go`
- `src/OPC-UA-Client-Go/robustness_test.go`
- `src/OPC-UA-Client-Go/secevents.go`
- `src/OPC-UA-Client-Go/security.go`
- `src/OPC-UA-Client-Go/security_test.go`
- `src/OPC-UA-Client-Go/session.go`
- `src/OPC-UA-Client-Go/startup.go`
- `src/OPC-UA-Client-Go/subscribe.go`
- `src/OPC-UA-Client-Go/uaconv.go`
- `src/OPC-UA-Client-Go/uaconv_test.go`
- `src/calculations/calculations.go`
- `src/cs_data_processor-go/config.go`
- `src/cs_data_processor-go/metrics.go`
- `src/dnp3-go/cmd/dnp3client/main.go`
- `src/dnp3-go/cmd/dnp3server/main.go`
- `src/dnp3-go/internal/clientapp/autocreate.go`
- `src/dnp3-go/internal/clientapp/commands.go`
- `src/dnp3-go/internal/clientapp/engine.go`
- `src/dnp3-go/internal/clientapp/handler.go`
- `src/dnp3-go/internal/clientapp/model.go`
- `src/dnp3-go/internal/clientapp/mongoupdate.go`
- `src/dnp3-go/internal/clientapp/reconnect_test.go`
- `src/dnp3-go/internal/clientapp/robustness_test.go`
- `src/dnp3-go/internal/clientapp/scans.go`
- `src/dnp3-go/internal/dnp3sec/client.go`
- `src/dnp3-go/internal/dnp3sec/server.go`
- `src/dnp3-go/internal/dnp3util/bus.go`
- `src/dnp3-go/internal/dnp3util/countchan.go`
- `src/dnp3-go/internal/dnp3util/robustness_test.go`
- `src/dnp3-go/internal/serverapp/engine.go`
- `src/dnp3-go/internal/serverapp/stats.go`
- `src/go-common/jscommands/jscommands.go`
- `src/go-common/jsconfig/jsconfig.go`
- `src/go-common/jsconfig/jsconfig_test.go`
- `src/go-common/jslog/jslog.go`
- `src/go-common/jslog/slogbridge.go`
- `src/go-common/jsmodel/jsmodel.go`
- `src/go-common/jsmongo/bsonget.go`
- `src/go-common/jsmongo/jsmongo.go`
- `src/go-common/jsredundancy/jsredundancy.go`
- `src/go-common/jsredundancy/jsredundancy_test.go`
- `src/go-common/jssecevents/jssecevents.go`
- `src/go-common/jssecevents/jssecevents_test.go`
- `src/go-common/jsstats/jsstats.go`
- `src/go-common/jstags/jstags.go`
- `src/go-common/jstags/jstags_test.go`
- `src/iccp/iccp-client/config.go`
- `src/iccp/iccp-client/logger.go`
- `src/iccp/iccp-client/main.go`
- `src/iccp/iccp-client/secevents.go`
- `src/iccp/iccp-server/config.go`
- `src/iccp/iccp-server/logger.go`
- `src/iec60870-5/cmd/iec101client/main.go`
- `src/iec60870-5/cmd/iec101server/main.go`
- `src/iec60870-5/cmd/iec103client/main.go`
- `src/iec60870-5/cmd/iec104client/main.go`
- `src/iec60870-5/cmd/iec104server/main.go`
- `src/iec60870-5/internal/cliapp/autotag.go`
- `src/iec60870-5/internal/cliapp/autotag_test.go`
- `src/iec60870-5/internal/cliapp/engine.go`
- `src/iec60870-5/internal/cliapp/writer_test.go`
- `src/iec60870-5/internal/conv/types.go`
- `src/iec60870-5/internal/iecsec/client.go`
- `src/iec60870-5/internal/iecsec/iecsec.go`
- `src/iec60870-5/internal/jscfg/jscfg.go`
- `src/iec60870-5/internal/model/model.go`
- `src/iec60870-5/internal/mongoutil/loadcfg.go`
- `src/iec60870-5/internal/srvapp/autotag.go`
- `src/iec60870-5/internal/srvapp/engine.go`
- `src/iec60870-5/internal/srvapp/flow_test.go`
- `src/iec60870-5/internal/testmongo/testmongo.go`
- `src/iec61850/iec61850_client/connection.go`
- `src/iec61850/iec61850_client/main.go`
- `src/iec61850/iec61850_client/mongo_commands.go`
- `src/iec61850/iec61850_client/mongo_update.go`
- `src/iec61850/iec61850_client/redundancy.go`
- `src/iec61850/iec61850_client/reports.go`
- `src/iec61850/iec61850_client/review_fixes_test.go`
- `src/iec61850/iec61850_client/secevents.go`
- `src/iec61850/iec61850_client/startup.go`
- `src/iec61850/iec61850_client/tags_creation.go`
- `src/iec61850/iec61850_client/tags_creation_test.go`
- `src/iec61850/iec61850_server/change_stream.go`
- `src/iec61850/iec61850_server/config.go`
- `src/iec61850/iec61850_server/controls.go`
- `src/iec61850/iec61850_server/controls_test.go`
- `src/iec61850/iec61850_server/loopback_test.go`
- `src/iec61850/iec61850_server/main.go`
- `src/iec61850/iec61850_server/manifest.go`
- `src/iec61850/iec61850_server/points.go`
- `src/iec61850/iec61850_server/review_fixes_test.go`
- `src/iec61850/iec61850_server/secevents.go`
- `src/iec61850/iec61850_server/selftest.go`
- `src/iec61850/iec61850_server/server.go`
- `src/iec61850/iec61850_server/startup.go`
- `src/iec61850/iec61850_server/stats.go`
- `src/iec61850/iec61850_server/update_loop.go`
- `src/modbus-go/cmd/modbusclient/main.go`
- `src/modbus-go/cmd/modbusserver/main.go`
- `src/modbus-go/cmd/sunspecclient/main.go`
- `src/modbus-go/internal/clientapp/app.go`
- `src/modbus-go/internal/clientapp/autotag.go`
- `src/modbus-go/internal/clientapp/commands.go`
- `src/modbus-go/internal/clientapp/connection.go`
- `src/modbus-go/internal/clientapp/rtupdate.go`
- `src/modbus-go/internal/drv/drv.go`
- `src/modbus-go/internal/loopback/secevents_test.go`
- `src/modbus-go/internal/mbnet/front.go`
- `src/modbus-go/internal/serverapp/app.go`
- `src/modbus-go/internal/serverapp/server.go`
- `src/modbus-go/internal/serverapp/watcher.go`
- `src/modbus-go/internal/sunspecapp/app.go`
- `src/modbus-go/internal/sunspecapp/sunspecapp_test.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | NewTimer, Intn, close, Unmarshal, Notify, ... |
| `external-call::dep:github.com/dscsystems/go-iec61850/client` | github.com/dscsystems/go-iec61850/client |
| `external-call::dep:github.com/dscsystems/go-iec61850/server` | github.com/dscsystems/go-iec61850/server |
| `external-call::dep:github.com/gopcua/opcua` | github.com/gopcua/opcua |
| `external-call::dep:github.com/riclolsen/go-iecp5/cs101` | github.com/riclolsen/go-iecp5/cs101 |
| `external-call::dep:github.com/riclolsen/go-iecp5/cs103` | github.com/riclolsen/go-iecp5/cs103 |
| `external-call::dep:github.com/riclolsen/go-iecp5/secevent` | github.com/riclolsen/go-iecp5/secevent |
| `external-call::dep:go.mongodb.org/mongo-driver/v2/mongo` | go.mongodb.org/mongo-driver/v2/mongo |
| `external-call::dep:go.mongodb.org/mongo-driver/v2/mongo/options` | go.mongodb.org/mongo-driver/v2/mongo/options |
| `external-call::dep:pathlib.Path` | pathlib.Path |
| `src/AdminUI/src/components/TabularViewerPage.vue` | fontInc, ackAll, onRowClick, silenceBeep, onKeydown |
| `src/OPC-UA-Client-Go/autotag.go` | i, cli, strValue, path, isArray, ... |
| `src/OPC-UA-Client-Go/backoff_test.go` | got, prev, got, i, t, ... |
| `src/OPC-UA-Client-Go/browse.go` | isEncodingLimit, code, err |
| `src/OPC-UA-Client-Go/browse_test.go` | t, TestIsEncodingLimit |
| `src/OPC-UA-Client-Go/config.go` | TagKeys, LocalCertFilePath, TimeoutMs, ListMon, SetNodeDetails, ... |
| `src/OPC-UA-Client-Go/main.go` | docs, ctx, coll, cancel, docs, ... |
| `src/OPC-UA-Client-Go/mongo_commands.go` | reason, connNumber, queue, err, ok, ... |
| `src/OPC-UA-Client-Go/mongo_update.go` | mongoUpdateLoop, ctx, ov, conns, writes, ... |
| `src/OPC-UA-Client-Go/redundancy.go` | closure@62, updateConnectionStats, conn, id, e, ... |
| `src/OPC-UA-Client-Go/robustness_test.go` | TestSessionHealthFailureIsKeptOnce, t, t, h, err, ... |
| `src/OPC-UA-Client-Go/secevents.go` | identifyLoop, secCommandFailed, service, identifySignal, detail, ... |
| `src/OPC-UA-Client-Go/security.go` | cfg, uaAppConfig, doc, err, found, ... |
| `src/OPC-UA-Client-Go/security_test.go` | got, t, cfg, dir, TestReadUAConfigXMLMissingFileUsesDefaults, ... |
| `src/OPC-UA-Client-Go/session.go` | discovered, tokenType, err, wasConnected, cli, ... |
| `src/OPC-UA-Client-Go/startup.go` | err, cfg, args, instanceNumber, path, ... |
| `src/OPC-UA-Client-Go/subscribe.go` | jsonStr, conn, err, err, resp, ... |
| `src/OPC-UA-Client-Go/uaconv.go` | ok, statusCodeName, c, statusIsGood, c, ... |
| `src/OPC-UA-Client-Go/uaconv_test.go` | t, got, got, TestStatusCodeName |
| `src/calculations/calculations.go` | mongoClient, mongoConnect, mongoClient, mongoClient, colRTD, ... |
| `src/cs_data_processor-go/config.go` | MongoDatabaseName, TLSClientKeyPassword, SoeWriteLinger, LogLevel, CSMaxAwaitTime, ... |
| `src/cs_data_processor-go/metrics.go` | cfg, SetConfig |
| `src/dnp3-go/cmd/dnp3client/main.go` | main, cfg, path, args, err |
| `src/dnp3-go/cmd/dnp3server/main.go` | cfg, path, err, main, args |
| `src/dnp3-go/internal/clientapp/autocreate.go` | cmdGroup, docs, unmark, key, docs, ... |
| `src/dnp3-go/internal/clientapp/commands.go` | group, err, err, ts, cmd, ... |
| `src/dnp3-go/internal/clientapp/engine.go` | stopSessions, cli, cancel, p, ok, ... |
| `src/dnp3-go/internal/clientapp/handler.go` | EndFragment |
| `src/dnp3-go/internal/clientapp/model.go` | StopAddress, RangeScan, Group, Period, Connected, ... |
| `src/dnp3-go/internal/clientapp/mongoupdate.go` | err, db, created, tctx, conn, ... |
| `src/dnp3-go/internal/clientapp/reconnect_test.go` | closure@102, baseline, cancel, i, closure@97, ... |
| `src/dnp3-go/internal/clientapp/robustness_test.go` | TestStandbyDoesNotInvalidate, TestFailedInsertUnmarksTheAddress, conn, closure@61, err, ... |
| `src/dnp3-go/internal/clientapp/scans.go` | err, mode, ctx, session, registerClassScans, ... |
| `src/dnp3-go/internal/dnp3sec/client.go` | flood, identity, Client, peer, keys, ... |
| `src/dnp3-go/internal/dnp3sec/server.go` | cctx, err, chk, Run, rt, ... |
| `src/dnp3-go/internal/dnp3util/bus.go` | Stats |
| `src/dnp3-go/internal/dnp3util/countchan.go` | PeerInfo |
| `src/dnp3-go/internal/dnp3util/robustness_test.go` | ctx, accepted, err, err, err, ... |
| `src/dnp3-go/internal/serverapp/engine.go` | resumeToken, db, err, err, db, ... |
| `src/dnp3-go/internal/serverapp/stats.go` | updCtx, cancel, ctx, writeKeepAlive, db, ... |
| `src/go-common/jscommands/jscommands.go` | InsertOnlyPipeline |
| `src/go-common/jsconfig/jsconfig.go` | n, Load, args, err, argv, ... |
| `src/go-common/jsconfig/jsconfig_test.go` | err, a, cfg, t, a, ... |
| `src/go-common/jslog/jslog.go` | now, a, Log, init, dirty, ... |
| `src/go-common/jslog/slogbridge.go` | NewTextSlogger, prefix, NewStackLogger |
| `src/go-common/jsmodel/jsmodel.go` | ActiveNodeKeepAliveTimeTag, inst, ProtocolDriver, NodeAllowed, NodeNames, ... |
| `src/go-common/jsmongo/bsonget.go` | key, ok, def, v, doc, ... |
| `src/go-common/jsmongo/jsmongo.go` | ctx, db, cancel, cancel, cli, ... |
| `src/go-common/jsredundancy/jsredundancy.go` | ctx, t, err, db, OnActivate, ... |
| `src/go-common/jsredundancy/jsredundancy_test.go` | c, stalls, t, c, t, ... |
| `src/go-common/jssecevents/jssecevents.go` | NewWriter, s, cfg, closure@206, dropped, ... |
| `src/go-common/jssecevents/jssecevents_test.go` | other, o, t, e, TestEmitCompletesAndNeverBlocks, ... |
| `src/go-common/jsstats/jsstats.go` | Extra, NodeName, Bool, Write, set, ... |
| `src/go-common/jstags/jstags.go` | fctx, timeout, base, coll, cancel, ... |
| `src/go-common/jstags/jstags_test.go` | got, t, k, TestKeyAllocatorIncrementsAfterSeed, got |
| `src/iccp/iccp-client/config.go` | ctx, client, connStr, mongoConnect, cfg, ... |
| `src/iccp/iccp-client/logger.go` | CheckFatalError, err |
| `src/iccp/iccp-client/main.go` | client |
| `src/iccp/iccp-client/secevents.go` | classifyCommandError, se, dae, err |
| `src/iccp/iccp-server/config.go` | connStr, connStr, mongoConnect, err, connStr, ... |
| `src/iccp/iccp-server/logger.go` | err, CheckFatalError |
| `src/iec60870-5/cmd/iec101client/main.go` | client, mu, closure@349, cntTestCommand, stopClient, ... |
| `src/iec60870-5/cmd/iec101server/main.go` | main, rep, err, engine, err, ... |
| `src/iec60870-5/cmd/iec103client/main.go` | cntTimeSync, err, err, supervise, cntGI, ... |
| `src/iec60870-5/cmd/iec104client/main.go` | err, client, c, scheme, cli, ... |
| `src/iec60870-5/cmd/iec104server/main.go` | params, err, err, sref, rep, ... |
| `src/iec60870-5/internal/cliapp/autotag.go` | topKey, GetNextAutoKey, cancel, res, srv, ... |
| `src/iec60870-5/internal/cliapp/autotag_test.go` | ioa, e, c, db, ins, ... |
| `src/iec60870-5/internal/cliapp/engine.go` | err, ctx, Active, nodeName, buildWrites, ... |
| `src/iec60870-5/internal/cliapp/writer_test.go` | err, TestMongoWriterLatency, r, testValue, closure@99, ... |
| `src/iec60870-5/internal/conv/types.go` | HasSourceTimestamp, Address, Cot, TimestampOk, Value, ... |
| `src/iec60870-5/internal/iecsec/client.go` | err, k, ok, mac, c, ... |
| `src/iec60870-5/internal/iecsec/iecsec.go` | cve, closure@188, stats, e, e, ... |
| `src/iec60870-5/internal/jscfg/jscfg.go` | Read, err, instanceNumber, cerr, err, ... |
| `src/iec60870-5/internal/model/model.go` | PeerIdentificationVal, GiIntervalVal, MultiActiveVal, CommandsEnabledVal |
| `src/iec60870-5/internal/mongoutil/loadcfg.go` | db, instanceNumber, cur, nodeName, cancel, ... |
| `src/iec60870-5/internal/srvapp/autotag.go` | autoCA, lastDigCmd, ucancel, lastAnaCmd, d, ... |
| `src/iec60870-5/internal/srvapp/engine.go` | New, targets, MaintainMongo, batch, cancel, ... |
| `src/iec60870-5/internal/srvapp/flow_test.go` | InterrogationHandler, pack |
| `src/iec60870-5/internal/testmongo/testmongo.go` | Start, ctx, cancel, lastErr, closure@92, ... |
| `src/iec61850/iec61850_client/connection.go` | wait, isAssociationDown, cancelDial, err, runConnection, ... |
| `src/iec61850/iec61850_client/main.go` | cancel, ctx, cfg, cancel, conns, ... |
| `src/iec61850/iec61850_client/mongo_commands.go` | err, logControlError, collCmds, pipeline, ctlVal, ... |
| `src/iec61850/iec61850_client/mongo_update.go` | queueCommandLink, key, writes, collRTD, conn, ... |
| `src/iec61850/iec61850_client/redundancy.go` | collConns, k, entries, ctx, cfg, ... |
| `src/iec61850/iec61850_client/reports.go` | dataSetDot, conn, installReportDiagnostics, cli, seqSeen, ... |
| `src/iec61850/iec61850_client/review_fixes_test.go` | stopped, TestTimeoutMeansAssociationDown, t, cancel |
| `src/iec61850/iec61850_client/secevents.go` | e, ref, secCommandRefused, ce, kind, ... |
| `src/iec61850/iec61850_client/startup.go` | instanceNumber, readConfigFile, cfg, path, libLogger, ... |
| `src/iec61850/iec61850_client/tags_creation.go` | pointKey, ref, fc |
| `src/iec61850/iec61850_client/tags_creation_test.go` | iv, conn, t, m, TestExistingTagIsMatchedByReferenceNotName |
| `src/iec61850/iec61850_server/change_stream.go` | g, db, err, err, err, ... |
| `src/iec61850/iec61850_server/config.go` | logBanner |
| `src/iec61850/iec61850_server/controls.go` | cancel, cli, commandInserterLoop, closure@84, ref, ... |
| `src/iec61850/iec61850_server/controls_test.go` | err, asControlError, target |
| `src/iec61850/iec61850_server/loopback_test.go` | busy, t, gw, err, cancel, ... |
| `src/iec61850/iec61850_server/main.go` | loadInstance, err, cancel, err, sec, ... |
| `src/iec61850/iec61850_server/manifest.go` | built, fname, path, path, st, ... |
| `src/iec61850/iec61850_server/points.go` | conn, err, selectPoints, points, ctx, ... |
| `src/iec61850/iec61850_server/review_fixes_test.go` | err, ctx, gw, err, deadline, ... |
| `src/iec61850/iec61850_server/secevents.go` | rt, rt, run, closure@414, err, ... |
| `src/iec61850/iec61850_server/selftest.go` | cancel, bulk, built, err, mp, ... |
| `src/iec61850/iec61850_server/server.go` | opts, Stop, maxConns, conn, opts, ... |
| `src/iec61850/iec61850_server/startup.go` | err, path, args, err, instanceNumber, ... |
| `src/iec61850/iec61850_server/stats.go` | err, err, db, err, g, ... |
| `src/iec61850/iec61850_server/update_loop.go` | closure@206, g, updateLoop, n, enqueueUpdate, ... |
| `src/modbus-go/cmd/modbusclient/main.go` | main |
| `src/modbus-go/cmd/modbusserver/main.go` | main |
| `src/modbus-go/cmd/sunspecclient/main.go` | main |
| `src/modbus-go/internal/clientapp/app.go` | ctl, origin, Main, err, err, ... |
| `src/modbus-go/internal/clientapp/autotag.go` | err, err, cfg, cancel, asdu, ... |
| `src/modbus-go/internal/clientapp/commands.go` | Watch, pipeline, connNumber, onInsert, cs, ... |
| `src/modbus-go/internal/clientapp/connection.go` | ctx, lastErr, blocks, ctx, ex, ... |
| `src/modbus-go/internal/clientapp/rtupdate.go` | Pending |
| `src/modbus-go/internal/drv/drv.go` | doc, AppDefs, err, n, ctx, ... |
| `src/modbus-go/internal/loopback/secevents_test.go` | vendor, HandleDeviceIdentification, HandleDiscreteInputs, HandleInputRegisters, identDevice, ... |
| `src/modbus-go/internal/mbnet/front.go` | err, Logger, isTimeout, log, ne |
| `src/modbus-go/internal/serverapp/app.go` | secWriter, ctl, fctx, servers, srv, ... |
| `src/modbus-go/internal/serverapp/server.go` | f, SetFeeder |
| `src/modbus-go/internal/serverapp/watcher.go` | opts, lost, closure@210, lost, err, ... |
| `src/modbus-go/internal/sunspecapp/app.go` | argv, Main |
| `src/modbus-go/internal/sunspecapp/sunspecapp_test.go` | t, addr, cfg, br, cl, ... |

## Entry Points

- `src/iec60870-5/cmd/iec104server/main.go::main`
- `src/iec60870-5/cmd/iec104client/main.go::main`
- `src/iec60870-5/cmd/iec101server/main.go::main`
- `src/iec60870-5/cmd/iec101client/main.go::main`
- `src/iec60870-5/cmd/iec103client/main.go::main`

## Connected Communities

- **internal/serverapp +30 dirs** (229 cross-edges)
- **OPC-UA-Client-Go +17 dirs** (135 cross-edges)
- **cs_data_processor-go +23 dirs** (122 cross-edges)
- **internal/srvapp +30 dirs** (106 cross-edges)
- **cs_data_processor-go +24 dirs** (69 cross-edges)
- **internal/serverapp +12 dirs** (52 cross-edges)
- **OPC-UA-Client-Go +24 dirs** (42 cross-edges)
- **OPC-UA-Client-Go +11 dirs** (30 cross-edges)
- **internal/serverapp +6 dirs** (28 cross-edges)
- **iec61850/iec61850_server +1 dirs** (18 cross-edges)
- **internal/serverapp +13 dirs** (16 cross-edges)
- **go-common/jsconfig +8 dirs** (14 cross-edges)
- **internal/mbcore +12 dirs** (14 cross-edges)
- **. +4 dirs** (13 cross-edges)
- **iec61850/iec61850_client +4 dirs** (12 cross-edges)
- **OPC-UA-Client-Go +2 dirs** (12 cross-edges)
- **go-common/jsconfig** (10 cross-edges)
- **internal/sunspecapp +3 dirs** (8 cross-edges)
- **OPC-UA-Client-Go +5 dirs** (7 cross-edges)
- **internal/serverapp +10 dirs** (7 cross-edges)
- **OPC-UA-Client-Go · drainQueue** (7 cross-edges)
- **internal/sunspecapp +6 dirs** (6 cross-edges)
- **internal/clientapp +2 dirs · TestLoopbackIntegrityPoll** (6 cross-edges)
- **OPC-UA-Client-Go +4 dirs** (6 cross-edges)
- **internal/clientapp +7 dirs** (5 cross-edges)
- **internal/clientapp · readBlock** (5 cross-edges)
- **go-common/jsrtdata +1 dirs** (5 cross-edges)
- **iec60870-5** (5 cross-edges)
- **iec61850/iec61850_client +3 dirs** (5 cross-edges)
- **internal/clientapp +1 dirs** (4 cross-edges)
- **iec61850/iec61850_client +1 dirs · IECValue** (4 cross-edges)
- **OPC-UA-Client-Go · field** (3 cross-edges)
- **internal/serverapp +3 dirs** (3 cross-edges)
- **OPC-UA-Client-Go +3 dirs** (3 cross-edges)
- **cs_data_processor-go +3 dirs** (3 cross-edges)
- **internal/clientapp +5 dirs** (3 cross-edges)
- **internal/dnp3util +3 dirs** (3 cross-edges)
- **internal/dnp3sec +6 dirs** (3 cross-edges)
- **internal/mbcore +3 dirs · Decode** (2 cross-edges)
- **internal/conv +2 dirs** (2 cross-edges)
- **. +6 dirs** (2 cross-edges)
- **internal/dnp3sec · Command** (2 cross-edges)
- **. +1 dirs · main** (2 cross-edges)
- **go-common/jsrtdata · SourceDataUpdate** (2 cross-edges)
- **internal/dnp3util · BuildGroups** (2 cross-edges)
- **internal/clientapp · Insert** (2 cross-edges)
- **OPC-UA-Client-Go · TestSessionHealthStaleness** (2 cross-edges)
- **internal/clientapp · loadBindings** (2 cross-edges)
- **OPC-UA-Client-Go +1 dirs · convertOPCValue** (2 cross-edges)
- **go-common/jstags · TestKeyAllocatorPartition** (2 cross-edges)
- **iec61850/iec61850_client · startCommandWorkers** (1 cross-edges)
- **OPC-UA-Client-Go +1 dirs · commandVariant** (1 cross-edges)
- **internal/sunspecapp · executeCommand** (1 cross-edges)
- **internal/iecsec · fakeConn** (1 cross-edges)
- **internal/clientapp +2 dirs · decodeAndQueue** (1 cross-edges)
- **internal/srvapp · updateConnectionStats** (1 cross-edges)
- **OPC-UA-Client-Go +1 dirs · validateServerCert** (1 cross-edges)
- **internal/mbcore +3 dirs · ParseAsdu** (1 cross-edges)
- **internal/iecsec · TestClientIdentityChangesAcross…** (1 cross-edges)
- **OPC-UA-Client-Go +6 dirs** (1 cross-edges)
- **internal/iecsec · Reporter** (1 cross-edges)
- **OPC-UA-Client-Go · discoveryBackoff** (1 cross-edges)
- **iec61850/iec61850_client +1 dirs · newCommandDoc** (1 cross-edges)
- **iec61850/iec61850_client +1 dirs · TestSecCertRejectedByChainVerif…** (1 cross-edges)
- **internal/clientapp · HandleCommand** (1 cross-edges)
- **. +2 dirs · TestServerSecurityEvents** (1 cross-edges)
- **internal/dnp3util +1 dirs** (1 cross-edges)
- **internal/sunspecapp · TestLoopbackDiscoveryAutotagPol…** (1 cross-edges)
- **OPC-UA-Client-Go +1 dirs · TestIdentifyServer** (1 cross-edges)
- **OPC-UA-Client-Go · TestItemFloodProtection** (1 cross-edges)
- **go-common/jssecevents +3 dirs** (1 cross-edges)
- **AdminUI/src · setUserSetting** (1 cross-edges)
- **internal/serverapp +2 dirs** (1 cross-edges)
- **go-common/jsredundancy** (1 cross-edges)
- **internal/conv103** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-377")
explore(operation:"context", task:"understand OPC-UA-Client-Go +50 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/iec60870-5/cmd/iec104server/main.go::main"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
