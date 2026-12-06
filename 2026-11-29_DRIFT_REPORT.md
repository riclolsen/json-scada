# Drift Report: `src/` design docs vs. code (2026-11-29)

Scope: the 105 tracked Markdown docs under `src/` (READMEs, AGENTS.md, design and
protocol notes), compared with the tracked source of the component each doc
describes. Method: a scripted extraction of every concrete claim (paths,
identifiers, env vars, CLI flags, JSON keys) checked against the component's
source and its pinned Go dependencies, then manual verification of each candidate
and of the behavioural claims in each doc. Only divergences are listed.

## src/alarm_beep/README.md, src/alarm_beep/AGENTS.md

- Hardcoded install path: the docs say the sound is played by `platform-windows\sounder.exe`, but `alarm_beep.js` calls the absolute path `c:\json-scada\platform-windows\sounder.exe`. On a Windows install outside `C:\json-scada` no sound is played and no error is reported (`execFile` errors are not handled).
- `platform-windows/sounder.exe` is not tracked in the repository. The docs present it as part of the tree, but it only appears in installed builds.
- Undocumented behaviour: `alarm_beep.js` calls `Beep(2)` unconditionally at startup (a test beep using the third WAV on Windows) before any alarm state is read.

## src/backup-mongo/README.md, src/backup-mongo/AGENTS.md

- The README says "The tool accepts no other arguments", but `backup-mongo.js` accepts up to two positional arguments (`args.length > 2` prints usage). A second argument is silently ignored instead of being rejected.
- Output file names are built from the configured collection names (`UsersCollectionName`, `RealtimeDataCollectionName`, `ProtocolConnectionsCollectionName`), not the fixed `users_insert.js` / `realtimeData_insert.js` / `protocolConnections_insert.js` listed in the README table. They only match when the collection names keep their defaults.
- `realtimeData_update.js` writes every listed field even when the source point lacks it (`hiLimit:undefined`, ...). Restoring the script sets those fields to `null` on the target point instead of "setting only operator-editable fields" that were actually present.

## src/calculations/README.md, src/calculations/AGENTS.md

No drift detected. The compiled `formulas` table matches all 77 README codes (parcel-count rules and the general/site-specific split), the MCP `calculations.ts` catalog mirrors it, and the CLI arguments, env vars, 30 s reload and `processInstances` raise-only rule are implemented as documented.

## src/updateUser/README.md, src/updateUser/AGENTS.md

No drift detected.

## src/grafana_alert2event/README.md, src/grafana_alert2event/AGENTS.md

No drift detected.

## src/config_server_for_excel/README.md, src/config_server_for_excel/AGENTS.md

No drift detected.

## src/carbone-reports/README.md, src/carbone-reports/AGENTS.md

No drift detected.

## src/telegraf-listener/README.md, src/telegraf-listener/AGENTS.md

No drift detected.

## src/oshmi2json/README.md, src/oshmi2json/AGENTS.md

No drift detected.

## src/oshmi_sync/README.md, src/oshmi_sync/AGENTS.md

No drift detected.

## src/jscli/README.md, src/jscli/AGENTS.md

No drift detected.

## src/go-common/README.md

- Stale code references: every `file:line` in the "What the active flag gates" table points to an unrelated line (`dnp3-go/internal/clientapp/commands.go:103` is blank, `engine.go:123` is security setup, `iec60870-5/internal/cliapp/engine.go:386` is a closing `}()`, `cmd/iec104client/main.go:226` is a `}`, `OPC-UA-Client-Go/mongo_commands.go:97` is a comment, `iec61850_client/mongo_commands.go:96` is a decode log, `connection.go:51` is blank, `connection.go:179` is `tick.Stop()`). The gating claims can no longer be checked from the cited sources.
- The README relies on a design plan that is not in the repository ("see §5.13 of the plan", "unaffected until Phase 5"). No tracked plan document backs these references.
- The README introduces "Three places where that matters" but lists only two (statistics, and `sourceDataUpdate`/tag documents).
- Toolchain mismatch: the README and every module's `go.mod` declare Go 1.26, but `src/go.work` declares `go 1.27`. So `./go-check.sh` (which runs inside the workspace) needs a Go 1.27 toolchain.
- `jsdriver` is listed as "Planned, not yet implemented" and is still absent. This is a documented gap, not drift, but it is the only package in the table without code.

## src/inkscape-extension/AGENTS.md

