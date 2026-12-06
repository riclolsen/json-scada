---
name: gortex-cs-data-processor-go-24-dirs
description: "Work in the cs_data_processor-go +24 dirs area — 1060 symbols across 82 files (63% cohesion)"
---

# cs_data_processor-go +24 dirs

1060 symbols | 82 files | 63% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/OPC-UA-Client-Go/autotag.go`
- `src/OPC-UA-Client-Go/browse.go`
- `src/OPC-UA-Client-Go/commandconv.go`
- `src/OPC-UA-Client-Go/commandconv_test.go`
- `src/OPC-UA-Client-Go/mongo_commands.go`
- `src/OPC-UA-Client-Go/mongo_commands_test.go`
- `src/OPC-UA-Client-Go/robustness_test.go`
- `src/OPC-UA-Client-Go/uaconv.go`
- `src/OPC-UA-Client-Go/uaconv_test.go`
- `src/calculations/formulas.go`
- `src/calculations/formulas_test.go`
- `src/cs_data_processor-go/alarmlist.go`
- `src/cs_data_processor-go/alarmlist_test.go`
- `src/cs_data_processor-go/commstatus.go`
- `src/cs_data_processor-go/commstatus_test.go`
- `src/cs_data_processor-go/jsutil.go`
- `src/cs_data_processor-go/jsutil_test.go`
- `src/cs_data_processor-go/limits.go`
- `src/cs_data_processor-go/limits_test.go`
- `src/cs_data_processor-go/metrics.go`
- `src/cs_data_processor-go/process.go`
- `src/cs_data_processor-go/rawdoc.go`
- `src/cs_data_processor-go/retention.go`
- `src/cs_data_processor-go/retention_test.go`
- `src/dnp3-go/internal/clientapp/address_test.go`
- `src/dnp3-go/internal/clientapp/autocreate.go`
- `src/dnp3-go/internal/clientapp/commands.go`
- `src/dnp3-go/internal/clientapp/robustness_test.go`
- `src/dnp3-go/internal/dnp3util/countchan.go`
- `src/dnp3-go/internal/dnp3util/crob_test.go`
- `src/dnp3-go/internal/dnp3util/groups.go`
- `src/dnp3-go/internal/serverapp/autocreate.go`
- `src/dnp3-go/internal/serverapp/convert.go`
- `src/dnp3-go/internal/serverapp/robustness_test.go`
- `src/go-common/jscommands/jscommands.go`
- `src/go-common/jsmongo/bsonget.go`
- `src/go-common/jsmongo/bsonget_test.go`
- `src/go-common/jsrtdata/jsrtdata.go`
- `src/go-common/jsrtdata/jsrtdata_test.go`
- `src/iccp/iccp-client/config.go`
- `src/iccp/iccp-client/main.go`
- `src/iccp/iccp-client/secevents_map.go`
- `src/iccp/iccp-server/config.go`
- `src/iccp/iccp-server/main.go`
- `src/iccp/iccp-server/secevents_map.go`
- `src/iec60870-5/internal/cliapp/autotag.go`
- `src/iec60870-5/internal/cliapp/engine.go`
- `src/iec60870-5/internal/conv/numeric_test.go`
- `src/iec60870-5/internal/model/u32_test.go`
- `src/iec61850/iec61850_client/mmsconv.go`
- `src/iec61850/iec61850_client/mmsconv_test.go`
- `src/iec61850/iec61850_client/mongo_commands.go`
- `src/iec61850/iec61850_client/mongo_update.go`
- `src/iec61850/iec61850_client/tags_creation_test.go`
- `src/iec61850/iec61850_server/controls.go`
- `src/iec61850/iec61850_server/controls_test.go`
- `src/modbus-go/internal/clientapp/autotag.go`
- `src/modbus-go/internal/clientapp/commands.go`
- `src/modbus-go/internal/clientapp/connection.go`
- `src/modbus-go/internal/clientapp/planner.go`
- `src/modbus-go/internal/clientapp/robustness_test.go`
- `src/modbus-go/internal/clientapp/secevents.go`
- `src/modbus-go/internal/drv/drv.go`
- `src/modbus-go/internal/loopback/loopback_test.go`
- `src/modbus-go/internal/loopback/robustness_test.go`
- `src/modbus-go/internal/loopback/secevents_test.go`
- `src/modbus-go/internal/mbcore/codec.go`
- `src/modbus-go/internal/mbcore/jsnum.go`
- `src/modbus-go/internal/mbcore/mbcore_test.go`
- `src/modbus-go/internal/mbcore/rtu.go`
- `src/modbus-go/internal/mbnet/front.go`
- `src/modbus-go/internal/serverapp/config.go`
- `src/modbus-go/internal/serverapp/pointmap.go`
- `src/modbus-go/internal/serverapp/serverapp_test.go`
- `src/modbus-go/internal/serverapp/watcher.go`
- `src/modbus-go/internal/sunspecapp/address.go`
- `src/modbus-go/internal/sunspecapp/config.go`
- `src/modbus-go/internal/sunspecapp/connection.go`
- `src/modbus-go/internal/sunspecapp/secevents.go`
- `src/modbus-go/internal/sunspecapp/values.go`
- `src/server_realtime_auth/app/controllers/auth.controller.js`

## Key Files

| File | Symbols |
|------|---------|
| `` | Float64bits, int32, Itoa, FormatInt, ContainsAny, ... |
| `src/OPC-UA-Client-Go/autotag.go` | low, validRange, high |
| `src/OPC-UA-Client-Go/browse.go` | ok, browseDescription, limitID, err, n, ... |
| `src/OPC-UA-Client-Go/commandconv.go` | toFloat32, f, v |
| `src/OPC-UA-Client-Go/commandconv_test.go` | err, t, refused, v, c, ... |
| `src/OPC-UA-Client-Go/mongo_commands.go` | err, ackCommand, collCmds, docID, ctx, ... |
| `src/OPC-UA-Client-Go/mongo_commands_test.go` | TestCommandVariantScalars, cases, closure@55, c, t |
| `src/OPC-UA-Client-Go/robustness_test.go` | TestTypedArgument, cases, ab, a, b, ... |
| `src/OPC-UA-Client-Go/uaconv.go` | inner, ok, v, v, numericOf, ... |
| `src/OPC-UA-Client-Go/uaconv_test.go` | code, closure@58, nid, cases, got, ... |
| `src/calculations/formulas.go` | transient, v, inv, boolVal, invalid, ... |
| `src/calculations/formulas_test.go` | code, invalid, v, val, c, ... |
| `src/cs_data_processor-go/alarmlist.go` | value, alarmStateOk, alarmState, digitalAlarmActive |
| `src/cs_data_processor-go/alarmlist_test.go` | TestDigitalAlarmActive, got, c, t, cases |
| `src/cs_data_processor-go/commstatus.go` | seen, doc, ok, err, mirror, ... |
| `src/cs_data_processor-go/commstatus_test.go` | now, t, alive, TestCsStallObserve, now, ... |
| `src/cs_data_processor-go/jsutil.go` | t, frac, exp, intPart, err, ... |
| `src/cs_data_processor-go/jsutil_test.go` | cases, c, t, got, c, ... |
| `src/cs_data_processor-go/limits.go` | hold, alarmRangeResult, prev, escalated, prev, ... |
| `src/cs_data_processor-go/limits_test.go` | TestHasLimits, t, cases, got, c |
| `src/cs_data_processor-go/metrics.go` | counts, acc, seen, width, shift, ... |
| `src/cs_data_processor-go/process.go` | QueueDepths |
| `src/cs_data_processor-go/rawdoc.go` | v, rawValueNum, jsBSONNumber, v, f, ... |
| `src/cs_data_processor-go/retention.go` | db, err, ok, ok, found, ... |
| `src/cs_data_processor-go/retention_test.go` | cases, got, c, TestRetentionDays, t |
| `src/dnp3-go/internal/clientapp/address_test.go` | c, TestValidPointIndex, got, t |
| `src/dnp3-go/internal/clientapp/autocreate.go` | supervisedOfCommand, valueString, origin, isDigital, doc, ... |
| `src/dnp3-go/internal/clientapp/commands.go` | analogOutput, index, value, variation |
| `src/dnp3-go/internal/clientapp/robustness_test.go` | c, ok, t, cases, TestAnalogOutputRefusesWhatDoesNotFit |
| `src/dnp3-go/internal/dnp3util/countchan.go` | Factor, d, Min, Jitter, d, ... |
| `src/dnp3-go/internal/dnp3util/crob_test.go` | c, t, got, TestCROBFor, cases, ... |
| `src/dnp3-go/internal/dnp3util/groups.go` | GroupDescription, g |
| `src/dnp3-go/internal/serverapp/autocreate.go` | v, pushDestination, asdu, objectAddress, err, ... |
| `src/dnp3-go/internal/serverapp/convert.go` | v, counterValue |
| `src/dnp3-go/internal/serverapp/robustness_test.go` | c, t, cases, got, clamped, ... |
| `src/go-common/jscommands/jscommands.go` | apply, coll, update, Cancel, ctx, ... |
| `src/go-common/jsmongo/bsonget.go` | ToTime, v, b, ToBool, def, ... |
| `src/go-common/jsmongo/bsonget_test.go` | got, TestGetU32ClampsAndFloors, doc, TestGetU32MatchesTheOldToU32, cases, ... |
| `src/go-common/jsrtdata/jsrtdata.go` | objectAddress, connNumber, SupervisedFilter |
| `src/go-common/jsrtdata/jsrtdata_test.go` | t, TestSupervisedFilterPinsOrigin, f |
| `src/iccp/iccp-client/config.go` | v, commonAddrToFloat64, err, f |
| `src/iccp/iccp-client/main.go` | iccpTimeStampToTime, t, hoursShift, dv, dataValueToFloat |
| `src/iccp/iccp-client/secevents_map.go` | p, acseIdentity |
| `src/iccp/iccp-server/config.go` | f, commonAddrToFloat64, err, v, v, ... |
| `src/iccp/iccp-server/main.go` | text, v, rtDoc, kconv1, ok, ... |
| `src/iccp/iccp-server/secevents_map.go` | acseIdentity, p |
| `src/iec60870-5/internal/cliapp/autotag.go` | NewRealtimeTagDoc, tag, id, isDigital, baseType, ... |
| `src/iec60870-5/internal/cliapp/engine.go` | bsontt, iv, bsontt, asduStr, asduStr, ... |
| `src/iec60870-5/internal/conv/numeric_test.go` | c, got, cases, TestBits32, t |
| `src/iec60870-5/internal/model/u32_test.go` | got, cases, doc, err, err, ... |
| `src/iec61850/iec61850_client/mmsconv.go` | bitStringToUint32BE, b, i, out, out, ... |
| `src/iec61850/iec61850_client/mmsconv_test.go` | TestFormatDouble, c, cases, t, got |
| `src/iec61850/iec61850_client/mongo_commands.go` | collCmds, id, err, value, ctx, ... |
| `src/iec61850/iec61850_client/mongo_update.go` | sup, ctx, linkSupervised, commandID, cancel, ... |
| `src/iec61850/iec61850_client/tags_creation_test.go` | ok, set, TestUpdateModelShape, ok, f, ... |
| `src/iec61850/iec61850_server/controls.go` | on, v, convertCommandValue, value, f, ... |
| `src/iec61850/iec61850_server/controls_test.go` | cases, s, TestConvertCommandValue, t, mp, ... |
| `src/modbus-go/internal/clientapp/autotag.go` | NextKey, ctx, doc, err |
| `src/modbus-go/internal/clientapp/commands.go` | Ack, ok, desc, ok, f, ... |
| `src/modbus-go/internal/clientapp/connection.go` | tag, adoptBlocks, byID, b, ms, ... |
| `src/modbus-go/internal/clientapp/planner.go` | ObjectAddress, asdu, Binding, d, Unit, ... |
| `src/modbus-go/internal/clientapp/robustness_test.go` | t, b, docs, c, b, ... |
| `src/modbus-go/internal/clientapp/secevents.go` | lateAnswerWindow |
| `src/modbus-go/internal/drv/drv.go` | present, f, AnyString, formatNum, f, ... |
| `src/modbus-go/internal/loopback/loopback_test.go` | ctx, Ack, desc, desc, ackStore, ... |
| `src/modbus-go/internal/loopback/robustness_test.go` | desc, ok, Ack, id |
| `src/modbus-go/internal/loopback/secevents_test.go` | n, ctx, Watch, onInsert |
| `src/modbus-go/internal/mbcore/codec.go` | n, i, Msg, v, perm, ... |
| `src/modbus-go/internal/mbcore/jsnum.go` | f, digits, digits, err, ne, ... |
| `src/modbus-go/internal/mbcore/mbcore_test.go` | cases, got, f, TestJSNumberString, want, ... |
| `src/modbus-go/internal/mbcore/rtu.go` | ms, baudRate, override, RTUIdleGapMs, c, ... |
| `src/modbus-go/internal/mbnet/front.go` | raw, cfg, closure@345, verify, c, ... |
| `src/modbus-go/internal/serverapp/config.go` | out, out, key, f, f, ... |
| `src/modbus-go/internal/serverapp/pointmap.go` | s, p, isCommand, asduStr, v, ... |
| `src/modbus-go/internal/serverapp/serverapp_test.go` | route, raw, p |
| `src/modbus-go/internal/serverapp/watcher.go` | dest, value, d, apply, k1, ... |
| `src/modbus-go/internal/sunspecapp/address.go` | g, String, sb |
| `src/modbus-go/internal/sunspecapp/config.go` | it, items, link, doc, u, ... |
| `src/modbus-go/internal/sunspecapp/connection.go` | msDur, giDue, ms |
| `src/modbus-go/internal/sunspecapp/secevents.go` | a, lateAnswerWindow, b, sameValue |
| `src/modbus-go/internal/sunspecapp/values.go` | x, rawFloat, p, s, PointValue, ... |
| `src/server_realtime_auth/app/controllers/auth.controller.js` | want |

## Entry Points

- `src/iec60870-5/internal/cliapp/autotag.go::NewRealtimeTagDoc`

## Connected Communities

- **OPC-UA-Client-Go +50 dirs** (35 cross-edges)
- **OPC-UA-Client-Go +17 dirs** (27 cross-edges)
- **internal/srvapp +30 dirs** (26 cross-edges)
- **cs_data_processor-go +23 dirs** (17 cross-edges)
- **internal/serverapp +13 dirs** (17 cross-edges)
- **OPC-UA-Client-Go +24 dirs** (16 cross-edges)
- **internal/clientapp +7 dirs** (14 cross-edges)
- **internal/mbcore +12 dirs** (12 cross-edges)
- **iccp/iccp-client +3 dirs** (12 cross-edges)
- **internal/serverapp +30 dirs** (11 cross-edges)
- **internal/serverapp +10 dirs** (8 cross-edges)
- **internal/serverapp +3 dirs** (8 cross-edges)
- **cs_data_processor-go +1 dirs · handleChange** (8 cross-edges)
- **OPC-UA-Client-Go +2 dirs** (7 cross-edges)
- **OPC-UA-Client-Go +11 dirs** (5 cross-edges)
- **internal/clientapp +5 dirs** (4 cross-edges)
- **internal/conv +2 dirs** (4 cross-edges)
- **OPC-UA-Client-Go +1 dirs · commandVariant** (4 cross-edges)
- **internal/serverapp +6 dirs** (4 cross-edges)
- **iec61850/iec61850_client +3 dirs** (3 cross-edges)
- **internal/serverapp +12 dirs** (3 cross-edges)
- **internal/mbcore +3 dirs · ParseAsdu** (3 cross-edges)
- **OPC-UA-Client-Go +6 dirs** (3 cross-edges)
- **OPC-UA-Client-Go +4 dirs** (2 cross-edges)
- **go-common/jsrtdata · SourceDataUpdate** (2 cross-edges)
- **OPC-UA-Client-Go +1 dirs · convertOPCValue** (2 cross-edges)
- **cs_data_processor-go +1 dirs · bsonValueToJSON** (2 cross-edges)
- **OPC-UA-Client-Go +1 dirs · TestConvertDateTime** (1 cross-edges)
- **go-common/jscommands · TestAckDoc** (1 cross-edges)
- **go-common/jsconfig +8 dirs** (1 cross-edges)
- **modbus-go/internal · TestPointMapServing** (1 cross-edges)
- **internal/serverapp +2 dirs** (1 cross-edges)
- **internal/mbcore +1 dirs** (1 cross-edges)
- **iec61850/iec61850_client +1 dirs · IECValue** (1 cross-edges)
- **cs_data_processor-go +3 dirs** (1 cross-edges)
- **internal/mbcore +3 dirs · Decode** (1 cross-edges)
- **iec61850/iec61850_client · TestValueBsonWrapper** (1 cross-edges)
- **go-common/jscommands · TestCancelDoc** (1 cross-edges)
- **go-common/jstags · TestBaseDocFieldSet** (1 cross-edges)
- **iec61850/iec61850_client · mmsGetTimestamp** (1 cross-edges)
- **internal/sunspecapp +6 dirs** (1 cross-edges)
- **. +3 dirs · makeCerts** (1 cross-edges)
- **iec61850/iec61850_client +1 dirs · newCommandDoc** (1 cross-edges)
- **dnp3-go/internal · ApplyValue** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-266")
explore(operation:"context", task:"understand cs_data_processor-go +24 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/iec60870-5/internal/cliapp/autotag.go::NewRealtimeTagDoc"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
