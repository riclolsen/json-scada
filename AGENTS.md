# DOX framework

- DOX is highly performant AGENTS.md hierarchy installed here
- Agent must follow DOX instructions across any edits

## Core Contract

- AGENTS.md files are binding work contracts for their subtrees
- Work products, source materials, instructions, records, assets, and durable docs must stay understandable from the nearest applicable AGENTS.md plus every parent AGENTS.md above it

## Read Before Editing

1. Read the root AGENTS.md
2. Identify every file or folder you expect to touch
3. Walk from the repository root to each target path
4. Read every AGENTS.md found along each route
5. If a parent AGENTS.md lists a child AGENTS.md whose scope contains the path, read that child and continue from there
6. Use the nearest AGENTS.md as the local contract and parent docs for repo-wide rules
7. If docs conflict, the closer doc controls local work details, but no child doc may weaken DOX

Do not rely on memory. Re-read the applicable DOX chain in the current session before editing.

## Update After Editing

Every meaningful change requires a DOX pass before the task is done.

Update the closest owning AGENTS.md when a change affects:

- purpose, scope, ownership, or responsibilities
- durable structure, contracts, workflows, or operating rules
- required inputs, outputs, permissions, constraints, side effects, or artifacts
- user preferences about behavior, communication, process, organization, or quality
- AGENTS.md creation, deletion, move, rename, or index contents

Update parent docs when parent-level structure, ownership, workflow, or child index changes. Update child docs when parent changes alter local rules. Remove stale or contradictory text immediately. Small edits that do not change behavior or contracts may leave docs unchanged, but the DOX pass still must happen.

## Hierarchy

- Root AGENTS.md is the DOX rail: project-wide instructions, global preferences, durable workflow rules, and the top-level Child DOX Index
- Child AGENTS.md files own domain-specific instructions and their own Child DOX Index
- Each parent explains what its direct children cover and what stays owned by the parent
- The closer a doc is to the work, the more specific and practical it must be

## Child Doc Shape

- Create a child AGENTS.md when a folder becomes a durable boundary with its own purpose, rules, responsibilities, workflow, materials, or quality standards
- Work Guidance must reflect the current standards of the project or user instructions; if there are no specific standards or instructions yet, leave it empty
- Verification must reflect an existing check; if no verification framework exists yet, leave it empty and update it when one exists

Default section order:
- Purpose
- Ownership
- Local Contracts
- Work Guidance
- Verification
- Child DOX Index

## Style

- Keep docs concise, current, and operational
- Document stable contracts, not diary entries
- Put broad rules in parent docs and concrete details in child docs
- Prefer direct bullets with explicit names
- Do not duplicate rules across many files unless each scope needs a local version
- Delete stale notes instead of explaining history
- Trim obvious statements, repeated rules, misplaced detail, and warnings for risks that no longer exist

## Closeout

1. Re-check changed paths against the DOX chain
2. Update nearest owning docs and any affected parents or children
3. Refresh every affected Child DOX Index
4. Remove stale or contradictory text
5. Run existing verification when relevant
6. Report any docs intentionally left unchanged and why

## User Preferences

When the user requests a durable behavior change, record it here or in the relevant child AGENTS.md

- Track shared Gortex and agent files: `.gortex.yaml` and `.gortexignore` (when used), MCP client configs (`.mcp.json`, `opencode.json`, `.gemini/settings.json` and equivalents), `.claude/settings.json`, `CLAUDE.md`, `AGENTS.md`, `GEMINI.md` and generated skills. Never track local state: `.gortex/`, `.claude/settings.local.json` or anything under `~/.gortex/`.
- Markdown links (including Child DOX Index entries) may only point to files committed to the repository: not untracked, gitignored (`*_PLAN.md`, `/conf`, `/demo-docker/*`) or local-only material. Run `node docs/check-links.mjs` after editing Markdown or renaming files/headings.
- Literal JSON examples in docs, READMEs and skills (fenced `json` blocks, inline `{...}` snippets) must be strict JSON that parses as written: no trailing commas, comments or unquoted keys. Parse them after editing.

## Child DOX Index

### Source Code — [src/](src/AGENTS.md)

All protocol drivers, web UI, data processors, and tools. Contains its own child index covering 25+ components with individual AGENTS.md files:

