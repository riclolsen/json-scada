/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

import { McpServer, createMcpHandler } from "@modelcontextprotocol/server";
import { serveStdio } from "@modelcontextprotocol/server/stdio";
import {
  toNodeHandler,
  hostHeaderValidation,
  originValidation,
  localhostHostValidation,
  localhostOriginValidation,
} from "@modelcontextprotocol/node";
import { createServer } from "node:http";
import { registerPointsTools } from "./tools/points.js";
import { registerCommandsTools } from "./tools/commands.js";
import { registerCollectionsTools } from "./tools/collections.js";
import { registerInspectTools } from "./tools/inspect.js";
import { registerHistoryTools } from "./tools/history.js";
import { registerPostgresViewTools } from "./tools/postgres-views.js";
import { registerDataModelTools } from "./tools/data-models.js";
import { pgConnectionOptions, type PgConnection } from "./jsonscada/pg-config.js";
import { registerAlarmTools } from "./tools/alarms.js";
import { registerSecurityEventTools } from "./tools/security-events.js";
import { registerSuppressionTools } from "./tools/suppression.js";
import { registerFindingTools } from "./tools/findings.js";
import { registerIncidentTools } from "./tools/incidents.js";
import { registerStatusTools } from "./tools/status.js";
import { registerDriverDocTools, registerDriverTools } from "./tools/drivers.js";
import {
  registerConnectionReadTools,
  registerConnectionTools,
} from "./tools/connections.js";
import { registerTelegrafTools } from "./tools/telegraf.js";
import { registerTagTools } from "./tools/tags.js";
import { registerAuditTools, registerSystemTools } from "./tools/system.js";
import { registerCimEmsReadTools } from "./tools/cim-ems.js";
import { registerCimEmsAdminTools } from "./tools/cim-ems-admin.js";
import { CIM_EMS_GUIDE } from "./jsonscada/cim-ems.js";
import { registerDisplayAdminTools, registerDisplayReadTools } from "./tools/displays.js";
import { registerLogTools } from "./tools/logs.js";
import { registerSkillTools } from "./tools/skills.js";
import { loadSkillCatalog } from "./skill-catalog.js";
import type { SkillCatalog } from "@modelcontextprotocol/server/ext/skills";
import { registerHealthTools } from "./tools/health.js";
import { registerAdsTools } from "./tools/ads.js";
import { registerOperatorTools } from "./tools/operator.js";
import { registerUserTools } from "./tools/users.js";
import { registerProjectTools } from "./tools/project.js";
import { registerIec61131Tools } from "./tools/iec61131.js";
import {
  registerCalculationsAdminTools,
  registerCalculationsReadTools,
} from "./tools/calculations.js";
import { CALCULATIONS_GUIDE } from "./jsonscada/calculations.js";
import { registerSystemTagTools } from "./tools/system-tags.js";
import { SYSTEM_TAGS_GUIDE } from "./jsonscada/system-tags.js";
import { registerCustomDevTools } from "./tools/custom-dev.js";
import { CUSTOM_DEV_GUIDE } from "./jsonscada/custom-dev.js";
import { AdminApiClient } from "./jsonscada/admin-api.js";
import { GrafanaMcpProxy, grafanaMcpConfig } from "./jsonscada/grafana-mcp.js";
import { registerGrafanaTools } from "./tools/grafana.js";
import { applyServiceSettings } from "./jsonscada/service-settings.js";
import { ConnectionManager } from "./jsonscada/connection-manager.js";
import { Log } from "./jsonscada/index.js";
import packageInfo from "../package.json" with { type: "json" };

const ENV_PREFIX = packageInfo.config.envPrefix || "JS_MCPJSDB_";

// Initialize Connection Manager (no redundancy control: active on every node)
const mgr = new ConnectionManager();

