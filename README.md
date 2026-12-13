<a href="https://github.com/riclolsen/json-scada/">
    <img src="https://github.com/riclolsen/json-scada/raw/master/src/AdminUI/public/images/json-scada.svg" alt="JSON:SCADA Logo" title="JSON:SCADA" align="right" height="60" />
</a>

# {json:scada}

A portable and scalable SCADA/EMS/IIoT-I4.0 platform centered on the MongoDB database server.

![](https://img.shields.io/badge/nodejs-24-green 'Node.js 24+')
![](https://img.shields.io/badge/golang-1.26-green 'Go 1.26+')
![](https://img.shields.io/badge/dotnet-8.0-green 'Dotnet 8.0')

![](https://img.shields.io/badge/mongodb-8.0-green 'MongoDB 8.0+')
![](https://img.shields.io/badge/postgresql-18-green 'PostgreSQL 18+')
![](https://img.shields.io/badge/timescaledb-2.0-green 'TimescaleDB 2.0')
![](https://img.shields.io/badge/grafana-13-green 'Grafana 13+')

![](https://img.shields.io/badge/linux-x86--64-green 'Linux x86-64')
![](https://img.shields.io/badge/linux-ARM-green 'Linux ARM-64')
![](https://img.shields.io/badge/windows-x86--64-green 'Windows x86-64')

![](https://img.shields.io/badge/IEC61850-green 'IEC61850')
![](https://img.shields.io/badge/ICCP-green 'ICCP')
![](https://img.shields.io/badge/IEC60870--5--104-green 'IEC60870-5-104')
![](https://img.shields.io/badge/IEC60870--5--101-green 'IEC60870-5-101')
![](https://img.shields.io/badge/DNP3-green 'DNP3')
![](https://img.shields.io/badge/MQTT-green 'MQTT')
![](https://img.shields.io/badge/Sparkplug--B-green 'Sparkplug B')
![](https://img.shields.io/badge/OPC--UA-green 'OPC-UA')
![](https://img.shields.io/badge/OPC--DA-green 'OPC-DA')
![](https://img.shields.io/badge/Modbus-green 'Modbus')

![](https://img.shields.io/badge/license-GPL-green 'License GPL')
![](https://img.shields.io/badge/contributors-welcome-green 'Contributors Welcome')

[![Ask DeepWiki](https://deepwiki.com/badge.svg)](https://deepwiki.com/riclolsen/json-scada)

## Mission Statement

To provide an easy to use, fully-featured, scalable, and portable SCADA/EMS/IIoT-I4.0 platform built by leveraging mainstream open-source IT tools.

## Screenshots

![screenshots](https://github.com/riclolsen/json-scada/raw/master/docs/screenshots/anim-screenshots.gif '{json:scada} Screenshots')

## Demo Video

[![{json:scada} demo video](https://img.youtube.com/vi/9bEVr504mMA/hqdefault.jpg)](https://www.youtube.com/watch?v=9bEVr504mMA)

## Running Via Docker

    sudo docker run -p 80:80 -p 9000:9000 -p 4840:4840 -p 2404:2404 -p 20000:20000 -p 6001:6001 -d --name=json_scada ricardolo/json-scada:latest

Open http://127.0.0.1 on a browser (user="admin" and password="jsonscada"). See details here: [Docker Image](https://github.com/riclolsen/json-scada/blob/master/docs/docker_image.md). Other installation options and instructions are available in the [Installation Guide](https://github.com/riclolsen/json-scada/blob/master/docs/install.md).

## Major features

- Standard IT tools applied to SCADA/IoT (MongoDB, PostgreSQL/TimescaleDB, Node.js, C#, Golang, Grafana, etc.).
- MongoDB as the real-time core database, persistence layer, config store, SOE historian.
- Event-based realtime async data processing with MongoDB Change Streams.
- Portability and modular interoperability over Linux, Windows, x86/64, ARM.
- Windows installer available in the [releases section](https://github.com/riclolsen/json-scada/releases/latest).
- Unlimited tags, servers, and users.
- Horizontal scalability, from a single computer to big clusters (MongoDB-sharding), Docker containers, VMs, Kubernetes, cloud, or hybrid deployments.
- Modular distributed architecture. Lightweight redundant data acquisition nodes can connect securely over TLS to the database server. E.g. a Raspberry PI can be a data acquisition node.
- IEC 61131-3 soft-PLC (Structured Text, Ladder, Function Block Diagram, Sequential Function Chart) running control logic on the realtime tags, with operator setpoints and commands to other drivers.
- CIM/CGMES EMS package with load flow, import/export models, state estimator, contingency analysis, diagram generation, etc.
- Extensibility of the core data model (MongoDB: NoSQL/schema-less).
- HTML5 Web interface. UTF-8/I18N. Mobile access. Web-based configuration management.
- Role-based access control (RBAC).
- Cyber-security events: protocol drivers (IEC 61850, IEC 60870-5-101/103/104, DNP3, ICCP, Modbus, SunSpec, OPC UA) report suspicious or unexpected conditions (TLS handshakes, malformed frames, unauthorized or stale commands, peer identity changes, unknown peers, protocol violations) to a Security Events viewer with severity, peer identification and configurable retention.
- Various high-quality protocol drivers.
- Integration with MQTT brokers (compatibility with Sparkplug B).
- Live point configuration updates.
- Inkscape-based and web-based SVG synoptic display editors.
- PostgreSQL/TimescaleDB historian integrated with Grafana for easy creation of dashboards.
- Easy development of custom applications with modern stacks like MEAN/MERN, etc. Extensive use of JSON from bottom up.
- Leverage a huge ecosystem of MongoDB/PostgreSQL tools, community, services, etc.
- Easy AI-assisted custom app development using templates/API for tools like WindSurf/Cline/Cursor/Copilot/etc.

## Use cases

- Protocol Gateway.
- Secure Protocol Gateway with 1-way air gapped replication (via data diode or tap device).
- Power/Oil/Gas/Manufacturing/etc Local Station HMI.
- SCADA for Control Centers.
- SCADA/IIoT Historian.
- Intranet/Internet HTTPS Gateway - Visualization Server.
- Multilevel Systems Integration (SCADA/IIoT/ERP/MES/PLC).
- Global-Level/Cloud SCADA Systems Integration.
- Edge processing.
- Data concentrator for Big Data / ML processing.
- Digital Transformation, Industry 4.0 enabler.

## Real-world usage

- 5+ years of usage in 2 big control centers scanning data from 80+ substations, 90k tags.
- 5+ years of usage as HMI for local operation of circa 40 substations up to 230kV level.

## Architecture

![architecture](https://github.com/riclolsen/json-scada/blob/master/docs/JSON-SCADA-Architecture.svg '{json:scada} Architecture')

## Documentation

- [Generic Install Guide](https://github.com/riclolsen/json-scada/blob/master/docs/install.md)
- [Windows Installer](https://github.com/riclolsen/json-scada/releases/latest)
- [RHEL/Rocky/Alma/Oracle Linux 9/10 Installer Script](https://github.com/riclolsen/json-scada/blob/master/docs/install.md#rhel-910-and-compatible-systems-rockyalmaoracle-linux-scripted-installation)
- [Ubuntu Linux 24.04/26.04 Installer Script](https://github.com/riclolsen/json-scada/blob/master/docs/install.md#ubuntu-24042604-scripted-installation)
- [Docker Image](https://github.com/riclolsen/json-scada/blob/master/docs/docker_image.md)
- [Docker Compose Demo](https://github.com/riclolsen/json-scada/blob/master/demo-docker/README.md)
- [Schema Documentation](https://github.com/riclolsen/json-scada/blob/master/docs/schema.md)
- [Security Events](https://github.com/riclolsen/json-scada/blob/master/docs/schema.md#secevents-collection)
- [Developer Guide](https://github.com/riclolsen/json-scada/blob/master/docs/DEVELOPER_GUIDE.md)
- [Realtime Data Path Benchmark](https://github.com/riclolsen/json-scada/blob/master/src/benchmark/README.md)
- [Windows Build Instructions](https://github.com/riclolsen/json-scada/blob/master/docs/build_windows.md)
- [Config File](https://github.com/riclolsen/json-scada/blob/master/conf/README.md)
- [SVG Synoptic Display Editor](https://github.com/riclolsen/json-scada/blob/master/src/svg-display-editor/README.md)
- [IEC61850 Client Driver (Go)](https://github.com/riclolsen/json-scada/blob/master/src/iec61850/iec61850_client/README.md)
- [IEC61850 Server Driver (Go)](https://github.com/riclolsen/json-scada/blob/master/src/iec61850/iec61850_server/README.md)
- [IEC60870-5-104 Server Driver (Go)](https://github.com/riclolsen/json-scada/blob/master/src/iec60870-5/cmd/iec104server/README.md)
- [IEC60870-5-104 Client Driver (Go)](https://github.com/riclolsen/json-scada/blob/master/src/iec60870-5/cmd/iec104client/README.md)
- [IEC60870-5-101 Server Driver (Go)](https://github.com/riclolsen/json-scada/blob/master/src/iec60870-5/cmd/iec101server/README.md)
- [IEC60870-5-101 Client Driver (Go)](https://github.com/riclolsen/json-scada/blob/master/src/iec60870-5/cmd/iec101client/README.md)
- [IEC60870-5-103 Client Driver (Go)](https://github.com/riclolsen/json-scada/blob/master/src/iec60870-5/cmd/iec103client/README.md)
- [ICCP TASE2 Client Driver](https://github.com/riclolsen/json-scada/blob/master/src/iccp/iccp-client/README.md)
- [ICCP TASE2 Server Driver](https://github.com/riclolsen/json-scada/blob/master/src/iccp/iccp-server/README.md)
- [DNP3 Client Driver (Go)](https://github.com/riclolsen/json-scada/blob/master/src/dnp3-go/cmd/dnp3client/README.md)
- [DNP3 Server Driver (Go)](https://github.com/riclolsen/json-scada/blob/master/src/dnp3-go/cmd/dnp3server/README.md)
- [Telegraf Listener Driver](https://github.com/riclolsen/json-scada/blob/master/src/telegraf-listener/README.md)
- [Node-RED Integration Driver (bidirectional)](https://github.com/riclolsen/json-scada/blob/master/src/node-red-driver/README.md)
- [Node-RED Integration Guide](https://github.com/riclolsen/json-scada/blob/master/docs/nodered-integration.md)
- [N8N Integration Driver (bidirectional)](https://github.com/riclolsen/json-scada/blob/master/src/n8n-client/README.md)
- [n8n Integration Guide](https://github.com/riclolsen/json-scada/blob/master/docs/n8n-integration.md)
- [MQTT Sparkplug-B Client Driver](https://github.com/riclolsen/json-scada/blob/master/src/mqtt-sparkplug/README.md)
- [OPC-UA Client Driver (Go)](https://github.com/riclolsen/json-scada/blob/master/src/OPC-UA-Client-Go/README.md)
- [OPC-UA Server Driver](https://github.com/riclolsen/json-scada/blob/master/src/OPC-UA-Server/README.md)
- [OPC-DA Client Driver](https://github.com/riclolsen/json-scada/blob/master/src/OPC-DA-Client/README.md)
- [OPC-DA Server Driver](https://github.com/riclolsen/json-scada/blob/master/src/OPC-DA-Server/README.md)
- [PLC4J Client Driver](https://github.com/riclolsen/json-scada/blob/master/src/plc4j-client/README.md)
- [SunSpec Client Driver (Go; model discovery, automatic tags, TCP/TLS/RTU)](https://github.com/riclolsen/json-scada/blob/master/src/modbus-go/cmd/sunspecclient/README.md)
- [Modbus Client Driver (Go; TCP/TLS/RTU/RTU-over-TCP/TLS, all byte orders)](https://github.com/riclolsen/json-scada/blob/master/src/modbus-go/cmd/modbusclient/README.md)
- [Modbus Server Driver (Go; TCP/TLS/RTU/RTU-over-TCP/TLS, all byte orders)](https://github.com/riclolsen/json-scada/blob/master/src/modbus-go/cmd/modbusserver/README.md)
- [IEC 61131-3 Soft-PLC Driver (Go; ST/LD/FBD/SFC on the nautilus engine)](https://github.com/riclolsen/json-scada/blob/master/src/iec61131-go/README.md)
- [CIM-EMS Driver (CGMES 2.4.15 models, load flow, state estimation, contingency analysis; Python)](https://github.com/riclolsen/json-scada/blob/master/src/cim-ems/README.md)
- [MCP Server (AI query, commands, configuration, operation, diagnosis)](https://github.com/riclolsen/json-scada/blob/master/src/mcp-json-scada-db/README.md)
- [Calculations](https://github.com/riclolsen/json-scada/blob/master/src/calculations/README.md)
- [Change Stream Data Processor](https://github.com/riclolsen/json-scada/blob/master/src/cs_data_processor/README.md)
- [Custom Data Processor](https://github.com/riclolsen/json-scada/blob/master/src/cs_custom_processor/README.md)
- [Custom Developments](https://github.com/riclolsen/json-scada/blob/master/src/custom-developments/README.md)
- [Realtime Data Server](https://github.com/riclolsen/json-scada/blob/master/src/server_realtime_auth/README.md)
- [Command line client - jscli](https://github.com/riclolsen/json-scada/blob/master/src/jscli/README.md)
- [Report Generators](https://github.com/riclolsen/json-scada/blob/master/docs/report_generators.md)
- [Deep Wiki](https://deepwiki.com/riclolsen/json-scada)

## Protocols Roadmap

- [x] IEC 60870-5-104 Server TCP/TLS
- [x] IEC 60870-5-104 Client TCP/TLS
- [x] IEC 60870-5-101 Server Serial/TCP
- [x] IEC 60870-5-101 Client Serial/TCP
- [x] IEC 60870-5-103 Client Serial/TCP
- [x] IEC 61850 MMS Client TCP/TLS
- [x] IEC 61850 MMS Server TCP/TLS
- [ ] IEC 61850 GOOSE/SV Client
- [x] DNP3 Client TCP/UDP/TLS/Serial
- [x] DNP3 Server TCP/UDP/TLS/Serial
- [x] Various protocols (Modbus, S7, etc.) via PLC4X-Java
- [x] Modbus Client (native) TCP/TLS/RTU/RTU-over-TCP, all byte orders
- [x] Modbus Server (native) TCP/TLS/RTU/RTU-over-TCP, all byte orders
- [x] SunSpec Client (native) TCP/TLS/RTU/RTU-over-TCP, model discovery and automatic tags
- [x] ICCP Client TCP/TLS
- [x] ICCP Server TCP/TLS
- [x] Telegraf Client (many data sources available such as MQTT, MODBUS, SNMP, ...)
- [x] MQTT/Sparkplug-B Pub/Sub TCP/TLS
- [x] OPC UA PubSub over MQTT with JSON payloads client
- [x] OPC UA Client TCP/Secure
- [x] OPC UA Server TCP/Secure
- [x] OPC UA Historical Data Server
- [x] OPC DA Client (Windows)
- [x] OPC DA Server (Windows)
- [x] ONVIF Camera control and streaming
- [x] IEC 61131-3 soft-PLC (ST, LD, FBD, SFC)

## Features Roadmap

- [x] Web-based Viewers
- [x] Web-based Configuration Manager
- [x] Excel-based Configuration
- [x] JWT Authentication
- [x] User auth/Role-based Access Control (RBAC)
- [x] LDAP/AD Authorization
- [x] Inkscape-based SVG Synoptic Display Editor
- [x] Web-based SVG Synoptic Display Editor
- [x] Skill file for AI-assisted SVG creation with SCADA markup
- [x] MCP Server to help with AI query, development and testing
- [x] Template nodejs app with Typescript submodule to access JSON-SCADA data structures, manage connections and redundancy
- [x] Compiled Cyclic Calculations Engine
- [x] Customizable Change-Stream Processor (for user implemented scripts)
- [x] Basic Alarms Processor
- [x] PostgreSQL/TimescaleDB Historian
- [x] Grafana Integration
- [x] Metabase Integration (via PostgreSQL/MongoDB connectors)
- [x] Apollo GraphQL Client
- [x] One-way realtime replication (over eth diode/tap device) w/ point db sync and historical backfill
- [x] Windows Installer
- [x] Docker Image
- [x] Docker Compose Demo (docker-compose.yaml scripts)
- [x] Install Script for Red Hat/Rocky/Alma 9/10 Linux x86-64 and arm64
- [x] Install Script for Ubuntu 24.04/26.04 Linux x86-64 and arm64
- [x] Online Demo
- [x] Supervisor (Linux process manager) examples
- [x] Telegraf Integration
- [x] PowerBI Integration (via PostgreSQL connector)
- [x] Node-RED Integration (bidirectional driver + node-red-contrib-jsonscada)
- [x] n8n Integration (bidirectional driver + n8n-nodes-jsonscada)
- [x] CIM/CGMES EMS
- [x] Example templates/API for fast AI-assisted custom app developments
- [ ] InfluxDB Integration
- [ ] Kafka/Redpanda/Benthos Integration
- [ ] target/GoAlert, keephq/Keep, robusta-dev/Robusta Integration

## Enterprise Services (available on request)

- [x] Customizations 
- [x] Linux Image / VM / Docker / Podman
- [x] Managed Cloud Service
- [x] Supported LTS versions
- [x] Commercial Redistribution License (Dual Licensing, GPL Waiver)
- [X] Professional support, training

## Online Demo (substations simulation)

- http://150.230.171.172

This demo provides a public IEC 60870-5-104 server port on IP address 150.230.171.172:2404 (common address = 1) for testing.

The demo data is published as regular MQTT topics to the public broker mqtt://test.mosquitto.org:1883 (about 8600 topics in JsonScadaDemoVPS/# and ACME_Utility/#).

Data is also published as Sparkplug-B to mqtt://test.mosquitto.org:1883 (about 4300 device metrics in spBv1.0/Sparkplug B Devices/+/JSON-SCADA Server/#). Data/birth messages are compressed by Eclipse Tahu Javascript libs.

## Developer Contact

- https://www.linkedin.com/in/ricardo-olsen/
