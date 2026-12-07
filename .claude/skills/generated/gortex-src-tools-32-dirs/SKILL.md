---
name: gortex-src-tools-32-dirs
description: "Work in the src/tools +32 dirs area — 1703 symbols across 102 files (97% cohesion)"
---

# src/tools +32 dirs

1703 symbols | 102 files | 97% cohesion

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
- `src/log-io/ui/src/reducers/bindings/index.ts`
- `src/log-io/ui/src/reducers/bindings/types.ts`
- `src/log-io/ui/src/reducers/index.ts`
- `src/log-io/ui/src/reducers/inputs/index.ts`
- `src/log-io/ui/src/reducers/inputs/types.ts`
- `src/log-io/ui/src/reducers/messages/index.ts`
- `src/log-io/ui/src/reducers/messages/types.ts`
- `src/log-io/ui/src/reducers/screens/index.ts`
- `src/log-io/ui/src/reducers/screens/types.ts`
- `src/log-io/ui/src/reducers/types.ts`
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
| `` | dirname, writeFile, all, promises, resolve, ... |
| `external-call::stdlib:express` | express |
| `external-call::stdlib:picomatch` | picomatch |
| `src/OPC-UA-Server/historian.js` | close |
| `src/cs_custom_processor/src/jsonscada/connection-manager.ts` | logLevel, getUsersCollection, status, getCommandsQueueCollection, confFile, ... |
| `src/cs_custom_processor/src/jsonscada/types.ts` | ISoeData |
| `src/cs_data_processor/limits.test.js` | all |
| `src/custom-developments/advanced_dashboard/src/components/DataVisualization.tsx` | asTable, DataVisualization, feed, rangeId, setSidebarOpen, ... |
| `src/custom-developments/advanced_dashboard/src/components/HistoricalDataPlot.tsx` | HistoricalDataPlotProps, Summary, HistoricalDataPlot, rows, SampleTable |
| `src/custom-developments/advanced_dashboard/src/components/PointChips.tsx` | PointChips |
| `src/custom-developments/advanced_dashboard/src/components/PointStats.tsx` | PointStats, suspect, PointStatsProps, StatTileProps, delta, ... |
| `src/custom-developments/advanced_dashboard/src/components/RealTimeArcGauge.tsx` | RealTimeArcGauge, RealTimeArcGaugeProps |
| `src/custom-developments/advanced_dashboard/src/components/RealTimeBarGraph.tsx` | raw, ValueLabel, scale, RealTimeBarGraph, TagTick, ... |
| `src/custom-developments/advanced_dashboard/src/components/StationList.tsx` | query, normalizedQuery, setStations, points, visibleStations, ... |
| `src/custom-developments/advanced_dashboard/src/components/ui/chart-tooltip.tsx` | ChartTooltip |
| `src/custom-developments/advanced_dashboard/src/components/ui/empty-state.tsx` | EmptyState |
| `src/custom-developments/advanced_dashboard/src/components/ui/panel.tsx` | Panel, PanelHeader |
| `src/custom-developments/advanced_dashboard/src/components/ui/segmented.tsx` | Segmented, T |
| `src/custom-developments/advanced_dashboard/src/components/ui/status.tsx` | QualityPill, QualityDot, Icon, info, info |
| `src/custom-developments/advanced_dashboard/src/hooks/useHistoricalData.ts` | error, Sample, HistoryFeed, timeBegin, setError, ... |
| `src/custom-developments/advanced_dashboard/src/lib/scadaOpcApi.ts` | error, response, data, getRealTimeData, DataPoint, ... |
| `src/custom-developments/advanced_dashboard/src/lib/utils.ts` | inputs, cn |
| `src/custom-developments/advanced_dashboard/src/lib/viz.ts` | min, quality, QualityInfo, markColor, formatValue, ... |
| `src/custom-developments/basic_bargraph/src/components/RealTimeBarGraph.tsx` | setError, err, error, setData, result, ... |
| `src/custom-developments/basic_bargraph/src/lib/scadaOpcApi.ts` | error, ServiceId, data, response, DataPoint, ... |
| `src/custom-developments/transformer_with_command/src/components/GraphCard.tsx` | GraphCard |
| `src/custom-developments/transformer_with_command/src/components/RealTimeBarGraph.tsx` | error, RealTimeBarGraph, setData, fetchData, data, ... |
| `src/custom-developments/transformer_with_command/src/components/TransformerCard.tsx` | Points |
| `src/custom-developments/transformer_with_command/src/components/TransformerDiagram.tsx` | scaleTop, TapChanger, markerY, fins, ticks, ... |
| `src/custom-developments/transformer_with_command/src/hooks/useWebSocket.ts` | useWebSocket, lastMessage, socket, setSocket, setLastMessage |
| `src/custom-developments/transformer_with_command/src/lib/scadaOpcApi.ts` | OpcContentFilter, ContentFilter, req, ServiceId, variables, ... |
| `src/custom-developments/transformer_with_command/src/lib/viz.ts` | value, min, fraction, max |
| `src/log-io/inputs/file/src/index.ts` | configPath, config, loadConfig |
| `src/log-io/inputs/file/src/input.ts` | filePath, filePath, p, client, normalizedPattern, ... |
| `src/log-io/inputs/file/src/types.ts` | FileSizeMap, WatcherOptions, InputConfig, FileInputConfig |
| `src/log-io/server/src/inputs.ts` | remove, sourceName, streamName, InputRegistry, sourceName, ... |
| `src/log-io/server/src/server.ts` | mtype, broadcastMessage, data, msgParts, io, ... |
| `src/log-io/server/src/types.ts` | MessageHandlers, ServerConfig, MessageHandlerFunction |
| `src/log-io/ui/src/components/app/initialize.ts` | e, dispatch, initializeState, locationHash, screens |
| `src/log-io/ui/src/components/index.test.tsx` | trigger, data, eventName |
| `src/log-io/ui/src/components/inputs/controls.tsx` | bindings, inputName, InputControlsProps, ConnectedInputControlsProps, diodeClass, ... |
| `src/log-io/ui/src/components/inputs/index.tsx` | InputGroups, MappedInputManagerProps, InputManagerProps, displayGroups, InputGroupsProps, ... |
| `src/log-io/ui/src/components/inputs/util.ts` | timeDiff, activeNum, getDiodeClass, lastPing |
| `src/log-io/ui/src/components/screens/index.tsx` | validMessages, Screen, end, ScreenMessage, ScreenProps, ... |
| `src/log-io/ui/src/middleware/socket.ts` | boundToOtherScreens, action, socket, inputs, state, ... |
| `src/log-io/ui/src/middleware/url.ts` | UrlBindingStateType, bindings, state, action, urlMiddleware, ... |
| `src/log-io/ui/src/reducers/bindings/index.ts` | unbindInputFromScreen, state, screens, screenId, stream, ... |
| `src/log-io/ui/src/reducers/bindings/types.ts` | BindingState, UnbindInputFromScreenAction, UnbindSourceFromScreenAction, BindSourceToScreenAction, BindingActionTypes, ... |
| `src/log-io/ui/src/reducers/index.ts` | action, bindings, state, messages, newState, ... |
| `src/log-io/ui/src/reducers/inputs/index.ts` | InputReducer |
| `src/log-io/ui/src/reducers/inputs/types.ts` | InputActionTypes, RemoveInputAction, InputState, Pairs, EnsureInputAction, ... |
| `src/log-io/ui/src/reducers/messages/index.ts` | screenBindings, screens, MessageReducer, bindings, state, ... |
| `src/log-io/ui/src/reducers/messages/types.ts` | MessageState, AddMessageAction, MessageActionTypes, ClearMessagesAction |
| `src/log-io/ui/src/reducers/screens/index.ts` | ScreenReducer |
| `src/log-io/ui/src/reducers/screens/types.ts` | Screen, RemoveScreenAction, ScreenActionTypes, AddScreenAction, ScreenState |
| `src/log-io/ui/src/reducers/types.ts` | State, ActionTypes |
| `src/log-io/ui/src/socket/index.ts` | inputName, socket, sendUnbindInput, socket, inputName, ... |
| `src/mcp-json-scada-db/examples/export_alarmed.ts` | csvEscape, arr, obj, v, n, ... |
| `src/mcp-json-scada-db/examples/find_temp_points_direct.ts` | results, run, db, client, err, ... |
| `src/mcp-json-scada-db/src/driver-configuration-skills.ts` | referenceNote, files, name, loadDriverSkillFiles, error, ... |
| `src/mcp-json-scada-db/src/jsonscada/admin-api.ts` | headers, query, e, raw, p, ... |
| `src/mcp-json-scada-db/src/jsonscada/calculations.ts` | n, i, evaluate, ParcelRule, FORMULAS.evaluate, ... |
| `src/mcp-json-scada-db/src/jsonscada/cim-ems.ts` | ParsedResultPoint, kind, addr, w, now, ... |
| `src/mcp-json-scada-db/src/jsonscada/connection-manager.ts` | getCommandsQueueCollection, db, getRolesCollection, confFile, getUserActionsCollection, ... |
| `src/mcp-json-scada-db/src/jsonscada/custom-dev.ts` | fnRe, customDevDir, cleanDoc, params, n, ... |
| `src/mcp-json-scada-db/src/jsonscada/drivers.ts` | srcDir |
| `src/mcp-json-scada-db/src/jsonscada/json-path.ts` | cur, JsonSeg, qq, str, tag, ... |
| `src/mcp-json-scada-db/src/jsonscada/service-settings.ts` | s, setEnv, label, applied, cfg, ... |
| `src/mcp-json-scada-db/src/jsonscada/str-select.ts` | str, re, tag, s, parseStrRef, ... |
| `src/mcp-json-scada-db/src/jsonscada/system-tags.ts` | isSystemTagName, isNumericLeadTagName, name, name, isCommStatusTagName, ... |
| `src/mcp-json-scada-db/src/mcp-server.ts` | factory, mcpHandler.onerror, error, signal, loopback, ... |
| `src/mcp-json-scada-db/src/skill-catalog.ts` | relative, error, files, root, loadSkillCatalog, ... |
| `src/mcp-json-scada-db/src/tools/alarms.ts` | mgr, registerAlarmTools, server |
| `src/mcp-json-scada-db/src/tools/calculations.ts` | server, start, cur, names, p, ... |
| `src/mcp-json-scada-db/src/tools/cim-ems-admin.ts` | compactRun, cimConnectionNumbers, connectionNumber, r, mgr, ... |
| `src/mcp-json-scada-db/src/tools/cim-ems.ts` | vpu, rows, r, r, b, ... |
| `src/mcp-json-scada-db/src/tools/collections.ts` | mgr, parseEjson, server, argName, e, ... |
| `src/mcp-json-scada-db/src/tools/commands.ts` | server, registerCommandsTools, mgr |
| `src/mcp-json-scada-db/src/tools/connections.ts` | doc, __v, api, api, r, ... |
| `src/mcp-json-scada-db/src/tools/custom-dev.ts` | entries, server, candidates, name, possiblyMissing, ... |
| `src/mcp-json-scada-db/src/tools/displays.ts` | v, add, element, server, o, ... |
| `src/mcp-json-scada-db/src/tools/drivers.ts` | api, n, notFound, instanceNumber, findDriverInstance, ... |
| `src/mcp-json-scada-db/src/tools/health.ts` | maxMatches, first, e, out, registerHealthTools, ... |
| `src/mcp-json-scada-db/src/tools/history.ts` | registerHistoryTools, mgr, server |
| `src/mcp-json-scada-db/src/tools/inspect.ts` | registerInspectTools, server, mgr |
| `src/mcp-json-scada-db/src/tools/logs.ts` | f, size, d, file, last, ... |
| `src/mcp-json-scada-db/src/tools/operator.ts` | pointKey, point, f, alarmed, listedEvents, ... |
| `src/mcp-json-scada-db/src/tools/points.ts` | mgr, server, registerPointsTools |
| `src/mcp-json-scada-db/src/tools/project.ts` | registerProjectTools, server, api |
| `src/mcp-json-scada-db/src/tools/security-events.ts` | registerSecurityEventTools, count, kind, topKinds, summarize, ... |
| `src/mcp-json-scada-db/src/tools/skills.ts` | norm, svgSkillCandidates, out, readSvgSkillFile, tried, ... |
| `src/mcp-json-scada-db/src/tools/status.ts` | keepAlive, isFresh, connStatsTime, info, server, ... |
| `src/mcp-json-scada-db/src/tools/system-tags.ts` | d, t, wantDriver, n, server, ... |
| `src/mcp-json-scada-db/src/tools/system.ts` | mgr, registerSystemTools, server, registerAuditTools, server, ... |
| `src/mcp-json-scada-db/src/tools/tags.ts` | server, findTag, normalizeAddresses, k, api, ... |
| `src/mcp-json-scada-db/src/tools/users.ts` | userView, listUsers, api, u, r, ... |
| `src/mcp-json-scada-db/src/tools/util.ts` | docs, doc, T, confidentialResult, name, ... |
| `src/n8n-client/test/self-test.js` | toArray |
| `src/node-red-driver/src/commands-in.ts` | stop |
| `src/node-red-driver/src/publish.ts` | stop |
| `src/node-red-driver/src/ws-server.ts` | port, client, handleSubscribe, bind, msg, ... |
| `src/node-red-driver/test/conn-stats.test.ts` | Doc, coll.updateOne, filter, k, v, ... |

## Entry Points

- `src/mcp-json-scada-db/src/tools/cim-ems-admin.ts::registerCimEmsAdminTools`
- `src/mcp-json-scada-db/src/tools/health.ts::registerHealthTools`
- `src/mcp-json-scada-db/src/tools/system-tags.ts::registerSystemTagTools`
- `src/mcp-json-scada-db/src/tools/cim-ems.ts::registerCimEmsReadTools`

## Connected Communities

- **. +1 dirs · compileStrSelector** (8 cross-edges)
- **src/jsonscada +5 dirs** (5 cross-edges)
- **src/jsonscada · ok** (3 cross-edges)
- **. +3 dirs · formatAgo** (3 cross-edges)
- **node-red-driver/src +2 dirs** (2 cross-edges)
- **src/jsonscada · sanitizeName** (2 cross-edges)
- **. +1 dirs · barScale** (2 cross-edges)
- **src/jsonscada · processedValue** (1 cross-edges)
- **node-red-driver/src +1 dirs · handle** (1 cross-edges)
- **src/components +4 dirs** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-464")
explore(operation:"context", task:"understand src/tools +32 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/mcp-json-scada-db/src/tools/cim-ems-admin.ts::registerCimEmsAdminTools"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
