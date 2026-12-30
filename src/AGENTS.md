# DOX: src — Source Code

## Purpose

All source code for the JSON-SCADA platform: protocol drivers, web UI, data processors, tools, and utilities. Each subdirectory is a self-contained component (Node.js, Go, .NET/C#, PHP, Python).

## Ownership

- **Root** owns the component catalog, language conventions, and build patterns
- Each child subdirectory owns its own implementation, dependencies, and AGENTS.md where one exists
- Submodules (git) are documented but their internals are owned upstream

## Local Contracts

- Node.js apps follow the pattern: `index.js` (main), `app-defs.js`, `load-config.js`, `simple-logger.js`, `redundancy.js`
- Node.js apps share `package.json` with `@json-scada/common` or similar local deps
- .NET Core projects follow the pattern: `Program.cs`, `TagsCreation.cs`, `MongoCommands.cs`, `MongoUpdate.cs`, `AsduReceiveHandler.cs`, `Redundancy.cs`
- Go projects follow: base package with `go.mod`/`go.sum`, single `main.go` or split by concern
- All components use `README.md` for documentation
- Node.js and scripted components default to `../../conf/json-scada.json` (override with `JS_CONFIG_FILE`); compiled drivers run from `bin/` and use `../conf/json-scada.json`
- PostgreSQL connections follow [one rule](../docs/postgresql_connection.md): a component's own connection string, else `PG*` variables over `postgresqlConnectionString` of `json-scada.json`, else defaults. Keep the `pg-config.js` copies identical and the Go and TypeScript versions equivalent; never log the URI. Config parsers must ignore unknown fields
- Build artifacts go to `../bin/` or `./bin/`
- Prefer `str_replace` over `write_file` for targeted edits in existing files
- Load `svg-scada` skill when editing SVG SCADA files
- Use `gravity_index` before recommending/integrating third-party services
- Connection-oriented drivers publish `protocolConnections.stats.isConnected` (Boolean) and keep `activeNodeKeepAliveTimeTag` advancing, including drivers without redundancy; contract in `docs/DEVELOPER_GUIDE.md` (`protocolConnections`, Redundancy Management) and `docs/schema.md` (Communication status tags). Each driver's AGENTS.md states what "connected" means for it. Connection documents are created with `stats: null`, and MongoDB rejects a dotted `$set` of `stats.*` on a null element (write error 28), so a driver writing those paths must replace the null with an empty document and retry

## Work Guidance

- Protocol drivers: maintain zero-downtime reconnection, TLS support, config via MongoDB
- `realtimeData` change streams with `fullDocument: 'updateLookup'`: MongoDB reads the document for every event that passes the stages placed before the lookup, which are only the `$match` conditions that do not reference `fullDocument`. Put those conditions (`operationType`, `updateDescription.updatedFields.sourceDataUpdate` exclusion, `documentKey._id`) in a first `$match` of their own, and the `fullDocument.*` conditions in a later one; never wrap both in one `$or` (that pins everything after the lookup). A `$project` that drops `documentKey` goes last. Consumers of processed values exclude updates carrying `sourceDataUpdate` (raw driver writes, about half of all updates). Check by running `db.realtimeData.explain().aggregate(pipeline)` in mongosh with the `$changeStream` stage (`fullDocument: 'updateLookup'`) first: the conditions must appear in a `$match` before `$_internalChangeStreamAddPostImage`
- Node.js apps: use the `redundancy.js` module for HA, `simple-logger.js` for logging
- .NET Core apps: target .NET 8.0+, use `MongoDB.Driver` for DB access
- Go apps: target Go 1.26+, use `go.mongodb.org/mongo-driver` for DB access
- Web UI (AdminUI): Vue.js SPA in `src/AdminUI`, build with Vite
- New components should follow the established pattern of the closest sibling

## Verification

- Node.js: `npm install` and `npm test` (if tests exist) in each component
- .NET: `dotnet build` and `dotnet test` in project directories
- Go: `go build ./...` and `go test ./...` in component directories
- AdminUI: `npm run build` for production build check

## Child DOX Index

- [AdminUI](AdminUI/AGENTS.md) — Vue.js web admin interface (SPA)
- [iccp](iccp/AGENTS.md) — ICCP TASE2 client/server protocol drivers (Go)
- [mcp-json-scada-db](mcp-json-scada-db/AGENTS.md) — MCP server for AI access to data, commands, configuration, operation, health/log diagnosis, displays, calculated and system tags, custom developments, CIM-EMS control, IEC 61131-3 soft-PLC projects, PostgreSQL historian views and data models and a proxy to Grafana's MCP server (TypeScript)
- [iec60870-5](iec60870-5/AGENTS.md) — IEC 60870-5-101/103/104 client and server drivers on go-iecp5 (Go)
- [dnp3-go](dnp3-go/AGENTS.md) — DNP3 client/server on go-dnp3 (Go, drop-in replacement; the C++ drivers are removed)
- [modbus-go](modbus-go/AGENTS.md) — SunSpec client and Modbus client/server on go-modbus (Go, drop-in replacement; the services run it)
- [bacnet-go](bacnet-go/AGENTS.md) — BACnet/IP client driver on go-bacnet (Go)
- [s7-go](s7-go/AGENTS.md) — Siemens S7 client driver on go-s7comm (Go)
- [ads-go](ads-go/AGENTS.md) — Beckhoff ADS (TwinCAT) client driver on go-ads (Go)
- [mqtt-go](mqtt-go/AGENTS.md) — MQTT driver without Sparkplug B: values with JSONPath and scripts, OPC UA PubSub, files, published tags, commands (Go)
- [sparkplugb-go](sparkplugb-go/AGENTS.md) — Sparkplug B driver on go-sparkplugb: primary host application, application or edge node (Go)
- [ftp-sftp-go](ftp-sftp-go/AGENTS.md) — FTP, FTPS and SFTP file transfer client (Go)
- [iec61131-go](iec61131-go/AGENTS.md) — IEC 61131-3 soft-PLC driver (ST/LD/FBD/SFC) on the nautilus engine, with its project CLI (Go)
- [mqtt-sparkplug](mqtt-sparkplug/AGENTS.md) — MQTT/Sparkplug-B pub/sub client, deprecated (Node.js)
- [uns-publisher](uns-publisher/AGENTS.md) — MQTT Unified Namespace publisher of the equipment models, polling PostgreSQL (Node.js)
- [server_realtime_auth](server_realtime_auth/AGENTS.md) — Realtime WebSocket data server with JWT auth (Node.js)
- [calculations](calculations/AGENTS.md) — Compiled cyclic calculations engine (Go)
- [mongowr](mongowr/AGENTS.md) — MongoDB writer for one-way UDP replication (Node.js)
- [mongofw](mongofw/AGENTS.md) — MongoDB forwarder/firewall for one-way air-gap replication (Node.js)
- [cs_custom_processor](cs_custom_processor/AGENTS.md) — Customizable change stream data processor (TypeScript)
- [cs_data_processor](cs_data_processor/AGENTS.md) — Change stream data processor (Node.js)
- [cs_data_processor-go](cs_data_processor-go/AGENTS.md) — Change stream data processor (Go, drop-in alternative)
- [alarm-analytics](alarm-analytics/AGENTS.md) — Alarm analytics service: chatter control in the drivers, alarm incidents and sensor health, with their simulator (Go)
- [benchmark](benchmark/AGENTS.md) — Automated realtime data path throughput/latency benchmark on MongoDB in Docker (Node.js; development tool)
- [process_pg_sql](process_pg_sql/AGENTS.md) — Loads the SQL files queued in `sql/` into PostgreSQL (Node.js; `process_pg_hist`/`process_pg_rtdata` services)
- [OPC-UA-Client-Go](OPC-UA-Client-Go/AGENTS.md) — OPC UA client driver (Go; the only OPC UA client, no .NET runtime)
- [OPC-UA-Server](OPC-UA-Server/AGENTS.md) — OPC UA server driver (Node.js)
- [OPC-DA-Client](OPC-DA-Client/AGENTS.md) — OPC DA client driver (.NET Core, Windows)
- [OPC-DA-Server](OPC-DA-Server/AGENTS.md) — OPC DA server plugin (.NET Framework, Windows)
- [iec61850/iec61850_client](iec61850/iec61850_client/AGENTS.md) — IEC 61850 MMS client driver (Go, drop-in alternative, no native library)
- [iec61850/iec61850_server](iec61850/iec61850_server/AGENTS.md) — IEC 61850 MMS server driver (Go, drop-in alternative, no native library)
- [telegraf-go](telegraf-go/AGENTS.md) — TELEGRAF driver: any Telegraf input or output plugin in managed processes, and external agents over HTTP (Go)
- [n8n-client](n8n-client/AGENTS.md) — n8n workflow-automation driver (Node.js)
- [plc4j-client](plc4j-client/AGENTS.md) — Multi-protocol PLC client on Apache PLC4X/PLC4J: Modbus, S7, ADS, OPC UA, KNXnet/IP, EtherNet/IP, AB-ETH, SLMP, UMAS (Java)
- [camera-onvif](camera-onvif/AGENTS.md) — ONVIF camera control and streaming (Node.js)
- [custom-developments](custom-developments/AGENTS.md) — Custom web apps served under /custom-developments and their Astro + React templates
- [cim-ems](cim-ems/AGENTS.md) — CIM/CGMES EMS driver: model exchange, load flow, state estimation, contingency analysis (Python)

### Protocol Drivers (no AGENTS.md, use parent doc)

| Component | Language | Purpose |
|---|---|---|
| node-red-driver | Node.js | Node-RED protocol driver |

### Core Services (no AGENTS.md, use parent doc)

*(All core services now have their own AGENTS.md — see index above)*

### Tools & Utilities

| Component | Language | Purpose |
|---|---|---|
| [oshmi2json](oshmi2json/AGENTS.md) | Node.js | OSHMI point list to JSON-SCADA import converter |
| [config_server_for_excel](config_server_for_excel/AGENTS.md) | Node.js | HTTP server feeding the Excel configuration workbook |
| [oshmi_sync](oshmi_sync/AGENTS.md) | PHP | OSHMI settings sync |
| [go-common](go-common/README.md) | Go | Shared library of the Go drivers (configuration, logging, MongoDB helpers, redundancy, statistics, security events); no AGENTS.md, its README is the contract |
| [inkscape-extension](inkscape-extension/AGENTS.md) | Python | Inkscape SVG SCADA editor extension |
| svg-display-editor | — | SVG display editor (docs) |
| svgedit | JS | Web-based SVG editor (submodule). Preserve Inkscape layer hierarchy, labels, active layer, locks and paint order on open and save. Duplicate-name suffixes belong only to the editor. Keep text alignment controls visible for single and multiple text selections. Synchronize SVG text-anchor and SCADA Get alignment in one undoable edit. Initialize Get from the rendered text alignment. Keep linked SVG clone creation beside Duplicate for single and multiple selections. Ctrl+Alt+Arrow moves selections by one tenth of an unsnapped step without changing grid preferences. Live preview passes a detached canvas copy to the same-origin AdminUI svg-preview frame without saving or changing selection. Allow interactive display scripts in the AdminUI preview sandbox while keeping operator commands disabled. The document and element source editors share search, replacement, line navigation and XML validation. Keep the editor chrome consistent with AdminUI and shape previews legible above canvas rulers. Keep selected tool icons transparent so color filters preserve their outlines. Route header Open and Save through the server commands. The server picker supports filename filtering, natural sorting, refresh and keyboard navigation. Keep local file actions in the File menu and omit the SVG-Edit homepage link. Ring gauges use #arc with a min,max,inner-radius prompt. Trend plots use tag-based open bindings with width in seconds, y as minimum and height as span. Widget presets use native SVG paths for equipment and alarm flags and formatted text for flow and link status. The SCADA inspector reads and writes XSAC in namespaced Inkscape labels, supports manual tags without server access and records widget and animation edits in undo history. Rebuild before running SVGEdit’s draw, Layers panel and SCADA tests |
| log-io | Node.js | Log streaming server, file input and UI. The file input needs Node.js 20.19.0 or newer to load Chokidar. The UI build and tests require Node.js 22.22.2+ on 22.x, 24.15.0+ on 24.x, or 26+ |
| [carbone-reports](carbone-reports/AGENTS.md) | Node.js | Carbone report generation example |
| [backup-mongo](backup-mongo/AGENTS.md) | Node.js | Configuration collection export to mongo shell scripts |
| `jscli` (`jscli/AGENTS.md`) | Python | Authenticated HTTPS client for the JSON-SCADA APIs and data exchange |
| [updateUser](updateUser/AGENTS.md) | Node.js | User creation and password reset utility |
| [alarm_beep](alarm_beep/AGENTS.md) | Node.js | Alarm audio notification |
| [demo_simul](demo_simul/AGENTS.md) | Node.js | Demo data simulator |
| [grafana_alert2event](grafana_alert2event/AGENTS.md) | Node.js | Grafana alert to SCADA event bridge |
| certificate-creator | Bash | TLS cert creation scripts |
| opcdaaehda-client-solution-net | C# .NET | OPC DA/AE/HDA client .NET Standard |

### Dependencies (no AGENTS.md, use parent doc)

| Component | Type | Purpose |
|---|---|---|