// Configuration and process management tools go through the AdminUI backend
// API; they are only offered when admin credentials are configured. Both are
// set in main(), after the HTTP service settings saved from the AdminUI were
// applied to the environment.
let adminApi: AdminApiClient;

// CIM-EMS model/binding/run/request tools (AdminUI API) can be turned off on
// their own, e.g. when network model details must not reach the AI provider.
let cimEmsAdminTools = true;

// Proxy to Grafana's MCP server (mcp-grafana), shared by every server instance;
// null when not configured. Set in main().
let grafana: GrafanaMcpProxy | null = null;

// Builds a fully configured MCP server instance. A factory is needed because
// the SDK serves each stdio connection / HTTP request from its own instance.
// The same factory serves both protocol eras (2026-07-28 and 2025-era clients).
function buildServer(skills: SkillCatalog, postgres: PgConnection): McpServer {
  const server = new McpServer({
    name: packageInfo.name || "mcp-json-scada-db",
    version: packageInfo.version || "0.0.0",
  });

  registerPointsTools(server, mgr);
  registerCommandsTools(server, mgr);
  registerCollectionsTools(server, mgr);
  registerInspectTools(server, mgr);
  registerHistoryTools(server, mgr);
  registerPostgresViewTools(server, postgres, mgr);
  registerDataModelTools(server, postgres);
  registerAlarmTools(server, mgr);
  registerSecurityEventTools(server, mgr);
  registerSuppressionTools(server, mgr);
  registerIncidentTools(server, mgr);
  registerFindingTools(server, mgr);
  registerStatusTools(server, mgr);
  registerDriverDocTools(server);
  registerConnectionReadTools(server, mgr);
  registerAuditTools(server, mgr);
  registerCimEmsReadTools(server, mgr);
  registerDisplayReadTools(server, mgr);
  registerLogTools(server);
  registerSkillTools(server);
  skills.attach(server);
  registerHealthTools(server, mgr);
  registerAdsTools(server, mgr);
  registerCalculationsReadTools(server, mgr);
  registerSystemTagTools(server, mgr);
  registerCustomDevTools(server, mgr);
  if (grafana) registerGrafanaTools(server, grafana, mgr);

  if (adminApi.enabled) {
    registerDriverTools(server, adminApi);
    registerConnectionTools(server, adminApi);
    registerTelegrafTools(server, adminApi);
    registerTagTools(server, adminApi);
    registerSystemTools(server, adminApi);
    registerDisplayAdminTools(server, adminApi, mgr);
    registerOperatorTools(server, adminApi, mgr);
    registerUserTools(server, adminApi);
    registerProjectTools(server, adminApi);
    registerCalculationsAdminTools(server, adminApi, mgr);
    registerIec61131Tools(server, adminApi);
    if (cimEmsAdminTools) registerCimEmsAdminTools(server, adminApi, mgr);
  }

  // Resource: how to interpret CIM-EMS results (also the cim_ems_get_guide tool)
  server.registerResource(
    "cim-ems-guide",
    "json-scada://cim-ems/guide",
    {
      description: "How to interpret CIM-EMS load flow, state estimation and contingency results",
      mimeType: "text/markdown",
    },
    async (uri) => ({ contents: [{ uri: uri.href, mimeType: "text/markdown", text: CIM_EMS_GUIDE }] })
  );

  // Resource: how to create calculated tags (also the get_calculations_guide tool)
  server.registerResource(
    "calculations-guide",
    "json-scada://calculations/guide",
    {
      description: "How to create calculated tags with the compiled calculations engine, with the formula catalog",
      mimeType: "text/markdown",
    },
    async (uri) => ({ contents: [{ uri: uri.href, mimeType: "text/markdown", text: CALCULATIONS_GUIDE }] })
  );

  // Resource: the _System.* tags of the data processor (also get_system_tags_guide)
  server.registerResource(
    "system-tags-guide",
    "json-scada://system-tags/guide",
    {
      description: "The _System.* tags maintained by the data processor: meaning, use, editable fields, troubleshooting",
      mimeType: "text/markdown",
    },
    async (uri) => ({ contents: [{ uri: uri.href, mimeType: "text/markdown", text: SYSTEM_TAGS_GUIDE }] })
  );

  // Resource: how to develop custom developments (also get_custom_development_guide)
  server.registerResource(
    "custom-development-guide",
    "json-scada://custom-developments/guide",
    {
      description: "How to develop custom web apps served under /custom-developments (templates, workflow, rules)",
      mimeType: "text/markdown",
    },
    async (uri) => ({ contents: [{ uri: uri.href, mimeType: "text/markdown", text: CUSTOM_DEV_GUIDE }] })
  );

  // Resource: Schema
  server.registerResource(
    "schema",
    "json-scada://schema",
    { description: "JSON-SCADA Database Schema Summary" },
    async (uri) => {
      return {
        contents: [
          {
            uri: uri.href,
            text: `JSON-SCADA Database Schema Summary:
- realtimeData: Contains the current state of all points (tags). Fields: _id (pointKey), tag, description, type, value, timeTag, unit, invalid, alarmed (true while the point has unacknowledged alarms), group1/2/3, etc.
- hist: Historical data for points. Fields: timeTag, tag, value, timeTagAtSource, invalid.
- soeData: Sequence of Events. Fields: pointKey, tag, timeTag, timeTagAtSource, timeTagAtSourceOk, eventText, invalid, priority, ack. Use get_soe_events and json-scada://alarms-and-soe/guide.
- secEvents: Protocol security observations. Fields: timeTag, kind, category, severityLevel, action, source, protocolConnectionNumber, sessionId, count, firstSeen. Use get_security_events and json-scada://security-events/guide.
- alarmsData: Alarm list, one document per alarm occurrence. Fields: tag, pointKey, group1, description, priority, alarmText, timeTag, active, ack, timeTagAck, ackUser, timeTagNormal, alarmRange (analog). Use get_alarms and json-scada://alarms-and-soe/guide.
- pointSuppressions: Points whose traffic (level 1), traffic and alarms (level 2) or whole scan (level 3) are suppressed now; suppressionLog: every action. Use get_suppressed_points. Policies of the automatic chatter control are in alarmPolicies.
- alarmIncidents: Alarms of one event together, with the probable causes. Fields: status, kind, title, group1List, timeBegin, alarmIds, alarmCount, causes. Use get_incidents.
- sensorFindings: Analog points with more noise than usual, spikes, a wrong clock or drift. Fields: kind, tag, value, usual, since, status, reference (drift). Use get_sensor_findings.
- commandsQueue: Queue for commands to be dispatched. Fields: tag, value, timeTag, delivered, ack, originatorUserName.
- processInstances: Status and config of system processes.
- protocolDriverInstances: Status and config of protocol drivers.
- protocolConnections: Configuration of individual communication links.
- userActions: Audit log of actions performed by users.`,
          },
        ],
      };
    }
  );

  return server;
}