- Undocumented dependency: `scada.py` builds its dialogs with `tkinter` (`import tkinter as tk`) in addition to `inkex`. The AGENTS.md lists only the Inkscape extension API, so an Inkscape Python without Tk fails at import.

## src/log-io/README.md, src/log-io/server/README.md, src/log-io/inputs/file/README.md

- `inputs/file/package.json` declares `"bin": {"log.io-file-input": "./bin/log.io-file-input"}`, but `inputs/file/bin/` is excluded by the `bin/` rule in `src/log-io/.gitignore` and the launcher is not tracked. Installing the file input from this tree gives no `log.io-file-input` command, as the README requires. `server/bin/log.io-server` is tracked, so only the file input is affected.
- All three READMEs still give only the upstream npm-registry install (`npm install -g log.io`, `npm install -g log.io-file-input`). They don't describe this vendored copy (built from `server/` and `ui/`), so the documented route installs upstream packages, not the code in the repository.
- The minimum Node.js version disagrees: the badges say `>= 18` (root README) and `>= 12` (server and file-input READMEs), while the root README requires Node.js 22.22.2+/24.15.0+/26+ to build the UI.

## src/svg-display-editor/README.md

- Wrong viewer URL: the README says to open displays at `http://127.0.0.1:8080/display?SVGFILE=filename.svg`. The AdminUI router has no `/display` route; the viewer is `/display-viewer` (`src/AdminUI/src/router/index.js`), which reads `SVGFILE` in `DisplayViewerPage.vue`.
- `screen_list.js` is described as the required step ("Add the file to display lists in ... `svg\screen_list.js`"). The code now treats it as optional: `src/AdminUI/src/lib/screenList.js` falls back to listing every `.svg` when the file is absent (also stated in `svg/AGENTS.md`), and no `svg/screen_list.js` is tracked.
- The web-based editor is described only in passing, and its source is not linked. The "Source Code" section links only the external Inkscape editor repository, while the in-tree web editor is the `src/svgedit` git submodule (`riclolsen/svgedit`).

## src/camera-onvif/README.md, src/camera-onvif/AGENTS.md

No drift detected.

## src/cs_data_processor-go/README.md, src/cs_data_processor-go/AGENTS.md

- The README leaves out three logic modules that the code and the AGENTS.md both have: `alarmlist.go` (writes the `alarmsData` alarm list through an ordered `alarmWriter`), `retention.go` (daily deletion of `soeData`/`alarmsData`/`secEvents` and the `hist` expiry from `systemSettings`, index creation, one-time capped-`soeData` conversion) and `limits.go` (`alarmRange` -3..3 levels with escalation). The opening summary ("writes the results to realtime data, the SOE log and the historians"), the "Behaviour parity" list and the "Files" table therefore understate what the process writes and deletes.
- The README "Files" table also omits `appdefs.go`, `log.go` and `mongo.go`, and describes `writers.go` as batching "realtimeData, historian/SQL files and SOE". It also batches `alarmsData` (as the AGENTS.md says).

## src/cs_data_processor/README.md, src/cs_data_processor/AGENTS.md

- The README doesn't mention the alarm list (`alarmlist.js`, `alarmsData` writes) or data retention (`retention.js`, which daily deletes `soeData`, acknowledged inactive `alarmsData` and `secEvents`, changes the `hist` expiry, and converts a capped `soeData` by rename/copy/drop). The AGENTS.md documents both. A README reader isn't told that this process deletes historical data or rewrites `soeData`.

## src/cs_custom_processor/README.md, src/cs_custom_processor/AGENTS.md

- Architectural divergence: the AGENTS.md says "The framework subscribes to MongoDB Change Streams and dispatches events to user modules". `cs_custom_processor.ts` opens no change stream. It only builds the `ConnectionManager` and calls `CustomProcessor(mgr)`, and `customized_module.ts` opens its own `.watch(...)` and `setInterval` cycle. No dispatch layer exists.
- The AGENTS.md says "Config: INI file via Supervisor". The process reads `json-scada.json` (or `JS_CONFIG_FILE`) and the `JS_CSCUSTOMPROC_` prefix from `package.json` `config.envPrefix`. The Supervisor INI (`platform-*/cs_custom_processor.ini`) only launches it.
- The README's `npm run clean` is `rm -rf dist`, which does not work in a Windows `cmd` shell, although Windows is a supported platform for this process.