- [src/AdminUI/](src/AdminUI/AGENTS.md) — Vue.js web admin interface SPA
- [src/mcp-json-scada-db/](src/mcp-json-scada-db/AGENTS.md) — MCP server for AI tooling (data, commands, configuration, operation, health/log diagnosis, displays, calculated and system tags, custom developments, CIM-EMS control, soft-PLC projects, historian views and data models, proxied Grafana MCP tools)
- [src/dnp3-go/](src/dnp3-go/AGENTS.md) — DNP3 client/server (Go, drop-in replacement; the services run it)
- [src/modbus-go/](src/modbus-go/AGENTS.md) — SunSpec client and Modbus client/server (Go, drop-in replacement; the services run it)
- [src/bacnet-go/](src/bacnet-go/AGENTS.md) — BACnet/IP client (Go)
- [src/s7-go/](src/s7-go/AGENTS.md) — Siemens S7 client (Go)
- [src/ads-go/](src/ads-go/AGENTS.md) — Beckhoff ADS (TwinCAT) client, experimental (Go)
- [src/mqtt-go/](src/mqtt-go/AGENTS.md) — MQTT client without Sparkplug B: values, JSONPath, scripts, OPC UA PubSub, files, published tags, commands (Go)
- [src/sparkplugb-go/](src/sparkplugb-go/AGENTS.md) — Sparkplug B primary host, application and edge node (Go)
- [src/ftp-sftp-go/](src/ftp-sftp-go/AGENTS.md) — FTP/FTPS/SFTP file transfer client (Go)
- [src/iec61131-go/](src/iec61131-go/AGENTS.md) — IEC 61131-3 soft-PLC driver (Go, nautilus engine)
- [src/mqtt-sparkplug/](src/mqtt-sparkplug/AGENTS.md) — MQTT/Sparkplug B, deprecated (Node.js)
- [src/uns-publisher/](src/uns-publisher/AGENTS.md) — MQTT Unified Namespace publisher of the equipment models (Node.js)
- [src/server_realtime_auth/](src/server_realtime_auth/AGENTS.md) — Realtime WebSocket server (Node.js)
- [src/calculations/](src/calculations/AGENTS.md) — Calculations engine (Go)
- [src/mongowr/](src/mongowr/AGENTS.md) — 1-way replication: MongoDB writer (Node.js)
- [src/mongofw/](src/mongofw/AGENTS.md) — 1-way replication: MongoDB forwarder (Node.js)
- [src/cs_custom_processor/](src/cs_custom_processor/AGENTS.md) — Custom processor (TypeScript)
- [src/cs_data_processor/](src/cs_data_processor/AGENTS.md) — Data processor (Node.js)
- [src/cs_data_processor-go/](src/cs_data_processor-go/AGENTS.md) — Data processor (Go, drop-in alternative)
- [src/process_pg_sql/](src/process_pg_sql/AGENTS.md) — PostgreSQL loader of the SQL files queued in `sql/` (Node.js)
- [src/OPC-UA-Client-Go/](src/OPC-UA-Client-Go/AGENTS.md) — OPC UA client (Go)
- [src/OPC-UA-Server/](src/OPC-UA-Server/AGENTS.md) — OPC UA server (Node.js)
- [src/OPC-DA-Client/](src/OPC-DA-Client/AGENTS.md) — OPC DA client (.NET Core)
- [src/OPC-DA-Server/](src/OPC-DA-Server/AGENTS.md) — OPC DA server (.NET Framework)
- [src/iec60870-5/](src/iec60870-5/AGENTS.md) — IEC 60870-5-101/103/104 clients and servers (Go)
- [src/iec61850/iec61850_client/](src/iec61850/iec61850_client/AGENTS.md) — IEC 61850 MMS client (Go)
- [src/iec61850/iec61850_server/](src/iec61850/iec61850_server/AGENTS.md) — IEC 61850 MMS server (Go)
- [src/iccp/](src/iccp/AGENTS.md) — ICCP TASE.2 client/server drivers (Go)
- [src/telegraf-go/](src/telegraf-go/AGENTS.md) — TELEGRAF driver: any Telegraf input or output plugin in managed processes, and external agents over HTTP (Go)
- [src/n8n-client/](src/n8n-client/AGENTS.md) — n8n workflow-automation driver (Node.js)
- [src/plc4j-client/](src/plc4j-client/AGENTS.md) — Various PLC protocols client via PLC4X (Java)
- [src/camera-onvif/](src/camera-onvif/AGENTS.md) — ONVIF camera (Node.js)
- [src/alarm-analytics/](src/alarm-analytics/AGENTS.md) — Alarm analytics service: chatter control in the drivers, alarm incidents and sensor health, with their simulator (Go)
- [src/cim-ems/](src/cim-ems/AGENTS.md) — CIM/CGMES EMS driver (Python)
- Plus tools & utilities detailed in [src/AGENTS.md](src/AGENTS.md) (Node.js, Go, C#, C, Python, PHP)


### Platform Configurations

- [platform-windows/](platform-windows/AGENTS.md) — Windows installer, services, batch scripts, runtimes
- [platform-ubuntu/](platform-ubuntu/AGENTS.md) — Ubuntu 24.04 and 26.04 automated installer & config (one installer, x86-64 and ARM64)
- [platform-rhel/](platform-rhel/AGENTS.md) — RHEL / Rocky / Alma 9 and 10 installer & config (one installer, x86-64 and ARM64)
- [platform-linux/](platform-linux/AGENTS.md) — Generic Linux build/export/restart scripts

### Configuration

- [conf-templates/](conf-templates/AGENTS.md) — template config files for all services: Nginx, MongoDB, PostgreSQL, Node.js apps, protocol drivers, Supervisor, TLS certs, Grafana dashboards
- `conf/` — central application configuration: `json-scada.json`, OPC UA TLS certs in `conf/opcua/` (see [conf/README.md](conf/README.md); no committed AGENTS.md, root rules apply)

### Documentation — [docs/](docs/AGENTS.md)

Installation guides, architecture docs, schemas, developer guides.

### Database Scripts

- [sql/](sql/AGENTS.md) — PostgreSQL/TimescaleDB DDL and maintenance scripts
- [mongo_seed/](mongo_seed/AGENTS.md) — MongoDB initialization and seed data

### SCADA Displays — [svg/](svg/AGENTS.md)

SVG synoptic display files with embedded SCADA JSON markup for real-time visualization.

### Docker Demo — `demo-docker/` (see [demo-docker/README.md](demo-docker/README.md); no committed AGENTS.md, root rules apply)

Docker Compose setup for full JSON-SCADA demo stack.

### Others

- `compile-docker/` — Docker Compose build of the demo binaries (Go drivers, PLC4J) and Node.js modules into `demo-docker/bin` and `src/`; keep its service set in step with the root `Dockerfile` build stages and `demo-docker/docker-compose.yaml` (see [compile-docker/README.md](compile-docker/README.md))
- `README.md` — authoritative project front page; `index.md` is generated from it by `node docs/sync-index.mjs` (never edit `index.md` by hand). After changing either file or any heading they link to, run `node docs/sync-index.mjs --check` (fails on a stale `index.md` or a broken link/anchor)
- `Dockerfile` — Build on the same Ubuntu 24.04 base for native modules and CIM-EMS. Copy the prepared runtime filesystem into the final image without the build toolchains. Keep only PostgreSQL in both Grafana bundled plugin directories and disable automatic preinstallation. Keep the OPC UA server's XDG certificate store on the writable `conf` folder. Keep `src/custom-developments` writable by `jsonscada` for project restore. Declare no `VOLUME` (no anonymous volumes): persistence is by named volumes the user mounts, listed in the Dockerfile and the [Docker image guide](docs/docker_image.md).
- The final images set no `PG*` variables, which would override `postgresqlConnectionString`. They rewrite the template URI to the `postgres` user, and `docker-start.py` adds the field to a configuration kept from an older image. Database init commands must name their user
- The Grafana and Metabase database settings of the all-in-one images are image `ENV`, removed at build from the copied supervisor files so that `docker run --env` works. Keep the values equal to those of the `platform-ubuntu` files
- `.dockerignore` excludes host builds, benchmarks and local PostgreSQL queues. Keep SQL initialization scripts and both Linux ICCP architectures available to the build. Prune TypeScript development dependencies and keep packaged PLC4J and ICCP executables only in `bin/`.
- `docker-pack.py`, `docker-metabase.py`, `docker-start.py` — Target at most 1,547,786,311 compressed layer bytes for the published amd64 image (half the 3,095,572,623-byte baseline). Allow offline first-start extraction. Verify the original Metabase JAR checksum, skip mounted data and leave the [Swarm commands](docs/docker_image.md) usable without root. Test a clean start and restart before release.
- `Dockerfile.percona` — Alternative image with Percona Server for MongoDB 9.0 (server, `mongos`, `mongosh` and database tools all from Percona's psmdb-90 repository; no MongoDB repository). Must stay identical to `Dockerfile` except its header comment and MongoDB section: apply every other `Dockerfile` change to both
- `docker-dbx.py` seeds local MongoDB and PostgreSQL profiles once per `/var/lib/dbx` workspace. Both all-in-one images package DBX Web for amd64 and arm64. Only Supervisor enables the admin proxy. Keep port 4224 on loopback.
- `supervisord.conf` — Process manager config of the Docker image; its `[include]` must keep `/app/json-scada/conf/supervisor.d/*.ini`, where the AdminUI creates driver instance programs
- `.idx/` — IDX development environment config
- `.agents/skills/` — agent skills; `svg-scada` has an identical copy under `svg/.agents/skills/` (see [svg/AGENTS.md](svg/AGENTS.md))
- Generated Gortex skills live under `.agents/skills/`, `.claude/skills/generated/`, and `.opencode/skills/`. After regeneration, keep the GCX1 format note as plain text wherever Gortex links it to the absent local `wire-format.md`.
- `.agents/skills/ads-configuration/SKILL.md` — configuring and troubleshooting the Beckhoff ADS driver, also published through MCP. The [driver README](src/ads-go/README.md) owns the settings and behavior.
- `.agents/skills/iec61131-programming/SKILL.md` — soft-PLC programming and deployment workflow, also published through MCP. The [driver README](src/iec61131-go/README.md) owns the project format and runtime configuration.
- `.agents/skills/json-scada-data-modelling/SKILL.md` — discover equipment bindings and generate quality-aware PostgreSQL/TimescaleDB views; also published through MCP with its `assets/` (examples and the `assets/library/` equipment model templates), whose PostgreSQL tools it uses. Keep examples aligned with [historian DDL](sql/create_tables.sql) and outside the SQL loader queue.
- `.agents/skills/high-performance-hmi/SKILL.md` — ANSI/ISA-101 High Performance HMI display design, build and audit; also published through MCP with its `references/` and `assets/hp-l2-template.svg`. It decides what to draw; the `svg-scada` skill owns the markup. Keep its engine facts and widget patterns in step with `src/AdminUI/src/lib/sage/sageEngine.js`.
- `.agents/skills/json-scada-docker-ha/SKILL.md` — agent workflow for Docker configuration, three-node Swarm redundancy, and failover validation. Deployment commands and templates are owned by the [Docker image guide](docs/docker_image.md) and [configuration templates](conf-templates/AGENTS.md).
- `.github/` — GitHub CI templates

<!-- gortex:communities:start -->
## Community Skills

| Area | Description | Explore |
|------|-------------|---------|
| Opc Ua Client Go 50 Dirs | 2969 symbols | `analyze(operation:"communities", id:"community-377")` |
| Svgcanvas Core 73 Dirs | 1795 symbols | `analyze(operation:"communities", id:"community-695")` |
| Internal Serverapp 30 Dirs | 1624 symbols | `analyze(operation:"communities", id:"community-356")` |
| Src Tools 29 Dirs | 1623 symbols | `analyze(operation:"communities", id:"community-465")` |
| Daaehdaclient Hda 10 Dirs | 1598 symbols | `analyze(operation:"communities", id:"community-528")` |
| Daaehdaclient Da 10 Dirs | 1202 symbols | `analyze(operation:"communities", id:"community-524")` |
| Internal Srvapp 30 Dirs | 1175 symbols | `analyze(operation:"communities", id:"community-412")` |
| Cs Data Processor Go 24 Dirs | 1060 symbols | `analyze(operation:"communities", id:"community-266")` |
| Cs Data Processor Go 23 Dirs | 1017 symbols | `analyze(operation:"communities", id:"community-401")` |
| Opc Ua Client Go 24 Dirs | 979 symbols | `analyze(operation:"communities", id:"community-425")` |
| 10 Dirs | 969 symbols | `analyze(operation:"communities", id:"community-288")` |
| Opc Ua Client Go 17 Dirs | 701 symbols | `analyze(operation:"communities", id:"community-262")` |
| Internal Serverapp 6 Dirs | 595 symbols | `analyze(operation:"communities", id:"community-369")` |
| Iec61850 Iec61850 Client 4 Dirs | 594 symbols | `analyze(operation:"communities", id:"community-418")` |
| Internal Sunspecapp 3 Dirs | 502 symbols | `analyze(operation:"communities", id:"community-494")` |
| Iec61850 Iec61850 Server 1 Dirs | 502 symbols | `analyze(operation:"communities", id:"community-434")` |
| Cs Data Processor Go 3 Dirs | 436 symbols | `analyze(operation:"communities", id:"community-310")` |
| Cs Data Processor Go 1 Dirs Handlechange | 426 symbols | `analyze(operation:"communities", id:"community-312")` |
| Technosoftware Daaehdaclient 12 Dirs | 422 symbols | `analyze(operation:"communities", id:"community-251")` |
| Iccp Iccp Client 2 Dirs | 406 symbols | `analyze(operation:"communities", id:"community-389")` |

<!-- gortex:communities:end -->
