---
name: gortex-internal-srvapp-29-dirs
description: "Work in the internal/srvapp +29 dirs area — 1160 symbols across 52 files (70% cohesion)"
---

# internal/srvapp +29 dirs

1160 symbols | 52 files | 70% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:github.com/riclolsen/go-iecp5/asdu`
- `src/OPC-UA-Client-Go/mongo_update.go`
- `src/calculations/formulas.go`
- `src/cs_data_processor-go/limits.go`
- `src/cs_data_processor-go/metrics.go`
- `src/dnp3-go/internal/clientapp/model.go`
- `src/dnp3-go/internal/dnp3sec/client.go`
- `src/dnp3-go/internal/dnp3sec/dnp3sec.go`
- `src/dnp3-go/internal/dnp3sec/dnp3sec_test.go`
- `src/dnp3-go/internal/dnp3sec/server.go`
- `src/dnp3-go/internal/dnp3util/groups.go`
- `src/go-common/jsmongo/bsonget.go`
- `src/go-common/jsmongo/bsonget_test.go`
- `src/go-common/jssecevents/jssecevents.go`
- `src/iec60870-5/cmd/iec101client/main.go`
- `src/iec60870-5/cmd/iec101server/main.go`
- `src/iec60870-5/cmd/iec103client/main.go`
- `src/iec60870-5/cmd/iec104client/main.go`
- `src/iec60870-5/cmd/iec104server/main.go`
- `src/iec60870-5/internal/cliapp/engine.go`
- `src/iec60870-5/internal/conv/buildinfo.go`
- `src/iec60870-5/internal/conv/conv_test.go`
- `src/iec60870-5/internal/conv/decode.go`
- `src/iec60870-5/internal/conv/send.go`
- `src/iec60870-5/internal/conv/types.go`
- `src/iec60870-5/internal/conv103/conv103.go`
- `src/iec60870-5/internal/cs101util/cs101util.go`
- `src/iec60870-5/internal/iecsec/client.go`
- `src/iec60870-5/internal/iecsec/iecsec.go`
- `src/iec60870-5/internal/iecsec/iecsec_test.go`
- `src/iec60870-5/internal/iecsec/server.go`
- `src/iec60870-5/internal/iecsec/server_test.go`
- `src/iec60870-5/internal/model/model.go`
- `src/iec60870-5/internal/srvapp/commands.go`
- `src/iec60870-5/internal/srvapp/commands_test.go`
- `src/iec60870-5/internal/srvapp/engine.go`
- `src/iec60870-5/internal/srvapp/fake_test.go`
- `src/iec60870-5/internal/srvapp/flow.go`
- `src/iec60870-5/internal/srvapp/flow_test.go`
- `src/iec60870-5/internal/srvapp/interrogation.go`
- `src/iec60870-5/internal/srvapp/refuse_test.go`
- `src/iec60870-5/test/loopback104_test.go`
- `src/modbus-go/internal/clientapp/connection.go`
- `src/modbus-go/internal/mbcore/codec.go`
- `src/modbus-go/internal/mbcore/describe.go`
- `src/modbus-go/internal/mbnet/front.go`
- `src/modbus-go/internal/mbsec/mbsec.go`
- `src/modbus-go/internal/serverapp/pointmap.go`
- `src/modbus-go/internal/sunspecapp/config.go`
- `src/modbus-go/internal/sunspecapp/secevents.go`
- `src/n8n-client/test/self-test.js`

## Key Files

| File | Symbols |
|------|---------|
| `` | ToLower, bits, Len64, int |
| `external-call::dep:github.com/riclolsen/go-iecp5/asdu` | github.com/riclolsen/go-iecp5/asdu |
| `src/OPC-UA-Client-Go/mongo_update.go` | updateTooLarge, err, renderedLen, update, raw |
| `src/calculations/formulas.go` | ones, n |
| `src/cs_data_processor-go/limits.go` | signOf, absInt, v, v |
| `src/cs_data_processor-go/metrics.go` | idx, v, idx, shift, histIndex |
| `src/dnp3-go/internal/clientapp/model.go` | shortestScanPeriod, rs, closure@200, consider, best |
| `src/dnp3-go/internal/dnp3sec/client.go` | DropClientRefusals, e, doc, ok, group, ... |
| `src/dnp3-go/internal/dnp3sec/dnp3sec.go` | e, k, variation, variation, group, ... |
| `src/dnp3-go/internal/dnp3sec/dnp3sec_test.go` | t, e, t, attrs, TestFromLib, ... |
| `src/dnp3-go/internal/dnp3sec/server.go` | ConnectionRefused, p, e |
| `src/dnp3-go/internal/dnp3util/groups.go` | g, TypeFromBaseGroup |
| `src/go-common/jsmongo/bsonget.go` | v, AddrMatch |
| `src/go-common/jsmongo/bsonget_test.go` | arr, TestAddrMatchAcceptsNumberOrString, ok, t, m |
| `src/go-common/jssecevents/jssecevents.go` | FC, Source, Kind, ID, Std62351, ... |
| `src/iec60870-5/cmd/iec101client/main.go` | pack, coa, sel, pack, detail, ... |
| `src/iec60870-5/cmd/iec101server/main.go` | ASDUHandlerAll, ioa, s, pack, pack, ... |
| `src/iec60870-5/cmd/iec103client/main.go` | what, a, a, cc, ack, ... |
| `src/iec60870-5/cmd/iec104client/main.go` | ASDUHandler, exec, connNumber, pack, coa, ... |
| `src/iec60870-5/cmd/iec104server/main.go` | CounterInterrogationHandler, pack, ReadHandler, s, pack, ... |
| `src/iec60870-5/internal/cliapp/engine.go` | a, acks, c, connNumber, FindConn, ... |
| `src/iec60870-5/internal/conv/buildinfo.go` | Bits32, v |
| `src/iec60870-5/internal/conv/conv_test.go` | want, TestMapAsduToBaseType, t, in, cases, ... |
| `src/iec60870-5/internal/conv/decode.go` | DecodeResult, v, cmd, p, p, ... |
| `src/iec60870-5/internal/conv/send.go` | c, obj, coa, SendCommand, ca |
| `src/iec60870-5/internal/conv/types.go` | MapAsduToBaseType, AckTimeTag, ObjectAddress, QualityFromQds, IecCmdAck, ... |
| `src/iec60870-5/internal/conv103/conv103.go` | err, value, info, m, addr, ... |
| `src/iec60870-5/internal/cs101util/cs101util.go` | stopBits, max, cfg, parity, s, ... |
| `src/iec60870-5/internal/iecsec/client.go` | typeID, ok, before, ioa, Refused, ... |
| `src/iec60870-5/internal/iecsec/iecsec.go` | f, ca, m, e, p, ... |
| `src/iec60870-5/internal/iecsec/iecsec_test.go` | t, e, want, k, got, ... |
| `src/iec60870-5/internal/iecsec/server.go` | ioa, Refused, UnknownCA, Server, e, ... |
| `src/iec60870-5/internal/iecsec/server_test.go` | s, TestServerNotImplemented, closure@66, k, rec, ... |
| `src/iec60870-5/internal/model/model.go` | UseSingleCharACK, ASDU, Substituted, ProtocolSourceObjectAddress, ProtocolDriver, ... |
| `src/iec60870-5/internal/srvapp/commands.go` | pack, ctx, replyTo, asduType, req, ... |
| `src/iec60870-5/internal/srvapp/commands_test.go` | db, gi, sentValues, c, gi, ... |
| `src/iec60870-5/internal/srvapp/engine.go` | timeTag, flow, selKey, DriverName, batch, ... |
| `src/iec60870-5/internal/srvapp/fake_test.go` | Params, t, UnderlyingConn, build, fakeLink, ... |
| `src/iec60870-5/internal/srvapp/flow.go` | reply, ok, ForgetLink, c, c, ... |
| `src/iec60870-5/internal/srvapp/flow_test.go` | e, c, TestFlowDoesNotWaitOnStalledLink, TestFlowWaitsOnDrainingLink, err, ... |
| `src/iec60870-5/internal/srvapp/interrogation.go` | groupCond, items, items, flush, v, ... |
| `src/iec60870-5/internal/srvapp/refuse_test.go` | Params, TestIsGlobalCA, fakeLink, c, closure@24, ... |
| `src/iec60870-5/test/loopback104_test.go` | c, n, p, ASDUHandlerAll |
| `src/modbus-go/internal/clientapp/connection.go` | raw, registerWord, perm, c, rel |
| `src/modbus-go/internal/mbcore/codec.go` | String, ToCanonical, i, j, wire, ... |
| `src/modbus-go/internal/mbcore/describe.go` | ExceptionName, ExceptionText, fc, code, name, ... |
| `src/modbus-go/internal/mbnet/front.go` | p, Read |
| `src/modbus-go/internal/mbsec/mbsec.go` | addr, FromLib, unit, addr, fc, ... |
| `src/modbus-go/internal/serverapp/pointmap.go` | n, v, clampUnit |
| `src/modbus-go/internal/sunspecapp/config.go` | v, x, appendUnique, s |
| `src/modbus-go/internal/sunspecapp/secevents.go` | code, ref, kind, kind, kind, ... |
| `src/n8n-client/test/self-test.js` | limit |

## Connected Communities

- **OPC-UA-Client-Go +49 dirs** (86 cross-edges)
- **OPC-UA-Client-Go +22 dirs** (58 cross-edges)
- **cs_data_processor-go +24 dirs** (37 cross-edges)
- **OPC-UA-Client-Go +23 dirs** (28 cross-edges)
- **iec61850/iec61850_client +27 dirs** (26 cross-edges)
- **cs_data_processor-go +25 dirs** (20 cross-edges)
- **internal/mbcore +12 dirs** (18 cross-edges)
- **internal/serverapp +14 dirs** (9 cross-edges)
- **internal/serverapp +13 dirs** (5 cross-edges)
- **internal/serverapp +2 dirs · TestWatcherPipelineAndRestart** (5 cross-edges)
- **internal/clientapp +7 dirs** (4 cross-edges)
- **OPC-UA-Client-Go +12 dirs** (3 cross-edges)
- **internal/sunspecapp +6 dirs** (3 cross-edges)
- **internal/conv +2 dirs** (2 cross-edges)
- **internal/iecsec · TestClientIdentityChangesAcross…** (2 cross-edges)
- **internal/dnp3sec +3 dirs · TLSVersionName** (2 cross-edges)
- **iccp/iccp-client +3 dirs** (2 cross-edges)
- **internal/clientapp +5 dirs** (1 cross-edges)
- **internal/dnp3util +1 dirs** (1 cross-edges)
- **iec60870-5** (1 cross-edges)
- **go-common/jssecevents +2 dirs** (1 cross-edges)
- **internal/serverapp +6 dirs** (1 cross-edges)
- **. +1 dirs · TLSDoc** (1 cross-edges)
- **internal/srvapp · TestDistributeAutoTagsCompleteD…** (1 cross-edges)
- **OPC-UA-Client-Go +1 dirs · convertOPCValue** (1 cross-edges)
- **internal/serverapp +10 dirs** (1 cross-edges)
- **internal/clientapp · identifyUnit** (1 cross-edges)
- **. +2 dirs · TestServerSecurityEvents** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-414")
explore(operation:"context", task:"understand internal/srvapp +29 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