## src/custom-developments/README.md, src/custom-developments/AGENTS.md

- Example 1 says the bar graph "uses the scadaOpcApi.readRealTimeData() API". No `readRealTimeData` exists. The exported function (and the one listed earlier in the same README) is `getRealTimeData`.
- The AGENTS.md rule "Data goes only through `src/lib/scadaOpcApi.ts`" is broken by `transformer_with_command/src/hooks/useWebSocket.ts`. It opens a hardcoded `new WebSocket('ws://localhost:8080')`. It isn't imported anywhere (dead code), but it sits in the template that copies are made from.
- The README documents the data functions but not the exported enums an app needs to interpret results (`OpcStatusCodes`, `OpcAcknowledge`, `OpcValueTypes`, `TimestampsToReturn`, ...). It refers to `OpcStatusCodes.Good`/`Bad` and the `OpcAcknowledge` bit mask without listing their values.

## src/custom-developments/basic_bargraph/README.md, advanced_dashboard/README.md, transformer_with_command/README.md

- All three are the unmodified Astro "basics" starter README. Their "Project Structure" (`src/components/Card.astro`, `src/layouts/Layout.astro`, `src/pages/index.astro` only) doesn't match the templates, which use React `.tsx` components, `src/lib/scadaOpcApi.ts`, `src/hooks/`, shadcn `ui/` components and no `Card.astro`. They don't describe what each template does.
- `npm run dev` is documented as serving at `localhost:4321`, but `astro.config.mjs` sets `base: /custom-developments/<folder>`, and the API calls need the same-origin `/Invoke/` session cookie from `server_realtime_auth`. The dev server alone can't serve working data, and the READMEs don't say so.
- The READMEs say "`npm run build` — Build your production site to `./dist/`", but the template build runs `astro check` before `astro build` (AGENTS.md Verification). A type error fails the build, which the READMEs don't mention.

## src/demo_simul/README.md, src/demo_simul/AGENTS.md

No drift detected.

## src/mongofw/README.md, src/mongofw/AGENTS.md

- The README's "Configuration" table lists 7 of the 16 runtime constants in `app-defs.js`. It omits the ones that set the documented rate limiting and backfill speed: `PACKETS_INTERVAL` (1 ms), `INTERVAL_AFTER_EMPTY_QUEUE` (250 ms), `MAX_SEQUENCE_OF_UDPMSGS` (50), `INTERVAL_AFTER_UDPMSGS_SEQ` (100 ms), `PACKET_SIZE_BREAK_SEQ` (6000) and `BACKFILL_DOCS_PER_SEC` (500).

## src/mongowr/README.md, src/mongowr/AGENTS.md

- The required MongoDB permissions in the "Run" section omit `replicationUdpReceipts`. `customized_module.js` reads, writes and creates a TTL index on it before applying any payload. The "UDP authentication" section notes the need, but the permission list a deployer follows doesn't, so a least-privilege account built from it fails at startup.

## src/mqtt-sparkplug/README.md, src/mqtt-sparkplug/AGENTS.md

No drift detected. (`allowTLSv1x` in the AGENTS.md is shorthand for the `allowTLSv10`..`allowTLSv13` connection fields, which `index.js` reads.)

## src/n8n-client/README.md, src/n8n-client/AGENTS.md

No drift detected.

## src/process_pg_sql/README.md, src/process_pg_sql/AGENTS.md

No drift detected.

## src/plc4j-client/README.md, src/plc4j-client/AGENTS.md

- The AGENTS.md "Structure" list leaves out `SourceDataUpdater.java` (it builds the `sourceDataUpdate` writes, which the Work Guidance says must keep their established shape), `TopicParser.java` (named only in a guidance bullet), `ProtocolConnection.java`, `ConfigData.java`, `ExtractedValue.java` and `Log.java`.

## src/node-red-driver/README.md, src/node-red-driver/PROTOCOL.md

No drift detected.

## src/OPC-DA-Client/README.md, src/OPC-DA-Client/AGENTS.md

- The AGENTS.md claims "Handles reconnection with exponential backoff", but none exists. `Program.cs` retries with fixed sleeps (1 s, 15 s, 250 ms) and rotates through `endpointURLs` by `cntConnectRetries % endpointURLs.Length`. The delay never grows.
- The AGENTS.md says "Config: INI file via Supervisor", but the driver targets `net8.0-windows` (Windows-only, per the same file). It runs as a Windows service, not under Supervisor.

