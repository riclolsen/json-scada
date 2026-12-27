import { useCallback, useEffect, useMemo, useState } from 'react'
import { PlusIcon, ReloadIcon } from '@radix-ui/react-icons'
import { type DataPoint, getGroup1List, getRealtimeFilteredData } from '../lib/scadaOpcApi'
import {
  formatAge,
  formatClock,
  formatReading,
  pointKind,
  pointPlace,
  pointTitle,
} from '../lib/viz'
import { EmptyState } from './ui/empty-state'
import { FIELD, ToolButton } from './ui/icon-button'
import { Panel, PanelHeader } from './ui/panel'
import { AlarmPill } from './ui/status'

/** The query covers every station: read it less often than the values. */
const REFRESH_MS = 30_000
const MAX_ROWS = 200

interface AlarmsViewProps {
  selected: string[]
  paused: boolean
  onAdd: (tag: string) => void
  onOpen: (tag: string) => void
}

/** Points of the whole system that are in alarm or not in their normal state. */
export function AlarmsView({ selected, paused, onAdd, onOpen }: AlarmsViewProps) {
  const [points, setPoints] = useState<DataPoint[]>([])
  const [stations, setStations] = useState<string[]>([])
  const [station, setStation] = useState('')
  const [query, setQuery] = useState('')
  const [readAt, setReadAt] = useState<Date | null>(null)
  const [failed, setFailed] = useState(false)
  const [nonce, setNonce] = useState(0)
  const refresh = useCallback(() => setNonce((n) => n + 1), [])

  useEffect(() => {
    let cancelled = false
    let timer: number | undefined
    const read = async () => {
      if (!document.hidden) {
        const results = (await getRealtimeFilteredData(station, '', true)).filter(Boolean)
        // No points: no alarms, or a failed read? The station list tells.
        const names = await getGroup1List()
        if (cancelled) return
        const ok = results.length > 0 || names.length > 0
        setFailed(!ok)
        if (ok) {
          if (names.length > 0) setStations(names)
          setPoints(results.filter((point) => point.origin !== 'command'))
          setReadAt(new Date())
        }
      }
      if (!paused) timer = window.setTimeout(read, REFRESH_MS)
    }
    read()
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [station, paused, nonce])

  const matches = useMemo(() => {
    const words = query.toLowerCase().split(/\s+/).filter(Boolean)
    return points
      .filter((point) => {
        const text = `${point.name} ${point.description}`.toLowerCase()
        return words.every((word) => text.includes(word))
      })
      .sort(
        (a, b) =>
          Number(b.alarmed ?? false) - Number(a.alarmed ?? false) ||
          (b.timeTagAlarm?.getTime() ?? 0) - (a.timeTagAlarm?.getTime() ?? 0)
      )
  }, [points, query])

  const now = readAt?.getTime() ?? Date.now()

  return (
    <Panel>
      <PanelHeader
        title="Alarms and abnormal states"
        description={
          failed ? 'The last read failed: this list may be old.'
          : readAt ?
            `${matches.length} points at ${formatClock(readAt)}${matches.length > MAX_ROWS ? `, the ${MAX_ROWS} newest are listed` : ''}`
          : 'Reading'
        }
      >
        <select
          aria-label="Station"
          value={station}
          onChange={(event) => {
            setPoints([])
            setReadAt(null)
            setStation(event.target.value)
          }}
          className={`${FIELD} max-w-48`}
        >
          <option value="">All stations</option>
          {stations.map((name) => (
            <option key={name}>{name}</option>
          ))}
        </select>
        <input
          type="search"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          placeholder="Filter"
          aria-label="Filter alarms"
          className={`${FIELD} w-40`}
        />
        <ToolButton onClick={refresh} aria-label="Read the alarms again" title="Read the alarms again">
          <ReloadIcon />
        </ToolButton>
      </PanelHeader>
      {matches.length === 0 ?
        <EmptyState
          title={
            failed ? 'Could not read the alarms'
            : !readAt ? 'Reading'
            : points.length > 0 ? 'No point matches the filter'
            : 'No alarms'
          }
          hint={failed ? 'The server does not answer, or your session ended.' : undefined}
        />
      : <div className="relative overflow-x-auto">
          <table className="w-full text-xs">
            <thead className="text-left text-ink-3">
              <tr className="border-b border-hairline">
                <th scope="col" className="px-4 py-2 font-medium">Alarm time</th>
                <th scope="col" className="px-3 py-2 font-medium">Point</th>
                <th scope="col" className="px-3 py-2 font-medium">Station and bay</th>
                <th scope="col" className="px-3 py-2 text-right font-medium">Value</th>
                <th scope="col" className="px-3 py-2 font-medium">State</th>
                <th scope="col"><span className="sr-only">Add</span></th>
              </tr>
            </thead>
            <tbody>
              {matches.slice(0, MAX_ROWS).map((point) => (
                <tr key={point.name} className="border-b border-hairline last:border-0 hover:bg-surface-2">
                  <td className="whitespace-nowrap px-4 py-1.5 tabular-nums text-ink-2">
                    {point.timeTagAlarm ?
                      <>
                        {point.timeTagAlarm.toLocaleString()}{' '}
                        <span className="text-ink-3">({formatAge(point.timeTagAlarm, now)})</span>
                      </>
                    : ''}
                  </td>
                  <td className="max-w-[340px] px-3 py-1.5">
                    <button type="button" onClick={() => onOpen(point.name)} title={point.description} className="block max-w-full text-left">
                      <span className="block truncate font-medium text-ink-1 hover:underline">
                        {pointTitle(point, point.name)}
                      </span>
                      <span className="block truncate text-[11px] text-ink-3">{point.name}</span>
                    </button>
                  </td>
                  <td className="px-3 py-1.5 text-ink-2">{pointPlace(point)}</td>
                  <td className="max-w-48 truncate px-3 py-1.5 text-right font-medium tabular-nums text-ink-1">
                    {formatReading(point)} {pointKind(point) === 'analog' && point.unit}
                  </td>
                  <td className="px-3 py-1.5">
                    <AlarmPill point={point} />
                    {!point.alarmed && !point.alarmRange && (
                      <span className="text-ink-2">Not in normal state</span>
                    )}
                  </td>
                  <td className="px-3 py-1.5 text-right">
                    <ToolButton
                      disabled={selected.includes(point.name)}
                      onClick={() => onAdd(point.name)}
                      aria-label={`Add ${point.name} to the dashboard`}
                    >
                      {selected.includes(point.name) ? 'Added' : <><PlusIcon aria-hidden /> Add</>}
                    </ToolButton>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      }
    </Panel>
  )
}
