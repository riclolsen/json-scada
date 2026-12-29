const express = require('express')
const { authJwt } = require('../middlewares')
const controller = require('../controllers/auth.controller')
const filesController = require('../controllers/files.controller')
const processController = require('../controllers/processManagement.controller')
const cimEmsController = require('../controllers/cimEms.controller')
const alarmsController = require('../controllers/alarms.controller')
const secEventsController = require('../controllers/secEvents.controller')
const findingsController = require('../controllers/findings.controller')
const incidentsController = require('../controllers/incidents.controller')
const suppressionController = require('../controllers/suppression.controller')
const iec61131Controller = require('../controllers/iec61131.controller')
const telegrafController = require('../controllers/telegraf.controller')
const equipmentModelsController = require('../controllers/equipmentModels.controller')

// SVGEdit posts two text fields. The file upload middleware would silently
// truncate SVG text over 1 MiB. Bound the entire form before decoding it.
async function parseDisplayForm(req, res, next) {
  if (!req.is('multipart/form-data')) return next()
  try {
    const form = await new Response(req.body, {
      headers: { 'Content-Type': req.get('Content-Type') },
    }).formData()
    req.body = { file: form.get('file'), content: form.get('content') }
  } catch {
    return res.status(400).send({ error: 'Invalid display form' })
  }
  next()
}

