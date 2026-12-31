var validationLevel = "strict";
var validationAction = "error";
var protocolDriverNames = [
  "IEC60870-5-104",
  "IEC60870-5-104_SERVER",
  "IEC60870-5-101",
  "IEC60870-5-101_SERVER",
  "IEC60870-5-103",
  "I104M",
  "DNP3",
  "DNP3_SERVER",
  "PLCTAG",
  "PLC4X",
  "OPC-UA",
  "OPC-UA_SERVER",
  "OPC-DA",
  "OPC-DA_SERVER",
  "TELEGRAF",
  "MODBUS",
  "SUNSPEC",
  "IEC61131",
  "MODBUS_SERVER",
  "MQTT",
  "SPARKPLUG-B",
  "MQTT-SPARKPLUG-B",
  "MQTT-UNS",
  "IEC61850-GOOSE",
  "IEC61850",
  "IEC61850_SERVER",
  "CIP-ETHERNET/IP",
  "S7",
  "ADS",
  "SPA-BUS",
  "BACNET",
  "FTP_SFTP",
  "ICCP",
  "ICCP_SERVER",
  "PI_DATA_ARCHIVE_INJECTOR",
  "PI_DATA_ARCHIVE_CLIENT",
  "INFLUXDB_INJECTOR",
  "INFLUXDB_CLIENT",
  "ONVIF",
  "CIM-EMS",
  "NODE-RED",
  "N8N",
  "ALARM-ANALYTICS",
  "UNDEFINED",
];

var protocolDriverInstancesValidator = {
  $jsonSchema: {
    bsonType: "object",
    required: [
      "protocolDriver",
      "protocolDriverInstanceNumber",
      "enabled",
      "logLevel",
      "nodeNames",
    ],
    additionalProperties: true,
    properties: {
      _id: {
        bsonType: "objectId",
      },
      protocolDriver: {
        bsonType: "string",
        enum: protocolDriverNames,
        description: "Driver name. Required.",
      },
      protocolDriverInstanceNumber: {
        bsonType: ["double", "long", "int"],
        minimum: 1,
        description:
          "Number id for the instance. Must be an integer > 0. Must not repeat for the same driver. Required.",
      },
      enabled: {
        bsonType: "bool",
        enum: [true, false],
        description: "Driver instance enabled. Required.",
      },
      logLevel: {
        bsonType: ["double", "long", "int"],
        minimum: 0,
        maximum: 3,
        description: "Log level. 0=min,1=basic,2=detailed,3=debug. Required.",
      },
      nodeNames: {
        bsonType: "array",
        minItems: 0,
        uniqueItems: true,
        additionalProperties: false,
        items: {
          bsonType: "string",
          additionalProperties: false,
          description:
            "Names of nodes (computers) part of the system. Required.",
        },
      },
      activeNodeName: {
        bsonType: ["string", "null"],
        description:
          "Name of the currently (or last) active node for the driver instance. Should be on of the listed in nodeNames property.",
      },
      activeNodeKeepAliveTimeTag: {
        bsonType: ["date", "null"],
        description:
          "Date/time of the last keep alive update for the driver instance.",
      },
      keepProtocolRunningWhileInactive: {
        bsonType: ["bool", "null"],
        enum: [true, false],
        description: "Keep protocol connection open while not the active node.",
      },
      softwareVersion: {
        bsonType: ["string", "null"],
        description: "Software version.",
      },
      stats: {
        bsonType: ["object", "string", "null"],
        description: "Driver specific statistics.",
      },
    },
  },
};

