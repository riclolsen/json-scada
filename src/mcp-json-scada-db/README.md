# {json:scada} MCP Database Server

This is a Model Context Protocol (MCP) server that provides access to a {json:scada} MongoDB database. It allows AI models to query real-time data, historical records, system logs, and send commands to control points within the SCADA system.

Requires Node.js 22.24.0 or newer.

## Features

- **Point Discovery**: Search for points by tag, description, or group.
- **Data Access**: Retrieve current values and attributes for specific tags.
- **Database Exploration**: List collections, inspect schemas, and perform custom MongoDB queries.
- **Command Dispatch**: Send commands to control points (requires command origin).
- **System Inspection**: Monitor process instances and driver statuses, and read the audit log.
- **Health Diagnosis**: whole-system and per-connection checks (MongoDB, processes, drivers, point quality, command and event queues, process logs) with plain-language findings.
- **Logs**: list, tail, filter and search the process log files.
- **Displays**: read SCADA SVG displays with their bound points and live values; serve the svg-scada markup skill for authoring displays; with the admin tools, validate and save displays.
- **Operator Actions** (admin tools): acknowledge alarms and events, set annotations, alarm inhibition, limits, notes and substituted values.
- **System Tags**: guide to the `_System.*` tags maintained by the data processor (alarm beep, communication status of every driver and connection) and a check that explains offline connections and finds missing, orphaned or misplaced system tags.
- **Custom Developments**: guide, `scadaOpcApi` reference and a prompt for building custom web apps from the templates, and a check of the apps (build, route, referenced tags, command targets).
- **Calculated Tags**: guide and formula catalog of the compiled calculations engine, design checks with a value preview, an audit of all calculated points; with the admin tools, checked creation and changes.
- **IEC 61131-3 soft-PLC** (admin tools): list, read, compile-check, save and deploy (or roll back) the projects of the `IEC61131` driver, and report which nodes run which version.
- **Grafana**: the tools of Grafana's own MCP server (`mcp-grafana`) proxied as `grafana_*` tools: dashboards, panels, datasource queries, alerting, annotations and more. On by default with a per-installation service account token; read-only unless the admin tools or Grafana writes are enabled.
- **Telegraf** (admin tools): list the inputs, plugins and plugin settings of the `TELEGRAF` driver, check and preview a connection before saving it, and apply the saved configuration.
- **CIM-EMS network analysis**: decoded load flow, state estimation and contingency results with limit checks; with the admin tools, model import/activation, binding review and study runs.
- **Configuration & Process Management** (optional, see below): create/update/delete protocol driver instances, protocol connections and tags; start/stop/restart driver services; change process management settings; users and roles; project export/import.

## Redundancy

The MCP server has no redundancy control. It is always active, so it can run on every node of a redundant installation at the same time, each instance serving the clients that connect to it. It does not register in `processInstances`.

## Protocol Support

Built on the MCP TypeScript SDK v2 (`@modelcontextprotocol/server`). It implements MCP protocol revision **2026-07-28** and still serves older clients (2025-11-25 and earlier) on both transports:

- **stdio**: each connection uses the protocol era the client opens with.
- **HTTP**: stateless. Every request is handled on its own, with no `Mcp-Session-Id`. Older clients get stateless responses, and GET/DELETE session requests return `405`.
- DNS rebinding protection: HTTP requests whose `Host`/`Origin` hostname is not in `JS_MCPJSDB_ALLOWED_HOSTS` are rejected. When that variable is unset, requests must use a localhost name if the server is bound to a loopback address, and are not checked on any other bind address.

### Skills over MCP

On both transports, MCP clients using protocol revision **2026-07-28** can discover `io.modelcontextprotocol/skills` in `server/discover`. Use `skills/list` to get the catalog or `skills/get` with a skill's `SKILL.md` URI to get its YAML frontmatter and file manifest. Each manifest carries the SHA-256 digest and byte size of every published file. Fetch files with `resources/read` and list directory children with `resources/directory/read`. [MCP Skills extension specification](https://modelcontextprotocol.io/extensions/skills/overview)

- `skill://ads-configuration/SKILL.md` covers configuring and troubleshooting Beckhoff TwinCAT PLCs on the `ADS` driver: route, connection, tags, symbol import, commands and Secure ADS. It uses `ads_check_configuration` and `diagnose_connection`.
- `skill://graphql-api-apps/SKILL.md` covers integrations with the JSON-SCADA GraphQL API.
- `skill://high-performance-hmi/SKILL.md` covers designing, building and auditing operator displays to ANSI/ISA-101 and High Performance HMI practice. Its `references/` hold the palette and text standard, display hierarchy, alarm presentation, svg-scada widget patterns and a review checklist; `assets/hp-l2-template.svg` is a Level 2 display template. It uses `search_points`, `get_point` and `save_display` (with `dryRun`).
- `skill://iec61131-programming/SKILL.md` covers soft-PLC programming, configuration, deployment, rollback and runtime verification through MCP, the CLI or PLC Programs.
- `skill://json-scada-data-modelling/SKILL.md` covers equipment discovery and quality-aware PostgreSQL/TimescaleDB asset views. It previews with `query_postgresql` and manages views only with `create_postgresql_view`, `update_postgresql_view` and `delete_postgresql_view`. Its `assets/` hold example views and a psql smoke fixture.
- `skill://protocol-driver-development/SKILL.md` covers JSON-SCADA communication driver development.
- `skill://svg-scada/SKILL.md` covers authoring SVG displays with SCADA markup.

Every driver returned by `list_protocol_drivers` also has a configuration skill. Its URI uses the lowercase driver name with underscores replaced by hyphens, such as `skill://configure-modbus-server/SKILL.md`. Each skill covers connection settings, point mapping and verification through the AdminUI or MCP tools. When installed, the driver README is available in the skill as `references/driver.md`. For PLCTAG, I104M and the PI Data Archive entries, use the reference for the driver installed at your site.

