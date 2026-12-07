---
name: gortex-src-tools-29-dirs
description: "Work in the src/tools +29 dirs area — 1623 symbols across 95 files (96% cohesion)"
---

# src/tools +29 dirs

1623 symbols | 95 files | 96% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `external-call::stdlib:express`
- `external-call::stdlib:picomatch`
- `src/OPC-UA-Server/historian.js`
- `src/cs_custom_processor/src/jsonscada/connection-manager.ts`
- `src/cs_custom_processor/src/jsonscada/types.ts`
- `src/cs_data_processor/limits.test.js`
- `src/custom-developments/advanced_dashboard/src/components/DataVisualization.tsx`
- `src/custom-developments/advanced_dashboard/src/components/HistoricalDataPlot.tsx`
- `src/custom-developments/advanced_dashboard/src/components/PointChips.tsx`
- `src/custom-developments/advanced_dashboard/src/components/PointStats.tsx`
- `src/custom-developments/advanced_dashboard/src/components/RealTimeArcGauge.tsx`
- `src/custom-developments/advanced_dashboard/src/components/RealTimeBarGraph.tsx`
- `src/custom-developments/advanced_dashboard/src/components/StationList.tsx`
- `src/custom-developments/advanced_dashboard/src/components/ui/chart-tooltip.tsx`
- `src/custom-developments/advanced_dashboard/src/components/ui/empty-state.tsx`
- `src/custom-developments/advanced_dashboard/src/components/ui/panel.tsx`
- `src/custom-developments/advanced_dashboard/src/components/ui/segmented.tsx`
- `src/custom-developments/advanced_dashboard/src/components/ui/status.tsx`
- `src/custom-developments/advanced_dashboard/src/hooks/useHistoricalData.ts`
- `src/custom-developments/advanced_dashboard/src/lib/scadaOpcApi.ts`
- `src/custom-developments/advanced_dashboard/src/lib/utils.ts`
- `src/custom-developments/advanced_dashboard/src/lib/viz.ts`
- `src/custom-developments/basic_bargraph/src/components/RealTimeBarGraph.tsx`
- `src/custom-developments/basic_bargraph/src/lib/scadaOpcApi.ts`
- `src/custom-developments/transformer_with_command/src/components/GraphCard.tsx`
- `src/custom-developments/transformer_with_command/src/components/RealTimeBarGraph.tsx`
- `src/custom-developments/transformer_with_command/src/components/TransformerCard.tsx`
- `src/custom-developments/transformer_with_command/src/components/TransformerDiagram.tsx`
- `src/custom-developments/transformer_with_command/src/hooks/useWebSocket.ts`
- `src/custom-developments/transformer_with_command/src/lib/scadaOpcApi.ts`
- `src/custom-developments/transformer_with_command/src/lib/viz.ts`
- `src/log-io/inputs/file/src/index.ts`
- `src/log-io/inputs/file/src/input.ts`
- `src/log-io/inputs/file/src/types.ts`
- `src/log-io/server/src/inputs.ts`
- `src/log-io/server/src/server.ts`
- `src/log-io/server/src/types.ts`
- `src/log-io/ui/src/components/app/initialize.ts`
- `src/log-io/ui/src/components/index.test.tsx`
- `src/log-io/ui/src/components/inputs/controls.tsx`
- `src/log-io/ui/src/components/inputs/index.tsx`
- `src/log-io/ui/src/components/inputs/util.ts`
- `src/log-io/ui/src/components/screens/index.tsx`
- `src/log-io/ui/src/middleware/socket.ts`
- `src/log-io/ui/src/middleware/url.ts`
- `src/log-io/ui/src/reducers/messages/index.ts`
- `src/log-io/ui/src/reducers/messages/types.ts`
- `src/log-io/ui/src/reducers/screens/types.ts`
- `src/log-io/ui/src/socket/index.ts`
- `src/mcp-json-scada-db/examples/export_alarmed.ts`
- `src/mcp-json-scada-db/examples/find_temp_points_direct.ts`
- `src/mcp-json-scada-db/src/driver-configuration-skills.ts`
- `src/mcp-json-scada-db/src/jsonscada/admin-api.ts`
- `src/mcp-json-scada-db/src/jsonscada/calculations.ts`
- `src/mcp-json-scada-db/src/jsonscada/cim-ems.ts`
- `src/mcp-json-scada-db/src/jsonscada/connection-manager.ts`
- `src/mcp-json-scada-db/src/jsonscada/custom-dev.ts`
- `src/mcp-json-scada-db/src/jsonscada/drivers.ts`
- `src/mcp-json-scada-db/src/jsonscada/json-path.ts`
- `src/mcp-json-scada-db/src/jsonscada/service-settings.ts`
- `src/mcp-json-scada-db/src/jsonscada/str-select.ts`
- `src/mcp-json-scada-db/src/jsonscada/system-tags.ts`
- `src/mcp-json-scada-db/src/mcp-server.ts`
- `src/mcp-json-scada-db/src/skill-catalog.ts`
- `src/mcp-json-scada-db/src/tools/alarms.ts`
- `src/mcp-json-scada-db/src/tools/calculations.ts`
- `src/mcp-json-scada-db/src/tools/cim-ems-admin.ts`
- `src/mcp-json-scada-db/src/tools/cim-ems.ts`
- `src/mcp-json-scada-db/src/tools/collections.ts`
- `src/mcp-json-scada-db/src/tools/commands.ts`
- `src/mcp-json-scada-db/src/tools/connections.ts`
- `src/mcp-json-scada-db/src/tools/custom-dev.ts`
- `src/mcp-json-scada-db/src/tools/displays.ts`
- `src/mcp-json-scada-db/src/tools/drivers.ts`
- `src/mcp-json-scada-db/src/tools/health.ts`
- `src/mcp-json-scada-db/src/tools/history.ts`
- `src/mcp-json-scada-db/src/tools/inspect.ts`
- `src/mcp-json-scada-db/src/tools/logs.ts`
- `src/mcp-json-scada-db/src/tools/operator.ts`
- `src/mcp-json-scada-db/src/tools/points.ts`
- `src/mcp-json-scada-db/src/tools/project.ts`
- `src/mcp-json-scada-db/src/tools/security-events.ts`
- `src/mcp-json-scada-db/src/tools/skills.ts`
- `src/mcp-json-scada-db/src/tools/status.ts`
- `src/mcp-json-scada-db/src/tools/system-tags.ts`
- `src/mcp-json-scada-db/src/tools/system.ts`
- `src/mcp-json-scada-db/src/tools/tags.ts`
- `src/mcp-json-scada-db/src/tools/users.ts`
- `src/mcp-json-scada-db/src/tools/util.ts`
- `src/n8n-client/test/self-test.js`
- `src/node-red-driver/src/commands-in.ts`
- `src/node-red-driver/src/publish.ts`
- `src/node-red-driver/src/ws-server.ts`
- `src/node-red-driver/test/conn-stats.test.ts`