var processInstancesValidator = {
  $jsonSchema: {
    bsonType: "object",
    required: [
      "processName",
      "processInstanceNumber",
      "enabled",
      "logLevel",
      "nodeNames",
    ],
    additionalProperties: true,
    properties: {
      _id: {
        bsonType: "objectId",
      },
      processName: {
        bsonType: "string",
        enum: [
          "CALCULATIONS",
          "CS_DATA_PROCESSOR",
          "CS_CUSTOM_PROCESSOR",
          "SERVER_REALTIME",
          "ALARM_BEEP",
          "DYNAMIC_CALCULATIONS",
          "ALARM_PROCESSOR",
          "MONGOFW",
          "MONGOWR",
        ],
        description: "Process name. Required.",
      },
      processInstanceNumber: {
        bsonType: ["double", "long", "int"],
        minimum: 1,
        description:
          "Number id for the instance. Must be an integer > 0. Must not repeat for the same process. Required.",
      },
      enabled: {
        bsonType: "bool",
        enum: [true, false],
        description: "Process instance enabled. Required.",
      },
      logLevel: {
        bsonType: ["double", "long", "int"],
        minimum: 0,
        maximum: 3,
        description: "Log level. 0=min,1=basic,2=detailed,3=debug. Required.",
      },
      nodeNames: {
        bsonType: "array",
        minItems: 0,
        uniqueItems: true,
        additionalProperties: false,
        items: {
          bsonType: "string",
          additionalProperties: false,
          description:
            "Names of nodes (computers) part of the system. Required.",
        },
      },
      activeNodeName: {
        bsonType: ["string", "null"],
        description:
          "Name of the currently (or last) active node for the process instance. Should be on of the listed in nodeNames property.",
      },
      activeNodeKeepAliveTimeTag: {
        bsonType: ["date", "null"],
        description:
          "Date/time of the last keep alive update for the process instance.",
      },
      softwareVersion: {
        bsonType: ["string", "null"],
        description: "Software version.",
      },
      periodOfCalculation: {
        bsonType: ["double", "long", "int", "null"],
        description: "Period of cycle of calculations in seconds.",
      },
      stats: {
        bsonType: ["object", "null"],
        additionalProperties: true,
        description: "Process specific statistics.",
        properties: {
          latencyAvg: {
            bsonType: ["double", "long", "int"],
            description:
              "Average latency of change stream processing in milliseconds.",
          },
          latencyAvgMinute: {
            bsonType: ["double", "long", "int"],
            description: "Latency average over a minute in milliseconds.",
          },
          latencyPeak: {
            bsonType: ["double", "long", "int"],
            description: "Absolute peak of latency in milliseconds.",
          },
        },
      },
    },
  },
};

