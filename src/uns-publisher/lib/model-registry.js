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

// Builds what the publisher needs from the specifications of the deployed
// models: assets with their topics, tags and published attributes.

const { CATEGORIES, RESERVED_ATTRIBUTES, assetTopic } = require('./topics')

const MODEL_FORMAT = 'json-scada-data-model/1'
const DEFAULT_MAX_AGE = 300 // s, as in the realtime views

// Names used by an expression: identifiers that are not function calls.
function expressionNames(text) {
  const names = new Set()
  const re =
    /(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?|([A-Za-z_][A-Za-z0-9_]*)(\s*\()?/g
  for (const m of text.matchAll(re)) if (m[1] && !m[2]) names.add(m[1])
  return names
}

function buildAttributes(spec) {
  const byName = new Map()
  for (const a of spec.attributes) {
    const derived = a.expression !== undefined
    const deps = new Set()
    if (derived) {
      // derived attributes may use earlier derived ones: keep the bound inputs
      for (const name of expressionNames(a.expression)) {
        const input = byName.get(name)
        if (input) for (const dep of input.deps) deps.add(dep)
      }
    } else deps.add(a.name)
    byName.set(a.name, {
      name: a.name,
      unit: a.unit,
      description: a.description,
      derived,
      deps: [...deps],
      category:
        CATEGORIES.includes(a.category) ? a.category
        : a.state === true ? 'state'
        : 'telemetry',
      deadband: a.deadband > 0 ? a.deadband : 0,
      publish: a.publish !== false && !RESERVED_ATTRIBUTES.has(a.name),
      maxAgeMs: (a.maxAgeSeconds ?? spec.maxAgeSeconds ?? DEFAULT_MAX_AGE) * 1000,
      scale: a.scale ?? 1,
      offset: a.offset ?? 0,
    })
  }
  return byName
}

// One model from the row of its "_model" view. Throws on a specification this
// version cannot read, so the caller never mistakes it for a model removed.
function buildModel({ schema, hash, spec }) {
  if (spec?.format !== undefined && spec.format !== MODEL_FORMAT)
    throw new Error(`unknown model format "${spec.format}"`)
  if (!Array.isArray(spec?.attributes) || !Array.isArray(spec?.instances))
    throw new Error('the specification has no attributes or instances')
  const model = {
    key: schema + '.' + spec.name,
    schema,
    name: spec.name,
    version: spec.version,
    hash,
    enabled: spec.uns?.enabled === true,
    columns: [], // published attributes, read from the realtime view
    assets: [],
    skipped: [], // { asset, reason }
  }
  if (!model.enabled) return model

  const attributes = buildAttributes(spec)
  const published = [...attributes.values()].filter((a) => a.publish)
  model.columns = published.map((a) => a.name)

  for (const inst of spec.instances) {
    const id = model.key + ':' + inst.assetId
    const { topic, problem } = assetTopic(inst)
    if (problem) {
      model.skipped.push({ asset: id, reason: problem })
      continue
    }
    // attributes without a tag, or computed from one, have no value to publish
    const attrs = published.filter((a) => a.deps.every((d) => inst.bindings?.[d]))
    if (attrs.length === 0) {
      model.skipped.push({ asset: id, reason: 'no published attribute is bound' })
      continue
    }
    const inputs = [...new Set(attrs.flatMap((a) => a.deps))].map((name) => ({
      attr: attributes.get(name),
      tag: inst.bindings[name],
    }))
    model.assets.push({
      id,
      model,
      assetId: inst.assetId,
      topic,
      parent: inst.parent,
      description: inst.description,
      properties: inst.properties ?? {},
      bindings: inst.bindings,
      attrs,
      inputs,
      tags: [...new Set(inputs.map((i) => i.tag))],
      categories: CATEGORIES.filter((c) => attrs.some((a) => a.category === c)),
    })
  }
  return model
}

// All models together: unique topics and the assets that use each tag.
function buildIndex(models) {
  const topics = new Map()
  const skipped = models.flatMap((m) => m.skipped)
  const byTopic = new Map()
  for (const m of models)
    for (const a of m.assets) {
      if (!byTopic.has(a.topic)) byTopic.set(a.topic, [])
      byTopic.get(a.topic).push(a)
    }
  const tags = new Map()
  for (const [topic, assets] of byTopic) {
    if (assets.length > 1) {
      const ids = assets.map((a) => a.id).join(', ')
      for (const a of assets)
        skipped.push({
          asset: a.id,
          reason: `topic "${topic}" is used by more than one asset (${ids})`,
        })
      continue
    }
    const [asset] = assets
    topics.set(topic, asset)
    for (const tag of asset.tags) {
      if (!tags.has(tag)) tags.set(tag, [])
      tags.get(tag).push(asset)
    }
  }
  return { topics, tags, skipped }
}

// The "topics" list of the connection selects models by name or schema.name.
const modelSelected = (list, schema, name) =>
  !list?.length || list.includes(name) || list.includes(schema + '.' + name)

module.exports = {
  MODEL_FORMAT,
  expressionNames,
  buildModel,
  buildIndex,
  modelSelected,
}
