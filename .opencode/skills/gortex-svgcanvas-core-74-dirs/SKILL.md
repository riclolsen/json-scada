---
name: gortex-svgcanvas-core-74-dirs
description: "Work in the svgcanvas/core +74 dirs area — 1756 symbols across 236 files (93% cohesion)"
---

# svgcanvas/core +74 dirs

1756 symbols | 236 files | 93% cohesion

## When to Use

Use this skill when working on files in:
- ``
- `docs/check-links.mjs`
- `docs/sync-index.mjs`
- `src/AdminUI/src/components/AlarmsViewerPage.vue`
- `src/AdminUI/src/components/EventsViewerPage.vue`
- `src/AdminUI/src/components/TabularViewerPage.vue`
- `src/AdminUI/src/lib/navItems.js`
- `src/AdminUI/src/lib/opcClient.js`
- `src/AdminUI/src/lib/sage/sageAlarmBox.js`
- `src/AdminUI/src/lib/sage/sageCharts.js`
- `src/AdminUI/src/lib/sage/sageEngine.js`
- `src/AdminUI/src/lib/sage/sageJson.js`
- `src/AdminUI/src/lib/sage/sagePinned.js`
- `src/AdminUI/src/lib/sage/sagePreview.js`
- `src/AdminUI/src/lib/sage/sageStr.js`
- `src/AdminUI/src/lib/sage/sageVega.js`
- `src/AdminUI/src/lib/screenList.js`
- `src/AdminUI/src/lib/viewerHelpers.js`
- `src/AdminUI/src/lib/viewersConfig.js`
- `src/OPC-UA-Server/historian.js`
- `src/OPC-UA-Server/index.js`
- `src/OPC-UA-Server/load-config.js`
- `src/OPC-UA-Server/secevents.js`
- `src/OPC-UA-Server/test-history.js`
- `src/alarm_beep/load-config.js`
- `src/backup-mongo/load-config.js`
- `src/camera-onvif/index.js`
- `src/camera-onvif/load-config.js`
- `src/camera-onvif/redundancy.js`
- `src/carbone-reports/load-config.js`
- `src/config_server_for_excel/index.js`
- `src/config_server_for_excel/load-config.js`
- `src/cs_data_processor-go/tools/compare-latency.js`
- `src/cs_data_processor/alarmlist.js`
- `src/cs_data_processor/commstatus.test.js`
- `src/cs_data_processor/load-config.js`
- `src/cs_data_processor/metrics.js`
- `src/cs_data_processor/redundancy.js`
- `src/custom-developments/advanced_dashboard/src/components/ui/chart-tooltip.tsx`
- `src/custom-developments/advanced_dashboard/src/components/ui/segmented.tsx`
- `src/custom-developments/basic_bargraph/src/layouts/Layout.astro`
- `src/demo_simul/load-config.js`
- `src/demo_simul/power-model.js`
- `src/demo_simul/sim-config.js`
- `src/grafana_alert2event/grafana_alert2event.js`
- `src/mongofw/customized_module.js`
- `src/mongowr/customized_module.js`
- `src/mqtt-sparkplug/auto-tag.js`
- `src/mqtt-sparkplug/cast.js`
- `src/mqtt-sparkplug/index.js`
- `src/mqtt-sparkplug/load-config.js`
- `src/mqtt-sparkplug/redundancy.js`
- `src/mqtt-sparkplug/sparkplug-client.js`
- `src/mqtt-sparkplug/sparkplug-utils.js`
- `src/n8n-client/filters.js`
- `src/n8n-client/http-listener.js`
- `src/n8n-client/index.js`
- `src/n8n-client/load-config.js`
- `src/n8n-client/redundancy.js`
- `src/n8n-client/tags-creation.js`
- `src/n8n-client/test/self-test.js`
- `src/n8n-client/webhook-push.js`
- `src/process_pg_sql/index.js`
- `src/server_realtime_auth/app/controllers/auth.controller.js`
- `src/server_realtime_auth/app/controllers/cimEms.controller.js`
- `src/server_realtime_auth/app/models/double.js`
- `src/server_realtime_auth/app/routes/user.routes.js`
- `src/server_realtime_auth/app/services/alarm-list.js`
- `src/server_realtime_auth/app/services/cim-ems-env.js`
- `src/server_realtime_auth/app/services/command-guard.js`
- `src/server_realtime_auth/app/services/mcp-settings.js`
- `src/server_realtime_auth/app/services/process-manager/driver-catalog.js`
- `src/server_realtime_auth/app/services/process-manager/exec.js`
- `src/server_realtime_auth/app/services/process-manager/paths.js`
- `src/server_realtime_auth/app/services/process-manager/supervisor.js`
- `src/server_realtime_auth/app/services/process-manager/winsw.js`
- `src/server_realtime_auth/app/services/sec-events.js`
- `src/server_realtime_auth/app/services/user-rights.js`
- `src/server_realtime_auth/graphql-server.js`
- `src/server_realtime_auth/index.js`
- `src/server_realtime_auth/load-config.js`
- `src/server_realtime_auth/pg-pool.js`
- `src/server_realtime_auth/proxy-utils.js`
- `src/server_realtime_auth/userActionsQueue.js`
- `src/svgedit/archive/screencasts/svgopen2010/script.js`
- `src/svgedit/archive/untested-embedded-api/embedapi.js`
- `src/svgedit/archive/untested-extensions/ext-arrows/ext-arrows.js`
- `src/svgedit/archive/untested-extensions/ext-closepath/ext-closepath.js`
- `src/svgedit/archive/untested-extensions/ext-foreignobject/ext-foreignobject.js`
- `src/svgedit/archive/untested-extensions/ext-imagelib/ext-imagelib.js`
- `src/svgedit/archive/untested-extensions/ext-imagelib/index.js`
- `src/svgedit/archive/untested-extensions/ext-imagelib/openclipart.js`
- `src/svgedit/archive/untested-extensions/ext-mathjax/ext-mathjax.js`
- `src/svgedit/archive/untested-extensions/ext-placemark/ext-placemark.js`
- `src/svgedit/archive/untested-extensions/ext-server_moinsave/ext-server_moinsave.js`
- `src/svgedit/archive/untested-extensions/ext-server_opensave/ext-php_savefile.js`
- `src/svgedit/archive/untested-extensions/ext-server_opensave/ext-server_opensave.js`
- `src/svgedit/archive/untested-extensions/ext-webappfind/ext-webappfind.js`
- `src/svgedit/archive/untested-extensions/ext-xdomain-messaging/ext-xdomain-messaging.js`
- `src/svgedit/archive/untested-extensions/extensions/ext-opensave/ext-opensave.js`
- `src/svgedit/packages/react-test/src/index.js`
- `src/svgedit/packages/svgcanvas/common/browser.js`
- `src/svgedit/packages/svgcanvas/common/logger.js`
- `src/svgedit/packages/svgcanvas/common/util.js`
- `src/svgedit/packages/svgcanvas/core/blur-event.js`
- `src/svgedit/packages/svgcanvas/core/clear.js`
- `src/svgedit/packages/svgcanvas/core/clipboard.js`
- `src/svgedit/packages/svgcanvas/core/coords.js`
- `src/svgedit/packages/svgcanvas/core/copy-elem.js`
- `src/svgedit/packages/svgcanvas/core/dataStorage.js`
- `src/svgedit/packages/svgcanvas/core/draw.js`
- `src/svgedit/packages/svgcanvas/core/elem-get-set.js`
- `src/svgedit/packages/svgcanvas/core/event.js`
- `src/svgedit/packages/svgcanvas/core/history.js`
- `src/svgedit/packages/svgcanvas/core/json.js`
- `src/svgedit/packages/svgcanvas/core/layer.js`
- `src/svgedit/packages/svgcanvas/core/math.js`
- `src/svgedit/packages/svgcanvas/core/namespaces.js`
- `src/svgedit/packages/svgcanvas/core/paint.js`
- `src/svgedit/packages/svgcanvas/core/paste-elem.js`
- `src/svgedit/packages/svgcanvas/core/path-actions.js`
- `src/svgedit/packages/svgcanvas/core/path-method.js`
- `src/svgedit/packages/svgcanvas/core/path.js`
- `src/svgedit/packages/svgcanvas/core/recalculate.js`
- `src/svgedit/packages/svgcanvas/core/sanitize.js`
- `src/svgedit/packages/svgcanvas/core/select.js`
- `src/svgedit/packages/svgcanvas/core/selected-elem.js`
- `src/svgedit/packages/svgcanvas/core/selection.js`
- `src/svgedit/packages/svgcanvas/core/svg-exec.js`
- `src/svgedit/packages/svgcanvas/core/svgroot.js`
- `src/svgedit/packages/svgcanvas/core/text-actions.js`
- `src/svgedit/packages/svgcanvas/core/touch.js`
- `src/svgedit/packages/svgcanvas/core/undo.js`
- `src/svgedit/packages/svgcanvas/core/units.js`
- `src/svgedit/packages/svgcanvas/core/utilities.js`
- `src/svgedit/packages/svgcanvas/svgcanvas.js`
- `src/svgedit/scripts/publish.mjs`
- `src/svgedit/scripts/run-e2e.mjs`
- `src/svgedit/scripts/version-bump.mjs`
- `src/svgedit/src/editor/ConfigObj.js`
- `src/svgedit/src/editor/Editor.js`
- `src/svgedit/src/editor/EditorStartup.js`
- `src/svgedit/src/editor/MainMenu.js`
- `src/svgedit/src/editor/Rulers.js`
- `src/svgedit/src/editor/components/PaintBox.js`
- `src/svgedit/src/editor/components/jgraduate/ColorValuePicker.js`
- `src/svgedit/src/editor/components/jgraduate/Slider.js`
- `src/svgedit/src/editor/components/jgraduate/jQuery.jGraduate.js`
- `src/svgedit/src/editor/components/jgraduate/jQuery.jPicker.js`
- `src/svgedit/src/editor/components/seButton.js`
- `src/svgedit/src/editor/components/seColorPicker.js`
- `src/svgedit/src/editor/components/seExplorerButton.js`
- `src/svgedit/src/editor/components/seFlyingButton.js`
- `src/svgedit/src/editor/components/seInput.js`
- `src/svgedit/src/editor/components/seList.js`
- `src/svgedit/src/editor/components/seListItem.js`
- `src/svgedit/src/editor/components/seMenu.js`
- `src/svgedit/src/editor/components/seMenuItem.js`
- `src/svgedit/src/editor/components/sePalette.js`
- `src/svgedit/src/editor/components/seSelect.js`
- `src/svgedit/src/editor/components/seSpinInput.js`
- `src/svgedit/src/editor/components/seText.js`
- `src/svgedit/src/editor/components/seZoom.js`
- `src/svgedit/src/editor/contextmenu.js`
- `src/svgedit/src/editor/dialogs/cmenuDialog.js`
- `src/svgedit/src/editor/dialogs/cmenuLayersDialog.js`
- `src/svgedit/src/editor/dialogs/editorPreferencesDialog.js`
- `src/svgedit/src/editor/dialogs/exportDialog.js`
- `src/svgedit/src/editor/dialogs/imagePropertiesDialog.js`
- `src/svgedit/src/editor/dialogs/seAlertDialog.js`
- `src/svgedit/src/editor/dialogs/seConfirmDialog.js`
- `src/svgedit/src/editor/dialogs/sePromptDialog.js`
- `src/svgedit/src/editor/dialogs/svgSourceDialog.js`
- `src/svgedit/src/editor/extensions/ext-code_editor/codeEditorUi.js`
- `src/svgedit/src/editor/extensions/ext-code_editor/ext-code_editor.js`
- `src/svgedit/src/editor/extensions/ext-connector/ext-connector.js`
- `src/svgedit/src/editor/extensions/ext-eyedropper/ext-eyedropper.js`
- `src/svgedit/src/editor/extensions/ext-grid/ext-grid.js`
- `src/svgedit/src/editor/extensions/ext-helloworld/ext-helloworld.js`
- `src/svgedit/src/editor/extensions/ext-layer_view/ext-layer_view.js`
- `src/svgedit/src/editor/extensions/ext-markers/ext-markers.js`
- `src/svgedit/src/editor/extensions/ext-opensave/ext-opensave.js`
- `src/svgedit/src/editor/extensions/ext-overview_window/dragmove/dragmove.js`
- `src/svgedit/src/editor/extensions/ext-overview_window/ext-overview_window.js`
- `src/svgedit/src/editor/extensions/ext-panning/ext-panning.js`
- `src/svgedit/src/editor/extensions/ext-polystar/ext-polystar.js`
- `src/svgedit/src/editor/extensions/ext-scada/ext-scada.js`
- `src/svgedit/src/editor/extensions/ext-server_opensave/ext-server_opensave.js`
- `src/svgedit/src/editor/extensions/ext-shapes/ext-shapes.js`
- `src/svgedit/src/editor/extensions/ext-storage/ext-storage.js`
- `src/svgedit/src/editor/extensions/ext-storage/storageDialog.js`
- `src/svgedit/src/editor/locale.js`
- `src/svgedit/src/editor/panels/BottomPanel.js`
- `src/svgedit/src/editor/panels/LayersPanel.js`
- `src/svgedit/src/editor/panels/LeftPanel.js`
- `src/svgedit/src/editor/panels/TopPanel.js`
- `src/svgedit/src/editor/scada/scadaUi.js`
- `src/svgedit/src/editor/scada/tagBrowser.js`
- `src/svgedit/src/editor/scada/testParser.js`
- `src/svgedit/src/editor/scada/xsacParser.js`
- `src/svgedit/tests/e2e/fixtures.js`
- `src/svgedit/tests/e2e/helpers.js`
- `src/svgedit/tests/e2e/layers-panel.spec.js`
- `src/svgedit/tests/e2e/unit/svgcore-history-draw.spec.js`
- `src/svgedit/tests/e2e/unit/svgcore-recalculate-extra.spec.js`
- `src/svgedit/tests/e2e/unit/svgcore-recalculate.spec.js`
- `src/svgedit/tests/e2e/unit/svgcore-remap-extra.spec.js`
- `src/svgedit/tests/e2e/unit/svgcore-utilities.spec.js`
- `src/svgedit/tests/e2e/unit/svgcore.spec.js`
- `src/svgedit/tests/unit/blur-event.test.js`
- `src/svgedit/tests/unit/configobj.test.js`
- `src/svgedit/tests/unit/coords.test.js`
- `src/svgedit/tests/unit/draw.test.js`
- `src/svgedit/tests/unit/elem-get-set.test.js`
- `src/svgedit/tests/unit/event.test.js`
- `src/svgedit/tests/unit/flip-selected.test.js`
- `src/svgedit/tests/unit/history.test.js`
- `src/svgedit/tests/unit/mainmenu.test.js`
- `src/svgedit/tests/unit/move-resize-undo.test.js`
- `src/svgedit/tests/unit/paint.test.js`
- `src/svgedit/tests/unit/paste-elem.test.js`
- `src/svgedit/tests/unit/path.test.js`
- `src/svgedit/tests/unit/recalculate.test.js`
- `src/svgedit/tests/unit/rotation-recalc.test.js`
- `src/svgedit/tests/unit/rotation-toolbar.test.js`
- `src/svgedit/tests/unit/se-spin-input.test.js`
- `src/svgedit/tests/unit/select.test.js`
- `src/svgedit/tests/unit/selected-elem.test.js`
- `src/svgedit/tests/unit/setup-vitest.js`
- `src/svgedit/tests/unit/units.test.js`
- `src/svgedit/tests/unit/utilities-bbox.test.js`
- `src/svgedit/tests/unit/utilities-performance.test.js`
- `src/svgedit/tests/unit/utilities.test.js`
- `src/svgedit/vite.config.mjs`
- `src/telegraf-listener/index.js`
- `src/updateUser/load-config.js`