var protocolConnectionsValidator = {
  $jsonSchema: {
    bsonType: "object",
    required: [
      "protocolDriver",
      "protocolDriverInstanceNumber",
      "protocolConnectionNumber",
      "name",
      "description",
      "enabled",
      "commandsEnabled",
    ],
    additionalProperties: true,
    properties: {
      // file transfer settings (see docs/schema.md)
      fileTransfer: {
        bsonType: ["object", "null"],
        properties: {
          enabled: { bsonType: "bool" },
          group1: { bsonType: "string" },
          directories: { bsonType: "array", items: { bsonType: "string" } },
          patterns: { bsonType: "array", items: { bsonType: "string" } },
          uploadPatterns: { bsonType: "array", items: { bsonType: "string" } },
          autoRetrieve: { bsonType: "bool" },
          deleteSourceAfterStore: { bsonType: "bool" },
          allowDelete: { bsonType: "bool" },
          allowSend: { bsonType: "bool" },
          allowUpload: { bsonType: "bool" },
          allowRemoteDelete: { bsonType: "bool" },
        },
      },
      _id: {
        bsonType: "objectId",
      },
      protocolDriver: {
        bsonType: "string",
        enum: protocolDriverNames,
        description: "Protocol driver name. Required.",
      },
      protocolDriverInstanceNumber: {
        bsonType: ["double", "long", "int"],
        minimum: 1,
        description:
          "Number id for the driver instance. Must be an integer > 0. Should match an existing instance defined in protocolDriverInstances. Required.",
      },
      protocolConnectionNumber: {
        bsonType: ["double", "long", "int"],
        minimum: 1,
        description:
          "Number code for identification of the connection. Required.",
      },
      name: {
        bsonType: "string",
        description:
          "Short name describing the connection. This name will appear in protocol logs. Required.",
      },
      description: {
        bsonType: "string",
        description: "Long name describing the connection. Required.",
      },
      enabled: {
        bsonType: "bool",
        enum: [true, false],
        description: "Process instance enabled. Required.",
      },
      commandsEnabled: {
        bsonType: "bool",
        enum: [true, false],
        description:
          "Must be true to allow commands to be forwarded in the connection. Required.",
      },
      logLevel: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        maximum: 3,
        description: "Log level. 0=min,1=basic,2=detailed,3=debug. Required.",
      },
      ipAddressLocalBind: {
        bsonType: ["string", "null"],
        description:
          "IP address and port (like in 0.0.0.0:2404) for network listening.",
      },
      ipAddresses: {
        bsonType: "array",
        minItems: 0,
        uniqueItems: true,
        additionalProperties: false,
        items: {
          bsonType: "string",
          additionalProperties: false,
          description:
            "IP addresses of servers to connect or clients allowed to connect.",
        },
      },
      endpointURLs: {
        bsonType: "array",
        minItems: 0,
        uniqueItems: true,
        additionalProperties: false,
        items: {
          bsonType: "string",
          additionalProperties: false,
          description: "OPC-UA server URLs.",
        },
      },
      localLinkAddress: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Local link address.",
      },
      remoteLinkAddress: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Remote link address.",
      },
      giInterval: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Time in seconds for Station General Interrogation.",
      },
      testCommandInterval: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Time in seconds for Test Command.",
      },
      timeSyncInterval: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Time in seconds for time sync operation.",
      },
      sizeOfCOT: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 1,
        maximum: 2,
        description: "Size of cause of transmission field.",
      },
      sizeOfCA: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 1,
        maximum: 2,
        description: "Size of cause of common address field.",
      },
      sizeOfIOA: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 1,
        maximum: 3,
        description: "Size of cause of information object address field.",
      },
      k: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Protocol parameter.",
      },
      w: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Protocol parameter.",
      },
      t0: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Protocol parameter in seconds.",
      },
      t1: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Protocol parameter in seconds.",
      },
      t2: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Protocol parameter in seconds.",
      },
      t3: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Protocol parameter in seconds.",
      },
      serverModeMultiActive: {
        bsonType: ["bool", "null"],
        enum: [true, false],
        description: "Protocol parameter.",
      },
      maxClientConnections: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Protocol parameter.",
      },
      maxQueueSize: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Protocol parameter.",
      },
      options: {
        bsonType: ["string", "null"],
        description: "Additional options",
      },
      portName: {
        bsonType: ["string", "null"],
        description: "Serial port parameter.",
      },
      baudRate: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Serial port parameter.",
      },
      stopBits: {
        bsonType: ["string", "null"],
        enum: ["One", "One5", "Two"],
        description: "Serial port parameter.",
      },
      handshake: {
        bsonType: ["string", "null"],
        enum: ["None", "Xon", "Rts", "RtsXon"],
        description: "Serial port parameter.",
      },
      timeoutForACK: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Protocol parameter.",
      },
      timeoutRepeat: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Protocol parameter.",
      },
      linkMaxRetries: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        maximum: 255,
        description:
          "IEC 101/103 client: repeats of an unanswered link frame before the link is down.",
      },
      clockSyncMode: {
        bsonType: ["string", "null"],
        description:
          "IEC 101/104 servers: clock synchronisation from the master: ignore, reject or set.",
      },
      clockSyncMaxStep: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Largest clock step accepted from the master, in seconds.",
      },
      clockSyncDeadband: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Clock difference left as it is, in milliseconds.",
      },
      clockSyncMinInterval: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        description: "Least time between two clock steps, in seconds.",
      },
      localSelectConfirm: {
        bsonType: ["bool", "null"],
        description:
          "IEC 101/104 servers: confirm selects without asking the source device.",
      },
      useSingleCharACK: {
        bsonType: ["bool", "null"],
        enum: [true, false],
        description: "Protocol parameter.",
      },
      sizeOfLinkAddress: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        maximum: 2,
        description: "Protocol parameter.",
      },
      asyncOpenDelay: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        maximum: 2,
        description: "Protocol parameter.",
      },
      class0ScanInterval: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        maximum: 3600,
        description:
          "Protocol parameter. IEC61850: report integrity period in seconds (0-3600). Other drivers: 0-2 (see anyOf below).",
      },
      class1ScanInterval: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        maximum: 2,
        description: "Protocol parameter.",
      },
      class2ScanInterval: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        maximum: 2,
        description: "Protocol parameter.",
      },
      class3ScanInterval: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        maximum: 2,
        description: "Protocol parameter.",
      },
      timeSyncMode: {
        bsonType: ["double", "long", "int", "null"],
        minimum: 0,
        maximum: 2,
        description: "Protocol parameter.",
      },
      enableUnsolicited: {
        bsonType: ["bool", "null"],
        enum: [true, false],
        description: "Protocol parameter.",
      },
      rangeScans: {
        bsonType: "array",
        minItems: 0,
        uniqueItems: true,
        additionalProperties: false,
        items: {
          bsonType: ["object", "null"],
          additionalProperties: true,
          properties: {
            group: {
              bsonType: ["double", "long", "int", "null"],
              minimum: 0,
            },
            variation: {
              bsonType: ["double", "long", "int", "null"],
              minimum: 0,
            },
            startAddress: {
              bsonType: ["double", "long", "int", "null"],
              minimum: 0,
            },
            stopAddress: {
              bsonType: ["double", "long", "int", "null"],
              minimum: 0,
            },
            period: {
              bsonType: ["double", "long", "int", "null"],
              minimum: 0,
            },
          },
        },
      },
      allowTLSv10: {
        bsonType: ["bool", "null"],
      },
      allowTLSv11: {
        bsonType: ["bool", "null"],
      },
      allowTLSv12: {
        bsonType: ["bool", "null"],
      },
      allowTLSv13: {
        bsonType: ["bool", "null"],
      },
      chainValidation: {
        bsonType: ["bool", "null"],
      },
      allowOnlySpecificCertificates: {
        bsonType: ["bool", "null"],
      },
      autoAcceptUntrustedCertificates: {
        bsonType: ["bool", "null"],
      },
      securityMode: {
        bsonType: ["string", "null"],
      },
      securityPolicy: {
        bsonType: ["string", "null"],
      },
      cipherList: {
        bsonType: ["string", "null"],
      },
      localCertFilePath: {
        bsonType: ["string", "null"],
      },
      peerCertFilePath: {
        bsonType: ["string", "null"],
      },
      rootCertFilePath: {
        bsonType: ["string", "null"],
      },
      privateKeyFilePath: {
        bsonType: ["string", "null"],
      },
      deadBand: {
        bsonType: ["double", "long", "int", "null"],
      },
      hoursShift: {
        bsonType: ["double", "long", "int", "null"],
      },
      autoCreateTags: {
        bsonType: ["bool", "null"],
      },
      peerIdentification: {
        bsonType: ["bool", "null"],
      },
      autoCreateTagPublishingInterval: {
        bsonType: ["double", "long", "int", "null"],
      },
      autoCreateTagSamplingInterval: {
        bsonType: ["double", "long", "int", "null"],
      },
      autoCreateTagQueueSize: {
        bsonType: ["double", "long", "int", "null"],
      },
      configFileName: {
        bsonType: ["string", "null"],
      },
      topics: {
        bsonType: "array",
        minItems: 0,
        uniqueItems: true,
        additionalProperties: false,
        items: {
          bsonType: "string",
          additionalProperties: false,
          description: "MQTT topics",
        },
      },
      topicsAsFiles: {
        bsonType: "array",
        minItems: 0,
        uniqueItems: true,
        additionalProperties: false,
        items: {
          bsonType: "string",
          additionalProperties: false,
          description: "MQTT topics as binary files",
        },
      },
      topicsScripted: {
        bsonType: "array",
        minItems: 0,
        uniqueItems: true,
        additionalProperties: false,
        items: {
          bsonType: ["object", "null"],
          additionalProperties: true,
          properties: {
            topic: {
              bsonType: "string",
            },
            script: {
              bsonType: "string",
            },
          },
        },
      },
      clientId: {
        bsonType: ["string", "null"],
      },
      groupId: {
        bsonType: ["string", "null"],
      },
      edgeNodeId: {
        bsonType: ["string", "null"],
      },
      deviceId: {
        bsonType: ["string", "null"],
      },
      scadaHostId: {
        bsonType: ["string", "null"],
      },
      publishTopicRoot: {
        bsonType: ["string", "null"],
      },
      username: {
        bsonType: ["string", "null"],
      },
      password: {
        bsonType: ["string", "null"],
      },
      pfxFilePath: {
        bsonType: ["string", "null"],
      },
      passphrase: {
        bsonType: ["string", "null"],
      },
      clsIdApp: {
        bsonType: ["string", "null"],
      },      
      clsIdServer: {
        bsonType: ["string", "null"],
      },      
      prgIdServer: {
        bsonType: ["string", "null"],
      },      
      prgIdCurrServer: {
        bsonType: ["string", "null"],
      },
      stats: {
        bsonType: ["object", "null"],
        description: "Driver specific statistics.",
      },
    },
    // Ranges that depend on protocolDriver ($jsonSchema has no if/then).
    anyOf: [
      // IEC61850: class0ScanInterval is the report integrity period (0-3600 s, checked above).
      { properties: { protocolDriver: { enum: ["IEC61850"] } } },
      // Other drivers (DNP3 class 0 scan): 0-2.
      { properties: { class0ScanInterval: { maximum: 2 } } },
    ],
  },
};