module.exports = function (app, accessPoint) {
  app.use(function (req, res, next) {
    res.header(
      'Access-Control-Allow-Headers',
      'x-access-token, Origin, Content-Type, Accept'
    )
    next()
  })

  app.post(accessPoint + 'auth/signin', controller.signin)
  app.post(accessPoint + 'auth/signout', controller.signout)

  app.use(
    accessPoint + 'auth/listUserActions',
    [authJwt.isAdmin],
    controller.listUserActions
  )
  app.post(
    accessPoint + 'auth/createTag',
    [authJwt.isAdmin],
    controller.createTag
  )
  app.post(
    accessPoint + 'auth/updateTag',
    [authJwt.isAdmin],
    controller.updateTag
  )
  app.post(
    accessPoint + 'auth/deleteTag',
    [authJwt.isAdmin],
    controller.deleteTag
  )
  app.use(accessPoint + 'auth/listTags', [authJwt.isAdmin], controller.listTags)
  app.post(
    accessPoint + 'auth/updateProtocolConnection',
    [authJwt.isAdmin],
    controller.updateProtocolConnection
  )
  app.post(
    accessPoint + 'auth/deleteProtocolConnection',
    [authJwt.isAdmin],
    controller.deleteProtocolConnection
  )
  app.post(
    accessPoint + 'auth/createProtocolConnection',
    [authJwt.isAdmin],
    controller.createProtocolConnection
  )
  app.use(
    accessPoint + 'auth/getProtocolConnectionModel',
    [authJwt.isAdmin],
    controller.getProtocolConnectionModel
  )
  app.use(
    accessPoint + 'auth/listProtocolConnections',
    [authJwt.isAdmin],
    controller.listProtocolConnections
  )
  app.use(
    accessPoint + 'auth/listNodes',
    [authJwt.isAdmin],
    controller.listNodes
  )
  app.post(
    accessPoint + 'auth/deleteProtocolDriverInstance',
    [authJwt.isAdmin],
    controller.deleteProtocolDriverInstance
  )
  app.post(
    accessPoint + 'auth/createProtocolDriverInstance',
    [authJwt.isAdmin],
    controller.createProtocolDriverInstance
  )
  app.use(
    accessPoint + 'auth/listProtocolDriverInstances',
    [authJwt.isAdmin],
    controller.listProtocolDriverInstances
  )
  app.post(
    accessPoint + 'auth/updateProtocolDriverInstance',
    [authJwt.isAdmin],
    controller.updateProtocolDriverInstance
  )
  app.use(
    accessPoint + 'auth/listUsers',
    [authJwt.isAdmin],
    controller.listUsers
  )
  app.use(
    accessPoint + 'auth/listRoles',
    [authJwt.isAdmin],
    controller.listRoles
  )
  app.post(
    accessPoint + 'auth/userAddRole',
    [authJwt.isAdmin],
    controller.userAddRole
  )
  app.post(
    accessPoint + 'auth/userRemoveRole',
    [authJwt.isAdmin],
    controller.userRemoveRole
  )
  app.use(
    accessPoint + 'auth/listGroup1',
    [authJwt.isAdmin],
    controller.listGroup1
  )
  app.get(
    accessPoint + 'auth/userDisplays',
    [authJwt.verifyToken],
    controller.userDisplays
  )
  // file transfer: catalog, downloads and requests for the drivers
  app.get(
    accessPoint + 'auth/files/download',
    [authJwt.isFileUser],
    filesController.download
  )
  for (const [route, guard] of [
    ['listFiles', authJwt.isFileUser],
    ['getRecord', authJwt.isFileUser],
    ['listConnections', authJwt.isFileUser],
    ['listRequests', authJwt.isFileUser],
    ['verify', authJwt.isFileRetriever],
    ['setKeep', authJwt.isFileRetriever],
    ['requestList', authJwt.isFileRetriever],
    ['requestRetrieve', authJwt.isFileRetriever],
    ['requestTest', authJwt.isFileRetriever],
    ['cancelRequest', authJwt.isFileRetriever],
    ['deleteFiles', authJwt.isFileDeleter],
    ['requestDeleteSource', authJwt.isFileDeleter],
    ['upload', authJwt.isFileSender],
    ['publish', authJwt.isFileSender],
    ['unpublish', authJwt.isFileSender],
    ['requestSend', authJwt.isFileSender],
    ['releaseQuarantine', authJwt.isFileSender],
    ['getSettings', authJwt.isAdmin],
    ['saveSettings', authJwt.isAdmin],
  ])
    app.post(accessPoint + 'auth/files/' + route, [guard], filesController[route])
  // alarm list (alarmsData), realtime or historical; any signed-in user
  app.post(
    accessPoint + 'auth/listAlarms',
    [authJwt.verifyToken],
    alarmsController.listAlarms
  )
  // equipment models (PostgreSQL views compiled from a specification)
  for (const [route, handler] of Object.entries(equipmentModelsController))
    app.post(accessPoint + 'auth/equipmentModels/' + route, [authJwt.isAdmin], handler)
  // IEC61131 soft-PLC projects: a role granting iec61131Deploy has full rights
  // (read, edit, check, save, delete, deploy, roll back); isAdmin alone may all but
  // deploy and roll back
  for (const [route, guard, handler] of [
    ['listProjects', authJwt.isIec61131Reader, iec61131Controller.listProjects],
    ['getProject', authJwt.isIec61131Reader, iec61131Controller.getProject],
    ['listHistory', authJwt.isIec61131Reader, iec61131Controller.listHistory],
    ['getHistoryVersion', authJwt.isIec61131Reader, iec61131Controller.getHistoryVersion],
    ['checkProject', authJwt.isIec61131Editor, iec61131Controller.checkProject],
    ['saveProject', authJwt.isIec61131Editor, iec61131Controller.saveProject],
    ['deleteProject', authJwt.isIec61131Editor, iec61131Controller.deleteProject],
    ['deployProject', authJwt.isIec61131Deployer, iec61131Controller.deployProject],
    ['rollbackProject', authJwt.isIec61131Deployer, iec61131Controller.rollbackProject],
  ])
    app.post(accessPoint + 'auth/iec61131/' + route, [guard], handler)
  // alarm incidents (alarm-analytics)
  for (const [route, guard] of [
    ['listAlarmIncidents', authJwt.isUser],
    ['getAlarmIncident', authJwt.isUser],
    ['ackAlarmList', authJwt.isAlarmAcker],
    ['removeAlarmFromIncident', authJwt.isAlarmAcker],
  ])
    app.post(accessPoint + 'auth/' + route, [guard], incidentsController[route])
  // suppressed points and alarm policies (alarm-analytics)
  for (const [route, guard] of [
    ['listSuppressedPoints', authJwt.isUser],
    ['listBusiestPoints', authJwt.isUser],
    ['listSuppressionLog', authJwt.isUser],
    ['suppressPoint', authJwt.isAlarmSuppressor],
    ['releasePoint', authJwt.isPointReleaser],
    ['listAlarmPolicies', authJwt.isAdmin],
    ['saveAlarmPolicy', authJwt.isAlarmPolicyEditor],
    ['deleteAlarmPolicy', authJwt.isAlarmPolicyEditor],
    ['saveAlarmPolicySettings', authJwt.isAlarmPolicyEditor],
  ])
    app.post(accessPoint + 'auth/' + route, [guard], suppressionController[route])
  // sensor findings (alarm-analytics)
  for (const [route, guard] of [
    ['listSensorFindings', authJwt.isUser],
    ['getSensorTrend', authJwt.isUser],
    ['setSensorFinding', authJwt.isAlarmAcker],
  ])
    app.post(accessPoint + 'auth/' + route, [guard], findingsController[route])
  // security events (secEvents); a role with viewSecEvents
  app.post(
    accessPoint + 'auth/listSecEvents',
    [authJwt.isSecEventsViewer],
    secEventsController.listSecEvents
  )
  // svg displays (SVG editor, MCP display tools): isAdmin or a role with
  // editDisplays (non-admins only the displays of their displayList)
  app.use(
    accessPoint + 'auth/listDisplays',
    [authJwt.isDisplayEditor],
    controller.listDisplays
  )
  app.get(
    accessPoint + 'auth/openDisplay',
    [authJwt.isDisplayEditor],
    controller.openDisplay
  )
  app.post(
    accessPoint + 'auth/saveDisplay',
    [authJwt.isDisplayEditor],
    express.raw({ type: 'multipart/form-data', limit: '100mb' }),
    parseDisplayForm,
    controller.saveDisplay
  )
  app.post(
    accessPoint + 'auth/updateRole',
    [authJwt.isAdmin],
    controller.updateRole
  )
  app.post(
    accessPoint + 'auth/createRole',
    [authJwt.isAdmin],
    controller.createRole
  )
  app.post(
    accessPoint + 'auth/deleteRole',
    [authJwt.isAdmin],
    controller.deleteRole
  )
  app.post(
    accessPoint + 'auth/createUser',
    [authJwt.isAdmin],
    controller.createUser
  )
  app.post(
    accessPoint + 'auth/deleteUser',
    [authJwt.isAdmin],
    controller.deleteUser
  )
  app.post(
    accessPoint + 'auth/updateUser',
    [authJwt.isAdmin],
    controller.updateUser
  )
  app.post(
    accessPoint + 'auth/changePassword',
    controller.changePassword
  )
  app.post(
    accessPoint + 'auth/exportProject',
    [authJwt.isAdmin],
    controller.exportProject
  )
  app.post(
    accessPoint + 'auth/importProject',
    [authJwt.isAdmin],
    controller.importProject
  )
  app.post(
    accessPoint + 'auth/restartProtocols',
    [authJwt.isAdmin],
    controller.restartProtocols
  )
  app.post(
    accessPoint + 'auth/restartProcesses',
    [authJwt.isAdmin],
    controller.restartProcesses
  )
  app.post(
    accessPoint + 'auth/pruneConfiguration',
    [authJwt.isAdmin],
    controller.pruneConfiguration
  )
  app.post(
    accessPoint + 'auth/sanitizeDatabase',
    [authJwt.isAdmin],
    controller.sanitizeDatabase
  )

  // Protocol driver process (service) management
  app.post(
    accessPoint + 'auth/startProtocolDriverInstance',
    [authJwt.isAdmin],
    processController.startProtocolDriverInstance
  )
  app.post(
    accessPoint + 'auth/stopProtocolDriverInstance',
    [authJwt.isAdmin],
    processController.stopProtocolDriverInstance
  )
  app.post(
    accessPoint + 'auth/applyProtocolDriverInstance',
    [authJwt.isAdmin],
    processController.applyProtocolDriverInstance
  )
  app.use(
    accessPoint + 'auth/telegrafCatalog',
    [authJwt.isAdmin],
    telegrafController.catalog
  )
  app.post(
    accessPoint + 'auth/telegrafPlugins',
    [authJwt.isAdmin],
    telegrafController.plugins
  )
  app.post(
    accessPoint + 'auth/validateTelegrafConnection',
    [authJwt.isAdmin],
    telegrafController.validate
  )
  app.post(
    accessPoint + 'auth/previewTelegrafConnection',
    [authJwt.isAdmin],
    telegrafController.preview
  )
  app.post(
    accessPoint + 'auth/getTelegrafPreview',
    [authJwt.isAdmin],
    telegrafController.getPreview
  )
  app.post(
    accessPoint + 'auth/cancelTelegrafPreview',
    [authJwt.isAdmin],
    telegrafController.cancelPreview
  )
  app.post(
    accessPoint + 'auth/restartProtocolDriverInstance',
    [authJwt.isAdmin],
    processController.restartProtocolDriverInstance
  )
  app.use(
    accessPoint + 'auth/listDriverProcessStatus',
    [authJwt.isAdmin],
    processController.listDriverProcessStatus
  )
  app.post(
    accessPoint + 'auth/syncDriverServices',
    [authJwt.isAdmin],
    processController.syncDriverServices
  )
  app.post(
    accessPoint + 'auth/getLdapSettings',
    [authJwt.isAdmin],
    controller.getLdapSettings
  )
  app.post(
    accessPoint + 'auth/testLdapSettings',
    [authJwt.isAdmin],
    controller.testLdapSettings
  )
  app.post(
    accessPoint + 'auth/updateLdapSettings',
    [authJwt.isAdmin],
    controller.updateLdapSettings
  )
  app.use(
    accessPoint + 'auth/getMcpServer',
    [authJwt.isAdmin],
    processController.getMcpServer
  )
  app.post(
    accessPoint + 'auth/updateMcpServer',
    [authJwt.isAdmin],
    processController.updateMcpServer
  )
  app.post(
    accessPoint + 'auth/controlMcpServer',
    [authJwt.isAdmin],
    processController.controlMcpServer
  )
  app.use(
    accessPoint + 'auth/getCimEmsService',
    [authJwt.isAdmin],
    processController.getCimEmsService
  )
  app.post(
    accessPoint + 'auth/controlCimEmsService',
    [authJwt.isAdmin],
    processController.controlCimEmsService
  )
  app.post(
    accessPoint + 'auth/installCimEmsDependencies',
    [authJwt.isAdmin],
    processController.installCimEmsDependencies
  )
  app.use(
    accessPoint + 'auth/getSystemSettings',
    [authJwt.isAdmin],
    processController.getSystemSettings
  )
  app.post(
    accessPoint + 'auth/updateSystemSettings',
    [authJwt.isAdmin],
    processController.updateSystemSettings
  )

  // CIM-EMS: model revisions, bindings, runs and study requests
  // (any signed-in user; engineering actions check the cimEngineering right)
  app.get(
    accessPoint + 'auth/cimEms/listModels',
    [authJwt.isUser],
    cimEmsController.listModels
  )
  app.get(
    accessPoint + 'auth/cimEms/listBindings',
    [authJwt.isUser],
    cimEmsController.listBindings
  )
  app.get(
    accessPoint + 'auth/cimEms/listRuns',
    [authJwt.isUser],
    cimEmsController.listRuns
  )
  app.get(
    accessPoint + 'auth/cimEms/listRequests',
    [authJwt.isUser],
    cimEmsController.listRequests
  )
  app.post(
    accessPoint + 'auth/cimEms/uploadModel',
    [authJwt.isCimEngineer],
    cimEmsController.uploadModel
  )
  app.post(
    accessPoint + 'auth/cimEms/request',
    [authJwt.isUser],
    cimEmsController.createRequest
  )
  app.get(
    accessPoint + 'auth/cimEms/artifact',
    [authJwt.isCimEngineer],
    cimEmsController.downloadArtifact
  )
}
