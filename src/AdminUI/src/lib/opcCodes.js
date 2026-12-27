/*
 * OPC-UA Standard Codes (and some extensions) — ES module port of public/opc-codes.js
 * {json:scada} - Copyright 2020-2026 - Ricardo L. Olsen
 *
 * Used by the native Tabular/Alarms viewer to speak the OPC Web-HMI protocol
 * over POST /Invoke/ (the same envelope the legacy tabular.html uses).
 */

export const OpcNamespaceMongodb = 2 // first user namespace
export const OpcNamespacePostgresql = 3 // second user namespace

export const OpcAcknowledge = {
  AckOneEvent: 0x00000001,
  RemoveOneEvent: 0x00000002,
  AckPointEvents: 0x00000004,
  RemovePointEvents: 0x00000008,
  AckAllEvents: 0x00000040,
  RemoveAllEvents: 0x00000080,
  AckOneAlarm: 0x00000100,
  AckAllAlarms: 0x00000400,
  SilenceBeep: 0x00001000,
}

export const OpcStatusCodes = {
  Good: 0,
  GoodNoData: 0x00a50000,
  GoodMoreData: 0x00a60000,
  Uncertain: 0x40000000,
  Bad: 0x80000000,
  BadTimeout: 0x800a0000,
  BadNodeAttributesInvalid: 0x80620000,
  BadNodeIdInvalid: 0x80330000,
  BadNodeIdUnknown: 0x80340000,
  BadRequestHeaderInvalid: 0x802a0000,
  BadRequestNotAllowed: 0x80e40000,
  BadServiceUnsupported: 0x800b0000,
  BadShutdown: 0x800c0000,
  BadServerNotConnected: 0x800d0000,
  BadServerHalted: 0x800e0000,
  BadNothingToDo: 0x800f0000,
  BadUserAccessDenied: 0x801f0000,
  BadIdentityTokenInvalid: 0x80200000,
  BadIdentityTokenRejected: 0x80210000,
  BadUnexpectedError: 0x80010000,
  BadInternalError: 0x80020000,
  BadOutOfMemory: 0x80030000,
  BadResourceUnavailable: 0x80040000,
  BadCommunicationError: 0x80050000,
  BadInvalidArgument: 0x80ab0000,
  BadDisconnect: 0x80ad0000,
  BadConnectionClosed: 0x80ae0000,
  BadInvalidState: 0x80af0000,
  BadNoDataAvailable: 0x80b10000,
  BadWaitingForResponse: 0x80b20000,
}

export const TimestampsToReturn = {
  Source: 0,
  Server: 1,
  Both: 2,
  Neither: 3,
  Invalid: 4,
}

export const OpcValueTypes = {
  Null: 0,
  Boolean: 1,
  SByte: 2,
  Byte: 3,
  Int16: 4,
  UInt16: 5,
  Int32: 6,
  UInt32: 7,
  Int64: 8,
  UInt64: 9,
  Float: 10,
  Double: 11,
  String: 12,
  DateTime: 13,
  Guid: 14,
  ByteString: 15,
  XmlElement: 16,
  NodeId: 17,
  ExpandedNodeId: 18,
  StatusCode: 19,
  QualifiedName: 20,
  LocalizedText: 21,
  ExtensionObject: 22,
  DataValue: 23,
  Variant: 24,
  DiagnosticInfo: 25,
  Number: 26,
  Integer: 27,
  UInteger: 28,
  Enumeration: 29,
}

export const OpcKeyType = {
  Numeric: 0,
  String: 1,
}

export const OpcServiceCode = {
  ServiceFault: 395,
  RequestHeader: 389,
  ResponseHeader: 392,
  ReadValueId: 626,
  ReadRequest: 629,
  ReadResponse: 632,
  ReadRawModifiedDetails: 647,
  HistoryReadRequest: 662,
  HistoryReadResponse: 665,
  WriteValue: 668,
  WriteRequest: 671,
  WriteResponse: 674,
  DataChangeNotification: 809,
  StatusChangeNotification: 818,
  Extended_RequestUniqueAttributeValues: 100000001,
  Extended_ResponseUniqueAttributeValues: 100000002,
}

export const OpcOperand = {
  Attribute: 598,
  Literal: 595,
  Element: 592,
  SimpleAttributeOperand: 601,
}

export const OpcAttributeId = {
  NodeID: 1,
  NodeClass: 2,
  BrowseName: 3,
  DisplayName: 4,
  Description: 5,
  WriteMask: 6,
  UserWriteMask: 7,
  IsAbstract: 8,
  Symmetric: 9,
  InverseName: 10,
  ContainsNoLoops: 11,
  EventNotifier: 12,
  Value: 13,
  DataType: 14,
  ValueRank: 15,
  ArrayDimensions: 16,
  AccessLevel: 17,
  UserAccessLevel: 18,
  MinimumSamplingInterval: 19,
  Historizing: 20,
  Executable: 21,
  UserExecutable: 22,
  ExtendedGroup1: 100000001,
  ExtendedGroup2: 100000002,
  ExtendedGroup3: 100000003,
  ExtendedAlarmEventsAck: 100000004,
  ExtendedBlockingAnnotation: 100000005,
  ExtendedDocumentalAnnotation: 100000006,
}

export const OpcFilterOperator = {
  Equals: 0,
  IsNull: 1,
  GreaterThan: 2,
  LessThan: 3,
  GreaterThanOrEqual: 4,
  LessThanOrEqual: 5,
  Like: 6,
  Not: 7,
  Between: 8,
  InList: 9,
  And: 10,
  Or: 11,
  Cast: 12,
  InView: 13,
  OfType: 14,
  RelatedTo: 15,
  BitwiseAnd: 16,
  BitwiseOr: 17,
}

// Pseudo-point keys used by the alarms viewer for beep/update status
export const BEEP_POINTKEY = -1
export const CNTUPDATES_POINTKEY = -2

// Point quality flag bitmask (built by the viewer from the realtimeData properties)
export const Flags = {
  ANALOG: 0x20,
  SUBSTITUTED: 0x10,
  FAILED: 0x80,
  ALARMED: 0x100,
  ANNOTATION: 0x200,
  ALARM_DISABLED: 0x400,
  ABNORMAL: 0x800,
  MANUAL: 0x0c,
  FROZEN: 0x1000,
  INTERLOCKED: 0x2000,
}