// create hist time series collection
db.createCollection("hist", {
  timeseries: {
    timeField: "timeTag",
    metaField: "tag",
    // granularity: 'minutes',
    bucketMaxSpanSeconds: 3600,
    bucketRoundingSeconds: 3600,
  },
  expireAfterSeconds: 60 * 60 * 24 * 60, // 60 days, kept equal to systemSettings histRetentionDays by the data processor
});

db.createCollection("protocolDriverInstances", {
  validationLevel: validationLevel,
  validationAction: validationAction,
  validator: protocolDriverInstancesValidator,
});
db.protocolDriverInstances.createIndex(
  { protocolDriver: 1, protocolDriverInstanceNumber: 1 },
  { name: "protocolDriverInstancesIndex", unique: true },
);

db.createCollection("processInstances", {
  validationLevel: validationLevel,
  validationAction: validationAction,
  validator: processInstancesValidator,
});
db.processInstances.createIndex(
  { processName: 1, processInstanceNumber: 1 },
  { name: "processInstancesIndex", unique: true },
);

// Preview jobs of TELEGRAF connections: short lived, not part of backups
db.createCollection("telegrafPreviews");
db.telegrafPreviews.createIndex(
  { expiresAt: 1 },
  { expireAfterSeconds: 0 }
);

// Questions about the plugins of the installed Telegraf: short lived too
db.createCollection("telegrafPluginJobs");
db.telegrafPluginJobs.createIndex(
  { expiresAt: 1 },
  { expireAfterSeconds: 0 }
);

