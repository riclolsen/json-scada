'use strict'

// Settings of a protocolConnections body that depend on what is stored.

// Drivers whose documented default is commands off
const COMMANDS_OFF = ['S7', 'ADS', 'SPARKPLUG-B', 'MQTT']

// Drivers whose documented default is autoCreateTags off, though they can
// create tags
const AUTOTAGS_OFF = ['ADS']

// Drivers whose documented default is chainValidation on
const VALIDATION_ON = [
  'SPARKPLUG-B',
  'MQTT',
  'MODBUS',
  'SUNSPEC',
  'MODBUS_SERVER',
]

// Drivers whose autoAcceptUntrustedCertificates overrides chainValidation: on,
// as in the model, it would make that setting do nothing
const AUTO_ACCEPT_OFF = ['ICCP']

// The drivers commandDefault changes a body of
const hasDriverDefaults = (driver) =>
  [COMMANDS_OFF, AUTOTAGS_OFF, VALIDATION_ON, AUTO_ACCEPT_OFF].some((l) =>
    l.includes(driver)
  )

// A connection that becomes one of these drivers starts with the driver's
// defaults: every new connection carries the model's commandsEnabled: true,
// autoCreateTags: true, chainValidation: false and
// autoAcceptUntrustedCertificates: true before its driver is chosen, so another
// value than the driver's default takes a later save.
function commandDefault(body, storedDriver) {
  const driver = body?.protocolDriver
  if (storedDriver === driver) return body
  if (COMMANDS_OFF.includes(driver)) body.commandsEnabled = false
  if (AUTOTAGS_OFF.includes(driver)) body.autoCreateTags = false
  if (VALIDATION_ON.includes(driver)) body.chainValidation = true
  if (AUTO_ACCEPT_OFF.includes(driver))
    body.autoAcceptUntrustedCertificates = false
  return body
}

module.exports = {
  commandDefault,
  hasDriverDefaults,
  COMMANDS_OFF,
  AUTOTAGS_OFF,
  VALIDATION_ON,
  AUTO_ACCEPT_OFF,
}
