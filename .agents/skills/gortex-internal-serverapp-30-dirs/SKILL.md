---
name: gortex-internal-serverapp-30-dirs
description: "Work in the internal/serverapp +30 dirs area — 1624 symbols across 76 files (66% cohesion)"
---

# internal/serverapp +30 dirs

1624 symbols | 76 files | 66% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:dataclasses.fields`
- `external-call::dep:github.com/dscsystems/go-iec61850/secevent`
- `external-call::dep:github.com/riclolsen/go-iecp5/cs104`
- `external-call::dep:github.com/riclolsen/tase2/netpeer`
- `src/OPC-UA-Client-Go/config.go`
- `src/OPC-UA-Client-Go/secevents.go`
- `src/OPC-UA-Client-Go/secevents_test.go`
- `src/cs_data_processor-go/metrics.go`
- `src/dnp3-go/internal/clientapp/commandindex_test.go`
- `src/dnp3-go/internal/clientapp/loopback_test.go`
- `src/dnp3-go/internal/clientapp/model.go`
- `src/dnp3-go/internal/clientapp/reconnect_test.go`
- `src/dnp3-go/internal/dnp3sec/loopback_test.go`
- `src/dnp3-go/internal/dnp3util/countchan.go`
- `src/dnp3-go/internal/dnp3util/testutil_test.go`
- `src/dnp3-go/internal/dnp3util/tls_test.go`
- `src/dnp3-go/internal/serverapp/scale_test.go`
- `src/go-common/jslog/jslog.go`
- `src/go-common/jssecevents/detect.go`
- `src/go-common/jssecevents/helpers.go`
- `src/go-common/jssecevents/jssecevents.go`
- `src/go-common/jssecevents/jssecevents_test.go`
- `src/go-common/jstags/jstags.go`
- `src/go-common/jstags/jstags_test.go`
- `src/iccp/iccp-client/main.go`
- `src/iccp/iccp-client/main_test.go`
- `src/iccp/iccp-client/secevents.go`
- `src/iccp/iccp-server/main.go`
- `src/iccp/iccp-server/secevents.go`
- `src/iccp/iccp-server/stats.go`
- `src/iec60870-5/cmd/iec104client/main.go`
- `src/iec60870-5/cmd/iec104server/main.go`
- `src/iec60870-5/internal/cliapp/engine.go`
- `src/iec60870-5/internal/cliapp/select_test.go`
- `src/iec60870-5/internal/conv/types.go`
- `src/iec60870-5/internal/iecsec/client.go`
- `src/iec60870-5/internal/iecsec/iecsec_test.go`
- `src/iec60870-5/internal/iecsec/server.go`
- `src/iec60870-5/internal/iecsec/server_test.go`
- `src/iec60870-5/internal/srvapp/commands.go`
- `src/iec60870-5/internal/srvapp/fake_test.go`
- `src/iec60870-5/internal/srvapp/flow.go`
- `src/iec60870-5/internal/srvapp/flow_test.go`
- `src/iec60870-5/internal/testmongo/testmongo.go`
- `src/iec60870-5/test/loopback104_test.go`
- `src/iec61850/iec61850_client/config.go`
- `src/iec61850/iec61850_client/mongo_update.go`
- `src/iec61850/iec61850_client/secevents.go`
- `src/iec61850/iec61850_client/secevents_test.go`
- `src/iec61850/iec61850_server/controls.go`
- `src/iec61850/iec61850_server/secevents.go`
- `src/iec61850/iec61850_server/update_loop.go`
- `src/modbus-go/internal/clientapp/app.go`
- `src/modbus-go/internal/clientapp/connection.go`
- `src/modbus-go/internal/clientapp/robustness_test.go`
- `src/modbus-go/internal/clientapp/rtupdate.go`
- `src/modbus-go/internal/clientapp/secevents.go`
- `src/modbus-go/internal/loopback/loopback_test.go`
- `src/modbus-go/internal/loopback/robustness_test.go`
- `src/modbus-go/internal/loopback/secevents_test.go`
- `src/modbus-go/internal/mbnet/bridge.go`
- `src/modbus-go/internal/mbnet/front.go`
- `src/modbus-go/internal/serverapp/config.go`
- `src/modbus-go/internal/serverapp/handler.go`
- `src/modbus-go/internal/serverapp/pointmap.go`
- `src/modbus-go/internal/serverapp/robustness_test.go`
- `src/modbus-go/internal/serverapp/secevents.go`
- `src/modbus-go/internal/serverapp/server.go`
- `src/modbus-go/internal/serverapp/serverapp_test.go`
- `src/modbus-go/internal/serverapp/watcher.go`
- `src/modbus-go/internal/serverapp/watcher_test.go`
- `src/modbus-go/internal/sunspecapp/connection.go`
- `src/modbus-go/internal/sunspecapp/secevents.go`
- `src/modbus-go/internal/sunspecapp/sunspecapp_test.go`
- `src/svgedit/src/editor/extensions/ext-polystar/ext-polystar.js`

## Key Files

| File | Symbols |
|------|---------|
| `` | Copy, After, panic, Server, delete, ... |
| `external-call::dep:dataclasses.fields` | dataclasses.fields |
| `external-call::dep:github.com/dscsystems/go-iec61850/secevent` | github.com/dscsystems/go-iec61850/secevent |
| `external-call::dep:github.com/riclolsen/go-iecp5/cs104` | github.com/riclolsen/go-iecp5/cs104 |
| `external-call::dep:github.com/riclolsen/tase2/netpeer` | github.com/riclolsen/tase2/netpeer |
| `src/OPC-UA-Client-Go/config.go` | SamplingMs, NodeDetailsFor, addr, windowCount, addr, ... |
| `src/OPC-UA-Client-Go/secevents.go` | n, ctx, kind, label, addr, ... |
| `src/OPC-UA-Client-Go/secevents_test.go` | cli, sig, conn, got, t, ... |
| `src/cs_data_processor-go/metrics.go` | m, s, extraGauge, c, h, ... |
| `src/dnp3-go/internal/clientapp/commandindex_test.go` | OperateCROB, analogs, mu, i, SelectAnalog, ... |
| `src/dnp3-go/internal/clientapp/loopback_test.go` | waitFor, cond, t, what, deadline |
| `src/dnp3-go/internal/clientapp/model.go` | cancel, setSession, Len, cancel, s, ... |
| `src/dnp3-go/internal/clientapp/reconnect_test.go` | cut, newPipePair, b, pipePair, wait, ... |
| `src/dnp3-go/internal/dnp3sec/loopback_test.go` | add, what, waitFor, e, deadline, ... |
| `src/dnp3-go/internal/dnp3util/countchan.go` | i, next, advance |
| `src/dnp3-go/internal/dnp3util/testutil_test.go` | Unlock, deadline, waitForCond, t, cond, ... |
| `src/dnp3-go/internal/dnp3util/tls_test.go` | vs, HandleAnalog, v, vs, v, ... |
| `src/dnp3-go/internal/serverapp/scale_test.go` | HandleAnalogOutputStatus, NopHandler, vs, HandleAnalog, ai, ... |
| `src/go-common/jslog/jslog.go` | useUTC, layout, v, SetTimeFormat, SetUTC, ... |
| `src/go-common/jssecevents/detect.go` | e, reported, value, now, k, ... |
| `src/go-common/jssecevents/helpers.go` | Reset |
| `src/go-common/jssecevents/jssecevents.go` | Emit, e, o |
| `src/go-common/jssecevents/jssecevents_test.go` | ch, ch, TestTrackerReportsOnlyChanges, reports, tr, ... |
| `src/go-common/jstags/jstags.go` | Reset |
| `src/go-common/jstags/jstags_test.go` | k, TestKeyAllocatorReset, t |
| `src/iccp/iccp-client/main.go` | ac, getActiveClient, tags, setActiveClient, seed, ... |
| `src/iccp/iccp-client/main_test.go` | c, t, upd, TestDataValueToUpdateStates, dv, ... |
| `src/iccp/iccp-client/secevents.go` | before, emitOnce, rt, stored, at, ... |
| `src/iccp/iccp-server/main.go` | ok, e, e, remove, setPeer, ... |
| `src/iccp/iccp-server/secevents.go` | ip, f, raw, closed, pi, ... |
| `src/iccp/iccp-server/stats.go` | newConnStats |
| `src/iec60870-5/cmd/iec104client/main.go` | stopClient, c, cli |
| `src/iec60870-5/cmd/iec104server/main.go` | engConn, srv104, statsDoc, engine, sessMu, ... |
| `src/iec60870-5/internal/cliapp/engine.go` | inserted, x, Conn, lastNewKey, Cfg, ... |
| `src/iec60870-5/internal/cliapp/select_test.go` | sel, c, exec, name, TestTakeSelected, ... |
| `src/iec60870-5/internal/conv/types.go` | Type, Ioa, Ca, Ioa, Info, ... |
| `src/iec60870-5/internal/iecsec/client.go` | p, SetPeer |
| `src/iec60870-5/internal/iecsec/iecsec_test.go` | e, add, last |
| `src/iec60870-5/internal/iecsec/server.go` | remote, k, remote, ok, at, ... |
| `src/iec60870-5/internal/iecsec/server_test.go` | t, p, TestServerKnownEvictsOldestStored, ok, known, ... |
| `src/iec60870-5/internal/srvapp/commands.go` | link, selectPoint, link, key, ok, ... |
| `src/iec60870-5/internal/srvapp/fake_test.go` | b, a, data, roundTrip, Send, ... |
| `src/iec60870-5/internal/srvapp/flow.go` | c, lastOK, send, markOK, draining, ... |
| `src/iec60870-5/internal/srvapp/flow_test.go` | ch, pack, v, err, opt, ... |
| `src/iec60870-5/internal/testmongo/testmongo.go` | err, l, t, freePort |
| `src/iec60870-5/test/loopback104_test.go` | n, deadline, srv, okMV, typ, ... |
| `src/iec61850/iec61850_client/config.go` | names, ChainValidation, PeerIdentification, UseUrcb, AllowTLSv12, ... |
| `src/iec61850/iec61850_client/mongo_update.go` | enqueueCommandTag, updCtx, waiting, connByNumber, l, ... |
| `src/iec61850/iec61850_client/secevents.go` | value, last, err, seedIdentity, done, ... |
| `src/iec61850/iec61850_client/secevents_test.go` | cancel, found, t, cli, k, ... |
| `src/iec61850/iec61850_server/controls.go` | doc, n, enqueueCommand |
| `src/iec61850/iec61850_server/secevents.go` | ref, t, cur, n, seen, ... |
| `src/iec61850/iec61850_server/update_loop.go` | u, dequeueUpdate, updateQueueLen |
| `src/modbus-go/internal/clientapp/app.go` | snapshot, id, StatsEntry, stats |
| `src/modbus-go/internal/clientapp/connection.go` | Requests, connected, sec, prio, Connection, ... |
| `src/modbus-go/internal/clientapp/robustness_test.go` | ln, op, closure@65, invalidated, mu, ... |
| `src/modbus-go/internal/clientapp/rtupdate.go` | ID, RtOp, ctx, s, batch, ... |
| `src/modbus-go/internal/clientapp/secevents.go` | before, Warnf, secEmit, doc, ctx, ... |
| `src/modbus-go/internal/loopback/loopback_test.go` | doc, ok, get, dest, deadline, ... |
| `src/modbus-go/internal/loopback/robustness_test.go` | store, st, ctx, done, TestFailedWriteIsRetried, ... |
| `src/modbus-go/internal/loopback/secevents_test.go` | e, closure@272, w, t, stored, ... |
| `src/modbus-go/internal/mbnet/bridge.go` | Close, c, closure@197, setErr, buf, ... |
| `src/modbus-go/internal/mbnet/front.go` | Addrs, OnClose, log, upstream, err, ... |
| `src/modbus-go/internal/serverapp/config.go` | DefaultPort, Handshake, IsSerial, IPAddresses, Defaults, ... |
| `src/modbus-go/internal/serverapp/handler.go` | Error, err, Unwrap, handlerError |
| `src/modbus-go/internal/serverapp/pointmap.go` | EndReload, StoreWritten, raw, p, b |
| `src/modbus-go/internal/serverapp/robustness_test.go` | g, TestRTUSocketGap, t, TestSerialClientsStat, g, ... |
| `src/modbus-go/internal/serverapp/secevents.go` | k, ok, v, v, seen, ... |
| `src/modbus-go/internal/serverapp/server.go` | idle, backendMax, tcfg, SetSecurity, Running, ... |
| `src/modbus-go/internal/serverapp/serverapp_test.go` | n, t, deadline, TestSecClosedSessionStaysClosed, st, ... |
| `src/modbus-go/internal/serverapp/watcher.go` | pipeline, destinationsChanged, tags, tags, docs, ... |
| `src/modbus-go/internal/serverapp/watcher_test.go` | first, t, w, s, TestWatcherPipelineAndRestart, ... |
| `src/modbus-go/internal/sunspecapp/connection.go` | mu, cond, busy, gate, Stats, ... |
| `src/modbus-go/internal/sunspecapp/secevents.go` | rep, PeerIdentity, k, stored, noteTimeout, ... |
| `src/modbus-go/internal/sunspecapp/sunspecapp_test.go` | byKey, tags, Insert, ops, SetCommandOf, ... |
| `src/svgedit/src/editor/extensions/ext-polystar/ext-polystar.js` | sec |

## Connected Communities

- **OPC-UA-Client-Go +50 dirs** (87 cross-edges)
- **cs_data_processor-go +23 dirs** (67 cross-edges)
- **OPC-UA-Client-Go +17 dirs** (66 cross-edges)
- **OPC-UA-Client-Go +24 dirs** (35 cross-edges)
- **internal/serverapp +12 dirs** (25 cross-edges)
- **internal/mbcore +12 dirs** (24 cross-edges)
- **internal/srvapp +30 dirs** (18 cross-edges)
- **internal/serverapp +3 dirs** (16 cross-edges)
- **internal/serverapp +2 dirs** (14 cross-edges)
- **cs_data_processor-go +24 dirs** (13 cross-edges)
- **modbus-go/internal · TestPointMapServing** (8 cross-edges)
- **OPC-UA-Client-Go +1 dirs · TestIdentifyServer** (6 cross-edges)
- **OPC-UA-Client-Go +2 dirs** (5 cross-edges)
- **. +2 dirs · TestServerSecurityEvents** (5 cross-edges)
- **go-common/jsconfig +8 dirs** (5 cross-edges)
- **iec61850/iec61850_client +4 dirs** (4 cross-edges)
- **internal/clientapp · secCommandRefused** (4 cross-edges)
- **. +3 dirs · LoadKeyPair** (4 cross-edges)
- **internal/clientapp +5 dirs** (4 cross-edges)
- **internal/serverapp +10 dirs** (4 cross-edges)
- **internal/sunspecapp +3 dirs** (3 cross-edges)
- **go-common/jssecevents +3 dirs** (3 cross-edges)
- **OPC-UA-Client-Go +4 dirs** (3 cross-edges)
- **OPC-UA-Client-Go +11 dirs** (3 cross-edges)
- **internal/sunspecapp +6 dirs** (3 cross-edges)
- **internal/clientapp +7 dirs** (3 cross-edges)
- **. +3 dirs · makeCerts** (3 cross-edges)
- **internal/conv +2 dirs** (2 cross-edges)
- **internal/serverapp +6 dirs** (2 cross-edges)
- **internal/iecsec · TestClientIdentityChangesAcross…** (2 cross-edges)
- **iccp/iccp-server +3 dirs** (2 cross-edges)
- **iccp/iccp-client +3 dirs** (2 cross-edges)
- **internal/serverapp +13 dirs** (2 cross-edges)
- **cs_data_processor-go · flushRtBatch** (1 cross-edges)
- **iec61850/iec61850_client +1 dirs · IECValue** (1 cross-edges)
- **. +1 dirs · TLSDoc** (1 cross-edges)
- **internal/clientapp · canonical** (1 cross-edges)
- **iec61850/iec61850_client · TestSecPeerIdentification** (1 cross-edges)
- **OPC-UA-Client-Go · drainQueue** (1 cross-edges)
- **iccp/iccp-client +2 dirs** (1 cross-edges)
- **iec61850/iec61850_server · tlsDoc** (1 cross-edges)
- **internal/clientapp +1 dirs** (1 cross-edges)
- **internal/mbcore +3 dirs · ParseAsdu** (1 cross-edges)
- **cs_data_processor-go +3 dirs** (1 cross-edges)
- **otfabric/go-modbus +1 dirs** (1 cross-edges)
- **internal/iecsec · fakeConn** (1 cross-edges)
- **internal/dnp3sec +3 dirs** (1 cross-edges)
- **go-common/jsrtdata · SourceDataUpdate** (1 cross-edges)
- **src/components +2 dirs** (1 cross-edges)
- **internal/serverapp · Point** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-356")
explore(operation:"context", task:"understand internal/serverapp +30 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