db.createCollection("protocolConnections", {
  validationLevel: validationLevel,
  validationAction: validationAction,
  validator: protocolConnectionsValidator,
});
db.protocolConnections.createIndex(
  { protocolConnectionNumber: 1 },
  { name: "protocolConnectionNumberIndex", unique: true },
);

db.createCollection("commandsQueue");
db.createCollection("realtimeData");
db.realtimeData.createIndex({ tag: 1 }, { name: "tagIndex", unique: true });
db.realtimeData.createIndex({
  protocolSourceConnectionNumber: 1,
  protocolSourceCommonAddress: 1,
  protocolSourceObjectAddress: 1,
});
db.realtimeData.createIndex({
  group1: 1,
  group2: 1,
});
db.realtimeData.createIndex({
  invalid: 1,
  alarmed: 1,
});
// frozen analogs scan of cs_data_processor (index also in retention.go/.js)
db.realtimeData.createIndex(
  { frozenDetectTimeout: 1 },
  {
    name: "frozenDetectIndex",
    partialFilterExpression: { type: "analog", frozen: false, frozenDetectTimeout: { $gt: 0 } },
  }
);

// soeData (sequence of events) and alarmsData (alarm list) are normal collections;
// the data processor (instance 1) removes the documents older than the retention
// (systemSettings soeRetentionDays / alarmsRetentionDays, 60 days by default) once a day
db.createCollection("soeData");
db.soeData.createIndex({ timeTag: 1 });
db.soeData.createIndex({ timeTagAtSource: 1 });
db.soeData.createIndex({ group1: 1 });
db.soeData.createIndex({ ack: 1 });