## Key Files

| File | Symbols |
|------|---------|
| `` | timingSafeEqual, all, node:crypto, dirname, isArray, ... |
| `external-call::stdlib:express` | express |
| `external-call::stdlib:picomatch` | picomatch |
| `src/OPC-UA-Server/historian.js` | close |
| `src/cs_custom_processor/src/jsonscada/connection-manager.ts` | options, manageRedundancy, constructor, redundancy, db, ... |
| `src/cs_custom_processor/src/jsonscada/types.ts` | ISoeData |
| `src/cs_data_processor/limits.test.js` | all |
| `src/custom-developments/advanced_dashboard/src/components/DataVisualization.tsx` | clearPoints, feed, readStoredPoints, rangeId, DataVisualization, ... |
| `src/custom-developments/advanced_dashboard/src/components/HistoricalDataPlot.tsx` | Summary, HistoricalDataPlot, rows, SampleTable, HistoricalDataPlotProps |
| `src/custom-developments/advanced_dashboard/src/components/PointChips.tsx` | PointChips |
| `src/custom-developments/advanced_dashboard/src/components/PointStats.tsx` | delta, StatTileProps, StatTile, PointStatsProps, PointStats, ... |
| `src/custom-developments/advanced_dashboard/src/components/RealTimeArcGauge.tsx` | RealTimeArcGauge, RealTimeArcGaugeProps |
| `src/custom-developments/advanced_dashboard/src/components/RealTimeBarGraph.tsx` | RealTimeBarGraph, labelled, raw, scale, ValueLabel, ... |
| `src/custom-developments/advanced_dashboard/src/components/StationList.tsx` | points, toggleStation, setQuery, visibleStations, PointRowsProps, ... |
| `src/custom-developments/advanced_dashboard/src/components/ui/chart-tooltip.tsx` | ChartTooltip |
| `src/custom-developments/advanced_dashboard/src/components/ui/empty-state.tsx` | EmptyState |
| `src/custom-developments/advanced_dashboard/src/components/ui/panel.tsx` | PanelHeader, Panel |
| `src/custom-developments/advanced_dashboard/src/components/ui/segmented.tsx` | T, Segmented |
| `src/custom-developments/advanced_dashboard/src/components/ui/status.tsx` | QualityPill, QualityDot, Icon, info, info |
| `src/custom-developments/advanced_dashboard/src/hooks/useHistoricalData.ts` | timeBegin, setNonce, loading, key, TimeRange, ... |
| `src/custom-developments/advanced_dashboard/src/lib/scadaOpcApi.ts` | getRealTimeData, ContentFilter, response, error, ServiceId, ... |
| `src/custom-developments/advanced_dashboard/src/lib/utils.ts` | cn, inputs |
| `src/custom-developments/advanced_dashboard/src/lib/viz.ts` | step, min, lo, date, markColor, ... |
| `src/custom-developments/basic_bargraph/src/components/RealTimeBarGraph.tsx` | error, err, fetchData, setError, result, ... |
| `src/custom-developments/basic_bargraph/src/lib/scadaOpcApi.ts` | req, error, response, error, ServiceId, ... |
| `src/custom-developments/transformer_with_command/src/components/GraphCard.tsx` | GraphCard |
| `src/custom-developments/transformer_with_command/src/components/RealTimeBarGraph.tsx` | data, RealTimeBarGraph, fetchData, err, setData, ... |
| `src/custom-developments/transformer_with_command/src/components/TransformerCard.tsx` | Points |
| `src/custom-developments/transformer_with_command/src/components/TransformerDiagram.tsx` | ticks, markerY, scaleTop, fins, known, ... |
| `src/custom-developments/transformer_with_command/src/hooks/useWebSocket.ts` | socket, setLastMessage, setSocket, useWebSocket, lastMessage |
| `src/custom-developments/transformer_with_command/src/lib/scadaOpcApi.ts` | group1Filter, getRealTimeData, variables, ServiceId, response, ... |
| `src/custom-developments/transformer_with_command/src/lib/viz.ts` | max, value, min, fraction |
| `src/log-io/inputs/file/src/index.ts` | configPath, loadConfig, config |
| `src/log-io/inputs/file/src/input.ts` | streamName, p, input, client, client, ... |
| `src/log-io/inputs/file/src/types.ts` | FileInputConfig, InputConfig, WatcherOptions, FileSizeMap |
| `src/log-io/server/src/inputs.ts` | sourceName, add, constructor, streamName, inputName, ... |
| `src/log-io/server/src/server.ts` | inputs, source, handleRegisterInput, stream, io, ... |
| `src/log-io/server/src/types.ts` | MessageHandlerFunction, MessageHandlers, ServerConfig |
| `src/log-io/ui/src/components/app/initialize.ts` | e, initializeState, locationHash, screens |
| `src/log-io/ui/src/components/index.test.tsx` | eventName, data, trigger |
| `src/log-io/ui/src/components/inputs/controls.tsx` | inputName, InputControls, diodeClass |
| `src/log-io/ui/src/components/inputs/index.tsx` | InputGroups, groups, displayGroups |
| `src/log-io/ui/src/components/inputs/util.ts` | lastPing, timeDiff, activeNum, getDiodeClass |
| `src/log-io/ui/src/components/screens/index.tsx` | Screen, setValidMessages, lowerFind, screenIds, parts, ... |
| `src/log-io/ui/src/middleware/socket.ts` | boundToOtherScreens, socket, inputs, bindings, socketMiddleware |
| `src/log-io/ui/src/middleware/url.ts` | urlBindingState, action, UrlBindingStateType, state, bindings, ... |
| `src/log-io/ui/src/reducers/messages/index.ts` | screens, MessageReducer, inputName, bindings, screenBindings, ... |
| `src/log-io/ui/src/reducers/messages/types.ts` | MessageState |
| `src/log-io/ui/src/reducers/screens/types.ts` | ScreenState, Screen |
| `src/log-io/ui/src/socket/index.ts` | socket, socket, sendUnbindInput, inputName, inputName, ... |
| `src/mcp-json-scada-db/examples/export_alarmed.ts` | printTop, v, n, s, k, ... |
| `src/mcp-json-scada-db/examples/find_temp_points_direct.ts` | client, run, output, db, err, ... |
| `src/mcp-json-scada-db/src/driver-configuration-skills.ts` | driver, role, checks, name, files, ... |
| `src/mcp-json-scada-db/src/jsonscada/admin-api.ts` | init, data, text, endpoint, enabled, ... |
| `src/mcp-json-scada-db/src/jsonscada/calculations.ts` | point, invalid, c, def, def, ... |
| `src/mcp-json-scada-db/src/jsonscada/cim-ems.ts` | tagParts, side, q, parts, a, ... |
| `src/mcp-json-scada-db/src/jsonscada/connection-manager.ts` | confFile, getUsersCollection, getProtocolConnectionsCollection, getProcessInstancesCollection, getHistCollection, ... |
| `src/mcp-json-scada-db/src/jsonscada/custom-dev.ts` | t, file, e, ApiReference, dir, ... |
| `src/mcp-json-scada-db/src/jsonscada/drivers.ts` | srcDir |
| `src/mcp-json-scada-db/src/jsonscada/json-path.ts` | unquote, j, f, q, j, ... |
| `src/mcp-json-scada-db/src/jsonscada/service-settings.ts` | applyServiceSettings, setEnv, applied, s, label, ... |
| `src/mcp-json-scada-db/src/jsonscada/str-select.ts` | part, sel, tag, ks, m, ... |
| `src/mcp-json-scada-db/src/jsonscada/system-tags.ts` | name, isNumericLeadTagName, isSystemTagName, name, isCommStatusTagName, ... |
| `src/mcp-json-scada-db/src/mcp-server.ts` | loopback, mcpHandler, bind, portArg, error, ... |
| `src/mcp-json-scada-db/src/skill-catalog.ts` | root, error, error, files, relative, ... |
| `src/mcp-json-scada-db/src/tools/alarms.ts` | server, mgr, registerAlarmTools |
| `src/mcp-json-scada-db/src/tools/calculations.ts` | parcels, visit, server, keys, refs, ... |
| `src/mcp-json-scada-db/src/tools/cim-ems-admin.ts` | out, e, violation, r, est, ... |
| `src/mcp-json-scada-db/src/tools/cim-ems.ts` | pick, connectionNumber, sys, attachComparison, map, ... |
| `src/mcp-json-scada-db/src/tools/collections.ts` | text, registerCollectionsTools, mgr, e, argName, ... |
| `src/mcp-json-scada-db/src/tools/commands.ts` | registerCommandsTools, mgr, server |
| `src/mcp-json-scada-db/src/tools/connections.ts` | registerConnectionTools, findConnection, cleanSettings, server, server, ... |
| `src/mcp-json-scada-db/src/tools/custom-dev.ts` | possiblyMissing, stations, mgr, files, commandIssues, ... |
| `src/mcp-json-scada-db/src/tools/displays.ts` | re, tags, m, strMembers, it, ... |
| `src/mcp-json-scada-db/src/tools/drivers.ts` | n, instanceNumber, clean, registerDriverDocTools, f, ... |
| `src/mcp-json-scada-db/src/tools/health.ts` | logsFor, ageS, driverOrProcess, files, now, ... |
| `src/mcp-json-scada-db/src/tools/history.ts` | mgr, registerHistoryTools, server |
| `src/mcp-json-scada-db/src/tools/inspect.ts` | registerInspectTools, server, mgr |
| `src/mcp-json-scada-db/src/tools/logs.ts` | file, tailLines, lineTime, file, logDir, ... |
| `src/mcp-json-scada-db/src/tools/operator.ts` | registerOperatorTools, pointKey, api, nodeId, point, ... |
| `src/mcp-json-scada-db/src/tools/points.ts` | server, mgr, registerPointsTools |
| `src/mcp-json-scada-db/src/tools/project.ts` | registerProjectTools, server, api |
| `src/mcp-json-scada-db/src/tools/security-events.ts` | count, findings, level, droppedEventsReported, bySeverity, ... |
| `src/mcp-json-scada-db/src/tools/skills.ts` | registerSkillTools, Section, frontMatter, norm, tried, ... |
| `src/mcp-json-scada-db/src/tools/status.ts` | alive, t, aliveInfo, doc, now, ... |
| `src/mcp-json-scada-db/src/tools/system-tags.ts` | t, idHex, registerSystemTagTools, instKey, isAlive, ... |
| `src/mcp-json-scada-db/src/tools/system.ts` | mgr, server, registerAuditTools, server, api, ... |
| `src/mcp-json-scada-db/src/tools/tags.ts` | r, server, doc, findTag, f, ... |
| `src/mcp-json-scada-db/src/tools/users.ts` | listRoles, r, r, listUsers, u, ... |
| `src/mcp-json-scada-db/src/tools/util.ts` | n, name, text, errorResult, T, ... |
| `src/n8n-client/test/self-test.js` | toArray |
| `src/node-red-driver/src/commands-in.ts` | stop |
| `src/node-red-driver/src/publish.ts` | stop |
| `src/node-red-driver/src/ws-server.ts` | b, a, client, bind, constructor, ... |
| `src/node-red-driver/test/conn-stats.test.ts` | Doc, k, coll.updateOne, coll.updateOne, v, ... |

## Entry Points

- `src/mcp-json-scada-db/src/tools/cim-ems-admin.ts::registerCimEmsAdminTools`
- `src/mcp-json-scada-db/src/tools/health.ts::registerHealthTools`
- `src/mcp-json-scada-db/src/tools/system-tags.ts::registerSystemTagTools`
- `src/mcp-json-scada-db/src/tools/cim-ems.ts::registerCimEmsReadTools`

## Connected Communities

- **. +1 dirs · compileStrSelector** (8 cross-edges)
- **src/jsonscada +5 dirs** (5 cross-edges)
- **src/jsonscada · sanitizeName** (2 cross-edges)
- **. +1 dirs · barScale** (2 cross-edges)
- **node-red-driver/src +2 dirs** (2 cross-edges)
- **node-red-driver/src +1 dirs · handle** (1 cross-edges)
- **reducers/bindings +2 dirs** (1 cross-edges)
- **src/jsonscada · ok** (1 cross-edges)
- **src/components +4 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-465")
explore(operation:"context", task:"understand src/tools +29 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/mcp-json-scada-db/src/tools/cim-ems-admin.ts::registerCimEmsAdminTools"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
