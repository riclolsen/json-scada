# MongoDB Schema Documentation

The JSON-SCADA MongoDB database is comprised of the following collections.

* _realtimeData_ - This is the table that contains point information, tag names, point attributes and realtime values.
* _protocolDriverInstances_ - Configuration of protocol drivers instances. See specific protocol for documentation.
* _protocolConnections_ - Configuration of protocol connections. See specific protocol for documentation.
* _pointSuppressions_, _suppressionLog_ and _alarmPolicies_ - Points with their traffic or alarms suppressed, the log of it and the policies of the chatter control. See [Suppressed points](#suppressed-points).
* _alarmIncidents_ - The alarms of one event together, with the probable cause. See [_alarmIncidents_ collection](#alarmincidents-collection).
* _sensorFindings_ - Analog points with more noise than usual, spikes, a wrong clock or drift. See [_sensorFindings_ collection](#sensorfindings-collection).
* _commandsQueue_ - Queue for commands.
* _soeData_ - Sequence of Events data. Normal collection; events older than the SOE retention are removed once a day. See [_soeData_ collection](#soedata-collection).
* _alarmsData_ - Alarm list: one document per alarm occurrence, acknowledged by the operators. See [_alarmsData_ collection](#alarmsdata-collection).
* _secEvents_ - Cyber-security events reported by the protocol drivers. See [_secEvents_ collection](#secevents-collection).
* _processInstances_ - Configuration and information about JSON-SCADA instances of processes.
* _hist_ - MongoDB time series historian (secondary to the PostgreSQL historian). See [_hist_ collection](#hist-collection).
* _users_ - User accounts. See [_users_ collection](#users-collection).
* _roles_ - RBAC roles (rights and group filters). See [_roles_ collection](#roles-collection).
* _userActions_ - Audit log of user actions. See [_userActions_ collection](#useractions-collection).
* _cimModels_, _cimMeasurementBindings_, _cimRuns_, _cimContingencyLists_, _cimStudyRequests_ and the GridFS bucket _cimArtifacts_ - CIM-EMS network model revisions, binding revisions, study runs, contingency lists, Admin UI study requests and stored packages/results. Written by the _CIM-EMS_ driver; see the [CIM-EMS README](../../../src/cim-ems/README.md). Model packages and study results are confidential: _cimArtifacts_ is not served by `/GetFile`. Contingency result files (`kind: "contingency-result"`) are deleted by the driver after the _cimRuns_ retention (7 days); element catalogs (`kind: "element-catalog"`, binding review) are kept for the 5 newest per model; the state estimation residual report (`kind: "se-residuals"`) keeps only the latest one per connection.
* _iec61131Projects_, _iec61131ProjectHistory_ and _iec61131Retain_ - IEC 61131-3 soft-PLC projects (working copy and `deployed` copy, one document per project `name`), one document per deploy (for rollback), and the retained variables of each IEC61131 connection (`_id` = connection number, sequence-guarded). Written by the _IEC61131_ driver and its `iec61131-runtime` command-line tool; see the [IEC61131 README](../../../src/iec61131-go/README.md).
* _systemSettings_ - Settings documents told apart by `key`. The document `key: "global"` holds runtime toggles (`autoManageServices`, `autoRestartOnConnectionChange`) and the data retentions in days (`soeRetentionDays`, `alarmsRetentionDays`, `secEventsRetentionDays`, `histRetentionDays`; whole numbers 1 to 36500, 60 when absent; edited in the Admin UI, Admin / System), created on demand by _server_realtime_auth_; not created by the seed script. See [Data retention](#data-retention). The document `key: "mcpServer"` holds the HTTP settings of the MCP server (`ipBind`, `httpPort`, `allowedHosts`, `logLevel`, `adminTools`, `adminUsername` and the stored sign-in password, `adminUrl`, `cimEmsTools`), edited in the Admin UI and read by `src/mcp-json-scada-db` at startup in HTTP mode. The document `key: "grafanaMcp"` holds `tokenSecrets`, the Grafana service account tokens (`mcp-json-scada`, Editor) that the MCP server creates for its Grafana tools when no token is configured, newest first, at most 10 (one per Grafana instance sharing the database); treat it as sensitive. The document with key `ldap` holds the Admin UI directory settings (`enabled`, `url`, `bindDN`, `bindCredentials` or `useStartupPassword`, `searchBase`, `searchFilter`, `attributes`, `groupSearchBase`, `groups` as DN and role pairs, `defaultRole`, `rejectUnauthorized` and `maxSessionHours`). Treat this document and backups as sensitive. See [LDAP authentication](../../../src/server_realtime_auth/README.md#ldap-authentication-configuration).
* _telegrafPreviews_ - Short lived preview jobs of the _TELEGRAF_ driver. See [_telegrafPreviews_ collection](#telegrafpreviews-collection).
* _telegrafPluginJobs_ - Questions about the plugins of the installed Telegraf. See [_telegrafPluginJobs_ collection](#telegrafpluginjobs-collection).
* _replicationPointRevisions_, _replicationUdpReceipts_, _replicationSourcePoints_ and _backfillData_ - Bookkeeping of the 1-way replication modules, created by the modules themselves (not by the seed script): _mongowr_ records the revision of every replicated point (`replicationPointRevisions`, to reject older writes and deletions) and the UDP packets already applied (`replicationUdpReceipts`, with a TTL index, for authentication and replay protection); _mongofw_ records the point ids it published (`replicationSourcePoints`, to send deletions) and keeps the live values to resend after a link outage in the time series collection `backfillData` (expires after `BACKFILL_EXPIRATION`, 7 days by default). See the [mongowr](../../../src/mongowr/README.md) and [mongofw](../../../src/mongofw/README.md) READMEs.

Collections, validation and indexes are created by [mongo_seed/b_create-db.js](../../../mongo_seed/b_create-db.js), which is the authoritative definition when this document and the script differ:

| Collection | Type / retention | Validation | Indexes |
|---|---|---|---|
| realtimeData | normal | none | `tag` (unique, `tagIndex`); `protocolSourceConnectionNumber + protocolSourceCommonAddress + protocolSourceObjectAddress`; `group1 + group2`; `invalid + alarmed`; `frozenDetectTimeout`, only unfrozen `analog` tags with a timeout above zero (`frozenDetectIndex`, frozen values scan) |
| protocolDriverInstances | normal | `$jsonSchema`, `validationLevel: strict`, `validationAction: error` | `protocolDriver + protocolDriverInstanceNumber` (unique) |
| protocolConnections | normal | `$jsonSchema`, strict / error | `protocolConnectionNumber` (unique) |
| processInstances | normal | `$jsonSchema`, strict / error | `processName + processInstanceNumber` (unique) |
| telegrafPreviews | normal, TTL on `expiresAt` | none | `expiresAt` (TTL); `protocolDriverInstanceNumber`, unique for `status` pending or running (created by the server) |
| telegrafPluginJobs | normal, TTL on `expiresAt` | none | `expiresAt` (TTL) |
| commandsQueue | normal, no automatic expiry | none | none (watched by change streams) |
| soeData | normal, `soeRetentionDays` (60) | none | `timeTag`; `timeTagAtSource`; `group1`; `ack` |
| alarmsData | normal, `alarmsRetentionDays` (60), acknowledged and inactive alarms only | none | `timeTag` (`alarmsTimeTagIndex`); `pointKey + active` (`alarmsPointActiveIndex`); `ack + timeTag` (`alarmsAckIndex`); `active + timeTag` (`alarmsActiveIndex`); `group1` (`alarmsGroup1Index`) |
| secEvents | normal, `secEventsRetentionDays` (60) | none | `timeTag` (`secEventsTimeTagIndex`); `severityLevel + timeTag` (`secEventsSeverityIndex`); `kind + timeTag` (`secEventsKindIndex`); `protocolConnectionNumber + timeTag` (`secEventsConnectionIndex`) |
| hist | time series (`timeField: timeTag`, `metaField: tag`, 1 h buckets), `expireAfterSeconds` = `histRetentionDays` (60) | none | none created by the seed |
| users | normal | none (mongoose model in _server_realtime_auth_) | `username` (unique, `userNameIndex`) |
| roles | normal | none (mongoose model) | `name` (unique, `roleNameIndex`) |
| userActions | normal, no automatic expiry | none (mongoose model) | `timeTag` (`actionsTimeTagIndex`); for expiry replace it with a TTL index, e.g. `{ timeTag: 1 }, { expireAfterSeconds: 2592000 }` |
| cimModels | normal | none | `modelId + revision` (unique, `cimModelsIndex`); `modelId` unique for `status: "active"` (`cimModelsActiveIndex`) |
| cimMeasurementBindings | normal | none | `modelId + bindingRevision + cimMeasurementMrid` (`cimBindingsIndex`) |
| cimRuns | normal, TTL 7 days on `createdAt` (`cimRunsTtl`) | none | `connectionNumber + kind + runId` (`cimRunsIndex`) |
| cimContingencyLists | normal | none | `listId` (unique) |
| cimStudyRequests | normal, no automatic expiry | none | `status + createdAt` (`cimStudyRequestsIndex`) |
| iec61131Projects | normal | none | `name` (unique, `iec61131ProjectsNameIndex`) |
| iec61131ProjectHistory | normal | none | `projectName + version` (`iec61131ProjectHistoryIndex`) |
| iec61131Retain | normal | none | none (`_id` is the connection number) |
| pointSuppressions | normal | none | none (`_id` is the point key) |
| alarmPolicies | normal | none | none |
| suppressionLog | normal, TTL 90 days on `timeTag` (`suppressionLogTTLIndex`) | none | `pointKey + timeTag` (`suppressionLogPointIndex`) |
| alarmIncidents | normal, `alarmsRetentionDays` (60), ended incidents only | none | `status + timeBegin` (`alarmIncidentsStatusIndex`); `timeBegin` (`alarmIncidentsTimeIndex`) |
| sensorFindings | normal, TTL 90 days on `resolvedAt` (`sensorFindingsTTLIndex`) | none | none |
| systemSettings | normal | none | none created by the seed (created on demand by _server_realtime_auth_) |
| replicationPointRevisions, replicationUdpReceipts, replicationSourcePoints, backfillData | normal (`replicationUdpReceipts` has a TTL index; `backfillData` is a time series collection) | none | created by _mongowr_ / _mongofw_ at startup, not by the seed |

Writes that violate a validator on the strict/error collections are rejected by MongoDB, so new required fields must also be added to the validators in `b_create-db.js`.

Please notice that all numeric fields in the schema are recorded as BSON Doubles (64-bit floating point). However, some numeric fields are expected to contain only integer values. When numbers are updated manually by the Mongo Shell, all numeric data is converted to BSON Doubles by default. Some languages like Node.js can cause values to be stored as integers or doubles depending on the current value. It is important that values are always stored as BSON Doubles, otherwise problems may be encountered by protocol drivers, especially those programmed in C#/.NET Core.

All string parameters are UTF-8 encoded.

Dates are stored as MongoDB BSON Dates (UTC).

## _realtimeData_ collection

Example document.

    {
        "_id": 3285.0,
        "alarmDisabled": false,
        "alarmRange": 0.0,
        "alarmState": -1.0,
        "alarmed": false,
        "alerted": false,
        "alertState": "ok",
        "annotation": "",
        "commandBlocked": false,
        "commandOfSupervised": 0.0,
        "commissioningRemarks": "",
        "description": "KAW2~FD21 13,8kV~Active power",
        "eventTextFalse": "undefined",
        "eventTextTrue": "undefined",
        "formula": 0.0,
        "frozen": false,
        "frozenDetectTimeout": 300.0,
        "group1": "KAW2",
        "group2": "FD21 13,8kV",
        "group3": "",
        "hiLimit": null,
        "hihiLimit": null,
        "hihihiLimit": null,
        "historianDeadBand": 0.0,
        "historianPeriod": 0.0,
        "historianLastValue": null,
        "hysteresis": 0.0,
        "invalid": false,
        "invalidDetectTimeout": 300.0,
        "isEvent": false,
        "kconv1": 1.0,
        "kconv2": 0.0,
        "loLimit": null,
        "location": null,
        "loloLimit": null,
        "lololoLimit": null,
        "notes": "",
        "origin": "supervised",
        "overflow": false,
        "parcels": null,
        "priority": 0.0,
        "protocolSourceASDU": 13.0,
        "protocolSourceCommandDuration": null,
        "protocolSourceCommandUseSBO": null,
        "protocolSourceCommonAddress": 1.0,
        "protocolSourceConnectionNumber": 61.0,
        "protocolSourceObjectAddress": 3285.0,
        "protocolSourcePublishingInterval": 5.0,
        "protocolSourceSamplingInterval": 5.0,
        "protocolSourceQueueSize": 5.0,
        "protocolSourceDiscardOldest": true,
        "protocolSourceAccessLevel": 0.0,
        "sourceDataUpdate": {
            "valueAtSource": 2.9959075450897217,
            "valueStringAtSource": "2.9959075450897217",
            "valueJsonAtSource": "",
            "valueBsonAtSource": {},
            "asduAtSource": "M_ME_NC_1",
            "causeOfTransmissionAtSource": "3",
            "timeTagAtSource": null,
            "timeTagAtSourceOk": false,
            "timeTag": { "$date": "2020-08-10T19:04:59.774Z" },
            "notTopicalAtSource": false,
            "invalidAtSource": false,
            "overflowAtSource": false,
            "blockedAtSource": false,
            "substitutedAtSource": false
        },
        "stateTextFalse": "undefined",
        "stateTextTrue": "undefined",
        "substituted": false,
        "supervisedOfCommand": 0.0,
        "tag": "KAW2AL-21MTWT",
        "timeTag": { "$date": "2020-08-10T19:04:59.785Z" },
        "timeTagAlarm": { "$date": "2020-07-13T20:24:54.126Z" },
        "timeTagAlertState": { "$date": "2020-08-10T19:04:60.000Z" },
        "timeTagAtSource": null,
        "timeTagAtSourceOk": null,
        "transient": false,
        "type": "analog",
        "ungroupedDescription": "Active power",
        "unit": "MW",
        "updatesCnt": 86580.0,
        "valueDefault": 3.1,
        "valueString": "2.9959 MW",
        "valueJson": {},
        "protocolDestinations": [
            {
            "protocolDestinationConnectionNumber": 1001.0,
            "protocolDestinationCommonAddress": 1.0,
            "protocolDestinationObjectAddress": 3285.0,
            "protocolDestinationASDU": 13.0,
            "protocolDestinationCommandDuration": 0.0,
            "protocolDestinationCommandUseSBO": false,
            "protocolDestinationKConv1": 1.0,
            "protocolDestinationKConv2": 0.0,
            "protocolDestinationGroup": 0.0,
            "protocolDestinationHoursShift": -2.0
            }
        ],
        "value": 2.9959075450897217,
        "zeroDeadband": 0.0
    }
    

### Configuration fields

* _**_id_**_ [Double] - Numeric key for the point. This is stored as a BSON Double but should only contain integer values. Must be unique for the collection. **Mandatory parameter**.
* _**_tag_**_ [String] - String key for the point. Must be unique in the collection. See [Tag names](#tag-names) for enforced constraints, recommended conventions, driver-generated names and how displays interpret tag references. **Mandatory parameter**.
* _**_type_**_ [String] - Data type. Can be "digital", "analog", "string" or "json". **Mandatory parameter**.
* _**_origin_**_ [String] - How the value is obtained. Can be "supervised", "calculated", "manual", or "command". **Mandatory parameter**.
* _**_description_**_ [String] - Complete textual description of the tag information. **Mandatory parameter**.
* _**_ungroupedDescription_**_ [String] - Textual description leave out grouping.
* _**_group1_**_ [String] - Main group (highest level). E.g. station or installation name. **Mandatory parameter**.
* _**_group2_**_ [String] - Secondary grouping. E.g. bay or area name. **Mandatory parameter**.
* _**_group3_**_ [String] - Lowest level grouping. E.g. device ir equipment name. **Mandatory parameter**.
* _**_valueDefault_**_ [Double] - Numeric default value. **Mandatory parameter**.
* _**_priority_**_ [Double] - Alarm priority: 0=highest, 9=lowest. **Mandatory parameter**.
* _**_frozenDetectTimeout_**_ [Double] -  Time in seconds to detect frozen (not changing) analog value. Use zero to never detect. **Mandatory parameter**.
* _**_invalidDetectTimeout_**_ [Double] - Time in seconds to detect invalid/old value when not updating. All supervised values expire, do not use zero for supervised values. This timeout should be at least more than the station integrity interrogation period. **Mandatory parameter**. Points created by the _TELEGRAF_ driver also keep the value the driver gave them in `telegrafAutoTimeout`: the driver updates both while they are equal.
* _**_historianDeadBand_**_ [Double] - Absolute dead band parameter for historian. Does not affect non analog tags. **Mandatory parameter**.
* _**_historianPeriod_**_ [Double] - Period of integrity recording on historian. Currently only values 0 and -1 are supported. Value 0.0 will not record by integrity. Value -1 will remove tag from historian. **Mandatory parameter**.
* _**_commandOfSupervised_**_ [Double] - Key (\_id) pointing to the command point related to a supervised point. Only meaningful for _origin=supervised_ points (put zero here for other origins). Put value zero for this parameter when the supervised point does not have a related command. **Mandatory parameter**.
* _**_supervisedOfCommand_**_ [Double] - Key (\_id) pointing to a supervised point related to a command point (tag where the command feedback manifests). Only meaningful for _origin=command_ points (put zero here for other origins). Put value zero for this parameter when the command point does not have a related supervised (not recommended as this is a blind command with no feedback for the user). **Mandatory parameter**.
* _**_location_**_ [GeoJSON] - Reserved for location coordinates. Currently not in use. Can be null. **Mandatory parameter**.
* _**_isEvent_**_ [Boolean] - Flag meaning that only transitions OFF->ON for _type=digital_ matters for alarms and SOE (commonly used for electrical protection events); the OFF state is not written to the point, so the last ON stays visible until acknowledged, except when it brings an invalid point back to valid (e.g. after a link loss); an unacknowledged ON then becomes valid but stays ON. For _type=analog_ values it means that every valid (not invalid) value change is recorded as an SOE event by _cs_data_processor_ (event text is the value plus unit and an ↑/↓ trend arrow; source timestamp is used when available); not recorded when _alarmDisabled=true_. **Mandatory parameter**.
* _**_unit_**_ [String] - Unit of measurement when _type=analog_. **Mandatory parameter**.
* _**_alarmState_**_ [Double] - Considered state for alarm (0=off=false, 1=on=true, 2=both states, 3=state OFF->ON transition, -1=no state produces alarms but alarms can be signaled by other means) when _type=digital_. **Mandatory parameter**.
* _**_stateTextTrue_**_ [String] - Text for state true (numeric value not zero) when _type=digital_. Normally expressed as present tense (e.g. "ON"). **Mandatory parameter**.
* _**_stateTextFalse_**_ [String] - Text for state false (numeric value zero) when _type=digital_. Normally expressed as present tense (e.g. "OFF").  **Mandatory parameter**.
* _**_eventTextTrue_**_ [String] - Text for state change false to true when _type=digital_. Normally expressed as past tense (e.g. "Switched ON"). **Mandatory parameter**.
* _**_eventTextFalse_**_ [String] - Text for state change true to false when _type=digital_. Normally expressed as past tense (e.g. "Switched OFF").  **Mandatory parameter**.
* _**_formula_**_ [Double] - A formula code for calculation of value. See the [Calculations](../../../src/calculations/README.md) section for documentation. Only meaningful when _origin=calculated_. Can be null for other origins. **Mandatory parameter**.
* _**_parcels_**_ [Array of Double] - Numeric key references to parcel points for calculations. Only meaningful when _origin=calculated_. Can be null for other origins. **Mandatory parameter**.
* _**_kconv1_**_ [Double] - Conversion factor 1 (multiplier). Applied when _origin=supervised_, _origin=command_ or _origin=calculated_. Use -1 to invert states of digital values and commands. **Mandatory parameter**.
* _**_kconv2_**_ [Double] - Conversion factor 2 (adder). Applied when _origin=supervised_ or _origin=calculated_. **Mandatory parameter**.
* _**_zeroDeadband_**_ [Double] - When acquired value is below this deadband it will be zeroed. Only meaningful for _type=analog_. **Mandatory parameter**.
* _**_protocolSourceConnectionNumber_**_ [Double] - Indicates the protocol connection that can updated the point. Should contain only integer values. Only meaningful when _origin=supervised_ or _origin=command_. **Mandatory parameter**.
* _**_protocolSourceCommonAddress_**_ [Double or String] - Protocol common address (device address). Only meaningful when _origin=supervised_ or _origin=command_. See protocol documentation. **Mandatory parameter**.
* _**_protocolSourceObjectAddress_**_ [Double or String] -  Protocol object address. Only meaningful when _origin=supervised_ or _origin=command_. See protocol documentation. **Mandatory parameter**.
* _**_protocolSourceASDU_**_ [Double or String] - Protocol information ASDU TI type. Only meaningful when _origin=supervised_ or _origin=command_. See protocol documentation. **Mandatory parameter**.
* _**_protocolSourceCommandDuration_**_ [Double] - Additional command specification. Only meaningful when _origin=command_. See protocol documentation. **Mandatory parameter**.
* _**_protocolSourceCommandUseSBO_**_ [Boolean] - Use or not Select Before Operate for commands. Only meaningful when _origin=command_. See protocol documentation. **Mandatory parameter**.
* _**_protocolSourceQueueSize_**_ [Double] - Queue size for data sampling/publishing. See protocol documentation. **Optional parameter**.
* _**_protocolSourceSamplingInterval_**_ [Double] - Sampling interval. See protocol documentation. **Optional parameter**.
* _**_protocolSourcePublishingInterval_**_ [Double] - Publishing interval. See protocol documentation. **Optional parameter**.
* _**_protocolSourceDiscardOldest_**_ [Boolean] - Discard oldest data when queue is full. See protocol documentation. **Optional parameter**.
* _**_protocolSourceAccessLevel_**_ [Double] - Access level. See protocol documentation. **Optional parameter**.
* _**_protocolDestinations_**_ [Array of Objects] - List of protocol destinations for server protocol connections. Can be null or an empty array when the point is not distributed. See protocol documentation. **Mandatory parameter**.
* _**_protocolDestinationConnectionNumber_**_ [Double] - Indicates the protocol connection that will monitor updates to the point. Should contain only integer values. **Mandatory parameter**.
* _**_protocolDestinationCommonAddress_**_ [Double or String] - Protocol common address (device address). See protocol documentation. **Mandatory parameter**.
* _**_protocolDestinationObjectAddress_**_ [Double or String] -  Protocol object address. See protocol documentation. **Mandatory parameter**.
* _**_protocolDestinationASDU_**_ [Double or String] - Protocol information ASDU TI type. See protocol documentation. **Mandatory parameter**.
* _**_protocolDestinationCommandDuration_**_ [Double] - Additional command specification. See protocol documentation. **Mandatory parameter**.
* _**_protocolDestinationCommandUseSBO_**_ [Boolean] - Use or not Select Before Operate for commands. See protocol documentation. **Mandatory parameter**.
* _**_protocolDestinationKConv1_**_ [Double] - Conversion factor 1 (multiplier). **Mandatory parameter**.
* _**_protocolDestinationKConv2_**_ [Double] - Conversion factor 2 (adder). **Mandatory parameter**.
* _**_protocolDestinationGroup_**_ [Double or String] - Group number or dataset id of points. See protocol documentation. **Mandatory parameter**.
* _**_protocolDestinationHoursShift_**_ [Double] - Number of hours to add to timestamps. **Mandatory parameter**.

### Tag names

The rules below are deliberately separated: only the first group is enforced; the others are recommendations or describe how specific components treat names.

**Enforced constraints**

* Non-empty string, unique in _realtimeData_ (unique index `tagIndex`). Case sensitive.
* A tag name must not begin with a number, nor with a sign followed by a number (`1abc`, `42`, `-5` are invalid): APIs that take a point id (`/Invoke/` `NodeId.Id`, GraphQL `tagOrId`) read a number or a digit string as the point key (_\_id_). _server_realtime_auth_ (`createTag`/`updateTag`, used by the AdminUI and the MCP server) refuses such names.
* When created via the AdminUI/_server_realtime_auth_, leading/trailing spaces are trimmed and an empty name becomes `new_tag_<_id>`.
* No other character set or length rule is validated by MongoDB, the AdminUI or the server.
* Names beginning with `_System.` are reserved for internal system tags created by the seed and processes.

**Recommended conventions for new user-defined tags**

* Begin with a letter (A-Z, a-z). A leading underscore is accepted but should be left to system tags; a leading digit is not allowed (see above).
* Use letters, digits, `_`, `-` and `.`; avoid spaces and symbols such as `#/|*!^~%$;:`.
* Keep names short (below about 30 characters) so displays stay readable.

These are conventions for tags you name yourself, chosen so a name works unchanged in every component (displays, scripts, SQL, URLs). Valid names outside them are not errors.

**Names generated by drivers (`autoCreateTags`)**

Drivers that create tags automatically build names from the connection and the protocol address, and these intentionally use characters outside the recommended set. They are valid tags and must not be "fixed" by renaming.

| Driver | Generated tag name |
|---|---|
| IEC 60870-5-101/104 clients, DNP3 client | `<connectionName>;<commonAddress>;<objectAddress>` |
| OPC UA client | `<connectionName>;<NodeId>` (NodeId like `ns=2;s=Demo.Value`) |
| OPC DA client | `<connectionName>.<itemId>` (item ids can contain spaces) |
| MQTT, MQTT/Sparkplug B | `MQTT:<connectionNumber>:<topic path>` (contains `/`) |
| Sparkplug B (Go) | `SPB:<connectionNumber>:<group>/<node>[/<device>]/<metric>` (contains `/`) |

Other drivers use names supplied in their configuration or payloads; see each driver README.

**Protocol source addresses are not tag names**

`protocolSourceObjectAddress`, `protocolSourceCommonAddress` and the `protocolDestinations` addresses hold values in the protocol's native syntax (numeric IOAs/indexes, OPC UA NodeIds, OPC DA item ids, MQTT topics, PLC addresses, ...). The tag naming conventions do not apply to them; their format is defined by each driver.

**How the SVG display renderer interprets tag references**

In SVG displays (Display Viewer and the Synoptic Editor markup) the text in a tag field is parsed before lookup:

* If it starts with a number (JavaScript `parseInt` succeeds, e.g. `21xyz` → 21) it is treated as a point key (`_id`), not as a tag name.
* A leading `!` selects a special code (`!ALM`, `!SLIM`, `!TAG`, `!EVAL ... !END`, ...), see [Special Codes](../../../src/svg-display-editor/README.md#special-codes).
* A leading `#` in the Set tab selects a renderer command (`#exec`, `#exec_once`, `#exec_on_update`, `#set_filter`, `#arc`, `#radar`, `#camera`, `#foreign_object`, `#copy_xsac_from`), see [Set Tab](../../../src/svg-display-editor/README.md#set-tab).
* `%n`, `%m`, ... anywhere in the text are faceplate indirections replaced by the group variables, see [Faceplate Tab](../../../src/svg-display-editor/README.md#faceplate-tab).

So a tag whose name starts with a digit, `!` or `#`, or contains `%`, cannot be referenced by name in a display; reference it by its numeric point key (`_id`) instead. Driver-generated names such as `IEC1;1;100` or `MQTT:1:group/node/metric` reference fine by name.

**Existing installations**

Do not rename existing tags to fit the conventions. Tag names are referenced by displays, scripts, dashboards and server-side mappings, and history (PostgreSQL `hist.tag`, MongoDB `hist` metaField) is stored by name, so a rename splits the history and breaks references. Apply the conventions to new tags; where a display conflict exists, use the point key.

### Fields that can be configured and altered by the operators.

* _**_hiLimit_**_ [Double] - High limit for out-of-range alarm (level 1, _alarmRange_ 1). Use null, Infinity or a big value to avoid alarm. Only meaningful for _type=analog_. **Mandatory parameter**.
* _**_hihiLimit_**_ [Double] - High-high limit for out-of-range alarm (level 2, _alarmRange_ 2). Use null, Infinity or a big value to avoid alarm. Only meaningful for _type=analog_. **Mandatory parameter**.
* _**_hihihiLimit_**_ [Double] - High-high-high limit for out-of-range alarm (level 3, _alarmRange_ 3). Use null, Infinity or a big value to avoid alarm. Only meaningful for _type=analog_. **Mandatory parameter**.
* _**_loLimit_**_ [Double] - Low limit for out-of-range alarm (level 1, _alarmRange_ -1). Use null, -Infinity or a big negative value to avoid alarm. Only meaningful for _type=analog_. **Mandatory parameter**.
* _**_loloLimit_**_ [Double] - Low-low limit for out-of-range alarm (level 2, _alarmRange_ -2). Use null, -Infinity or a big negative value to avoid alarm. Only meaningful for _type=analog_. **Mandatory parameter**.
* _**_lololoLimit_**_ [Double] - Low-low-low limit for out-of-range alarm (level 3, _alarmRange_ -3). Use null, -Infinity or a big negative value to avoid alarm. Only meaningful for _type=analog_. **Mandatory parameter**.
* _**_hysteresis_**_ [Double] - Hysteresis (maximum absolute value variation that will not produce out-of-range alarms) for limits verification. Only meaningful for _type=analog_. **Mandatory parameter**.
  The data processor checks each configured limit level independently (a null or missing limit is not checked; the limits should not decrease from _lololoLimit_ to _hihihiLimit_). A level is entered when the value passes its limit by more than the hysteresis and left when it comes back by more than the hysteresis, so a value inside a hysteresis band keeps the previous range. Every range change creates an SOE event (text ending with the level: HI, HIHI, HIHIHI, LO, LOLO, LOLOLO; 🆗 when normalized); a change to a more severe level, or to the other side, is a new alarm (beep, new _timeTagAlarm_) even when the previous one is not acknowledged.
* _**_substituted_**_ [Boolean] - When true, indicates that the value is substituted locally by the operator (digital and analog points of origin _supervised_ or _calculated_). While true, the data processors ignore updates of _sourceDataUpdate_ for the point (except historical ones): the value, quality, alarms and history do not follow the source, and drivers record a link loss only in _sourceDataUpdate.invalidAtSource_. Set and end it through the point dialog, `/Invoke/` or GraphQL, which also restore the source value; clearing the field directly leaves the old value until the next source update. **Mandatory parameter**.
* _**_alarmDisabled_**_ [Boolean] - When true, indicates that alarms are disabled for the point. **Mandatory parameter**.
* _**_annotation_**_ [String] - Blocking annotation text (reason command for blocking). **Mandatory parameter**.
* _**_commandBlocked_**_ [Boolean] - When true, the command is disabled by the operator. **Mandatory parameter**. _server_realtime_auth_ (`/Invoke/` and GraphQL) and the protocol server drivers (for the commands of their masters and clients) refuse a command while the command point, or the supervised point it acts on (_supervisedOfCommand_), has _commandBlocked_ true or a non-empty blocking _annotation_; only points with _origin_ `command` accept commands.
* _**_notes_**_ [String] - Documental notes text about the point. **Mandatory parameter**.
* _**_commissioningRemarks_**_ [String] - Remarks about the point commissioning. **Mandatory parameter**.

### Fields updated by the system.

* _**_alarmed_**_ [Boolean] - Summary of the alarm list: true while the point has unacknowledged alarms (set by the data processor on a new alarm, cleared by the acknowledgement of the point). The alarm occurrences are the _alarmsData_ documents. **Mandatory parameter**.
* _**_alarmRange_**_ [Double] - Current alarm range for analog tags. 0=normal, 1/2/3=hiLimit/hihiLimit/hihihiLimit violated, -1/-2/-3=loLimit/loloLimit/lololoLimit violated (the most severe level violated). **Mandatory parameter**.
* _**_alerted_**_ [Boolean] - When true means the point is alerted (Grafana alert). **Optional parameter**.
* _**_alertState_**_ [String] - Grafana alert state name. **Optional parameter**.
* _**_historianLastValue_**_ [Double] - Last value sent to historian (for dead band processing). Only for analog tags. **Mandatory parameter**.
* _**_invalid_**_ [Boolean] - When true value is considered old or not trusted. **Mandatory parameter**.
* _**_overflow_**_ [Boolean] - Overflow detected for _type=analog_ value. **Mandatory parameter**.
* _**_transient_**_ [Boolean] - Flags a transient value. **Mandatory parameter**.
* _**_frozen_**_ [Boolean] - When true, value is considered frozen (not changing). **Mandatory parameter**.
* _**_value_**_ [Double] - Current value as a number. **Mandatory parameter**.
* _**_valueJson_**_ [String] - Current value as JSON (structured value: object or array). SVG displays read its members with `!JSON <tag> <path>` markup (svg-scada skill, "Structured Values"). **Optional parameter**.
* _**_valueString_**_ [String] - Current value as a string. SVG displays take parts of it with `!STR <tag> <selector>` markup (svg-scada skill, "Text Values"). **Mandatory parameter**.
* _**_timeTag_**_ [Date] - Last update time. **Mandatory parameter**.
* _**_timeTagAlarm_**_ [Date] - Last alarm time (when alarmed). **Mandatory parameter**.
* _**_timeTagAlertState_**_ [Date] - Time of last Grafana alert state update. **Optional parameter**.
* _**_timeTagAtSource_**_ [Date] - Timestamp from the source. **Mandatory parameter**.
* _**_timeTagAtSourceOk_**_ [Boolean] - When true, the source timestamp is considered ok. **Mandatory parameter**.
* _**_invalidAtSource_**_, _**_notTopicalAtSource_**_, _**_substitutedAtSource_**_, _**_blockedAtSource_**_ [Boolean] - Quality bits as the source sent them with the current value, copied by the data processor from _sourceDataUpdate_. The IEC 60870-5-101/104, DNP3 and IEC 61850 server drivers forward them; _invalid_ also covers what JSON-SCADA itself knows (link lost, no update in time). **Optional parameter**.
* _**_doublePointState_**_ [Double] - State of a double point: 0=intermediate (00), 1=off (01), 2=on (10), 3=faulty (11), in the sense of _value_ (_kconv1_ -1 swaps 1 and 2). Null when the point is no longer updated as a double point, absent when it never was. **Optional parameter**.
* _**_updatesCnt_**_ [Double] - Count of updates. **Mandatory parameter**.
* _**_sourceDataUpdate_**_ [Object] - Information updated by protocol driver or calculation process.

#### The sourceDataUpdate object

* _**_sourceDataUpdate.asduAtSource_**_ [String] - Protocol ASDU/TI type.
* _**_sourceDataUpdate.causeOfTransmissionAtSource_**_ [String] - Cause of transmission. E.g. For IEC60870-5-104, "3"=Spontaneous, "20"=Station Interrogation.
* _**_sourceDataUpdate.notTopicalAtSource_**_ [Boolean] - When true means old value at source.
* _**_sourceDataUpdate.invalidAtSource_**_ [Boolean] - When true means invalid (not trusted) value at source.
* _**_sourceDataUpdate.blockedAtSource_**_ [Boolean] - When true means value is blocked at source.
* _**_sourceDataUpdate.substitutedAtSource_**_ [Boolean] - When true means the value is replaced at source.
* _**_sourceDataUpdate.carryAtSource_**_ [Boolean] - Flags a counter carry at source.
* _**_sourceDataUpdate.overflowAtSource_**_ [Boolean] - Flags a overflow of value at source.
* _**_sourceDataUpdate.transientAtSource_**_ [Boolean] - Flags a transient value at source.
* _**_sourceDataUpdate.valueAtSource_**_ [Double] - Current numeric value at source.
* _**_sourceDataUpdate.valueStringAtSource_**_ [String] - Current string value at source.
* _**_sourceDataUpdate.valueJsonAtSource_**_ [String] - Current JSON value at source.
* _**_sourceDataUpdate.valueBsonAtSource_**_ [Object] - Current value at source as a Javascript object.
* _**_sourceDataUpdate.timeTagAtSource_**_ [Date] - Source timestamp.
* _**_sourceDataUpdate.timeTagAtSourceOk_**_ [Boolean] - Source timestamp ok.
* _**_sourceDataUpdate.timeTag_**_ [Date] - Local update time.

### Fields only existing for the special tag "_System.Status.AlarmBeep"

* _**_beepType_**_ [Double] - Beep type. **Mandatory parameter**.
* _**_beepGroup1List_**_ [Array of String] - List of group1 alarmed. **Mandatory parameter**.

### Communication status tags

The _CS_DATA_PROCESSOR_ (both the Node.js and Go implementations; instance 1, active node) maintains tags with the health of every protocol driver instance and protocol connection, so displays, viewers, alarms and the historian can monitor communications like any other point. They have _origin="system"_, keys allocated below -1000, and a `commStatus` field identifying the source. They are created, renamed (when a connection is renamed) and removed (when the instance or connection is removed) automatically. The admin API (`/Invoke/auth/createTag`, `updateTag`, `deleteTag`) refuses to create tags under these name spaces, to delete them, or to change their `tag`, `type`, `origin`, `commStatus`, groups and descriptions; other fields (priority, limits, alarm settings) stay editable. Turn them off with `commStatusTags: false` in the [processInstances entry](#processinstances-entry-for-the-_cs_data_processor_-module).

Tag names (characters outside `A-Z a-z 0-9 _ -` in a name become `_`):

* `_System.Driver.<protocolDriver>.<protocolDriverInstanceNumber>.<Point>` - _group2_ "Drivers". Points: `Alive` (digital Running/Stopped: false after more than 4 consecutive 5 s readings of an unchanged _activeNodeKeepAliveTimeTag_, alarmed), `Enabled` (digital), `ActiveNode` and `Version` (string), `KeepAliveAge` (analog, s, not historized).
* `_System.Conn.<name>.<Point>` (the connection's `name`) - _group2_ "Connections", _group3_ the connection name. Points: `Status` (digital Online/Offline, alarmed, priority 1: on when the connection and its driver instance are enabled, the instance is alive, `stats.isConnected` is not false and not every tag of the connection is invalid), `Enabled` (digital), `LinkUp` (digital, `stats.isConnected`; invalid when the driver does not report it). Driver contract: every connection-oriented driver writes `protocolConnections.stats.isConnected` [Boolean] — clients: a protocol session to at least one endpoint is up; servers: at least one peer attached; listeners (Telegraf): data received in the last 60 s; n8n: last webhook POST succeeded, `StatsAge` (analog, s, not historized), `ActiveNode` (string), `TagCount`, `InvalidTags` (analog, supervised tags of the connection) and `Health` (analog, % of valid tags). With `commStatusMirrorStats: true`, also `Stats.<field>` for each numeric field of the connection's `stats`.
* `_System.Comm.DriversDown`, `_System.Comm.ConnectionsDown`, `_System.Comm.ConnectionsTotal` - analog summaries.

* _**_commStatus_**_ [Object] - `{ kind: "driver" | "conn" | "summary", ref: <protocolDriverInstances or protocolConnections _id as hex string>, point: <Point> }`. Only on communication status tags.

## _commandsQueue_ collection

This collection has no configuration, it is written by the system when user issue commands in the UI. Commands are inserted here to be dispatched by protocols drivers. Protocol acknowledgement information is updated here also by protocol drivers.

Custom applications can also create commands to be dispatched by protocol drivers if desired.

Commands are processed only for new insertions. Old documents are preserved and can only be manually removed.

Example document

    {
        "_id":{
            "$oid":"5f1098dfd0ea7b5d01d6045c"
        },
        "protocolSourceConnectionNumber":61.0,
        "protocolSourceCommonAddress":1.0,
        "protocolSourceObjectAddress":64139,
        "protocolSourceASDU":45.0,
        "protocolSourceCommandDuration":0.0,
        "protocolSourceCommandUseSBO":false,
        "pointKey":64139.0,
        "tag":"KAW2KPR21XCBR5217----K",
        "timeTag":{
            "$date":"2020-07-16T18:13:51.182Z"
        },
        "value":1.0,
        "valueString":"1",
        "originatorUserName":"Protocol connection: IEC104DIST",
        "originatorIpAddress":"127.0.0.1:58446 127.0.0.1:58446 ",
        "delivered":true,
        "ack":true,
        "ackTimeTag":{
            "$date":"2020-07-16T18:13:51.304Z"
        }
    }

* _**__id_**_ [ObjectId] - MongoDB document id.
* _**_protocolSourceConnectionNumber_**_ [Double] - Indicates the protocol connection that will dispatch the command. Should contain only integer values.
* _**_protocolSourceCommonAddress_**_ [Double] - Protocol common address (device address). See specific protocol documentation.
* _**_protocolSourceObjectAddress_**_ [Double or String] - Protocol object address. See specific protocol documentation.
* _**_protocolSourceASDU_**_ [Double or String] - Protocol information ASDU type. See specific protocol documentation.
* _**_protocolSourceCommandDuration_**_ [Double] - Additional command specification. See specific protocol documentation.
* _**_protocolSourceCommandUseSBO_**_ [Boolean] - When true means it is desired to use Select-Before-Operate sequence.
* _**_pointKey_**_ [Double] - Numeric key of the point (link to _id field of _realtimeData_ collection).
* _**_tag_**_ [String] - Point tag name of event.
* _**_timeTag_**_ [Date] - Timestamp for the insertion of the command document.
* _**_value_**_ [Double] - Numeric value for the command.
* _**_valueString_**_ [String] - String text for the command.
* _**_originatorUserName_**_ [String] - Name of command originator process and user name.
* _**_originatorIpAddress_**_ [String] - IP address of originator.
* _**_delivered_**_ [Boolean] - When true means the protocol driver consumed and dispatched the command.
* _**_ack_**_ [Boolean] - The value means the protocol driver received true=positive or false=negative confirmation for the dispatched command. This property is to be inserted by the consuming protocol driver.
* _**_ackTimeTag_**_ [Date] - Timestamp of the ack insertion.
* _**_actTerm_**_ [Boolean], _**_actTermTimeTag_**_ [Date] - Termination of the command by the device: true=positive or false=negative. Written by the IEC 60870-5 client drivers when the device sends one.
* _**_protocolSourceCommandSelectOnly_**_ [Boolean] - When true the driver sends only the select, and its confirmation is the ack. Written by the IEC 60870-5-101/104 server drivers for the select of a master, read by the IEC 60870-5-101/104 client drivers.
* _**_cancelReason_**_ [String] - Text description of cancel reason (when the command is cancelled).
* _**_resultDescription_**_ [String] - Text description of the command result (when provided by the protocol).

## _soeData_ collection

Here are stored Sequence of Events (SOE) information for digital values with source timestamps.

Normal collection: events older than `soeRetentionDays` (see [Data retention](#data-retention)) are removed once a day. Older installs had a capped collection; the data processor converts it once (renamed to `soeData_capped_<ms>`, the events within the retention copied back to a new `soeData`, then dropped). Data here is written for digital states when the protocol provides a source timestamp (like for IEC 60870-5-104 type 30) and for the limit violations of analog points.

    {
        "_id":{
            "$oid":"5f3427575afe8a451246eb4e"
        },
        "tag":"KAW2IB1-bRPRT----CmFl",
        "pointKey":2742,
        "group1":"KAW2",
        "description":"KAW2~IB1 13,8kV~Protection-Communic.Failure",
        "eventText":"COMM FAILURE",
        "invalid":false,
        "priority":3,
        "timeTag":{
            "$date":"2020-08-12T17:31:03.702Z"
        },
        "timeTagAtSource":{
            "$date":"2020-08-12T13:31:03.499Z"
        },
        "timeTagAtSourceOk":true,
        "ack":0
    }

* _**__id_**_ [ObjectId] - MongoDB document id.
* _**_tag_**_ [String] - Point tag name of event.
* _**_pointKey_**_ [Int32] - Numeric key of the point (link to _id field of _realtimeData_ collection).
* _**_group1_**_ [String] - Highest level grouping.
* _**_description_**_ [String] - Full description of monitored information.
* _**_eventText_**_ [String] - Text related to the event status change.
* _**_invalid_**_ [Boolean] - When true means the status change is not trusted to be ok.
* _**_priority_**_ [Int32] - Priority of the point, 0 (highest) - 9 (lowest)
* _**_timeTag_**_ [Date] - Timestamp for the arrival of information.
* _**_timeTagAtSource_**_ [Date] - Timestamp for the change stamped by the source device (RTU/IED).
* _**_timeTagAtSourceOk_**_ [Boolean] - When true means the source timestamp is considered ok.
* _**_ack_**_ [Int32] - Operator acknowledgement (0=not acknowledged, 1=acknowledged, 2=eliminated from lists).

## _alarmsData_ collection

The alarm list. _cs_data_processor_ (and _cs_data_processor-go_) insert one document per alarm occurrence: an analog point entering a more severe or different limit range (`alarmRange`), or a digital point changing to an alarm state. A new condition of a point first ends (`active: false`, `timeTagNormal`) the point's earlier active alarms, then inserts the new alarm. Points with `alarmDisabled: true` raise no alarm. _server_realtime_auth_ acknowledges alarms (`ack: 1`, `timeTagAck`, `ackUser`): one alarm, all the alarms of a point, or all alarms (restricted to the user's _group1_ list). The Alarms Viewer (Admin UI `/alarms-viewer`) shows unacknowledged or active alarms for current tags in Normal mode. Aggregated mode keeps the latest occurrence per tag from the same realtime feed before applying the grid filters. A row stays unacknowledged while any occurrence of that point in the feed is unacknowledged. Acknowledging the row acknowledges all unacknowledged occurrences for the point on the server. Historical mode shows alarms raised in a selected period, including alarms for deleted tags.

    {
        "_id": { "$oid": "6740c1f05afe8a451246eb4e" },
        "tag": "KAW2TR1-21MW",
        "pointKey": 3001,
        "group1": "KAW2",
        "group2": "TR1",
        "description": "KAW2~TR1~Active Power",
        "type": "analog",
        "priority": 1,
        "value": 61.2,
        "valueString": "61.2 MW",
        "alarmText": "61.2 MW ⤉ 🚩 HIHI",
        "timeTag": { "$date": "2026-11-21T17:31:03.702Z" },
        "timeTagAtSource": null,
        "timeTagAtSourceOk": false,
        "active": true,
        "ack": 0,
        "timeTagAck": null,
        "ackUser": null,
        "timeTagNormal": null,
        "alarmRange": 2
    }

* _**__id_**_ [ObjectId] - MongoDB document id (the `alarm_id` of a single alarm acknowledgement).
* _**_tag_**_, _**_pointKey_**_, _**_group1_**_, _**_group2_**_, _**_description_**_, _**_type_**_, _**_priority_**_ - Copied from the _realtimeData_ point.
* _**_value_**_ [Double], _**_valueString_**_ [String] - Value that raised the alarm.
* _**_alarmText_**_ [String] - Alarm text: analog, the value and the violated limit level; digital, `eventTextTrue`/`eventTextFalse`, else the value text.
* _**_timeTag_**_ [Date] - Time the alarm was raised.
* _**_timeTagAtSource_**_ [Date], _**_timeTagAtSourceOk_**_ [Boolean] - Source timestamp of the value.
* _**_active_**_ [Boolean] - True while the condition lasts. Digital alarms with `alarmState` other than 0 or 1 (alarm on any change) are inserted inactive.
* _**_ack_**_ [Int32] - 0 = not acknowledged, 1 = acknowledged.
* _**_timeTagAck_**_ [Date], _**_ackUser_**_ [String] - Acknowledgement time and user (null until acknowledged).
* _**_timeTagNormal_**_ [Date] - Time the alarm became inactive (null while active).
* _**_alarmRange_**_ [Double] - Analog only: the violated range, as in _realtimeData_ `alarmRange`.

## _secEvents_ collection

Cyber-security events: unexpected or suspicious conditions seen by the protocol drivers (the IEC 61850, Modbus, IEC 60870-5-101/103/104, ICCP and DNP3 client and server drivers, the SunSpec, BACnet, S7, ADS and OPC UA clients, the MQTT and Sparkplug B drivers and the IEC61131 soft-PLC, through `src/go-common/jssecevents`, and the OPC UA server, through its `secevents.js`, which writes the same documents). One document per event; repeats of an event within a second may be folded into one with a `count`. The events come from the protocol library (`source: "library"`, the `secevent` channel of go-iec61850, go-modbus, go-iecp5, tase2, go-dnp3 and opcua: connections, TLS handshakes, associations, malformed PDUs, MBAP headers and APDUs, sequence numbers, link addresses) and from the drivers' own checks (`source: "driver"`). The Security Events viewer (Admin UI `/sec-events-viewer`, `POST /Invoke/auth/listSecEvents`) lists them for users whose roles grant _viewSecEvents_. _cs_data_processor_ removes them after `secEventsRetentionDays` (see [Data retention](#data-retention)); nothing else changes them.

    {
        "_id": { "$oid": "6740c1f05afe8a451246eb4f" },
        "timeTag": { "$date": "2026-11-21T17:31:03.702Z" },
        "kind": "peer.mac_changed",
        "category": "peer",
        "severity": "alert",
        "severityLevel": 3,
        "action": "observed",
        "source": "driver",
        "protocol": "mms",
        "role": "server",
        "protocolDriver": "IEC61850_SERVER",
        "protocolDriverInstanceNumber": 1,
        "protocolConnectionNumber": 8001,
        "connectionName": "IEC61850SRV",
        "nodeName": "mainNode",
        "sessionId": 12,
        "peerAddress": "192.168.1.20:50211",
        "peerIp": "192.168.1.20",
        "peerMac": "00:1a:2b:3c:4d:5f",
        "value": "00:1a:2b:3c:4d:5f",
        "detail": "MAC address was 00:1a:2b:3c:4d:5e",
        "count": 1,
        "technique": "T0830",
        "std62351": "x-go-iec61850.peer.mac_changed"
    }

* _**__id_**_ [ObjectId] - Assigned by the driver when the event is queued, so a batch retried after a failed insert stores each event once (duplicates of an already stored event are ignored). A driver keeps unstored events in memory (at most 4096, the oldest dropped first and counted in a `meta.events_dropped` event) until the database accepts them.
* _**_timeTag_**_ [Date] - Time of the event (of the last repeat when `count` > 1).
* _**_kind_**_ [String] - Stable event identifier, `<category>.<name>`: the go-iec61850 `secevent` kinds (`conn.unexpected`, `tls.cert_rejected`, `peer.identity_changed`, `access.object_nonexistent`, `cmd.rejected`, `flood.controls`, `proto.*`, ...) and the drivers' own (`cmd.unnecessary`, `cmd.object_unknown`, `access.tag_unknown`, `report.sequence`, `report.unexpected`, `peer.identified`, `meta.events_dropped`; the Modbus drivers' `access.unit_unknown`, `access.scan`, `access.enumeration`, `ctrl.restart`, `ctrl.setting_edit`, `file.read`, `file.write`, `cmd.stale_time`, `proto.bad_frame`, `proto.bad_response`, `proto.txn_mismatch`, `proto.unit_mismatch`; the go-iecp5 kinds of the IEC 60870-5 drivers, such as `seq.ns_gap`, `link.foreign_address`, `access.unknown_ioa`, `cmd.execute_without_select`, `cmd.stale_timetag`, `ctrl.end_of_init`, `ctrl.parameter_change`, `file.upload`, `remote.rejected`, and their own `cmd.stale_time`; the tase2 kinds of the ICCP drivers, such as `identity.unknown`, `auth.failed`, `access.unknown_object`, `access.scan`, `cmd.operate_without_select`, `ctrl.transfer_set_disabled`, `seq.invoke_id_duplicate`, `unsol.report`, and their own `peer.identity_changed`, `cmd.wrong_type`; the go-dnp3 kinds of the DNP3 drivers, such as `link.foreign_dest`, `seq.response_stale`, `access.unknown_point`, `ctrl.cold_restart`, `remote.rejected`, `unsol.while_disabled`, and their own `peer.identity_changed`, `cmd.object_unknown` (server), `cmd.wrong_type`, `cmd.stale_time`; the opcua kinds of the OPC UA client, such as `message.malformed`, `message.sequence_error`, `message.security_check_failed`, `message.certificate_rejected`, `message.unsolicited_response`, `connection.mac_changed`, and its own `access.unknown_node`, `remote.restart`, `remote.state`, `cmd.object_unknown`, `cmd.wrong_type`, `ctrl.restart`, `ctrl.config_change`, `file.transfer`, `ctrl.method_call`; the OPC UA server's, all `source: "driver"`, such as `conn.unexpected`, `conn.open_failed`, `tls.cert_rejected`, `auth.failed`, `link.endpoint_mismatch`, `access.unknown_node`, `access.scan`, `access.write_denied`, `cmd.disabled`, `seq.invalid`, `proto.malformed`, `proto.service_unsupported`; the BACnet client's `cmd.overwritten`, `cmd.foreign_write`, `conn.registration_failed`, `conn.registration_lost`, `conn.registration_restored`, `proto.unsolicited_response`, `peer.address_changed`, `peer.duplicate_id`; the S7 client's `access.read_denied`, `remote.state`, `cmd.object_unknown`; the ADS client's `access.object_nonexistent`, `access.read_denied`, `remote.state`, `remote.program_changed`, `cmd.object_unknown`, `cmd.unnecessary`, `cmd.stale_time`; the IEC61131 soft-PLC's (`protocol: "iec61131"`, category `control`) `plc.deployed`, `plc.deploy_failed`, `plc.mode_changed`, `plc.fault`, `cmd.rejected`; listed in the drivers' READMEs).
* _**_category_**_ [String] - connection, tls, peer, association, auth, identity, protocol, sequence, access, control, configuration, unsolicited, flood, resource, file, meta.
* _**_severity_**_ [String], _**_severityLevel_**_ [Int32] - info (0), notice (1), warning (2), alert (3), critical (4).
* _**_action_**_ [String] - What was done: observed, ignored, rejected, throttled, disconnected, blocked.
* _**_source_**_ [String] - `library` (detected by the protocol library) or `driver` (by the driver's code).
* _**_protocol_**_, _**_role_**_ [String] - e.g. `mms`, `modbus`, `sunspec`, `bacnet`, `s7`, `ads`, `mqtt`, `sparkplug-b`, `iec61131`, `iec104`, `iec101`, `iec103`, `iccp`, `dnp3`, `opcua`, `tls`; `client` or `server`.
* _**_protocolDriver_**_, _**_protocolDriverInstanceNumber_**_, _**_protocolConnectionNumber_**_, _**_connectionName_**_, _**_nodeName_**_ - The connection and node that reported it.
* _**_sessionId_**_ [Int64] - Correlates the events of one connection or association.
* _**_peerAddress_**_, _**_peerIp_**_, _**_peerMac_**_, _**_localAddress_**_ [String] - The peer; the MAC address is the operating system neighbour (ARP) table's, absent when unknown (a peer behind a router shows the router's).
* _**_peer_**_ [Object] - What is known of the peer's identity: `tls` (`subject`, `issuer`, `serial`, `sha256`, `notAfter`, `verified`, `version`), `acse` (`callingApTitle`, `callingAeQualifier`, `calledApTitle`, `passwordPresented`; ICCP `calledAeQualifier`, `authenticated`), `macSource`; ICCP `interface`, `blt` (the bilateral table bound to the peer); OPC UA server `application` (the client's `CreateSession` description), `user` (`tokenType`, `userName`; never a password or token).
* _**_objectRef_**_, _**_fc_**_ [String] - The protocol object concerned (IEC 61850 reference and functional constraint; Modbus `unit <id> <area>:<address> x<quantity>`; IEC 60870-5 `CA <common address> IOA <object address>`; ICCP `<domain>/<item>`, the item alone at VCC scope, or the domain's transfer set or dataset; DNP3 `g<group>v<variation> #<index>`, the variation left out when unknown; OPC UA the node id). _**_tag_**_ [String] - The json-scada tag concerned, when one is.
* _**_value_**_, _**_previous_**_, _**_detail_**_, _**_error_**_ [String] - New value (of a changed identity, MAC, ...), the value before a change, one-line explanation and error text.
* _**_fields_**_ [Object] - Protocol fields some events carry: `addCause`, `ctlNum`, `test`, `orCat`, `orIdent`, `accessError`, `service`, `invokeId`, `sqNum`, `stage`, `session` (summary of an ended connection), `raw` (hex of the offending PDU, truncated); Modbus `unitId`, `functionCode`, `function`, `address`, `quantity`, `exception`, `exceptionName`, `subFunction`, `transactionId`; IEC 60870-5 `typeId`, `type`, `cause`, `negative`, `originatorAddress`, `commonAddress`, `ioa`, `linkAddress`, `sendSeq`, `recvSeq`, `expectedSeq`; ICCP `layer`, `phase`, `reason`, `service`, `domain`, `item`, `transferSet`, `dataSet`, `invokeId`, `errorClass`, `errorCode`; DNP3 `transport`, `linkSource`, `linkDestination`, `appFunction`, `appSeq`, `iin`, `group`, `variation`, `qualifier`, `index`, `commandStatus`, `controlCode`, `user`, `fileStatus`, `fileName`; OPC UA `connId`, `secureChannelId`, `requestId`, `objectId`, `attributeId`, `status`, and on command events `protocolSourceASDU`, `value`, `method`, `methodId`, `objectId`, `objectType`, `arguments` (a count: argument values and `valueString` are never stored); OPC UA server `service`, `status`, `attribute`, `secureChannelId`, `receivedChannelId` (the channel id a malformed message's header claimed), `securityPolicy`, `securityMode`, `expectedSeq`, `sequenceNumber`, `requestId`, `bytesRead`, and on command events `value` (numeric commands only), `protocolSourceASDU`.
* _**_count_**_ [Int32], _**_firstSeen_**_ [Date] - Repeats folded into the event and the start of their window.
* _**_technique_**_ [String] - MITRE ATT&CK for ICS technique, a routing hint. _**_std62351_**_ [String] - IEC 62351-14 event identifier, or an extension one (`x-go-iec61850.*`, `x-json-scada.*`).

### Peer identification

The IEC61850, IEC61850_SERVER, SUNSPEC, BACNET, S7, ADS, MODBUS, MODBUS_SERVER, IEC60870-5-104, IEC60870-5-104_SERVER, IEC60870-5-101, IEC60870-5-103, ICCP, ICCP_SERVER, DNP3, DNP3_SERVER, OPC-UA and OPC-UA_SERVER connections have `peerIdentification` [Boolean] (default true). On every (re)established association or connection the driver records the peer's identity in `protocolConnections.stats.peerIdentity` and reports changes of it (`peer.identity_changed`, `peer.mac_changed`, `tls.cert_changed`) as security events, comparing with the identity stored there, so a change across a driver restart is seen too:

* Client: `vendor`, `model`, `revision` (MMS Identify), `devices` (per logical device the `phyNam` nameplate of `LPHD1.PhyNam` and the `namPlt` of `LLN0.NamPlt`), `ip`, `mac`, `tls` (the IED certificate), `address`, `collectedAt`, `keys` (the compared values).
* Server: `clients` (the open associations: `address`, `ip`, `mac`, `acseIdentity`, `tls`, `passwordPresented`, `sessionId`, `connectedAt`) and `known` (the last identity of up to 64 client addresses: `ip`, `mac`, `acseIdentity`, `tlsSha256`, `lastSeen`).
* Modbus client: `units` (per polled unit id, at most 8: `unitId`, `method` `FC43/14` with `conformityLevel` and `objects` such as `VendorName`, `ProductCode`, `MajorMinorRevision`, `ModelName`, or `FC17` with `serverId`; `error` when neither answers), `ip`, `mac`, `tls`, `address`, `collectedAt`, `keys`.
* BACnet client: `devices` (up to 200: `deviceInstance`, `address`, `name`, `vendorName`, `vendorId`, `modelName`, `firmwareRevision`, `softwareVersion`, `serialNumber`, `protocolRevision`, `location`, `description`, `systemStatus`, `mac`), `deviceCount`, `collectedAt`, `keys` (`device:N`, `mac:N`).
* S7 client: `orderNumber`, `moduleType`, `serialNumber`, `firmwareRevision`, `systemName`, `moduleName`, `plantId`, `memoryCardSerial`, `protectionLevel` (what the CPU answers; an S7-1200 or S7-1500 gives less than an S7-300 or S7-400), `address`, `ip`, `mac`, `collectedAt`, `keys` (`device|<address>`, `mac|<ip>`).
* ADS client: `netId`, `deviceName`, `twinCatVersion`, `os` (the unauthenticated answer of the computer on UDP), `runtimes` (by AMS port: `name`, `version`), `certificate` (Secure ADS: `fingerprint`, `commonName`, `serialNumber`, `notAfter`), `address`, `ip`, `mac`, `collectedAt`, `keys` (`device|<address>`, `runtime|<address>|<port>`, `cert|<address>`, `mac|<ip>`).
* SunSpec client: `units` (per discovered unit: `unitId`, `baseAddress`, `registerType`, `models` (the model chain), and from the Common model (1) `manufacturer`, `model`, `options`, `version`, `serialNumber`, `deviceAddress`), `address`, `ip`, `mac`, `tls`, `collectedAt`, `keys` (`unit:N`, `models:N`, `mac`, `cert`: a firmware, serial number or model chain change is `peer.identity_changed`).
* Modbus server: `clients` (the connected masters: `address`, `ip`, `mac`, `tls`, `connectedAt`) and `known` (up to 64 master IPs: `ip`, `mac`, `tlsSha256`, `tlsSubject`, `lastSeen`). Masters cannot be asked for an identification.
* IEC 60870-5 clients: `address`, `ip`, `mac`, `tls` (104 and 101 over TCP), `linkAddress` (101/103), `connectedAt`, `keys`; the 103 client adds `devices` (per device that sent its identification ASDU 5: `commonAddress`, `identification`, `compatibilityLevel`, `softwareId`, `fun`, `inf`, `cause`). 101/104 define no device identification.
* IEC 60870-5-104 server: `clients` and `known` as the Modbus server. The 101 server does not identify its masters.
* ICCP client: `vendor`, `model`, `revision` and `method` (`identify`: MMS Identify; `vmdVariables`: the VMD `VendorName`, `ModelName`, `Revision` variables of servers without it; `identifyError` when neither answers), `tase2Version` (`TASE2_Version`, `major.minor`), `supportedFeatures` (the conformance blocks `Supported_Features` sets, `CBB1` ...), `bilateralTables` (`domain`, `id`: `Bilateral_Table_ID` of the domains with mapped points, at most 32), `ip`, `mac`, `macSource`, `tls`, `apTitle`, `aeQualifier` (the called ones), `address`, `collectedAt`, `keys`. The MAC and the certificate are compared by the tase2 library, its peer history seeded from this document.
* ICCP server: `clients` (the open associations: `address`, `ip`, `mac`, `macSource`, `acseIdentity` (calling AP title/AE qualifier), `authenticated`, `blt`, `tls`, `connectedAt`) and `known` (up to 64 client IPs: `ip`, `mac`, `macSource`, `acseIdentity`, `tlsSha256`, `lastSeen`). Clients cannot be asked for an identification.
* OPC UA client: `ServerStatus.BuildInfo` (`vendor`, `model`, `productUri`, `softwareVersion`, `buildNumber`, `buildDate`), `startTime` and `state` of `ServerStatus` (a new `startTime` is reported as `remote.restart`), `application` (the endpoint's `applicationUri`, `applicationName`, `productUri`, `applicationType`), `certificate` (`subject`, `issuer`, `serial`, `sha256`, `notAfter`), `endpointUrl`, `securityPolicy`, `securityMode`, `address`, `ip`, `mac`, `macSource`, `method` (`buildInfo`; `error`, with `error`), `collectedAt`, `keys` (per endpoint URL, `field|url`, and the MAC per IP, `mac|ip`, so failover between servers is not a change). Read on every session, including the client's own reconnections.
* OPC UA server: `clients` (the open sessions: `sessionName`, `address`, `ip`, `mac`, `macSource`, `application` (the `CreateSession` client description: `applicationUri`, `productUri`, `applicationName`, `applicationType`, `gatewayServerUri`, `discoveryProfileUri`, `discoveryUrls`), `tls` (the client application certificate), `endpointUrl`, `securityPolicy`, `securityMode`, `secureChannelId`, `user` (`tokenType` `anonymous`, `username` with `userName`, `certificate` with `certificate`, `issued`), `connectedAt`, `activatedAt`) and `known` (up to 64 client applications by `applicationUri`: `productUri`, `applicationName`, `applicationType`, `ip`, `mac`, `tlsSha256`, `tlsSubject`, `lastSeen`). A new application is reported as `peer.identified`, a changed `productUri` or `applicationName` as `peer.identity_changed`, a changed certificate as `tls.cert_changed`. OPC UA clients publish no model or firmware version.
* DNP3 client: the device attributes of IEEE 1815 set 0 (group 0) the outstation reports: `vendor`, `model`, `hardwareVersion`, `softwareVersion`, `serialNumber`, `dnp3Subset`, `deviceName`, `deviceId`, `location`, `configId`, `configVersion`, `configSignature`, `attributes` (every one read: `variation`, `name`, `value`, at most 64), `method` (`attributes`; `unsupported` for an outstation without attributes, asked again on every connection; `error`, with `error`), `address`, `ip`, `mac`, `macSource`, `tls`, `linkAddress`, `connectedAt`, `collectedAt`, `keys`. The MAC, link address and certificate are compared by go-dnp3, its peer history seeded from this document.
* DNP3 server: `clients` (the master connected now: `address`, `ip`, `mac`, `macSource`, `tls`, `linkAddress`, `connectedAt`) and `known` (up to 64 master IPs: `ip`, `linkAddress`, `mac`, `macSource`, `tlsSha256`, `tlsSubject`, `lastSeen`). Masters cannot be asked for an identification.

## Suppressed points

Points whose traffic is limited in the protocol driver, and whose alarms may be disabled, because they chatter (service [alarm-analytics](../../../src/alarm-analytics/README.md)) or because an operator shelved them or stopped their scan (`auth/suppressPoint` of _server_realtime_auth_). Nothing is stored in _realtimeData_ except `alarmDisabled`, and for a stopped scan the quality.

### _pointSuppressions_ collection

One document per suppressed point, deleted at the release.

```json
{
  "_id": 2742,
  "tag": "KAW2AUX1-bDOOR",
  "description": "KAW2~Auxiliary~Door",
  "type": "digital",
  "group1": "KAW2",
  "protocolSourceConnectionNumber": 61,
  "protocolSourceCommonAddress": 1,
  "protocolSourceObjectAddress": 2742,
  "level": 2,
  "scanMode": "throttled",
  "intervalSeconds": 60,
  "setAlarmDisabled": true,
  "operatorSet": false,
  "by": "auto",
  "reason": "chattering",
  "policy": "aux-digitals",
  "changes": 412,
  "since": { "$date": "2026-12-25T17:31:03.702Z" },
  "until": { "$date": "2026-12-25T18:01:03.702Z" },
  "needsReview": false
}
```

* _**__id_**_ [Double] - Point key.
* _**_tag_**_, _**_description_**_, _**_type_**_, _**_group1_**_, _**_protocolSource..._**_ - Copied from the point, so that the driver finds it without reading _realtimeData_.
* _**_level_**_ [Double] - 1: traffic limited. 2: shelved, the alarms are disabled too. 3: scan off, only by a person, for up to 90 days. A shelved point whose scan is stopped keeps its alarms disabled.
* _**_scanMode_**_ [String] - `"throttled"`: the driver sends at most one value per interval, always the newest. `"off"` (level 3): it sends none. The driver writes the last value once more with `invalidAtSource`, `notTopicalAtSource` and `blockedAtSource`, so the point becomes invalid. It keeps the address, so _autoCreateTags_ creates no second tag. At the end the point gets its current value.
* _**_intervalSeconds_**_ [Double] - The interval, at most a third of `invalidDetectTimeout`. Not used with the scan off.
* _**_setAlarmDisabled_**_ [Boolean] - `alarmDisabled` was set for this entry and is cleared at the release. It is false when the alarms were already disabled.
* _**_operatorSet_**_ [Boolean] - An operator changed `alarmDisabled` meanwhile: neither the service nor the release touches it again.
* _**_by_**_ [String] - `"auto"` (the service) or the user name.
* _**_reason_**_, _**_policy_**_ [String] - Why, and the policy that decided.
* _**_changes_**_ [Double] - Changes in the detection window when it was suppressed.
* _**_since_**_, _**_until_**_ [Date] - Start and end. The driver drops the entry at _until_ by itself. The service renews the automatic ones.
* _**_needsReview_**_ [Boolean] - Shelved automatically for more than 24 hours.
* _**_applying_**_ [Boolean] - Only until `alarmDisabled` is set. One transaction sets it and removes this field, and only while the entry still has `setAlarmDisabled` and no `releasing`.
* _**_releasing_**_ [Object] - Only during a release: `id` (also the `_id` of the alarm it raises), `at`, `by`, `reason`. A release older than 30 s was interrupted and is taken over.

**Driver side.** After a change the writer increments `scanRevision` [Double] in the _protocolDriverInstances_ document of the driver. A driver that supports it (package `src/go-common/jsscan`) sees this in the read it already does every few seconds, and then reads its entries. It also reads them once a minute, in case the writer stopped before the increment. It publishes in `protocolConnections.stats`:

* _**_stats.scanRevision_**_ [Double] - The revision applied. The field tells that the driver can limit traffic.
* _**_stats.scanOff_**_ [Boolean] - True when the driver can stop the scan of a point.
* _**_stats.suppressedPoints_**_ [Array of Object] - `pointKey`, `changes` (received), `discarded` and `since` (start of the count) of each suppressed point. Only present when there are some.
* _**_stats.busiestPoints_**_ [Array of Object] - Up to 10 points written most often in the last minute, from 6 writes on: `writes` and `changes` per minute, and either `pointKey` or `protocolSourceCommonAddress` and `protocolSourceObjectAddress` (IEC 61850 and ICCP: only the latter). Many writes with few changes are values repeated without need. `auth/listBusiestPoints` joins them with the tags.

### _suppressionLog_ collection

One document per action: _pointKey_, _tag_, _group1_, _protocolSourceConnectionNumber_, _level_, _reason_, _policy_, _by_, _timeTag_ and:

* _**_action_**_ [String] - `throttle`, `shelve`, `scanoff`, `release`, `report` (a protected point chatters, or a limit was reached: nothing was done) or `review` (shelved for more than a day).
* _**_observed_**_ [Boolean] - The policy only observes: nothing was applied.
* _**_since_**_, _**_until_**_, _**_changes_**_, _**_discarded_**_, _**_alarmRaised_**_ - Where they apply. _alarmRaised_: the point was in alarm at its release and the alarm was raised.

### _alarmPolicies_ collection

Policies of the automatic control, and the document with `"_id": "settings"` for the site settings. Fields and examples in the [alarm-analytics README](../../../src/alarm-analytics/README.md#policies). Edited in the AdminUI (Suppressed Points, Policies).

### Service instance

The service has a _protocolDriverInstances_ document with _protocolDriver_ `ALARM-ANALYTICS`, and so an `Alive` tag as the drivers. Its `stats` are _nodeName_, _timeTag_, _historianLagSeconds_, _throttled_, _shelved_, _scanOff_, _manual_, _needsReview_ and _error_, and for the incidents _incidents_ (not ended), _incidentsBehindSeconds_ (age of the alarms being processed when there are too many), _incidentsError_, _topologyError_, _pointsInModels_ and _pointsInCIM_ (points placed by the equipment models and by the CIM network). For the sensor health they are _healthHour_ (last hour with statistics), _healthPoints_, _findings_ (open or accepted), _findingsHidden_ (above the limit of 500), _healthError_ and _referenceError_ (a reference of the drift that could not be read). The digital tag `_System.AlarmAnalytics.ChatterBudget` (key -100) alarms when a connection has too many chattering points.

## _alarmIncidents_ collection

The alarms of one event, such as a trip, together with its probable causes. Written by the [alarm-analytics](../../../src/alarm-analytics/README.md) service, which reads _alarmsData_ every 2 seconds and never changes it. An incident needs alarms of at least 5 points of the same area within seconds, one of them a protection operation or a breaker change, or of 15 points without these. In a station with many alarms it needs more. An alarm is in one incident at most, and most alarms are in none.

```json
{
  "_id": { "$oid": "69fd1b2c5afe8a451246eb23" },
  "status": "closed",
  "kind": "event",
  "title": "KAW2 / TR1",
  "connection": "",
  "group1List": ["KAW2"],
  "stations": [{ "group1": "KAW2", "protection": 4, "breakers": 7, "limits": 96, "others": 43 }],
  "timeBegin": { "$date": "2026-12-25T17:31:03.412Z" },
  "timeLast": { "$date": "2026-12-25T17:31:41.020Z" },
  "alarmCount": 150,
  "alarmIds": [{ "$oid": "69fd1b2c5afe8a451246eb23" }],
  "highestPriority": 0,
  "causes": [
    {
      "pointKey": 2511,
      "tag": "KAW2TR1-PDIF-OP",
      "description": "KAW2~TR1~Differential trip 87T",
      "group1": "KAW2",
      "confidence": "high",
      "explains": 131,
      "reasons": [{ "code": "protectionOperated", "n": 0, "of": 0 }, { "code": "first", "n": 38, "of": 0 }]
    }
  ],
  "protectionPoints": [2511],
  "breakerPoints": [2530],
  "mayHoldOthers": false,
  "mergedInto": null,
  "engineVersion": "0.2.0"
}
```

* _**__id_**_ [ObjectId] - The `_id` of its first alarm.
* _**_status_**_ [String] - `open`: new alarms can join. `closed`: only late ones. `ended`: no alarm is active or unacknowledged. `merged`: its alarms went to the incident _mergedInto_.
* _**_kind_**_ [String] - `event`, or `reconnection`: changes found when the connection named in _connection_ returned. Their order says nothing about a cause.
* _**_title_**_ [String] - Place of the main cause.
* _**_group1List_**_ [Array of String], _**_stations_**_ [Array of Object] - Stations with alarms, and the alarms of each by kind.
* _**_timeBegin_**_, _**_timeLast_**_ [Date] - Earliest event time, and arrival of the last alarm.
* _**_alarmIds_**_ [Array of ObjectId], _**_alarmCount_**_ [Double] - Its alarms in _alarmsData_.
* _**_highestPriority_**_ [Double] - Lowest priority number among its alarms.
* _**_causes_**_ [Array of Object] - Up to three candidates, best first. _confidence_ is `high`, `medium` or `low`. The _reasons_ are codes that the user interface translates: `protectionOperated`, `breakerChange`, `protectionStarted`, `limitAlarm`, `stateChange`, `first` (_n_ = ms before the next one, 0 for a tie), `after` (_n_ = ms after the first) and `above` (it feeds or contains the equipment of _n_ of the _of_ other alarms).
* _**_protectionPoints_**_, _**_breakerPoints_**_ [Array of Double] - Its points of these kinds.
* _**_mayHoldOthers_**_ [Boolean] - There were many alarms before the event, so unrelated ones can be in it.
* _**_removed_**_ [Array of ObjectId] - Alarms that an operator took out. The service does not add them again.

_server_realtime_auth_ changes only _alarmIds_, _alarmCount_ and _removed_, when an operator takes an alarm out.

## _sensorFindings_ collection

Analog points that got worse than they usually are. Written once an hour by the [alarm-analytics](../../../src/alarm-analytics/README.md#sensor-health) service from its hourly statistics in PostgreSQL. A finding changes neither the quality nor the alarms of a point.

```json
{
  "_id": "noise|KAW2TR1--YTT",
  "kind": "noise",
  "pointKey": 2345,
  "tag": "KAW2TR1--YTT",
  "description": "KAW2~TR1~Oil temperature",
  "group1List": ["KAW2"],
  "protocolSourceConnectionNumber": 81,
  "points": 1,
  "value": 1.9,
  "usual": 0.3,
  "since": "2026-12-20T04:00:00.000Z",
  "lastSeen": "2026-12-25T13:00:00.000Z",
  "status": "accepted",
  "ignoredUntil": null,
  "resolvedAt": null,
  "by": "operator",
  "note": "sensor will be replaced",
  "byTime": "2026-12-21T08:12:00.000Z"
}
```

* _**__id_**_ [String] - Kind and tag. For a clock, kind, connection number and common address: one document for the whole device. For a drift, kind, source and item of its reference.
* _**_kind_**_ [String] - `noise`, `spikes`, `clock` or `drift`.
* _**_pointKey_**_, _**_tag_**_, _**_description_**_ - The point, or the first one of the device.
* _**_group1List_**_ [Array of String], _**_points_**_ [Double] - Stations and number of the points with the fault. The first station is that of _tag_.
* _**_value_**_, _**_usual_**_ [Double] - `noise`: median distance of a value from the line between its neighbours, in the unit of the point. `spikes`: number in a day. `clock`: receive time less source time in seconds, positive when the clock of the device is behind (_usual_ is 0). `drift`: median difference to the reference in the last 3 days, and before the drift, in the unit of _reference_.
* _**_reference_**_ [Object] - Only of a drift: _source_ and _item_ of its rows in `analytics.reference_stats`, _name_ (connection of the CIM-EMS driver, or asset, attribute and equipment model) and _unit_.
* _**_since_**_, _**_lastSeen_**_ [Date] - Start of the fault, and end of the last hour with it. A drift is judged once a day, at 00:00 UTC.
* _**_status_**_ [String] - `open`. `accepted`: a person knows it. `ignored`: not shown as active until _ignoredUntil_, or never when it is null. `resolved`: the fault has been gone for a day, or a drift for two or three days; the document is removed 90 days after _resolvedAt_, and a new fault opens it again.
* _**_by_**_, _**_note_**_, _**_byTime_**_ - Who decided, why and when.

_server_realtime_auth_ changes only _status_, _ignoredUntil_, _by_, _note_ and _byTime_. The service never changes _ignoredUntil_, _by_, _note_ and _byTime_ of a finding that is not resolved, except to open an ignored one again after its end.

### _analytics.signal_stats_ (PostgreSQL)

One row per supervised analog point and hour, kept for 60 days, longer than `hist`. The schema `analytics` comes from `sql/create_tables.sql` or, for a database made before, from `sql/analytics.sql`; the service creates its tables. The user `grafana` can read this table.

| Column | Meaning |
|---|---|
| `tag`, `hour` | Primary key |
| `samples`, `min`, `max`, `avg` | Of the good values |
| `noise` | Median distance of a value from the line between its neighbours |
| `step` | Median change, without repeated values |
| `spikes` | Single values far from both neighbours |
| `timed` | Values with a source time |
| `clock_offset`, `clock_spread` | Median of the receive time less the source time, and width of its middle 80%, in seconds |

There is no row for an hour in which the point was suppressed, or without values. `analytics.signal_hours` tells which hours are complete.

### _analytics.reference_stats_ (PostgreSQL)

Differences between measurements and their references, one row per hour, kept for 60 days. The user `grafana` can read this table.

| Column | Meaning |
|---|---|
| `source`, `item`, `hour` | Primary key. `cim\|<connection number>` and a tag, or `model\|<schema>.<model>.<attribute>` and an asset |
| `value` | Measured less estimated (kV, MW or Mvar), or median of the attribute in the hour |
| `tolerance` | Difference that does not matter |
| `part`, `quantity` | Element and quantity (`V`, `P`, `Q`) of a CIM measurement, else empty |

## Data retention

Instance 1 of _cs_data_processor_ (or _cs_data_processor-go_), on the active node, runs the retention once a day (first run 1 minute after start, then it checks every hour whether 24 h have passed since the last successful run). The retentions are whole days read from the _systemSettings_ document `{ "key": "global" }` (`soeRetentionDays`, `alarmsRetentionDays`, `secEventsRetentionDays`, `histRetentionDays`; 60 when absent or invalid, at most 36500):

* _soeData_ - events with `timeTag` older than the retention are deleted.
* _alarmsData_ - acknowledged, inactive alarms with `timeTag` older than the retention are deleted; unacknowledged or active alarms are kept.
* _secEvents_ - security events with `timeTag` older than the retention are deleted.
* _hist_ - the time series `expireAfterSeconds` is set to the retention (MongoDB expires the buckets).

The same run creates the _alarmsData_ and _secEvents_ indexes and the _realtimeData_ `frozenDetectIndex`, and converts a capped _soeData_ into a normal collection.

## File transfer

Files moved between devices and the system (Admin UI page Files, API `auth/files/*` of _server_realtime_auth_).

### _fileRecords_ collection

One document per stored file. The content is in the GridFS bucket _transferFiles_, which `/GetFile` does not serve.

* _**protocolConnectionNumber**_, _**connectionName**_, _**group1**_ - Source connection and the station that limits who sees the file.
* _**direction**_ - `retrieved` (read from a device) or `imported` (uploaded in the Admin UI).
* _**status**_ - `transferring`, `stored`, `failed`, `quarantine` (visible only with _sendFiles_) or `deleted` (the stored copy was removed, the entry is kept so the file is not retrieved again).
* _**sourcePath**_, _**sourceTime**_, _**name**_, _**size**_, _**sha256**_, _**fileId**_ (GridFS), _**verifiedAt**_, _**sourceDeletedAt**_, _**error**_.
* _**recordKey**_ - Groups the parts of one record, such as the `.cfg` and `.dat` of a COMTRADE record. Retrieved files without an extension (IEC 60870-5-101/104 name files by numbers) are recognized by their content after each retrieval: a `.cfg` or `.cff` gets that extension in `name`, and a `.cfg` is paired with the data file of the same object address whose layout matches, written within a minute of it. It is left unpaired when more than one file could be meant. `sourcePath` is not changed.
* _**content**_ - `part` (file extension), `incomplete`, and `header`, the COMTRADE configuration read by the web server.
* _**keep**_ - Not removed by retention. _**publishedTo**_ - Server connections offering the file.
* _**createdBy**_, _**createdAt**_.

### _fileRequests_ collection

Operations asked of a driver: `type` (`test`, `list`, `retrieve`, `deleteSource`, `send`), `protocolConnectionNumber`, `params`, `status` (`pending`, `running`, `done`, `failed`, `cancelled`, `expired`, `unknown`), `progress`, `result`, `error`, `createdBy`, `createdAt`, `finishedAt`. The driver takes a request with a lease (`leaseUntil`) and honours `cancel`. A `deleteSource`, a `send` or a `retrieve` with `params.deleteSource` whose driver disappeared ends as `unknown` and is not repeated. Finished requests expire after 30 days. Requests are polled; there is no change stream.

### Connection settings

`protocolConnections.fileTransfer` (off unless `enabled`): `group1`, `directories`, `patterns`, `autoRetrieve`, `scanInterval` (s, 10 to 86400, default 300), `deleteSourceAfterStore` (needs `allowDelete`), `allowDelete`, `allowSend`, `maxFileSizeMB` (default 64), `allowedHours` (such as `22-6`).

`deleteSourceAfterStore` applies to automatic retrieval only; a retrieval asked by a person deletes only with `params.deleteSource`, which needs _deleteFiles_. A file is deleted on the device only after the stored copy was read back and the device still lists it with the same size and time. Automatic retrieval leaves alone a directory with more than 10000 matching files, or one whose files do not fit in the `baseline` with the others, and logs it. The files of one COMTRADE record are grouped when their times are within one hour.

The `DNP3` client signs in for files with `username` and `password` when set; its transfers cannot resume, and a command interrupts them.

On `BACNET` a directory is a device instance holding its File objects; only stream access files are transferred, there is no delete or create, and cutting a longer file needs `commandsEnabled` (see [its README](../../../src/bacnet-go/README.md#file-transfer)).

On `IEC60870-5-101` and `IEC60870-5-104` the directories are common addresses and a file is `<object address>-<file number>` (see [the README](../../../src/iec60870-5/README.md#file-transfer)). `IEC60870-5-103` gives the disturbance recordings of the relay as COMTRADE `.cff` files; it has no directories, sending or deleting.

On `OPC-UA` the directories are node ids of folders and a path continues with browse names; files are `FileType` objects, reached by method calls (see [its README](../../../src/OPC-UA-Client-Go/README.md#file-transfer)).

The `FTP_SFTP` driver adds `protocol` (`sftp`, `ftps`, `ftps-implicit`, `ftp`), `hostKeyFingerprint`, `recursive`, `legacyAlgorithms` and `timeZone`, and takes the server from the connection fields `ipAddresses`, `username`, `password`, the key and the certificate fields (see [its README](../../../src/ftp-sftp-go/README.md)). It reports the security events `sftp.hostkey.changed`, `sftp.hostkey.unknown`, `tls.certificate.rejected` and `auth.failed`.

On the server drivers (`IEC61850_SERVER`, `DNP3_SERVER`, `IEC60870-5-104_SERVER`, `IEC60870-5-101_SERVER`) the object is `enabled`, `group1`, `allowUpload`, `allowRemoteDelete`, `maxFileSizeMB` (default 16), `quotaMB` (256), `quotaFiles` (500) and `uploadPatterns`. They serve the records published to the connection (`publishedTo`) from a local copy in one folder. Uploads become records with `direction: "received"`, `status: "quarantine"` and `createdBy: "remote client"`; a remote delete only removes the connection from `publishedTo`. A completed upload waits on the disk of the node, in `tmp/files-inbox/<driver>-<connection number>` of the installation (or the folder named by `JS_FILES_INBOX`), until it is in the database; it survives a restart of the driver. In a container, keep that folder on a volume to keep it across a replacement of the container. On `DNP3_SERVER` a `username` on the connection makes clients sign in with it and `password`.

The driver writes `protocolConnections.fileTransferState`: `capabilities` (`list`, `read`, `delete`, `write`, `resume`) and, for automatic retrieval, the files already present at the first scan of each directory (`baseline`, `baselineDirs`).

`systemSettings` (`key: "global"`): `filesRetentionDays` (0, the default, keeps files) and `filesMaxTotalMB` (default 5120). The document `key: "filesSweep"` is the lease of the daily clean-up.

User actions are logged as `files:<operation>`.

## _processInstances_ collection

This collection must be configured when some process requires more than one instance. Also it can be used to restrict nodes that can connect to the database by filling the _nodeNames_ array. For this collection, the pair processName/processInstanceNumber should not repeat (there is a unique index for those fields combined to prevent this kind of error).

### _processInstances_ entry for the _CS_DATA_PROCESSOR_ module

Example document for the _CS_DATA_PROCESSOR_ module. Currently, this process supports just one redundant instance. There is no need to configure this document for this module as it can create the entry automatically when one is not found.

    {
        "_id":{
            "$oid":"1d3427575afe8a451246eb23"
        },
        processName: "CS_DATA_PROCESSOR",
        processInstanceNumber: 1.0,
        enabled: true,
        logLevel: 1.0,
        nodeNames: [], 
        activeNodeName: "mainNode",
        activeNodeKeepAliveTimeTag: { "$date": "2020-08-11T21:04:59.678Z" },
        softwareVersion: "0.1.1",
        latencyAvg: 123.2,
        latencyAvgMinute: 89.1,
        latencyPeak: 240.12
    }

* _**__id_**_ [ObjectId] - MongoDB document id.
* _**_processName_**_ [String] - Process name ("CS_DATA_PROCESSOR" or "CALCULATIONS")
* _**_processInstanceNumber_**_ [Double] - Process instance number.
* _**_enabled_**_ [Boolean] - When true, this instance is enabled.
* _**_logLevel_**_ [Double] - Log level (0=min, 3=max).
* _**_nodeNames_**_ [Array of String] - Names of allowed nodes. If null or empty any node is allowed.
* _**_activeNodeName_**_ [String] - Name of the current active node for this process instance.
* _**_activeNodeKeepAliveTimeTag_**_ [Date] - Keep-alive for the active node.
* _**_softwareVersion_**_ [String] - Software version of the process.
* _**_latencyAvg_**_ [Double] - Average latency in ms (only for CS_DATA_PROCESSOR).
* _**_latencyAvgMinute_**_ [Double] - Average latency on a minute in ms (only for CS_DATA_PROCESSOR).
* _**_latencyPeak_**_ [Double] - Peak latency (only for CS_DATA_PROCESSOR).
* _**_commStatusTags_**_ [Boolean] - Optional, default true. False stops maintaining the [communication status tags](#communication-status-tags) and invalidates them (instance 1 only, both CS_DATA_PROCESSOR implementations).
* _**_commStatusMirrorStats_**_ [Boolean] - Optional, default false. True also mirrors every numeric `stats` field of each protocol connection as a `_System.Conn.<name>.Stats.<field>` tag.

### _processInstances_ entry for the _CALCULATIONS_ module

Example document for the _CALCULATIONS_ module. Currently, this process supports just one redundant instance. There is no need to configure this document for this module as it can create the entry automatically when one is not found.

    {
        "_id":{
            "$oid":"1d3427575afe8a451246eb24"
        },
        processName: "CALCULATIONS",
        processInstanceNumber: 1.0,
        enabled: true,
        logLevel: 1.0,
        nodeNames: [], 
        activeNodeName: "mainNode",
        activeNodeKeepAliveTimeTag: { "$date": "2020-08-11T21:04:59.678Z" },
        softwareVersion: "0.1.1",
        periodOfCalculation: 2.0
    }

* _**__id_**_ [ObjectId] - MongoDB document id.
* _**_processName_**_ [String] - Process name ("CS_DATA_PROCESSOR" or "CALCULATIONS")
* _**_processInstanceNumber_**_ [Double] - Process instance number.
* _**_enabled_**_ [Boolean] - When true, this instance is enabled.
* _**_logLevel_**_ [Double] - Log level (0=min, 3=max).
* _**_nodeNames_**_ [Array of String] - Names of allowed nodes. If null or empty any node is allowed.
* _**_activeNodeName_**_ [String] - Name of the current active node for this process instance.
* _**_activeNodeKeepAliveTimeTag_**_ [Date] - Keep-alive for the active node.
* _**_softwareVersion_**_ [String] - Software version of the process.
* _**_periodOfCalculation_**_ [Double] - Period in seconds to run the calculation cycle.

## _telegrafPreviews_ collection

Jobs of the preview of a [_TELEGRAF_ driver](../../../src/telegraf-go/README.md#preview) connection. The server inserts a `pending` job, the active driver node claims it and writes the result. It expires two minutes after it ends and is not part of backups.

| Field | Meaning |
|---|---|
| `protocolDriverInstanceNumber` | Instance that runs it |
| `connection` | The draft, without listener password and statistics; secrets are names |
| `requestedBy` | Administrator, the only one who can read or cancel it |
| `createdAt`, `expiresAt` | Times; expired jobs are refused before the TTL removes them |
| `status` | `pending`, `running`, `done`, `failed` or `cancelled` |
| `claimedBy`, `generation` | Node and ownership generation that run it |
| `error` | Reason of a failure |
| `result` | Of a `done` job: `rows`, `counts`, `unseen`, `missing`, `errors` and `truncated`; of an output connection `tags` and `tagCount` |

## _telegrafPluginJobs_ collection

Questions of the server about the [plugins](../../../src/telegraf-go/README.md#any-telegraf-plugin) of the Telegraf an instance runs. The server inserts a `pending` job, the active driver node answers it and the server removes it; one left behind expires in 30 seconds. It is not part of backups.

| Field | Meaning |
|---|---|
| `protocolDriverInstanceNumber` | Instance that answers |
| `kind`, `plugin` | `inputs` or `outputs`, and the plugin to describe, empty for the list |
| `createdAt`, `expiresAt` | Times |
| `status` | `pending`, `running`, `done` or `failed` |
| `claimedBy` | Node that answers |
| `error` | Reason of a failure |
| `result` | `version`, `plugins` and `refused` (how many are not allowed), or the `summary`, `service` and `settings` of a plugin |

## _hist_ collection

MongoDB time series collection written by _cs_data_processor_ (and the Go _cs_data_processor-go_) with the same records and filters (`historianPeriod`, `historianDeadBand`, `isNotForHistorical`) as the PostgreSQL historian. Inserts are unacknowledged (`w: 0`) bulk writes, so this historian is best-effort. Records older than `expireAfterSeconds` are removed automatically; the data processor keeps it equal to `histRetentionDays` (see [Data retention](#data-retention)), so set the retention in the Admin UI rather than with `collMod`.

    {
        tag: "KAW2AL-21MTWT",
        timeTag: ISODate("2026-10-03T12:00:00.123Z"),
        value: 123.4,
        invalid: false,
        timeTagAtSource: ISODate("2026-10-03T12:00:00.100Z"),
        timeTagAtSourceOk: true,
        cot: 3
    }

* _**_tag_**_ [String] - Tag name (time series _metaField_).
* _**_timeTag_**_ [Date] - Time the value was processed by the server (time series _timeField_).
* _**_value_**_ [Double | String | Object] - Value: Double for analog/digital, the string for _type=string_, the JSON value for _type=json_.
* _**_valueString_**_ [String] - State text of a digital point, which tells an intermediate or faulty double point from on and off. Omitted for other types.
* _**_invalid_**_ [Boolean] - Value invalid flag.
* _**_timeTagAtSource_**_ [Date] - Field timestamp. Omitted when not available.
* _**_timeTagAtSourceOk_**_ [Boolean] - Field timestamp quality. Omitted when not available.
* _**_cot_**_ [Any] - Cause of transmission at source, as sent by the driver. Omitted when not available. `"linkLost"` in the records the IEC 60870-5 client drivers write themselves when a link is lost: one per point still valid, with its last value and _invalid_ true.

### MongoDB _hist_ versus PostgreSQL _hist_

| | MongoDB `hist` collection | PostgreSQL/TimescaleDB `hist` table |
|---|---|---|
| Role | Secondary historian, needs no extra database | Primary historian |
| Written by | _cs_data_processor_ directly (`insertMany`, `w: 0`) | _cs_data_processor_ writes SQL files, `src/process_pg_sql` (`process_pg_hist` service) loads them |
| Retention | `expireAfterSeconds` = `histRetentionDays` (60 days by default) | TimescaleDB `add_retention_policy('hist', INTERVAL '45 days')` in `sql/create_tables.sql` (`sql/delete_old.sql` for manual pruning) |
| Quality fields | `invalid`, `timeTagAtSource`, `timeTagAtSourceOk`, `cot` | `time_tag_at_source`, `flags` bit mask |
| Read by | _OPC-UA-Server_ HistoryRead (default backend, `historian: "mongodb"`), _server_realtime_auth_ `/Invoke` HistoryRead when every node has `NodeId.Namespace` 2 (AdminUI Trend Viewer, display live plots and Time Machine) | _server_realtime_auth_ `/Invoke` HistoryRead (other namespaces) and GraphQL, Grafana, Metabase, _OPC-UA-Server_ with `historian: "postgresql"` |

## _users_ collection

User accounts used by _server_realtime_auth_ (model `app/models/user.model.js`). Managed from the AdminUI; the seed creates `admin` (see `mongo_seed/users.json`).

* _**__id_**_ [ObjectId] - Document id.
* _**_username_**_ [String] - Login name. Unique (`userNameIndex`).
* _**_email_**_ [String] - E-mail address.
* _**_password_**_ [String] - bcrypt hash (cost 10; older hashes of cost 8 stay valid and are rehashed at the next successful sign-in), never plain text. Passwords set through _server_realtime_auth_ need at least 8 characters. Not used for LDAP users, who authenticate against the directory.
* _**_roles_**_ [Array of ObjectId] - References to _roles_ documents. Effective rights combine all roles (see below).
* _**_isLDAPUser_**_ [Boolean] - User is authenticated and synchronized via LDAP.
* _**_ldapDN_**_ [String] - LDAP distinguished name.
* _**_lastLDAPSync_**_ [Date] - Last LDAP synchronization, null when never.
* _**_tokenVersion_**_ [Integer] - Incremented by a password change (own or by an admin): session tokens issued before it are refused. Default 0. Not changed by user updates.

Authentication: `POST /Invoke/auth/signin` with a username and password returns the JWT in the httpOnly `x-access-token` cookie (also accepted as an `x-access-token` header on later requests) plus a readable `json-scada-user` cookie with the user's rights. The JWT only identifies the user (`id`, `username`, `tv` = _tokenVersion_, `jti` = token id) and expires after the largest `maxSessionDays` of the user's roles (at least one hour; LDAP users at most the configured LDAP session limit, default 12 hours). Rights are read from the database on every request (cached for 10 seconds), so role changes, deleted users, password changes and sign-outs take effect at once. The `json-scada-user` cookie carries the rights for the client scripts, without the station lists (`group1List`, `group1CommandList`); a `displayList` too long for a cookie is left out (`displayListTruncated: true`) and read from `GET /Invoke/auth/userDisplays`.

## _roles_ collection

RBAC roles (model `app/models/role.model.js`); seed in `mongo_seed/roles.json`. When a user has several roles, boolean rights are OR-ed, list fields are concatenated and `maxSessionDays` is the maximum. For `group1List`, an empty list in any role means no restriction.

* _**__id_**_ [ObjectId] - Document id.
* _**_name_**_ [String] - Role name. Unique (`roleNameIndex`).
* _**_isAdmin_**_ [Boolean] - Administration access (configuration, users, roles).
* _**_changePassword_**_ [Boolean] - May change own password.
* _**_sendCommands_**_ [Boolean] - May send commands.
* _**_enterAnnotations_**_, _**_enterNotes_**_, _**_enterManuals_**_, _**_enterLimits_**_ [Boolean] - May edit annotations, notes, manual values and alarm limits.
* _**_substituteValues_**_ [Boolean] - May substitute values.
* _**_ackEvents_**_, _**_ackAlarms_**_, _**_disableAlarms_**_ [Boolean] - May acknowledge events, acknowledge alarms, disable alarms. Without _disableAlarms_ a user (an admin too) can not change `alarmDisabled`, shelve, throttle or stop the scan of a point, or change the alarm policies.
* _**_group1List_**_ [Array of String] - _group1_ values the role can see. Empty = all.
* _**_group1CommandList_**_ [Array of String] - _group1_ values the role can command. Empty = all the stations the user can see: a user restricted by _group1List_ can only command those stations (when both lists are given, a station must be in both). Special `$$` commands (no point) are allowed to a user restricted by either list only when _group1CommandList_ contains `$$`.
* _**_displayList_**_ [Array of String] - Display files (e.g. `kaw2.svg`) the role can open; enforced for the `.svg` files under `/svg` and for the display editing routes of a non-admin _editDisplays_ role. Empty = all; admins open any display.
* _**_cimEngineering_**_ [Boolean] - CIM-EMS engineering: upload and activate network models, approve binding revisions, download CIM-EMS artifacts. Checked in addition to _isAdmin_. Default false.
* _**_iec61131Deploy_**_ [Boolean] - Full rights on IEC61131 soft-PLC projects: read, edit, check, save, delete, deploy and roll back (`auth/iec61131/*`). _isAdmin_ alone can do all but deploy and roll back; the deploy right is not implied by _isAdmin_. Default false; the seeded `admin` role grants it.
* _**_viewSecEvents_**_ [Boolean] - May open the Security Events viewer (_secEvents_). Not implied by _isAdmin_. Default false; the seeded `admin` and `security` roles grant it.
* _**_editDisplays_**_ [Boolean] - May list, open and save the SVG displays (SVG Editor, `auth/listDisplays`, `auth/openDisplay`, `auth/saveDisplay`); limited to the _displayList_ when it is not empty. _isAdmin_ also allows it. Default false; the seeded `admin` role grants it.
* _**_controlScan_**_ [Boolean] - May limit the traffic of a point in its driver, or stop its scan (`auth/suppressPoint`, levels 1 and 3, which need _disableAlarms_ too). Shelving (level 2) needs only _disableAlarms_. Not implied by _isAdmin_. Default false; the seeded `admin` role grants it.
* _**_retrieveFiles_**_, _**_deleteFiles_**_, _**_sendFiles_**_ [Boolean] - [File transfer](#file-transfer): list, retrieve, verify and test; delete stored files and files of devices; upload, publish, send and release from quarantine. Not implied by _isAdmin_. Default false; granted to the role named `admin` by the seed and, when the field is missing, at server start.
* _**_maxSessionDays_**_ [Double] - Session (JWT) lifetime in days. Default 3.

## _userActions_ collection

Audit log written by _server_realtime_auth_ through a queue (model `app/models/userAction.model.js`): sign-in, user/role/configuration changes, commands, acknowledgements, blocks, substitutions, limits, notes and similar operator actions. Passwords are removed from logged request bodies. No automatic expiry; see the index table above for a TTL option.

* _**__id_**_ [ObjectId] - Document id.
* _**_username_**_ [String] - User who performed the action (the login name supplied, for sign-in attempts).
* _**_action_**_ [String] - Action name (e.g. `signin`, `Remove All Events`).
* _**_pointKey_**_ [Double] - Affected point key, when the action targets a tag.
* _**_tag_**_ [String] - Affected tag name, when the action targets a tag.
* _**_properties_**_ [Object] - Action details (e.g. the request body without password, the command value).
* _**_timeTag_**_ [Date] - When the action happened. Indexed (`actionsTimeTagIndex`).

## _revokedTokens_ collection

Session tokens ended by a sign-out before their expiry, written by _server_realtime_auth_ and read back every 10 seconds (so all server instances refuse them). A TTL index on _expireAt_ removes each entry when the token would have expired anyway.

* _**__id_**_ [String] - Token id (`jti` claim).
* _**_expireAt_**_ [Date] - Expiry of the token.

## Extending the Database Schema

MongoDB schemas can be extended without affecting the JSON-SCADA standard processes. New properties and collections can be added to the standard schema. However, care should be taken to avoid naming collisions with future properties of the system.

All JSON-SCADA collections and fields are named with an initial lower case letter.
So, extended collections and properties should avoid this reserved convention.

It is recommended that custom collections and extended fields/properties be named with an initial upper case letter and also should be used a prefix that can identify the company and/or application.

# PostgreSQL/TimescaleDB Schema

## Historian table

In this table historical data is written. Local and source timestamps are recorded so that SOE events can be also extracted from this table. This table is converted to a TimescaleDB hypertable to be treated optimally as a time series table. The recommended partition is by day, but this can be changed if desired.

    CREATE TABLE hist (
        tag text not null,
        time_tag TIMESTAMPTZ(3),
        value float not null,
        value_json jsonb,
        time_tag_at_source TIMESTAMPTZ(3),
        flags bit(8) not null,
        PRIMARY KEY ( tag, time_tag )
        );
    CREATE INDEX ind_timeTag on hist ( time_tag );
    CREATE INDEX ind_tagTimeTag on hist ( tag, time_tag_at_source );
    comment on table hist is 'Historical data table';
    comment on column hist.tag is 'String key for the point';
    comment on column hist.value is 'Value as a double precision float';
    comment on column hist.time_tag is 'GMT Timestamp for the time data was received by the server';
    comment on column hist.time_tag_at_source is 'Field GMT timestamp for the event (null if not available)';
    comment on column hist.value_json is 'Structured value as JSON, can be null when do not apply. For digital point it should be the status as in {s:"OFF"}';
    comment on column hist.flags is 'Bit mask 0x80=value invalid, 0x40=Time tag at source invalid, 0x20=Analog, 0x10=value recorded by integrity (not by variation)';

    -- timescaledb hypertable, partitioned by day
    SELECT create_hypertable('hist', 'time_tag', chunk_time_interval=>86400000000);
    -- data retention policy (older data will be deleted)
    SELECT add_retention_policy('hist', INTERVAL '45 days');

Rows are queued by _cs_data_processor_ as SQL files and loaded by [src/process_pg_sql](../../../src/process_pg_sql/README.md) (`process_pg_hist` service). See [MongoDB _hist_ versus PostgreSQL _hist_](#mongodb-hist-versus-postgresql-hist) for the differences from the MongoDB time series collection. Authoritative DDL: [sql/create_tables.sql](../../../sql/create_tables.sql).

## Realtime Data Table

This table is updated with all fields and values changed from the realtimeData collection from the MongoDB database. It is a helper for apps that can use only the PostgreSQL historian. The internal structure of the realtimeData collection is reflected in the _json_data_ field that has _jsonb_ type (PostgreSQL binary JSON), so when this internal schema changes it is automatically updated here without changing the PostgreSQL table schema. The application should select the data fields it needs from this JSON object structure. This table only has the latest snapshots for tags, it does not grow with time, so it does not need to be converted to be managed by TimescaleDB.

    CREATE TABLE realtime_data (
        tag text not null,
        time_tag TIMESTAMPTZ(3) not null,
        json_data jsonb,
        PRIMARY KEY ( tag )
        );

    comment on table realtime_data is 'Realtime data and catalog data';
    comment on column realtime_data.tag is 'String key for the point';
    comment on column realtime_data.time_tag is 'GMT Timestamp for the data update';
    comment on column realtime_data.json_data is 'Data image as JSON from Mongodb realtimeData collection';
    CREATE INDEX ind_tag on realtime_data ( tag );

## Helper Views for Grafana

These views are helpful to create queries in Grafana, the column names are adapted to what is best expected by the Grafana query editor.

    CREATE VIEW grafana_hist AS
        SELECT
            time_tag AS "time",
            tag AS metric,
            value as value,
            time_tag_at_source,
            value_json,
            flags
        FROM hist;

    CREATE VIEW grafana_realtime AS
        SELECT
            tag as metric, 
            time_tag as time, 
            cast(json_data->>'value' as float) as value, 
            cast(json_data->>'_id' as text) as point_key, 
            json_data->>'valueString' as value_string, 
            cast(json_data->>'invalid' as boolean) as invalid, 
            json_data->>'description' as description, 
            json_data->>'group1' as group1  
        FROM realtime_data;
