/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

import { readFile } from 'node:fs/promises'
import path from 'node:path'
import {
  PROTOCOL_DRIVERS,
  PROTOCOL_DRIVER_NAMES,
  srcDir,
  type ProtocolDriverName,
} from './jsonscada/drivers.js'

interface DriverSetup {
  focus: string
  checks: string[]
  reference?: string
}

const SETUP: Record<ProtocolDriverName, DriverSetup> = {
  'IEC60870-5-104': {
    focus: 'IEC 104 telecontrol acquisition over TCP or TLS',
    checks: [
      'Set ipAddresses to the station endpoints (at most two alternatives for the same point map). Match the originator address, ASDU parameters, interrogation interval and station TLS requirements.',
      'Confirm the ASDU common address, information object address (IOA) and type of each supervised point. Use autoCreateTags when discovery is intended.',
    ],
  },
  'IEC60870-5-104_SERVER': {
    focus: 'an IEC 104 listener and its exported point map',
    checks: [
      'Set ipAddressLocalBind and put the permitted master IPs in ipAddresses. An empty list permits any peer at this layer. Match the master’s ASDU parameters and configure TLS when required.',
      'Map existing tags through protocolDestinations. Confirm unique common-address/IOA pairs, types and interrogation groups.',
    ],
  },
  'IEC60870-5-101': {
    focus: 'IEC 101 serial or FT1.2-over-TCP acquisition',
    checks: [
      'Set portName to the serial device or FT1.2 tunnel endpoint. For serial, match baud rate, data bits, parity and stop bits.',
      'Agree on link addressing and ASDU field sizes. Map points by common address, IOA and type, then check interrogation on a known station point.',
    ],
  },
  'IEC60870-5-101_SERVER': {
    focus: 'IEC 101 serial distribution and master interrogation',
    checks: [
      'Confirm the serial device or FT1.2 tunnel in portName, framing settings, localLinkAddress, and link and ASDU field sizes with the master.',
      'Set protocolDestinations on the intended tags. Check that common-address/IOA pairs are unique and that station and group interrogation return the expected points.',
    ],
  },
  'IEC60870-5-103': {
    focus: 'IEC 103 protection device acquisition and FUN/INF addressing',
    checks: [
      'Set portName to the serial device or FT1.2-over-TCP endpoint and remoteLinkAddress to the device link address. Match the framing for a physical port.',
      'Use the device link address as the source common address and FUN * 65536 + INF * 256 + index as the object address. Confirm the relay point list and event timestamps.',
      'Check the platform-installed IEC 103 service when MCP process management does not report a manageable instance.',
    ],
  },
  IEC61850: {
    focus: 'IEC 61850 MMS client associations, reports and tag mapping',
    checks: [
      'Set the MMS endpoint in ipAddresses. Specify the port explicitly for MMS over TLS and configure certificate trust for the IED.',
      'Use the MMS object reference for protocolSourceObjectAddress and the functional constraint (for example ST or MX) for protocolSourceCommonAddress. Verify report and poll behavior on known points.',
      'List in topics the report control blocks reserved for JSON-SCADA (for example LD/LLN0.BR.brcb01). Empty topics activates no reports (polling only); ["*"] activates every block, which competes with any other SCADA or gateway using the IED.',
    ],
  },
  IEC61850_SERVER: {
    focus: 'an IEC 61850 MMS gateway and its generated IED model',
    checks: [
      'Set the listener and client allowlist with ipAddressLocalBind and ipAddresses. The connection name determines the generated IED name. Use topics to scope exposed group1 values.',
      'Size maxClientConnections and maxQueueSize for the intended clients and buffered reports. Verify the generated model, data sets and reports with an MMS client.',
    ],
  },
  DNP3: {
    focus: 'a DNP3 master connection to an outstation',
    reference: 'dnp3-go/cmd/dnp3client/README.md',
    checks: [
      'Choose connectionMode for the agreed TCP, TLS, UDP or serial transport. Match the endpoints and localLinkAddress / remoteLinkAddress to the master and outstation.',
      'Map each point by DNP3 object family and index, with the correct variation as applicable. Verify integrity polling and event classes on known points.',
    ],
  },
  DNP3_SERVER: {
    focus: 'a DNP3 outstation and its exported point map',
    reference: 'dnp3-go/cmd/dnp3server/README.md',
    checks: [
      'Choose connectionMode and set the endpoint for that mode. Set the local outstation and remote master link addresses.',
      'Populate protocolDestinations with the required object families, indexes, variations and event classes. Verify the master’s integrity poll on the intended outstation.',
    ],
  },
  MQTT: {
    focus: 'MQTT topics, without Sparkplug B: values, JSONPath, scripts, OPC UA PubSub in JSON and UADP, files, published tags and commands',
    checks: [
      'Set the brokers in endpointURLs (mqtt, mqtts, ws or wss), a unique clientId, the login and TLS trust, with chainValidation on for TLS. Put in topics the narrowest filters that cover the devices, with a JSONPath after the topic to take a property (plant1/+/state/$.motor.speed, or $.*~ for a tag of each property). Use topicsScripted for payloads that need code and topicsAsFiles for images. publishTopicRoot publishes the tags below it.',
      'Object addresses are the topic, with the JSONPath after it; use autoCreateTags to get them from the messages. A command tag needs the topic as address and a type in protocolSourceASDU, such as double, boolean or string; protocolSourceCommandDuration is the QoS and protocolSourceCommandUseSBO the retain flag. Commands are off on a new connection, and MQTT never confirms that a device received one: check the value it publishes afterwards.',
      'OPC UA PubSub: put in topicsPubSub filters that cover the data and the metadata topics (opcua/uadp/#); addresses are topic/PublisherId/DataSetWriterId/field. UADP needs the metadata, or pubSubFieldPositions true to address the fields by position. To publish tags set pubSubTopicPrefix, a pubSubPublisherId unique in the broker, pubSubEncoding (json or uadp) and pubSubGroup1 (all when empty): each group2 is a data set. Signed or encrypted messages are not supported, so protect the broker with TLS and access rules.',
    ],
  },
  'SPARKPLUG-B': {
    focus: 'Sparkplug B 3.0 over MQTT, as a primary host application, an application or an edge node',
    checks: [
      'Set sparkplugRole (PRIMARY_HOST, APPLICATION or EDGE_NODE): one role for each connection. A primary host needs scadaHostId; an edge node needs groupId and edgeNodeId, publishes the tags of publishGroup1 (all when empty) as the metrics of deviceId, and waits for primaryHostId only when it is set. Give each connection its own clientId. Hosts and applications take topics such as spBv1.0/Plant1/#, or everything when empty.',
      'Set the brokers in endpointURLs (mqtt, mqtts, ws or wss), the login and TLS trust, with chainValidation on for TLS. Object addresses are spBv1.0/group/node/device/metric with | for a slash in the metric name; use autoCreateTags to get them from the births. Commands are off on a new connection, and Sparkplug never confirms one: check the value the edge node publishes afterwards.',
    ],
  },
  'MQTT-SPARKPLUG-B': {
    focus: 'MQTT broker sessions, Sparkplug B metrics and topic routing (deprecated driver)',
    checks: [
      'This driver is deprecated: create new connections with the MQTT driver for regular topics or SPARKPLUG-B for Sparkplug B.',
      'Set the broker URI in endpointURLs, authentication and TLS trust, and a unique clientId. Use multiple broker URLs for redundant brokers.',
      'Confirm Sparkplug group and edge identity or the regular MQTT topic and payload format. Scope topics to the required subscriptions and verify the corresponding tag mapping.',
    ],
  },
  MODBUS: {
    focus: 'a Modbus client connection and register decoding',
    checks: [
      'Set connectionMode and the TCP/TLS device endpoints or serial settings. Confirm each unit ID, polling interval, register area, zero-based offset and word order.',
      'Use the unit ID as the source common address, an area and offset such as hr:4 as the object address, and protocolSourceASDU for value encoding. Verify a known register value.',
    ],
  },
  SUNSPEC: {
    focus: 'SunSpec model discovery and tag mapping over Modbus',
    checks: [
      'Choose the Modbus transport and unitIds. Confirm whether the device exposes holding or input registers. Set baseAddresses if the normal SunSpec marker probes miss the map.',
      'Use a model/point reference with the unit ID as the common address. Check the discovered model occurrence and scale factors against a known reading.',
    ],
  },
  BACNET: {
    focus: 'BACnet/IP device discovery, object mapping, change-of-value subscriptions and prioritized writes',
    checks: [
      'Leave ipAddresses empty to discover devices by broadcast on the local subnet, set bbmdAddress to discover through a BBMD of another subnet, or list the device addresses (network:mac@router for a device behind a BACnet router). Limit the devices with deviceInstances. Two connections cannot bind the same UDP port.',
      'Use the device instance as the source common address and <object type>:<instance>[/<property>][@priority], such as analog-value:3, as the object address. Agree on commandPriority with the building automation system, and define a null command to release what was written.',
    ],
  },
  S7: {
    focus: 'Siemens S7 PLC access by absolute address: rack and slot, data blocks, data types and polling',
    checks: [
      'Set ipAddresses, rack and slot (slot 2 for an S7-300, 1 for an S7-1200 or S7-1500, the hardware configuration for an S7-400). On an S7-1200 or S7-1500, PUT/GET access must be permitted in the CPU and the data blocks must not have optimized block access; ask the PLC programmer to change this, and check lastError and tagsRefused in the connection stats.',
      'Use the absolute address as the object address, such as DB1.DBD4, DB1.DBX10.3, MW20 or I0.0, and always give the data type in protocolSourceASDU (real, int, dint, bool, string[20], dtl): the address does not tell it. The common address is not used. Commands are off on a new connection: enable commandsEnabled only when writing to the PLC is wanted. There are no automatic tags: take the offsets from the data block in TIA Portal and verify a known value.',
    ],
  },
  ADS: {
    focus: 'Beckhoff TwinCAT PLC access over ADS: the AMS route, variables by name, polling and notifications',
    checks: [
      'Set ipAddresses (the AMS router of the PLC) and amsNetId; amsPort is 851 for the first TwinCAT 3 runtime. Add a route on the PLC for the NetID of the driver host (localAmsNetId, or its IP address followed by .1.1) and use one connection per PLC: the router keeps a single TCP connection for each remote address.',
      'Follow the ads-configuration skill (skill://ads-configuration/SKILL.md) for the whole procedure, and check a draft with ads_check_configuration before saving it.',
      'Use the variable name as the object address, such as MAIN.fbTank.fLevel, or a direct address such as %MW10 with the type in protocolSourceASDU. The common address is the AMS port of the runtime, or empty. Check lastError and tagsRefused in the connection stats. Commands are off on a new connection: enable commandsEnabled only when writing to the PLC is wanted. Select variables with topics before enabling autoCreateTags.',
    ],
  },
  FTP_SFTP: {
    focus: 'file transfer with a device or server over SFTP, FTPS or FTP',
    checks: [
      'Set ipAddresses, username and password or privateKeyFilePath, and fileTransfer with enabled, protocol (sftp, ftps, ftps-implicit or ftp) and directories. Prefer SFTP or FTPS: plain FTP is unencrypted.',
      'For SFTP, fileTransfer.hostKeyFingerprint is required. Run Test on the Files page, verify the presented fingerprint with the server owner, then save it. This driver has no tags.',
    ],
  },
  IEC61131: {
    focus: 'an IEC 61131-3 soft-PLC resource: its project, input tags and published variables',
    checks: [
      'Set projectName and projectSource (mongodb: the deployed version in iec61131Projects; file: projectDir under conf/iec61131). Check the project with iec61131-runtime check and confirm runMode is run and the connection stats show scanCount increasing with isConnected true.',
      'Bind each input variable to an existing tag in the project inputs list. With autoCreateTags, variables publish as <connection name>.<variable> tags and operatorWritable state gets .CMD command tags; enable allowPlcCommands only when the logic must command other drivers.',
    ],
  },
  MODBUS_SERVER: {
    focus: 'a Modbus server connection and exported registers',
    checks: [
      'Select the passive network or serial connectionMode, the bind address or serial settings, and any permitted master IPs. Check the unit IDs and unmapped-address behavior.',
      'Map each exported tag through protocolDestinations with the unit ID, area and zero-based register or bit offset, and value encoding. Validate reads from the intended master.',
    ],
  },
  'OPC-UA': {
    focus: 'an OPC UA client session, subscriptions and NodeIds',
    checks: [
      'Set the opc.tcp endpoint in endpointURLs and match security mode, security policy and user identity to an advertised endpoint. Verify the server certificate trust.',
      'Use exact NodeIds for manual tags. With auto-creation enabled, use topics to scope browsing and verify the resulting NodeIds, publishing intervals and quality.',
    ],
  },
  'OPC-UA_SERVER': {
    focus: 'an OPC UA server endpoint and exposed tag groups',
    checks: [
      'Set the port in ipAddressLocalBind and the endpoint resource path in groupId. Check the supported bind address, peer IP allowlist, configured users and secure-channel settings.',
      'Use topics to scope exposed group1 values. Browse with a client and check the intended variables, NodeIds, data types and access rights.',
    ],
  },
  'OPC-DA': {
    focus: 'a Windows OPC DA client and its COM item subscriptions',
    checks: [
      'Verify OPC Classic prerequisites and the Windows service identity. Use opcda://hostname/ServiceName in endpointURLs and confirm remote DCOM access if applicable.',
      'Scope browse discovery with topics and use exact OPC DA item IDs as source object addresses. Verify a known item before expanding the point list.',
    ],
  },
  'OPC-DA_SERVER': {
    focus: 'a Windows OPC DA server, COM registration and exported items',
    checks: [
      'Use a distinct clsIdServer, clsIdApp, and ProgID identity for each running instance. Follow the Windows COM registration procedure and verify the identity from a DA client.',
      'Use topics to scope exported group1 values. Confirm the item IDs from the group hierarchy and ungrouped description, plus types and access rights.',
    ],
  },
  PLCTAG: {
    focus: 'an installed PLCTAG client and its PLC address map',
    checks: [
      'Confirm that a PLCTAG executable is installed and obtain the matching implementation documentation before enabling an instance. The JSON-SCADA catalog supplies the identity and has no bundled reference.',
      'Confirm the PLC endpoint, tag-address grammar, data types and polling behavior against a known point read.',
    ],
  },
  PLC4X: {
    focus: 'the PLC4J client, including endpoint URLs and PLC topic addresses',
    checks: [
      'Use the PLC4X protocol scheme and parameters in endpointURLs for the actual PLC and confirm that the deployed PLC4J build supports it.',
      'Use TAG_NAME|PLC4X_ADDRESS|ENDIANNESS entries in topics. Verify array indexing, data types and byte order against a known PLC value.',
    ],
  },
  TELEGRAF: {
    focus:
      'metrics of any input plugin of a Telegraf that JSON-SCADA manages, with ready-made host, network, SNMP and MongoDB inputs, metrics from remote Telegraf agents over HTTP, and tags published through any Telegraf output plugin',
    checks: [
      'Choose the mode in options, a JSON string. managed: the driver runs one input. Prefer one of telegraf_list_inputs (cpu, disk, mem, mongodb, net_response, snmp, snmp_oids), with input.settings; for any other plugin of telegraf_list_plugins use input.config with its Telegraf settings. external: a Telegraf agent elsewhere posts metrics, and mapping.rules lists the measurements, identityTags and fields to accept. output: tags are published through output.plugin with output.config; source has group1, tags (neither: all tags), intervalMs and measurement, and there is no mapping. One connection has one input, route or output; Telegraf 1.40.0 or later is required.',
      'Give every connection a mapping.namespace of its own: it begins the names of its tags, and the point address is measurement/tag=value/.../field. Set mapping.groups for group1 to group3. Points are supervised only: commandsEnabled must be false.',
      'For input.config and output.config read the settings with telegraf_list_plugins (kind and plugin); never guess them. Without mapping.rules every field becomes a point identified by all its tags: preview, then write rules with the tags that identify a point. Plugins that run commands or read files of the host, such as exec and tail, are refused.',
      'Never put a credential in options. In input.config and output.config a credential is {"@secret": "name"}, for an entry {"value": "text"} of the secrets file. The mongodb, snmp and snmp_oids inputs name an entry of the secrets file of the node (telegraf-secrets.json next to json-scada.json), which holds the destination and credentials. Ask the site administrator to add the entry on every node.',
      'An external connection needs ipAddressLocalBind (IP address and port), username and password, and off loopback also localCertFilePath and privateKeyFilePath. The external connections of an instance share the bind address and TLS settings. Give the agent the outputs.http block of the driver reference.',
      'Check a draft with telegraf_check_connection, then see its values and tag names with telegraf_preview_connection. The preview of a managed input contacts the device; that of an output sends nothing. An enabled connection that does not validate is refused on save.',
      'Turn on autoCreateTags to create the points: at most limits.maxPoints (500), limits.maxNewPointsPerMinute (100) at a time. Without it, only existing points are updated.',
      'The driver applies saved changes itself, without a restart: a few seconds after a save when automatic restart on connection change is on, else with telegraf_apply_configuration, which applies every saved change of the instance. diagnose_connection reports the revisions, configError and lastError.',
      'Each node of a redundant pair needs Telegraf, the secrets file and the certificates. Only the active node collects, and the others answer agents with 503. A status change raises an alarm but no SOE record.',
    ],
  },
  'NODE-RED': {
    focus: 'Node-RED WebSocket integration and flow tag routing',
    checks: [
      'Set ipAddressLocalBind, the permitted Node-RED peer IPs, and the shared token in password. Match the WebSocket URL in the JSON-SCADA nodes and use TLS for off-host links.',
      'Use topics for the outbound group1 filter. Check the inbound tag ID convention and autoCreateTags before testing an update flow.',
    ],
  },
  'MQTT-UNS': {
    focus: 'publishing equipment models to an MQTT Unified Namespace',
    checks: [
      'Set endpointURLs, the enterprise root in publishTopicRoot and unique broker credentials. Use mqtts URLs or useSecurity with chainValidation for off-host brokers, and restrict the publisher with broker ACLs.',
      'Models are published only with uns.enabled and assets only with an unsPath (data model tools). Read the retained <enterprise>/_publishers/<id>/info message for skipped assets and the state of PostgreSQL.',
    ],
  },
  'ALARM-ANALYTICS': {
    focus: 'the alarm analytics service, which limits the traffic and the alarms of chattering points',
    checks: [
      'It has no protocol connection. It needs the PostgreSQL historian (PG* variables of its service) and one enabled instance per site.',
      'Without a policy in alarmPolicies it only observes and writes to suppressionLog. Review what it would have done before setting a policy to enforce, and list critical points in protectedTags.',
    ],
  },
  N8N: {
    focus: 'n8n webhook delivery and authenticated inbound updates',
    checks: [
      'Configure outbound webhook endpointURLs, topic filters and webhook authentication. For inbound updates, configure the listener and the separate username/password that n8n presents.',
      'Verify webhook delivery and inbound health or updates separately. Direct inbound commands require both commandsEnabled and options.enableDirectCommands.',
    ],
  },
  ICCP: {
    focus: 'an ICCP/TASE.2 client association and remote data objects',
    checks: [
      'Set endpointURLs and agree on local and remote AP titles and AE qualifiers. Verify the site’s ACSE authentication and TLS requirements.',
      'Map tags using the remote Domain/Item references. Check the association and integrity poll against known objects.',
    ],
  },
  ICCP_SERVER: {
    focus: 'an ICCP/TASE.2 server association and bilateral data access',
    checks: [
      'Set ipAddressLocalBind and agree on AP titles, AE qualifiers and TLS with the peer. Configure remoteApTitle and topics for bilateral table access. The IP list reports unexpected peers without rejecting them.',
      'Confirm the intended domains and dataset membership before testing reads or transfer-set reporting from the agreed peer.',
    ],
  },
  I104M: {
    focus: 'a legacy I104M deployment and its listener settings',
    checks: [
      'Verify the legacy binary and matching installation documentation before enabling the connection. The current platform build scripts leave that driver build disabled.',
      'Inspect the deployed ipAddressLocalBind and expected peers. The AdminUI fallback bind port is 8099. Confirm the transport and mapping from the installed driver’s documentation.',
    ],
  },
  PI_DATA_ARCHIVE_INJECTOR: {
    focus: 'an externally deployed PI Data Archive injection integration',
    checks: [
      'Confirm that the injector and its matching documentation are installed. JSON-SCADA does not manage its OS service.',
      'Agree on the PI archive, selected source tags, point names, write permissions and buffering and replay policy. Match topics and queue settings to the installed connector and verify one approved test point.',
    ],
  },
  PI_DATA_ARCHIVE_CLIENT: {
    focus: 'an externally deployed PI Data Archive read integration',
    checks: [
      'Confirm that the client and its matching documentation are installed. JSON-SCADA does not manage its OS service.',
      'Agree on the PI archive, point mappings, read identity, sampling and timestamp conventions. Match the deployed connector’s topics format and check one point’s value and quality.',
    ],
  },
  ONVIF: {
    focus: 'an ONVIF camera or stream and the video proxy',
    checks: [
      'Set the first endpointURLs entry to the ONVIF device-service URL for camera controls and events, or a supported stream URL for video only. Confirm camera credentials and FFmpeg availability.',
      'Assign a distinct WebSocket port in ipAddressLocalBind and match the reverse-proxy route. The driver uses only the port from this field. Verify the stream and any event tags.',
    ],
  },
  'CIM-EMS': {
    focus: 'CIM/CGMES network model connections, telemetry bindings and study cycles',
    checks: [
      'Use the CIM-EMS admin workflow to import, validate and activate the intended model revision. Review binding coverage and check units and directions against the source tags before approving bindings.',
      'Check the connection cycle, telemetry freshness and study settings before starting or updating the instance. Verify topology and load-flow results and any enabled estimation or contingency outputs with the CIM-EMS tools.',
    ],
  },
}