## src/OPC-DA-Server/README.md, src/OPC-DA-Server/AGENTS.md

- Wrong dependency: the AGENTS.md says the server depends on "Technosoftware.DaAeHdaClient COM libraries (in `packages/`)". `ServerPlugin/packages.config` and `ServerPlugin.csproj` reference only the MongoDB driver stack (`MongoDB.Driver`, `MongoDB.Bson`, `DnsClient`, `SharpCompress`, ...). The server is built on the Technosoftware Classic Server (`OpcNetDaAeServer`), not on the DA/AE/HDA client.
- The README's build step 2 compiles `..\ClassicServerSolutions\src\Technosoftware\Server\ClassicServer\OpcNetDaAeServer.vcxproj` and calls it "from `src\ClassicServerSolutions`". No such directory is tracked and it isn't a git submodule (the only submodule is `src/svgedit`), so the documented build can't run from a clone. Elsewhere the README says the executable comes "From the ClassicServerSolutions distribution". The two statements disagree on where it comes from.

## src/opcdaaehda-client-solution-net/README.md, CONTRIBUTING.md

- The README says the library targets .NET 8.0, 7.0 and 6.0, plus .NET 4.8 for backward compatibility. All three projects in this copy (`Technosoftware.DaAeHdaClient`, `.Com`, `OpcRcw`) build only `net6.0-windows;net8.0-windows`, with no .NET 7.0 or .NET Framework 4.8 target.
- `CONTRIBUTING.md` describes the upstream Technosoftware fork/PR and CLA workflow. For this vendored copy inside JSON-SCADA, that process doesn't apply.

## src/OPC-UA-Server/README.md, src/OPC-UA-Server/AGENTS.md

- The README's security-event table matches `secevents.js` `KINDS` on every kind and severity, but omits `meta.events_dropped` (`['meta', 'warning']`). That event reports queue-overflow losses and is emitted by `SecEventWriter.flushOnce`, and the AGENTS.md requires both docs to stay in step with `KINDS`. (The `peer.*` and `tls.cert_changed` kinds are covered in the README prose.)

## src/OPC-UA-Client-Go/README.md, src/OPC-UA-Client-Go/AGENTS.md, src/OPC-UA-Client-Go/DEVIATIONS.md

- Stale deployment model: the README (run table and line 794) and the AGENTS.md (Platform integration) describe this binary as an alternative to a .NET client, enabled through `opcua_goclient.ini`, a `JSON_SCADA_opcuagoclient` WinSW service, or `processExecutableVariant: "opcuago"`. None of these exist:
  - there is no `opcua_goclient.ini` in `platform-ubuntu`/`platform-rhel`; `opcua_client.ini` (`[program:opcuaclient]`) already runs `bin/opcua-client`;
  - there is no `JSON_SCADA_opcuagoclient` template; `platform-windows/service-templates/JSON_SCADA_opcuaclient.xml` runs `opcua-client.exe`;
  - the process manager's `OPC-UA` catalog entry (`server_realtime_auth/app/services/process-manager/driver-catalog.js`) has no `variants`, and `resolveEntry` notes that a stored `processExecutableVariant` "is ignored". So `"opcuago"` has no effect, contrary to the README's config table (line 190).
- The AGENTS.md calls the driver a drop-in replacement for `src/OPC-UA-Client`, which no longer exists in the repository. The Go client is the only OPC-UA client. The leftover comment in `platform-ubuntu/opcua_client.ini` ("Enable EITHER opcua_client OR opcua_goclient") reflects the same outdated model.
- The README says `platform-windows/create_client_cert.ps1` "creates a suitable pair", but that script isn't tracked.
- The troubleshooting table lists `BadServerTooBusy`. That status code doesn't exist in the pinned `riclolsen/opcua` fork (or in the OPC UA status-code set), so the driver can never report it. A server out of sessions returns `BadTooManySessions`.

## src/server_realtime_auth/README.md, src/server_realtime_auth/AGENTS.md

No drift detected in the checked contracts: all documented `auth/*` routes, the request limits (`MaxHistoryNodes` 1000, `MaxHistorySamples` 200000, `MaxWriteNodes` 100, `MaxFilteredReadRows`, the 500000-row GraphQL budget), the stale-rights windows (`MAX_STALE_FRESH_MS`, `MAX_STALE_MS`), the env vars and the `/GetFile` passive MIME allowlist. The AGENTS.md "Config: INI file via Supervisor" wording is covered under Cross-cutting.

