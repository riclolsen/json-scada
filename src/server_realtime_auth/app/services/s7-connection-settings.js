'use strict'

// Settings of a protocolConnections body that depend on what is stored.

// A connection that becomes an S7 one starts read-only: every new connection
// carries the model's commandsEnabled: true before its driver is chosen, so
// writing to a PLC has to be enabled in a later save.
function s7CommandDefault(body, storedDriver) {
  if (body?.protocolDriver === 'S7' && storedDriver !== 'S7') {
    body.commandsEnabled = false
  }
  return body
}

module.exports = { s7CommandDefault }
