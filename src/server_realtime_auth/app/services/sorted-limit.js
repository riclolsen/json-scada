/*
 * Limited queries sorted on several fields, run as a sort on the first field
 * only so MongoDB can walk a single-field index and stop at the limit instead
 * of fetching and sorting every match in memory.
 * {json:scada} - Copyright (c) 2020-2026 - Ricardo L. Olsen
 *
 * findSortedLimited returns the same rows, in the same order, as
 * find(filter).sort(sort).limit(limit): it also reads the documents tied with
 * the last one on the first field and orders the result in JavaScript with
 * MongoDB's comparison rules. Documents equal on every sort field keep an
 * unspecified order, as they do in MongoDB.
 */

'use strict'

// MongoDB's order of the BSON types the sorted fields can hold
// (null and missing first, then numbers, strings, booleans, dates).
function typeRank(v) {
  if (v === null || v === undefined) return 0
  if (typeof v === 'number' || typeof v === 'bigint') return 1
  if (v && typeof v === 'object' && v._bsontype === 'Long') return 1
  if (v && typeof v === 'object' && v._bsontype === 'Double') return 1
  if (v && typeof v === 'object' && v._bsontype === 'Int32') return 1
  if (typeof v === 'string') return 2
  if (typeof v === 'boolean') return 8
  if (v instanceof Date) return 9
  return 5
}

function numberOf(v) {
  return typeof v === 'object' && typeof v.valueOf === 'function'
    ? Number(v.valueOf())
    : Number(v)
}

// MongoDB's ascending comparison of two field values (strings compared
// by their UTF-8 bytes, the default binary collation).
function compareBson(a, b) {
  const ra = typeRank(a)
  const rb = typeRank(b)
  if (ra !== rb) return ra - rb
  switch (ra) {
    case 0:
      return 0
    case 1: {
      const na = numberOf(a)
      const nb = numberOf(b)
      return na < nb ? -1 : na > nb ? 1 : 0
    }
    case 2:
      return Buffer.compare(Buffer.from(a, 'utf8'), Buffer.from(b, 'utf8'))
    case 8:
      return a === b ? 0 : a ? 1 : -1
    case 9: {
      const ta = a.getTime()
      const tb = b.getTime()
      return ta < tb ? -1 : ta > tb ? 1 : 0
    }
    default:
      return 0
  }
}

// a comparator of documents for a MongoDB sort specification
function sortComparator(sort) {
  const keys = Object.entries(sort)
  return (x, y) => {
    for (const [field, dir] of keys) {
      const c = compareBson(x[field], y[field])
      if (c !== 0) return dir < 0 ? -c : c
    }
    return 0
  }
}

// find(filter, options).sort(sort).limit(limit).toArray(), sorting on the
// first field of `sort` in MongoDB. `limit` must be positive.
async function findSortedLimited(collection, filter, sort, limit, options = {}) {
  const keys = Object.keys(sort)
  const first = keys[0]
  const docs = await collection
    .find(filter, options)
    .sort({ [first]: sort[first] })
    .limit(limit)
    .toArray()
  if (keys.length > 1 && docs.length >= limit) {
    // the documents tied with the last one read may belong before it
    const seen = new Set(docs.map((d) => String(d._id)))
    const boundary = docs[docs.length - 1][first] ?? null
    const tied = await collection
      .find({ $and: [filter, { [first]: boundary }] }, options)
      .toArray()
    for (const d of tied) if (!seen.has(String(d._id))) docs.push(d)
  }
  if (keys.length > 1) docs.sort(sortComparator(sort))
  return docs.length > limit ? docs.slice(0, limit) : docs
}

module.exports = { compareBson, sortComparator, findSortedLimited }
