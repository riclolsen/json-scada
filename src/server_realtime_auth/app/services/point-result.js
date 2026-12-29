'use strict'

const opc = require('../../opc_codes')

// A point id names a point key (_id) only when it is a number or a string of
// digits: '22KV_BRK' is a tag name, not key 22 (parseInt would say 22).
function asPointKey(id) {
  if (typeof id === 'number') return Number.isFinite(id) ? id : null
  if (typeof id === 'string' && /^-?\d+$/.test(id.trim())) return Number(id.trim())
  return null
}

// out-of-range alarm limits of analog points (alarmRange 1..3 / -1..-3)
const LimitFields = [
  'hiLimit', 'hihiLimit', 'hihihiLimit', 'loLimit', 'loloLimit', 'lololoLimit',
]
const limitsOf = (p) => Object.fromEntries(LimitFields.map((f) => [f, p?.[f]]))
// fields of the points returned by a ContentFilter read
const FilteredReadFields = Object.fromEntries(
  ['_id', 'tag', 'type', 'value', 'valueString', 'valueDefault', 'invalid',
    'timeTag', 'timeTagAtSource', 'timeTagAtSourceOk', 'timeTagAlarm',
    'alarmed', 'alarmRange', 'alarmState', 'alarmDisabled', 'frozen', 'isEvent',
    'transit', 'group1', 'group2', 'group3', 'description',
    'ungroupedDescription', 'hiLimit', 'hihiLimit', 'hihihiLimit', 'loLimit',
    'loloLimit', 'lololoLimit', 'hysteresis',
    'stateTextTrue', 'stateTextFalse', 'unit', 'annotation', 'notes',
    'commandOfSupervised', 'supervisedOfCommand', 'origin', 'priority',
    'substituted', 'commandBlocked'].map(
    (f) => [f, 1]
  )
)

// Same point representation for /Invoke/ reads and display subscriptions.
function pointResult(pointInfo, info, includeJson) {
  const Result = {}
  Result.StatusCode = opc.StatusCode.Good
  Result._Properties = {
    _id: pointInfo._id,
    valueString: pointInfo.valueString,
    alarmed: pointInfo.alarmed,
    ...(pointInfo.type === 'analog'
      ? { alarmRange: pointInfo?.alarmRange }
      : {}),
    ...(pointInfo.type === 'analog'
      ? { frozen: pointInfo?.frozen }
      : {}),
    alarmDisabled: pointInfo.alarmDisabled,
    transit: pointInfo.transit,
    annotation: pointInfo.annotation,
    notes: pointInfo.notes,
    origin: pointInfo.origin,
    substituted: pointInfo.substituted === true,
    commandBlocked: pointInfo.commandBlocked === true,
    type: pointInfo.type,
  }
  if (info) {
    Result._Properties = {
      _id: pointInfo._id,
      valueString: pointInfo.valueString,
      valueDefault: pointInfo.valueDefault,
      alarmed: pointInfo.alarmed,
      ...(pointInfo.type === 'analog'
        ? { alarmRange: pointInfo?.alarmRange }
        : {}),
      ...(pointInfo.type === 'analog'
        ? { frozen: pointInfo?.frozen }
        : {}),
      alarmDisabled: pointInfo.alarmDisabled,
      transit: pointInfo.transit,
      group1: pointInfo.group1,
      group2: pointInfo.group2,
      group3: pointInfo.group3,
      description: pointInfo.description,
      ungroupedDescription: pointInfo.ungroupedDescription,
      ...limitsOf(pointInfo),
      hysteresis: pointInfo.hysteresis,
      stateTextTrue: pointInfo.stateTextTrue,
      stateTextFalse: pointInfo.stateTextFalse,
      unit: pointInfo.unit,
      annotation: pointInfo.annotation,
      notes: pointInfo.notes,
      commandOfSupervised: pointInfo.commandOfSupervised,
      supervisedOfCommand: pointInfo.supervisedOfCommand,
      origin: pointInfo.origin,
      substituted: pointInfo.substituted === true,
      commandBlocked: pointInfo.commandBlocked === true,
      beepType: pointInfo?.beepType,
      beepGroup1List: pointInfo?.beepGroup1List,
      type: pointInfo.type,
    }
  }
  if (includeJson)
    Result._Properties.valueJson =
      pointInfo.valueJson ?? null
  if (
    pointInfo.type === 'string' ||
    pointInfo.type === 'json'
  )
    Result.Value = {
      Type: opc.DataType.String,
      Body: pointInfo.valueString,
      Quality: pointInfo.invalid
        ? opc.StatusCode.Bad
        : opc.StatusCode.Good,
    }
  else
    Result.Value = {
      Type:
        pointInfo.type === 'digital'
          ? opc.DataType.Boolean
          : opc.DataType.Double,
      Body:
        pointInfo.type === 'digital'
          ? pointInfo.value !== 0
            ? true
            : false
          : parseFloat(pointInfo.value),
      Quality: pointInfo.invalid
        ? opc.StatusCode.Bad
        : opc.StatusCode.Good,
    }
  Result.NodeId = {
    IdType: 1,
    Id: pointInfo.tag,
    Namespace: opc.NamespaceMongodb,
  }
  Result.SourceTimestamp = pointInfo.timeTag
  return Result
}

