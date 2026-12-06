---
name: gortex-svgcanvas-core-73-dirs
description: "Work in the svgcanvas/core +73 dirs area — 1795 symbols across 238 files (93% cohesion)"
---

# svgcanvas/core +73 dirs

1795 symbols | 238 files | 93% cohesion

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
- `src/AdminUI/src/lib/roleRights.js`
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
- `src/cs_data_processor/alarmlist.js`
- `src/cs_data_processor/commstatus.test.js`
- `src/cs_data_processor/limits.js`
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
- `src/mongowr/redundancy.js`
- `src/mongowr/udp-auth.js`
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
| `` | endsWith, insertBefore, split, trim, slice, ... |
| `docs/check-links.mjs` | exclude, slugs |
| `docs/sync-index.mjs` | read, fail, slugsOf, checkLinks |
| `src/AdminUI/src/components/AlarmsViewerPage.vue` | copyGrid |
| `src/AdminUI/src/components/EventsViewerPage.vue` | copyGrid |
| `src/AdminUI/src/components/TabularViewerPage.vue` | copyGrid |
| `src/AdminUI/src/lib/navItems.js` | allowed, visibleGroups |
| `src/AdminUI/src/lib/opcClient.js` | buildContentFilter, eq |
| `src/AdminUI/src/lib/roleRights.js` | concat, effectiveRights |
| `src/AdminUI/src/lib/sage/sageAlarmBox.js` | escapeHtml, hide, dispose, constructor, AlarmBoxPanel, ... |
| `src/AdminUI/src/lib/sage/sageCharts.js` | injectChart |
| `src/AdminUI/src/lib/sage/sageEngine.js` | parse, computeInitialZoom, updatePlot, RemoveAnimate, highlight, ... |
| `src/AdminUI/src/lib/sage/sageJson.js` | own, atIndex, walkJson, parseJsonRef |
| `src/AdminUI/src/lib/sage/sagePinned.js` | render, ensure, rowStyle, toggle, applyCollapsed, ... |
| `src/AdminUI/src/lib/sage/sagePreview.js` | constructor, ensure, PreviewOverlay, dispose, hide |
| `src/AdminUI/src/lib/sage/sageStr.js` | parseStrRef |
| `src/AdminUI/src/lib/sage/sageVega.js` | injectVega |
| `src/AdminUI/src/lib/screenList.js` | screenUrl, listDisplaysFromServer, fileName, userDisplayList, parseOptionHtml, ... |
| `src/AdminUI/src/lib/viewerHelpers.js` | copyRowsToClipboard |
| `src/AdminUI/src/lib/viewersConfig.js` | readGlobalOverrides, loadLegacyConfigScript, loadViewersConfig |
| `src/OPC-UA-Server/historian.js` | getPool, readRange, buildPgPoolConfig, readRange |
| `src/OPC-UA-Server/index.js` | updateConnectionStats, getConnections, variantToCommandValue |
| `src/OPC-UA-Server/load-config.js` | getMongoConnectionOptions |
| `src/OPC-UA-Server/secevents.js` | seed, Throttle, allow, onRequest, bindBuilder, ... |
| `src/OPC-UA-Server/test-history.js` | backend.readRange, hr |
| `src/alarm_beep/load-config.js` | getMongoConnectionOptions, LoadConfig |
| `src/backup-mongo/load-config.js` | getMongoConnectionOptions, LoadConfig |
| `src/camera-onvif/index.js` | startSnapshotTimer, processCommand, parseFfmpegOptions, resolveFfmpegPath, fetchWithAuth, ... |
| `src/camera-onvif/load-config.js` | LoadConfig, getMongoConnectionOptions |
| `src/camera-onvif/redundancy.js` | ProcessStateIsActive, Start, ProcessRedundancy |
| `src/carbone-reports/load-config.js` | LoadConfig, getMongoConnectionOptions |
| `src/config_server_for_excel/index.js` | toMongoDouble, toMongoObj, toMongoBoolean, toMongoDoubleOrString, route handler |
| `src/config_server_for_excel/load-config.js` | LoadConfig, getMongoConnectionOptions |
| `src/cs_data_processor/alarmlist.js` | digitalAlarmText |
| `src/cs_data_processor/commstatus.test.js` | byTag |
| `src/cs_data_processor/limits.js` | alarmRangeOf, limitLevel, hasLimits, limitOf |
| `src/cs_data_processor/load-config.js` | LoadConfig, getMongoConnectionOptions |
| `src/cs_data_processor/metrics.js` | reset, setConfig, statsDocument, snapshot, formatPrometheus, ... |
| `src/cs_data_processor/redundancy.js` | Start, ProcessRedundancy |
| `src/custom-developments/advanced_dashboard/src/components/ui/chart-tooltip.tsx` | ChartTooltipProps, TooltipRow |
| `src/custom-developments/advanced_dashboard/src/components/ui/segmented.tsx` | SegmentedProps, SegmentedOption |
| `src/custom-developments/basic_bargraph/src/layouts/Layout.astro` | Props |
| `src/demo_simul/load-config.js` | getMongoConnectionOptions, LoadConfig |
| `src/demo_simul/power-model.js` | getBay, bayKindOf, parseTag, parseKv, snapshot |
| `src/demo_simul/sim-config.js` | LoadSimConfig, parseBool |
| `src/grafana_alert2event/grafana_alert2event.js` | extractAlerts, basicAuth, validateCredentials |
| `src/mongofw/customized_module.js` | closeStreams |
| `src/mongowr/customized_module.js` | toSecEventOperation, applyPoint, active, decodePackets, loadPending, ... |
| `src/mongowr/redundancy.js` | ProcessStateIsActive |
| `src/mongowr/udp-auth.js` | isFresh, verifyPacket |
| `src/mqtt-sparkplug/auto-tag.js` | NewTag, refreshAutoKey, isDuplicateId, AutoCreateTag, GetAutoKeyInitialValue |
| `src/mqtt-sparkplug/cast.js` | castSparkplugValue |
| `src/mqtt-sparkplug/index.js` | saveAsFile, ProcessDeviceCommand, getDeviceBirthPayload, publishBirths, requestRebirth, ... |
| `src/mqtt-sparkplug/load-config.js` | getMongoConnectionOptions, LoadConfig |
| `src/mqtt-sparkplug/redundancy.js` | ProcessRedundancy, ProcessStateIsActive, Start |
| `src/mqtt-sparkplug/sparkplug-client.js` | StateSession, DatatypeRegistry, getRequiredProperty, normalizeDataSet, normalizeDataSets, ... |
| `src/mqtt-sparkplug/sparkplug-utils.js` | opcUaStatusIsBad, valid, toNumber, parseCommandAddress, nextSeq, ... |
| `src/n8n-client/filters.js` | ParseFilters |
| `src/n8n-client/http-listener.js` | StartListener, route handler, express, clientIp, route handler |
| `src/n8n-client/index.js` | startInboundListener, allocKey, isActive |
| `src/n8n-client/load-config.js` | LoadConfig, getMongoConnectionOptions |
| `src/n8n-client/redundancy.js` | Start, ProcessRedundancy |
| `src/n8n-client/tags-creation.js` | numericValue, GetAutoKeyInitialValue, NewTag, SourceDataUpdate |
| `src/n8n-client/test/self-test.js` | rt.insertOne |
| `src/n8n-client/webhook-push.js` | WebhookPusher, constructor, queueSizes, _drain, stop, ... |
| `src/process_pg_sql/index.js` | password, pgpassLookup, listFiles, done, isRetryable |
| `src/server_realtime_auth/app/controllers/auth.controller.js` | spawnPlatformScript, signinFailed, purgeSigninFailures, failed, isFilterScalar, ... |
| `src/server_realtime_auth/app/controllers/cimEms.controller.js` | sanitizeBinding, startsLikeZip |
| `src/server_realtime_auth/app/models/double.js` | constructor |
| `src/server_realtime_auth/app/routes/user.routes.js` | escapeHtml, route handler, customDevContentPath, displayGuard, customDevInfo, ... |
| `src/server_realtime_auth/app/services/alarm-list.js` | escapeRegex |
| `src/server_realtime_auth/app/services/cim-ems-env.js` | cimDir, interpreter, installCommand, check, onData, ... |
| `src/server_realtime_auth/app/services/command-guard.js` | canSeeCommand |
| `src/server_realtime_auth/app/services/mcp-settings.js` | checkAdminUser, validBind, buildUpdate, validHost, validUrl |
| `src/server_realtime_auth/app/services/process-manager/driver-catalog.js` | listDriverNames |
| `src/server_realtime_auth/app/services/process-manager/exec.js` | constructor, ProcessError |
| `src/server_realtime_auth/app/services/process-manager/paths.js` | managedSupervisorDir |
| `src/server_realtime_auth/app/services/process-manager/supervisor.js` | parseStatus, listManagedServiceNames, quoteArg, renderIni |
| `src/server_realtime_auth/app/services/process-manager/winsw.js` | parseScState, parseScBinary, parseScStartType, buildXml, xmlEscape |
| `src/server_realtime_auth/app/services/sec-events.js` | escapeRegex, listSecEvents |
| `src/server_realtime_auth/app/services/user-rights.js` | getCurrentRights, ensureRevokedIndex, nativeDb, revokedExpiry, storeRevoked, ... |
| `src/server_realtime_auth/graphql-server.js` | Query.tagsCount, Query.getTagsByGroup1, containsRegex, buildTagQuery, fragmentDepth, ... |
| `src/server_realtime_auth/index.js` | ensureUniqueNameIndexes, isFieldName, queryJSON, getFileApi, str, ... |
| `src/server_realtime_auth/load-config.js` | LoadConfig, getMongoConnectionOptions |
| `src/server_realtime_auth/pg-pool.js` | msFromEnv |
| `src/server_realtime_auth/proxy-utils.js` | createSupervisorProxy, withMountedUrl, attachProxyUpgrade, mountPathFilter, attachLogioUpgrade, ... |
| `src/server_realtime_auth/userActionsQueue.js` | UserActionsQueue.peekMany, redact, isPlainObject |
| `src/svgedit/archive/screencasts/svgopen2010/script.js` | _makeCounter, _runAutos, toggleCounter, toggleTransitions, _makeBuildList, ... |
| `src/svgedit/archive/untested-embedded-api/embedapi.js` | messageListener |
| `src/svgedit/archive/untested-extensions/ext-arrows/ext-arrows.js` | setArrow, colorChanged, loadExtensionTranslation, unsetArrowNonce, selectedChanged, ... |
| `src/svgedit/archive/untested-extensions/ext-closepath/ext-closepath.js` | loadExtensionTranslation, init |
| `src/svgedit/archive/untested-extensions/ext-foreignobject/ext-foreignobject.js` | mouseDown, loadExtensionTranslation, init, toggleSourceButtons, events.click, ... |
| `src/svgedit/archive/untested-extensions/ext-imagelib/ext-imagelib.js` | loadExtensionTranslation, onMessage, insertAfter, toggleMultiLoop, importImage, ... |
| `src/svgedit/archive/untested-extensions/ext-imagelib/index.js` | post |
| `src/svgedit/archive/untested-extensions/ext-imagelib/openclipart.js` | post, queryLink, $custom.$submit, processResults, $on.click |
| `src/svgedit/archive/untested-extensions/ext-mathjax/ext-mathjax.js` | events.click, callback, init, saveMath, loadExtensionTranslation |
| `src/svgedit/archive/untested-extensions/ext-placemark/ext-placemark.js` | getLinked, addMarkerButtons, selectedChanged, events.change, addMarker, ... |
| `src/svgedit/archive/untested-extensions/ext-server_moinsave/ext-server_moinsave.js` | loadExtensionTranslation, init, save |
| `src/svgedit/archive/untested-extensions/ext-server_opensave/ext-server_opensave.js` | rebuildInput, save, exportPDF, loadExtensionTranslation, exportImage, ... |
| `src/svgedit/archive/untested-extensions/ext-webappfind/ext-webappfind.js` | loadExtensionTranslation, init |
| `src/svgedit/archive/untested-extensions/ext-xdomain-messaging/ext-xdomain-messaging.js` | init |
| `src/svgedit/archive/untested-extensions/extensions/ext-opensave/ext-opensave.js` | open, save |
| `src/svgedit/packages/react-test/src/index.js` | callback |
| `src/svgedit/packages/svgcanvas/common/browser.js` | isWebkit, isWebkit, isChrome, BrowserDetector, isChrome, ... |
| `src/svgedit/packages/svgcanvas/common/logger.js` | debug, error, formatMessage, warn, info |
| `src/svgedit/packages/svgcanvas/common/util.js` | findPos, selectorMatcher.tag, isObject, mergeDeep, getMatcherFn, ... |
| `src/svgedit/packages/svgcanvas/core/blur-event.js` | setBlurOffsets, getFeGaussianBlurElem, setBlurNoUndo, setBlur, finishChange |
| `src/svgedit/packages/svgcanvas/core/clear.js` | clearSvgContentElementInit |
| `src/svgedit/packages/svgcanvas/core/clipboard.js` | isInsideSelection, normalizeClipboardData, createClipboardPayload, hasClipboardElements, addReference, ... |
| `src/svgedit/packages/svgcanvas/core/coords.js` | remap, flipAttributeInBoxUnits, scalew, scaleh, remapElement, ... |
| `src/svgedit/packages/svgcanvas/core/copy-elem.js` | copyElem |
| `src/svgedit/packages/svgcanvas/core/dataStorage.js` | remove, get, has, put, DataStorage |
| `src/svgedit/packages/svgcanvas/core/draw.js` | moveSelectedToLayer, getLayerOpacity, getCurrentLayer, identifyLayers, getId, ... |
| `src/svgedit/packages/svgcanvas/core/elem-get-set.js` | setSegTypeMethod, setGradientMethod, setRectRadiusMethod, getResolutionMethod, addNonG, ... |
| `src/svgedit/packages/svgcanvas/core/event.js` | mouseUpEvent, DOMMouseScrollEvent, dblClickEvent, init, getBsplinePoint, ... |
| `src/svgedit/packages/svgcanvas/core/history.js` | MoveElementCommand, apply, getNextRedoCommandText, elements, constructor, ... |
| `src/svgedit/packages/svgcanvas/core/json.js` | addSVGElementsFromJson, getJsonFromSvgElements |
| `src/svgedit/packages/svgcanvas/core/layer.js` | appendChildren, isLayer, getOpacity, addLayerClass, constructor |
| `src/svgedit/packages/svgcanvas/core/math.js` | snapToAngle, getTransformList, matrixMultiply, hasMatrixTransform, normalizeRotationAngle, ... |
| `src/svgedit/packages/svgcanvas/core/namespaces.js` | getReverseNS |
| `src/svgedit/packages/svgcanvas/core/paint.js` | Paint, constructor |
| `src/svgedit/packages/svgcanvas/core/paste-elem.js` | collectReachableRoots, checkIDs, remapReferences, createFreshIdMap, createEquivalenceChecker, ... |
| `src/svgedit/packages/svgcanvas/core/path-actions.js` | toEditMode, select, pathDSegment, PathActions, opencloseSubPath, ... |
| `src/svgedit/packages/svgcanvas/core/path-method.js` | constructor, movePts, appendItem, move, addCtrlGripMethod, ... |
| `src/svgedit/packages/svgcanvas/core/path.js` | replacePathSeg, clearData, getRotVals, setUiStrings, setLinkControlPoints, ... |
| `src/svgedit/packages/svgcanvas/core/recalculate.js` | withStartTransform, normalizeRetainedTransformList, transformListSignature, elementTransformStateSignature, bakeTransformsIntoAttributes, ... |
| `src/svgedit/packages/svgcanvas/core/sanitize.js` | sanitizeSvg |
| `src/svgedit/packages/svgcanvas/core/select.js` | requestSelector, releaseSelector, showGrips, updateGripCursors, getRubberBandBox, ... |
| `src/svgedit/packages/svgcanvas/core/selected-elem.js` | updateCanvas, cycleElement, moveToTopSelectedElem, moveSelectedElements, groupSelectedElements, ... |
| `src/svgedit/packages/svgcanvas/core/selection.js` | addToSelectionMethod, groupSvgElem, clearSelectionMethod, getVisibleElementsAndBBoxes, getMouseTargetMethod, ... |
| `src/svgedit/packages/svgcanvas/core/svg-exec.js` | embedImage, onExportComplete, exportPDF, svgCanvasToString, getNum, ... |
| `src/svgedit/packages/svgcanvas/core/svgroot.js` | svgRootElement |
| `src/svgedit/packages/svgcanvas/core/text-actions.js` | toEditMode, init, init, setInputElem, mouseUp, ... |
| `src/svgedit/packages/svgcanvas/core/touch.js` | init, touchHandler |
| `src/svgedit/packages/svgcanvas/core/undo.js` | changeSelectedAttributeNoUndoMethod, ffClone, changeSelectedAttributeMethod, handleHistoryEvent |
| `src/svgedit/packages/svgcanvas/core/units.js` | convertUnit, isValidUnit, setUnitAttr, convertAttrs, getTypeMap, ... |
| `src/svgedit/packages/svgcanvas/core/utilities.js` | getElement, getHref, createObjectURL, getUrlFromAttr, walkTreePost, ... |
| `src/svgedit/packages/svgcanvas/svgcanvas.js` | getOffset, hasClipboardData, restoreRefElements, constructor, initializeSvgCanvasMethods, ... |
| `src/svgedit/scripts/publish.mjs` | expandWorkspaces, main, loadWorkspacePackagePaths, run, quoteArg, ... |
| `src/svgedit/scripts/run-e2e.mjs` | getLatestMtime, ensureBuild |
| `src/svgedit/scripts/version-bump.mjs` | loadPackages, updateWorkspaceDependencyVersions, readJson, writeJson, main, ... |
| `src/svgedit/src/editor/ConfigObj.js` | extendOrAdd, ConfigObj, regexEscape, loadContentAndPrefs, setupCurConfig, ... |
| `src/svgedit/src/editor/Editor.js` | setBackground, elementChanged, fn, updateCanvas, hideSourceEditor, ... |
| `src/svgedit/src/editor/EditorStartup.js` | getWidth, readySignal, modeListener, EditorStartup, moveToLayer, ... |
| `src/svgedit/src/editor/MainMenu.js` | constructor, clickExport, showDocProperties, showPreferences, saveDocProperties, ... |
| `src/svgedit/src/editor/Rulers.js` | display, manageScroll, constructor, updateRulers, Rulers |
| `src/svgedit/src/editor/components/PaintBox.js` | getPaint, constructor, setPaint, update, PaintBox |
| `src/svgedit/src/editor/components/jgraduate/ColorValuePicker.js` | validateKey |
| `src/svgedit/src/editor/components/jgraduate/Slider.js` | fireChangeEvents, unbind, Slider, constructor, draw, ... |
| `src/svgedit/src/editor/components/jgraduate/jQuery.jGraduate.js` | onMatchCtrHandler, mkStop, selectStop, dragColor, remDrags, ... |
| `src/svgedit/src/editor/components/jgraduate/jQuery.jPicker.js` | ColorMethods.validateHex, show, removeIFrame, ColorMethods.hexToInt, setImg, ... |
| `src/svgedit/src/editor/components/seButton.js` | size, title, disabled, ToolButton, pressed, ... |
| `src/svgedit/src/editor/components/seColorPicker.js` | observedAttributes, setPaint, attributeChangedCallback, jGraduateMethodAsync, src, ... |
| `src/svgedit/src/editor/components/seExplorerButton.js` | updateLib, constructor, pressed, title, pressed, ... |
| `src/svgedit/src/editor/components/seFlyingButton.js` | opened, constructor, connectedCallback, createTemplate, FlyingButton, ... |
| `src/svgedit/src/editor/components/seInput.js` | constructor, label, SEInput, size, title, ... |
| `src/svgedit/src/editor/components/seList.js` | constructor, height, closeDropdown, setDropdownListPosition, SeList, ... |
| `src/svgedit/src/editor/components/seListItem.js` | title, attributeChangedCallback, imgHeight, option, src, ... |
| `src/svgedit/src/editor/components/seMenu.js` | label, attributeChangedCallback, label, src, src, ... |
| `src/svgedit/src/editor/components/seMenuItem.js` | SeMenuItem, observedAttributes, connectedCallback, label, src, ... |
| `src/svgedit/src/editor/components/sePalette.js` | hidePopUp, attributeChangedCallback, connectedCallback, observedAttributes, clickCb, ... |
| `src/svgedit/src/editor/components/seSelect.js` | disabled, width, observedAttributes, value, label, ... |
| `src/svgedit/src/editor/components/seSpinInput.js` | SESpinInput, title, size, size, value, ... |
| `src/svgedit/src/editor/components/seText.js` | value, constructor, value, title, title, ... |
| `src/svgedit/src/editor/components/seZoom.js` | increment, handleKeyDown, handleMouseDown, value, value, ... |
| `src/svgedit/src/editor/contextmenu.js` | getCustomHandler, hasCustomHandler, injectExtendedContextMenuItemsIntoDom |
| `src/svgedit/src/editor/dialogs/cmenuDialog.js` | constructor, observedAttributes, onMenuCloseHandler, disablemenuitems, disableallmenu, ... |
| `src/svgedit/src/editor/dialogs/cmenuLayersDialog.js` | value, observedAttributes, value, constructor, connectedCallback, ... |
| `src/svgedit/src/editor/dialogs/editorPreferencesDialog.js` | dialog, dialog, bgurl, gridsnappingon, gridsnappingstep, ... |
| `src/svgedit/src/editor/dialogs/exportDialog.js` | observedAttributes, onSubmitHandler, init, connectedCallback, SeExportDialog, ... |
| `src/svgedit/src/editor/dialogs/imagePropertiesDialog.js` | observedAttributes, connectedCallback, title, attributeChangedCallback, onCancelHandler, ... |
| `src/svgedit/src/editor/dialogs/seAlertDialog.js` | seAlert |
| `src/svgedit/src/editor/dialogs/seConfirmDialog.js` | seConfirm |
| `src/svgedit/src/editor/dialogs/sePromptDialog.js` | title, close, SePromptDialog, constructor, attributeChangedCallback, ... |
| `src/svgedit/src/editor/dialogs/svgSourceDialog.js` | init, applysec, value, constructor, dialog, ... |
| `src/svgedit/src/editor/extensions/ext-code_editor/codeEditorUi.js` | show, updateFromSelection, CodeEditorUI, makeDraggable, apply, ... |
| `src/svgedit/src/editor/extensions/ext-code_editor/ext-code_editor.js` | selectedChanged, callback |
| `src/svgedit/src/editor/extensions/ext-connector/ext-connector.js` | showPanel, elementChanged, IDsUpdated, mouseDown, reset, ... |
| `src/svgedit/src/editor/extensions/ext-eyedropper/ext-eyedropper.js` | addToHistory, init, loadExtensionTranslation, getStyle, resetCurrentStyle, ... |
| `src/svgedit/src/editor/extensions/ext-grid/ext-grid.js` | gridUpdate, zoomChanged, loadExtensionTranslation, init, callback, ... |
| `src/svgedit/src/editor/extensions/ext-helloworld/ext-helloworld.js` | callback |
| `src/svgedit/src/editor/extensions/ext-layer_view/ext-layer_view.js` | callback, layersChanged, updateLayerView, clickLayerView |
| `src/svgedit/src/editor/extensions/ext-markers/ext-markers.js` | callback, setMarker, updateReferences, showPanel, colorChanged, ... |
| `src/svgedit/src/editor/extensions/ext-opensave/ext-opensave.js` | resetFileInput, importImage, callback, insertNewImage, init, ... |
| `src/svgedit/src/editor/extensions/ext-overview_window/dragmove/dragmove.js` | dragmove |
| `src/svgedit/src/editor/extensions/ext-overview_window/ext-overview_window.js` | onEnd, updateViewBox, onStart, init |
| `src/svgedit/src/editor/extensions/ext-panning/ext-panning.js` | insertAfter, callback |
| `src/svgedit/src/editor/extensions/ext-polystar/ext-polystar.js` | showPanel, selectedChanged, mouseUp, setAttr, mouseMove, ... |
| `src/svgedit/src/editor/extensions/ext-scada/ext-scada.js` | callback |
| `src/svgedit/src/editor/extensions/ext-server_opensave/ext-server_opensave.js` | showFileListDialog, clickServerOpen, showMessage, loadServerFile, callback, ... |
| `src/svgedit/src/editor/extensions/ext-shapes/ext-shapes.js` | mouseDown |
| `src/svgedit/src/editor/extensions/ext-storage/ext-storage.js` | setSvgContentStorage, init, removeStoragePrefCookie, callback, setupBeforeUnloadListener, ... |
| `src/svgedit/src/editor/extensions/ext-storage/storageDialog.js` | onSubmitHandler, dialog, observedAttributes, dialog, attributeChangedCallback, ... |
| `src/svgedit/src/editor/locale.js` | putLocale, t |
| `src/svgedit/src/editor/panels/BottomPanel.js` | handleStrokeAttr, selectedElement, init, multiselected, updateToolButtonState, ... |
| `src/svgedit/src/editor/panels/LayersPanel.js` | cloneLayer, init, index, toggleHighlightLayer, newLayer, ... |
| `src/svgedit/src/editor/panels/LeftPanel.js` | clickSelect, add, dblclickZoom |
| `src/svgedit/src/editor/panels/TopPanel.js` | updateValue, showSourceEditor, hideTool, update, togglePathEditMode, ... |
| `src/svgedit/src/editor/scada/scadaUi.js` | renderEmpty, renderForm, end, save, ScadaUI, ... |
| `src/svgedit/src/editor/scada/tagBrowser.js` | close, $, filterRegex, highlight, showGroup, ... |
| `src/svgedit/src/editor/scada/testParser.js` | test |
| `src/svgedit/src/editor/scada/xsacParser.js` | serializeXSAC, parseXSAC |
| `src/svgedit/tests/e2e/fixtures.js` | test.page |
| `src/svgedit/tests/e2e/helpers.js` | clickCanvas, visitAndApproveStorage, dismissStorageDialog, setSvgSource, selectEnglishAndSnap, ... |
| `src/svgedit/tests/e2e/layers-panel.spec.js` | toggleVisibilityFor, layerNames |
| `src/svgedit/tests/e2e/unit/svgcore-history-draw.spec.js` | elements, TextCommand, apply, order, makeParent, ... |
| `src/svgedit/tests/e2e/unit/svgcore-recalculate-extra.spec.js` | dataStorage.put, dataStorage.remove, dataStorage.put, dataStorage.put |
| `src/svgedit/tests/e2e/unit/svgcore-recalculate.spec.js` | dataStorage.put, dataStorage.remove |
| `src/svgedit/tests/e2e/unit/svgcore-remap-extra.spec.js` | dataStorage.put |
| `src/svgedit/tests/e2e/unit/svgcore-utilities.spec.js` | addSvg, addSvg, create, res.resetOrientation |
| `src/svgedit/tests/e2e/unit/svgcore.spec.js` | addSvg, getElement |
| `src/svgedit/tests/unit/blur-event.test.js` | createSvgCanvas |
| `src/svgedit/tests/unit/configobj.test.js` | storage.setItem |
| `src/svgedit/tests/unit/coords.test.js` | getDataStorage |
| `src/svgedit/tests/unit/draw.test.js` | createSVGElement, addOwnSpies |
| `src/svgedit/tests/unit/elem-get-set.test.js` | canvas.getResolution |
| `src/svgedit/tests/unit/event.test.js` | showGrips, getCurrentLayer, canvas.$id |
| `src/svgedit/tests/unit/flip-selected.test.js` | createSvgCanvas |
| `src/svgedit/tests/unit/history.test.js` | setHref, getHref |
| `src/svgedit/tests/unit/mainmenu.test.js` | default.$id |
| `src/svgedit/tests/unit/move-resize-undo.test.js` | fakeEvt, readAttrs, stringifyAttrs, findResizeGrip, testResizeOnly, ... |
| `src/svgedit/tests/unit/paint.test.js` | createRadial |
| `src/svgedit/tests/unit/paste-elem.test.js` | prepareUseConflict, addUse, addGradient, createSvgCanvas, addSymbol |
| `src/svgedit/tests/unit/path.test.js` | getMockContexts |
| `src/svgedit/tests/unit/recalculate.test.js` | setUpTextWithTspan, setUpGroupWithRect, setUp, setUpRect |
| `src/svgedit/tests/unit/rotation-recalc.test.js` | createSvgRect, readTransforms |
| `src/svgedit/tests/unit/rotation-toolbar.test.js` | readState, getVisualCenter |
| `src/svgedit/tests/unit/se-spin-input.test.js` | getTextInput, createSpinInput, nextFrame |
| `src/svgedit/tests/unit/select.test.js` | mockSvgCanvas.createSVGElement |
| `src/svgedit/tests/unit/selected-elem.test.js` | createSvgCanvas |
| `src/svgedit/tests/unit/setup-vitest.js` | initialize, parsePoints, clear, SVGTransformListPolyfill, insertItemBefore, ... |
| `src/svgedit/tests/unit/units.test.js` | getElement |
| `src/svgedit/tests/unit/utilities-bbox.test.js` | mockSvgCanvas.createSVGElement, mockaddSVGElementsFromJson, mockPathActions.resetOrientation, numFromAttr, calcBBox, ... |
| `src/svgedit/tests/unit/utilities-performance.test.js` | mockaddSVGElementsFromJson, mockPathActions.resetOrientation, fillDocumentByCloningElement, mockCreateSVGElement |
| `src/svgedit/tests/unit/utilities.test.js` | getBBoxOfElementAsPath, numFromAttr, mockCreateSVGElement, calcBBox, mockaddSVGElementsFromJson |
| `src/svgedit/vite.config.mjs` | plugins.generateBundle |
| `src/telegraf-listener/index.js` | ProcessRedundancy, updateConnectionStats |
| `src/updateUser/load-config.js` | getMongoConnectionOptions |

