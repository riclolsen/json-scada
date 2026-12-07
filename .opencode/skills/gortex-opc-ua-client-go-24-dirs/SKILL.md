---
name: gortex-opc-ua-client-go-24-dirs
description: "Work in the OPC-UA-Client-Go +24 dirs area — 979 symbols across 76 files (58% cohesion)"
---

# OPC-UA-Client-Go +24 dirs

979 symbols | 76 files | 58% cohesion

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
- `src/iec60870-5/cmd/iec104server/main.go`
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
| `` | LastIndex, string, tls, TrimPrefix, CipherSuites, ... |
| `external-call::dep:github.com/otfabric/go-sunspec/secevent` | github.com/otfabric/go-sunspec/secevent |
| `external-call::dep:github.com/riclolsen/go-iecp5/netpeer` | github.com/riclolsen/go-iecp5/netpeer |
| `src/OPC-UA-Client-Go/autotag.go` | path, parentName, full, i, eu, ... |
| `src/OPC-UA-Client-Go/browse_test.go` | TestSplitBrowsePath, parent, cases, path, c, ... |
| `src/OPC-UA-Client-Go/commandconv.go` | ok, el, n, jsonNumber, i |
| `src/OPC-UA-Client-Go/diagnostics.go` | nid, isEphemeralDiagnostic, address, isNumericID, err, ... |
| `src/OPC-UA-Client-Go/diagnostics_test.go` | cases, TestIsEphemeralDiagnostic, got, t, c |
| `src/OPC-UA-Client-Go/golden_tagdoc_test.go` | err, i, gl, g, n, ... |
| `src/OPC-UA-Client-Go/golden_update_test.go` | ts, badQuality, b, path, t, ... |
| `src/OPC-UA-Client-Go/mongo_commands_test.go` | asdu, t, reason, body, body, ... |
| `src/OPC-UA-Client-Go/mongo_update_size_test.go` | base, t, small, arr, TestUpdateSizeLimit, ... |
| `src/OPC-UA-Client-Go/secevents.go` | field, k, endpoint, libCategory, name, ... |
| `src/OPC-UA-Client-Go/secevents_test.go` | p, addr, portOf |
| `src/OPC-UA-Client-Go/security.go` | err, appName, keyPath, certPEM, err, ... |
| `src/OPC-UA-Client-Go/security_test.go` | t, info, second, err, TestEnsureClientCertGeneratesThenReuses, ... |
| `src/OPC-UA-Client-Go/tags_creation.go` | isArray, tagTypeFor, asdu, t, t, ... |
| `src/OPC-UA-Client-Go/uaconv_test.go` | t, TestConvertArrays, cases, TestArrayAsduIsParseableByCommandPath, got, ... |
| `src/cs_data_processor-go/metrics.go` | ok, name, Get, c |
| `src/dnp3-go/internal/clientapp/golden_docs_test.go` | wl, w, got, gl, g, ... |
| `src/dnp3-go/internal/dnp3sec/dnp3sec.go` | Seed, o, mac, a, linkAddr, ... |
| `src/dnp3-go/internal/dnp3sec/helpers_test.go` | hw, mac, ip, netpeerObservation |
| `src/dnp3-go/internal/dnp3util/endpoint.go` | defaultHost, h, port, port, text, ... |
| `src/go-common/jsconfig/jsconfig.go` | fallback, err, primary, path, cfg, ... |
| `src/go-common/jsconfig/jsconfig_test.go` | err, writeTemp, content, t, p, ... |
| `src/go-common/jsmongo/bsonget.go` | closure@262, e, GetBinaryMap, out, put, ... |
| `src/go-common/jsmongo/bsonget_test.go` | got, t, t, TestGetBinaryMap, TestGetBinaryMapMissingIsWritable, ... |
| `src/go-common/jssecevents/detect.go` | hit, out, sc, line, host, ... |
| `src/go-common/jssecevents/jssecevents_test.go` | mac, m, a, t, TestMACLookup, ... |
| `src/go-common/jstls/jstls.go` | ok, s, out, out, name, ... |
| `src/iccp/iccp-client/config.go` | str, tStr, contains, a, n |
| `src/iccp/iccp-client/main.go` | mappings, s, h, t, err, ... |
| `src/iccp/iccp-client/main_test.go` | cases, TestParseHostPort, t, c, p, ... |
| `src/iccp/iccp-client/secevents.go` | domain, resp, k, k, f, ... |
| `src/iccp/iccp-client/secevents_map.go` | p, d, peerDoc, objectRefOf, v, ... |
| `src/iccp/iccp-server/config.go` | port, str, parseLocalBind, convErr, port, ... |
| `src/iccp/iccp-server/main.go` | group1, domainNameOf |
| `src/iccp/iccp-server/main_test.go` | host, port, cases, err, c, ... |
| `src/iccp/iccp-server/secevents_map.go` | v, peerDoc, qual, info, source, ... |
| `src/iec60870-5/cmd/iec104server/main.go` | allowedPeers, out, ip, err, ip, ... |
| `src/iec60870-5/internal/conv/types.go` | b, i, i, neg, p, ... |
| `src/iec60870-5/internal/cs101util/cs101util.go` | port, host, portName, n, err, ... |
| `src/iec60870-5/internal/cs101util/cs101util_test.go` | in, TestIsTCPAddress, want, t, got, ... |
| `src/iec60870-5/internal/iecsec/client.go` | p, a, ConnBase, mac, keys, ... |
| `src/iec60870-5/internal/iecsec/iecsec.go` | i, hw, Severity, kind, li, ... |
| `src/iec61850/iec61850_client/connection.go` | addr, err, err, splitHostPort, addr, ... |
| `src/iec61850/iec61850_client/golden_docs_test.go` | wl, g, gl, err, w, ... |
| `src/iec61850/iec61850_client/mmsconv.go` | i, sfc, fcFromScanIndex, dataRef, getRefFc, ... |
| `src/iec61850/iec61850_client/mmsconv_test.go` | ref, cases, ref, fc, TestGetRefFc, ... |
| `src/iec61850/iec61850_client/mongo_commands.go` | reason, capitalizeReason |
| `src/iec61850/iec61850_client/reports.go` | ld, list, dottedDataSet, e, ok, ... |
| `src/iec61850/iec61850_client/review_fixes_test.go` | closure@82, closure@85, leaf, cmv, st, ... |
| `src/iec61850/iec61850_client/secevents.go` | v, nameplateText, dev, s, err, ... |
| `src/iec61850/iec61850_client/secevents_map.go` | a, p, v, m, k, ... |
| `src/iec61850/iec61850_client/tags_creation.go` | ok, ref, ok, ln, path, ... |
| `src/iec61850/iec61850_client/tags_creation_test.go` | TestSplitRef, t, ld, c, rest, ... |
| `src/iec61850/iec61850_server/cdc.go` | String |
| `src/iec61850/iec61850_server/manifest.go` | b, n, neg, i, n, ... |
| `src/iec61850/iec61850_server/model_builder.go` | maxLen, s, fnv32, b, s, ... |
| `src/iec61850/iec61850_server/model_builder_test.go` | conn, t, got, TestParseBindAddress, c, ... |
| `src/iec61850/iec61850_server/review_fixes_test.go` | c, got, TestVisibleString, cases, t |
| `src/iec61850/iec61850_server/secevents_map.go` | t, e, info, sev, fs, ... |
| `src/iec61850/iec61850_server/server.go` | host, host, p, conn, idx, ... |
| `src/modbus-go/internal/clientapp/autotag.go` | loc, topic, asdu, rest, objectAddress, ... |
| `src/modbus-go/internal/clientapp/clientapp_test.go` | cases, v, got, TestTagDocStateTexts, t, ... |
| `src/modbus-go/internal/clientapp/robustness_test.go` | ok, t, tc, desc, TestCommandValidation, ... |
| `src/modbus-go/internal/clientapp/secevents.go` | s, ctx, s, nextSession, closure@469, ... |
| `src/modbus-go/internal/drv/drv.go` | Error, Prefix, ConnLogger, msg, msg, ... |
| `src/modbus-go/internal/mbcore/codec.go` | c, Kind, enc, r, b, ... |
| `src/modbus-go/internal/mbnet/bridge.go` | s, i, p, defaultPort, JoinHostPort, ... |
| `src/modbus-go/internal/mbnet/front.go` | allowed, host, err, a, host, ... |
| `src/modbus-go/internal/mbnet/serial.go` | HandshakeWarning, s |
| `src/modbus-go/internal/mbnet/tlsconf.go` | closure@91, names, n, n, n, ... |
| `src/modbus-go/internal/sunspecapp/autotag.go` | t, uniqueName, names, tag, i |
| `src/modbus-go/internal/sunspecapp/secevents.go` | printable, secNewLink, closure@357, ip, host, ... |
| `src/modbus-go/internal/sunspecapp/values.go` | isStringType, t, t, tagType |