## src/AdminUI/README.md, src/AdminUI/AGENTS.md, src/AdminUI/src/pages/README.md, src/plugins/README.md, src/styles/README.md

- Architectural divergence in routing: `src/pages/README.md` says components in `src/pages/` become routes automatically (unplugin-vue-router), and the README "Layout" calls `src/pages/` the "route-level pages". `src/pages/` holds no components (only its README). All 19 route pages are `src/components/*Page.vue`, wired by hand in `src/router/index.js`. The file-based router plugin (`VueRouter()` from `vue-router/vite` in `vite.config.mjs`) is still loaded but has nothing to route.
- The README tells developers to proxy "`/Invoke` and the WebSocket endpoint to `server_realtime_auth`". `server_realtime_auth` has no WebSocket data endpoint (its AGENTS.md: "there is no WebSocket data stream ... websocket upgrades exist only for the proxied editors"), and the viewers poll `/Invoke/`. No such endpoint exists to proxy.
- `src/plugins/README.md` and `src/styles/README.md` are generic scaffold text. They don't say what `plugins/index.js`/`vuetify.js` register or that `styles/settings.scss` holds the Vuetify SASS settings.

## src/mcp-json-scada-db/README.md, src/mcp-json-scada-db/AGENTS.md

No drift detected in the server contracts. All 82 registered tools are named in the README, every documented `JS_MCPJSDB_*` variable is read, and the SDK v2 packages, `zod` >= 4.2 and the Node.js 20.19 engine match `package.json`.

## src/mcp-json-scada-db/.skills/schema.md

- Stale copy of `docs/schema.md` (605 vs 795 lines, 216 differing lines). It lacks the sections for `_hist_`, `_users_`, `_roles_`, `_userActions_` and `_revokedTokens_`, "Communication status tags", "Tag names" and "MongoDB _hist_ versus PostgreSQL _hist_". The AGENTS.md calls `.skills/` reference material for AI tools, so an assistant using it gets an incomplete schema with no communication-status-tag or tag-name rules.

## src/mcp-json-scada-db/.skills/SKILL-mcp.md

- This is the generic `mcp-builder` skill (Python FastMCP and TypeScript SDK guidance, `github_*` example tools), not a description of this server. Its front matter points to `LICENSE.txt`, which isn't in `.skills/`. Its TypeScript advice (`outputSchema`, `structuredContent`) isn't followed by any tool in `src/`, so it doesn't describe the code it sits beside.

## src/cim-ems/README.md, src/cim-ems/AGENTS.md

No drift detected. The file list, packaging (`install.sh`/`install.bat`), supervisor programs (`platform-*/cim_ems.ini`, `cim_ems_demo_field.ini`) and Windows service templates (`JSON_SCADA_cim_ems*.xml`) exist as documented.

## src/cim-ems/CIM_EMS_PLAN.md

- The plan says it is the source of truth only "until the component has its own README and AGENTS.md", and should be deleted once its content has moved there. Both exist now, but the plan is still tracked, with a phase-progress header dated 2026-11-07.
- Its connection-document design no longer matches the driver. `runLoadFlow`, `snapshotMaxAgeSeconds`, `estimatorParameters.maxIterations`, `estimatorParameters.badDataChiSquareConfidence` and `commandsEnabled` aren't read by `cim_ems/`. The code reads `badDataThreshold`, `switchHoldSeconds`, `contingencyIntervalSeconds`, `contingencyMinGapSeconds`, `contingencyMinKv`, `contingencyPublishLimit`, `contingencyThreads` and `contingencies`, which the plan doesn't define.
- The plan's binding and run documents use fields the code never writes or reads (`approvedBy`, `proposedFrom` as camelCase, `equipmentMrid`, `terminalMrid`, `unitCheck`, `maxAgeSeconds`, `reportArtifactId`, `resultArtifactId`, `summary.objective`). Its `SYS` points `OBSERV`/`JOBJ`/`AGE`/`BADDATA` differ from the published set (`STATUS`, `CONVERGED`, `ITER`, `DURATION`, `UNCERTAIN` per the AGENTS.md).
- Planned artifacts that don't exist: `bin/cim-ems.sh` / `bin\cim-ems.bat` wrappers (services run `python -m cim_ems` directly), `tools/compare_engines.py`, and a supervisor file named `cim-ems.ini` (the real one is `cim_ems.ini`).
- The root `AGENTS.md` says `*_PLAN.md` files are gitignored, but no `.gitignore` rule matches them (`git check-ignore` matches nothing for `CIM_EMS_PLAN.md` or any `*_PLAN.md`). That is how this plan got committed.

