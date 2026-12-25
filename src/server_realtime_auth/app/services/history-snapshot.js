'use strict'
/*
 * Values the points had at an instant, from the MongoDB historian (the hist
 * time series collection).
 */

// Points with a sample in this time before the instant are read in one query.
const RECENT_MS = 12 * 3600 * 1000
// The others are read one by one (index on tag and time), this many at a time.
const PARALLEL_READS = 16

// Last sample of each tag up to the instant, whatever its age: hist holds
// changes, so a breaker that did not move for a week has a sample a week old.
// Returns a Map from tag to the hist document; tags without samples are absent.
async function lastSamplesAt(histColl, tags, instant) {
  const recent = await histColl
    .aggregate([
      {
        $match: {
          tag: { $in: tags },
          timeTag: { $lte: instant, $gt: new Date(instant.getTime() - RECENT_MS) },
        },
      },
      { $sort: { timeTag: -1 } },
      { $group: { _id: '$tag', doc: { $first: '$$ROOT' } } },
    ])
    .toArray()
  const byTag = new Map(recent.map((r) => [r._id, r.doc]))

  const missing = tags.filter((tag) => !byTag.has(tag))
  const reader = async () => {
    while (missing.length > 0) {
      const tag = missing.pop()
      const [doc] = await histColl
        .find({ tag, timeTag: { $lte: instant } })
        .sort({ timeTag: -1 })
        .limit(1)
        .toArray()
      if (doc) byTag.set(tag, doc)
    }
  }
  await Promise.all(Array.from({ length: Math.min(PARALLEL_READS, missing.length) }, reader))
  return byTag
}

module.exports = { lastSamplesAt }
