/*
 * Hands the last source update of a point to the data processors again.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 *
 * The processors react only to a complete replacement of sourceDataUpdate: an
 * update of one of its fields, or a pipeline $mergeObjects (reported by the
 * change stream as a change of the field alone), does not reach them.
 */

'use strict'

const ATTEMPTS = 5

/**
 * Reads the point and writes back its whole sourceDataUpdate with
 * `rangeCheck` set, never over a newer update of the driver.
 * @param {object} coll native realtimeData collection
 * @param {*} id point key
 * @param {string[]} fields point fields `change` needs
 * @param {(doc: object, source: object|null) => object|null} change returns
 *   { set, source, filter } (all optional: other fields to set, changes to the
 *   source update, extra filter), or null to write nothing. `source` is null
 *   when there is no stored update to hand back.
 * @returns {Promise<boolean>} false when the source kept updating the point
 */
async function resendSource(coll, id, fields, change) {
  for (let i = 0; i < ATTEMPTS; i++) {
    // promoteValues: false keeps the BSON number types of the driver
    const [doc] = await coll
      .aggregate(
        [
          { $match: { _id: id } },
          // experimental source queue: the drivers do not keep
          // sourceDataUpdate in the point, the stored one can be old
          {
            $lookup: {
              from: 'sourceDataQueue',
              pipeline: [{ $limit: 1 }, { $project: { _id: 1 } }],
              as: 'queued',
            },
          },
          {
            $project: {
              sourceDataUpdate: 1,
              queued: 1,
              ...Object.fromEntries(fields.map((f) => [f, 1])),
            },
          },
        ],
        { promoteValues: false }
      )
      .toArray()
    if (!doc) return true
    const sdu = doc.sourceDataUpdate
    const source =
      sdu?.timeTag instanceof Date && !doc.queued?.length ? sdu : null
    const plan = change(doc, source)
    if (!plan) return true
    const set = { ...plan.set }
    if (source)
      set.sourceDataUpdate = { ...source, ...plan.source, rangeCheck: Date.now() }
    const res = await coll.updateOne(
      {
        _id: id,
        ...(source ? { 'sourceDataUpdate.timeTag': source.timeTag } : {}),
        ...plan.filter,
      },
      { $set: set }
    )
    if (res.matchedCount > 0) return true
  }
  return false
}

/**
 * After a change of the limits, hysteresis or alarmDisabled of an analog
 * point: has its alarm range evaluated now, not at the next source update.
 */
async function requestRangeCheck(coll, id) {
  // a source updating faster than the attempts is checked by its own updates
  await resendSource(
    coll,
    id,
    ['invalid', 'notTopicalAtSource', 'substituted'],
    (doc, source) => {
      // a substituted point is checked when the substitution ends; a late
      // (historical) sample is not the current value
      if (!source || doc.substituted === true || source.isHistorical) return null
      return {
        // a point invalidated by a link loss or a timeout stays invalid
        source: {
          ...(doc.invalid === true ? { invalidAtSource: true } : {}),
          ...(doc.notTopicalAtSource === true ? { notTopicalAtSource: true } : {}),
        },
        filter: { substituted: { $ne: true }, invalid: doc.invalid ?? null },
      }
    }
  )
}

module.exports = { resendSource, requestRangeCheck }