## Entry Points

- `src/svgedit/src/editor/EditorStartup.js::EditorStartup.init`
- `src/mqtt-sparkplug/sparkplug-client.js::SparkplugClient`
- `src/svgedit/src/editor/components/jgraduate/jQuery.jPicker.js::initialize`
- `src/svgedit/src/editor/extensions/ext-overview_window/ext-overview_window.js::init@13`
- `src/svgedit/packages/svgcanvas/core/path-actions.js::PathActions.mouseDown`

## Connected Communities

- **lib/sage +9 dirs** (77 cross-edges)
- **app/services +7 dirs** (35 cross-edges)
- **components/jgraduate** (17 cross-edges)
- **demo_simul +6 dirs** (16 cross-edges)
- **components/jgraduate +2 dirs** (11 cross-edges)
- **svgcanvas/core · Drawing** (9 cross-edges)
- **app/controllers +5 dirs** (9 cross-edges)
- **OPC-UA-Server +1 dirs** (9 cross-edges)
- **svgcanvas/core · getChangedTextElements** (7 cross-edges)
- **services/process-manager +4 dirs** (5 cross-edges)
- **extensions/ext-connector** (4 cross-edges)
- **packages/svgcanvas** (4 cross-edges)
- **. +5 dirs** (4 cross-edges)
- **src/lib +3 dirs** (4 cross-edges)
- **editor/panels · updateLeftPanel** (3 cross-edges)
- **n8n-client · ok** (2 cross-edges)
- **internal/serverapp +30 dirs** (2 cross-edges)
- **n8n-client · pushIntegritySnapshot** (1 cross-edges)
- **svgedit/scripts · chooseVersion** (1 cross-edges)
- **services/process-manager · status** (1 cross-edges)
- **camera-onvif · startCamera** (1 cross-edges)
- **svgedit/scripts · runPackageCommand** (1 cross-edges)
- **server_realtime_auth · getCurrentRights** (1 cross-edges)
- **tests/unit +2 dirs** (1 cross-edges)
- **server_realtime_auth · requireAdmin** (1 cross-edges)
- **services/process-manager · ctl** (1 cross-edges)
- **archive/untested-embedded-api · constructor** (1 cross-edges)
- **OPC-UA-Server · checkWrites** (1 cross-edges)

## How to Explore

```
analyze(operation:"communities", id:"community-695")
explore(operation:"context", task:"understand svgcanvas/core +73 dirs", format:"gcx")
relations(operation:"usages", target:{symbol:"src/svgedit/src/editor/EditorStartup.js::EditorStartup.init"}, format:"gcx")
```

_`format: "gcx"` returns the [GCX1 compact wire format](../../docs/wire-format.md) — round-trippable, ~27% fewer tokens than JSON. Drop it for JSON output; agents using `@gortex/wire` or the Go `github.com/gortexhq/gcx-go` package decode either._
