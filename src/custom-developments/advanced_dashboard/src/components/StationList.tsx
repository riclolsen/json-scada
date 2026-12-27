import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  CheckIcon,
  ChevronDownIcon,
  ChevronRightIcon,
  MagnifyingGlassIcon,
  ReloadIcon,
} from '@radix-ui/react-icons'
import {
  type DataPoint,
  getGroup1List,
  getPointsInfo,
  getRealtimeFilteredData,
} from '../lib/scadaOpcApi'
import { formatClock, formatReading, pointKind, pointPlace, pointTitle } from '../lib/viz'
import { cn } from '../lib/utils'
import { FIELD, ToolButton } from './ui/icon-button'
import { QualityDot } from './ui/status'

/** Points of a station; commands are left out, as they have no reading. */
interface Station {
  points: DataPoint[]
  readAt: Date
}

/** Matches listed at once: a longer list is not read, it is refined. */
const MAX_MATCHES = 200
const PARALLEL_READS = 3

interface StationListProps {
  selected: string[]
  /** Adds the tags, or removes them when all are selected. */
  onToggle: (tags: string[]) => void
  /** Live reads of the selection: preferred to the values of the station read. */
  liveValues: Record<string, DataPoint | undefined>
}

export function StationList({ selected, onToggle, liveValues }: StationListProps) {
  const [names, setNames] = useState<string[] | null>(null)
  const [stations, setStations] = useState<Record<string, Station | undefined>>({})
  const [reading, setReading] = useState<string[]>([])
  const [open, setOpen] = useState<string[]>([])
  const [query, setQuery] = useState('')
  const [searchingAll, setSearchingAll] = useState(false)
  const stop = useRef(false)

  const loadNames = useCallback(async () => {
    setNames(null)
    setNames(await getGroup1List())
  }, [])
  useEffect(() => {
    loadNames()
    return () => {
      stop.current = true
    }
  }, [loadNames])

  const readStation = useCallback(async (name: string) => {
    setReading((previous) => [...previous, name])
    const points = (await getRealtimeFilteredData(name, '', false)).filter(
      (point) => point && point.origin !== 'command'
    )
    setReading((previous) => previous.filter((other) => other !== name))
    // A station of the list always has points: none means a failed read.
    if (points.length > 0)
      setStations((previous) => ({ ...previous, [name]: { points, readAt: new Date() } }))
  }, [])

  const isOpen = (id: string) => open.includes(id)
  const toggleOpen = (id: string) =>
    setOpen((previous) =>
      previous.includes(id) ? previous.filter((other) => other !== id) : [...previous, id]
    )

  const words = useMemo(() => query.toLowerCase().split(/\s+/).filter(Boolean), [query])
  const matches = useMemo(() => {
    if (words.length === 0) return []
    const found: DataPoint[] = []
    for (const station of Object.values(stations))
      for (const point of station?.points ?? []) {
        const text = `${point.name} ${point.description} ${point.group1}`.toLowerCase()
        if (words.every((word) => text.includes(word))) found.push(point)
      }
    return found
  }, [stations, words])

  const unread = (names ?? []).filter((name) => !stations[name])

  /** The server has no text search: read the stations not read yet, a few at a time. */
  const searchAll = async () => {
    stop.current = false
    setSearchingAll(true)
    const queue = [...unread]
    await Promise.all(
      Array.from({ length: PARALLEL_READS }, async () => {
        for (let name = queue.shift(); name && !stop.current; name = queue.shift())
          await readStation(name)
      })
    )
    setSearchingAll(false)
  }

  const row = (point: DataPoint, withPlace = false) => (
    <PointRow
      key={point.name}
      point={liveValues[point.name] ?? point}
      live={Boolean(liveValues[point.name])}
      selected={selected.includes(point.name)}
      withPlace={withPlace}
      onToggle={() => onToggle([point.name])}
    />
  )

  const stationNames =
    words.length === 0 ?
      (names ?? [])
    : (names ?? []).filter((name) => words.every((word) => name.toLowerCase().includes(word)))

  return (
    <div className="flex h-full flex-col bg-surface-1">
      <div className="border-b border-hairline p-3">
        <h2 className="mb-2 text-xs font-semibold text-ink-1">Pick tags</h2>
        <div className="relative">
          <MagnifyingGlassIcon
            className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-ink-3"
            aria-hidden
          />
          <input
            type="search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="Station, tag or description"
            aria-label="Search stations and tags"
            className={`${FIELD} w-full pl-8`}
          />
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto px-2 py-2">
        {names === null ?
          <p className="px-2 py-4 text-xs text-ink-3">Reading stations</p>
        : names.length === 0 ?
          <div className="space-y-2 px-2 py-4 text-xs text-ink-3">
            <p>No stations. The server may not answer, or your session ended.</p>
            <ToolButton onClick={loadNames}>Try again</ToolButton>
          </div>
        : <>
            {words.length > 0 && (
              <section className="mb-3 border-b border-hairline pb-3">
                <p className="px-2 pb-1 text-xs text-ink-3" role="status">
                  {matches.length === 0 ? 'No tags found' : `${matches.length} tags`}
                  {matches.length > MAX_MATCHES && `, first ${MAX_MATCHES} listed`}
                  {unread.length > 0 && ` in ${names.length - unread.length} of ${names.length} stations`}
                </p>
                {(unread.length > 0 || searchingAll) && (
                  <ToolButton
                    className="mx-2 mb-2"
                    onClick={() => {
                      if (searchingAll) stop.current = true
                      else searchAll()
                    }}
                  >
                    {searchingAll ? `Stop (${unread.length} left)` : 'Search all stations'}
                  </ToolButton>
                )}
                <ul>{matches.slice(0, MAX_MATCHES).map((point) => row(point, true))}</ul>
                {matches.length === 0 && !searchingAll && (
                  <ExactTag key={query} tag={query.trim()} selected={selected} onAdd={(tag) => onToggle([tag])} />
                )}
              </section>
            )}

            <ul className="space-y-0.5">
              {stationNames.map((name) => {
                const station = stations[name]
                const expanded = isOpen(name)
                return (
                  <li key={name}>
                    <Branch
                      label={name}
                      expanded={expanded}
                      count={station?.points.length}
                      onClick={() => {
                        toggleOpen(name)
                        if (!expanded && !station && !reading.includes(name)) readStation(name)
                      }}
                    />
                    {expanded && (
                      <div className="ml-3 border-l border-hairline pl-1">
                        {reading.includes(name) && (
                          <p className="px-2 py-1 text-xs text-ink-3">Reading tags</p>
                        )}
                        {!station && !reading.includes(name) && (
                          <button
                            type="button"
                            onClick={() => readStation(name)}
                            className="px-2 py-1 text-xs text-ink-2 underline"
                          >
                            No tags read. Try again
                          </button>
                        )}
                        {station && (
                          <>
                            <button
                              type="button"
                              onClick={() => readStation(name)}
                              title="Values of tags that are not selected are from this time. Read them again."
                              className="flex items-center gap-1.5 px-2 py-1 text-[11px] text-ink-3 hover:text-ink-1"
                            >
                              <ReloadIcon className="h-3 w-3" aria-hidden /> Values at{' '}
                              {formatClock(station.readAt)}
                            </button>
                            {bays(station.points).map(([bay, points], _, all) => {
                              if (all.length === 1) return <ul key={bay}>{points.map((p) => row(p))}</ul>
                              const id = `${name}\n${bay}`
                              return (
                                <div key={bay}>
                                  <Branch
                                    label={bay || 'No bay'}
                                    expanded={isOpen(id)}
                                    count={points.length}
                                    small
                                    onClick={() => toggleOpen(id)}
                                  />
                                  {isOpen(id) && (
                                    <ul className="ml-3 border-l border-hairline pl-1">
                                      {points.map((p) => row(p))}
                                    </ul>
                                  )}
                                </div>
                              )
                            })}
                          </>
                        )}
                      </div>
                    )}
                  </li>
                )
              })}
            </ul>
          </>
        }
      </div>
    </div>
  )
}

