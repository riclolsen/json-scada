---
name: gortex-iec61850-iec61850-client-27-dirs
description: "Work in the iec61850/iec61850_client +27 dirs area — 1364 symbols across 65 files (66% cohesion)"
---

# iec61850/iec61850_client +27 dirs

1364 symbols | 65 files | 66% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:github.com/riclolsen/go-iecp5/cs104`
- `src/OPC-UA-Client-Go/config.go`
- `src/OPC-UA-Client-Go/secevents.go`
- `src/OPC-UA-Client-Go/secevents_test.go`
- `src/cs_data_processor-go/metrics.go`
- `src/dnp3-go/internal/clientapp/commandindex_test.go`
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
- `src/go-common/jssecevents/jssecevents_test.go`
- `src/go-common/jstags/jstags.go`
- `src/go-common/jstags/jstags_test.go`
- `src/iccp/iccp-client/main.go`
- `src/iccp/iccp-client/secevents.go`
- `src/iccp/iccp-server/main.go`
- `src/iccp/iccp-server/secevents.go`
- `src/iccp/iccp-server/stats.go`
- `src/iec60870-5/cmd/iec104server/main.go`
- `src/iec60870-5/internal/cliapp/engine.go`
- `src/iec60870-5/internal/cliapp/select_test.go`
- `src/iec60870-5/internal/conv/types.go`
- `src/iec60870-5/internal/iecsec/iecsec_test.go`
- `src/iec60870-5/internal/iecsec/server.go`
- `src/iec60870-5/internal/srvapp/commands.go`
- `src/iec60870-5/internal/srvapp/fake_test.go`
- `src/iec60870-5/internal/srvapp/flow.go`
- `src/iec60870-5/internal/srvapp/flow_test.go`
- `src/iec60870-5/internal/testmongo/testmongo.go`
- `src/iec60870-5/test/loopback104_test.go`
- `src/iec61850/iec61850_client/config.go`
- `src/iec61850/iec61850_client/mongo_update.go`
- `src/iec61850/iec61850_client/reports.go`
- `src/iec61850/iec61850_client/reports_test.go`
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
- `src/modbus-go/internal/mbnet/bridge.go`
- `src/modbus-go/internal/mbnet/front.go`
- `src/modbus-go/internal/serverapp/config.go`
- `src/modbus-go/internal/serverapp/handler.go`
- `src/modbus-go/internal/serverapp/pointmap.go`
- `src/modbus-go/internal/serverapp/robustness_test.go`
- `src/modbus-go/internal/serverapp/secevents.go`
- `src/modbus-go/internal/serverapp/server.go`
- `src/modbus-go/internal/sunspecapp/connection.go`
- `src/modbus-go/internal/sunspecapp/secevents.go`
- `src/modbus-go/internal/sunspecapp/sunspecapp_test.go`
- `src/svgedit/src/editor/extensions/ext-polystar/ext-polystar.js`

## Key Files

| File | Symbols |
|------|---------|
| `` | Server, Until, sha256, delete, Copy, ... |
| `external-call::dep:github.com/riclolsen/go-iecp5/cs104` | github.com/riclolsen/go-iecp5/cs104 |
| `src/OPC-UA-Client-Go/config.go` | order, DisplayName, ok, AddInsertedAddress, it, ... |
| `src/OPC-UA-Client-Go/secevents.go` | field, ctx, label, cli, add, ... |
| `src/OPC-UA-Client-Go/secevents_test.go` | t, got, conn, TestStaleIdentificationDiscarded, cli, ... |
| `src/cs_data_processor-go/metrics.go` | SetGaugeProvider, f |
| `src/dnp3-go/internal/clientapp/commandindex_test.go` | SelectCROB, mu, crob, OperateCROB, SelectAnalog, ... |
| `src/dnp3-go/internal/clientapp/model.go` | setSession, cancel, Session, s, Close, ... |
| `src/dnp3-go/internal/clientapp/reconnect_test.go` | outage, current, mu, ctx, b, ... |
| `src/dnp3-go/internal/dnp3sec/loopback_test.go` | e, add |
| `src/dnp3-go/internal/dnp3util/countchan.go` | i, next, advance |
| `src/dnp3-go/internal/dnp3util/testutil_test.go` | Unlock, Lock, lockable |
| `src/dnp3-go/internal/dnp3util/tls_test.go` | vs, v, HandleBinary, vs, HandleAnalog, ... |
| `src/dnp3-go/internal/serverapp/scale_test.go` | vs, mu, v, bos, v, ... |
| `src/go-common/jslog/jslog.go` | layout, SetUTC, useUTC, SetTimeFormat, timeFormat, ... |
| `src/go-common/jssecevents/detect.go` | ok, Tracker, e, start, ok, ... |
| `src/go-common/jssecevents/helpers.go` | RawCertDoc, sum, cs, IsCertError, c, ... |
| `src/go-common/jssecevents/jssecevents_test.go` | i, tr, ch, now, ch, ... |
| `src/go-common/jstags/jstags.go` | Reset |
| `src/go-common/jstags/jstags_test.go` | t, TestKeyAllocatorReset, k |
| `src/iccp/iccp-client/main.go` | seed, getActiveClient, ac, setActiveClient, addr, ... |
| `src/iccp/iccp-client/secevents.go` | PeerIdentityDoc, key, attach, e, ep, ... |
| `src/iccp/iccp-server/main.go` | ok, ok, n, conn, srv, ... |
| `src/iccp/iccp-server/secevents.go` | ip, acse, id, oldest, t, ... |
| `src/iccp/iccp-server/stats.go` | newConnStats |
| `src/iec60870-5/cmd/iec104server/main.go` | out, originatorIPs, a, out |
| `src/iec60870-5/internal/cliapp/engine.go` | cancel, in, inserts, collection, inserted, ... |
| `src/iec60870-5/internal/cliapp/select_test.go` | t, TestTakeSelected, name, bad, exec, ... |
| `src/iec60870-5/internal/conv/types.go` | InfoObject, Ioa, Time, Type, Qualifier, ... |
| `src/iec60870-5/internal/iecsec/iecsec_test.go` | last, e, add |
| `src/iec60870-5/internal/iecsec/server.go` | remote, Closed |
| `src/iec60870-5/internal/srvapp/commands.go` | key, link, ok, takeSelect |
| `src/iec60870-5/internal/srvapp/fake_test.go` | Send, a |
| `src/iec60870-5/internal/srvapp/flow.go` | c, deadline, c, c, draining, ... |
| `src/iec60870-5/internal/srvapp/flow_test.go` | l, err, err, sh, addr, ... |
| `src/iec60870-5/internal/testmongo/testmongo.go` | t, err, l, freePort |
| `src/iec60870-5/test/loopback104_test.go` | CounterInterrogationHandler, nacks, c, ch, pack, ... |
| `src/iec61850/iec61850_client/config.go` | PeerCertFilesPaths, Cli, SetEntryReport, Browse, RcbByDataSet, ... |
| `src/iec61850/iec61850_client/mongo_update.go` | waiting, enqueueCommandTag, updCtx, cancel, conns, ... |
| `src/iec61850/iec61850_client/reports.go` | m, cur, dsKey, closure@170, ctx, ... |
| `src/iec61850/iec61850_client/reports_test.go` | conn, TestConfigureRCB, t, rcb |
| `src/iec61850/iec61850_client/secevents.go` | secCertRejected, e, closure@204, done, detail, ... |
| `src/iec61850/iec61850_client/secevents_test.go` | found, t, cli, found, cancel, ... |
| `src/iec61850/iec61850_server/controls.go` | enqueueCommand, n, doc |
| `src/iec61850/iec61850_server/secevents.go` | closed, addr |
| `src/iec61850/iec61850_server/update_loop.go` | updateQueueLen |
| `src/modbus-go/internal/clientapp/app.go` | stats, id, snapshot, StatsEntry |
| `src/modbus-go/internal/clientapp/connection.go` | endpointIndex, ok, cond, statsMu, runCancel, ... |
| `src/modbus-go/internal/clientapp/robustness_test.go` | mu, closure@55, TestSilentDeviceIsLinkDown, ops, err, ... |
| `src/modbus-go/internal/clientapp/rtupdate.go` | RtOp, ID, Set |
| `src/modbus-go/internal/clientapp/secevents.go` | s, ok, t, cs, secHandshake, ... |
| `src/modbus-go/internal/loopback/loopback_test.go` | ok, sdu, inv, ops, Apply, ... |
| `src/modbus-go/internal/loopback/robustness_test.go` | ctx, ops, Apply |
| `src/modbus-go/internal/mbnet/bridge.go` | a, Prime, err, up, lastErr, ... |
| `src/modbus-go/internal/mbnet/front.go` | err, Upstream, Addrs, port, tcfg, ... |
| `src/modbus-go/internal/serverapp/config.go` | StringEncoding, Enabled, StopBits, ConnectionMode, IsTLS, ... |
| `src/modbus-go/internal/serverapp/handler.go` | Unwrap, err, handlerError, Error |
| `src/modbus-go/internal/serverapp/pointmap.go` | raw, StoreWritten, b, p |
| `src/modbus-go/internal/serverapp/robustness_test.go` | t, s, g, TestSerialClientsStat, t, ... |
| `src/modbus-go/internal/serverapp/secevents.go` | tok, fp, id, ip, oldest, ... |
| `src/modbus-go/internal/serverapp/server.go` | ms, setStatus, done, ctx, front, ... |
| `src/modbus-go/internal/sunspecapp/connection.go` | closure@305, backoff, reason, gate, nm, ... |
| `src/modbus-go/internal/sunspecapp/secevents.go` | SetSecurity, f, rt, a, PeerIdentity, ... |
| `src/modbus-go/internal/sunspecapp/sunspecapp_test.go` | desc, Ack, addr, sets, acks, ... |
| `src/svgedit/src/editor/extensions/ext-polystar/ext-polystar.js` | sec |

## Connected Communities

- **OPC-UA-Client-Go +49 dirs** (99 cross-edges)
- **OPC-UA-Client-Go +22 dirs** (94 cross-edges)
- **cs_data_processor-go +25 dirs** (48 cross-edges)
- **OPC-UA-Client-Go +23 dirs** (30 cross-edges)
- **internal/mbcore +12 dirs** (22 cross-edges)
- **internal/srvapp +29 dirs** (19 cross-edges)
- **internal/serverapp +14 dirs** (16 cross-edges)
- **cs_data_processor-go +24 dirs** (15 cross-edges)
- **internal/sunspecapp +3 dirs** (13 cross-edges)
- **iec61850/iec61850_client +4 dirs** (10 cross-edges)
- **internal/serverapp +2 dirs · TestWatcherPipelineAndRestart** (7 cross-edges)
- **internal/serverapp +2 dirs · remote** (7 cross-edges)
- **internal/clientapp +5 dirs** (6 cross-edges)
- **internal/sunspecapp +6 dirs** (5 cross-edges)
- **OPC-UA-Client-Go +2 dirs** (5 cross-edges)
- **internal/serverapp +3 dirs** (4 cross-edges)
- **OPC-UA-Client-Go +1 dirs · TestIdentifyServer** (4 cross-edges)
- **go-common/jssecevents +2 dirs** (4 cross-edges)
- **. +3 dirs · LoadKeyPair** (4 cross-edges)
- **internal/clientapp · secCommandRefused** (4 cross-edges)
- **OPC-UA-Client-Go +12 dirs** (3 cross-edges)
- **OPC-UA-Client-Go +4 dirs** (3 cross-edges)
- **dscsystems/go-iec61850 +1 dirs** (2 cross-edges)
- **internal/serverapp +13 dirs** (2 cross-edges)
- **internal/clientapp +7 dirs** (2 cross-edges)
- **internal/conv +2 dirs** (2 cross-edges)
- **internal/dnp3sec +3 dirs · TLSVersionName** (2 cross-edges)
- **iccp/iccp-server +3 dirs** (2 cross-edges)
- **modbus-go/internal · TestPointMapServing** (2 cross-edges)
- **go-common/jssecevents** (2 cross-edges)
- **internal/sunspecapp · executeCommand** (2 cross-edges)
- **iec61850/iec61850_client · TestResyncEntryID** (1 cross-edges)
- **cs_data_processor-go +3 dirs** (1 cross-edges)
- **otfabric/go-modbus +1 dirs** (1 cross-edges)
- **internal/serverapp · Point** (1 cross-edges)
- **internal/loopback +2 dirs** (1 cross-edges)
- **OPC-UA-Client-Go · drainQueue** (1 cross-edges)
- **internal/serverapp +6 dirs** (1 cross-edges)
- **. +1 dirs · PeerFromConn** (1 cross-edges)
- **iccp/iccp-client +3 dirs** (1 cross-edges)
- **go-common/jsrtdata · SourceDataUpdate** (1 cross-edges)
- **internal/sunspecapp · TestLoopbackDiscoveryAutotagPol…** (1 cross-edges)
- **. +1 dirs · TestSecPeerIdentification** (1 cross-edges)
- **. +1 dirs · TLSDoc** (1 cross-edges)
- **iec61850/iec61850_client +1 dirs · IECValue** (1 cross-edges)
- **internal/clientapp · identifyUnit** (1 cross-edges)
- **modbus-go/internal · startSecServer** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-357")
explore(operation:"context", task:"understand iec61850/iec61850_client +27 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