The catalog loads the installed files at startup. Restart the MCP server after updating them. It uses `JS_MCPJSDB_SVG_SKILL` and the usual SVG search paths when loading `svg-scada`. The existing SVG skill tool, resource and prompt continue reading the file on demand.

## Configuration

The server expects a MongoDB connection string. You can configure this via environment variables or a configuration file in the parent directory (standard {json:scada} behavior).

### Environment Variables

- `JS_MCPJSDB_TRANSPORT`: Set to `http` to run as an HTTP streamable server (defaults to `stdio`).
- `JS_MCPJSDB_HTTP_PORT`: HTTP port if running in HTTP mode (defaults to `6001`).
- `JS_MCPJSDB_IP_BIND`: Binding address if running in HTTP mode (defaults to `127.0.0.1`), use `0.0.0.0` to allow external connections from any host (use with caution, insecure).
- `JS_MCPJSDB_ALLOWED_HOSTS`: Comma-separated hostnames (no ports, IPv6 in brackets, e.g. `localhost,127.0.0.1,[::1]`) accepted in the HTTP `Host` and `Origin` headers, on any bind address. Set it when binding `0.0.0.0` behind a port published only on the loopback (as in a container). Unset by default.

- `JS_MCPJSDB_ADMIN_USERNAME` / `JS_MCPJSDB_ADMIN_PASSWORD`: Credentials of an AdminUI user with an `isAdmin` role. When both are set, the configuration and process management tools are registered (see below). Unset by default.
- `JS_MCPJSDB_POSTGRES_URL`: PostgreSQL connection URI for the view tools. Unset, they use `postgresqlConnectionString` of `json-scada.json` and the `PG*` variables ([details](../../docs/postgresql_connection.md)), by default the local JSON-SCADA database with the standard installation password. Set it in the MCP process environment to use a different host, database or credentials in either transport.
- `JS_MCPJSDB_ADMIN_URL`: Base URL of the AdminUI server (`server_realtime_auth`) used by those tools (defaults to `http://127.0.0.1:8080`).
- `JS_MCPJSDB_CIM_EMS_TOOLS`: Set to `false` to leave out the CIM-EMS model, binding, run and request tools (for example when network model details must not reach the AI provider). The CIM-EMS status and result tools stay available.
- `JS_MCPJSDB_SRC_DIR`: Installation `src` folder used to locate driver documentation and the neighboring `.agents/skills` directory (defaults to the parent folder of this package).
- `JS_MCPJSDB_SVG_DIR`: Folder of the SCADA displays read by `list_displays` / `get_display` (defaults to the `svg` folder next to `src`). `save_display` writes through the AdminUI API, which always uses the installation `svg` folder.
- `JS_MCPJSDB_SVG_SKILL`: Path of the svg-scada skill served by `get_svg_scada_skill` (defaults to `<svg dir>/.agents/skills/svg-scada/SKILL.md`, then `.agents/skills/svg-scada/SKILL.md` in the installation folder).
- `JS_MCPJSDB_CUSTOM_DEV_DIR`: Folder of the custom developments read by `check_custom_developments` and the API reference (defaults to the `custom-developments` folder next to this package).
- `JS_MCPJSDB_LOG_DIR`: Folder of the process log files (defaults to the `log` folder next to `src`, where supervisor and the Windows services write `<process>.log`).
- `JS_MCPJSDB_GRAFANA_TOKEN`: Grafana service account token for `mcp-grafana` (its role decides what the tools may do). When neither this nor `JS_MCPJSDB_GRAFANA_USER` is set, the server creates and keeps its own token (see [Grafana Tools](#grafana-tools)).
- `JS_MCPJSDB_GRAFANA_USER`: Grafana login that `mcp-grafana` acts as through Grafana's auth proxy (`X-WEBAUTH-USER`, trusted from `127.0.0.1` in the JSON-SCADA installations), instead of a token. Unset by default.
- `JS_MCPJSDB_GRAFANA_ADMIN_USER`: Grafana admin login used through the auth proxy to create the automatic token (defaults to `admin`, the shipped Grafana administrator).
- `JS_MCPJSDB_GRAFANA_URL`: Grafana base URL (defaults to `http://127.0.0.1:3000`).
- `JS_MCPJSDB_GRAFANA_ORG_ID`: Grafana organization ID (defaults to Grafana's default organization).
- `JS_MCPJSDB_GRAFANA_WRITE`: `true` or `false` to offer or hide the Grafana write tools (dashboards, folders, datasources, alert rules, annotations). Defaults to `true` only when the admin tools are enabled.
- `JS_MCPJSDB_GRAFANA_MCP_COMMAND`: Path of the `mcp-grafana` binary (defaults to `bin/mcp-grafana` in the installation folder; on Windows `platform-windows\grafana-runtime\bin\mcp-grafana.exe`, or `bin\mcp-grafana.exe` when only that one exists).
- `JS_MCPJSDB_GRAFANA_MCP_ARGS`: Extra `mcp-grafana` command line arguments, separated by spaces, such as `--enabled-tools=search,datasource,dashboard` or `--disable-alerting`.
- `JS_MCPJSDB_GRAFANA_MCP_URL`: Streamable HTTP endpoint of an `mcp-grafana` that is already running (for example `http://127.0.0.1:8000/mcp`). When set, it is used instead of starting the binary, and that server's own flags and credentials apply.
- `JS_MCPJSDB_GRAFANA_MCP_TOKEN`: Bearer token sent to `JS_MCPJSDB_GRAFANA_MCP_URL` (the `--server-auth-token` of that `mcp-grafana`).
- `JS_MCPJSDB_GRAFANA_MCP`: Set to `false` to turn the Grafana tools off whatever else is set.

### Settings from the AdminUI

The HTTP service can also be configured from the AdminUI (**Admin > System > MCP server**), which saves its settings in MongoDB (`systemSettings` document `{ "key": "mcpServer" }`) and starts, stops or restarts the service (`JSON_SCADA_mcp_server` on Windows, supervisor program `mcp_server` on Linux; with process management enabled). The server reads them once at startup, in HTTP mode only: a saved value replaces the matching variable above (`IP_BIND`, `HTTP_PORT`, `ALLOWED_HOSTS`, `ADMIN_USERNAME`/`ADMIN_PASSWORD` or admin tools off, `ADMIN_URL`, `CIM_EMS_TOOLS`) and the log level; anything not saved keeps the environment value. The Grafana settings are read from the environment only. A server started over stdio by an AI client never reads them. Restart the service after a change. The sign-in password is stored for the server but never shown again in the AdminUI.

### Command Line Arguments

- **_1st arg. - Instance Number_** \[Integer] - Instance number to be executed. **Optional argument, default=1**. Env. variable: **JS_MCPJSDB_INSTANCE**.
- **_2nd arg. - Log. Level_** \[Integer] - Log level (0=minimum,1=basic,2=detailed,3=debug). **Optional argument, default=1**. Env. variable: **JS_MCPJSDB_LOGLEVEL**.
- **_3rd arg. - Config File Path/Name_** \[String] - Path/name of the JSON-SCADA config file. **Optional argument, default="../../conf/json-scada.json"**. Env. variable: **JS_CONFIG_FILE**.
- **_4th arg. - --http_** \[String] - MCP transport (http or stdio). **Optional argument, default=stdio**. Env. variable: **JS_MCPJSDB_TRANSPORT**.
- **_5th arg. - --bind=ADDRESS_** \[String] - MCP bind address. **Optional argument, default=127.0.0.1**. Env. variable: **JS_MCPJSDB_IP_BIND**.
- **_6th arg. - --port=PORT_** \[Integer] - MCP port. **Optional argument, default=6001**. Env. variable: **JS_MCPJSDB_HTTP_PORT**.

## Usage

### Connect to the server

Via stdio, command:
c:\json-scada\platform-windows\nodejs-runtime\node.exe c:\json-scada\src\mcp-json-scada-db\dist\mcp-server.js 1 1 c:\json-scada\conf\json-scada.json

### Registered Tools

The server exposes the following tools to the MCP client:

- `search_points`: Search for points by tag/description regex, group, type, origin, alarmed and invalid filters. Returns compact summaries plus total match count.
- `get_point`: Get the full document of a specific point by tag or numeric point key (including `valueJson`, the structured value that displays address with `!JSON <tag> <path>`, and `valueString`, whose parts they take with `!STR <tag> <selector>`).
- `send_command`: Write a value to a command point. Respects `commandBlocked`, records the action in `userActions` and can wait for delivery confirmation from the protocol driver; a driver cancellation is reported with its reason. Once queued, a command is reported with its ID even if the audit record or the delivery check fails (do not resend it).
- `get_history`: Get historical values for a point in a time range (from the `hist` collection).
- `get_alarms` reads `alarmsData` by ID or filters by point, station, priority, active and acknowledgement state, and raise time. Realtime mode includes active or unacknowledged alarms of any age. Historical mode defaults to the last 24 hours. The result distinguishes the condition from acknowledgement and decodes analog limit ranges.
- `get_soe_events` reads `soeData` by ID or filters by regex, point, station, acknowledgement, quality and arrival time. It includes document and point IDs and interprets acknowledgement and timestamp quality. Both tools use the MongoDB account’s read permissions. The `json-scada://alarms-and-soe/guide` resource explains how to interpret and correlate the lists.
- `get_security_events` reads protocol security observations from `secEvents` by ID or filters by time, severity, kind, category, driver, connection, node, peer IP or source. It returns newest records, severity counts and common kinds in the returned records, with folded repeats counted separately. Use `includeDetails` for peer identity and protocol fields. The `json-scada://security-events/guide` resource explains triage and correlation. Access uses the MCP server’s MongoDB account and its collection permissions.
- `get_suppressed_points` lists the points whose traffic or alarms are suppressed now (chattering, or shelved by an operator) with their current value, and optionally the recent `suppressionLog`. A shelved point raises no alarm, so check it before concluding that there is none. A point with its scan off is invalid on purpose. `get_busiest_points` lists the points that the drivers wrote most often in the last minute.
- `get_incidents` lists the alarm incidents of the last hours with their probable causes, or one incident with its alarms by event time. The alarm-analytics service must be running to keep them.
- `get_sensor_findings` lists the analog points with more noise than usual, spikes or a wrong clock, found once an hour by the same service.
- `get_system_status`: Summary of process instances, protocol driver instances and protocol connections. Liveness comes from the instance keep-alive (under 30 s old); a driver instance with a stale keep-alive still counts as alive when one of its connections has fresh `stats` (server drivers without redundancy may not write a keep-alive). `aliveSource` (`keepAlive`, `connectionStats` or `null`) says which signal decided, and each connection carries `statsFresh`.
- `list_collections`: View all available database collections.
- `query_collection`: Run a custom read-only query (MongoDB Extended JSON filter, projection and sort) on any collection. Credential fields (any name containing password, secret, passphrase, private key, API key, token or credential, at any depth) are redacted, and a filter, projection or sort that refers to one (or uses `$where`/`$function`) is refused; CIM-EMS model, binding, run and artifact collections are refused.
- `describe_collection`: Get estimated document counts and sample documents.
- `list_database_info`: High-level summary of the database.
- `get_collection_fields`: Inspect unique fields in a collection.
- `get_database_schema`: View the known {json:scada} schema.

- `list_protocol_drivers`: Supported protocol driver names (values for `protocolDriver`) and their client/server role.
- `get_protocol_driver_documentation`: The README of a driver, documenting its connection settings and tag addressing.
- `get_protocol_connection`: Full configuration of one protocol connection (secrets redacted).
- `get_user_actions`: Audit log (`userActions`) filtered by user, action, tag and time.

Health and logs:

- `diagnose_system`: Overall health with `findings`: MongoDB (version, uptime, replica set members and lag, oplog window, database and disk usage), processes and driver instances alive, per-connection point quality (invalid, alarmed, alarm-disabled, substituted, frozen, last update), undelivered or rejected commands, unacknowledged events and recent error lines per log file.
- `diagnose_connection`: One connection: configuration (secrets redacted), driver instance liveness, statistics age, point quality with samples of invalid and least recently updated points, the last commands with delivery/ack results, warnings/errors of the driver log (`<service>.log`, e.g. `iec104client.log`, `iec104client_2.log` for instance 2) and other logs mentioning the connection name.
- `list_logs`: Log files with size and age; `scanErrors` counts recent error lines.
- `read_log`: Tail of one log, filtered by regex, level (`error`, `warn`) and time.
- `search_logs`: Regex/level search across all current logs.

Logs are read only from `JS_MCPJSDB_LOG_DIR` (file names cannot leave it).

Displays:

- `list_displays`: SVG displays with size, modification time and number of bound elements and points.
- `get_display`: One display described for interpretation: static texts with positions, every dynamic element with its animations (`get`, `color`, `bar`, `popup`, `clone`, `set` macros, ...) and bound tags, the bound points with live value, unit, quality, alarm, substitution and annotation, the current value of every `!JSON <tag> <path>` reference (`jsonMembers`; members of a tag's `valueJson`) and `!STR <tag> <selector>` reference (`strMembers`; parts of its `valueString`), both shown by the AdminUI Display Viewer, and broken bindings (missing tags, labels with invalid JSON).
- `get_svg_scada_skill`: The svg-scada skill, the markup rules for SCADA displays (HTML-escaped JSON in `inkscape:label`, animation types, clone faceplates, `set` macros, scripts, `!JSON` structured-value members, `!STR` text-value parts, examples), so clients without repository skills can author displays. `outline: true` lists the headings; `section` returns one heading and its subsections (e.g. `"Color"`, `"Script"`). Read at request time, so skill edits apply without a rebuild.

### PostgreSQL View Tools

The tools connect to the local PostgreSQL server by default. Set `JS_MCPJSDB_POSTGRES_URL` and restart the MCP server to change the connection. The configured login needs `CREATE` on the target schema, access to the source relations, and ownership of views it must edit or delete. Restrict access to the MCP endpoint to clients trusted to read that database and manage these views. PostgreSQL privileges control access independently of the AdminUI sign-in.

- `query_postgresql` takes `query` and optional `maxRows` (default 100, at most 1000), `timeoutSeconds` (default 10, at most 60) and `explain`. It runs one query (SELECT, WITH ... SELECT, VALUES or TABLE) through a cursor in a read-only transaction that is always rolled back, and reports whether more rows exist. With `explain: true` it returns the estimated plan without running the query. Functions the role may call still run, so PostgreSQL privileges bound what a query can reach.
- `create_postgresql_view` takes `schema`, `name` and `query`. It creates an ordinary view and fails if the name is already in use. In the `models` schema it also grants `SELECT` to the `grafana` role, when that role exists, except on `<name>_model` specification views.
- `update_postgresql_view` takes the same arguments and replaces the query of an existing view, preserving its grants and options. Existing columns must keep their names, order and types. You can append new columns.
- `delete_postgresql_view` takes `schema` and `name`. PostgreSQL refuses the deletion if other objects depend on the view.

`schema` defaults to `public`. Pass names without SQL quoting and supply a single defining query, such as `SELECT 1 AS value`.

Each successful change is recorded in `userActions` (`createPostgresqlView`, `updatePostgresqlView`, `deletePostgresqlView`, with schema, name and query) under `MCP:<JS_MCPJSDB_ADMIN_USERNAME>`, or `MCP:mcp-agent` without admin tools. If MongoDB is unavailable the change stands and the result carries a warning.

### Data Model Tools

A data model describes an equipment type and its instances as JSON: typed static properties, attributes bound to one tag per instance (unit, scale and offset, age limit, required or optional, discrete state) and derived attributes computed by arithmetic expressions. The server compiles it deterministically into four views in its schema (default `models`): `<name>_model` holds the specification, `<name>_assets` the instances with their properties and tags, `<name>_realtime` one row per asset from `realtime_data`, `<name>_history` one row per sample of the anchor attribute from `hist`, with the other attributes carried forward from their latest sample within their age limit, and one `<name>_<bucket>` view per entry of `aggregates` (`1min`, `5min`, `10min`, `15min`, `30min`, `1h` or `1d`, aligned to UTC with fixed durations, so a day is 24 hours in any session time zone). Aggregate views hold, per asset and populated bucket, each bound attribute's time-weighted average over its valid covered time, minimum, maximum, last sample and valid seconds, with derived attributes computed from the averages. State attributes (positions, running, modes stored on change) also carry in their latest value from before each bucket, within their age limit, and add `<attribute>_changes`; a bucket still appears only when the asset has a sample in it. They use `time_bucket` with TimescaleDB and `date_bin` otherwise. History carry-forward costs an index lookup per row and attribute that grows with the number of TimescaleDB chunks, so query history over short windows and use aggregates for long ranges. Values that are invalid, stale or non-numeric become null, `invalid` marks rows missing a required attribute and `missing` names the null attributes. The `json-scada-data-modelling` skill documents the format, with an example in its `assets/transformer-model.json`. With `uns.enabled`, the [Unified Namespace publisher](../uns-publisher/README.md) sends the assets that have an `unsPath` to an MQTT broker.

These tools only read the database. Deployment uses the PostgreSQL view tools above.

- `get_data_model_templates` lists the equipment template library (power transformer, circuit breaker, feeder, three-phase meter, PV inverter, battery storage, generator, pump, tank, weather station) with attributes, units and properties; with `name` it returns one template to copy. Templates have no instances, and their attribute `hints` (description keywords, point units) help find matching points. The library is read from the skill's `assets/library/` on each request.
- `validate_data_model` takes `model` and `checkDatabase` (default true). It reports structural errors and warnings and, with the database check, unknown tags, string, JSON and command points, unit mismatches and tags without history in the last 7 days.
- `preview_data_model` takes `model`, `view` (`realtime`, `history`, `assets` or `aggregate`), optional `bucket`, `assetId`, `from`, `to` (history defaults to the last hour, aggregates to the last day), `maxRows` and `explain`. It runs the compiled view without deploying it.
- `compile_data_model` takes `model` and compares it with the deployed views. It returns the ordered `create_postgresql_view`, `update_postgresql_view` and `delete_postgresql_view` calls (`steps`), the action (`create`, `update` or `recreate`), a rollback, blockers and administrator SQL for the schema and grants. The model owns only the views its deployed specification names: other views using a model name block deployment and are never deleted. Blockers also cover a missing schema or CREATE privilege, views owned by another role and outside objects depending on views the deployment deletes. Appending attributes keeps the existing columns, so the views are updated in place; aggregates removed from the model are deleted. Other changes recreate them; the administrator SQL then restores their grants. The steps are not atomic: on a failed step, run the rollback, which recreates the deployed definitions and grants captured at compile time.
- `check_data_model` takes `name`, optional `schema`, `candidates` (default true) and `maxCandidates` (default 50). It audits a deployed model:
  - views that are missing or whose columns differ from the compiled specification, with the repair route
  - bound tags that are unknown, string, JSON or command points, currently invalid, older than their age limit or without history in the last 7 days
  - with `candidates`, each attribute's tag naming learned from the instances (prefix, asset ID, suffix; used when it fits at least half of them) and proposed instances for assets that follow it, with the tags found and the attributes still missing
- `list_data_models` takes optional `schema` and `name`. It lists the deployed models with version, instance count, attributes and existing views, and with `name` returns the deployed specification.

### Grafana Tools

This server proxies the tools of `mcp-grafana` ([Grafana MCP server](https://github.com/grafana/mcp-grafana)), so one MCP connection gives an assistant both the SCADA data and Grafana: for example, build a data model with the tools above, then a Grafana dashboard over its views. The Docker image and the Linux and Windows builds install the release binary in `bin/`. It is on by default; without the binary, or with `JS_MCPJSDB_GRAFANA_MCP=false`, the server runs without the Grafana tools and logs why.

- Credentials: without `JS_MCPJSDB_GRAFANA_TOKEN` or `JS_MCPJSDB_GRAFANA_USER`, the server uses its own per-installation token. It signs in to the local Grafana through the auth proxy as `JS_MCPJSDB_GRAFANA_ADMIN_USER` (default `admin`), creates the service account `mcp-json-scada` with the Editor role when missing, and creates a token. It keeps the token in MongoDB (`systemSettings` document `{ "key": "grafanaMcp" }`, field `tokenSecrets`, which the MCP tools redact), so restarts, every node and stdio servers reuse it. A token is only created when it can be stored. When the stored token is rejected (revoked, or the Grafana database was replaced), a new one is created the next time `mcp-grafana` starts (server restart or reconnection), and the unusable automatic tokens of the account are deleted. Redundant nodes with their own Grafana each add their token to the list (newest first, at most 10). The token never appears in the log. When Grafana is not on this host, set `JS_MCPJSDB_GRAFANA_TOKEN` instead.
- At startup the server starts `mcp-grafana` over stdio, or connects to `JS_MCPJSDB_GRAFANA_MCP_URL`. It waits up to 15 seconds for the tool list, so the first connections already see the tools. On failure it retries in the background (5 s, doubling to 60 s), also when the connection drops; calls made meanwhile return an error.
- Each Grafana tool is offered with its own description and argument schema as `grafana_<name>`, such as `grafana_search_dashboards`, `grafana_get_dashboard_by_uid`, `grafana_update_dashboard`, `grafana_query_datasource` and `grafana_list_datasources`. Names that already start with `grafana_` are kept. Results come back unchanged. `mcp-grafana` validates the arguments.
- Started by this server, `mcp-grafana` runs with `--disable-write` unless write tools are enabled (`JS_MCPJSDB_GRAFANA_WRITE`, default: with the admin tools) and with anonymous usage statistics off. It receives only the Grafana settings, the token and the default safe environment, never this server's other credentials. Its log lines go to this server's log at the detailed level (2).
- The Grafana user or service account decides what the tools may do: Grafana enforces its permissions on every call. Use a Viewer login or token for read-only access.
- Successful calls of write tools are recorded in `userActions` as `grafana:<tool>` (for example `grafana:update_dashboard`) under the same MCP account as the PostgreSQL view tools, with secrets masked and large arguments such as whole dashboards reduced to their scalar fields. A tool is a write unless `mcp-grafana` marks it read-only, or, without an annotation, its name starts with `get_`, `list_`, `search_`, `query_`, `find_`, `fetch_` or `generate_`.
- The tool list is read when each server instance is built (per HTTP request, per stdio connection), and refreshed when `mcp-grafana` reports a tool list change.

### Configuration and Process Management Tools

These tools are registered only when `JS_MCPJSDB_ADMIN_USERNAME` and `JS_MCPJSDB_ADMIN_PASSWORD` are set. They call the AdminUI backend API (`server_realtime_auth`, `/Invoke/auth/*`) as that user instead of writing MongoDB directly, so they get the same validation, protocol defaults, automatic driver restarts, OS service handling (WinSW on Windows, supervisord on Linux) and audit trail as the AdminUI. `server_realtime_auth` must be running and reachable at `JS_MCPJSDB_ADMIN_URL`.

Use a dedicated admin account, since these tools can stop data acquisition and change the system configuration. Tools that delete, stop or restart are marked `destructiveHint` so MCP clients can ask for confirmation. Every change is recorded in `userActions` under that account.

- Driver instances and processes: `list_driver_processes`, `create_driver_instance`, `update_driver_instance`, `delete_driver_instance`, `control_driver_process` (start/stop/restart), `sync_driver_services`.
- Protocol connections: `get_protocol_connection_template`, `create_protocol_connection`, `update_protocol_connection`, `delete_protocol_connection` (optionally deleting its tags).
- Tags: `create_tag`, `update_tag` (including rename), `delete_tag`. Live value fields are never written; use `send_command` to act on the field. Calculated tags: `save_calculated_tag` (see Calculated Tags Tools). Names beginning with `_System.` are refused, and `_System.*` tags cannot be deleted or have their name, type, origin, groups or descriptions changed (see System Tags Tools).
- System: `get_system_settings`, `update_system_settings`, `restart_all_protocol_drivers`, `restart_all_processes`.
- Displays: `save_display` creates or overwrites (`overwrite: true`) an SVG display after checking that it is a complete SVG, that every SCADA label is valid JSON (refused otherwise) and which bound tags do not exist which `!JSON` references have a bad path or a tag without `valueJson` (`jsonRefIssues`) and which `!STR` references have a bad selector or a tag without `valueString` (`strRefIssues`) (warnings); `dryRun` runs the checks only.
- Operator actions, through the realtime Web API (`/Invoke/`, as the HMI): `acknowledge_alarms_events` (one tag or all: acknowledge alarms, acknowledge or remove events, silence the beep; returns counts before and after) and `set_point_properties` (annotation, alarm inhibition, analog limits and hysteresis, notes, substituted value of a supervised, calculated or manual point, `endSubstitution` to return to the source value; only the given fields change). The account's role rights (`ackAlarms`, `ackEvents`, `enterAnnotations`, `disableAlarms`, `enterLimits`, `enterNotes`, `substituteValues`, the union over its roles) apply, and `group1List` limits acknowledgements; the server ignores a change the role does not allow, so the tool re-reads the point and reports `applied` and `notApplied`. `suppress_point` shelves a point, limits its traffic or stops its scan for some time with a reason (right `disableAlarms`, and `controlScan` for the traffic limit and the scan off), and `release_point` ends it. A protected point answers with `confirm` first.
- Users and roles: `list_users_and_roles` (password hashes never returned), `save_user` (create/update, password reset, exact role list), `delete_user`, `save_role` (rights, group/display filters, session length), `delete_role`. The admin user and role are protected.
- Project: `export_project` saves the [AdminUI project ZIP](../server_realtime_auth/README.md#project-backup-and-restore) on the MCP host. `import_project` with `confirm: true` restores core configuration, SoftPLC, CIM-EMS engineering data, alarm policies, suppressed points, settings, custom applications and display assets. Set `equipment` or `grafana` to false to skip those services on export or import. Both default to true. Keep the MCP admin account in the imported users.
- Demo cleanup: `prune_configuration` removes the demo/example configuration so a system starts clean: every protocol connection (affected driver instances are scheduled for restart), every non-system tag (reserved keys, `origin: "system"`, communication status and `_System.*` tags stay), all CIM-EMS models, binding sets, runs, contingency lists, study requests and artifacts, and the example displays shipped in `svg` (`kaw2`, `kik3`, `knh2`, `kor1*`, `svedala*`; user displays stay). Driver and process instances, users, roles, settings, history and SOE records are kept. Each part can be skipped (`connections`, `tags`, `cimModels`, `displays`: `false`); without `confirm: true` it only reports what would be removed. Export the project first. Backups exclude study requests, runs and result files. Pass `cimModels: false` to keep them.

Non-driver processes (`cs_data_processor`, `calculations`, the realtime server, historians) can only be restarted all together (`restart_all_processes`): the AdminUI process manager starts, stops and configures protocol driver services only.

Updates change only the given fields. Fields maintained by running drivers (redundancy keep-alive, `stats`) are never sent back, so an update cannot trigger a redundancy failover.

Example (Windows service): set the variables in `C:\json-scada\platform-windows\services\JSON_SCADA_mcp_server.xml` and restart the service:

```xml
<env name="JS_MCPJSDB_TRANSPORT" value="http"/>
<env name="JS_MCPJSDB_IP_BIND" value="127.0.0.1"/>
<env name="JS_MCPJSDB_HTTP_PORT" value="6001"/>
<env name="JS_MCPJSDB_ADMIN_USERNAME" value="mcp-admin"/>
<env name="JS_MCPJSDB_ADMIN_PASSWORD" value="PASSWORD"/>
```

### System Tags Tools

The data processor maintains tags whose names begin with `_System.`: the alarm beep and the digital update counter (keys -1, -2) and the [communication status tags](../../docs/schema.md#communication-status-tags) of every protocol driver instance and connection (`_System.Driver.*`, `_System.Conn.*`, `_System.Comm.*`). Always registered:

- `get_system_tags_guide`: What these tags are and how to deal with them (also the resource `json-scada://system-tags/guide`): every tag and point with its meaning, the lifecycle (created, renamed and removed with their driver instance or connection), which fields can be changed, the `commStatusTags` / `commStatusMirrorStats` switches (set with mongosh; no tool writes them), use in displays and alarms, and troubleshooting.
- `check_system_tags`: The tags next to the configuration: the data processor that maintains them and its switches, the alarm beep, the summaries, and per driver instance and connection the generated tags with their values. Explains why each connection is Offline (disabled, driver stopped, link down, all tags invalid), and reports missing, orphaned and outdated generated tags, user tags in the `_System.` name space and connection names that collide once sanitized. Filters: `connection` (name or number), `driver`, `onlyProblems`.

### Custom Developments Tools

[Custom developments](../custom-developments/README.md) are web apps served under `/custom-developments/<folder>/`, built from the Astro + React templates and reading data through `src/lib/scadaOpcApi.ts`. Always registered; files are only read, from `JS_MCPJSDB_CUSTOM_DEV_DIR` (default the `custom-developments` folder next to this package):

- `get_custom_development_guide`: How serving and routing work (routes created when `server_realtime_auth` starts; the folder name is the URL), the templates and what each shows, the workflow (copy a template, find tags, write components, build, restart the realtime server once, open), and the rules for data, polling or live updates (`subscribeRealtimeData`), quality, commands and properties (also the resource `json-scada://custom-developments/guide`). With `api: true`, also the reference of every `scadaOpcApi` function with its documentation, the data types, quality codes and acknowledge actions, read from the installed library.
- `check_custom_developments`: Every app with its URL, whether it is served and built, a build older than its sources, missing dependencies, the Astro base path, the template package name, and an API library that differs from the templates' copy. With `name`, the tags its code references (resolved in `realtimeData`), command calls on tags that are not command points, and tag-like names that do not exist.
- Prompt `custom-development` (`task`, optional `name`, `template`): starts a development task with the guide and the API reference loaded.

### Calculated Tags Tools

Calculated points of the compiled [calculations engine](../calculations/README.md) (v0.2.0 or later) (`origin: "calculated"`, a `formula` code and its `parcels`, the input point keys in formula order). The engine has no expression language: each formula code is a compiled function with a fixed parcel order, so these tools carry the formula catalog and check designs against it.

Always registered:

- `get_calculations_guide`: How to create calculated tags (also the resource `json-scada://calculations/guide`): how the engine works (cycle, only `origin: "calculated"` points, reloaded every 30 s so no restart is needed; results go through the data processor, which applies `kconv1`/`kconv2`), the point fields, pitfalls, and every formula code with its expression, parcel count and order, result type and quality rule. With `formula`, one entry.
- `check_calculated_tag`: Checks a design (`formula` + `parcels` as tag names or point keys) or an existing tag: formula implemented, parcel count (a count that does not fit means the point is never computed), parcels exist (a missing parcel makes the result invalid), origin `calculated` (other origins are ignored), self references and loops through chains of calculated points, result type against the point type, and the calculations process status. Previews the engine output and the stored value from the current parcel values; for an existing tag, compares it with the stored value.
- `audit_calculated_tags`: Every calculated point (formula > 0 or origin `calculated`) with problems: unknown codes, wrong parcel counts, missing parcels, loops, formulas on non-calculated points (ignored by the engine), points never updated; plus formula usage, chain depth and the process status.

With the admin tools:

- `save_calculated_tag`: Creates a calculated tag, or changes the formula, parcels and other fields of an existing one, after the same checks; a design the engine cannot compute is refused. Sets `origin: "calculated"`, stores the parcels as point keys and picks the point type from the formula when none is given. `dryRun` only checks. The engine picks up the change within 30 s; nothing is restarted.

### IEC 61131-3 Soft-PLC Tools

Registered with the admin tools. They use only the `iec61131/*` routes of `server_realtime_auth`, which compile with `iec61131-runtime check`, version, audit and enforce the rights (deploying needs a role with `iec61131Deploy`). The project format is described in [the driver README](../iec61131-go/README.md).

- `iec61131_list_projects`, `iec61131_get_project` (saved project, or a deployed `version` from the history), `iec61131_status` (per connection and node, with findings such as an outdated node or a connection in stop mode).
- `iec61131_check`: compiles a saved or given project without saving it; returns the diagnostics (source, line) and the global variables.
- `iec61131_save_project`: saves a new version (`create: true` for a new name), even with errors; it never changes what the PLCs run.
- `iec61131_deploy`: deploys the saved version, or `rollbackVersion`. A dry run unless `confirm: true`: it reports the version, the changes against the deployed copy, the affected connections and the diagnostics. A deployment needs `confirm: true` and `version` set to the version the dry run reported; a project saved again since then is refused. A project with errors is never deployed.

### Beckhoff ADS Tools

- `ads_check_configuration` (always available, read-only): checks a stored or draft `ADS` connection and its tag addresses without contacting the PLC: NetIDs, router addresses, Secure ADS certificate settings, symbol filters, two connections to one PLC, direct address syntax and type sizes. Variable names and types are verified only by the PLC.

`diagnose_connection` adds the same checks and the meaning of the driver's status, runtime states, refused tags and last error for these connections. Connections and tags are written with the configuration tools.

### Telegraf Tools

Registered with the admin tools, for the connections of the [TELEGRAF driver](../telegraf-go/README.md). Connections are created and changed with the protocol connection tools, which take `settings.options` as JSON text or as an object.

- `telegraf_list_inputs`: The ready-made inputs of a managed connection, with their settings and default fields. With `plugin`, every field of one input with its type and unit.
- `telegraf_list_plugins`: The input or output plugins of the Telegraf that the instance runs or, with `plugin`, the settings of one with their documentation, read from the executable. The instance must be running.
- `telegraf_check_connection`: Validates a saved connection (`protocolConnectionNumber`), a changed one (with `settings`) or a new draft with the rules of the server and the driver. Nothing is saved and no device is contacted.
- `telegraf_preview_connection`: Shows the values, point addresses and tag names the connection or draft would store, on the running driver. A managed input contacts its device; an external connection shows the next batch of its agent, and an output the values it would send, without sending them. No point or value is written. One preview per instance runs at a time.
- `telegraf_apply_configuration`: Asks the instance to run everything saved, without a restart, and reports the revision in force and the problems of each connection.

`diagnose_connection` adds the configuration revisions and the errors of the driver for these connections. Preview jobs (`telegrafPreviews`) are readable only by the administrator who asked for them, so the generic collection tools refuse that collection, and `telegrafPluginJobs` with it.

### CIM-EMS Tools

Control and interpretation of the [CIM-EMS driver](../cim-ems/README.md) (load flow, state estimation and contingency analysis on a CGMES model).

Always registered (read the driver status and the result points it publishes in `realtimeData`):

- `cim_ems_status`: Start here. Driver instances (alive), CIM-EMS connections and their study settings, last load flow / estimation / contingency status decoded from the `SYS` points, a limit check of the load flow results (branch loading above `loadingLimitPct`, bus voltages outside `vpuMin`..`vpuMax`) and plain-language findings.
- `cim_ems_get_results`: Results of one connection grouped per element: buses (V, VPU, ANG), branches (LOAD, P/Q/I per end and LOSS = P1 + P2) for `LF` or `SE`, one row per contingency for `CA`; filters by substation, voltage level and element, `violationsOnly` sorted by severity, `compareWith` (SE against LF or the reverse, sorted by the largest difference), total branch losses and a glossary of the quantities.
- `cim_ems_get_guide`: How to judge the results (also the resource `json-scada://cim-ems/guide`): what each study computes, status meanings, sign and unit conventions, voltage and loading judgement, normalized residuals and the chi-square test, typical causes of bad data, contingency outcomes.

With the admin tools (through the AdminUI `cimEms/*` routes, so with the same rights and audit trail as the Admin UI **CIM-EMS** tab: an Admin role for all, **CIM-EMS Engineering** for changes and result files):

- Inspection: `cim_ems_list_models` (revisions, validation report), `cim_ems_list_bindings` (revisions, coverage, filtered entries), `cim_ems_list_runs` (load flow with system totals, estimation chi-square, bad data and largest residuals with tags, insecure contingencies per run), `cim_ems_list_requests`, `cim_ems_get_request`.
- Interpretation:
  - `cim_ems_get_estimation_report`: every measurement of the latest estimate with tag, element name, measured, estimated, sigma and normalized residual; hints for typical binding errors (sign, kW/MW scale, phase/line voltage, element open in model or field); bias/RMS per quantity, the substations where residuals concentrate, the chi-square test and the measurements dropped before the estimate, with plain-language findings.
  - `cim_ems_get_contingency_result`: every contingency with its violations (element names, loading %) and `mostViolatedElements`, the elements overloaded by the most outages.
  - `cim_ems_run_statistics`: behaviour over the latest runs (up to 1000): convergence rate, durations, topology changes, frequent snapshot problems, generation/load/losses range, estimator chi-square pass rate and chronic bad data, contingencies most often insecure.
- Binding assistance (matching field tags to CIM objects): `cim_ems_list_model_elements` lists every model value a point can feed (switches, tap changers, P/Q per line or transformer end, V per busbar) with names, substation, voltage level, nominal kV, far end, the automatic matcher's label and its current/proposed binding, filtered by status (`unbound`, `unapproved`, `bound`); `cim_ems_candidate_tags` lists the supervised field points with unit, groups, live value, inferred quantity and current bindings. An assistant matches them substation by substation and saves with `cim_ems_save_bindings` (`upsert` with `approved: true`, `dryRun` first, `elementsArtifactId` to check the model slots).
- Control: `cim_ems_run_now` (immediate study, returns the new run), `cim_ems_import_model` (CGMES zip from a path on the MCP server host), `cim_ems_activate_model`, `cim_ems_rollback_model`, `cim_ems_propose_bindings`, `cim_ems_get_binding_proposal`, `cim_ems_save_bindings` (from the current revision, a proposal or empty; approve rules, removals, upserts; checks every entry against its point: tag exists, analog/digital type, unit against the quantity, not a CIM-EMS result point, one model value per tag; errors on approved entries block the save unless `force`; `dryRun` shows the checks and differences first).

Changes are study requests executed by the active CIM-EMS driver node: the tools wait up to `waitSeconds` and return the request outcome, or `pending` when the driver is not running (start it with `control_driver_process`, driver `CIM-EMS`). Connection settings (cycle, estimation, contingency list) are changed with `update_protocol_connection`. Model packages are never returned, and the generic collection tools still refuse the CIM-EMS collections.

### Registered Resources

- `json-scada://schema`: Provides a detailed text summary of the database structure and key collections.
- `json-scada://custom-developments/guide`: How to develop custom developments (same text as `get_custom_development_guide`).
- `json-scada://system-tags/guide`: The `_System.*` tags of the data processor (same text as `get_system_tags_guide`).
- `json-scada://calculations/guide`: How to create calculated tags, with the formula catalog (same text as `get_calculations_guide`).
- `json-scada://cim-ems/guide`: How to interpret CIM-EMS results (same text as `cim_ems_get_guide`).
- `json-scada://skills/svg-scada`: The svg-scada skill (same text as `get_svg_scada_skill`).

### Registered Prompts

- `custom-development` (`task`, optional `name`, `template`): starts a custom development task with the development guide and the `scadaOpcApi` reference loaded.
- `svg-scada-display` (`task`, optional `file`): starts a display creation/editing task with the svg-scada skill loaded and the steps to bind only existing tags and check with `save_display` `dryRun`.
