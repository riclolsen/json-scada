const mongoose = require('mongoose')
const Double = require('./double')

const Role = mongoose.model(
  'Role',
  new mongoose.Schema({
    name: { type: String, default: 'new role' },
    isAdmin: { type: Boolean, default: false },
    changePassword: { type: Boolean, default: false },
    sendCommands: { type: Boolean, default: false },
    enterAnnotations: { type: Boolean, default: false },
    enterNotes: { type: Boolean, default: false },
    enterManuals: { type: Boolean, default: false },
    enterLimits: { type: Boolean, default: false },
    substituteValues: { type: Boolean, default: false },
    ackEvents: { type: Boolean, default: false },
    ackAlarms: { type: Boolean, default: false },
    disableAlarms: { type: Boolean, default: false },
    cimEngineering: { type: Boolean, default: false },
    // may deploy and roll back IEC61131 soft-PLC projects
    iec61131Deploy: { type: Boolean, default: false },
    // may read the security events (secEvents)
    viewSecEvents: { type: Boolean, default: false },
    // may list, open and save the svg displays (SVG editor), as isAdmin does
    editDisplays: { type: Boolean, default: false },
    // may limit the traffic of a point (pointSuppressions)
    controlScan: { type: Boolean, default: false },
    // file transfer: retrieve from devices; delete; upload, publish, send
    retrieveFiles: { type: Boolean, default: false },
    deleteFiles: { type: Boolean, default: false },
    sendFiles: { type: Boolean, default: false },
    group1List: { type: [String], default: [] },
    group1CommandList: { type: [String], default: [] },
    displayList: { type: [String], default: [] },
    maxSessionDays: { type: Double, default: 3.0 },
  }),
  'roles'
)

module.exports = Role