db.createCollection("alarmsData");
db.alarmsData.createIndex({ timeTag: 1 }, { name: "alarmsTimeTagIndex" });
db.alarmsData.createIndex({ pointKey: 1, active: 1 }, { name: "alarmsPointActiveIndex" });
db.alarmsData.createIndex({ ack: 1, timeTag: -1 }, { name: "alarmsAckIndex" });
db.alarmsData.createIndex({ active: 1, timeTag: -1 }, { name: "alarmsActiveIndex" });
db.alarmsData.createIndex({ group1: 1 }, { name: "alarmsGroup1Index" });

// secEvents (security events written by the protocol drivers); removed after
// systemSettings secEventsRetentionDays by cs_data_processor (indexes also in retention.go/.js)
db.createCollection("secEvents");
db.secEvents.createIndex({ timeTag: -1 }, { name: "secEventsTimeTagIndex" });
db.secEvents.createIndex({ severityLevel: 1, timeTag: -1 }, { name: "secEventsSeverityIndex" });
db.secEvents.createIndex({ kind: 1, timeTag: -1 }, { name: "secEventsKindIndex" });
db.secEvents.createIndex({ protocolConnectionNumber: 1, timeTag: -1 }, { name: "secEventsConnectionIndex" });

db.createCollection("roles");
db.roles.createIndex({ name: 1 }, { name: "roleNameIndex", unique: true });
db.createCollection("users");
db.users.createIndex({ username: 1 }, { name: "userNameIndex", unique: true });

db.createCollection("userActions");
db.userActions.createIndex({ timeTag: 1 }, { name: "actionsTimeTagIndex" });
// use this to make records expire after a number of seconds
// db.userActions.createIndex( { timeTag: 1 }, { expireAfterSeconds: 2592000 } )

// CIM-EMS driver collections (src/cim-ems, also created by the driver at startup).
// The GridFS bucket cimArtifacts (cimArtifacts.files/.chunks) is created on first use.
db.createCollection("cimModels");
db.cimModels.createIndex({ modelId: 1, revision: 1 }, { name: "cimModelsIndex", unique: true });
db.cimModels.createIndex(
  { modelId: 1 },
  { name: "cimModelsActiveIndex", unique: true, partialFilterExpression: { status: "active" } }
);
db.createCollection("cimMeasurementBindings");
db.cimMeasurementBindings.createIndex(
  { modelId: 1, bindingRevision: 1, cimMeasurementMrid: 1 },
  { name: "cimBindingsIndex" }
);
db.createCollection("cimRuns");
db.cimRuns.createIndex({ connectionNumber: 1, kind: 1, runId: 1 }, { name: "cimRunsIndex" });
db.cimRuns.createIndex({ createdAt: 1 }, { name: "cimRunsTtl", expireAfterSeconds: 604800 });
db.createCollection("cimContingencyLists");
db.cimContingencyLists.createIndex({ listId: 1 }, { name: "cimContingencyListsIndex", unique: true });
db.createCollection("cimStudyRequests");
db.cimStudyRequests.createIndex({ status: 1, createdAt: 1 }, { name: "cimStudyRequestsIndex" });