## Key Files

| File | Symbols |
|------|---------|
| `` | add, all, unshift, map, substr, ... |
| `docs/check-links.mjs` | exclude, slugs |
| `docs/sync-index.mjs` | checkLinks, read, slugsOf, fail |
| `src/AdminUI/src/components/AlarmsViewerPage.vue` | copyGrid |
| `src/AdminUI/src/components/EventsViewerPage.vue` | copyGrid |
| `src/AdminUI/src/components/TabularViewerPage.vue` | copyGrid |
| `src/AdminUI/src/lib/navItems.js` | visibleGroups, allowed |
| `src/AdminUI/src/lib/opcClient.js` | eq, buildContentFilter |
| `src/AdminUI/src/lib/sage/sageAlarmBox.js` | constructor, render, ensure, escapeHtml, dispose, ... |
| `src/AdminUI/src/lib/sage/sageCharts.js` | injectChart |
| `src/AdminUI/src/lib/sage/sageEngine.js` | highlight, updatePlot, RemoveAnimate, ingest, computeInitialZoom, ... |
| `src/AdminUI/src/lib/sage/sageJson.js` | own, parseJsonRef, walkJson, atIndex |
| `src/AdminUI/src/lib/sage/sagePinned.js` | constructor, render, hide, dispose, ensure, ... |
| `src/AdminUI/src/lib/sage/sagePreview.js` | PreviewOverlay, ensure, hide, dispose, constructor |
| `src/AdminUI/src/lib/sage/sageStr.js` | parseStrRef |
| `src/AdminUI/src/lib/sage/sageVega.js` | injectVega |
| `src/AdminUI/src/lib/screenList.js` | loadScreenList, fileName, screenUrl, listDisplaysFromServer, parseOptionHtml, ... |
| `src/AdminUI/src/lib/viewerHelpers.js` | copyRowsToClipboard |
| `src/AdminUI/src/lib/viewersConfig.js` | loadViewersConfig, loadLegacyConfigScript, readGlobalOverrides |
| `src/OPC-UA-Server/historian.js` | readRange, readRange, buildPgPoolConfig, getPool |
| `src/OPC-UA-Server/index.js` | updateConnectionStats, getConnections, variantToCommandValue |
| `src/OPC-UA-Server/load-config.js` | getMongoConnectionOptions |
| `src/OPC-UA-Server/secevents.js` | normalizeMac, parseArpOutput, Throttle, constructor, parseProcArp, ... |
| `src/OPC-UA-Server/test-history.js` | backend.readRange, hr |
| `src/alarm_beep/load-config.js` | getMongoConnectionOptions, LoadConfig |
| `src/backup-mongo/load-config.js` | LoadConfig, getMongoConnectionOptions |
| `src/camera-onvif/index.js` | initConnState, parseWsPort, updateStats, fetchWithAuth, resolveFfmpegPath, ... |
| `src/camera-onvif/load-config.js` | LoadConfig, getMongoConnectionOptions |
| `src/camera-onvif/redundancy.js` | ProcessStateIsActive, Start, ProcessRedundancy |
| `src/carbone-reports/load-config.js` | getMongoConnectionOptions, LoadConfig |
| `src/config_server_for_excel/index.js` | toMongoObj, toMongoBoolean, toMongoDouble, toMongoDoubleOrString, route handler |
| `src/config_server_for_excel/load-config.js` | LoadConfig, getMongoConnectionOptions |
| `src/cs_data_processor-go/tools/compare-latency.js` | get, main, load, metricsURL |
| `src/cs_data_processor/alarmlist.js` | digitalAlarmText |
| `src/cs_data_processor/commstatus.test.js` | byTag |
| `src/cs_data_processor/load-config.js` | getMongoConnectionOptions, LoadConfig |
| `src/cs_data_processor/metrics.js` | reset, setConfig, writeMetricsFile, formatPrometheus, startMetricsReporter, ... |
| `src/cs_data_processor/redundancy.js` | Start, ProcessRedundancy |
| `src/custom-developments/advanced_dashboard/src/components/ui/chart-tooltip.tsx` | ChartTooltipProps, TooltipRow |
| `src/custom-developments/advanced_dashboard/src/components/ui/segmented.tsx` | SegmentedOption, SegmentedProps |
| `src/custom-developments/basic_bargraph/src/layouts/Layout.astro` | Props |
| `src/demo_simul/load-config.js` | getMongoConnectionOptions, LoadConfig |
| `src/demo_simul/power-model.js` | parseKv, bayKindOf, snapshot, parseTag, getBay |
| `src/demo_simul/sim-config.js` | parseBool, LoadSimConfig |
| `src/grafana_alert2event/grafana_alert2event.js` | extractAlerts, validateCredentials, basicAuth |
| `src/mongofw/customized_module.js` | closeStreams |
| `src/mongowr/customized_module.js` | toSecEventOperation, decodePackets, toWriteOperation |
| `src/mqtt-sparkplug/auto-tag.js` | isDuplicateId, GetAutoKeyInitialValue, AutoCreateTag, NewTag, refreshAutoKey |
| `src/mqtt-sparkplug/cast.js` | castSparkplugValue |
| `src/mqtt-sparkplug/index.js` | EnqueueJsonValue, requestRebirth, isOlder, ProcessOpcUaPubSubMessage, invalidate, ... |
| `src/mqtt-sparkplug/load-config.js` | LoadConfig, getMongoConnectionOptions |
| `src/mqtt-sparkplug/redundancy.js` | ProcessStateIsActive, ProcessRedundancy, Start |
| `src/mqtt-sparkplug/sparkplug-client.js` | hasOwn, DatatypeRegistry, getRequiredProperty, record, countUntyped, ... |
| `src/mqtt-sparkplug/sparkplug-utils.js` | toNumber, topicMatchSub, parseCommandAddress, valid, opcUaStatusIsBad, ... |
| `src/n8n-client/filters.js` | ParseFilters |
| `src/n8n-client/http-listener.js` | clientIp, route handler, StartListener, express, route handler |
| `src/n8n-client/index.js` | isActive, allocKey, startInboundListener |
| `src/n8n-client/load-config.js` | getMongoConnectionOptions, LoadConfig |
| `src/n8n-client/redundancy.js` | ProcessRedundancy, Start |
| `src/n8n-client/tags-creation.js` | GetAutoKeyInitialValue, numericValue, NewTag, SourceDataUpdate |
| `src/n8n-client/test/self-test.js` | rt.insertOne |
| `src/n8n-client/webhook-push.js` | queueSizes, WebhookPusher, stop, _drain, push, ... |
| `src/process_pg_sql/index.js` | password, isRetryable, done, pgpassLookup, listFiles |
| `src/server_realtime_auth/app/controllers/auth.controller.js` | authenticateWithLDAP, listFilter, isValidTagName, signinFailed, isSecureRequest, ... |
| `src/server_realtime_auth/app/controllers/cimEms.controller.js` | sanitizeBinding, startsLikeZip |
| `src/server_realtime_auth/app/models/double.js` | constructor |
| `src/server_realtime_auth/app/routes/user.routes.js` | route handler, unescape, escapeHtml, route handler, customDevContentPath, ... |
| `src/server_realtime_auth/app/services/alarm-list.js` | escapeRegex |
| `src/server_realtime_auth/app/services/cim-ems-env.js` | onData, doCheck, check |
| `src/server_realtime_auth/app/services/command-guard.js` | canSeeCommand |
| `src/server_realtime_auth/app/services/mcp-settings.js` | publicView, buildUpdate, getSettings, validBind, updateSettings, ... |
| `src/server_realtime_auth/app/services/process-manager/driver-catalog.js` | listDriverNames |
| `src/server_realtime_auth/app/services/process-manager/exec.js` | ProcessError, constructor |
| `src/server_realtime_auth/app/services/process-manager/paths.js` | managedSupervisorDir |
| `src/server_realtime_auth/app/services/process-manager/supervisor.js` | renderIni, listManagedServiceNames, quoteArg, parseStatus |
| `src/server_realtime_auth/app/services/process-manager/winsw.js` | parseScStartType, parseScState, xmlEscape, parseScBinary, buildXml |
| `src/server_realtime_auth/app/services/sec-events.js` | listSecEvents, escapeRegex |
| `src/server_realtime_auth/app/services/user-rights.js` | getCurrentRights, nativeDb, ensureRevokedIndex, storeRevoked, loadEntry, ... |
| `src/server_realtime_auth/graphql-server.js` | asPointKey, Query.userActions, count, User.roleDetails, clampLimit, ... |
| `src/server_realtime_auth/index.js` | flushUserActions, str, isFieldName, maskConnectionString, queryJSON, ... |
| `src/server_realtime_auth/load-config.js` | LoadConfig, getMongoConnectionOptions |
| `src/server_realtime_auth/pg-pool.js` | msFromEnv |
| `src/server_realtime_auth/proxy-utils.js` | mountPathFilter, createNoderedProxy, attachNoderedUpgrade, withMountedUrl, deny, ... |
| `src/server_realtime_auth/userActionsQueue.js` | isPlainObject, redact, UserActionsQueue.peekMany |
| `src/svgedit/archive/screencasts/svgopen2010/script.js` | _makeBuildList, toggleTransitions, toggleSize, _makeCounter, setState, ... |
| `src/svgedit/archive/untested-embedded-api/embedapi.js` | messageListener |
| `src/svgedit/archive/untested-extensions/ext-arrows/ext-arrows.js` | setArrowNonce, setArrow, callback, init, showPanel, ... |
| `src/svgedit/archive/untested-extensions/ext-closepath/ext-closepath.js` | loadExtensionTranslation, init |
| `src/svgedit/archive/untested-extensions/ext-foreignobject/ext-foreignobject.js` | mouseDown, mouseUp, toggleSourceButtons, callback, showPanel, ... |
| `src/svgedit/archive/untested-extensions/ext-imagelib/ext-imagelib.js` | init, insertAfter, loadExtensionTranslation, closeBrowser, onMessage, ... |
| `src/svgedit/archive/untested-extensions/ext-imagelib/index.js` | post |
| `src/svgedit/archive/untested-extensions/ext-imagelib/openclipart.js` | processResults, $custom.$submit, post, queryLink, $on.click |
| `src/svgedit/archive/untested-extensions/ext-mathjax/ext-mathjax.js` | events.click, callback, loadExtensionTranslation, saveMath, init |
| `src/svgedit/archive/untested-extensions/ext-placemark/ext-placemark.js` | addMarkerButtons, getLinked, selectedChanged, events.click, getTitle, ... |
| `src/svgedit/archive/untested-extensions/ext-server_moinsave/ext-server_moinsave.js` | init, save, loadExtensionTranslation |
| `src/svgedit/archive/untested-extensions/ext-server_opensave/ext-php_savefile.js` | getFileNameFromTitle, save |
| `src/svgedit/archive/untested-extensions/ext-server_opensave/ext-server_opensave.js` | exportPDF, clientDownloadSupport, init, getFileNameFromTitle, rebuildInput, ... |
| `src/svgedit/archive/untested-extensions/ext-webappfind/ext-webappfind.js` | loadExtensionTranslation, init |
| `src/svgedit/archive/untested-extensions/ext-xdomain-messaging/ext-xdomain-messaging.js` | init |
| `src/svgedit/archive/untested-extensions/extensions/ext-opensave/ext-opensave.js` | save, open |
| `src/svgedit/packages/react-test/src/index.js` | callback |
| `src/svgedit/packages/svgcanvas/common/browser.js` | isChrome, isGecko, supportsGoodTextCharPos, BrowserDetector, isWebkit, ... |
| `src/svgedit/packages/svgcanvas/common/logger.js` | debug, info, error, warn, formatMessage |
| `src/svgedit/packages/svgcanvas/common/util.js` | findPos, matchers.tag, matchers.tag, selectorMatcher.tag, mergeDeep, ... |
| `src/svgedit/packages/svgcanvas/core/blur-event.js` | setBlurOffsets, setBlurNoUndo, finishChange, setBlur, getFeGaussianBlurElem |
| `src/svgedit/packages/svgcanvas/core/clear.js` | clearSvgContentElementInit |
| `src/svgedit/packages/svgcanvas/core/clipboard.js` | getJsonNodesById, getElementReferences, remapUrlReferences, getClipboardDocumentId, hasClipboardElements, ... |
| `src/svgedit/packages/svgcanvas/core/coords.js` | remapElement, scalew, flipBoxCoordinate, remap, scaleh, ... |
| `src/svgedit/packages/svgcanvas/core/copy-elem.js` | copyElem |
| `src/svgedit/packages/svgcanvas/core/dataStorage.js` | remove, put, get, DataStorage, has |
| `src/svgedit/packages/svgcanvas/core/draw.js` | moveSelectedToLayer, setContext, identifyLayers, getLayerByName, copyElem, ... |
| `src/svgedit/packages/svgcanvas/core/elem-get-set.js` | setRectRadiusMethod, finalize, calcZoom, makeHyperlinkMethod, setDocumentTitleMethod, ... |
| `src/svgedit/packages/svgcanvas/core/event.js` | DOMMouseScrollEvent, mouseDownEvent, elementsAtPoint, dblClickEvent, mouseMoveEvent, ... |
| `src/svgedit/packages/svgcanvas/core/history.js` | elements, constructor, BatchCommand, beginUndoableChange, constructor, ... |
| `src/svgedit/packages/svgcanvas/core/json.js` | addSVGElementsFromJson, getJsonFromSvgElements |
| `src/svgedit/packages/svgcanvas/core/layer.js` | getOpacity, isLayer, appendChildren, addLayerClass, constructor |
| `src/svgedit/packages/svgcanvas/core/math.js` | normalizeRotationAngle, transformBox, isIdentity, getTransformList, getRotationTransformSummary, ... |
| `src/svgedit/packages/svgcanvas/core/namespaces.js` | getReverseNS |
| `src/svgedit/packages/svgcanvas/core/paint.js` | constructor, Paint |
| `src/svgedit/packages/svgcanvas/core/paste-elem.js` | runIdUpdatedExtensions, isEquivalent, checkIDs, collectReachableRoots, indexDependencies, ... |
| `src/svgedit/packages/svgcanvas/core/path-actions.js` | convertPath, mouseDown, smoothPolylineIntoPath, opencloseSubPath, deletePathNode, ... |
| `src/svgedit/packages/svgcanvas/core/path-method.js` | setSegType, selectPt, clear, movePts, setLinked, ... |
| `src/svgedit/packages/svgcanvas/core/path.js` | clearData, getRotVals, getPath_, init, setLinkControlPoints, ... |
| `src/svgedit/packages/svgcanvas/core/recalculate.js` | withStartTransform, getTransformedBBoxCenter, normalizeRetainedTransformList, transformListSignature, appendMatrixTransform, ... |
| `src/svgedit/packages/svgcanvas/core/sanitize.js` | sanitizeSvg |
| `src/svgedit/packages/svgcanvas/core/select.js` | reset, getRubberBandBox, constructor, requestSelector, updateGripCursors, ... |
| `src/svgedit/packages/svgcanvas/core/selected-elem.js` | sortfunction, moveToBottomSelectedElem, index, copySelectedElements, flipSelectedElements, ... |
| `src/svgedit/packages/svgcanvas/core/selection.js` | clearSelectionMethod, getTransformGeometryValues, getIntersectionListMethod, runExtensionsMethod, setRotationAngle, ... |
| `src/svgedit/packages/svgcanvas/core/svg-exec.js` | setUseDataMethod, exportPDF, svgCanvasToString, init, getIssues, ... |
| `src/svgedit/packages/svgcanvas/core/svgroot.js` | svgRootElement |
| `src/svgedit/packages/svgcanvas/core/text-actions.js` | TextActions, clear, mouseDown, select, setInputElem, ... |
| `src/svgedit/packages/svgcanvas/core/touch.js` | init, touchHandler |
| `src/svgedit/packages/svgcanvas/core/undo.js` | handleHistoryEvent, changeSelectedAttributeMethod, ffClone, changeSelectedAttributeNoUndoMethod |
| `src/svgedit/packages/svgcanvas/core/units.js` | convertUnit, convertAttrs, shortFloat, setUnitAttr, isValidUnit, ... |
| `src/svgedit/packages/svgcanvas/core/utilities.js` | getElement, toXml, dataURLToObjectURL, getCalc, getVisibleElements, ... |
| `src/svgedit/packages/svgcanvas/svgcanvas.js` | removeFromSelection, setUiStrings, clear, getSvgString, getWidth, ... |
| `src/svgedit/scripts/publish.mjs` | loadWorkspacePackagePaths, readJson, prompt, quoteArg, run, ... |
| `src/svgedit/scripts/run-e2e.mjs` | ensureBuild, getLatestMtime |
| `src/svgedit/scripts/version-bump.mjs` | main, updateWorkspaceDependencyVersions, expandWorkspaces, writeJson, loadPackages, ... |
| `src/svgedit/src/editor/ConfigObj.js` | loadFromURL, pref, load, regexEscape, setConfig, ... |
| `src/svgedit/src/editor/Editor.js` | cancelOverlays, runCallback, elementRenamed, selectNext, exportHandler, ... |
| `src/svgedit/src/editor/EditorStartup.js` | getHeight, getWidth, moveToLayer, init, unfocus, ... |
| `src/svgedit/src/editor/MainMenu.js` | hidePreferences, showDocProperties, MainMenu, showPreferences, constructor, ... |
| `src/svgedit/src/editor/Rulers.js` | display, updateRulers, manageScroll, constructor, Rulers |
| `src/svgedit/src/editor/components/PaintBox.js` | PaintBox, getPaint, update, setPaint, constructor |
| `src/svgedit/src/editor/components/jgraduate/ColorValuePicker.js` | validateKey |
| `src/svgedit/src/editor/components/jgraduate/Slider.js` | constructor, fireChangeEvents, bind, draw, Slider, ... |
| `src/svgedit/src/editor/components/jgraduate/jQuery.jGraduate.js` | onMatchCtrHandler, mkElem, xform, mkStop, onMouseDownGradCoords, ... |
| `src/svgedit/src/editor/components/jgraduate/jQuery.jPicker.js` | radioClicked, unbind, okClicked, initialize, cancelClicked, ... |
| `src/svgedit/src/editor/components/seButton.js` | observedAttributes, size, title, pressed, title, ... |
| `src/svgedit/src/editor/components/seColorPicker.js` | update, constructor, setJGraduateMethod, connectedCallback, type, ... |
| `src/svgedit/src/editor/components/seExplorerButton.js` | disabled, title, title, onClickHandler, createTemplate, ... |
| `src/svgedit/src/editor/components/seFlyingButton.js` | title, pressed, observedAttributes, title, pressed, ... |
| `src/svgedit/src/editor/components/seInput.js` | value, attributeChangedCallback, src, value, connectedCallback, ... |
| `src/svgedit/src/editor/components/seList.js` | closeDropdown, setDropdownListPosition, width, title, constructor, ... |
| `src/svgedit/src/editor/components/seListItem.js` | option, attributeChangedCallback, imgHeight, src, src, ... |
| `src/svgedit/src/editor/components/seMenu.js` | attributeChangedCallback, src, observedAttributes, label, SeMenu, ... |
| `src/svgedit/src/editor/components/seMenuItem.js` | src, SeMenuItem, constructor, attributeChangedCallback, src, ... |
| `src/svgedit/src/editor/components/sePalette.js` | showPopUp, constructor, connectedCallback, observedAttributes, hidePopUp, ... |
| `src/svgedit/src/editor/components/seSelect.js` | value, connectedCallback, height, label, width, ... |
| `src/svgedit/src/editor/components/seSpinInput.js` | label, label, value, size, src, ... |
| `src/svgedit/src/editor/components/seText.js` | title, title, observedAttributes, connectedCallback, attributeChangedCallback, ... |
| `src/svgedit/src/editor/components/seZoom.js` | constructor, SeZoom, initPopup, attributeChangedCallback, increment, ... |
| `src/svgedit/src/editor/contextmenu.js` | injectExtendedContextMenuItemsIntoDom, hasCustomHandler, getCustomHandler |
| `src/svgedit/src/editor/dialogs/cmenuDialog.js` | onMenuClickHandler, disablemenuitems, disableallmenu, disableallmenu, attributeChangedCallback, ... |
| `src/svgedit/src/editor/dialogs/cmenuLayersDialog.js` | init, attributeChangedCallback, observedAttributes, SeCMenuLayerDialog, onMenuOpenHandler, ... |
| `src/svgedit/src/editor/dialogs/editorPreferencesDialog.js` | observedAttributes, init, onSaveHandler, gridcolor, bgurl, ... |
| `src/svgedit/src/editor/dialogs/exportDialog.js` | constructor, init, observedAttributes, onChangeHandler, dialog, ... |
| `src/svgedit/src/editor/dialogs/imagePropertiesDialog.js` | init, height, onCancelHandler, embed, observedAttributes, ... |
| `src/svgedit/src/editor/dialogs/seAlertDialog.js` | seAlert |
| `src/svgedit/src/editor/dialogs/seConfirmDialog.js` | seConfirm |
| `src/svgedit/src/editor/dialogs/sePromptDialog.js` | constructor, close, observedAttributes, title, SePromptDialog, ... |
| `src/svgedit/src/editor/dialogs/svgSourceDialog.js` | applysec, onSaveHandler, observedAttributes, dialog, copysec, ... |
| `src/svgedit/src/editor/extensions/ext-code_editor/codeEditorUi.js` | hide, makeDraggable, init, apply, show, ... |
| `src/svgedit/src/editor/extensions/ext-code_editor/ext-code_editor.js` | callback, selectedChanged |
| `src/svgedit/src/editor/extensions/ext-connector/ext-connector.js` | elementChanged, mouseDown, toolButtonStateUpdate, showPanel, init, ... |
| `src/svgedit/src/editor/extensions/ext-eyedropper/ext-eyedropper.js` | addToHistory, resetCurrentStyle, cancelHandler, getStyle, loadExtensionTranslation, ... |
| `src/svgedit/src/editor/extensions/ext-grid/ext-grid.js` | updateGrid, init, zoomChanged, gridUpdate, callback, ... |
| `src/svgedit/src/editor/extensions/ext-helloworld/ext-helloworld.js` | callback |
| `src/svgedit/src/editor/extensions/ext-layer_view/ext-layer_view.js` | callback, layersChanged, clickLayerView, updateLayerView |
| `src/svgedit/src/editor/extensions/ext-markers/ext-markers.js` | init, elementChanged, colorChanged, showPanel, addMarker, ... |
| `src/svgedit/src/editor/extensions/ext-opensave/ext-opensave.js` | insertNewImage, callback, importImage, b64toBlob, init, ... |
| `src/svgedit/src/editor/extensions/ext-overview_window/dragmove/dragmove.js` | dragmove |
| `src/svgedit/src/editor/extensions/ext-overview_window/ext-overview_window.js` | onStart, init, updateViewBox, onEnd |
| `src/svgedit/src/editor/extensions/ext-panning/ext-panning.js` | insertAfter, callback |
| `src/svgedit/src/editor/extensions/ext-polystar/ext-polystar.js` | setAttr, callback, showPanel, addToHistory, mouseMove, ... |
| `src/svgedit/src/editor/extensions/ext-scada/ext-scada.js` | callback |
| `src/svgedit/src/editor/extensions/ext-server_opensave/ext-server_opensave.js` | callback, showMessage, loadServerFile, clickServerSave, showFileListDialog, ... |
| `src/svgedit/src/editor/extensions/ext-shapes/ext-shapes.js` | mouseDown |
| `src/svgedit/src/editor/extensions/ext-storage/ext-storage.js` | setSvgContentStorage, init, replaceStoragePrompt, expireCookie, removeStoragePrefCookie, ... |
| `src/svgedit/src/editor/extensions/ext-storage/storageDialog.js` | SeStorageDialog, dialog, constructor, observedAttributes, init, ... |
| `src/svgedit/src/editor/locale.js` | putLocale, t |
| `src/svgedit/src/editor/panels/BottomPanel.js` | multiselected, handleOpacity, BottomPanel, handleStrokeAttr, changeZoom, ... |
| `src/svgedit/src/editor/panels/LayersPanel.js` | toggleHighlightLayer, mergeLayer, newLayer, cloneLayer, layerRename, ... |
| `src/svgedit/src/editor/panels/LeftPanel.js` | dblclickZoom, clickSelect, add |
| `src/svgedit/src/editor/panels/TopPanel.js` | clickWireframe, changeRotationAngle, displayTool, hideTool, update, ... |
| `src/svgedit/src/editor/scada/scadaUi.js` | renderItems, renderForm, renderEmpty, save |
| `src/svgedit/src/editor/scada/tagBrowser.js` | onKey, runSearch, pick, distinct, g1Node, ... |
| `src/svgedit/src/editor/scada/testParser.js` | test |
| `src/svgedit/src/editor/scada/xsacParser.js` | serializeXSAC, parseXSAC |
| `src/svgedit/tests/e2e/fixtures.js` | test.page |
| `src/svgedit/tests/e2e/helpers.js` | dismissStorageDialog, clickCanvas, visitAndApproveStorage, selectEnglishAndSnap, openMainMenu, ... |
| `src/svgedit/tests/e2e/layers-panel.spec.js` | layerNames, toggleVisibilityFor |
| `src/svgedit/tests/e2e/unit/svgcore-history-draw.spec.js` | apply, unapply, makeParent, constructor, order, ... |
| `src/svgedit/tests/e2e/unit/svgcore-recalculate-extra.spec.js` | dataStorage.put, dataStorage.put, dataStorage.put, dataStorage.remove |
| `src/svgedit/tests/e2e/unit/svgcore-recalculate.spec.js` | dataStorage.put, dataStorage.remove |
| `src/svgedit/tests/e2e/unit/svgcore-remap-extra.spec.js` | dataStorage.put |
| `src/svgedit/tests/e2e/unit/svgcore-utilities.spec.js` | res.resetOrientation, create, addSvg, addSvg |
| `src/svgedit/tests/e2e/unit/svgcore.spec.js` | getElement, addSvg |
| `src/svgedit/tests/unit/blur-event.test.js` | createSvgCanvas |
| `src/svgedit/tests/unit/configobj.test.js` | storage.setItem |
| `src/svgedit/tests/unit/coords.test.js` | getDataStorage |
| `src/svgedit/tests/unit/draw.test.js` | createSVGElement, addOwnSpies |
| `src/svgedit/tests/unit/elem-get-set.test.js` | canvas.getResolution |
| `src/svgedit/tests/unit/event.test.js` | getCurrentLayer, canvas.$id, showGrips |
| `src/svgedit/tests/unit/flip-selected.test.js` | createSvgCanvas |
| `src/svgedit/tests/unit/history.test.js` | getHref, setHref |
| `src/svgedit/tests/unit/mainmenu.test.js` | default.$id |
| `src/svgedit/tests/unit/move-resize-undo.test.js` | findResizeGrip, fakeEvt, readAttrs, testTag, stringifyAttrs, ... |
| `src/svgedit/tests/unit/paint.test.js` | createRadial |
| `src/svgedit/tests/unit/paste-elem.test.js` | addGradient, addUse, createSvgCanvas, prepareUseConflict, addSymbol |
| `src/svgedit/tests/unit/path.test.js` | getMockContexts |
| `src/svgedit/tests/unit/recalculate.test.js` | setUp, setUpRect, setUpGroupWithRect, setUpTextWithTspan |
| `src/svgedit/tests/unit/rotation-recalc.test.js` | createSvgRect, readTransforms |
| `src/svgedit/tests/unit/rotation-toolbar.test.js` | readState, getVisualCenter |
| `src/svgedit/tests/unit/se-spin-input.test.js` | getTextInput, nextFrame, createSpinInput |
| `src/svgedit/tests/unit/select.test.js` | mockSvgCanvas.createSVGElement |
| `src/svgedit/tests/unit/selected-elem.test.js` | createSvgCanvas |
| `src/svgedit/tests/unit/setup-vitest.js` | removeItem, getItem, numberOfItems, parseLength, clear, ... |
| `src/svgedit/tests/unit/units.test.js` | getElement |
| `src/svgedit/tests/unit/utilities-bbox.test.js` | mockSvgCanvas.createSVGElement, mockCreateSVGElement, mockaddSVGElementsFromJson, mockPathActions.resetOrientation, calcBBox, ... |
| `src/svgedit/tests/unit/utilities-performance.test.js` | fillDocumentByCloningElement, mockCreateSVGElement, mockaddSVGElementsFromJson, mockPathActions.resetOrientation |
| `src/svgedit/tests/unit/utilities.test.js` | getBBoxOfElementAsPath, numFromAttr, calcBBox, mockCreateSVGElement, mockaddSVGElementsFromJson |
| `src/svgedit/vite.config.mjs` | plugins.generateBundle |
| `src/telegraf-listener/index.js` | updateConnectionStats, ProcessRedundancy |
| `src/updateUser/load-config.js` | getMongoConnectionOptions |