async function main() {
  const transportType =
    process.env[ENV_PREFIX + "TRANSPORT"] ||
    (process.argv.includes("--http") ? "http" : "stdio");

  // The HTTP service takes the settings saved from the AdminUI (Admin > System >
  // MCP server); a stdio server keeps the environment its AI client gave it.
  if (transportType === "http") {
    const applied = await applyServiceSettings(mgr.jsConfig);
    if (applied.length) Log.log("Service settings from the AdminUI: " + applied.join(", "));
  }
  adminApi = new AdminApiClient();
  cimEmsAdminTools =
    (process.env[ENV_PREFIX + "CIM_EMS_TOOLS"] || "").toLowerCase() !== "false";

  Log.log(
    adminApi.enabled
      ? `Admin tools enabled (AdminUI API ${adminApi.baseUrl}, user '${adminApi.user}')`
      : `Admin tools disabled (set ${ENV_PREFIX}ADMIN_USERNAME and ${ENV_PREFIX}ADMIN_PASSWORD to enable)`
  );
  const grafanaSetup = grafanaMcpConfig(adminApi.enabled, mgr.jsConfig);
  if (grafanaSetup.config) {
    grafana = new GrafanaMcpProxy(grafanaSetup.config);
    // wait briefly so the first server built already lists the Grafana tools
    await grafana.start(15000);
  } else Log.log(grafanaSetup.reason);
  // Start MongoDB connection (runs a reconnect loop in the background)
  mgr
    .run(() => {
      Log.log("MCP Server connected to MongoDB");
    })
    .catch((error) => {
      console.error("Fatal error in MongoDB connection loop:", error);
      process.exit(1);
    });

  try {
    const skills = await loadSkillCatalog();
    const postgresUrl = process.env[ENV_PREFIX + "POSTGRES_URL"]?.trim();
    const postgres: PgConnection = postgresUrl
      ? { connectionString: postgresUrl }
      : pgConnectionOptions(mgr.jsConfig.postgresqlConnectionString, { defaultPassword: "json_scada" });
    const factory = () => buildServer(skills, postgres);
    if (transportType === "http") {
      const bind =
        process.env[ENV_PREFIX + "IP_BIND"] ||
        process.argv.find((arg) => arg.startsWith("--bind="))?.split("=")[1] ||
        "127.0.0.1";
      const portArg = process.argv
        .find((arg) => arg.startsWith("--port="))
        ?.split("=")[1];
      const port = parseInt(portArg || process.env[ENV_PREFIX + "HTTP_PORT"] || "6001", 10);

      // Stateless per-request handler: serves 2026-07-28 clients natively and
      // 2025-era clients through the SDK's stateless legacy fallback.
      const mcpHandler = toNodeHandler(createMcpHandler(factory), {
        onerror: (error) => console.error("HTTP request error:", error),
      });

      // DNS rebinding protection: Host/Origin must be in ALLOWED_HOSTS when it is set
      // (any bind address, e.g. 0.0.0.0 in a container published on the host loopback),
      // otherwise localhost when bound to loopback, otherwise no check
      const allowedHosts = (process.env[ENV_PREFIX + "ALLOWED_HOSTS"] || "")
        .split(",")
        .map((h) => h.trim())
        .filter((h) => h !== "");
      const loopback = ["127.0.0.1", "localhost", "::1"].includes(bind);
      const guarded = allowedHosts.length > 0 || loopback;
      const validateHost = allowedHosts.length
        ? hostHeaderValidation(allowedHosts)
        : localhostHostValidation();
      const validateOrigin = allowedHosts.length
        ? originValidation(allowedHosts)
        : localhostOriginValidation();

      const httpServer = createServer(async (req, res) => {
        if (guarded && (!validateHost(req, res) || !validateOrigin(req, res)))
          return;
        await mcpHandler(req, res);
      });

      httpServer.listen(port, bind, () => {
        Log.log(`MCP Server running on HTTP at http://${bind}:${port}`);
      });
    } else {
      serveStdio(factory, {
        onerror: (error) => console.error("stdio error:", error),
      });
      Log.log("MCP Server running on stdio");
    }
  } catch (error) {
    console.error("Failed to start MCP server:", error);
    process.exit(1);
  }
}

async function shutdown(signal: string) {
  Log.log(`Received ${signal}, shutting down...`);
  try {
    if (grafana) await grafana.close();
    if (mgr.client) await mgr.client.close();
  } catch {
    // ignore errors while closing
  }
  process.exit(0);
}

process.on("SIGINT", () => shutdown("SIGINT"));
process.on("SIGTERM", () => shutdown("SIGTERM"));

main().catch((error) => {
  console.error("Fatal error in main():", error);
  process.exit(1);
});
