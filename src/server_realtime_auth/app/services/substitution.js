/*
 * Substitution of point values by the operator.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 *
 * Shared by the /Invoke/ realtime API and GraphQL.
 *  - A manual point just takes the entered value.
 *  - A supervised or calculated point keeps the operator's value while its
 *    `substituted` flag is true: the data processors ignore its source
 *    updates, which stay in sourceDataUpdate. Ending the substitution hands
 *    the last sourceDataUpdate to the data processor again, which restores
 *    the source value with its quality, limits and alarms.
 */

'use strict'

const { Double } = require('mongodb')
const { resendSource } = require('./source-resend')

const SUBSTITUTABLE_ORIGINS = ['supervised', 'calculated']
const SUBSTITUTABLE_TYPES = ['digital', 'analog']
// a data processor write already in flight can land just after the
// substitution: the substituted value is checked again after this time
const RECHECK_MS = 1500

// point fields planSubstitution needs
const SUBSTITUTION_FIELDS = [
  '_id', 'tag', 'type', 'origin', 'value', 'substituted', 'unit',
  'stateTextTrue', 'stateTextFalse', 'eventTextTrue', 'eventTextFalse',
]

// the same text the data processor writes for a good value
function valueText(point, value) {
  const unit = point.unit || ''
  if (point.type === 'digital')
    return (
      ((value ? point.stateTextTrue : point.stateTextFalse) || '') +
      (unit !== '' ? ' ' + unit : '')
    )
  return parseFloat(value.toFixed(4)) + ' ' + unit
}

/**
 * What a property write asks for.
 * @param {object} point stored point (SUBSTITUTION_FIELDS)
 * @param {boolean|undefined} substituted requested flag
 * @param {number|undefined} newValue requested value, already a finite number
 * @returns {{action: string, rights?: string[], set?: object, eventText?: string, reason?: string}}
 *   action: none | manual | substitute | release | refused.
 *   rights: the user needs any one of them.
 */
function planSubstitution(point, substituted, newValue) {
  const none = { action: 'none' }
  const hasValue = newValue !== undefined
  const current = point.value?.valueOf()
  const eventTextOf = (v) =>
    (point.type === 'digital'
      ? v ? point.eventTextTrue : point.eventTextFalse
      : v.toFixed(2) + ' ' + (point.unit || '')) || ''

  if (point.origin === 'manual') {
    if (substituted === undefined || !hasValue || current === newValue) return none
    return {
      action: 'manual',
      rights: ['enterManuals', 'substituteValues'],
      set: { value: new Double(newValue) },
      eventText: eventTextOf(newValue),
    }
  }

  if (substituted === false) {
    if (point.substituted !== true) return none
    return { action: 'release', rights: ['substituteValues'], eventText: '✋🗑️' }
  }
  if (substituted !== true || !hasValue) return none

  if (
    !SUBSTITUTABLE_ORIGINS.includes(point.origin) ||
    !SUBSTITUTABLE_TYPES.includes(point.type)
  )
    return {
      action: 'refused',
      reason: 'Only digital and analog points of origin supervised, calculated or manual can be substituted!',
    }

  const value = point.type === 'digital' ? (newValue !== 0 ? 1 : 0) : newValue
  if (point.substituted === true && current === value) return none
  return {
    action: 'substitute',
    rights: ['substituteValues'],
    set: {
      substituted: true,
      value: new Double(value),
      valueString: valueText(point, value),
      invalid: false,
      transient: false,
      overflow: false,
      frozen: false,
      timeTag: new Date(),
      timeTagAtSource: null,
      timeTagAtSourceOk: null,
    },
    eventText: eventTextOf(value) + ' ✋',
  }
}

// Before the first substitution of a point: keep in sourceDataUpdate what the
// point document alone knows, for the restore. A point invalidated by a link
// loss or a timeout must come back invalid, and a source time already
// processed must not create its event again.
async function keepSourceState(coll, id) {
  const sdu = '$sourceDataUpdate'
  await coll.updateOne(
    {
      _id: id,
      substituted: { $ne: true },
      sourceDataUpdate: { $type: 'object' },
    },
    [
      {
        $set: {
          sourceDataUpdate: {
            $mergeObjects: [
              sdu,
              {
                $cond: [
                  { $eq: ['$invalid', true] },
                  { invalidAtSource: true },
                  {},
                ],
              },
              {
                $cond: [
                  { $eq: ['$notTopicalAtSource', true] },
                  { notTopicalAtSource: true },
                  {},
                ],
              },
              {
                $cond: [
                  { $eq: [sdu + '.timeTagAtSource', '$timeTagAtSource'] },
                  { timeTagAtSource: null },
                  {},
                ],
              },
            ],
          },
        },
      },
    ]
  )
}

const lastPlan = new Map() // point key -> latest plan, for the recheck

function recheckLater(coll, id, set, onError) {
  lastPlan.set(id, set)
  setTimeout(() => {
    if (lastPlan.get(id) !== set) return // changed or released meanwhile
    lastPlan.delete(id)
    coll
      .updateOne(
        { _id: id, substituted: true, timeTag: { $ne: set.timeTag } },
        { $set: set }
      )
      .catch(onError)
  }, RECHECK_MS).unref()
}

// Ends the substitution and hands the last source update back. The point stays
// invalid until the data processors restore it (or until the next source
// update, when there is none to hand back).
async function release(coll, id) {
  const ended = { substituted: false, invalid: true }
  const done = await resendSource(
    coll,
    id,
    ['type', 'isEvent', 'stateTextFalse', 'unit'],
    (doc) => {
      // the data processors never write the OFF state of a protection-like
      // event while it is invalid: the operator's ON would stay
      if (doc.isEvent === true && doc.type === 'digital') {
        ended.value = new Double(0)
        ended.valueString = valueText(doc, 0)
      }
      return { set: ended }
    }
  )
  // a source updating faster than that restores the point by itself
  if (!done) await coll.updateOne({ _id: id }, { $set: ended })
}

// Writes a plan to realtimeData. Rights must have been checked.
async function applySubstitution(coll, id, plan, onError = () => {}) {
  switch (plan.action) {
    case 'manual':
      await coll.updateOne({ _id: id }, { $set: plan.set })
      break
    case 'substitute':
      await keepSourceState(coll, id)
      await coll.updateOne({ _id: id }, { $set: plan.set })
      recheckLater(coll, id, plan.set, onError)
      break
    case 'release':
      lastPlan.delete(id)
      await release(coll, id)
      break
  }
}

// fields for the user action log
function loggedProperties(plan) {
  if (plan.action === 'manual') return plan.set
  if (plan.action === 'substitute')
    return { substituted: true, value: plan.set.value }
  if (plan.action === 'release') return { substituted: false }
  return {}
}

module.exports = {
  SUBSTITUTION_FIELDS,
  planSubstitution,
  applySubstitution,
  loggedProperties,
}