// One point of a ContentFilter read. With valueStringInBody the valueString of
// string and json points is sent only once, as Value.Body.
function filteredResult(node, valueStringInBody) {
  let Value
  if (node.type === 'string' || node.type === 'json')
    Value = {
      Type: opc.DataType.String,
      Body: node.valueString,
      Quality: node.invalid
        ? opc.StatusCode.Bad
        : opc.StatusCode.Good,
    }
  else
    Value = {
      Type:
        node.type === 'digital'
          ? opc.DataType.Boolean
          : opc.DataType.Double,
      Body:
        node.type === 'digital'
          ? node.value !== 0
            ? true
            : false
          : node.value,
      Quality: node.invalid
        ? opc.StatusCode.Bad
        : opc.StatusCode.Good,
    }

  const Result = {
    StatusCode: opc.StatusCode.Good,
    NodeId: {
      IdType: 1,
      Id: node.tag,
    },
    Value: Value,
    _Properties: {
      _id: node._id,
      ...(valueStringInBody &&
      (node.type === 'string' || node.type === 'json')
        ? {}
        : { valueString: node.valueString }),
      valueDefault: node.valueDefault,
      alarmed: node.alarmed,
      ...(node.type === 'analog'
        ? { alarmRange: node?.alarmRange }
        : {}),
      ...(node.type === 'analog'
        ? { frozen: node?.frozen }
        : {}),
      alarmDisabled: node.alarmDisabled,
      alarmState: node.alarmState,
      isEvent: node.isEvent,
      transit: node.transit,
      group1: node.group1,
      group2: node.group2,
      group3: node.group3,
      description: node.description,
      ungroupedDescription: node.ungroupedDescription,
      ...limitsOf(node),
      hysteresis: node.hysteresis,
      stateTextTrue: node.stateTextTrue,
      stateTextFalse: node.stateTextFalse,
      unit: node.unit,
      annotation: node.annotation,
      notes: node.notes,
      commandOfSupervised: node.commandOfSupervised,
      supervisedOfCommand: node.supervisedOfCommand,
      origin: node.origin,
      substituted: node.substituted === true,
      commandBlocked: node.commandBlocked === true,
      timeTagAlarm: node.timeTagAlarm,
      priority: node.priority,
      timeTagAtSourceOk:
        'timeTagAtSourceOk' in node
          ? node.timeTagAtSourceOk
          : null,
      type: node.type,
    },
  }
  Result.ServerTimestamp = node.timeTag
  Result.SourceTimestamp =
    'timeTagAtSource' in node && node.timeTagAtSource !== null
      ? node.timeTagAtSource
      : null
  return Result
}

// Points in alarm, or out of their normal state, as the persistentAlarms
// filter of the ContentFilter read (index.js).
function alarmQuery(where) {
  const enabled = { ...where, alarmDisabled: false, invalid: false }
  return { $or: [
    { ...where, alarmed: true, invalid: false },
    { ...enabled, type: 'analog', alarmRange: { $exists: true, $ne: 0 } },
    { ...enabled, type: 'digital', alarmState: 0, value: 0 },
    { ...enabled, type: 'digital', alarmState: 1, value: 1 },
  ] }
}

module.exports = { asPointKey, pointResult, filteredResult, alarmQuery, LimitFields, limitsOf, FilteredReadFields }
