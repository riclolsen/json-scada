const mongoose = require('mongoose')
const Double = require('./double')

const ProtocolDriverInstance = mongoose.model(
  'ProtocolDriverInstance',
  new mongoose.Schema({
    protocolDriver: { type: String, default: 'UNDEFINED' },
    protocolDriverInstanceNumber: { type: Double, default: 1.0 },
    enabled: { type: Boolean, default: true },
    logLevel: { type: Double, default: 1.0 },
    nodeNames: { type: [String], default: ['mainNode'] },
    keepProtocolRunningWhileInactive: { type: Boolean, default: false },
    activeNodeName: {type: String, default: ""},
    activeNodeKeepAliveTimeTag: {type: Date, default: null},
    softwareVersion: {type: String, default: ""},
    stats: {type: Object, default: null},
    // TELEGRAF: configuration saved and asked to run (services/telegraf/revisions.js)
    configSavedRevision: { type: Double },
    configRequestedRevision: { type: Double },
    // OS service (process) management options (optional, backward compatible)
    processManagement: {
      managed: { type: Boolean, default: true },
      startMode: { type: String, default: 'auto' }, // auto | manual
      autoRestartOnConfigChange: { type: Boolean, default: true },
    },
    // PLC4X only: 'plc4j' (Java) is the sole implementation offered
    processExecutableVariant: { type: String, default: 'plc4j' },
  }),
  'protocolDriverInstances'
)

module.exports = ProtocolDriverInstance
