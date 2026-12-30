'use strict'

// Settings of a protocolConnections body that depend on what is stored.

// Drivers whose documented default is commands off
const COMMANDS_OFF = ['S7', 'ADS', 'SPARKPLUG-B', 'MQTT']

// Drivers whose documented default is autoCreateTags off, though they can
// create tags
const AUTOTAGS_OFF = ['ADS']

// Drivers whose documented default is chainValidation on
const VALIDATION_ON = ['SPARKPLUG-B', 'MQTT']

// A connection that becomes one of these drivers starts with the driver's
// defaults: every new connection carries the model's commandsEnabled: true,
// autoCreateTags: true and chainValidation: false before its driver is chosen, so
// sending commands or creating tags has to be enabled, or validation turned off,
// in a later save.
function commandDefault(body, storedDriver) {
  const driver = body?.protocolDriver
  if (storedDriver === driver) return body
  if (COMMANDS_OFF.includes(driver)) body.commandsEnabled = false
  if (AUTOTAGS_OFF.includes(driver)) body.autoCreateTags = false
  if (VALIDATION_ON.includes(driver)) body.chainValidation = true
  return body
}

module.exports = { commandDefault, COMMANDS_OFF, AUTOTAGS_OFF }
