/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, version 3.
 *
 * This program is distributed in the hope that it will be useful, but
 * WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
 * General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

'use strict'

const { setInterval } = require('timers')
const { Double } = require('mongodb')
const Log = require('./simple-logger')
const AppDefs = require('./app-defs')

let ProcessActive = false // redundancy state
let redundancyIntervalHandle = null // timer handle

// start processing redundancy
function Start(interval, clientMongo, db, configObj, MongoStatus) {
  ProcessRedundancy(clientMongo, db, configObj, MongoStatus)
  clearInterval(redundancyIntervalHandle)
  redundancyIntervalHandle = setInterval(function () {
    if (!MongoStatus.HintMongoIsConnected) {
      ProcessActive = false
      return
    }
    ProcessRedundancy(clientMongo, db, configObj, MongoStatus)
  }, interval)
}

// process JSON-SCADA redundancy state for this driver module
//
// Ownership changes only through conditional updates of the instance
// document: the active node refreshes its keep-alive only while it is still
// the named active node, and a standby node takes over only if the document
// still holds the owner and keep-alive it observed as stale. When several
// standby nodes try to take over at once, exactly one update matches.
async function ProcessRedundancy(clientMongo, db, configObj, MongoStatus) {
  if (!clientMongo || !db) return
  if (MongoStatus && !MongoStatus.HintMongoIsConnected) {
    ProcessActive = false
    return
  }

  Log.levelCurrent = configObj.LogLevel

  const countKeepAliveUpdatesLimit = 4

  // poor man's local static variables
  if (typeof ProcessRedundancy.countKeepAliveNotUpdated === 'undefined') {
    ProcessRedundancy.lastActiveNodeKeepAliveTimeTag = null
    ProcessRedundancy.countKeepAliveNotUpdated = 0
  }

  Log.log('Redundancy - Process ' + (ProcessActive ? 'Active' : 'Inactive'))

  try {
    const instances = db.collection(
      configObj.ProtocolDriverInstancesCollectionName
    )
    // look for process instance entry, if not found create a new entry
    const instance = await instances.findOne({
      protocolDriver: AppDefs.NAME,
      protocolDriverInstanceNumber: configObj.Instance,
    })

    if (!instance) {
      // not found, then create naming this node as active; the node becomes
      // active on the next cycle if its entry is the one found then
      Log.log('Redundancy - Instance config not found, creating one...')
      await instances.insertOne({
        protocolDriver: AppDefs.NAME,
        protocolDriverInstanceNumber: new Double(configObj.Instance),
        enabled: true,
        logLevel: new Double(configObj.LogLevel),
        nodeNames: [],
        activeNodeName: configObj.nodeName,
        activeNodeKeepAliveTimeTag: new Date(),
      })
      return
    }

    // check for disabled or node not allowed
    if (instance.enabled === false) {
      Log.log('Redundancy - Instance disabled, exiting...')
      process.exit()
    }
    if (
      Array.isArray(instance.nodeNames) &&
      instance.nodeNames.length > 0 &&
      !instance.nodeNames.includes(configObj.nodeName)
    ) {
      Log.log('Redundancy - Node name not allowed, exiting...')
      process.exit()
    }

    const observedName = instance.activeNodeName ?? null
    const observedKeepAlive = instance.activeNodeKeepAliveTimeTag ?? null
    const instKeepAliveTimeTag =
      observedKeepAlive instanceof Date ? observedKeepAlive.toISOString() : null

    let takeover = false
    if (observedName === configObj.nodeName) {
      if (!ProcessActive) Log.log('Redundancy - Node activated!')
      ProcessRedundancy.countKeepAliveNotUpdated = 0
      ProcessActive = true
    } else {
      // other node active
      if (ProcessActive) {
        Log.log('Redundancy - Node deactivated!')
        ProcessRedundancy.countKeepAliveNotUpdated = 0
      }
      ProcessActive = false
      if (
        ProcessRedundancy.lastActiveNodeKeepAliveTimeTag === instKeepAliveTimeTag
      ) {
        ProcessRedundancy.countKeepAliveNotUpdated++
        Log.log(
          'Redundancy - Keep-alive from active node not updated. ' +
            ProcessRedundancy.countKeepAliveNotUpdated
        )
      } else {
        ProcessRedundancy.countKeepAliveNotUpdated = 0
        Log.log(
          'Redundancy - Keep-alive updated by active node. Staying inactive.'
        )
      }
      ProcessRedundancy.lastActiveNodeKeepAliveTimeTag = instKeepAliveTimeTag
      if (
        ProcessRedundancy.countKeepAliveNotUpdated > countKeepAliveUpdatesLimit
      ) {
        // cnt exceeded, try to become active
        ProcessRedundancy.countKeepAliveNotUpdated = 0
        takeover = true
      }
    }

    if (ProcessActive || takeover) {
      // refresh the keep-alive (active node) or take over (standby node),
      // only if nobody else changed the ownership in the meantime
      const filter = { _id: instance._id, activeNodeName: observedName }
      if (takeover) filter.activeNodeKeepAliveTimeTag = observedKeepAlive
      const result = await instances.updateOne(filter, {
        $set: {
          activeNodeName: configObj.nodeName,
          activeNodeKeepAliveTimeTag: new Date(),
          softwareVersion: AppDefs.VERSION,
        },
      })
      if (result?.matchedCount === 1) {
        if (takeover) {
          Log.log('Redundancy - Node activated (took over from inactive node)!')
          ProcessActive = true
        }
      } else {
        Log.log(
          takeover
            ? 'Redundancy - Another node took over first. Staying inactive.'
            : 'Redundancy - Node deactivated (another node took over)!'
        )
        ProcessActive = false
      }
    }
  } catch (err) {
    Log.log('Redundancy - Error: ' + err)
  }
}

function ProcessStateIsActive() {
  return ProcessActive
}

module.exports = {
  ProcessRedundancy: ProcessRedundancy,
  Start: Start,
  ProcessStateIsActive: ProcessStateIsActive,
}