## src/dnp3-go/AGENTS.md, src/dnp3-go/README.md, src/dnp3-go/cmd/dnp3client/README.md, src/dnp3-go/cmd/dnp3server/README.md

- Stale rationale for binary names: the AGENTS.md says `dnp3-client`/`dnp3-server` must not collide with `Dnp3ClientCpp.exe` / `Dnp3Server.exe` "so both implementations can live in `bin/` during migration". The C++ drivers were removed in commit `e0227836` (2026-10-02), and `src/dnp3` no longer exists, so no migration is in progress and the rule rests on a reason that no longer applies.
- Library identifiers the docs cite (`ClockConfig`, `MaxControlsPerRequest`, security event kinds such as `link.foreign_dest`, `access.unknown_point`, `cmd.local_mode`) exist in the pinned go-dnp3 v0.9.0. `TestReadmeDocumentsEveryConfigKey`, `TestStandbyDoesNotInvalidate` and `TestClassScansSurviveReconnection` exist and pass. No other drift.

## src/modbus-go/AGENTS.md, src/modbus-go/README.md, src/modbus-go/cmd/modbusclient/README.md, src/modbus-go/cmd/modbusserver/README.md, src/modbus-go/cmd/sunspecclient/README.md

No drift detected. The package list matches the tree, the forks (`riclolsen/go-modbus` v1.24.1 and `go-sunspec`) are pinned through `replace` as documented, and the identifiers I couldn't find in this module (`UserApplicationName`, `VendorUrl`, `proto.bad_pdu`, `dos.write_stall`, `acc32`, `bitfield32`) come from those libraries. The test suite passes.

## src/iec60870-5/README.md, src/iec60870-5/cmd/iec101client/README.md, iec101server/README.md, iec103client/README.md, iec104client/README.md, iec104server/README.md

- Incomplete model: `cmd/iec104client/README.md:97` and `cmd/iec104server/README.md:101` document `_**peerCertFilePath**_` [String]. The connection model (`internal/model/model.go`) has no such field; it reads only `peerCertFilesPaths` ([]string). A connection configured as the README says has its peer certificate silently ignored.
- Undocumented logic: `timeoutMessage` is read by the IEC 101 drivers (`cs101util.go:152`, mapped to `TimeoutSendLinkMsg`) but isn't in any README. `timeoutCharacter` is decoded into the model and never used (`cs101util.go:150`: "no direct equivalent"). Neither README says that this setting has no effect.
- The security event kinds the README lists (`access.unknown_ca`, `seq.fcb_repeat`, `tls.no_client_cert`, ...) come from the pinned `riclolsen/go-iecp5` v0.5.0. The tests pass.

## src/iec61850/iec61850_client/README.md, src/iec61850/iec61850_client/AGENTS.md

- Undocumented configuration: `config.go` reads these connection keys, but the README never names them:
  - the TLS files `localCertFilePath`, `privateKeyFilePath` and `rootCertFilePath`, and `cipherList`. The "TLS notes" mention only `chainValidation`, `allowOnlySpecificCertificates` and `peerCertFilesPaths`;
  - `allowTLSv10`..`allowTLSv13`;
  - `password`;
  - `useBrcb` / `useUrcb` (both default true; they decide which report control blocks `discovery.go` uses);
  - `lastReportIds` (a binary map persisted per connection).

## src/iec61850/iec61850_server/README.md, src/iec61850/iec61850_server/AGENTS.md

- The README's TLS row names `allowTLSv1x`, which isn't a real key. The code reads `allowTLSv10`, `allowTLSv11`, `allowTLSv12` and `allowTLSv13` separately.
- `username` is read into the connection config (`config.go:133`) but never used, and the README doesn't document it.

## src/iccp/AGENTS.md, src/iccp/iccp-client/README.md, src/iccp/iccp-server/README.md