## Connected Communities

- **OPC-UA-Client-Go +17 dirs** (54 cross-edges)
- **internal/serverapp +30 dirs** (27 cross-edges)
- **OPC-UA-Client-Go +50 dirs** (26 cross-edges)
- **cs_data_processor-go +23 dirs** (22 cross-edges)
- **internal/clientapp +7 dirs** (15 cross-edges)
- **. +4 dirs** (12 cross-edges)
- **OPC-UA-Client-Go +5 dirs** (9 cross-edges)
- **go-common/jsconfig +8 dirs** (7 cross-edges)
- **internal/serverapp +12 dirs** (6 cross-edges)
- **internal/mbcore +12 dirs** (6 cross-edges)
- **internal/srvapp +30 dirs** (6 cross-edges)
- **OPC-UA-Client-Go +6 dirs** (4 cross-edges)
- **OPC-UA-Client-Go +1 dirs · TestIdentifyServer** (4 cross-edges)
- **. +6 dirs** (4 cross-edges)
- **cs_data_processor-go +24 dirs** (4 cross-edges)
- **internal/serverapp +13 dirs** (4 cross-edges)
- **OPC-UA-Client-Go +11 dirs** (3 cross-edges)
- **OPC-UA-Client-Go +1 dirs · TestConvertDateTime** (2 cross-edges)
- **iccp/iccp-client +3 dirs** (2 cross-edges)
- **internal/dnp3sec +3 dirs** (2 cross-edges)
- **iec61850/iec61850_client +4 dirs** (2 cross-edges)
- **OPC-UA-Client-Go +3 dirs** (2 cross-edges)
- **OPC-UA-Client-Go +1 dirs · convertOPCValue** (2 cross-edges)
- **OPC-UA-Client-Go +1 dirs · arrayVariant** (1 cross-edges)
- **internal/sunspecapp +3 dirs** (1 cross-edges)
- **iec61850/iec61850_server · tlsDoc** (1 cross-edges)
- **internal/serverapp +3 dirs** (1 cross-edges)
- **. +1 dirs · main** (1 cross-edges)
- **OPC-UA-Client-Go · field** (1 cross-edges)
- **OPC-UA-Client-Go +2 dirs** (1 cross-edges)
- **go-common/jsconfig** (1 cross-edges)
- **OPC-UA-Client-Go +1 dirs · commandVariant** (1 cross-edges)
- **iccp/iccp-client +2 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-425")
explore(operation:"context", task:"understand OPC-UA-Client-Go +24 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
