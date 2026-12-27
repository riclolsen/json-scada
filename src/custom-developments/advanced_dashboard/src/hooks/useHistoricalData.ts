import { useCallback, useEffect, useRef, useState } from 'react'
import { getHistoricalData } from '../lib/scadaOpcApi'
import { mergeSamples, trimBefore, type Sample } from '../lib/series'
import { isGood } from '../lib/viz'

export interface TimeRange {
  id: string
  label: string
  minutes: number
}

export const TIME_RANGES: TimeRange[] = [
  { id: '15m', label: '15 min', minutes: 15 },
  { id: '1h', label: '1 h', minutes: 60 },
  { id: '6h', label: '6 h', minutes: 360 },
  { id: '24h', label: '24 h', minutes: 1440 },
  { id: '7d', label: '7 d', minutes: 10080 },
]

/** A window that ends now, or one between two instants (epoch ms). */
export type HistoryWindow = { minutes: number } | { from: number; to: number }

export interface Series {
  samples: Sample[]
  /** There were more samples than the reads allowed: the end is missing. */
  truncated: boolean
}

export interface HistoryFeed {
  /** By tag. A tag is absent until its first read ends. */
  series: Record<string, Series | undefined>
  loading: boolean
  refresh: () => void
}

/** Rows that the server returns at most for one read of a tag. */
const PAGE_ROWS = 10_000
const MAX_PAGES = 5
const PARALLEL_READS = 4
const REFRESH_MS = 60_000
/** Samples reach the historian with some delay: read the last ones again. */
const OVERLAP_MS = 2 * 60_000

async function readSamples(tag: string, from: number, to: number): Promise<Sample[]> {
  const rows = await getHistoricalData(tag, new Date(from), new Date(to))
  return rows
    .filter((row) => row && Number.isFinite(row.value))
    .map((row) => ({
      t: row.serverTimestamp.getTime(),
      v: row.value,
      good: isGood(row.quality),
    }))
    .sort((a, b) => a.t - b.t)
}

/** All the samples of a window; long ones take more than one read. */
async function readWindow(tag: string, from: number, to: number): Promise<Series> {
  let samples: Sample[] = []
  let begin = from
  for (let page = 0; page < MAX_PAGES; page++) {
    const rows = await readSamples(tag, begin, to)
    samples = mergeSamples(samples, rows)
    if (rows.length < PAGE_ROWS) return { samples, truncated: false }
    const last = rows[rows.length - 1].t
    // A page of one instant cannot advance by its last time.
    begin = last > begin ? last : last + 1
  }
  return { samples, truncated: true }
}

/**
 * History of some tags. The historian keeps changes only, so the value in
 * effect at the start of the window is read too: a steady tag still has a line.
 * Windows that end now are completed every minute with the new samples only.
 */
export function useHistoricalData(
  names: string[],
  window_: HistoryWindow
): HistoryFeed {
  const [series, setSeries] = useState<HistoryFeed['series']>({})
  const [loading, setLoading] = useState(false)
  const [nonce, setNonce] = useState(0)
  const refresh = useCallback(() => setNonce((n) => n + 1), [])

  const key = JSON.stringify(names)
  const windowKey = JSON.stringify(window_)
  // Series read for the current window, and until when.
  const cache = useRef({
    id: '',
    byTag: new Map<string, Series & { readTo: number }>(),
  })

  useEffect(() => {
    const tags: string[] = JSON.parse(key)
    const span: HistoryWindow = JSON.parse(windowKey)
    const rolling = 'minutes' in span
    const cacheId = `${windowKey} ${nonce}`
    if (cache.current.id !== cacheId) {
      cache.current = { id: cacheId, byTag: new Map() }
      setSeries({})
    }
    const { byTag } = cache.current
    for (const tag of byTag.keys()) if (!tags.includes(tag)) byTag.delete(tag)

    let cancelled = false
    let timer: number | undefined

    const readTag = async (tag: string) => {
      const to = rolling ? Date.now() : span.to
      const from = rolling ? to - span.minutes * 60_000 : span.from
      const known = byTag.get(tag)
      if (known && !rolling) return
      let next: Series
      if (known && known.samples.length > 0) {
        // Truncated: go on from the last sample, so the series gets complete.
        const last = known.samples[known.samples.length - 1].t
        const begin = known.truncated ? last : known.readTo - OVERLAP_MS
        const added = await readWindow(tag, Math.max(from, begin), to)
        next = {
          samples: trimBefore(mergeSamples(known.samples, added.samples), from),
          truncated: added.truncated,
        }
      } else {
        const [before, inside] = await Promise.all([
          // The same instant twice: the last sample up to it, whatever its age.
          readSamples(tag, from, from),
          readWindow(tag, from, to),
        ])
        next = { ...inside, samples: mergeSamples(before, inside.samples) }
      }
      if (cancelled) return
      byTag.set(tag, { ...next, readTo: to })
      setSeries((previous) => ({ ...previous, [tag]: next }))
    }

    const readAll = async () => {
      if (rolling && document.hidden && byTag.size > 0) {
        timer = window.setTimeout(readAll, REFRESH_MS)
        return
      }
      const queue = [...tags]
      setLoading(true)
      await Promise.all(
        Array.from({ length: PARALLEL_READS }, async () => {
          for (let tag = queue.shift(); tag && !cancelled; tag = queue.shift())
            await readTag(tag)
        })
      )
      if (cancelled) return
      setLoading(false)
      if (rolling) timer = window.setTimeout(readAll, REFRESH_MS)
    }

    readAll()
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [key, windowKey, nonce])

  return { series, loading, refresh }
}
