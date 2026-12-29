/*
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 * This file is part of the JSON-SCADA distribution (https://github.com/riclolsen/json-scada).
 * Licensed under the GNU General Public License v3. See LICENSE in the repo root.
 */

// Drivers that apply their own configuration follow two counters of their
// instance document, so that an edit made on any server reaches the active
// node without a service restart. Saved above requested is pending; requested
// above the revision in the connection statistics is in progress or failed.

'use strict'

// Counts a saved change. col is the native protocolDriverInstances collection.
// A save is counted before it is written, so that a driver that reads the new
// document sees a revision nobody asked for yet, and after it, so that an Apply
// requested in between leaves the change pending.
async function markSaved(col, filter) {
  await col.updateOne(filter, { $inc: { configSavedRevision: 1 } })
}

// Asks the driver to run what is saved.
async function apply(col, filter) {
  await col.updateOne(filter, [
    { $set: { configRequestedRevision: { $ifNull: ['$configSavedRevision', 0] } } },
  ])
}

function isPending(instance) {
  return (Number(instance?.configSavedRevision) || 0) > (Number(instance?.configRequestedRevision) || 0)
}

module.exports = { markSaved, apply, isPending }