## Entry Points

- `src/svgedit/src/editor/EditorStartup.js::EditorStartup.init`
- `src/mqtt-sparkplug/sparkplug-client.js::SparkplugClient`
- `src/svgedit/src/editor/components/jgraduate/jQuery.jPicker.js::initialize`
- `src/svgedit/src/editor/extensions/ext-overview_window/ext-overview_window.js::init@13`
- `src/svgedit/packages/svgcanvas/core/path-actions.js::PathActions.mouseDown`

## Connected Communities

- **lib/sage +9 dirs** (78 cross-edges)
- **app/services +8 dirs** (36 cross-edges)
- **svgcanvas/core +5 dirs** (20 cross-edges)
- **components/jgraduate** (17 cross-edges)
- **demo_simul +6 dirs** (14 cross-edges)
- **components/jgraduate +2 dirs** (11 cross-edges)
- **app/controllers +4 dirs** (10 cross-edges)
- **OPC-UA-Server +1 dirs** (9 cross-edges)
- **svgcanvas/core · Drawing** (9 cross-edges)
- **extensions/ext-connector** (4 cross-edges)
- **. +5 dirs** (4 cross-edges)
- **packages/svgcanvas** (4 cross-edges)
- **src/lib +3 dirs** (4 cross-edges)
- **editor/panels · updateLeftPanel** (3 cross-edges)
- **services/process-manager +4 dirs** (3 cross-edges)
- **n8n-client · ok** (2 cross-edges)
- **iec61850/iec61850_client +27 dirs** (2 cross-edges)
- **svgedit/scripts · chooseVersion** (1 cross-edges)
- **tests/unit +2 dirs** (1 cross-edges)
- **mongowr +1 dirs** (1 cross-edges)
- **services/process-manager · ctl** (1 cross-edges)
- **n8n-client · pushIntegritySnapshot** (1 cross-edges)
- **camera-onvif · startCamera** (1 cross-edges)
- **svgedit/scripts · runPackageCommand** (1 cross-edges)
- **services/process-manager · status** (1 cross-edges)
- **server_realtime_auth · getCurrentRights** (1 cross-edges)
- **OPC-UA-Server · checkWrites** (1 cross-edges)
- **archive/untested-embedded-api · constructor** (1 cross-edges)
- **server_realtime_auth · requireAdmin** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-701")
explore(operation:"context", task:"understand svgcanvas/core +74 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/svgedit/src/editor/EditorStartup.js::EditorStartup.init"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
