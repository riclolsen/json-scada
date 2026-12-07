---
name: gortex-opc-ua-client-go-23-dirs
description: "Work in the OPC-UA-Client-Go +23 dirs area — 976 symbols across 76 files (58% cohesion)"
---

# OPC-UA-Client-Go +23 dirs

976 symbols | 76 files | 58% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::dep:github.com/otfabric/go-sunspec/secevent`
- `external-call::dep:github.com/riclolsen/go-iecp5/netpeer`
- `src/OPC-UA-Client-Go/autotag.go`
- `src/OPC-UA-Client-Go/browse_test.go`
- `src/OPC-UA-Client-Go/commandconv.go`
- `src/OPC-UA-Client-Go/diagnostics.go`
- `src/OPC-UA-Client-Go/diagnostics_test.go`
- `src/OPC-UA-Client-Go/golden_tagdoc_test.go`
- `src/OPC-UA-Client-Go/golden_update_test.go`
- `src/OPC-UA-Client-Go/mongo_commands_test.go`
- `src/OPC-UA-Client-Go/mongo_update_size_test.go`
- `src/OPC-UA-Client-Go/secevents.go`
- `src/OPC-UA-Client-Go/secevents_test.go`
- `src/OPC-UA-Client-Go/security.go`
- `src/OPC-UA-Client-Go/security_test.go`
- `src/OPC-UA-Client-Go/tags_creation.go`
- `src/OPC-UA-Client-Go/uaconv_test.go`
- `src/cs_data_processor-go/metrics.go`
- `src/dnp3-go/internal/clientapp/golden_docs_test.go`
- `src/dnp3-go/internal/dnp3sec/dnp3sec.go`
- `src/dnp3-go/internal/dnp3sec/helpers_test.go`
- `src/dnp3-go/internal/dnp3util/endpoint.go`
- `src/go-common/jsconfig/jsconfig.go`
- `src/go-common/jsconfig/jsconfig_test.go`
- `src/go-common/jsmongo/bsonget.go`
- `src/go-common/jsmongo/bsonget_test.go`
- `src/go-common/jssecevents/detect.go`
- `src/go-common/jssecevents/jssecevents_test.go`
- `src/go-common/jstls/jstls.go`
- `src/iccp/iccp-client/config.go`
- `src/iccp/iccp-client/main.go`
- `src/iccp/iccp-client/main_test.go`
- `src/iccp/iccp-client/secevents.go`
- `src/iccp/iccp-client/secevents_map.go`
- `src/iccp/iccp-server/config.go`
- `src/iccp/iccp-server/main.go`
- `src/iccp/iccp-server/main_test.go`
- `src/iccp/iccp-server/secevents_map.go`
- `src/iec60870-5/internal/conv/types.go`
- `src/iec60870-5/internal/cs101util/cs101util.go`
- `src/iec60870-5/internal/cs101util/cs101util_test.go`
- `src/iec60870-5/internal/iecsec/client.go`
- `src/iec60870-5/internal/iecsec/iecsec.go`
- `src/iec61850/iec61850_client/connection.go`
- `src/iec61850/iec61850_client/golden_docs_test.go`
- `src/iec61850/iec61850_client/mmsconv.go`
- `src/iec61850/iec61850_client/mmsconv_test.go`
- `src/iec61850/iec61850_client/mongo_commands.go`
- `src/iec61850/iec61850_client/reports.go`
- `src/iec61850/iec61850_client/review_fixes_test.go`
- `src/iec61850/iec61850_client/secevents.go`
- `src/iec61850/iec61850_client/secevents_map.go`
- `src/iec61850/iec61850_client/tags_creation.go`
- `src/iec61850/iec61850_client/tags_creation_test.go`
- `src/iec61850/iec61850_server/cdc.go`
- `src/iec61850/iec61850_server/manifest.go`
- `src/iec61850/iec61850_server/model_builder.go`
- `src/iec61850/iec61850_server/model_builder_test.go`
- `src/iec61850/iec61850_server/review_fixes_test.go`
- `src/iec61850/iec61850_server/secevents.go`
- `src/iec61850/iec61850_server/secevents_map.go`
- `src/iec61850/iec61850_server/server.go`
- `src/modbus-go/internal/clientapp/autotag.go`
- `src/modbus-go/internal/clientapp/clientapp_test.go`
- `src/modbus-go/internal/clientapp/robustness_test.go`
- `src/modbus-go/internal/clientapp/secevents.go`
- `src/modbus-go/internal/drv/drv.go`
- `src/modbus-go/internal/mbcore/codec.go`
- `src/modbus-go/internal/mbnet/bridge.go`
- `src/modbus-go/internal/mbnet/front.go`
- `src/modbus-go/internal/mbnet/serial.go`
- `src/modbus-go/internal/mbnet/tlsconf.go`
- `src/modbus-go/internal/sunspecapp/autotag.go`
- `src/modbus-go/internal/sunspecapp/secevents.go`
- `src/modbus-go/internal/sunspecapp/values.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | MustParseAddr, Trim, Index, ToValidUTF8, CommandContext, ... |
| `external-call::dep:github.com/otfabric/go-sunspec/secevent` | github.com/otfabric/go-sunspec/secevent |
| `external-call::dep:github.com/riclolsen/go-iecp5/netpeer` | github.com/riclolsen/go-iecp5/netpeer |
| `src/OPC-UA-Client-Go/autotag.go` | euUnit, i, eu, path, parentName, ... |
| `src/OPC-UA-Client-Go/browse_test.go` | TestSplitBrowsePath, t, c, cases, path, ... |
| `src/OPC-UA-Client-Go/commandconv.go` | i, ok, jsonNumber, n, el |
| `src/OPC-UA-Client-Go/diagnostics.go` | isEphemeralDiagnostic, isNumericID, path, nid, seg, ... |
| `src/OPC-UA-Client-Go/diagnostics_test.go` | cases, c, got, TestIsEphemeralDiagnostic, t |
| `src/OPC-UA-Client-Go/golden_tagdoc_test.go` | docs, gl, i, names, g, ... |
| `src/OPC-UA-Client-Go/golden_update_test.go` | want, cases, t, err, ts, ... |
| `src/OPC-UA-Client-Go/mongo_commands_test.go` | err, err, asdu, v, body, ... |
| `src/OPC-UA-Client-Go/mongo_update_size_test.go` | base, small, t, TestUpdateSizeLimit, arr, ... |
| `src/OPC-UA-Client-Go/secevents.go` | standardMethodKind, k, name, endpointKey, field, ... |
| `src/OPC-UA-Client-Go/secevents_test.go` | p, addr, portOf |
| `src/OPC-UA-Client-Go/security.go` | appURI, dir, ensureClientCert, lerr, kp, ... |
| `src/OPC-UA-Client-Go/security_test.go` | info, second, t, dir, err, ... |
| `src/OPC-UA-Client-Go/tags_creation.go` | t, asdu, t, isArray, t, ... |
| `src/OPC-UA-Client-Go/uaconv_test.go` | splitOnBracket, t, n, tp, t, ... |
| `src/cs_data_processor-go/metrics.go` | c, Get, name, ok |
| `src/dnp3-go/internal/clientapp/golden_docs_test.go` | g, i, gl, want, gl, ... |
| `src/dnp3-go/internal/dnp3sec/dnp3sec.go` | Seed, err, linkAddr, ip, err, ... |
| `src/dnp3-go/internal/dnp3sec/helpers_test.go` | hw, mac, ip, netpeerObservation |
| `src/dnp3-go/internal/dnp3util/endpoint.go` | HostOf, err, host, defaultHost, h, ... |
| `src/go-common/jsconfig/jsconfig.go` | cfg, primary, fallback, err, argPath, ... |
| `src/go-common/jsconfig/jsconfig_test.go` | err, content, writeTemp, t, t, ... |
| `src/go-common/jsmongo/bsonget.go` | e, v, out, key, doc, ... |
| `src/go-common/jsmongo/bsonget_test.go` | got, t, TestGetBinaryMapMissingIsWritable, TestGetBinaryMap, t, ... |
| `src/go-common/jssecevents/detect.go` | hit, ip, addr, line, SplitAddr, ... |
| `src/go-common/jssecevents/jssecevents_test.go` | a, m, m, t, TestMACLookup, ... |
| `src/go-common/jstls/jstls.go` | out, out, id, list, ParseCipherList, ... |
| `src/iccp/iccp-client/config.go` | str, contains, n, a, tStr |
| `src/iccp/iccp-client/main.go` | err, tagMapping, i, s, t, ... |
| `src/iccp/iccp-client/main_test.go` | p, TestParseHostPort, c, cases, h, ... |
| `src/iccp/iccp-client/secevents.go` | v, v, err, domain, e, ... |
| `src/iccp/iccp-client/secevents_map.go` | peer, fs, kindInfo, ok, f, ... |
| `src/iccp/iccp-server/config.go` | h, a, s, str, p, ... |
| `src/iccp/iccp-server/main.go` | domainNameOf, group1 |
| `src/iccp/iccp-server/main_test.go` | TestParseLocalBind, cases, c, host, err, ... |
| `src/iccp/iccp-server/secevents_map.go` | toSecDoc, k, e, d, peer, ... |
| `src/iec60870-5/internal/conv/types.go` | itoa, i, b, i, baseType, ... |
| `src/iec60870-5/internal/cs101util/cs101util.go` | port, IsTCPAddress, portName, err, n, ... |
| `src/iec60870-5/internal/cs101util/cs101util_test.go` | got, TestIsTCPAddress, t, cases, in, ... |
| `src/iec60870-5/internal/iecsec/client.go` | id, id, ip, t, connBase, ... |
| `src/iec60870-5/internal/iecsec/iecsec.go` | ip, kind, i, ok, li, ... |
| `src/iec61850/iec61850_client/connection.go` | host, err, port, addr, addr, ... |
| `src/iec61850/iec61850_client/golden_docs_test.go` | t, err, name, checkGolden, i, ... |
| `src/iec61850/iec61850_client/mmsconv.go` | sfc, name, getRefFc2, i, fc, ... |
| `src/iec61850/iec61850_client/mmsconv_test.go` | ref, fc, c, ref, t, ... |
| `src/iec61850/iec61850_client/mongo_commands.go` | reason, capitalizeReason |
| `src/iec61850/iec61850_client/reports.go` | res, ctx, err, cli, containsString, ... |
| `src/iec61850/iec61850_client/review_fixes_test.go` | cmv, leaf, closure@85, st, closure@88, ... |
| `src/iec61850/iec61850_client/secevents.go` | np, lds, f, budget, comp, ... |
| `src/iec61850/iec61850_client/secevents_map.go` | peer, tlsVersionName, info, t, v, ... |
| `src/iec61850/iec61850_client/tags_creation.go` | ld, ok, path, ln, ref, ... |
| `src/iec61850/iec61850_client/tags_creation_test.go` | rest, cases, t, ln, TestSplitRef, ... |
| `src/iec61850/iec61850_server/cdc.go` | String |
| `src/iec61850/iec61850_server/manifest.go` | n, neg, b, itoa, n, ... |
| `src/iec61850/iec61850_server/model_builder.go` | s, hash, b, hash, maxLen, ... |
| `src/iec61850/iec61850_server/model_builder_test.go` | c, t, cases, got, got, ... |
| `src/iec61850/iec61850_server/review_fixes_test.go` | t, c, cases, TestVisibleString, got |
| `src/iec61850/iec61850_server/secevents.go` | chk, n, ip, controlReceived, c, ... |
| `src/iec61850/iec61850_server/secevents_map.go` | k, peer, e, info, sev, ... |
| `src/iec61850/iec61850_server/server.go` | port, addr, host, hostOnly, host, ... |
| `src/modbus-go/internal/clientapp/autotag.go` | tag, textFalse, orderExtra, asdu, asdu, ... |
| `src/modbus-go/internal/clientapp/clientapp_test.go` | k, t, want, closure@98, c, ... |
| `src/modbus-go/internal/clientapp/robustness_test.go` | t, TestCommandValidation, desc, ok, tc, ... |
| `src/modbus-go/internal/clientapp/secevents.go` | s, ip, host, closure@469, err, ... |
| `src/modbus-go/internal/drv/drv.go` | Error, msg, msg, Prefix, Info, ... |
| `src/modbus-go/internal/mbcore/codec.go` | r, c, i, Kind, enc, ... |
| `src/modbus-go/internal/mbnet/bridge.go` | err, rest, host, i, host, ... |
| `src/modbus-go/internal/mbnet/front.go` | c, a, host, host, err, ... |
| `src/modbus-go/internal/mbnet/serial.go` | s, HandshakeWarning |
| `src/modbus-go/internal/mbnet/tlsconf.go` | n, iana, n, list, closure@91, ... |
| `src/modbus-go/internal/sunspecapp/autotag.go` | t, uniqueName, tag, names, i |
| `src/modbus-go/internal/sunspecapp/secevents.go` | closure@357, printable, err, s, addr, ... |
| `src/modbus-go/internal/sunspecapp/values.go` | t, t, isStringType, tagType |