- Undocumented configuration: the `json-scada.json` keys `iccpMaxTPDUSizeParam` (client and server) and `iccpGetNameListMaxPerResponse`, `iccpGetNameListMaxBytes`, `iccpDatasetChunkSize` and `iccpMaxNVLAttrsItems` (server) are read and passed to the library (`iccp-client/main.go:99`, `iccp-server/main.go:130-134`). Neither README nor the AGENTS.md mentions them.
- `peerCertFilePath` is decoded on both connection structs (`config.go:89` / `:92`) but never used. The READMEs don't document it, so a peer pinning setting looks supported in the schema but does nothing.
- Committed build output: `iccp-client.exe`, `iccp-client-linux-amd64`/`-arm64`, `iccp-server.exe` and `iccp-server-linux-amd64`/`-arm64` are tracked in git (last updated in `f19e8699`, 2026-11-22). The AGENTS.md says only "`GOWORK=off go build`" and never says that prebuilt binaries are committed, or why (the closed-source `tase2` library). The component `.gitignore` lists `iccp-client.exe`, so the tracked file contradicts it.
- I couldn't verify `tase2`-dependent claims: `src/iccp/tase2/` (the `replace` target) isn't checked out and `riclolsen/tase2` v0.5.3 isn't in the module cache. The AGENTS.md doesn't say how to get it, so the drivers can't be built from this repository.

## src/AGENTS.md

- Missing component: `src/go-common` (the shared Go library every Go driver imports through `replace` directives, with its own README) appears nowhere in the Child DOX Index or the component tables. It is the only tracked `src/` directory the doc never mentions.
- Stale description: line 60 calls OPC-UA-Client-Go a "drop-in alternative, no .NET runtime". It is the only OPC UA client; the .NET client it replaced is gone (see the OPC-UA-Client-Go section).
- `iec60870-5` is listed only in a table row (line 77) with no AGENTS.md link, and the component has no AGENTS.md. The root `AGENTS.md` lists its five `cmd/*` folders as bracketed pseudo-links with no target, unlike every other entry. A contract for the IEC 60870-5 drivers (shared `internal/` packages, go-iecp5 pin, security events) is missing, while every other Go driver family has one.

## docs/AGENTS.md

- The Local Contracts do not list the non-Markdown assets that live in `docs/`: `JSON-SCADA_ARCHITECTURE.drawio/.png`, `JSON-SCADA_Connections.drawio/.png`, `JSON-SCADA_Arquitecture.txt`, and the `screenshots/` folder (about 24 PNG files, five of them with unnamed `Screenshot 2026-08-04 ...` file names).
- `docs/check-links.mjs` is a tracked tool in this folder; the doc only covers it through the root AGENTS.md.

## docs/build_windows.md

- Lists CMake, vcpkg and Python as prerequisites, but nothing in the Windows build (`platform-windows/`) calls them. The drivers are Go and Node.js, and the .NET parts use the SDK.
- The `mkdir` list of runtime folders does not include `dbx-runtime`, which the installer creates.
- Does not mention the ClassicServerSolutions components (OPC DA) that the installer ships.
- Go version is not stated; the installers and `src/go.work` use Go 1.27.
- Does not mention the .NET SDK 10.0 that the installer installs next to 8.0.

## docs/docker_image.md

- No drift detected.

## docs/install.md

- States "DotNet 8.0.x"; the installers install both .NET 8.0 and 10.0.
- States Go "1.26.x or later"; `src/go.work` and the installers use Go 1.27.1.
- The Windows free-port list omits 443 and 20000, which `platform-windows/release_notes.txt` lists among the required free TCP ports (6688, 6689, 27017, 5432, 80, 443, 8080, 3000, 3001, 9000, 20000).

## docs/DEVELOPER_GUIDE.md

