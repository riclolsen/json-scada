---
name: gortex-internal-srvapp-30-dirs
description: "Work in the internal/srvapp +30 dirs area — 1175 symbols across 53 files (70% cohesion)"
---

# internal/srvapp +30 dirs

1175 symbols | 53 files | 70% cohesion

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
- `src/modbus-go/internal/loopback/secevents_test.go`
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
| `` | Len64, int, ToLower, bits |
| `external-call::dep:github.com/riclolsen/go-iecp5/asdu` | github.com/riclolsen/go-iecp5/asdu |
| `src/OPC-UA-Client-Go/mongo_update.go` | update, updateTooLarge, renderedLen, raw, err |
| `src/calculations/formulas.go` | n, ones |
| `src/cs_data_processor-go/limits.go` | absInt, signOf, v, v |
| `src/cs_data_processor-go/metrics.go` | shift, histIndex, idx, v, idx |
| `src/dnp3-go/internal/clientapp/model.go` | closure@200, best, rs, shortestScanPeriod, consider |
| `src/dnp3-go/internal/dnp3sec/client.go` | DropClientRefusals, group, variation, index, f, ... |
| `src/dnp3-go/internal/dnp3sec/dnp3sec.go` | group, index, SetPeer, FromLib, index, ... |
| `src/dnp3-go/internal/dnp3sec/dnp3sec_test.go` | attrs, TestFromLib, read, d, t, ... |
| `src/dnp3-go/internal/dnp3sec/server.go` | e, p, ConnectionRefused |
| `src/dnp3-go/internal/dnp3util/groups.go` | g, TypeFromBaseGroup |
| `src/go-common/jsmongo/bsonget.go` | v, AddrMatch |
| `src/go-common/jsmongo/bsonget_test.go` | arr, ok, TestAddrMatchAcceptsNumberOrString, m, t |
| `src/go-common/jssecevents/jssecevents.go` | SeverityLevel, Technique, Severity, Role, Tag, ... |
| `src/iec60870-5/cmd/iec101client/main.go` | pack, connNumber, sel, err, pack, ... |
| `src/iec60870-5/cmd/iec101server/main.go` | srvHandler, InterrogationHandler, CounterInterrogationHandler, ResetProcessHandler, qrp, ... |
| `src/iec60870-5/cmd/iec103client/main.go` | c, def, v, ack, TimeTaggedHandler, ... |
| `src/iec60870-5/cmd/iec104client/main.go` | pack, coa, res, ASDUHandler, connNumber, ... |
| `src/iec60870-5/cmd/iec104server/main.go` | pack, pack, ASDUHandlerAll, pack, qoi, ... |
| `src/iec60870-5/internal/cliapp/engine.go` | FindConn, c, a, acks, connNumber, ... |
| `src/iec60870-5/internal/conv/buildinfo.go` | Bits32, v |
| `src/iec60870-5/internal/conv/conv_test.go` | got, cases, in, t, want, ... |
| `src/iec60870-5/internal/conv/decode.go` | tc, p, closure@96, v, selChase, ... |
| `src/iec60870-5/internal/conv/send.go` | ca, SendCommand, obj, c, coa |
| `src/iec60870-5/internal/conv/types.go` | ConnNumber, QualityFromQds, ObjectAddress, QualityFromQdp, MapAsduToBaseType, ... |
| `src/iec60870-5/internal/conv103/conv103.go` | addr, info, connNumber, Acks, a, ... |
| `src/iec60870-5/internal/cs101util/cs101util.go` | cfg, ms, parity, v, min, ... |
| `src/iec60870-5/internal/iecsec/client.go` | ok, Restarted, f, Refused103, ioa, ... |
| `src/iec60870-5/internal/iecsec/iecsec.go` | d, m, PackFields, ioa, ioa, ... |
| `src/iec60870-5/internal/iecsec/iecsec_test.go` | got, TestDropClientRefusalsOnlyCommands, k, gi, e, ... |
| `src/iec60870-5/internal/iecsec/server.go` | what, p, fresh, ioa, pack, ... |
| `src/iec60870-5/internal/iecsec/server_test.go` | t, closure@66, TestServerNotImplemented, mk, s, ... |
| `src/iec60870-5/internal/model/model.go` | RootCertFilePath, UseSingleCharACK, Group, Value, ID, ... |
| `src/iec60870-5/internal/srvapp/commands.go` | ca, ioa, srcconn, srcobjaddr, val, ... |
| `src/iec60870-5/internal/srvapp/commands_test.go` | got, n, t, conn, closure@198, ... |
| `src/iec60870-5/internal/srvapp/engine.go` | cfg, dbMu, srv, cnt, quality, ... |
| `src/iec60870-5/internal/srvapp/fake_test.go` | fullFor, l, calls, t, all, ... |
| `src/iec60870-5/internal/srvapp/flow.go` | reply, ok, c, srv, ForgetLink, ... |
| `src/iec60870-5/internal/srvapp/flow_test.go` | start, err, n, err, TestFlowWaitsOnDrainingLink, ... |
| `src/iec60870-5/internal/srvapp/interrogation.go` | g, batch, list, closure@145, obj, ... |
| `src/iec60870-5/internal/srvapp/refuse_test.go` | closure@31, cases, c, l1, c, ... |
| `src/iec60870-5/test/loopback104_test.go` | ResetProcessHandler, values, ClockSyncHandler, c, n, ... |
| `src/modbus-go/internal/clientapp/connection.go` | raw, perm, c, rel, registerWord |
| `src/modbus-go/internal/loopback/secevents_test.go` | r, HandleHoldingRegisters |
| `src/modbus-go/internal/mbcore/codec.go` | wire, ToCanonical, String, i, off, ... |
| `src/modbus-go/internal/mbcore/describe.go` | ok, ExceptionName, name, name, code |
| `src/modbus-go/internal/mbnet/front.go` | p, Read |
| `src/modbus-go/internal/mbsec/mbsec.go` | addr, qty, Exception, addr, addr, ... |
| `src/modbus-go/internal/serverapp/pointmap.go` | n, clampUnit, v |
| `src/modbus-go/internal/sunspecapp/config.go` | s, x, appendUnique, v |
| `src/modbus-go/internal/sunspecapp/secevents.go` | kind, n, secReadError, kind, secRepeat, ... |
| `src/n8n-client/test/self-test.js` | limit |

