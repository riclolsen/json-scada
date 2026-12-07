---
name: gortex-internal-serverapp-14-dirs
description: "Work in the internal/serverapp +14 dirs area — 455 symbols across 32 files (78% cohesion)"
---

# internal/serverapp +14 dirs

455 symbols | 32 files | 78% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `src/OPC-UA-Client-Go/config.go`
- `src/OPC-UA-Client-Go/main.go`
- `src/OPC-UA-Client-Go/robustness_test.go`
- `src/OPC-UA-Client-Go/secevents.go`
- `src/dnp3-go/internal/clientapp/config.go`
- `src/dnp3-go/internal/clientapp/model.go`
- `src/dnp3-go/internal/dnp3sec/dnp3sec.go`
- `src/dnp3-go/internal/dnp3sec/server.go`
- `src/dnp3-go/internal/serverapp/autocreate.go`
- `src/dnp3-go/internal/serverapp/commands.go`
- `src/dnp3-go/internal/serverapp/config.go`
- `src/dnp3-go/internal/serverapp/convert.go`
- `src/dnp3-go/internal/serverapp/model.go`
- `src/go-common/jscommands/jscommands.go`
- `src/go-common/jscommands/jscommands_test.go`
- `src/go-common/jsmodel/jsmodel.go`
- `src/go-common/jsmongo/bsonget.go`
- `src/go-common/jsmongo/bsonget_test.go`
- `src/go-common/jsmongo/jsmongo.go`
- `src/go-common/jssecevents/detect.go`
- `src/go-common/jssecevents/helpers.go`
- `src/iec60870-5/internal/iecsec/server.go`
- `src/iec61850/iec61850_client/config.go`
- `src/iec61850/iec61850_client/main.go`
- `src/iec61850/iec61850_client/mongo_commands.go`
- `src/iec61850/iec61850_server/config.go`
- `src/iec61850/iec61850_server/points.go`
- `src/iec61850/iec61850_server/secevents.go`
- `src/modbus-go/internal/clientapp/secevents.go`
- `src/modbus-go/internal/serverapp/secevents.go`
- `src/modbus-go/internal/sunspecapp/autotag.go`

## Key Files

| File | Symbols |
|------|---------|
| `` | ToUpper |
| `src/OPC-UA-Client-Go/config.go` | c, doc, id, connectionFromDoc, ok |
| `src/OPC-UA-Client-Go/main.go` | cur, order, seen, subs, conn, ... |
| `src/OPC-UA-Client-Go/robustness_test.go` | TestZeroTimeoutGetsDefault, v, t, c, c |
| `src/OPC-UA-Client-Go/secevents.go` | seedIdentity, peerAddr, stored, identified, methods, ... |
| `src/dnp3-go/internal/clientapp/config.go` | key, ctx, conns, db, instanceNumber, ... |
| `src/dnp3-go/internal/clientapp/model.go` | Group, Class0ScanInterval, insertedAddresses, IPAddresses, Parity, ... |
| `src/dnp3-go/internal/dnp3sec/dnp3sec.go` | doc, StoredIdentity |
| `src/dnp3-go/internal/dnp3sec/server.go` | rep, tag, s, k, at, ... |
| `src/dnp3-go/internal/serverapp/autocreate.go` | err, rtd, twinID, ctx, err, ... |
| `src/dnp3-go/internal/serverapp/commands.go` | tag, valueString, ctx, cancel, err, ... |
| `src/dnp3-go/internal/serverapp/config.go` | doc, doc, err, docs, loadConnections, ... |
| `src/dnp3-go/internal/serverapp/convert.go` | doc, tagQuality |
| `src/dnp3-go/internal/serverapp/model.go` | d, DestinationFromDoc |
| `src/go-common/jscommands/jscommands.go` | doc, FieldsFromDoc |
| `src/go-common/jscommands/jscommands_test.go` | t, f, TestFieldsFromEmptyDoc |
| `src/go-common/jsmodel/jsmodel.go` | id, InstanceFromDoc, doc, ok, inst |
| `src/go-common/jsmongo/bsonget.go` | key, v, doc, doc, doc, ... |
| `src/go-common/jsmongo/bsonget_test.go` | doc, want, t, in, TestGetBoolAcceptsNumbers, ... |
| `src/go-common/jsmongo/jsmongo.go` | cur, filter, docs, opts, FindAll, ... |
| `src/go-common/jssecevents/detect.go` | Max, mu, swept, value, Window, ... |
| `src/go-common/jssecevents/helpers.go` | ctx, cmdKey, cancel, SupervisedState, at, ... |
| `src/iec60870-5/internal/iecsec/server.go` | pointKey, peer, stored, ip, rep, ... |
| `src/iec61850/iec61850_client/config.go` | doc, id, ok, st, c, ... |
| `src/iec61850/iec61850_client/main.go` | doc, collRTD, conn, preloadEntries, err, ... |
| `src/iec61850/iec61850_client/mongo_commands.go` | conn, ok, c, useSBO, objAddr, ... |
| `src/iec61850/iec61850_server/config.go` | id, c, st, key, v, ... |
| `src/iec61850/iec61850_server/points.go` | t, pointFromDoc, doc, p |
| `src/iec61850/iec61850_server/secevents.go` | closure@109, ip, k, nodeName, s, ... |
| `src/modbus-go/internal/clientapp/secevents.go` | k, seedIdentity, stored |
| `src/modbus-go/internal/serverapp/secevents.go` | addrs, newServerSec, ip, k, cfg, ... |
| `src/modbus-go/internal/sunspecapp/autotag.go` | ExistingTag, CommandOfSupervised, err, ID, Existing, ... |

## Connected Communities

- **OPC-UA-Client-Go +49 dirs** (37 cross-edges)
- **cs_data_processor-go +25 dirs** (25 cross-edges)
- **cs_data_processor-go +24 dirs** (19 cross-edges)
- **OPC-UA-Client-Go +22 dirs** (14 cross-edges)
- **OPC-UA-Client-Go +23 dirs** (9 cross-edges)
- **iec61850/iec61850_client +27 dirs** (9 cross-edges)
- **iec61850/iec61850_client +4 dirs** (4 cross-edges)
- **internal/srvapp +29 dirs** (3 cross-edges)
- **OPC-UA-Client-Go +12 dirs** (3 cross-edges)
- **internal/sunspecapp +6 dirs** (2 cross-edges)
- **iec61850/iec61850_client · TestParseFCOrST** (2 cross-edges)
- **internal/serverapp +10 dirs** (2 cross-edges)
- **internal/sunspecapp +3 dirs** (2 cross-edges)
- **go-common/jssecevents** (1 cross-edges)
- **internal/serverapp +6 dirs** (1 cross-edges)
- **dscsystems/go-iec61850 +1 dirs** (1 cross-edges)
- **internal/clientapp +7 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-363")
explore(operation:"context", task:"understand internal/serverapp +14 dirs", format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