export async function loadDriverSkillFiles(): Promise<Record<string, string | Uint8Array>> {
  const root = srcDir()
  const files: Record<string, string | Uint8Array> = {}

  for (const driver of PROTOCOL_DRIVER_NAMES) {
    const { doc, role } = PROTOCOL_DRIVERS[driver]
    const { focus, checks, reference = doc } = SETUP[driver]
    const name = `configure-${driver.toLowerCase().replaceAll('_', '-')}`
    const description = `Configure ${driver} in JSON-SCADA. Use for ${focus}.`
    let referenceNote = doc
      ? `Call get_protocol_driver_documentation with protocolDriver set to "${driver}" for the installed driver documentation.`
      : 'Use the documentation for the specific driver build installed at the site.'

    if (reference) {
      try {
        files[`${name}/references/driver.md`] = await readFile(path.join(root, reference))
        referenceNote = 'Read [the driver reference](references/driver.md) for the full field and point-address definitions.'
      } catch (error) {
        if ((error as NodeJS.ErrnoException).code !== 'ENOENT') {
          console.warn(`Could not load the configuration reference for ${driver}:`, error)
        }
      }
    }

    files[`${name}/SKILL.md`] = `---
name: ${name}
description: ${JSON.stringify(description)}
---

# Configure ${driver}

Use the exact protocolDriver value **${driver}** (role: ${role}).

## Driver settings

${checks.map(check => '- ' + check).join('\n')}

${referenceNote}

## Apply and verify

1. Call get_system_status and inspect any existing link with get_protocol_connection using its protocolConnectionNumber. With admin tools available, list_driver_processes shows the instance and OS service state. Check the intended instance, node names, endpoint and point map before making changes.
2. Use the AdminUI driver instance and protocol connection screens or the create_driver_instance, update_driver_instance, create_protocol_connection and update_protocol_connection tools. Apply changes through these interfaces so API validation and auditing run. Pass driver-specific connection fields in settings. Use the connection number assigned by the server for a new link.
3. When manual point mapping is needed, use create_tag or update_tag and follow the driver’s source fields or destination list. Preserve mappings for other connections when editing fields.protocolDestinations. Keep controls disabled on new links unless they are part of the requested deployment.
4. Check the write result for restart status. Where a managed restart is pending, coordinate it for the affected instance. Run diagnose_connection with the connection number and verify data quality or downstream reads using a known point.
`
  }

  return files
}