## Connected Communities

- **OPC-UA-Client-Go +50 dirs** (84 cross-edges)
- **internal/serverapp +30 dirs** (47 cross-edges)
- **OPC-UA-Client-Go +17 dirs** (42 cross-edges)
- **cs_data_processor-go +24 dirs** (37 cross-edges)
- **OPC-UA-Client-Go +24 dirs** (28 cross-edges)
- **cs_data_processor-go +23 dirs** (22 cross-edges)
- **internal/mbcore +12 dirs** (17 cross-edges)
- **internal/serverapp +12 dirs** (9 cross-edges)
- **internal/serverapp +13 dirs** (5 cross-edges)
- **internal/clientapp +7 dirs** (4 cross-edges)
- **internal/sunspecapp +6 dirs** (3 cross-edges)
- **OPC-UA-Client-Go +11 dirs** (3 cross-edges)
- **go-common/jssecevents +3 dirs** (2 cross-edges)
- **internal/iecsec · TestClientIdentityChangesAcross…** (2 cross-edges)
- **internal/dnp3sec +3 dirs** (2 cross-edges)
- **iccp/iccp-client +3 dirs** (2 cross-edges)
- **internal/conv +2 dirs** (2 cross-edges)
- **. +1 dirs · TLSDoc** (1 cross-edges)
- **internal/iecsec · fakeConn** (1 cross-edges)
- **internal/clientapp · identifyUnit** (1 cross-edges)
- **internal/dnp3util +1 dirs** (1 cross-edges)
- **internal/srvapp · TestDistributeAutoTagsCompleteD…** (1 cross-edges)
- **iec60870-5** (1 cross-edges)
- **internal/dnp3sec +6 dirs** (1 cross-edges)
- **internal/sunspecapp · executeCommand** (1 cross-edges)
- **. +2 dirs · TestServerSecurityEvents** (1 cross-edges)
- **internal/serverapp +10 dirs** (1 cross-edges)
- **internal/serverapp +6 dirs** (1 cross-edges)
- **internal/clientapp +5 dirs** (1 cross-edges)
- **OPC-UA-Client-Go +1 dirs · convertOPCValue** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-412")
explore(operation:"context", task:"understand internal/srvapp +30 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