/** Points by bay; inside a bay, measurements before states. */
function bays(points: DataPoint[]): [string, DataPoint[]][] {
  const byBay = new Map<string, DataPoint[]>()
  for (const point of points) {
    const members = byBay.get(point.group2)
    if (members) members.push(point)
    else byBay.set(point.group2, [point])
  }
  const order = { analog: 0, digital: 1, text: 2 }
  for (const members of byBay.values())
    members.sort(
      (a, b) =>
        order[pointKind(a)] - order[pointKind(b)] ||
        pointTitle(a, a.name).localeCompare(pointTitle(b, b.name), undefined, { numeric: true })
    )
  return [...byBay].sort(([a], [b]) => a.localeCompare(b, undefined, { numeric: true }))
}

function Branch({
  label,
  expanded,
  count,
  small,
  onClick,
}: {
  label: string
  expanded: boolean
  count?: number
  small?: boolean
  onClick: () => void
}) {
  const Chevron = expanded ? ChevronDownIcon : ChevronRightIcon
  return (
    <button
      type="button"
      onClick={onClick}
      aria-expanded={expanded}
      className={cn(
        'flex w-full min-w-0 items-center gap-1.5 rounded px-2 py-1 text-left text-ink-2 hover:bg-surface-2 hover:text-ink-1',
        small ? 'text-xs' : 'text-sm'
      )}
    >
      <Chevron className="h-3.5 w-3.5 shrink-0 text-ink-3" />
      <span className="truncate">{label}</span>
      {count !== undefined && (
        <span className="ml-auto shrink-0 pl-2 text-[11px] tabular-nums text-ink-3">{count}</span>
      )}
    </button>
  )
}