## Connected Communities

- **OPC-UA-Client-Go +22 dirs** (68 cross-edges)
- **OPC-UA-Client-Go +49 dirs** (26 cross-edges)
- **cs_data_processor-go +25 dirs** (21 cross-edges)
- **iec61850/iec61850_client +27 dirs** (16 cross-edges)
- **internal/clientapp +7 dirs** (15 cross-edges)
- **. +4 dirs** (12 cross-edges)
- **OPC-UA-Client-Go +5 dirs** (9 cross-edges)
- **internal/mbcore +12 dirs** (7 cross-edges)
- **internal/srvapp +29 dirs** (6 cross-edges)
- **internal/serverapp +14 dirs** (6 cross-edges)
- **internal/serverapp +13 dirs** (4 cross-edges)
- **OPC-UA-Client-Go +1 dirs · TestIdentifyServer** (4 cross-edges)
- **OPC-UA-Client-Go +6 dirs** (4 cross-edges)
- **. +6 dirs** (4 cross-edges)
- **OPC-UA-Client-Go +12 dirs** (4 cross-edges)
- **cs_data_processor-go +24 dirs** (4 cross-edges)
- **. +3 dirs · seed** (3 cross-edges)
- **iccp/iccp-client +3 dirs** (2 cross-edges)
- **OPC-UA-Client-Go +1 dirs · convertOPCValue** (2 cross-edges)
- **internal/serverapp +2 dirs · TestWatcherPipelineAndRestart** (2 cross-edges)
- **iec61850/iec61850_client +4 dirs** (2 cross-edges)
- **OPC-UA-Client-Go +3 dirs** (2 cross-edges)
- **OPC-UA-Client-Go +1 dirs · TestConvertDateTime** (2 cross-edges)
- **internal/dnp3sec +3 dirs · TLSVersionName** (2 cross-edges)
- **internal/sunspecapp +3 dirs** (1 cross-edges)
- **OPC-UA-Client-Go +2 dirs** (1 cross-edges)
- **iec61850/iec61850_client +3 dirs** (1 cross-edges)
- **iccp/iccp-client +2 dirs** (1 cross-edges)
- **. +1 dirs · PeerFromConn** (1 cross-edges)
- **OPC-UA-Client-Go +1 dirs · commandVariant** (1 cross-edges)
- **iec61850/iec61850_server · identify** (1 cross-edges)
- **iec61850/iec61850_server · tlsDoc** (1 cross-edges)
- **. +1 dirs · main** (1 cross-edges)
- **OPC-UA-Client-Go · field** (1 cross-edges)
- **OPC-UA-Client-Go +1 dirs · arrayVariant** (1 cross-edges)
- **internal/serverapp +3 dirs** (1 cross-edges)
- **modbus-go/internal · startSecServer** (1 cross-edges)
- **go-common/jsconfig** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-427")
explore(operation:"context", task:"understand OPC-UA-Client-Go +23 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
