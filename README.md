<a href="https://github.com/riclolsen/json-scada/">
  <img src="src/AdminUI/public/images/json-scada.svg" alt="{json:scada} logo" align="right" height="56" />
</a>

# {json:scada}

**Open-source AI-ready SCADA/EMS/IIoT/Gateway platform centered on MongoDB.**

Connect substation and plant equipment, monitor live SVG diagrams, investigate alarms and sequence-of-events, run IEC 61131-3 control logic, and automate workflows from a modern web interface.

[![License: GPL v3](https://img.shields.io/badge/license-GPLv3-blue)](LICENSE)
[![Platforms](https://img.shields.io/badge/platforms-Linux%20x86--64%20%7C%20ARM64%20%7C%20Windows-informational)](https://github.com/riclolsen/json-scada/blob/master/docs/install.md)
[![Latest Release](https://img.shields.io/github/v/release/riclolsen/json-scada?include_prereleases)](https://github.com/riclolsen/json-scada/releases/latest)
[![Ask DeepWiki](https://img.shields.io/badge/Ask-DeepWiki-0A66C2)](https://deepwiki.com/riclolsen/json-scada)

[Quick Start](#quick-start) · [Screenshots](#screenshots) · [Protocols](#protocols) · [Architecture](#architecture) · [Documentation](#documentation) · [Online Demo](#online-demo) · [Enterprise Services](#contributing-license--enterprise-services)

> **Production-proven:** **5 years** of continuous operation in **2 large control centers** (~90,000 tags across 80+ substations) and as local station HMI at **~40 substations up to 230 kV** (Brazil). Over **3 years** of continuous operation in **8 substations up to 400 kV** (India).

## Quick Start

Start the all-in-one demo locally with Docker (binds the web UI to localhost only):

```bash
docker run -d --name json_scada -p 127.0.0.1:8080:80 ricardolo/json-scada:latest
```

1. Wait ~30–60 seconds for MongoDB, PostgreSQL/TimescaleDB, and drivers to initialize, then open **[http://127.0.0.1:8080](http://127.0.0.1:8080)**.
2. Sign in with `admin` / `jsonscada` (demo credentials - **change before any network exposure**).
3. Open **Display Viewer** to navigate screens.
4. Activate/configure protocol services at **Admin | Driver Instances** and **Connections**.
5. Activate CIM-EMS and MCP at **Admin | System**, SoftPLC at **Admin | Driver Instances | IEC61131**.

For full port mappings (`2404`, `20000`, `4840`, `6001`, `9000`), Podman, and three-node Swarm HA, see the [Docker Image Guide](https://github.com/riclolsen/json-scada/blob/master/docs/docker_image.md).

## Why {json:scada}?

- **Mainstream IT stack, no vendor lock-in** - Built on MongoDB, PostgreSQL/TimescaleDB (historian), and Grafana/Metabase. Unlimited tags, connections, servers, and users.
- **Scales from edge to control center** - Modular distributed architecture. Run lightweight TLS acquisition nodes on ARM64/Raspberry Pi up to sharded MongoDB clusters, three-node Swarm HA, or 1-way air-gapped replication (data diode/tap).
- **Complete station & grid HMI** - Live SVG synoptics, Alarms & Events viewers, Tabular & Log viewers, RBAC with JWT and LDAP/AD, plus Inkscape and web-based SVG display editors.
- **Built-in control & power-grid EMS** - Embedded [IEC 61131-3 soft-PLC](https://github.com/riclolsen/json-scada/blob/master/src/iec61131-go/README.md) (`ST`, `LD`, `FBD`, `SFC`) and [CIM/CGMES EMS](https://github.com/riclolsen/json-scada/blob/master/src/cim-ems/README.md) (load flow, state estimation, contingency analysis).
- **Security auditing out of the box** - Field drivers report malformed frames, unexpected peers, TLS issues, and unauthorized commands to the [Security Events](https://github.com/riclolsen/json-scada/blob/master/docs/schema.md#secevents-collection) log.
- **AI/automation-ready** - Includes an [MCP server](https://github.com/riclolsen/json-scada/blob/master/src/mcp-json-scada-db/README.md), Skills, Apollo GraphQL API, bidirectional [Node-RED](https://github.com/riclolsen/json-scada/blob/master/docs/nodered-integration.md) and [n8n](https://github.com/riclolsen/json-scada/blob/master/docs/n8n-integration.md) drivers, and [custom app templates](https://github.com/riclolsen/json-scada/blob/master/src/custom-developments/README.md).

## Screenshots

[Display Viewer](docs/screenshots/01-display.png) · [Alarms Viewer](docs/screenshots/02-alarms.png) · [Events Viewer](docs/screenshots/04-events.png) · [Tabular Station View](docs/screenshots/06-station.png) · [CIM-EMS](docs/screenshots/05-cim-ems.png) · [Driver Instances](docs/screenshots/12-drivers.png) · [SVG Editor (Inkscape)](docs/screenshots/editor.png) · [Watch Demo Video](https://www.youtube.com/watch?v=9bEVr504mMA)

<details>
<summary>Open UI gallery &amp; animated tour (9.2 MB GIF)</summary>

| Display Viewer | Tags Editor |
| --- | --- |
| ![Display Viewer](docs/screenshots/01-display.png) | ![Tags Editor](docs/screenshots/14-tags.png) |

| Alarms Viewer | Sequence of Events |
| --- | --- |
| ![Alarms Viewer](docs/screenshots/02-alarms.png) | ![Events Viewer](docs/screenshots/04-events.png) |

| Driver Instances | CIM-EMS Models |
| --- | --- |
| ![Driver Instances](docs/screenshots/12-drivers.png) | ![CIM-EMS](docs/screenshots/05-cim-ems.png) |

- [Animated tour GIF (`anim-screenshots.gif`, 9.2 MB)](docs/screenshots/anim-screenshots.gif)
- [YouTube demo walkthrough](https://www.youtube.com/watch?v=_fX66yUCrEM)

</details>

## Protocols

All major utility, industrial, and IIoT protocols run as modular, redundancy-aware drivers writing into MongoDB:

| Domain | Protocol | Drivers | Highlights |
| --- | --- | --- | --- |
| **Power & Utility** | IEC 61850 MMS | [Client](https://github.com/riclolsen/json-scada/blob/master/src/iec61850/iec61850_client/README.md) · [Server](https://github.com/riclolsen/json-scada/blob/master/src/iec61850/iec61850_server/README.md) | Go, TCP/TLS |
| **Power & Utility** | IEC 60870-5-104 | [Client](https://github.com/riclolsen/json-scada/blob/master/src/iec60870-5/cmd/iec104client/README.md) · [Server](https://github.com/riclolsen/json-scada/blob/master/src/iec60870-5/cmd/iec104server/README.md) | Go, TCP/TLS |
| **Power & Utility** | IEC 60870-5-101 / 103 | [101 Client](https://github.com/riclolsen/json-scada/blob/master/src/iec60870-5/cmd/iec101client/README.md) · [101 Server](https://github.com/riclolsen/json-scada/blob/master/src/iec60870-5/cmd/iec101server/README.md) · [103 Client](https://github.com/riclolsen/json-scada/blob/master/src/iec60870-5/cmd/iec103client/README.md) | Go, Serial/TCP |
| **Power & Utility** | DNP3 | [Client](https://github.com/riclolsen/json-scada/blob/master/src/dnp3-go/cmd/dnp3client/README.md) · [Server](https://github.com/riclolsen/json-scada/blob/master/src/dnp3-go/cmd/dnp3server/README.md) | Go, TCP/UDP/TLS/Serial |
| **Power & Utility** | ICCP / TASE.2 | [Client](https://github.com/riclolsen/json-scada/blob/master/src/iccp/iccp-client/README.md) · [Server](https://github.com/riclolsen/json-scada/blob/master/src/iccp/iccp-server/README.md) | Go, TCP/TLS |
| **Industrial & PLC** | Modbus | [Client](https://github.com/riclolsen/json-scada/blob/master/src/modbus-go/cmd/modbusclient/README.md) · [Server](https://github.com/riclolsen/json-scada/blob/master/src/modbus-go/cmd/modbusserver/README.md) | Go, TCP/TLS/RTU/RTU-over-TCP, all byte orders |
| **Industrial & PLC** | Siemens S7 | [Client](https://github.com/riclolsen/json-scada/blob/master/src/s7-go/README.md) | Go, S7-300/400/1200/1500, absolute addresses, grouped reads, commands |
| **Industrial & PLC** | Beckhoff ADS | [Client](https://github.com/riclolsen/json-scada/blob/master/src/ads-go/README.md) | Go, TwinCAT variables by name, commands, notifications, auto-tags; experimental, not tried on TwinCAT |
| **Solar** | SunSpec | [Client](https://github.com/riclolsen/json-scada/blob/master/src/modbus-go/cmd/sunspecclient/README.md) | Go, model discovery & auto-tags |
| **Building Automation** | BACnet/IP | [Client](https://github.com/riclolsen/json-scada/blob/master/src/bacnet-go/README.md) | Go, Who-Is/BBMD discovery, COV, auto-tags, prioritized writes |
| **File Transfer** | FTP / FTPS / SFTP | [Client](https://github.com/riclolsen/json-scada/blob/master/src/ftp-sftp-go/README.md) | Go, device file retrieval and sending, COMTRADE records |
| **Industrial & PLC** | Apache PLC4X | [PLC4J Client](https://github.com/riclolsen/json-scada/blob/master/src/plc4j-client/README.md) | S7, Modbus, and PLC4X protocols |
| **Industrial & PLC** | IEC 61131-3 Soft-PLC | [Soft-PLC](https://github.com/riclolsen/json-scada/blob/master/src/iec61131-go/README.md) | Go (`nautilus` engine), ST/LD/FBD/SFC |
| **OPC** | OPC UA | [Client](https://github.com/riclolsen/json-scada/blob/master/src/OPC-UA-Client-Go/README.md) · [Server](https://github.com/riclolsen/json-scada/blob/master/src/OPC-UA-Server/README.md) | Go client, Node.js server + HDA + PubSub |
| **OPC** | OPC DA | [Client](https://github.com/riclolsen/json-scada/blob/master/src/OPC-DA-Client/README.md) · [Server](https://github.com/riclolsen/json-scada/blob/master/src/OPC-DA-Server/README.md) | .NET (Windows) |
| **IIoT** | MQTT / Sparkplug B (deprecated) | [Client](https://github.com/riclolsen/json-scada/blob/master/src/mqtt-sparkplug/README.md) | Use the MQTT and Sparkplug B drivers instead |
| **IIoT** | MQTT | [Client](https://github.com/riclolsen/json-scada/blob/master/src/mqtt-go/README.md) | Go, TCP/TLS/WebSocket, JSONPath, scripts, OPC UA PubSub (JSON and UADP, receive and publish), files, auto-tags, tag publishing, commands |
| **IIoT** | Sparkplug B | [Primary host, application, edge node](https://github.com/riclolsen/json-scada/blob/master/src/sparkplugb-go/README.md) | Go, Sparkplug 3.0 over TCP/TLS/WebSocket, births & auto-tags, several brokers, commands |
| **IIoT** | MQTT Unified Namespace | [Publisher](https://github.com/riclolsen/json-scada/blob/master/src/uns-publisher/README.md) | Equipment models as ISA-95 topics and JSON, store-and-forward, TLS |
| **IIoT** | Telegraf | [Telegraf manager](https://github.com/riclolsen/json-scada/blob/master/src/telegraf-go/README.md) | Go, runs Telegraf: SNMP, CPU, disk, memory, network and MongoDB inputs, any other input or output plugin, external agents over HTTPS, preview before saving |
| **Video** | ONVIF | [Camera](https://github.com/riclolsen/json-scada/blob/master/src/camera-onvif/README.md) | PTZ & RTSP video |
| **Power & Utility** | CIM/CGMES-EMS | [CIM-EMS](https://github.com/riclolsen/json-scada/blob/master/src/cim-ems/README.md) | CIM/CGMES-EMS studies |

## Modules

<details>
<summary><strong>Backend</strong> — MongoDB and Node.js at the center of the system</summary>

MongoDB holds the real-time tag database, configuration, users and roles, and the Sequence of Events. Drivers and processors exchange data and commands through it, and follow changes with change streams. Node.js services provide the web server and the main data processing.

- **One source of truth.** Every protocol driver writes to the same collections, so a new module only needs to read and write MongoDB. A replica set adds database redundancy.
- **Process the data.** The change stream data processor, available in Node.js and in Go, updates point values, raises alarms and events and feeds the historian.
- **Serve clients securely.** The realtime server authenticates users with JWT or LDAP/AD, enforces role rights and offers HTTP, WebSocket and GraphQL APIs.

[Database schema](docs/schema.md) · [Realtime server and authentication](src/server_realtime_auth/README.md) · [Data processor (Node.js)](src/cs_data_processor/README.md)

</details>

<details>
<summary><strong>Frontend</strong> — Web interface, AdminUI and viewers</summary>

Operators and administrators work in a web browser, on desktop or mobile devices, with no client to install. The AdminUI, built with Vue.js, is the single entry point to the viewers and to the configuration of the system.

- **Monitor live.** The Display Viewer shows SVG diagrams updated in real time, and the Tabular Viewer lists points by station and bay.
- **Follow alarms and events.** The Alarms Viewer acknowledges and filters alarms, and the Events Viewer shows the Sequence of Events.
- **Operate.** Users with the required rights send commands, substitute values and block points from the point dialog of the viewers.
- **Administer.** Manage users and roles, tags, driver instances, connections and services.
- **Draw displays in the browser.** With the web-based SVG editor, built on SVG-Edit, administrators create and change synoptic diagrams and bind their objects to tags, with no desktop software. The customized Inkscape editor remains an option.

[AdminUI and viewers](src/AdminUI/README.md) · [Web SVG editor](src/svg-display-editor/README.md) · [Custom web applications](src/custom-developments/README.md)

</details>

<details>
<summary><strong>MCP</strong> — Connect AI assistants to SCADA data</summary>

The Model Context Protocol (MCP) server connects AI assistants to {json:scada} over standard input/output or Streamable HTTP. An assistant can follow a question from a display down to the field connection that supplies its data.

- **Explore a display.** Read an SVG diagram, identify the tags bound to its elements and compare live readings with historical values.
- **Diagnose a stale reading.** Check point quality, driver status and connection health, then search process logs for errors around the last update.
- **Act on findings.** The server can send commands to control points. Optional administration tools use configured AdminUI credentials to manage tags and connections, restart services and deploy PLC projects.

It also helps developers and integrators build on the platform. Saving displays and calculated tags, and all soft-PLC tools, need the administration tools.

- **Create displays.** Guidance for SVG markup and High Performance HMI design, with validation of labels and tag references before saving.
- **Build web apps.** A development guide, API reference and prompt for [custom applications](src/custom-developments/README.md), plus checks of their builds and referenced tags.
- **Develop control logic.** Check calculated-tag designs with a value preview. Compile-check, save, deploy and roll back IEC 61131-3 projects.
- **Query and visualize data.** Inspect MongoDB, run read-only PostgreSQL queries, manage SQL views and work with Grafana dashboards through proxied Grafana MCP tools (writes follow the administration setting by default).
- **Load skills over MCP.** Compatible clients get instructions for GraphQL integrations, protocol driver development and driver configuration without a repository checkout.

[MCP server setup and tools](src/mcp-json-scada-db/README.md)

</details>

<details>
<summary><strong>Data Modelling</strong> — Shape historian data into equipment views</summary>

Turn raw tag history into models that engineers and BI tools understand. Administrators edit, preview and deploy them in the AdminUI (**Engineering > Equipment Models**). An AI assistant can also build them: it discovers how equipment is bound to tags, then builds PostgreSQL/TimescaleDB views with one column per equipment attribute, quality flags and aggregates.

- **Describe equipment once.** JSON data models and reusable equipment templates map tags to named attributes such as voltage, state or flow.
- **Review before deploying.** The MCP server validates and compiles a model, previews the SQL and sample rows, and records deployments for audit.
- **Manage views safely.** The AdminUI deploys each model in one transaction. Over MCP, views are created, replaced and dropped only through the `create_postgresql_view`, `update_postgresql_view` and `delete_postgresql_view` tools.

[Data modelling skill](.agents/skills/json-scada-data-modelling/SKILL.md) · [MCP server tools](src/mcp-json-scada-db/README.md)

</details>

<details>
<summary><strong>UNS Publisher</strong> — Share equipment models over MQTT</summary>

The publisher sends the assets of deployed equipment models to an MQTT broker as a Unified Namespace, so that MES, analytics and other consumers can read plant data by equipment rather than by tag. It only publishes, so it cannot be used to change the process.

- **Organize by plant structure.** ISA-95 topics carry plain JSON with units, quality and source times, sent when values or quality change.
- **Ride through broker outages.** Changes are stored on disk, within configurable limits, and replayed in order with their original times after reconnecting.
- **Set up in AdminUI.** Configure the broker under **Engineering > Equipment Models > Unified Namespace**, then turn on publishing in each model.

[Unified Namespace publisher](src/uns-publisher/README.md)

</details>

<details>
<summary><strong>CIM-EMS</strong> — Analyze power networks</summary>

CIM-EMS combines a CIM/CGMES network model with SCADA measurements and switch states. Engineers can import a model revision, review how equipment maps to tags and run studies on a schedule or on demand. The driver publishes results as tags for use in displays and trends.

- **Load flow** calculates bus voltages and power flows through the network.
- **State estimation** combines measurements to estimate network conditions and flags readings that disagree with the estimate.
- **N-1 contingency analysis** simulates individual equipment outages to identify cases that could cause operating limit violations.

The [Svedala demo](src/cim-ems/README.md#svedala-demo) pairs a simulated field network with an overview and single-line diagrams for 58 substations.

[CIM-EMS configuration and examples](src/cim-ems/README.md)

</details>

<details>
<summary><strong>Soft PLC</strong> — Run IEC 61131-3 control logic</summary>

The built-in IEC 61131-3 runtime executes control programs in cyclic tasks. Each PLC connection runs a project that can combine Structured Text (ST), Ladder Diagram (LD), Function Block Diagram (FBD) and Sequential Function Chart (SFC).

- **Connect logic to the plant.** Read SCADA tags as inputs, publish program variables with units and alarms, accept operator setpoints and issue commands through field drivers.
- **Manage revisions.** Use **PLC Programs** in AdminUI to check and save a project, deploy a version or roll back to a previous one.
- **Try a control loop.** In the [level control demo](src/iec61131-go/examples/level_control/README.md), a PID controller adjusts an inlet valve as pump demand changes. The display shows tank level, alarms and trends.

[Soft PLC programming and deployment](src/iec61131-go/README.md)

</details>

<details>
<summary><strong>File Transfer</strong> — Collect disturbance records and device files</summary>

Field files, such as COMTRADE disturbance records, are moved between devices and the system and kept in MongoDB. The AdminUI **Files** page lists what a device holds and retrieves it on request, and a connection can also be set to retrieve new files automatically. File transfer is off until enabled in each connection, and retrieving, deleting and sending files are separate role rights.

- **Use the protocols already in place.** IEC 61850, DNP3, IEC 60870-5-101/103/104, OPC UA and BACnet clients transfer files, and an FTP/FTPS/SFTP driver covers other devices and servers. What can be listed, deleted or sent depends on the protocol.
- **View records.** A built-in COMTRADE viewer opens stored or local records, and files can be downloaded and exported.
- **Serve and receive.** IEC 61850, DNP3 and IEC 60870-5-101/104 servers can offer published files and, when allowed per connection, receive uploads into quarantine.

[File transfer data and settings](docs/schema.md#file-transfer) · [FTP/FTPS/SFTP driver](src/ftp-sftp-go/README.md)

</details>

<details>
<summary><strong>Telegraf</strong> — Collect infrastructure metrics and publish tags through Telegraf plugins</summary>

The TELEGRAF driver runs [Telegraf](https://github.com/influxdata/telegraf) for you and turns its metrics into tags, so servers, network equipment and databases can be monitored next to the process data. It can also send tag values to other systems through any Telegraf output.

- **Collect.** Ready-made forms cover CPU, disk, memory, network response, SNMP and MongoDB. Any other input plugin of the installed Telegraf is configured in AdminUI from the list of its plugins, and **Preview** shows the tags a draft would create before anything is saved.
- **Publish.** A connection in output mode sends chosen tag groups through an output plugin, such as MQTT.
- **Receive from agents.** Telegraf agents on other hosts send their metrics over HTTPS, with a user name, a password and an optional list of allowed addresses.
- **Stay safe.** Plugins that run commands or use files of the host are refused, and credentials stay in a secrets file on each node, not in the database. A state change raises an alarm but no SOE record, and commands are not supported.

[Settings, redundancy and measured limits](src/telegraf-go/README.md)

</details>

<details>
<summary><strong>Alarm analytics</strong> — Calm the points that flood the alarm list, and see one trip as one incident</summary>

A contact that bounces or a noisy sensor can fill the alarm list and load every service. The `alarm-analytics` service finds such points in the historian and limits them in the protocol driver, so their extra values never reach the database.

- **Start by observing.** The service only records what it would do until a policy tells it to act.
- **Keep what matters.** Protection trips, priority 0 points, breakers and inputs of calculations are never touched. The last value always arrives, and a released point that is in alarm raises its alarm.
- **Shelve by hand.** Operators can silence a point for a limited time, or stop its scan while equipment is out of service, with a reason. **Suppressed Points** in AdminUI shows every one of them.
- **Read a trip as one card.** The Incidents mode of the Alarms Viewer groups the alarms of one event with its probable cause and the reasons for it. Priority 0 alarms always keep their own row.
- **Find the sensors that got worse.** The Sensor Health page lists analog points with more noise than usual, spikes or a wrong clock, compared with their own past weeks, and drift against the state estimator or a second sensor.

[Levels, policies, incidents, sensor health and known limits](src/alarm-analytics/README.md)

</details>

<details>
<summary><strong>Security Events</strong> — Investigate protocol and access problems</summary>

Protocol drivers record unexpected peers, malformed messages, TLS handshake failures and unauthorized commands. Users with the `viewSecEvents` permission can investigate these records in **Security Events** in AdminUI.

- **Narrow the search.** Filter by minimum severity and category. Enable automatic refresh to watch for new events while troubleshooting a connection.
- **Trace the source.** Use the timestamp, node, driver and connection to locate the affected service. Where available, peer addresses and session IDs help distinguish clients on the same connection.
- **Interpret repeated events.** Drivers may combine identical events within one second. Check the count when assessing frequency. The `secEventsRetentionDays` setting controls how long records remain available.

[Event fields and retention](docs/schema.md#secevents-collection)

</details>

<details>
<summary><strong>Historian</strong> — Keep and analyze time series</summary>

The historian stores tag values and their changes over time in PostgreSQL/TimescaleDB, alongside the real-time MongoDB database. Data processors queue SQL files that a loader service writes to the database, so field data collection is not blocked while the historian is unavailable.

- **Store history.** Values are written to the `hist` table according to each point's historian settings (period and dead band). The latest value of each tag is kept in `realtime_data`.
- **Keep ingestion running.** While PostgreSQL is unreachable, files accumulate in the `sql/` queue folder and load in order when the database returns.
- **Analyze.** Use trends in the web interface, Grafana and Metabase dashboards, and SQL queries over the stored series.

[Historian loader (process_pg_sql)](src/process_pg_sql/README.md) · [Database scripts](sql/AGENTS.md)

</details>

<details>
<summary><strong>1-way replication</strong> — Copy data across air-gapped networks</summary>

The `mongofw` forwarder and the `mongowr` writer copy real-time data from a source system to a destination system over UDP, with no return path. This suits data diodes, tap devices and firewalls that only permit one direction.

- **Forward changes.** `mongofw` captures point changes and security events from MongoDB change streams, then compresses and broadcasts them.
- **Keep both sides consistent.** An hourly point-list sync creates, renames and deletes points on the destination. Missed security events are replayed within a configurable interval.
- **Detect loss.** `mongowr` tracks message sequence numbers and logs gaps as lost messages.

[Forwarder (mongofw)](src/mongofw/README.md) · [Writer (mongowr)](src/mongowr/README.md)

</details>

## Architecture


<details>
<summary>View Architecture Diagram</summary>

![{json:scada} Architecture](docs/JSON-SCADA-Architecture.svg)

Field drivers ingest telemetry and execute commands via **MongoDB**, which holds real-time tag state, configuration, users/RBAC, and the Sequence of Events (SOE). **Change-stream processors** ([Node.js](https://github.com/riclolsen/json-scada/blob/master/src/cs_data_processor/README.md) or [Go](https://github.com/riclolsen/json-scada/blob/master/src/cs_data_processor-go/README.md)) and [Calculations](https://github.com/riclolsen/json-scada/blob/master/src/calculations/README.md) react asynchronously to tag updates, driving alarms, the **PostgreSQL/TimescaleDB** historian, Grafana/Metabase analytics, and the [Realtime WebSocket / GraphQL server](https://github.com/riclolsen/json-scada/blob/master/src/server_realtime_auth/README.md).

[Database Schema](https://github.com/riclolsen/json-scada/blob/master/docs/schema.md) · [Realtime Data Path Benchmark](https://github.com/riclolsen/json-scada/blob/master/src/benchmark/README.md) · [1-Way Air-Gapped Replication (`mongofw` / `mongowr`)](https://github.com/riclolsen/json-scada/blob/master/src/mongofw/README.md)


</details>


## Documentation

### Install & Deploy
- [User Guide](https://json-scada.github.io/json-scada-user-guide/)
- [Generic Installation Guide](https://github.com/riclolsen/json-scada/blob/master/docs/install.md) · [Configuration (`json-scada.json`)](https://github.com/riclolsen/json-scada/blob/master/conf/README.md)
- [Docker Image](https://github.com/riclolsen/json-scada/blob/master/docs/docker_image.md) · [Three-Node Redundant Docker Swarm](https://github.com/riclolsen/json-scada/blob/master/docs/docker_image.md#three-node-redundant-docker-swarm) · [Docker Compose Demo](https://github.com/riclolsen/json-scada/blob/master/demo-docker/README.md)
- [Ubuntu 24.04/26.04 Installer](https://github.com/riclolsen/json-scada/blob/master/docs/install.md#ubuntu-24042604-scripted-installation) · [RHEL/Rocky/Alma 9/10 Installer](https://github.com/riclolsen/json-scada/blob/master/docs/install.md#rhel-910-and-compatible-systems-rockyalma-scripted-installation) · [Windows Installer](https://github.com/riclolsen/json-scada/releases/latest) · [Windows Build](https://github.com/riclolsen/json-scada/blob/master/docs/build_windows.md)

### Core Services, Security & Visualization
- [Schema Documentation](https://github.com/riclolsen/json-scada/blob/master/docs/schema.md) · [Security Events (`secEvents`)](https://github.com/riclolsen/json-scada/blob/master/docs/schema.md#secevents-collection)
- [SVG Synoptic Display Editor](https://github.com/riclolsen/json-scada/blob/master/src/svg-display-editor/README.md) · [Report Generators](https://github.com/riclolsen/json-scada/blob/master/docs/report_generators.md) · [Realtime Server & Auth](https://github.com/riclolsen/json-scada/blob/master/src/server_realtime_auth/README.md)
- [Change Stream Data Processor (Node.js)](https://github.com/riclolsen/json-scada/blob/master/src/cs_data_processor/README.md) · [(Go)](https://github.com/riclolsen/json-scada/blob/master/src/cs_data_processor-go/README.md) · [1-Way Replication (`mongofw` / `mongowr`)](https://github.com/riclolsen/json-scada/blob/master/src/mongowr/README.md)

### Integrate & Extend
- [Developer Guide](https://github.com/riclolsen/json-scada/blob/master/docs/DEVELOPER_GUIDE.md) · [Custom Data Processor](https://github.com/riclolsen/json-scada/blob/master/src/cs_custom_processor/README.md) · [Custom Developments (AI-assisted)](https://github.com/riclolsen/json-scada/blob/master/src/custom-developments/README.md)
- [MCP Server (AI Tools)](https://github.com/riclolsen/json-scada/blob/master/src/mcp-json-scada-db/README.md) · [Command-Line Client (`jscli`)](https://github.com/riclolsen/json-scada/blob/master/src/jscli/README.md) · [DeepWiki](https://deepwiki.com/riclolsen/json-scada)
- [Data Modelling Skill (`json-scada-data-modelling`)](https://github.com/riclolsen/json-scada/blob/master/.agents/skills/json-scada-data-modelling/SKILL.md) · [Historian Views & Models (MCP)](https://github.com/riclolsen/json-scada/blob/master/src/mcp-json-scada-db/README.md)
- [Node-RED Guide](https://github.com/riclolsen/json-scada/blob/master/docs/nodered-integration.md) & [Driver](https://github.com/riclolsen/json-scada/blob/master/src/node-red-driver/README.md) · [n8n Guide](https://github.com/riclolsen/json-scada/blob/master/docs/n8n-integration.md) & [Driver](https://github.com/riclolsen/json-scada/blob/master/src/n8n-client/README.md)

## Online Demo

<details>
<summary>Public substation simulation &amp; live telemetry feeds</summary>

- **Web HMI:** [http://150.230.171.172](http://150.230.171.172)
- **IEC 60870-5-104 Server:** `150.230.171.172:2404` (Common Address = `1`)
- **MQTT (`mqtt://test.mosquitto.org:1883`):** ~8,600 topics under `JsonScadaDemoVPS/#` and `ACME_Utility/#`
- **Sparkplug B (`mqtt://test.mosquitto.org:1883`):** ~4,300 metrics under `spBv1.0/Sparkplug B Devices/+/JSON-SCADA Server/#` (compressed via Eclipse Tahu)

</details>

## Roadmap

- [ ] OPC-UA Alarms & Conditions
- [ ] ISA 18-2 Alarms Management
- [ ] Open ADR 3
- [ ] IEC 61850 GOOSE/SV Client
- [ ] InfluxDB Integration
- [ ] Kafka / Redpanda / Benthos Integration
- [ ] Alert routing integrations (`GoAlert`, `Keep`, `Robusta`)

## Contributing, License & Enterprise Services

- **License:** [GNU General Public License v3.0](LICENSE)
- **Contributing:** Pull requests are welcome - please read and agree to the CLA in [CONTRIBUTING.md](CONTRIBUTING.md).
- **Enterprise Services:** Customizations, prebuilt Linux/VM/Docker/Podman images, managed cloud hosting, supported LTS releases, commercial redistribution (dual licensing / GPL waiver), and professional training/support are available on request - contact [Ricardo Olsen](https://www.linkedin.com/in/ricardo-olsen/).
