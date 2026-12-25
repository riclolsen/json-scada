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

// Topic rules of the Unified Namespace. The rules of paths and names are shared
// with src/mcp-json-scada-db/src/jsonscada/data-model.ts: change both together.

const CATEGORIES = ['telemetry', 'state', 'kpis']
const SEGMENT = /^[a-z0-9][a-z0-9_-]{0,63}$/
const RESERVED = new Set([
  'telemetry',
  'state',
  'kpis',
  'alarms',
  'events',
  'meta',
  'status',
  'info',
  'command',
  'setpoint',
])
const MAX_LEVELS = 8
// Members of a message besides the attributes.
const RESERVED_ATTRIBUTES = new Set(['timestamp', 'historical'])

const normalize = (text) =>
  text
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9_-]+/g, '_')
    .replace(/^[_-]+/, '')
    .slice(0, 64)

// Default last topic segment of an asset.
const unsNameOf = (inst) => inst.unsName ?? normalize(inst.assetId)

function segmentProblem(segment) {
  if (!SEGMENT.test(segment))
    return `segment "${segment}" must have lowercase letters, digits, "_" or "-", start with a letter or digit and have at most 64 characters`
  return RESERVED.has(segment)
    ? `segment "${segment}" is a reserved topic name`
    : ''
}

function unsPathProblem(path) {
  const segments = path.split('/')
  if (segments.length > MAX_LEVELS)
    return `must have at most ${MAX_LEVELS} levels`
  return segments.map(segmentProblem).find((p) => p) ?? ''
}

// Topic of an asset below the enterprise, or the reason why it has none.
function assetTopic(inst) {
  if (typeof inst.unsPath !== 'string')
    return { problem: 'no Unified Namespace path (unsPath)' }
  const problem = unsPathProblem(inst.unsPath)
  if (problem) return { problem: 'unsPath: ' + problem }
  const name = unsNameOf(inst)
  const nameProblem = segmentProblem(name)
  if (nameProblem) return { problem: 'unsName: ' + nameProblem }
  return { topic: inst.unsPath + '/' + name }
}

// Enterprise root (publishTopicRoot): one or more levels, any case.
function enterpriseProblem(root) {
  if (typeof root !== 'string' || root === '')
    return 'the publish topic root (enterprise) is missing'
  if (/[+#\0]/.test(root) || root.startsWith('$'))
    return 'the publish topic root cannot have "+" or "#", nor start with "$"'
  if (root.split('/').some((s) => s.trim() === ''))
    return 'the publish topic root has an empty level'
  return ''
}

const publisherTopic = (enterprise, id) => `${enterprise}/_publishers/${id}`

// Subscriptions that match the "meta" topic of any possible asset.
function metaFilters(enterprise) {
  const filters = []
  for (let levels = 2; levels <= MAX_LEVELS + 1; levels++)
    filters.push(`${enterprise}/${Array(levels).fill('+').join('/')}/meta`)
  return filters
}

module.exports = {
  CATEGORIES,
  RESERVED_ATTRIBUTES,
  normalize,
  unsNameOf,
  unsPathProblem,
  assetTopic,
  enterpriseProblem,
  publisherTopic,
  metaFilters,
}
