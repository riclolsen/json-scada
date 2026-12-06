// {json:scada} IEC61131 level control demo: creates the driver instance and
// the connection that runs the level_control project. Run with mongosh on
// the {json:scada} database, for example:
//   mongosh "mongodb://127.0.0.1:27017/json_scada" setup-demo.js
// then deploy the project and start the driver (see README.md here).
// Safe to run again: existing documents are kept.

const CONNECTION_NUMBER = 61131
const CONNECTION_NAME = 'LEVELDEMO'
const INSTANCE = 1

const instances = db.getCollection('protocolDriverInstances')
if (!instances.findOne({ protocolDriver: 'IEC61131', protocolDriverInstanceNumber: INSTANCE })) {
  instances.insertOne({
    protocolDriver: 'IEC61131',
    protocolDriverInstanceNumber: INSTANCE,
    enabled: true,
    logLevel: 1,
    nodeNames: [],
    activeNodeName: '',
    activeNodeKeepAliveTimeTag: new Date(0),
    keepProtocolRunningWhileInactive: false,
  })
  print('created driver instance IEC61131 #' + INSTANCE)
} else print('driver instance IEC61131 #' + INSTANCE + ' exists')

const connections = db.getCollection('protocolConnections')
const cur = connections.findOne({ protocolConnectionNumber: CONNECTION_NUMBER })
if (cur && (cur.protocolDriver !== 'IEC61131' || cur.name !== CONNECTION_NAME)) {
  print(
    'ERROR: connection number ' + CONNECTION_NUMBER + ' is used by ' + cur.protocolDriver + ' ' +
      cur.name + '; change CONNECTION_NUMBER in this script'
  )
  quit(1)
}
if (!cur) {
  if (connections.findOne({ name: CONNECTION_NAME })) {
    print('ERROR: a connection named ' + CONNECTION_NAME + ' exists with another number')
    quit(1)
  }
  connections.insertOne({
    protocolDriver: 'IEC61131',
    protocolDriverInstanceNumber: INSTANCE,
    protocolConnectionNumber: CONNECTION_NUMBER,
    name: CONNECTION_NAME,
    description: 'IEC 61131-3 soft-PLC demo: LIC-101 tank level control',
    enabled: true,
    commandsEnabled: true,
    projectName: 'level_control',
    projectSource: 'mongodb',
    projectDir: '',
    runMode: 'run',
    scanPeriodMs: 0,
    inputReadTimeoutMs: 0,
    inputMaxAgeMs: 0,
    outputMinIntervalMs: 0,
    invalidateOutputsOnFault: true,
    autoCreateTags: true,
    allowPlcCommands: false,
    stats: {},
  })
  print('created connection ' + CONNECTION_NUMBER + ' ' + CONNECTION_NAME)
} else print('connection ' + CONNECTION_NUMBER + ' ' + CONNECTION_NAME + ' exists')

if (!db.getCollection('iec61131Projects').findOne({ name: 'level_control', 'deployed.hash': { $exists: true } }))
  print(
    'next: deploy the project, e.g. bin/iec61131-runtime push --dir src/iec61131-go/examples/level_control ' +
      '--deploy --comment "level control demo" --config conf/json-scada.json'
  )