// File transfer: catalog of files and queue of the drivers (indexes also in
// server_realtime_auth app/services/file-setup.js). The GridFS bucket transferFiles
// (transferFiles.files/.chunks) is created on first use.
db.createCollection("fileRecords");
db.fileRecords.createIndex(
  { protocolConnectionNumber: 1, direction: 1, sourcePath: 1, sourceTime: 1, size: 1 },
  { name: "retrievedFileIndex", unique: true, partialFilterExpression: { direction: "retrieved" } }
);
db.fileRecords.createIndex({ status: 1, createdAt: -1 }, { name: "statusIndex" });
db.fileRecords.createIndex({ group1: 1, createdAt: -1 }, { name: "group1Index" });
db.fileRecords.createIndex({ recordKey: 1 }, { name: "recordKeyIndex" });
db.createCollection("fileRequests");
db.fileRequests.createIndex(
  { protocolDriver: 1, protocolDriverInstanceNumber: 1, status: 1, createdAt: 1 },
  { name: "queueIndex" }
);
db.fileRequests.createIndex(
  { finishedAt: 1 },
  { name: "finishedTtlIndex", expireAfterSeconds: 2592000 }
);

// IEC61131 soft-PLC projects (src/iec61131-go, indexes also created by the driver at startup)
db.createCollection("iec61131Projects");
db.iec61131Projects.createIndex({ name: 1 }, { name: "iec61131ProjectsNameIndex", unique: true });
db.createCollection("iec61131ProjectHistory");
db.iec61131ProjectHistory.createIndex(
  { projectName: 1, version: -1 },
  { name: "iec61131ProjectHistoryIndex" }
);
db.createCollection("iec61131Retain");

// Alarm analytics (src/alarm-analytics, indexes also created by the service at startup)
db.createCollection("pointSuppressions");
db.createCollection("alarmPolicies");
db.createCollection("suppressionLog");
db.suppressionLog.createIndex(
  { timeTag: 1 },
  { name: "suppressionLogTTLIndex", expireAfterSeconds: 7776000 }
);
db.suppressionLog.createIndex({ pointKey: 1, timeTag: -1 }, { name: "suppressionLogPointIndex" });
db.createCollection("alarmIncidents");
db.alarmIncidents.createIndex({ status: 1, timeBegin: -1 }, { name: "alarmIncidentsStatusIndex" });
db.alarmIncidents.createIndex({ timeBegin: -1 }, { name: "alarmIncidentsTimeIndex" });
db.createCollection("sensorFindings");
db.sensorFindings.createIndex(
  { resolvedAt: 1 },
  { name: "sensorFindingsTTLIndex", expireAfterSeconds: 7776000 }
);

// Upgrades: createCollection above is a no-op for existing collections, so refresh their validators
// (for example new protocol driver names). collMod does not revalidate existing documents.
[
  ["protocolDriverInstances", protocolDriverInstancesValidator],
  ["processInstances", processInstancesValidator],
  ["protocolConnections", protocolConnectionsValidator],
].forEach(function (cv) {
  db.runCommand({
    collMod: cv[0],
    validator: cv[1],
    validationLevel: validationLevel,
    validationAction: validationAction,
  });
});

// Upgrades: the TELEGRAF-LISTENER driver (Telegraf over UDP) was removed. Its instances and
// connections are disabled and its points marked invalid, so that no last value looks current.
// Nothing is converted or deleted: create TELEGRAF connections and delete the old records.
(function () {
  var filter = { protocolDriver: "TELEGRAF-LISTENER" };
  var bypass = { bypassDocumentValidation: true };
  var report = function (text) {
    print("RETIRED" + " TELEGRAF-LISTENER " + text);
  };
  db.protocolDriverInstances.find(filter).forEach(function (i) {
    db.protocolDriverInstances.updateOne({ _id: i._id }, { $set: { enabled: false } }, bypass);
    report("instance " + Number(i.protocolDriverInstanceNumber) + ": disabled, delete it");
  });
  db.protocolConnections.find(filter).forEach(function (c) {
    var number = Number(c.protocolConnectionNumber);
    db.protocolConnections.updateOne({ _id: c._id }, { $set: { enabled: false } }, bypass);
    var points = db.realtimeData.updateMany(
      { protocolSourceConnectionNumber: number },
      { $set: { invalid: true } },
    ).matchedCount;
    report("connection " + number + " (" + c.name + "): disabled, " + points + " points marked invalid");
  });
})();