function PointRow({
  point,
  live,
  selected,
  withPlace,
  onToggle,
}: {
  point: DataPoint
  live: boolean
  selected: boolean
  withPlace: boolean
  onToggle: () => void
}) {
  return (
    <li>
      <button
        type="button"
        onClick={onToggle}
        aria-pressed={selected}
        title={`${point.name}\n${point.description}`}
        className={cn(
          'flex w-full items-center gap-2 rounded px-2 py-1 text-left text-xs',
          selected ? 'bg-accent1/15 text-ink-1' : 'text-ink-2 hover:bg-surface-2 hover:text-ink-1'
        )}
      >
        <span
          aria-hidden
          className={cn(
            'grid h-3.5 w-3.5 shrink-0 place-items-center rounded-xs border',
            selected ? 'border-accent1 bg-accent1 text-white' : 'border-ink-3/60'
          )}
        >
          {selected && <CheckIcon className="h-3 w-3" />}
        </span>
        <QualityDot quality={point.quality} />
        <span className="min-w-0">
          <span className="block truncate">{pointTitle(point, point.name)}</span>
          {withPlace && (
            <span className="block truncate text-[11px] text-ink-3">{pointPlace(point)}</span>
          )}
        </span>
        <span
          className={cn(
            'ml-auto max-w-28 shrink-0 truncate pl-1 tabular-nums',
            live ? 'text-ink-1' : 'text-ink-3'
          )}
        >
          {formatReading(point)} {pointKind(point) === 'analog' && point.unit}
        </span>
      </button>
    </li>
  )
}

/** Tags without a station are in no list: they are added by their name. */
function ExactTag({
  tag,
  selected,
  onAdd,
}: {
  tag: string
  selected: string[]
  onAdd: (tag: string) => void
}) {
  const [state, setState] = useState<'idle' | 'reading' | 'missing'>('idle')
  if (selected.includes(tag)) return null
  return (
    <div className="px-2 text-xs text-ink-3">
      <button
        type="button"
        disabled={state === 'reading'}
        onClick={async () => {
          setState('reading')
          const [point] = (await getPointsInfo([tag])).filter(Boolean)
          setState(point ? 'idle' : 'missing')
          if (point) onAdd(point.name)
        }}
        className="max-w-full truncate text-left text-ink-2 underline"
      >
        Add the tag named “{tag}”
      </button>
      {state === 'missing' && <p role="status">There is no tag with exactly this name.</p>}
    </div>
  )
}