- **Redundancy algorithm.** The guide teaches a wall-clock test (take over when `activeNodeKeepAliveTimeTag` is older than 30-60 s, 10 s loop) in all three languages. The shared Go library (`src/go-common/jsredundancy`) uses a different rule: every `TickPeriod` (5 s) it counts consecutive unchanged readings of the active node's keep-alive and takes over after more than `KeepAliveCountLimit` of them. It does not compare against the local clock, and the counter resets when the keep-alive advances. The guide does not describe this, so a driver written from it would behave differently from the existing ones.
- **Shared Go library.** `src/go-common` (`jsconfig`, `jslog`, `jsmongo`, `jsredundancy`, `jscommands`, `jstags`, `jsstats`, `jssecevents`, `jstls`, `jsrtdata`, `jsmodel`) is only referenced for `jsstats`. The guide shows hand-written code for config loading, redundancy, command change stream and tag creation that the library already implements.
- **MongoDB Go driver version.** The Go snippets import `go.mongodb.org/mongo-driver/mongo`, `.../bson` and `primitive.ObjectID` (v1). The Go drivers use `go.mongodb.org/mongo-driver/v2`.
- **Config file location.** The guide gives only the `../conf/json-scada.json` default. The code also honours the `JS_CONFIG_FILE` environment variable (`jsconfig.ConfigFileEnvVar`) and falls back to `c:/json-scada/conf/json-scada.json` on Windows (`jsconfig.WindowsFallbackPath`).
- **Command status fields.** The guide names `delivered`, `ack` and `ackTimeTag`. `jscommands.CancelDoc/AckDoc` also write `cancelReason` and `resultDescription`, and the guide does not mention the cancel path.
- **Auto-created tags.** The guide lists a handful of fields. `jstags.BaseDoc()` sets about 40 (`alarmDisabled`, `alerted`, `commandBlocked`, `hiLimit` family, `historianDeadBand`, `protocolDestinations`, `updatesCnt`, ...) and `jstags.KeyAllocator` assigns `_id` inside a per-connection range (`connNumber * Multiplier`). The `_id` allocation rule is not documented, and `_id` is mandatory in `realtimeData`.
- **Security events.** The guide does not mention `secEvents` or `jssecevents`, which the Go client and server drivers use.
- **.NET target.** States "currently .NET 8, `net8.0`"; the OPC DA client targets `net8.0-windows` and the installers also carry .NET 10.0.
- **Helper modules.** Says JSON SCADA "often uses `load-config.js` and `simple-logger.js`"; they exist in only two Node.js components (`src/OPC-UA-Server`, `src/alarm_beep` for `load-config.js`).

## docs/n8n-integration.md

- The air-gapped install step runs `npm install /path/to/json-scada/src/n8n-nodes-jsonscada`; that folder is not in the repository (the nodes live in the separate `json-scada/n8n-nodes-jsonscada` repository).
- States that `create_services.bat` installs `JSON_SCADA_n8nclient` as demand-start. The batch file delegates to `winsw-services.ps1`, which installs `service-templates/JSON_SCADA_n8nclient.xml` (`<startmode>Manual</startmode>`). The outcome matches, but the description of the mechanism is outdated.
- The "Windows (WinSW)" section does not mention that `start_protocols.bat` has the `n8nclient` start line commented out (`rem net start JSON_SCADA_n8nclient`).
- Environment variables of the driver (`JS_N8N_BIND_PORT` and others in `src/n8n-client/README.md`) are not mentioned; the doc only points to the README.

## docs/nodered-integration.md

- The Linux install block runs `npm install --prefix nodered-runtime node-red@4 ...`; the Ubuntu and RHEL install scripts run `npm install ... node-red node-red-contrib-jsonscada` without `@4` (the Windows `install_nodered.bat` does pin `node-red@4`).
- The doc says `platform-*/start_nodered_runtime.sh`; it exists in `platform-ubuntu` and `platform-rhel` but not in `platform-linux`.
- The Windows runtime folder `platform-windows\nodered-runtime` is created by `install_nodered.bat`, not tracked (correct), but the doc does not say that the editor is served under `/nodered/` (`httpAdminRoot`) with the API under `/nodered-api/` (`httpNodeRoot`), set by `conf-templates/node-red-settings.js` and proxied by `server_realtime_auth`.
- The default `JS_NODERED_CRED_SECRET` fallback in `node-red-settings.js` is the literal `CHANGE_ME_json_scada_nodered`; the doc does not warn that the secret is only random when the launcher script is used.

## docs/report_generators.md

- No drift detected.

## docs/schema.md

- **Undocumented collections.** The code creates and uses `replicationPointRevisions` and `replicationUdpReceipts` (`src/mongowr`) and `replicationSourcePoints` (`src/mongofw`); none appears in the collection list, in the validation/index table, or elsewhere in `schema.md`, and `b_create-db.js` does not create them.
- **`systemSettings` documents.** The doc says it is a "single document (`key: "global"`)". The code also reads and writes a second document with `key: "mcpServer"` (`src/mcp-json-scada-db/src/jsonscada/service-settings.ts`, `src/server_realtime_auth/app/services/mcp-settings.js`).
- **Index table.** `systemSettings` is not in the table of validation and indexes, although the doc lists it as a collection and `server_realtime_auth` uses it.
